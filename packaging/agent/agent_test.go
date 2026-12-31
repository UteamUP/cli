package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const publisher = "Example Publisher ehf."

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fakeTools(answers map[string]string, codes map[string]int) tools {
	return tools{func(_ context.Context, name string, args ...string) (string, int, error) {
		line := name + " " + strings.Join(args, " ")
		for key, answer := range answers {
			if strings.Contains(line, key) {
				return answer, codes[key], nil
			}
		}
		return "", 0, fmt.Errorf("unexpected: %s", line)
	}}
}

func TestScanReportRules(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	hour := func(h int) time.Time { return now.Add(time.Duration(h) * time.Hour) }
	closed := hour(-3)
	stopped := scanCheck{clamAV, "1", hour(-5), detected}
	review := vendorReview{clamAV, "case 1", hour(-4), "falsePositive", &closed}
	for name, test := range map[string]struct {
		change func(*scanReport)
		ok     bool
	}{
		"clean":              {func(*scanReport) {}, true},
		"other file":         {func(r *scanReport) { r.SHA256 = "b" }, false},
		"other version":      {func(r *scanReport) { r.Version = "6.6.0" }, false},
		"missing engine":     {func(r *scanReport) { r.Checks = r.Checks[:2] }, false},
		"old scan":           {func(r *scanReport) { r.Checks[0].ScannedAt = hour(-8 * 24) }, false},
		"future scan":        {func(r *scanReport) { r.Checks[0].ScannedAt = hour(1) }, false},
		"unknown result":     {func(r *scanReport) { r.Checks[0].Result = "skipped" }, false},
		"no engine detail":   {func(r *scanReport) { r.Checks[0].Version = "" }, false},
		"stopped now":        {func(r *scanReport) { r.Checks[0].Result = detected }, false},
		"extra engine":       {func(r *scanReport) { r.Checks = append(r.Checks, scanCheck{"other", "1", hour(-1), detected}) }, false},
		"stopped, no review": {func(r *scanReport) { r.Checks = append(r.Checks, stopped) }, false},
		"stopped, reviewed and clean again": {func(r *scanReport) {
			r.Checks, r.Reviews = append(r.Checks, stopped), []vendorReview{review}
		}, true},
		"review pending": {func(r *scanReport) {
			v := review
			v.Outcome, v.ClosedAt = "pending", nil
			r.Checks, r.Reviews = append(r.Checks, stopped), []vendorReview{v}
		}, false},
		"not scanned after the answer": {func(r *scanReport) {
			v, late := review, hour(0)
			v.ClosedAt = &late
			r.Checks, r.Reviews = append(r.Checks, stopped), []vendorReview{v}
		}, false},
		"review of another engine": {func(r *scanReport) {
			v := review
			v.Engine = trivy
			r.Checks, r.Reviews = append(r.Checks, stopped), []vendorReview{v}
		}, false},
		"vendor says harmful": {func(r *scanReport) {
			v := review
			v.Outcome = "malicious"
			r.Reviews = []vendorReview{v}
		}, false},
	} {
		report := &scanReport{Schema: 1, Version: "6.7.0", Platform: "windows", Arch: "amd64", SHA256: "a", Checks: []scanCheck{
			{clamAV, "1", hour(-1), clean}, {trivy, "1", hour(-1), clean}, {defender, "4.18", hour(-1), clean}}}
		test.change(report)
		if err := report.passed("windows", "amd64", "6.7.0", "a", now); (err == nil) != test.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The test program itself is a Go program for this system, so it stands in for a release.
func ownProgram(t *testing.T) (string, []byte) {
	t.Helper()
	path, err := os.Executable()
	must(t, err)
	data, err := os.ReadFile(path)
	must(t, err)
	return path, data
}

func TestScanRecordsWhatTheEnginesSay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scans with Defender there")
	}
	program, data := ownProgram(t)
	report := filepath.Join(t.TempDir(), "scan.json")
	answers := map[string]string{"clamscan --version": "ClamAV 1.4\n", "clamscan --no-summary": "", "trivy --version": "Version: 1\nmore", "trivy rootfs": ""}
	now := time.Now().UTC().Truncate(time.Second)
	must(t, scan(t.Context(), fakeTools(answers, nil), program, "6.7.0", report, now))
	saved, err := readReport(report)
	must(t, err)
	must(t, saved.passed(runtime.GOOS, runtime.GOARCH, "6.7.0", digestOf(data), now))

	if err = scan(t.Context(), fakeTools(answers, map[string]int{"clamscan --no-summary": 1}), program, "6.7.0", report, now); err == nil {
		t.Fatal("a finding was reported as clean")
	}
	saved, err = readReport(report)
	must(t, err)
	if len(saved.Checks) != 4 || saved.passed(runtime.GOOS, runtime.GOARCH, "6.7.0", digestOf(data), now) == nil {
		t.Fatalf("the finding was not kept: %+v", saved.Checks)
	}
	if err = scan(t.Context(), fakeTools(answers, map[string]int{"trivy rootfs": 1}), program, "6.7.0", report+"2", now); err == nil {
		t.Fatal("a failed engine was reported as clean")
	}
	if _, err = os.Stat(report + "2"); err == nil {
		t.Fatal("a failed scan left a report")
	}
}

