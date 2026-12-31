package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/security"
)

// tools runs programs on the release computer. Tests replace it.
type tools struct {
	run func(ctx context.Context, name string, args ...string) (output string, code int, err error)
}

func run(ctx context.Context, name string, args ...string) (string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC") // times are read from the output
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		return string(out), exit.ExitCode(), nil
	}
	return string(out), 0, err
}

// ok runs a check that has to succeed.
func (t tools) ok(ctx context.Context, problem, name string, args ...string) (string, error) {
	out, code, err := t.run(ctx, name, args...)
	if err != nil {
		return "", fmt.Errorf("%s: %w", problem, err)
	}
	if code != 0 {
		return "", fmt.Errorf("%s: %s", problem, strings.TrimSpace(out))
	}
	return out, nil
}

func field(out, name string) string {
	for line := range strings.Lines(out) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), name); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func parseTime(value string, layouts ...string) (time.Time, error) {
	value = strings.Join(strings.Fields(strings.ReplaceAll(value, "\u202f", " ")), " ")
	for _, layout := range layouts {
		if at, err := time.Parse(layout, value); err == nil {
			return at.UTC().Truncate(time.Second), nil
		}
	}
	return time.Time{}, errors.New("the signature has no trusted time stamp")
}

const opensslTime = "Jan 2 15:04:05 2006 GMT"

func checkApple(ctx context.Context, t tools, program, publisher string) (time.Time, error) {
	if _, err := t.ok(ctx, "Apple's signature or notarization is not valid", "codesign", "--verify", "--strict", "-R=notarized", "--check-notarization", program); err != nil {
		return time.Time{}, err
	}
	out, err := t.ok(ctx, "Apple's signature could not be read", "codesign", "-dvvv", program)
	if err != nil {
		return time.Time{}, err
	}
	if !strings.HasPrefix(field(out, "Authority="), "Developer ID Application: "+publisher+" (") {
		return time.Time{}, errors.New("the Developer ID belongs to another publisher")
	}
	if !regexp.MustCompile(`flags=0x[0-9a-f]+\([^)]*\bruntime\b`).MatchString(out) {
		return time.Time{}, errors.New("the hardened runtime is off")
	}
	// Without a trusted time stamp macOS prints "Signed Time=" instead.
	return parseTime(field(out, "Timestamp="), "2 Jan 2006 at 15:04:05", "Jan 2, 2006 at 3:04:05 PM", "Jan 2, 2006 at 15:04:05")
}

func checkAuthenticode(ctx context.Context, t tools, program string, p *plan) (time.Time, error) {
	args := []string{"verify"}
	if p.WindowsCA != "" {
		args = append(args, "-CAfile", p.WindowsCA)
	}
	if p.TimestampCA != "" {
		args = append(args, "-TSA-CAfile", p.TimestampCA)
	}
	out, err := t.ok(ctx, "the Authenticode signature is not valid", "osslsigncode", append(args, "-in", program)...)
	if err != nil {
		return time.Time{}, err
	}
	// The tool also succeeds without a time stamp or a revocation check, so each is required here.
	for _, line := range []string{"Signature verification: ok", "Timestamp Server Signature verification: ok", "Signature CRL verification: ok"} {
		if !strings.Contains("\n"+out, "\n"+line) {
			return time.Time{}, fmt.Errorf("the Authenticode check did not report %q", line)
		}
	}
	if strings.Count(out, "Signer's certificate:") != 1 {
		return time.Time{}, errors.New("the program needs exactly one Authenticode signature")
	}
	_, signer, _ := strings.Cut(out, "Signer's certificate:")
	if !subjectHas(field(signer, "Subject:"), "O", p.Publisher) {
		return time.Time{}, errors.New("the Authenticode certificate belongs to another publisher")
	}
	return parseTime(field(out, "Timestamp time:"), opensslTime)
}

// subjectHas looks for one attribute in an RFC 2253 name.
func subjectHas(subject, attribute, value string) bool {
	escaped := regexp.MustCompile(`[,+"\\<>;]`).ReplaceAllString(value, `\$0`)
	return regexp.MustCompile(`(?:^|[^\\][,+])` + attribute + `=` + regexp.QuoteMeta(escaped) + `(?:$|[,+])`).MatchString(subject)
}

