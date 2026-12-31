package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/itagent"
	"github.com/uteamup/cli/internal/security"
)

const maxProgram = 256 << 20

// plan says what to sign and where its evidence will be published. It holds no secrets.
type plan struct {
	Publisher string `json:"publisher"` // the exact legal name in every native signature
	Origin    string `json:"origin"`    // for example https://www.uteamup.com
	// Certificates used to check the signatures: PEM files, not keys.
	WindowsCA    string `json:"windowsCa,omitempty"`
	TimestampCA  string `json:"timestampCa,omitempty"`
	LinuxKey     string `json:"linuxPublicKey,omitempty"`
	LinuxKeyName string `json:"linuxKeyFingerprint,omitempty"`

	Packages []planPackage `json:"packages"`
}

type planPackage struct {
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Program  string `json:"program"`
	// Linux only: the signed .deb and .rpm that carry the program. Each needs a trusted time
	// stamp reply (RFC 3161) next to it, with .tsr added to the name.
	Installers []string `json:"installers,omitempty"`
	SBOM       evidence `json:"sbom"`
	Changes    evidence `json:"changes"`
	Scan       evidence `json:"scan"`
}

type evidence struct {
	File string `json:"file"`
	URL  string `json:"url"`
}

func readPlan(path string) (*plan, error) {
	data, err := security.ReadFile(path, 256*1024)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	p := &plan{}
	if err = decoder.Decode(p); err != nil {
		return nil, fmt.Errorf("the plan is not valid: %w", err)
	}
	if p.Publisher == "" || len(p.Packages) == 0 {
		return nil, errors.New("the plan needs a publisher and packages")
	}
	return p, nil
}

// packages checks everything the signature will vouch for. The first problem stops the release.
func (p *plan) packages(ctx context.Context, t tools, version string, now time.Time) ([]itagent.Package, error) {
	dir, err := os.MkdirTemp("", "uteamup-agent-release-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var out []itagent.Package
	for i, item := range p.Packages {
		result, err := p.check(ctx, t, item, version, filepath.Join(dir, fmt.Sprint(i)), now)
		if err != nil {
			return nil, fmt.Errorf("%s/%s: %w", item.Platform, item.Arch, err)
		}
		out = append(out, *result)
	}
	return out, nil
}

func (p *plan) check(ctx context.Context, t tools, item planPackage, version, dir string, now time.Time) (*itagent.Package, error) {
	// Everything runs on a private copy, so the checked bytes are the signed bytes.
	program, err := security.ReadFile(item.Program, maxProgram)
	if err != nil {
		return nil, err
	}
	if err = os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	local := filepath.Join(dir, "uteamup")
	if err = os.WriteFile(local, program, 0o700); err != nil {
		return nil, err
	}
	digest := digestOf(program)
	if err = rightTarget(program, item.Platform, item.Arch); err != nil {
		return nil, err
	}

	result := &itagent.Package{Platform: item.Platform, Arch: item.Arch, SHA256: digest, Size: int64(len(program)), Publisher: p.Publisher,
		SBOM: item.SBOM.URL, Changes: item.Changes.URL, Scan: item.Scan.URL}
	for _, link := range []string{result.SBOM, result.Changes, result.Scan} {
		host, err := itagent.EvidenceHost(link)
		if err != nil {
			return nil, err
		}
		if "https://"+host != strings.TrimSuffix(p.Origin, "/") {
			return nil, fmt.Errorf("%s is not under %s", link, p.Origin)
		}
	}

	switch item.Platform {
	case "darwin":
		result.Signing = "apple-notarized"
		result.SignedAt, err = checkApple(ctx, t, local, p.Publisher)
	case "windows":
		result.Signing = "authenticode"
		result.SignedAt, err = checkAuthenticode(ctx, t, local, p)
	case "linux":
		result.Signing = "signed-package"
		result.SignedAt, err = checkInstallers(ctx, t, item.Installers, digest, dir, p)
	default:
		err = errors.New("unknown platform")
	}
	if err != nil {
		return nil, err
	}
	if result.SignedAt.IsZero() || result.SignedAt.After(now) {
		return nil, errors.New("the signature has no usable trusted time")
	}

	if err = checkSBOM(item.SBOM.File, digest); err != nil {
		return nil, err
	}
	changes, err := security.ReadFile(item.Changes.File, 4<<20)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(string(changes), version) {
		return nil, errors.New("the list of changes does not mention this version")
	}
	report, err := readReport(item.Scan.File)
	if err != nil {
		return nil, err
	}
	if err = report.passed(item.Platform, item.Arch, version, digest, now); err != nil {
		return nil, err
	}
	result.ScanPassed = true
	return result, nil
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// rightTarget reads what the Go toolchain wrote into the program. A packed or obfuscated
// program has no readable build information, and is refused for the same reason.
func rightTarget(program []byte, platform, arch string) error {
	gotPlatform, gotArch, err := target(bytes.NewReader(program))
	if err != nil {
		return err
	}
	if gotPlatform != platform || gotArch != arch {
		return fmt.Errorf("the program was built for %s/%s", gotPlatform, gotArch)
	}
	return nil
}

func target(program io.ReaderAt) (platform, arch string, err error) {
	info, err := buildinfo.Read(program)
	if err != nil {
		return "", "", errors.New("the program has no readable build information. Packed or changed programs are not released")
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "GOOS":
			platform = setting.Value
		case "GOARCH":
			arch = setting.Value
		}
	}
	return platform, arch, nil
}

// checkSBOM accepts CycloneDX or SPDX JSON that describes this exact file.
func checkSBOM(path, digest string) error {
	data, err := security.ReadFile(path, 64<<20)
	if err != nil {
		return err
	}
	var bom struct {
		BOMFormat  string            `json:"bomFormat"`
		Components []json.RawMessage `json:"components"`
		SPDX       string            `json:"spdxVersion"`
		Packages   []json.RawMessage `json:"packages"`
	}
	if err = json.Unmarshal(data, &bom); err != nil {
		return errors.New("the SBOM is not JSON")
	}
	if (bom.BOMFormat != "CycloneDX" || len(bom.Components) == 0) && (bom.SPDX == "" || len(bom.Packages) == 0) {
		return errors.New("the SBOM is not CycloneDX or SPDX, or lists nothing")
	}
	if !bytes.Contains(data, []byte(digest)) {
		return errors.New("the SBOM describes another file. Create it from the signed program")
	}
	return nil
}
