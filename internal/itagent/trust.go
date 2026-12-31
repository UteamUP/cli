package itagent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
)

const (
	blockAntivirus = "antivirus"
	blockAppLocker = "appLocker"
	blockWDAC      = "wdac"

	maxPublisher = 160
	maxEvidence  = 1024
	maxPackages  = 6
)

// ErrRevoked means UteamUP withdrew a package after signing it.
var ErrRevoked = errors.New("UteamUP withdrew this package. Do not install it and do not allow it in any protection")

// nativeSigning is how the operating system itself recognizes the publisher.
var nativeSigning = map[string]string{"windows": "authenticode", "darwin": "apple-notarized", "linux": "signed-package"}

var (
	digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// A plain page or file under uteamup.com: no port, login, query, fragment or escapes.
	evidencePattern = regexp.MustCompile(`^https://((?:[a-z0-9-]+\.)*uteamup\.com)((?:/[A-Za-z0-9._~-]+)+)$`)
)

// Proof names the exact program file this server runs. UteamUP compares it with the signed release.
type Proof struct {
	Arch   string `json:"arch"`
	SHA256 string `json:"sha256"`
	// Block is only set when the operating system itself said what stopped the program.
	Block string `json:"block,omitempty"`
}

// newProver returns a function that fingerprints the program again on every call. The first
// fingerprint is kept, so a protection that later locks the file can still be reported.
func newProver(program string) func() (*Proof, error) {
	var known string
	return func() (*Proof, error) {
		if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
			return nil, fmt.Errorf("there is no signed agent for %s", runtime.GOARCH)
		}
		digest, err := fileDigest(program)
		if err == nil {
			known = digest
			return &Proof{Arch: runtime.GOARCH, SHA256: digest}, nil
		}
		if block := blockedBy(err); block != "" && known != "" {
			return &Proof{Arch: runtime.GOARCH, SHA256: known, Block: block}, nil
		}
		return nil, fmt.Errorf("the agent could not check its own program file: %w", err)
	}
}

// runningProgram is the file this process was started from.
func runningProgram() (string, error) {
	if runtime.GOOS == "linux" {
		return "/proc/self/exe", nil // the running file itself, also after it was replaced on disk
	}
	return os.Executable()
}

// windowsBlock names a protection only for the codes Windows uses for exactly that. Access
// denied and a missing file have many causes and are never blamed on a protection.
func windowsBlock(code uint32) string {
	switch code {
	case 225, 226: // ERROR_VIRUS_INFECTED, ERROR_VIRUS_DELETED
		return blockAntivirus
	case 1260: // ERROR_ACCESS_DISABLED_BY_POLICY
		return blockAppLocker
	case 4551: // ERROR_SYSTEM_INTEGRITY_POLICY_VIOLATION
		return blockWDAC
	}
	return ""
}

// blockError adds what stopped the program, when the operating system said so.
func blockError(err error) error {
	name := map[string]string{blockAntivirus: "the virus protection", blockAppLocker: "AppLocker or a software policy",
		blockWDAC: "Windows App Control"}[blockedBy(err)]
	if name == "" {
		return err
	}
	return fmt.Errorf("%s stopped the program. Keep the protection on and ask your security staff to look at it: %w", name, err)
}

// validateTrust checks what makes a package recognizable: one publisher, a native signature with
// a trusted time, and published evidence. The backend applies the same rules to the same bytes.
func (r *Release) validateTrust() error {
	if len(r.Packages) > maxPackages {
		return errors.New("the release has too many packages")
	}
	seen := map[string]bool{}
	origin := ""
	for _, p := range r.Packages {
		target := p.Platform + "/" + p.Arch
		fail := func(reason string) error { return fmt.Errorf("package %s: %s", target, reason) }
		signing, known := nativeSigning[p.Platform]
		switch {
		case !known || p.Arch != "amd64" && p.Arch != "arm64":
			return fail("unknown platform")
		case seen[target]:
			return fail("listed twice")
		case !digestPattern.MatchString(p.SHA256) || p.Size <= 0 || p.Size > maxPackageBytes:
			return fail("the fingerprint or size is not valid")
		case !validPublisher(p.Publisher) || p.Publisher != r.Packages[0].Publisher:
			return fail("every package needs the same publisher")
		case p.Signing != signing:
			return fail("the signature type must be " + signing)
		case p.SignedAt.IsZero() || p.SignedAt.After(r.IssuedAt):
			return fail("the signing time is missing or later than the release")
		case !p.ScanPassed:
			return fail("the scans did not pass")
		}
		for _, link := range []string{p.SBOM, p.Changes, p.Scan} {
			host, err := EvidenceHost(link)
			if err != nil {
				return fail(err.Error())
			}
			if origin == "" {
				origin = host
			}
			if host != origin {
				return fail("all links must be on the same UteamUP address")
			}
		}
		seen[target] = true
	}
	return nil
}