// checkInstallers requires a signed .deb and .rpm that both carry exactly this program. It
// returns the latest trusted time.
func checkInstallers(ctx context.Context, t tools, paths []string, digest, dir string, p *plan) (time.Time, error) {
	if p.LinuxKey == "" || p.LinuxKeyName == "" || p.TimestampCA == "" {
		return time.Time{}, errors.New("the plan needs linuxPublicKey, linuxKeyFingerprint and timestampCa")
	}
	kinds := map[string]bool{}
	var signed time.Time
	for i, original := range paths {
		data, err := security.ReadFile(original, maxProgram)
		if err != nil {
			return time.Time{}, err
		}
		kind := filepath.Ext(original)
		path := filepath.Join(dir, fmt.Sprintf("installer%d%s", i, kind))
		if err = os.WriteFile(path, data, 0o600); err != nil {
			return time.Time{}, err
		}
		var program []byte
		switch kind {
		case ".deb":
			program, err = checkDeb(ctx, t, data, dir, p)
		case ".rpm":
			program, err = checkRPM(ctx, t, path, dir, p)
		default:
			err = errors.New("only .deb and .rpm are known")
		}
		if err == nil && digestOf(program) != digest {
			err = errors.New("it carries another program")
		}
		var at time.Time
		if err == nil {
			at, err = checkTimestamp(ctx, t, path, original+".tsr", p.TimestampCA)
		}
		if err != nil {
			return time.Time{}, fmt.Errorf("%s: %w", filepath.Base(original), err)
		}
		kinds[kind] = true
		if at.After(signed) {
			signed = at
		}
	}
	if !kinds[".deb"] || !kinds[".rpm"] {
		return time.Time{}, errors.New("Linux needs both a signed .deb and a signed .rpm")
	}
	return signed, nil
}

func checkTimestamp(ctx context.Context, t tools, path, reply, ca string) (time.Time, error) {
	if _, err := t.ok(ctx, "the time stamp is not valid", "openssl", "ts", "-verify", "-data", path, "-in", reply, "-CAfile", ca); err != nil {
		return time.Time{}, err
	}
	out, err := t.ok(ctx, "the time stamp could not be read", "openssl", "ts", "-reply", "-in", reply, "-text")
	if err != nil {
		return time.Time{}, err
	}
	return parseTime(field(out, "Time stamp:"), opensslTime, "Jan 2 15:04:05.999999999 2006 GMT")
}

// checkDeb verifies the signature inside the package, as nfpm writes it, and returns the program.
func checkDeb(ctx context.Context, t tools, data []byte, dir string, p *plan) ([]byte, error) {
	members, err := readAr(data)
	if err != nil {
		return nil, err
	}
	var signature, payload []byte
	var content string
	for _, m := range members {
		switch {
		case m.name == "_gpgorigin" && signature == nil:
			signature = m.data
		case strings.HasPrefix(m.name, "_"):
			return nil, errors.New("the package has an unexpected part")
		default:
			if signature != nil {
				return nil, errors.New("the package has parts after its signature")
			}
			payload = append(payload, m.data...)
			if strings.HasPrefix(m.name, "data.tar") {
				content = m.name
			}
		}
	}
	if signature == nil {
		return nil, errors.New("the package is not signed")
	}
	if len(members) != 4 || members[0].name != "debian-binary" || !strings.HasPrefix(members[1].name, "control.tar") || content != "data.tar.gz" {
		return nil, errors.New("the package is not laid out as expected")
	}
	if err = checkGPG(ctx, t, payload, signature, dir, p); err != nil {
		return nil, err
	}
	compressed, err := gzip.NewReader(bytes.NewReader(members[2].data))
	if err != nil {
		return nil, err
	}
	files := tar.NewReader(compressed)
	for {
		header, err := files.Next()
		if err != nil {
			return nil, errors.New("the package does not carry the program")
		}
		if filepath.Clean("/"+header.Name) == "/usr/bin/uteamup" {
			return io.ReadAll(io.LimitReader(files, maxProgram))
		}
	}
}

