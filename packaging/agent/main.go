// Command agent writes the signed release description that "uteamup it agent update" checks.
// It runs on the release computer only and is not part of the shipped program.
//
//	go run ./packaging/agent --key key.pem --version 6.7.0 --minimum 6.5.0 --rollout 10 \
//	  --out agent-release.json linux/amd64=dist/a/uteamup windows/amd64=dist/b/uteamup.exe
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/itagent"
	"github.com/uteamup/cli/internal/security"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {
	keyPath := flag.String("key", "", "Ed25519 private key (PKCS#8 PEM, owner-only file)")
	version := flag.String("version", "", "Version of the packages")
	minimum := flag.String("minimum", "", "Oldest version that may still run")
	rollout := flag.Int("rollout", 0, "Percent of servers that may install it now")
	days := flag.Int("days", 30, "Days until the description expires")
	out := flag.String("out", "agent-release.json", "File to write; the signature gets .sig added")
	flag.Parse()

	text, err := security.SecretFile(*keyPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return errors.New("the key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return errors.New("the key could not be read")
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return errors.New("the key is not Ed25519")
	}

	now := time.Now().UTC().Truncate(time.Second)
	release := itagent.Release{Schema: 1, Version: *version, MinimumVersion: *minimum, RolloutPercent: *rollout,
		IssuedAt: now, ExpiresAt: now.AddDate(0, 0, *days)}
	for _, arg := range flag.Args() {
		target, path, ok := strings.Cut(arg, "=")
		platform, arch, ok2 := strings.Cut(target, "/")
		if !ok || !ok2 {
			return fmt.Errorf("%q must look like linux/amd64=path", arg)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		release.Packages = append(release.Packages, itagent.Package{Platform: platform, Arch: arch, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))})
	}
	manifest, signature, err := itagent.SignRelease(release, key)
	if err != nil {
		return err
	}
	if err = os.WriteFile(*out, manifest, 0o644); err != nil {
		return err
	}
	if err = os.WriteFile(*out+".sig", signature, 0o644); err != nil {
		return err
	}
	fmt.Println("Public key for UTEAMUP_AGENT_UPDATE_KEYS:", base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
	return nil
}
