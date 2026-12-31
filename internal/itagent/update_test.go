//go:build !windows

package itagent

import (
	"context"
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeServices plays the service manager and, when started, the agent's first report.
type fakeServices struct {
	t       *testing.T
	store   *Store
	program string
	on      bool
	calls   []string
	broken  string // content of a program that starts but never reports
}

func (f *fakeServices) supported() error     { return nil }
func (f *fakeServices) install(string) error { return nil }
func (f *fakeServices) uninstall() error {
	f.on = false
	f.calls = append(f.calls, "uninstall")
	return nil
}
func (f *fakeServices) stop() error { f.on = false; f.calls = append(f.calls, "stop"); return nil }
func (f *fakeServices) state() string {
	if f.on {
		return running
	}
	return stopped
}

func (f *fakeServices) start() error {
	f.on, f.calls = true, append(f.calls, "start")
	content, err := os.ReadFile(f.program)
	if err != nil {
		return err
	}
	if string(content) == f.broken {
		return nil
	}
	now := time.Now().Add(time.Millisecond)
	return f.store.writeJSON(statusFile, Status{Version: string(content), State: "connected", CheckedAt: now, LastContact: &now})
}

type updateRig struct {
	*host
	store    *Store
	services *fakeServices
	key      ed25519.PrivateKey
	dir      string
}

func newUpdateRig(t *testing.T) *updateRig {
	t.Helper()
	b := newBackend(t)
	store, _ := enrolled(t, b)
	dir := t.TempDir()
	program := filepath.Join(dir, "installed")
	must(t, os.WriteFile(program, []byte(testVersion), 0o755))
	// An ephemeral key. The real one never touches this repository.
	public, private, err := ed25519.GenerateKey(nil)
	must(t, err)
	services := &fakeServices{t: t, store: store, program: program}
	must(t, services.start())
	services.calls = nil
	h := &host{stateDir: store.dir, program: program, services: services, keys: []ed25519.PublicKey{public}, healthWait: 300 * time.Millisecond,
		check: func(_ context.Context, path string) (string, error) {
			data, err := os.ReadFile(path)
			return string(data), err
		}}
	return &updateRig{h, store, services, private, dir}
}

func (r *updateRig) try(t *testing.T, version string, change func(*Release)) (*UpdateResult, error) {
	t.Helper()
	program := filepath.Join(r.dir, "package")
	must(t, os.WriteFile(program, []byte(version), 0o600))
	digest, err := fileDigest(program)
	must(t, err)
	release := Release{Schema: 1, Version: version, MinimumVersion: "6.0.0", IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
		RolloutPercent: 100, Packages: []Package{testPackage(runtime.GOOS, runtime.GOARCH, digest, int64(len(version)))}}
	if change != nil {
		change(&release)
	}
	manifest, signature, err := SignRelease(release, r.key)
	must(t, err)
	path := filepath.Join(r.dir, "release.json")
	must(t, os.WriteFile(path, manifest, 0o600))
	must(t, os.WriteFile(path+".sig", signature, 0o600))
	return r.update(t.Context(), program, path, path+".sig")
}

func (r *updateRig) installed(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(r.program)
	must(t, err)
	return string(data)
}

func TestSignedUpdateInstalls(t *testing.T) {
	r := newUpdateRig(t)
	result, err := r.try(t, "6.8.0", func(rel *Release) { rel.MinimumVersion = "6.5.0" })
	must(t, err)
	state, err := r.store.LoadState()
	must(t, err)
	if result.Outcome != "installed" || r.installed(t) != "6.8.0" || state.MinimumVersion != "6.5.0" || strings.Join(r.services.calls, " ") != "stop start" {
		t.Fatalf("%+v %v %+v", result, r.services.calls, state.MinimumVersion)
	}
}

func TestUpdateRefusals(t *testing.T) {
	r := newUpdateRig(t)
	expect := func(name string, version string, change func(*Release)) {
		t.Helper()
		if result, err := r.try(t, version, change); err == nil {
			t.Errorf("%s accepted: %+v", name, result)
		}
	}
	expect("older version", "6.6.0", nil)
	expect("expired", "6.8.0", func(rel *Release) {
		rel.IssuedAt, rel.ExpiresAt = time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)
	})
	expect("changed package", "6.8.0", func(rel *Release) { rel.Packages[0].SHA256 = strings.Repeat("0", 64) })
	expect("wrong size", "6.8.0", func(rel *Release) { rel.Packages[0].Size++ })
	expect("other processor", "6.8.0", func(rel *Release) {
		rel.Packages[0].Arch = map[string]string{"amd64": "arm64", "arm64": "amd64"}[runtime.GOARCH]
	})
	expect("revoked", "6.8.0", func(rel *Release) { rel.Packages[0].Revoked = true })
	expect("revoked and already installed", testVersion, func(rel *Release) { rel.Packages[0].Revoked = true })
	r.check = func(context.Context, string) (string, error) { return "", errors.New("crash") }
	expect("does not start", "6.8.0", nil)
	r.check = func(context.Context, string) (string, error) { return "6.8.0", nil }

	_, other, err := ed25519.GenerateKey(nil)
	must(t, err)
	good := r.key
	r.key = other
	expect("foreign signature", "6.8.0", nil)
	r.key = good
	r.keys = nil
	expect("build without a key", "6.8.0", nil)

	if len(r.services.calls) != 0 || r.installed(t) != testVersion {
		t.Fatalf("a refused update touched the service: %v", r.services.calls)
	}
	if _, err := os.Stat(r.program + ".new"); !os.IsNotExist(err) {
		t.Error("the refused package was left behind")
	}
}