func checkGPG(ctx context.Context, t tools, payload, signature []byte, dir string, p *plan) error {
	home := filepath.Join(dir, "g")
	_ = os.RemoveAll(home)
	if err := os.Mkdir(home, 0o700); err != nil {
		return err
	}
	signaturePath, payloadPath := filepath.Join(dir, "signature"), filepath.Join(dir, "payload")
	if err := errors.Join(os.WriteFile(signaturePath, signature, 0o600), os.WriteFile(payloadPath, payload, 0o600)); err != nil {
		return err
	}
	if _, err := t.ok(ctx, "the public key could not be read", "gpg", "--homedir", home, "--batch", "--no-autostart", "--import", p.LinuxKey); err != nil {
		return err
	}
	out, err := t.ok(ctx, "the package signature is not valid", "gpg", "--homedir", home, "--batch", "--no-autostart", "--status-fd", "1", "--verify", signaturePath, payloadPath)
	if err != nil {
		return err
	}
	return gpgStatus(out, p)
}

// gpgStatus needs a good signature from the named key. GnuPG replaces GOODSIG with another word
// when the key is revoked or expired, but still prints VALIDSIG.
func gpgStatus(out string, p *plan) error {
	_, name, _ := strings.Cut(field(out, "[GNUPG:] GOODSIG "), " ")
	parts := strings.Fields(field(out, "[GNUPG:] VALIDSIG "))
	if name == "" || len(parts) == 0 {
		return errors.New("the package signature is not valid, or its key was revoked or expired")
	}
	if !strings.EqualFold(parts[len(parts)-1], strings.ReplaceAll(p.LinuxKeyName, " ", "")) {
		return errors.New("the package is signed with another key")
	}
	if name != p.Publisher && !strings.HasPrefix(name, p.Publisher+" <") && !strings.HasPrefix(name, p.Publisher+" (") {
		return errors.New("the package key belongs to another publisher")
	}
	return nil
}

func checkRPM(ctx context.Context, t tools, path, dir string, p *plan) ([]byte, error) {
	database := filepath.Join(dir, "rpm")
	_ = os.RemoveAll(database)
	if err := os.Mkdir(database, 0o700); err != nil {
		return nil, err
	}
	// The .deb check proves that linuxPublicKey is the named key. Only that key is trusted here.
	if _, err := t.ok(ctx, "the public key could not be read (rpm is needed)", "rpmkeys", "--dbpath", database, "--import", p.LinuxKey); err != nil {
		return nil, err
	}
	out, err := t.ok(ctx, "the package signature is not valid", "rpmkeys", "--dbpath", database, "--define", "_pkgverify_level all", "--checksig", path)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out, "signatures OK") {
		return nil, errors.New("the package is not signed")
	}
	target := filepath.Join(dir, "rpm-content")
	_ = os.RemoveAll(target)
	if err = os.Mkdir(target, 0o700); err != nil {
		return nil, err
	}
	if _, err = t.ok(ctx, "the package could not be opened", "bsdtar", "-xf", path, "-C", target, "*usr/bin/uteamup"); err != nil {
		return nil, err
	}
	return security.ReadFile(filepath.Join(target, "usr", "bin", "uteamup"), maxProgram)
}

type arMember struct {
	name string
	data []byte
}

func readAr(data []byte) ([]arMember, error) {
	broken := errors.New("the .deb is damaged")
	data, ok := bytes.CutPrefix(data, []byte("!<arch>\n"))
	if !ok {
		return nil, broken
	}
	var members []arMember
	for len(data) > 0 {
		if len(data) < 60 || string(data[58:60]) != "`\n" {
			return nil, broken
		}
		size, err := strconv.Atoi(strings.TrimSpace(string(data[48:58])))
		name := strings.TrimSuffix(strings.TrimSpace(string(data[:16])), "/")
		if data = data[60:]; err != nil || size < 0 || size > len(data) {
			return nil, broken
		}
		members = append(members, arMember{name, data[:size]})
		data = data[min(size+size%2, len(data)):]
	}
	return members, nil
}
