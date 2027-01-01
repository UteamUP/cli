package registry

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
)

const vesselPackPath = "/api/v1/vessel-packs/"

// vesselSigningKeys comes only from the API over the signed-in TLS connection. No flag, file or
// pack may ever supply a key.
type vesselSigningKeys struct {
	Environment  string `json:"environment"`
	EnvelopeType string `json:"envelopeType"`
	Keys         []struct {
		Kid string `json:"kid"`
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		Alg string `json:"alg"`
		Use string `json:"use"`
		X   string `json:"x"`
		Y   string `json:"y"`
	} `json:"keys"`
}

// vesselPackIdentity is who and what a pack was signed for.
type vesselPackIdentity struct {
	PackGUID       string `json:"packGuid"`
	TenantGUID     string `json:"tenantGuid"`
	ConnectorGUID  string `json:"connectorGuid"`
	HolderUserGUID string `json:"holderUserGuid"`
}

type vesselPackClaims struct {
	vesselPackIdentity
	SchemaVersion  int    `json:"schemaVersion"`
	Environment    string `json:"environment"`
	ExpiresAt      string `json:"expiresAt"`
	ManifestSha256 string `json:"manifestSha256"`
}

type vesselPackManifest struct {
	vesselPackIdentity
	SchemaVersion         int      `json:"schemaVersion"`
	VesselName            string   `json:"vesselName"`
	UnavailableComponents []string `json:"unavailableComponents"`
	Workorders            []struct {
		WorkorderGUID      string `json:"workorderGuid"`
		ContentSha256      string `json:"contentSha256"`
		ContentLengthBytes int64  `json:"contentLengthBytes"`
	} `json:"workorders"`
}

