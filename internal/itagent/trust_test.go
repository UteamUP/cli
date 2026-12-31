package itagent

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func testPackage(platform, arch, digest string, size int64) Package {
	return Package{Platform: platform, Arch: arch, SHA256: digest, Size: size,
		Publisher: "Example Publisher ehf.", Signing: nativeSigning[platform], SignedAt: time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Second),
		SBOM: "https://www.uteamup.com/agent/6.8.0/sbom.json", Changes: "https://www.uteamup.com/agent/6.8.0/changes.html",
		Scan: "https://www.uteamup.com/agent/6.8.0/scan.json", ScanPassed: true}
}

func testRelease(packages ...Package) Release {
	now := time.Now().UTC().Truncate(time.Second)
	return Release{Schema: 1, Version: "6.8.0", MinimumVersion: "6.0.0", IssuedAt: now, ExpiresAt: now.Add(time.Hour), RolloutPercent: 100, Packages: packages}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The backend refuses unknown and missing fields, so the exact names are part of the contract.
func TestReleaseFieldsMatchTheBackend(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	noErr(t, err)
	manifest, _, err := SignRelease(testRelease(testPackage("linux", "amd64", strings.Repeat("a", 64), 5)), key)
	noErr(t, err)
	var release struct {
		Packages []map[string]any `json:"packages"`
	}
	noErr(t, json.Unmarshal(manifest, &release))
	var names []string
	for name := range release.Packages[0] {
		names = append(names, name)
	}
	slices.Sort(names)
	if got := strings.Join(names, " "); got != "arch changesUrl platform publisher revoked sbomUrl scanPassed scanUrl sha256 signedAtUtc signing size" {
		t.Fatal(got)
	}
	proof, err := json.Marshal(Proof{Arch: "arm64", SHA256: "x"})
	noErr(t, err)
	if string(proof) != `{"arch":"arm64","sha256":"x"}` {
		t.Fatalf("proof: %s", proof)
	}
}

func TestReleaseNeedsTrustEvidence(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	noErr(t, err)
	digest := strings.Repeat("a", 64)
	for name, change := range map[string]func(*Release){
		"no publisher":       func(r *Release) { r.Packages[0].Publisher = "" },
		"control character":  func(r *Release) { r.Packages[0].Publisher = "a\nb" },
		"two publishers":     func(r *Release) { r.Packages[1].Publisher = "Someone Else" },
		"wrong signature":    func(r *Release) { r.Packages[0].Signing = "authenticode" },
		"no time":            func(r *Release) { r.Packages[0].SignedAt = time.Time{} },
		"signed after issue": func(r *Release) { r.Packages[0].SignedAt = r.IssuedAt.Add(time.Second) },
		"scan failed":        func(r *Release) { r.Packages[0].ScanPassed = false },
		"upper-case digest":  func(r *Release) { r.Packages[0].SHA256 = strings.ToUpper(digest) },
		"empty file":         func(r *Release) { r.Packages[0].Size = 0 },
		"listed twice":       func(r *Release) { r.Packages[1] = r.Packages[0] },
		"unknown platform":   func(r *Release) { r.Packages[0].Platform = "plan9" },
		"unknown processor":  func(r *Release) { r.Packages[0].Arch = "mips" },
		"no SBOM":            func(r *Release) { r.Packages[0].SBOM = "" },
		"plain http":         func(r *Release) { r.Packages[0].Scan = "http://www.uteamup.com/a" },
		"foreign address":    func(r *Release) { r.Packages[0].Scan = "https://uteamup.com.example.com/a" },
		"look-alike address": func(r *Release) { r.Packages[0].Scan = "https://notuteamup.com/a" },
		"login in address":   func(r *Release) { r.Packages[0].Scan = "https://a@www.uteamup.com/a" },
		"port":               func(r *Release) { r.Packages[0].Scan = "https://www.uteamup.com:444/a" },
		"query":              func(r *Release) { r.Packages[0].Scan = "https://www.uteamup.com/a?b" },
		"path going up":      func(r *Release) { r.Packages[0].Scan = "https://www.uteamup.com/a/../b" },
		"front page":         func(r *Release) { r.Packages[0].Scan = "https://www.uteamup.com/" },
		"other UteamUP host": func(r *Release) { r.Packages[1].Changes = "https://files.uteamup.com/a" },
	} {
		release := testRelease(testPackage("linux", "amd64", digest, 5), testPackage("linux", "arm64", digest, 5))
		change(&release)
		if _, _, err := SignRelease(release, key); err == nil {
			t.Errorf("%s was signed", name)
		}
	}
}

func TestVerifyProgram(t *testing.T) {
	program := filepath.Join(t.TempDir(), "agent")
	noErr(t, os.WriteFile(program, []byte("program"), 0o600))
	digest, err := fileDigest(program)
	noErr(t, err)
	good := testPackage(runtime.GOOS, runtime.GOARCH, digest, 7)
	other, revoked := good, good
	other.SHA256, revoked.Revoked = strings.Repeat("0", 64), true
	for _, test := range []struct {
		name, native, want string
		pkg                *Package
	}{
		{"matched", nativeValid, TrustMatched, &good},
		{"package manager", nativePackage, TrustMatched, &good},
		{"no release", nativeValid, TrustUnknown, nil},
		{"changed file", nativeValid, TrustMismatch, &other},
		{"withdrawn", nativeValid, TrustRevoked, &revoked},
		{"revoked certificate", nativeRevoked, TrustRevoked, &good},
		{"unsigned", nativeInvalid, TrustSignature, &good},
		{"unsigned without release", nativeInvalid, TrustSignature, nil},
		{"revocation server unreachable", nativeUnconfirmed, TrustUnknown, &good},
	} {
		var release *Release
		if test.pkg != nil {
			r := testRelease(*test.pkg)
			release = &r
		}
		check, err := verifyProgram(t.Context(), program, release, func(context.Context, string) string { return test.native })
		noErr(t, err)
		if check.Result != test.want || check.SHA256 != digest {
			t.Errorf("%s: %+v", test.name, check)
		}
		if (check.Result == TrustMatched) != (check.Publisher != "") {
			t.Errorf("%s: only a verified program names a publisher to allow, got %q", test.name, check.Publisher)
		}
	}
	if _, err = verifyProgram(t.Context(), program+"-missing", nil, nativeSignature); err == nil {
		t.Error("a missing file was checked")
	}
}

func TestProverRefreshesAndNeverGuesses(t *testing.T) {
	program := filepath.Join(t.TempDir(), "agent")
	noErr(t, os.WriteFile(program, []byte("one"), 0o600))
	prove := newProver(program)
	first, err := prove()
	noErr(t, err)
	noErr(t, os.WriteFile(program, []byte("two"), 0o600))
	second, err := prove()
	noErr(t, err)
	if first.SHA256 == second.SHA256 || second.Block != "" || !digestPattern.MatchString(second.SHA256) {
		t.Fatalf("%+v %+v", first, second)
	}
	noErr(t, os.Remove(program))
	if proof, err := prove(); err == nil {
		t.Fatalf("a missing file became proof: %+v", proof)
	}
	for code, want := range map[uint32]string{225: "antivirus", 226: "antivirus", 1260: "appLocker", 4551: "wdac", 2: "", 5: "", 32: ""} {
		if got := windowsBlock(code); got != want {
			t.Errorf("code %d: %q", code, got)
		}
	}
	if plain := errors.New("access denied"); blockError(plain) != plain {
		t.Error("an ordinary error was blamed on a protection")
	}
}

func TestWithdrawRelease(t *testing.T) {
	public, key, err := ed25519.GenerateKey(nil)
	noErr(t, err)
	old := testRelease(testPackage("linux", "amd64", strings.Repeat("a", 64), 5))
	old.IssuedAt, old.ExpiresAt = old.IssuedAt.Add(-time.Hour), old.IssuedAt.Add(-time.Minute)
	manifest, signature, err := SignRelease(old, key)
	noErr(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	release, err := WithdrawRelease(manifest, signature, key, now, 30)
	noErr(t, err)
	manifest, signature, err = SignRelease(*release, key)
	noErr(t, err)
	release, err = verifyRelease(manifest, signature, []ed25519.PublicKey{public}, now)
	noErr(t, err)
	if _, err = release.find("linux", "amd64"); !errors.Is(err, ErrRevoked) || !release.IssuedAt.After(old.IssuedAt) {
		t.Fatalf("%v %+v", err, release)
	}
	_, foreign, err := ed25519.GenerateKey(nil)
	noErr(t, err)
	if _, err = WithdrawRelease(manifest, signature, foreign, now, 30); err == nil {
		t.Fatal("another key withdrew the release")
	}
}