func validPublisher(name string) bool {
	return name != "" && len([]rune(name)) <= maxPublisher && strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0
}

// EvidenceHost returns the host of a published evidence link, or why the link is refused.
func EvidenceHost(link string) (string, error) {
	match := evidencePattern.FindStringSubmatch(link)
	if match == nil || len(link) > maxEvidence || path.Clean(match[2]) != match[2] {
		return "", errors.New("SBOM, changes and scan links must be plain https addresses under uteamup.com")
	}
	return match[1], nil
}

// Results of a local check. Only TrustMatched means the program may be allowed.
const (
	TrustMatched   = "matched"
	TrustMismatch  = "fingerprintMismatch"
	TrustRevoked   = "revoked"
	TrustSignature = "signatureInvalid"
	TrustBlocked   = "blocked"
	TrustUnknown   = "unknown"
)

// Native signature states.
const (
	nativeValid       = "valid"
	nativeInvalid     = "missing or invalid"
	nativeRevoked     = "revoked"
	nativeUnconfirmed = "not confirmed"
	nativePackage     = "checked by the package manager"
)

// TrustCheck is what "verify" shows about one program file on this server.
type TrustCheck struct {
	Program   string     `json:"program"`
	Platform  string     `json:"platform"`
	Arch      string     `json:"arch"`
	SHA256    string     `json:"sha256,omitempty"`
	Block     string     `json:"block,omitempty"`
	Result    string     `json:"result"`
	Signature string     `json:"nativeSignature,omitempty"`
	Version   string     `json:"releaseVersion,omitempty"`
	Publisher string     `json:"publisher,omitempty"`
	SignedAt  *time.Time `json:"signedAtUtc,omitempty"`
	SBOM      string     `json:"sbomUrl,omitempty"`
	Changes   string     `json:"changesUrl,omitempty"`
	Scan      string     `json:"scanUrl,omitempty"`
}

// VerifyProgram checks a program file on this server against a signed release description. It
// changes nothing, contacts UteamUP never and needs no login. An empty program means the
// installed agent. An empty manifest gives the fingerprint with an unknown result.
func VerifyProgram(ctx context.Context, program, manifestPath, signaturePath string) (*TrustCheck, error) {
	if program == "" {
		_, installed, err := defaultPaths()
		if err != nil {
			return nil, err
		}
		if _, err = os.Stat(installed); errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("the agent is not installed on this server. Use --program to check a file before installing it")
		}
		program = installed
	}
	var release *Release
	if manifestPath != "" {
		var err error
		if release, err = readRelease(manifestPath, signaturePath, trustedKeys(), time.Now()); err != nil {
			return nil, err
		}
	}
	return verifyProgram(ctx, program, release, nativeSignature)
}

func verifyProgram(ctx context.Context, program string, release *Release, native func(context.Context, string) string) (*TrustCheck, error) {
	check := &TrustCheck{Program: program, Platform: runtime.GOOS, Arch: runtime.GOARCH, Result: TrustUnknown}
	digest, err := fileDigest(program)
	if err != nil {
		if check.Block = blockedBy(err); check.Block != "" {
			check.Result = TrustBlocked
			return check, nil
		}
		return nil, err
	}
	check.SHA256 = digest
	check.Signature = native(ctx, program)
	var p Package
	if release != nil {
		if p, err = release.lookup(runtime.GOOS, runtime.GOARCH); err != nil {
			return nil, err
		}
		check.Version = release.Version
		switch {
		case p.SHA256 != digest:
			check.Result = TrustMismatch
			return check, nil
		case p.Revoked:
			check.Result = TrustRevoked
			return check, nil
		}
	}
	switch check.Signature {
	case nativeRevoked:
		check.Result = TrustRevoked
	case nativeInvalid:
		check.Result = TrustSignature
	case nativeValid, nativePackage:
		if release != nil {
			// The publisher is only named for a program that may be allowed.
			check.Result = TrustMatched
			check.Publisher, check.SignedAt, check.SBOM, check.Changes, check.Scan = p.Publisher, &p.SignedAt, p.SBOM, p.Changes, p.Scan
		}
	}
	return check, nil
}
