// Command agent prepares server agent releases: it scans the packages, checks their native
// signatures and writes the signed release description that "uteamup it agent update", "uteamup
// it agent verify" and the UteamUP backend check. It runs on the release computer only and is
// not part of the shipped program. It uploads nothing and submits nothing to a vendor.
//
//	go run ./packaging/agent scan   --program dist/a/uteamup --version 6.7.0 --report scan.json
//	go run ./packaging/agent sign   --plan plan.json --key key.pem --version 6.7.0 --minimum 6.5.0 --rollout 10
//	go run ./packaging/agent revoke --release agent-release.json --key key.pem
//
// CLIGuidelines.md, "Server agent releases", has the whole procedure and the plan format.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/uteamup/cli/internal/itagent"
	"github.com/uteamup/cli/internal/security"
)

func main() {
	commands := map[string]func(context.Context, []string) error{"scan": runScan, "sign": runSign, "revoke": runRevoke}
	err := errors.New("use scan, sign or revoke")
	if len(os.Args) > 1 && commands[os.Args[1]] != nil {
		err = commands[os.Args[1]](context.Background(), os.Args[2:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func runScan(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("scan", flag.ExitOnError)
	program := flags.String("program", "", "Program file, after its native signature was added")
	version := flags.String("version", "", "Version of the program")
	report := flags.String("report", "", "Scan report to create or add to (JSON)")
	_ = flags.Parse(args)
	return scan(ctx, tools{run}, *program, *version, *report, time.Now().UTC().Truncate(time.Second))
}

func runSign(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("sign", flag.ExitOnError)
	planPath := flags.String("plan", "", "Release plan (JSON)")
	keyPath := flags.String("key", "", "Ed25519 private key (PKCS#8 PEM, owner-only file)")
	version := flags.String("version", "", "Version of the packages")
	minimum := flags.String("minimum", "", "Oldest version that may still run")
	rollout := flags.Int("rollout", 0, "Percent of servers that may install it now")
	days := flags.Int("days", 30, "Days until the description expires")
	out := flags.String("out", "agent-release.json", "File to write; the signature gets .sig added")
	_ = flags.Parse(args)

	plan, err := readPlan(*planPath)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	release := itagent.Release{Schema: 1, Version: *version, MinimumVersion: *minimum, RolloutPercent: *rollout,
		IssuedAt: now, ExpiresAt: now.AddDate(0, 0, *days)}
	if release.Packages, err = plan.packages(ctx, tools{run}, *version, now); err != nil {
		return err
	}
	// The key is read last, so nothing is signed or even unlocked for a package that fails.
	key, err := readKey(*keyPath)
	if err != nil {
		return err
	}
	return write(release, key, *out)
}

func runRevoke(_ context.Context, args []string) error {
	flags := flag.NewFlagSet("revoke", flag.ExitOnError)
	path := flags.String("release", "", "Release description to withdraw; its signature is read from the same name with .sig")
	keyPath := flags.String("key", "", "Ed25519 private key that signed it")
	days := flags.Int("days", 365, "Days until the withdrawal expires")
	out := flags.String("out", "agent-release-revoked.json", "File to write; the signature gets .sig added")
	_ = flags.Parse(args)

	manifest, err := security.ReadFile(*path, 256*1024)
	if err != nil {
		return err
	}
	signature, err := security.ReadFile(*path+".sig", 1024)
	if err != nil {
		return err
	}
	key, err := readKey(*keyPath)
	if err != nil {
		return err
	}
	release, err := itagent.WithdrawRelease(manifest, signature, key, time.Now().UTC().Truncate(time.Second), *days)
	if err != nil {
		return err
	}
	return write(*release, key, *out)
}

func readKey(path string) (ed25519.PrivateKey, error) {
	text, err := security.SecretFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, errors.New("the key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("the key could not be read")
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("the key is not Ed25519")
	}
	return key, nil
}

func write(release itagent.Release, key ed25519.PrivateKey, out string) error {
	manifest, signature, err := itagent.SignRelease(release, key)
	if err != nil {
		return err
	}
	if err = os.WriteFile(out, manifest, 0o644); err != nil {
		return err
	}
	if err = os.WriteFile(out+".sig", signature, 0o644); err != nil {
		return err
	}
	public := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	fmt.Printf("Wrote %s and %s.sig\n\nPublish these files before the release:\n", out, out)
	for _, p := range release.Packages {
		fmt.Printf("  %s/%s\n    %s\n    %s\n    %s\n", p.Platform, p.Arch, p.SBOM, p.Changes, p.Scan)
	}
	fmt.Printf("\nPublic key for UTEAMUP_AGENT_UPDATE_KEYS and ITAgents:Trust:PublicKey: %s\n", public)
	fmt.Printf("ITAgents:Trust:Releases:%s:Manifest is the base64 of %s, and :Signature is the content of %s.sig\n", release.Version, out, out)
	return nil
}