// verifyVesselPack runs every check the contract requires before departure and fails closed.
// Returning a pack never depends on it.
func verifyVesselPack(cmd *cobra.Command, api *client.APIClient, args map[string]any, get pathReader) (json.RawMessage, error) {
	refuse := func(format string, values ...any) (json.RawMessage, error) {
		return nil, fmt.Errorf("the pack is NOT verified, so the ship must not depart with it: "+format, values...)
	}
	packGUID := fmt.Sprint(args["packGuid"])
	read := func(path, what string, target any) error {
		data, err := get(path)
		if err != nil {
			return fmt.Errorf("getting %s: %w", what, err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			return fmt.Errorf("reading %s: %w", what, err)
		}
		return nil
	}

	var keys vesselSigningKeys
	var signed struct {
		Manifest   string `json:"manifest"`
		CompactJws string `json:"compactJws"`
	}
	var pack struct {
		ConnectorGUID  string `json:"connectorGuid"`
		State          string `json:"state"`
		WorkorderCount int    `json:"workorderCount"`
	}
	var person struct {
		UserGUID string `json:"userGuid"`
	}
	for _, step := range []struct {
		path, what string
		target     any
	}{
		{vesselPackPath + "signing-keys", "the public keys", &keys},
		{vesselPackPath + packGUID, "the pack", &pack},
		{vesselPackPath + packGUID + "/signed", "the signed manifest", &signed},
		{"/api/auth/profile", "the signed-in person", &person},
	} {
		if err := read(step.path, step.what, step.target); err != nil {
			return refuse("%w", err)
		}
	}
	tenantGUID, err := api.SelectedTenantGUID()
	if err != nil {
		return refuse("%w", err)
	}
	if pack.State != "Aboard" {
		return refuse("its state is %s, not Aboard", pack.State)
	}

	kid, err := vesselPackKeyID(signed.CompactJws, keys.EnvelopeType)
	if err != nil {
		return refuse("%w", err)
	}
	key, err := keys.find(kid)
	if err == nil && key == nil {
		// A key may have been added since the first read. Ask once more, then refuse.
		keys = vesselSigningKeys{}
		if err := read(vesselPackPath+"signing-keys", "the public keys", &keys); err != nil {
			return refuse("%w", err)
		}
		if _, err := vesselPackKeyID(signed.CompactJws, keys.EnvelopeType); err != nil {
			return refuse("%w", err)
		}
		key, err = keys.find(kid)
	}
	if err != nil {
		return refuse("%w", err)
	}
	if key == nil {
		return refuse("it is signed with a key the server does not publish")
	}

	claims, err := verifyVesselSignature(signed.CompactJws, key)
	if err != nil {
		return refuse("%w", err)
	}
	if claims.SchemaVersion != 1 {
		return refuse("its format %d is unknown; update the CLI", claims.SchemaVersion)
	}
	if keys.Environment == "" || claims.Environment != keys.Environment {
		return refuse("it was signed for another environment")
	}
	expected := vesselPackIdentity{PackGUID: packGUID, TenantGUID: tenantGUID, ConnectorGUID: pack.ConnectorGUID, HolderUserGUID: person.UserGUID}
	if err := claims.matches(expected); err != nil {
		return refuse("%w", err)
	}
	expires, err := time.Parse(time.RFC3339, claims.ExpiresAt)
	if err != nil {
		return refuse("its expiry cannot be read")
	}
	if !time.Now().Before(expires) {
		return refuse("it expired %s", claims.ExpiresAt)
	}
	if !sameDigest([]byte(signed.Manifest), claims.ManifestSha256) {
		return refuse("the manifest is not the one that was signed")
	}

	var manifest vesselPackManifest
	if err := json.Unmarshal([]byte(signed.Manifest), &manifest); err != nil {
		return refuse("reading the manifest: %w", err)
	}
	if manifest.SchemaVersion != 1 {
		return refuse("its format %d is unknown; update the CLI", manifest.SchemaVersion)
	}
	if err := manifest.matches(expected); err != nil {
		return refuse("%w", err)
	}
	if len(manifest.Workorders) == 0 || len(manifest.Workorders) != pack.WorkorderCount {
		return refuse("the manifest covers %d of %d work orders", len(manifest.Workorders), pack.WorkorderCount)
	}

	directory, _ := cmd.Flags().GetString("output-dir")
	files := []string{}
	contents := make([][]byte, 0, len(manifest.Workorders))
	for _, work := range manifest.Workorders {
		// The GUID becomes part of a path and a file name.
		if !uuidValuePattern.MatchString(work.WorkorderGUID) {
			return refuse("the manifest has an invalid work order GUID")
		}
		if directory != "" {
			file := filepath.Join(directory, "vessel-pack-"+work.WorkorderGUID+".json")
			if err := client.EnsureDownloadOutputIsFree(file); err != nil {
				return refuse("%w", err)
			}
			files = append(files, file)
		}
		content, err := readVesselContent(api, packGUID, work.WorkorderGUID)
		if err != nil {
			return refuse("the content of work order %s is missing: %w", work.WorkorderGUID, err)
		}
		if int64(len(content)) != work.ContentLengthBytes || !sameDigest(content, work.ContentSha256) {
			return refuse("the content of work order %s is not the one that was signed", work.WorkorderGUID)
		}
		if directory != "" {
			contents = append(contents, content)
		}
	}
	// Nothing is written until every check has passed.
	for i, file := range files {
		if _, err := client.WriteDownloadFile(file, bytes.NewReader(contents[i])); err != nil {
			return refuse("%d of %d files were saved: %w", i, len(files), err)
		}
	}
	return json.Marshal(map[string]any{
		"packGuid": packGUID, "vesselName": manifest.VesselName, "verified": true, "verifiedAt": time.Now().UTC().Format(time.RFC3339),
		"environment": claims.Environment, "kid": kid, "expiresAt": claims.ExpiresAt, "workorderCount": len(manifest.Workorders),
		"unavailableComponents": manifest.UnavailableComponents, "files": files,
	})
}

// readVesselContent takes the download route: one work order may be larger than a JSON answer may be.
func readVesselContent(api *client.APIClient, packGUID, workorderGUID string) ([]byte, error) {
	directory, err := os.MkdirTemp("", "uteamup-vessel-pack-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	ctx, cancel := context.WithTimeout(context.Background(), vesselPackTimeout)
	defer cancel()
	file := filepath.Join(directory, "content.json")
	if _, err := api.CallRESTDownload(ctx, http.MethodGet, vesselPackPath+packGUID+"/workorders/"+workorderGUID+"/content", file, nil, nil, "verify"); err != nil {
		return nil, err
	}
	return os.ReadFile(file)
}

func (p vesselPackIdentity) matches(expected vesselPackIdentity) error {
	for _, field := range []struct{ name, got, want string }{
		{"pack", p.PackGUID, expected.PackGUID},
		{"company", p.TenantGUID, expected.TenantGUID},
		{"vessel", p.ConnectorGUID, expected.ConnectorGUID},
		{"person", p.HolderUserGUID, expected.HolderUserGUID},
	} {
		if field.want == "" {
			return fmt.Errorf("the expected %s is unknown", field.name)
		}
		if !strings.EqualFold(field.got, field.want) {
			return fmt.Errorf("it was signed for another %s", field.name)
		}
	}
	return nil
}

// vesselPackKeyID accepts only ES256 and the published envelope type. The header chooses among the
// published keys; it can never bring its own.
func vesselPackKeyID(compact, envelopeType string) (string, error) {
	parts := strings.Split(compact, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("the signature is not in the expected form")
	}
	// A map keeps the names exact; a struct would also accept them in another case.
	var header map[string]any
	data, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(data, &header) != nil {
		return "", fmt.Errorf("the signature header cannot be read")
	}
	kid, _ := header["kid"].(string)
	_, critical := header["crit"]
	if header["alg"] != "ES256" || envelopeType == "" || header["typ"] != envelopeType || kid == "" || critical {
		return "", fmt.Errorf("the signature is of a type that is not allowed")
	}
	return kid, nil
}

// find returns nil without an error when the key is not published.
func (k vesselSigningKeys) find(kid string) (*ecdsa.PublicKey, error) {
	for _, key := range k.Keys {
		if key.Kid != kid {
			continue
		}
		x, xErr := base64.RawURLEncoding.DecodeString(key.X)
		y, yErr := base64.RawURLEncoding.DecodeString(key.Y)
		if key.Kty != "EC" || key.Crv != "P-256" || key.Alg != "ES256" || key.Use != "sig" ||
			xErr != nil || yErr != nil || len(x) != 32 || len(y) != 32 {
			return nil, fmt.Errorf("the published key is not a P-256 signing key")
		}
		public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, fmt.Errorf("the published key is invalid: %w", err)
		}
		return public, nil
	}
	return nil, nil
}

// verifyVesselSignature checks the 64 bytes R then S over the exact text before it trusts any claim.
func verifyVesselSignature(compact string, key *ecdsa.PublicKey) (vesselPackClaims, error) {
	var claims vesselPackClaims
	parts := strings.Split(compact, ".")
	if len(parts) != 3 {
		return claims, fmt.Errorf("the signature is not in the expected form")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err != nil || len(signature) != 64 ||
		!ecdsa.Verify(key, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		return claims, fmt.Errorf("the signature is wrong")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return claims, fmt.Errorf("the signed claims cannot be read")
	}
	return claims, nil
}

func sameDigest(data []byte, want string) bool {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]) == want
}
