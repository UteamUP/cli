package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
)

const vesselDocumentMaxBytes = 512 * 1024 * 1024

var (
	// The API serves at most 16 MB of a document version in one part. Tests shorten it.
	vesselDocumentPart int64 = 16 * 1024 * 1024

	sha256ValuePattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// The stored name keeps only a plain ending from the server's file name.
	plainExtensionPattern = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)
)

// vesselDocument is one exact file version that a work order needs aboard. The signed content names
// it, but does not hold it.
type vesselDocument struct {
	DocumentGUID        string `json:"documentGuid"`
	DocumentVersionGUID string `json:"documentVersionGuid"`
	VersionNumber       int    `json:"versionNumber"`
	FileName            string `json:"fileName"`
	ContentLengthBytes  int64  `json:"contentLengthBytes"`
	ContentSha256       string `json:"contentSha256"`
}

func (d vesselDocument) key() string {
	return fmt.Sprintf("%s-v%d", strings.ToLower(d.DocumentGUID), d.VersionNumber)
}

func (d vesselDocument) valid() bool {
	for _, guid := range []string{d.DocumentGUID, d.DocumentVersionGUID} {
		if !uuidValuePattern.MatchString(guid) || guid == emptyUUIDValue {
			return false
		}
	}
	return d.VersionNumber > 0 && sha256ValuePattern.MatchString(d.ContentSha256) &&
		d.ContentLengthBytes >= 0 && d.ContentLengthBytes <= vesselDocumentMaxBytes
}

func (d vesselDocument) sameVersion(other vesselDocument) bool {
	return d.key() == other.key() && strings.EqualFold(d.DocumentVersionGUID, other.DocumentVersionGUID) &&
		d.ContentSha256 == other.ContentSha256 && d.ContentLengthBytes == other.ContentLengthBytes
}

// vesselWorkGap names what the server could not include for one work order.
type vesselWorkGap struct {
	WorkorderGUID         string   `json:"workorderGuid"`
	UnavailableComponents []string `json:"unavailableComponents"`
}

// vesselWorkFiles reads what one verified work order needs and lacks. An answer that leaves either
// out is refused: it must never read as nothing needed or nothing missing.
func vesselWorkFiles(content []byte, workorderGUID string) ([]vesselDocument, []string, error) {
	var work struct {
		WorkorderGUID string            `json:"workorderGuid"`
		Documents     *[]vesselDocument `json:"documents"`
		Completeness  *struct {
			IsComplete            bool      `json:"isComplete"`
			UnavailableComponents *[]string `json:"unavailableComponents"`
		} `json:"completeness"`
	}
	if err := json.Unmarshal(content, &work); err != nil {
		return nil, nil, fmt.Errorf("it cannot be read: %w", err)
	}
	if !strings.EqualFold(work.WorkorderGUID, workorderGUID) {
		return nil, nil, fmt.Errorf("it belongs to another work order")
	}
	if work.Documents == nil || work.Completeness == nil || work.Completeness.UnavailableComponents == nil {
		return nil, nil, fmt.Errorf("it does not say which files it needs or what is missing")
	}
	missing := *work.Completeness.UnavailableComponents
	if !work.Completeness.IsComplete && len(missing) == 0 {
		missing = []string{"unknown"}
	}
	for _, document := range *work.Documents {
		if !document.valid() {
			return nil, nil, fmt.Errorf("it names a file without a usable version, size or checksum")
		}
	}
	return *work.Documents, missing, nil
}

