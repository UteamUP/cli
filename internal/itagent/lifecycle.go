package itagent

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxStartAttempts = 3

// ErrNotAdmin is returned before any change when the caller may not manage services.
var ErrNotAdmin = errors.New("administrator access is needed. " + adminHint)

// serviceManager is the operating system's own service control.
type serviceManager interface {
	// supported fails before enrollment on a server the agent cannot run on.
	supported() error
	install(program string) error
	start() error
	stop() error
	uninstall() error
	// state is running, stopped, "not installed" or unknown.
	state() string
}

type host struct {
	stateDir, program string
	services          serviceManager
	keys              []ed25519.PublicKey
	check             func(ctx context.Context, program string) (string, error)
	healthWait        time.Duration
}

func defaultHost() (*host, error) {
	if !isAdmin() {
		return nil, ErrNotAdmin
	}
	stateDir, program, err := defaultPaths()
	if err != nil {
		return nil, err
	}
	return &host{stateDir: stateDir, program: program, services: newServiceManager(), keys: trustedKeys(),
		check: checkProgram, healthWait: 4 * time.Minute}, nil
}

// StateDir is where the installed service keeps its data.
func StateDir() (string, error) {
	dir, _, err := defaultPaths()
	return dir, err
}

func (h *host) lock() (*Store, func(), error) {
	store, err := OpenStore(h.stateDir, false)
	if err != nil {
		return nil, nil, err
	}
	unlock, err := lockFile(store.path(adminLock))
	if err != nil {
		return nil, nil, errors.New("another \"uteamup it agent\" command is running")
	}
	return store, unlock, nil
}

// Enroll installs the agent, registers it with the setup code and starts the service.
// When the service fails after registration, both the enrollment and the error are returned.
func Enroll(ctx context.Context, o EnrollOptions) (*Enrollment, error) {
	h, err := defaultHost()
	if err != nil {
		return nil, err
	}
	if err = o.CheckEnroll(); err != nil {
		return nil, err
	}
	if err = h.services.supported(); err != nil {
		return nil, err
	}
	if store, err := OpenStore(h.stateDir, false); err == nil {
		if _, err = store.LoadState(); !errors.Is(err, ErrNotEnrolled) {
			return nil, errors.New("this server already has an enrollment. Run \"uteamup it agent status\", or remove it first")
		}
	} else if !errors.Is(err, ErrNotEnrolled) {
		return nil, err
	}
	if _, err = OpenStore(h.stateDir, true); err != nil {
		return nil, err
	}
	store, unlock, err := h.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	// The service runs its own copy. A Homebrew or user-owned program must not run as administrator.
	if err = installProgram(self, h.program); err != nil {
		return nil, fmt.Errorf("could not install the agent: %w", err)
	}
	result, err := enroll(ctx, store, o, nil)
	if err != nil {
		h.deleteProgram()
		return nil, err
	}
	if err = h.services.install(h.program); err == nil {
		err = h.services.start()
	}
	if err != nil {
		return result, fmt.Errorf("the server is registered but the service did not start: %w", err)
	}
	return result, nil
}

func installProgram(from, to string) error {
	if err := createProgramDir(filepath.Dir(to)); err != nil {
		return err
	}
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	digest, err := fileDigest(from)
	if err != nil {
		return err
	}
	staged := to + ".new"
	if err = (Package{SHA256: digest, Size: info.Size()}).stage(from, staged); err != nil {
		return err
	}
	return os.Rename(staged, to)
}

func (h *host) deleteProgram() {
	for _, suffix := range []string{"", ".new", ".previous", ".failed"} {
		_ = os.Remove(h.program + suffix)
	}
	_ = os.Remove(filepath.Dir(h.program)) // only succeeds when empty
}

// Report is what "status" shows. Every gap is spelled out, none of them means healthy.
type Report struct {
	Name           string     `json:"name"`
	Tenant         string     `json:"tenantGuid"`
	Agent          string     `json:"agentGuid"`
	Installation   string     `json:"installationGuid"`
	KeyGeneration  string     `json:"keyGenerationGuid"`
	KeyStorage     string     `json:"keyStorage"`
	APIOrigin      string     `json:"apiOrigin"`
	Certificate    time.Time  `json:"certificateExpiresAtUtc"`
	MinimumVersion string     `json:"minimumVersion,omitempty"`
	Service        string     `json:"service"`
	Version        string     `json:"version"`
	State          string     `json:"state"`
	CheckedAt      *time.Time `json:"checkedAtUtc,omitempty"`
	LastContact    *time.Time `json:"lastContactUtc,omitempty"`
	Reads          []string   `json:"reads"`
	Waiting        int        `json:"waitingReadings"`
	Dropped        int        `json:"droppedReadings"`
	ClockOff       int64      `json:"clockOffSeconds,omitempty"`
	Problem        string     `json:"problem,omitempty"`
}