const appleInfo = "CodeDirectory v=20500 size=1 flags=0x10000(runtime) hashes=1+7 location=embedded\nAuthority=Developer ID Application: Example Publisher ehf. (ABCDE12345)\nAuthority=Developer ID Certification Authority\nTimestamp=14 Dec 2026 at 16:37:24\n"

func TestAppleSignature(t *testing.T) {
	check := func(info string, code int) (time.Time, error) {
		return checkApple(t.Context(), fakeTools(map[string]string{"--check-notarization": "", "-dvvv": info}, map[string]int{"--check-notarization": code}), "x", publisher)
	}
	at, err := check(appleInfo, 0)
	must(t, err)
	if at != time.Date(2026, 12, 14, 16, 37, 24, 0, time.UTC) {
		t.Fatal(at)
	}
	if _, err = check(strings.ReplaceAll(appleInfo, "14 Dec 2026 at 16:37:24", "Dec 14, 2026 at 4:37:24\u202fPM"), 0); err != nil {
		t.Fatal(err)
	}
	for name, info := range map[string]string{
		"other publisher": strings.ReplaceAll(appleInfo, publisher, "Someone Else"),
		"longer name":     strings.ReplaceAll(appleInfo, publisher, publisher+" Fake"),
		"own clock":       strings.ReplaceAll(appleInfo, "Timestamp=", "Signed Time="),
		"no runtime":      strings.ReplaceAll(appleInfo, "(runtime)", "(none)"),
	} {
		if _, err = check(info, 0); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err = check(appleInfo, 3); err == nil {
		t.Error("a program without notarization was accepted")
	}
}

// Lines as osslsigncode prints them.
const authenticode = `Signature Index: 0  (Primary Signature)

Signer's certificate:
	------------------
	Signer #0:
		Subject: CN=Example Publisher ehf.,O=Example Publisher ehf.,C=IS
		Issuer : CN=Test CA,O=Test CA

Countersignatures:
	Timestamp time: Dec 14 16:37:24 2026 GMT
	Signing time: Dec 14 16:37:24 2026 GMT

Timestamp Server Signature verification: ok
Signature CRL verification: ok
Signature verification: ok

Number of verified signatures: 1
`

func TestAuthenticode(t *testing.T) {
	check := func(info string, code int) (time.Time, error) {
		return checkAuthenticode(t.Context(), fakeTools(map[string]string{"osslsigncode verify": info}, map[string]int{"osslsigncode verify": code}), "x", &plan{Publisher: publisher})
	}
	at, err := check(authenticode, 0)
	must(t, err)
	if at != time.Date(2026, 12, 14, 16, 37, 24, 0, time.UTC) {
		t.Fatal(at)
	}
	for name, info := range map[string]string{
		"other publisher":     strings.ReplaceAll(authenticode, "O=Example Publisher ehf.", "O=Someone Else"),
		"name in issuer only": strings.Replace(authenticode, "CN=Example Publisher ehf.,O=Example Publisher ehf.", "CN=a", 1) + "Issuer : O=" + publisher,
		"no time stamp":       strings.ReplaceAll(authenticode, "Timestamp Server Signature verification: ok", "Timestamp is not available"),
		"revocation unknown":  strings.ReplaceAll(authenticode, "Signature CRL verification: ok\n", ""),
		"two signatures":      authenticode + authenticode,
	} {
		if _, err = check(info, 0); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err = check(authenticode, 1); err == nil {
		t.Error("a failed verification was accepted")
	}
	if !subjectHas(`CN=x,O=A\, B`, "O", "A, B") || subjectHas(`CN=x\,O=A`, "O", "A") || subjectHas("O=AB", "O", "A") {
		t.Error("the subject was read wrong")
	}
}

func TestGPGStatus(t *testing.T) {
	p := &plan{Publisher: publisher, LinuxKeyName: "AAAA BBBB"}
	good := "[GNUPG:] GOODSIG 1234 Example Publisher ehf. <a@example.com>\n[GNUPG:] VALIDSIG CCCC 2026-12-31 1 0 4 0 22 10 00 AAAABBBB\n"
	must(t, gpgStatus(good, p))
	for name, out := range map[string]string{
		"revoked key":     strings.ReplaceAll(good, "GOODSIG", "REVKEYSIG"),
		"expired key":     strings.ReplaceAll(good, "GOODSIG", "EXPKEYSIG"),
		"other key":       strings.ReplaceAll(good, "AAAABBBB", "DDDD"),
		"other publisher": strings.ReplaceAll(good, publisher, publisher+" Fake"),
		"nothing":         "",
	} {
		if gpgStatus(out, p) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func ar(members ...arMember) []byte {
	out := bytes.NewBufferString("!<arch>\n")
	for _, m := range members {
		fmt.Fprintf(out, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", m.name, 0, 0, 0, "100644", len(m.data))
		out.Write(m.data)
		if len(m.data)%2 == 1 {
			out.WriteByte('\n')
		}
	}
	return out.Bytes()
}

func tarball(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	zip := gzip.NewWriter(&out)
	files := tar.NewWriter(zip)
	must(t, files.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data))}))
	_, err := files.Write(data)
	must(t, errors.Join(err, files.Close(), zip.Close()))
	return out.Bytes()
}

// Uses the real gpg with a key that only exists during the test.
func TestSignedDeb(t *testing.T) {
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("gpg is not installed")
	}
	dir, err := os.MkdirTemp("", "g") // short: gpg-agent limits the length of its socket path
	must(t, err)
	t.Cleanup(func() {
		_ = exec.Command("gpgconf", "--homedir", dir, "--kill", "all").Run()
		_ = os.RemoveAll(dir)
	})
	real := tools{run}
	gpg := func(args ...string) string {
		t.Helper()
		out, err := real.ok(t.Context(), "gpg", "gpg", append([]string{"--homedir", dir, "--batch", "--passphrase", ""}, args...)...)
		must(t, err)
		return out
	}
	gpg("--quick-gen-key", publisher+" <release@example.com>", "ed25519", "sign", "1d")
	var fingerprint string
	for line := range strings.Lines(gpg("--with-colons", "--list-keys")) {
		if parts := strings.Split(line, ":"); parts[0] == "fpr" && fingerprint == "" {
			fingerprint = parts[9]
		}
	}
	public := filepath.Join(dir, "public")
	gpg("--armor", "--output", public, "--export")

	parts := []arMember{{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", tarball(t, "./control", []byte("x"))},
		{"data.tar.gz", tarball(t, "./usr/bin/uteamup", []byte("program"))}}
	payload := filepath.Join(dir, "payload")
	must(t, os.WriteFile(payload, bytes.Join([][]byte{parts[0].data, parts[1].data, parts[2].data}, nil), 0o600))
	gpg("--armor", "--output", payload+".sig", "--detach-sign", payload)
	signature, err := os.ReadFile(payload + ".sig")
	must(t, err)
	p := &plan{Publisher: publisher, LinuxKey: public, LinuxKeyName: fingerprint}
	check := func(members ...arMember) ([]byte, error) {
		return checkDeb(t.Context(), real, ar(members...), t.TempDir(), p)
	}
	signed := arMember{"_gpgorigin", signature}
	program, err := check(parts[0], parts[1], parts[2], signed)
	must(t, err)
	if string(program) != "program" {
		t.Fatalf("%q", program)
	}
	changed := arMember{"data.tar.gz", tarball(t, "./usr/bin/uteamup", []byte("changed"))}
	for name, members := range map[string][]arMember{
		"unsigned":        {parts[0], parts[1], parts[2]},
		"changed":         {parts[0], parts[1], changed, signed},
		"extra part":      {parts[0], parts[1], parts[2], signed, changed},
		"second data":     {parts[0], parts[1], parts[2], changed, signed},
		"other signature": {parts[0], parts[1], parts[2], signed, {"_gpgmaint", signature}},
	} {
		if _, err = check(members...); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	p.LinuxKeyName = strings.Repeat("0", 40)
	if _, err = check(parts[0], parts[1], parts[2], signed); err == nil {
		t.Error("another key was accepted")
	}
}

func TestPlanChecksTheExactFile(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("no agent for this processor")
	}
	program, data := ownProgram(t)
	digest, dir := digestOf(data), t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	file := func(name, content string) string {
		path := filepath.Join(dir, name)
		must(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	report, err := json.Marshal(scanReport{Schema: 1, Version: "6.7.0", Platform: runtime.GOOS, Arch: runtime.GOARCH, SHA256: digest,
		Checks: []scanCheck{{clamAV, "1", now, clean}, {trivy, "1", now, clean}, {defender, "1", now, clean}}})
	must(t, err)
	const site = "https://www.uteamup.com"
	item := planPackage{Platform: runtime.GOOS, Arch: runtime.GOARCH, Program: program,
		SBOM:    evidence{file("sbom", `{"bomFormat":"CycloneDX","components":[{}],"metadata":"sha256:`+digest+`"}`), site + "/a/sbom.json"},
		Changes: evidence{file("changes", "## 6.7.0"), site + "/a/changes.html"},
		Scan:    evidence{file("scan", string(report)), site + "/a/scan.json"}}
	fake := fakeTools(map[string]string{"--check-notarization": "", "-dvvv": appleInfo, "osslsigncode verify": authenticode}, nil)
	try := func(change func(*plan, *planPackage)) error {
		changed := item
		p := &plan{Publisher: publisher, Origin: site}
		if change != nil {
			change(p, &changed)
		}
		p.Packages = []planPackage{changed}
		packages, err := p.packages(t.Context(), fake, "6.7.0", now)
		if err == nil && (len(packages) != 1 || packages[0].SHA256 != digest || !packages[0].ScanPassed || packages[0].Revoked) {
			t.Errorf("%+v", packages)
		}
		return err
	}
	if runtime.GOOS == "linux" { // needs real installers, see TestSignedDeb
		if try(nil) == nil {
			t.Fatal("a Linux program was accepted without signed installers")
		}
	} else {
		must(t, try(nil))
	}
	for name, change := range map[string]func(*plan, *planPackage){
		"wrong processor": func(_ *plan, i *planPackage) { i.Arch = map[string]string{"amd64": "arm64", "arm64": "amd64"}[i.Arch] },
		"not a program":   func(_ *plan, i *planPackage) { i.Program = i.Changes.File },
		"other publisher": func(p *plan, _ *planPackage) { p.Publisher = "Someone Else" },
		"other origin":    func(p *plan, _ *planPackage) { p.Origin = "https://files.uteamup.com" },
		"foreign link":    func(_ *plan, i *planPackage) { i.Scan.URL = "https://example.com/scan.json" },
		"other SBOM": func(_ *plan, i *planPackage) {
			i.SBOM.File = file("sbom2", `{"bomFormat":"CycloneDX","components":[{}]}`)
		},
		"empty SBOM":    func(_ *plan, i *planPackage) { i.SBOM.File = file("sbom3", `{"note":"`+digest+`"}`) },
		"other changes": func(_ *plan, i *planPackage) { i.Changes.File = file("changes2", "## 6.6.0") },
		"no scan":       func(_ *plan, i *planPackage) { i.Scan.File = "" },
	} {
		if err := try(change); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