func TestRolloutGroupsAndWithdrawnVersion(t *testing.T) {
	r := newUpdateRig(t)
	result, err := r.try(t, "6.8.0", func(rel *Release) { rel.RolloutPercent = 0 })
	must(t, err)
	if result.Outcome != "later" || r.installed(t) != testVersion {
		t.Fatalf("%+v", result)
	}
	result, err = r.try(t, "6.8.0", func(rel *Release) { rel.RolloutPercent, rel.MinimumVersion = 0, "6.8.0" })
	must(t, err)
	if result.Outcome != "installed" {
		t.Fatalf("a withdrawn version waited: %+v", result)
	}
	if _, err = r.try(t, "6.9.0", func(rel *Release) { rel.IssuedAt = time.Now().Add(-30 * time.Minute) }); err == nil {
		t.Fatal("an older release description was replayed")
	}
	counts := 0
	for range 2000 {
		if rolloutGroup("6.8.0", newGUID()) < 10 {
			counts++
		}
	}
	if counts < 120 || counts > 280 {
		t.Fatalf("10%% rollout reached %d of 2000", counts)
	}
}

func TestBrokenUpdateGoesBack(t *testing.T) {
	r := newUpdateRig(t)
	r.services.broken = "6.8.0"
	if _, err := r.try(t, "6.8.0", nil); err == nil || !strings.Contains(err.Error(), "6.7.0 is running again") {
		t.Fatalf("error: %v", err)
	}
	if r.installed(t) != testVersion || !r.services.on {
		t.Fatalf("installed %s", r.installed(t))
	}
	if _, err := os.Stat(r.store.path(journalFile)); !os.IsNotExist(err) {
		t.Error("the update is still marked as unfinished")
	}

	// Going back to a withdrawn version is worse than standing still.
	if _, err := r.try(t, "6.8.0", func(rel *Release) { rel.MinimumVersion = "6.8.0" }); err == nil || !strings.Contains(err.Error(), "withdrawn") {
		t.Fatalf("error: %v", err)
	}
	if r.services.on {
		t.Fatal("a withdrawn version is running")
	}
}

func TestInterruptedUpdateIsLimited(t *testing.T) {
	r := newUpdateRig(t)
	must(t, r.store.writeJSON(journalFile, journal{From: testVersion, To: "6.8.0"}))
	for i := range maxStartAttempts {
		if err := r.store.resumeUpdate("6.8.0"); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	// The test program has no previous version next to it, so going back must fail loudly.
	if err := r.store.resumeUpdate("6.8.0"); err == nil {
		t.Fatal("kept restarting a version that never works")
	}
	must(t, r.store.resumeUpdate(testVersion))
	if _, err := os.Stat(r.store.path(journalFile)); !os.IsNotExist(err) {
		t.Fatal("the old version did not clear the unfinished update")
	}
}

func TestReportNeverGuessesHealthy(t *testing.T) {
	r := newUpdateRig(t)
	report, err := r.report(time.Now())
	must(t, err)
	if report.State != "connected" || report.Installation == "" || report.KeyGeneration == "" {
		t.Fatalf("%+v", report)
	}
	if late, _ := r.report(time.Now().Add(time.Hour)); late.State != "unknown" {
		t.Fatalf("an old report counts as current: %+v", late)
	}
	must(t, r.services.stop())
	if down, _ := r.report(time.Now()); down.State != "unknown" {
		t.Fatalf("a stopped service counts as connected: %+v", down)
	}
}

func TestRemoveDeletesEverything(t *testing.T) {
	r := newUpdateRig(t)
	must(t, r.store.write(queueFile, []byte("x")))
	must(t, r.remove())
	for _, path := range []string{r.stateDir, r.program} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s is still there", path)
		}
	}
}