// GetReport reads the local enrollment and the service state. It makes no network request.
func GetReport() (*Report, error) {
	h, err := defaultHost()
	if err != nil {
		return nil, err
	}
	return h.report(time.Now())
}

func (h *host) report(now time.Time) (*Report, error) {
	store, err := OpenStore(h.stateDir, false)
	if err != nil {
		return nil, err
	}
	state, err := store.LoadState()
	if err != nil {
		return nil, err
	}
	r := &Report{Name: state.Name, Tenant: state.Tenant, Agent: state.Agent, Installation: state.Installation,
		KeyGeneration: state.KeyGeneration, KeyStorage: keyStorage, APIOrigin: state.Origin,
		Certificate: state.certificateExpires().UTC(), MinimumVersion: state.MinimumVersion,
		Version: state.Version, Service: h.services.state(), State: "unknown", Reads: []string{}}
	status, err := store.LoadStatus()
	if err != nil {
		r.Problem = "the agent has not reported yet"
		return r, nil
	}
	r.State, r.CheckedAt, r.LastContact, r.Waiting = status.State, &status.CheckedAt, status.LastContact, status.Waiting
	r.Dropped, r.ClockOff, r.Problem = status.Dropped, status.ClockOff, status.Problem
	if status.Reads != nil {
		r.Reads = status.Reads
	}
	if status.State != "stopped" && (r.Service != running || now.Sub(status.CheckedAt) > 10*time.Minute) {
		r.State, r.Problem = "unknown", "the agent is not running, so its last report is out of date"
	}
	return r, nil
}

// Remove stops the service and deletes the program, the keys and every waiting reading.
func Remove() error {
	h, err := defaultHost()
	if err != nil {
		return err
	}
	return h.remove()
}

func (h *host) remove() error {
	store, unlock, err := h.lock()
	if errors.Is(err, ErrNotEnrolled) {
		// Finish an earlier removal or enrollment that stopped halfway.
		if err = h.services.uninstall(); err == nil {
			h.deleteProgram()
		}
		return err
	}
	if err != nil {
		return err
	}
	err = h.services.uninstall()
	unlock()
	if err != nil {
		return fmt.Errorf("the service could not be removed, so nothing was deleted: %w", err)
	}
	h.deleteProgram()
	return store.clear()
}

type journal struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Attempts int    `json:"attempts"`
}

// UpdateResult says what happened to an update.
type UpdateResult struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Outcome is installed, current or later.
	Outcome string `json:"outcome"`
	Detail  string `json:"detail,omitempty"`
}

// Update installs a signed package and goes back by itself when the new version does not work.
func Update(ctx context.Context, program, manifest, signature string) (*UpdateResult, error) {
	h, err := defaultHost()
	if err != nil {
		return nil, err
	}
	return h.update(ctx, program, manifest, signature)
}

func (h *host) update(ctx context.Context, program, manifestPath, signaturePath string) (*UpdateResult, error) {
	store, unlock, err := h.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	state, err := store.LoadState()
	if err != nil {
		return nil, err
	}
	manifest, err := readLimited(manifestPath, maxReleaseBytes)
	if err != nil {
		return nil, err
	}
	signature, err := readLimited(signaturePath, 1024)
	if err != nil {
		return nil, err
	}
	release, err := verifyRelease(manifest, signature, h.keys, time.Now())
	if err != nil {
		return nil, err
	}
	if release.IssuedAt.Before(state.LastRelease) {
		return nil, errors.New("a newer release description was already used on this server")
	}
	result := &UpdateResult{From: state.Version, To: release.Version}
	if release.Version == state.Version {
		result.Outcome = "current"
		return result, nil
	}
	if versionLess(release.Version, state.Version) || state.MinimumVersion != "" && versionLess(release.Version, state.MinimumVersion) {
		return nil, fmt.Errorf("version %s is older than allowed on this server", release.Version)
	}
	// A withdrawn version does not wait for its turn.
	withdrawn := versionLess(state.Version, release.MinimumVersion)
	if group := rolloutGroup(release.Version, state.Installation); !withdrawn && group >= release.RolloutPercent {
		result.Outcome = "later"
		result.Detail = fmt.Sprintf("version %s goes to %d%% of servers now. This server is included from %d%%", release.Version, release.RolloutPercent, group+1)
		return result, nil
	}
	pkg, err := release.find(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	staged := h.program + ".new"
	if err = pkg.stage(program, staged); err != nil {
		return nil, err
	}
	defer os.Remove(staged)
	if version, err := h.check(ctx, staged); err != nil || version != release.Version {
		return nil, errors.New("the new version does not start on this server. Nothing was changed")
	}

	before, _ := store.LoadStatus()
	connected := before.State == "connected" && time.Since(before.CheckedAt) < 10*time.Minute
	if err = h.services.stop(); err != nil {
		return nil, fmt.Errorf("the service did not stop, so nothing was changed: %w", err)
	}
	// Reload: the service may have recorded a move or a pinned key until the moment it stopped.
	if state, err = store.LoadState(); err == nil {
		state.LastRelease = release.IssuedAt
		if state.MinimumVersion == "" || versionLess(state.MinimumVersion, release.MinimumVersion) {
			state.MinimumVersion = release.MinimumVersion
		}
		err = store.saveState(state)
	}
	if err == nil {
		err = store.writeJSON(journalFile, journal{From: result.From, To: release.Version})
	}
	if err == nil {
		err = swapPrograms(h.program, staged)
	}
	if err != nil {
		_ = store.remove(journalFile)
		return nil, errors.Join(errors.New("the update was not installed"), err, h.services.start())
	}
	started := time.Now()
	if err = h.services.start(); err == nil {
		err = h.waitHealthy(ctx, store, release.Version, started, connected)
	}
	if err == nil {
		result.Outcome = "installed"
		return result, nil
	}
	return nil, h.rollBack(store, result.From, state.MinimumVersion, err)
}

func (h *host) waitHealthy(ctx context.Context, store *Store, version string, started time.Time, connected bool) error {
	deadline := time.Now().Add(h.healthWait)
	for time.Now().Before(deadline) {
		status, err := store.LoadStatus()
		if err == nil && status.Version == version && status.CheckedAt.After(started) {
			if status.State == "stopped" {
				return errors.New(status.Problem)
			}
			if !connected || status.LastContact != nil && status.LastContact.After(started) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(time.Second, h.healthWait/10)):
		}
	}
	return errors.New("the new version did not report in time")
}