// saveVesselPackFiles fetches the work orders and every document they name. The folder appears only
// when each byte has been checked. summary gets what is and is not complete; it is returned together
// with an error when the signature is right but the files are not all here.
func saveVesselPackFiles(cmd *cobra.Command, api *client.APIClient, packGUID string, manifest vesselPackManifest, summary map[string]any) (json.RawMessage, error) {
	directory, _ := cmd.Flags().GetString("output-dir")
	directory = filepath.Clean(directory)
	folder := filepath.Join(directory, "vessel-pack-"+packGUID)
	if _, err := os.Lstat(folder); err == nil {
		return nil, fmt.Errorf("%s already exists; choose another --output-dir", folder)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	// Created beside the folder, private to this person, so that it can be renamed in one step.
	staging, err := os.MkdirTemp(directory, ".vessel-pack-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(staging)

	// known holds each document under its number and under its version GUID, so neither can be reused.
	documents, known := []vesselDocument{}, map[string]vesselDocument{}
	gaps := []vesselWorkGap{}
	var total int64
	for _, work := range manifest.Workorders {
		// The GUID becomes part of a path and a file name.
		if !uuidValuePattern.MatchString(work.WorkorderGUID) {
			return nil, fmt.Errorf("the manifest has an invalid work order GUID")
		}
		content, err := readVesselFile(api, vesselPackPath+packGUID+"/workorders/"+work.WorkorderGUID+"/content", staging, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("the content of work order %s is missing: %w", work.WorkorderGUID, err)
		}
		if int64(len(content)) != work.ContentLengthBytes || !sameDigest(content, work.ContentSha256) {
			return nil, fmt.Errorf("the content of work order %s is not the one that was signed", work.WorkorderGUID)
		}
		needed, missing, err := vesselWorkFiles(content, work.WorkorderGUID)
		if err != nil {
			return nil, fmt.Errorf("the content of work order %s is not usable: %w", work.WorkorderGUID, err)
		}
		if err := os.WriteFile(filepath.Join(staging, "workorder-"+work.WorkorderGUID+".json"), content, 0o600); err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			gaps = append(gaps, vesselWorkGap{WorkorderGUID: work.WorkorderGUID, UnavailableComponents: missing})
		}
		for _, document := range needed {
			// Several work orders can need the same version. It is fetched once.
			versionGUID := strings.ToLower(document.DocumentVersionGUID)
			byNumber, numberKnown := known[document.key()]
			byGUID, guidKnown := known[versionGUID]
			if numberKnown && !byNumber.sameVersion(document) || guidKnown && !byGUID.sameVersion(document) {
				return nil, fmt.Errorf("the signed content disagrees about document %s", document.key())
			}
			if numberKnown {
				continue
			}
			known[document.key()], known[versionGUID] = document, document
			documents = append(documents, document)
			total += document.ContentLengthBytes
		}
	}

	summary["filesComplete"] = false
	summary["workordersWithGaps"] = gaps
	summary["documentsRequired"], summary["documentsVerified"], summary["documentBytes"] = len(documents), 0, total
	for i, document := range documents {
		fmt.Fprintf(cmd.ErrOrStderr(), "Document %d of %d.\n", i+1, len(documents))
		if err := saveVesselDocument(api, document, staging); err != nil {
			data, _ := json.Marshal(summary)
			return data, fmt.Errorf("the signature is right, but document %s is not available and verified, so the pack is NOT complete and nothing was saved. "+
				"Documents need Document.View. Try again, or release the pack and take a new one: %w", document.key(), err)
		}
		summary["documentsVerified"] = i + 1
	}
	if err := os.Rename(staging, folder); err != nil {
		return nil, fmt.Errorf("saving the files: %w", err)
	}
	summary["folder"], summary["filesComplete"] = folder, len(gaps) == 0
	data, err := json.Marshal(summary)
	if err != nil {
		return nil, err
	}
	if len(gaps) > 0 {
		return data, fmt.Errorf("the signature and the saved files are right, but the server left information out of %d work orders, so the pack is NOT complete. Tell the crew what is missing before departure", len(gaps))
	}
	return data, nil
}

// saveVesselDocument fetches exactly the named version, never the latest one.
func saveVesselDocument(api *client.APIClient, document vesselDocument, staging string) error {
	extension := filepath.Ext(document.FileName)
	if !plainExtensionPattern.MatchString(extension) {
		extension = ""
	}
	file, err := os.OpenFile(filepath.Join(staging, "document-"+document.key()+extension), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	path := fmt.Sprintf("/api/document/%s/versions/%d/download", document.DocumentGUID, document.VersionNumber)
	digest := sha256.New()
	if document.ContentLengthBytes == 0 {
		// There is no part to ask for, but the version must still exist and be open to this person.
		if err := checkEmptyVesselDocument(api, document, path, staging); err != nil {
			return err
		}
	}
	for offset := int64(0); offset < document.ContentLengthBytes; offset += vesselDocumentPart {
		end := min(offset+vesselDocumentPart, document.ContentLengthBytes)
		part, err := readVesselFile(api, path, staging, map[string]string{
			"Range": fmt.Sprintf("bytes=%d-%d", offset, end-1), "If-Match": `"` + document.ContentSha256 + `"`,
		}, func(response *http.Response) error {
			if response.StatusCode != http.StatusPartialContent || !strings.EqualFold(response.Header.Get("X-Uteamup-Document-Version"), document.DocumentVersionGUID) {
				return fmt.Errorf("the server did not confirm the signed version")
			}
			return nil
		})
		if err != nil {
			return err
		}
		if int64(len(part)) != end-offset {
			return fmt.Errorf("the file does not have the signed size")
		}
		if _, err := file.Write(part); err != nil {
			return err
		}
		digest.Write(part)
	}
	if hex.EncodeToString(digest.Sum(nil)) != document.ContentSha256 {
		return fmt.Errorf("the file is not the version that was signed")
	}
	return file.Close()
}

// checkEmptyVesselDocument confirms an empty file in two steps, because a whole download does not
// name its version: the version list must have exactly this one, and the download must be empty.
func checkEmptyVesselDocument(api *client.APIClient, document vesselDocument, path, staging string) error {
	ctx, cancel := context.WithTimeout(context.Background(), vesselPackTimeout)
	defer cancel()
	data, err := api.CallREST(ctx, http.MethodGet, "/api/document/"+document.DocumentGUID+"/versions", nil, nil, "verify")
	if err != nil {
		return err
	}
	var versions []struct {
		DocumentVersionGUID string `json:"documentVersionGuid"`
		VersionNumber       int    `json:"versionNumber"`
		FileSize            *int64 `json:"fileSize"`
	}
	if err := json.Unmarshal(data, &versions); err != nil {
		return fmt.Errorf("reading the versions: %w", err)
	}
	confirmed := false
	for _, version := range versions {
		if version.VersionNumber == document.VersionNumber {
			confirmed = strings.EqualFold(version.DocumentVersionGUID, document.DocumentVersionGUID) && version.FileSize != nil && *version.FileSize == 0
			break
		}
	}
	if !confirmed {
		return fmt.Errorf("the server did not confirm the signed version")
	}
	content, err := readVesselFile(api, path, staging, nil, func(response *http.Response) error {
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("the server did not return the file")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(content) != 0 {
		return fmt.Errorf("the file does not have the signed size")
	}
	return nil
}

// readVesselFile takes the download route: a file may be larger than a JSON answer may be.
func readVesselFile(api *client.APIClient, path, staging string, headers map[string]string, check func(*http.Response) error) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), vesselPackTimeout)
	defer cancel()
	part := filepath.Join(staging, "incoming")
	defer os.Remove(part)
	if _, err := api.CallRESTDownloadChecked(ctx, http.MethodGet, path, part, nil, headers, "verify", check); err != nil {
		return nil, err
	}
	return os.ReadFile(part)
}
