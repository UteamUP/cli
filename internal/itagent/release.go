package itagent

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const (
	releaseDomain   = "uteamup-agent-release-v1\n"
	maxReleaseBytes = 256 * 1024
	maxPackageBytes = 256 * 1024 * 1024
)

// updateKeys holds the trusted Ed25519 public keys (base64, comma separated for rotation).
// The release build sets it with -ldflags. Empty means this build accepts no updates.
var updateKeys string

// Release is the signed description of one agent version and how widely it may be installed.
type Release struct {
	Schema         int       `json:"schema"`
	Version        string    `json:"version"`
	MinimumVersion string    `json:"minimumVersion"`
	IssuedAt       time.Time `json:"issuedAtUtc"`
	ExpiresAt      time.Time `json:"expiresAtUtc"`
	RolloutPercent int       `json:"rolloutPercent"`
	Packages       []Package `json:"packages"`
}

// Package is one program file in a release, with what the release signer confirmed about it.
type Package struct {
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	// Publisher is the legal name in the native signature. Signing names the kind of signature
	// and SignedAt comes from a trusted time stamp, never from the release computer's clock.
	Publisher string    `json:"publisher"`
	Signing   string    `json:"signing"`
	SignedAt  time.Time `json:"signedAtUtc"`
	SBOM      string    `json:"sbomUrl"`
	Changes   string    `json:"changesUrl"`
	Scan      string    `json:"scanUrl"`
	// ScanPassed is always true in a valid release. Revoked withdraws a package after signing.
	ScanPassed bool `json:"scanPassed"`
	Revoked    bool `json:"revoked"`
}

// Validate checks that the release makes sense on its own.
func (r *Release) Validate() error {
	if r.Schema != 1 || !ValidVersion(r.Version) || !ValidVersion(r.MinimumVersion) || versionLess(r.Version, r.MinimumVersion) ||
		r.RolloutPercent < 0 || r.RolloutPercent > 100 || r.IssuedAt.IsZero() || !r.ExpiresAt.After(r.IssuedAt) || len(r.Packages) == 0 {
		return errors.New("the release description is not valid")
	}
	return r.validateTrust()
}

// SignRelease returns the manifest bytes and their detached base64 signature.
func SignRelease(r Release, key ed25519.PrivateKey) (manifest, signature []byte, err error) {
	if err = r.Validate(); err != nil {
		return nil, nil, err
	}
	if manifest, err = json.MarshalIndent(r, "", "  "); err != nil {
		return nil, nil, err
	}
	sig := ed25519.Sign(key, append([]byte(releaseDomain), manifest...))
	return manifest, []byte(base64.StdEncoding.EncodeToString(sig) + "\n"), nil
}

// WithdrawRelease returns the same release with every package revoked, issued again at now. The
// old description must carry a valid signature from the same key.
func WithdrawRelease(manifest, signature []byte, key ed25519.PrivateKey, now time.Time, days int) (*Release, error) {
	// An expired description can still be withdrawn, so its own issue time is used here.
	var claimed Release
	if err := json.Unmarshal(manifest, &claimed); err != nil {
		return nil, errors.New("the release description is not valid")
	}
	release, err := verifyRelease(manifest, signature, []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}, claimed.IssuedAt)
	if err != nil {
		return nil, err
	}
	for i := range release.Packages {
		release.Packages[i].Revoked = true
	}
	release.IssuedAt, release.ExpiresAt, release.RolloutPercent = now, now.AddDate(0, 0, days), 0
	return release, nil
}

func trustedKeys() []ed25519.PublicKey {
	var keys []ed25519.PublicKey
	for raw := range strings.SplitSeq(updateKeys, ",") {
		if key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw)); err == nil && len(key) == ed25519.PublicKeySize {
			keys = append(keys, key)
		}
	}
	return keys
}

func verifyRelease(manifest, signature []byte, keys []ed25519.PublicKey, now time.Time) (*Release, error) {
	if len(keys) == 0 {
		return nil, errors.New("this build has no UteamUP update key, so it accepts no updates")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil {
		return nil, errors.New("the release signature is not valid")
	}
	message, trusted := append([]byte(releaseDomain), manifest...), false
	for _, key := range keys {
		trusted = trusted || ed25519.Verify(key, message, sig)
	}
	if !trusted {
		return nil, errors.New("the release is not signed by UteamUP")
	}
	release := &Release{}
	if err = json.Unmarshal(manifest, release); err != nil {
		return nil, errors.New("the release description is not valid")
	}
	if err = release.Validate(); err != nil {
		return nil, err
	}
	if now.After(release.ExpiresAt) {
		return nil, errors.New("the release description has expired. Download the current one")
	}
	return release, nil
}

// readRelease loads a release description and its signature and verifies both.
func readRelease(manifestPath, signaturePath string, keys []ed25519.PublicKey, now time.Time) (*Release, error) {
	manifest, err := readLimited(manifestPath, maxReleaseBytes)
	if err != nil {
		return nil, err
	}
	signature, err := readLimited(signaturePath, 1024)
	if err != nil {
		return nil, err
	}
	return verifyRelease(manifest, signature, keys, now)
}

// find returns the package to install. A withdrawn package is never returned.
func (r *Release) find(platform, arch string) (Package, error) {
	p, err := r.lookup(platform, arch)
	if err == nil && p.Revoked {
		return Package{}, ErrRevoked
	}
	return p, err
}

func (r *Release) lookup(platform, arch string) (Package, error) {
	for _, p := range r.Packages {
		if p.Platform == platform && p.Arch == arch && p.Size > 0 && p.Size <= maxPackageBytes {
			return p, nil
		}
	}
	return Package{}, fmt.Errorf("the release has no package for %s/%s", platform, arch)
}

// rolloutGroup places each installation in a stable group from 0 to 99, different per version.
func rolloutGroup(version, installation string) int {
	sum := sha256.Sum256([]byte("uteamup-agent-rollout-v1\n" + version + "\n" + installation))
	return int(binary.BigEndian.Uint64(sum[:8]) % 100)
}

// stage copies the package next to the installed program and verifies the copy, so the
// checked bytes are the ones that get installed.
func (p Package) stage(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	_ = os.Remove(to)
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(target, hash), io.LimitReader(source, p.Size+1))
	if err == nil {
		err = target.Sync()
	}
	if closeErr := target.Close(); err == nil {
		err = closeErr
	}
	if err == nil && (n != p.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), p.SHA256)) {
		err = errors.New("the package does not match the signed release")
	}
	if err != nil {
		_ = os.Remove(to)
	}
	return err
}

func readLimited(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s is too large", path)
	}
	return data, err
}

func fileDigest(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	return hex.EncodeToString(hash.Sum(nil)), err
}