func (h *host) rollBack(store *Store, previous, minimum string, cause error) error {
	if err := h.services.stop(); err != nil {
		return errors.Join(errors.New("the update failed and the service did not stop"), cause, err)
	}
	if versionLess(previous, minimum) {
		return fmt.Errorf("the update failed (%w). Version %s is withdrawn, so the agent stays stopped", cause, previous)
	}
	err := restoreProgram(h.program)
	if err == nil {
		err = store.remove(journalFile)
	}
	if err == nil {
		err = h.services.start()
	}
	if err != nil {
		return errors.Join(errors.New("the update failed and the previous version did not return"), cause, err)
	}
	return fmt.Errorf("the update failed and version %s is running again: %w", previous, cause)
}

func swapPrograms(program, staged string) error {
	previous := program + ".previous"
	_ = os.Remove(previous)
	if err := os.Rename(program, previous); err != nil {
		return err
	}
	if err := os.Rename(staged, program); err != nil {
		return errors.Join(err, os.Rename(previous, program))
	}
	return nil
}

func restoreProgram(program string) error {
	if _, err := os.Stat(program + ".previous"); err != nil {
		return err
	}
	_ = os.Remove(program + ".failed")
	if err := os.Rename(program, program+".failed"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(program+".previous", program); err != nil {
		return err
	}
	_ = os.Remove(program + ".failed") // still in use on Windows until the process ends
	return nil
}

// resumeUpdate runs at every service start. If a new version keeps dying before it completes
// a round, for example after a power cut during the update, the service restores the old one.
func (s *Store) resumeUpdate(version string) error {
	var j journal
	if err := s.readJSON(journalFile, &j); err != nil {
		return nil
	}
	if j.To != version {
		return s.remove(journalFile)
	}
	if j.Attempts++; j.Attempts <= maxStartAttempts {
		return s.writeJSON(journalFile, j)
	}
	state, err := s.LoadState()
	if err != nil || versionLess(j.From, state.MinimumVersion) {
		return errTooOld
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if err = restoreProgram(program); err != nil {
		return err
	}
	return fmt.Errorf("version %s did not work, going back to %s", j.To, j.From)
}

func (s *Store) finishUpdate(version string) error {
	var j journal
	if err := s.readJSON(journalFile, &j); err != nil || j.To != version {
		return nil
	}
	return s.remove(journalFile)
}

// Check opens the enrollment without using it. An update runs it in the new program first.
func Check() error {
	dir, err := StateDir()
	if err != nil {
		return err
	}
	store, err := OpenStore(dir, false)
	if err != nil {
		return err
	}
	state, err := store.LoadState()
	if err != nil {
		return err
	}
	if _, _, err = state.publicKeys(); err != nil {
		return err
	}
	_, err = state.tlsCertificate()
	return err
}

// checkProgram starts a program whose signature was already verified.
func checkProgram(ctx context.Context, program string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, program, "it", "agent", "check").Output()
	return strings.TrimSpace(string(out)), err
}
