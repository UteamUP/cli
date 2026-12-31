package itagent

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	stateFile    = "enrollment"
	progressFile = "progress.json"
	statusFile   = "status.json"
	queueFile    = "queue"
	journalFile  = "update.json"
	lockName     = "lock"
	adminLock    = "admin.lock"
	maxStored    = 4 * 1024 * 1024
)

// ErrNotEnrolled means this server has no saved enrollment.
var ErrNotEnrolled = errors.New("this server is not enrolled")

// Store is the administrator-only directory holding the keys, the encrypted queue and status.
type Store struct{ dir string }

type progress struct {
	Sequence int64    `json:"sequence"`
	Reads    []string `json:"reads"`
	Approved bool     `json:"approved"`
}

// Status is what the running agent last recorded. It holds no readings and no keys.
type Status struct {
	Version     string     `json:"version"`
	State       string     `json:"state"`
	StartedAt   time.Time  `json:"startedAtUtc"`
	CheckedAt   time.Time  `json:"checkedAtUtc"`
	LastContact *time.Time `json:"lastContactUtc,omitempty"`
	Reads       []string   `json:"reads"`
	Waiting     int        `json:"waitingReadings"`
	Dropped     int        `json:"droppedReadings"`
	ClockOff    int64      `json:"clockOffSeconds,omitempty"`
	Problem     string     `json:"problem,omitempty"`
}

// OpenStore opens an existing directory, or creates it when create is set.
func OpenStore(dir string, create bool) (*Store, error) {
	if create {
		if err := createPrivateDir(dir); err != nil {
			return nil, fmt.Errorf("could not create the agent directory: %w", err)
		}
	}
	if err := checkPrivateDir(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotEnrolled
		}
		return nil, fmt.Errorf("the agent directory is not safe to use: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

func (s *Store) read(name string) ([]byte, error) {
	info, err := os.Lstat(s.path(name))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxStored {
		return nil, fmt.Errorf("%s is not a file this agent wrote", name)
	}
	return os.ReadFile(s.path(name))
}

// write replaces a file in one step, so a power cut leaves either the old or the new content.
func (s *Store) write(name string, data []byte) error {
	file, err := os.CreateTemp(s.dir, ".new-*") // 0600, and the directory itself is private
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), s.path(name))
}

func (s *Store) remove(name string) error {
	if err := os.Remove(s.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Store) readJSON(name string, value any) error {
	data, err := s.read(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func (s *Store) writeJSON(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.write(name, data)
}

// LoadState returns the enrollment, or ErrNotEnrolled.
func (s *Store) LoadState() (*State, error) {
	sealed, err := s.read(stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotEnrolled
	}
	if err != nil {
		return nil, err
	}
	data, err := unprotect(sealed)
	if err != nil {
		return nil, errors.New("the saved enrollment cannot be opened on this server")
	}
	defer clear(data)
	state := &State{}
	if err = json.Unmarshal(data, state); err != nil {
		return nil, errors.New("the saved enrollment is damaged")
	}
	return state, state.valid()
}

func (s *Store) saveState(state *State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	defer clear(data)
	sealed, err := protect(data)
	if err != nil {
		return err
	}
	return s.write(stateFile, sealed)
}

// LoadStatus returns the last recorded status.
func (s *Store) LoadStatus() (*Status, error) {
	status := &Status{}
	return status, s.readJSON(statusFile, status)
}

// The queue is one AES-256-GCM file bound to this enrollment. A damaged or copied queue
// does not open and is dropped rather than sent.
func (s *Store) loadQueue(state *State) []sample {
	sealed, err := s.read(queueFile)
	if err != nil {
		return nil
	}
	aead, err := newGCM(state.QueueKey)
	if err != nil || len(sealed) < aead.NonceSize() {
		return nil
	}
	data, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], []byte(state.queueScope()))
	if err != nil {
		return nil
	}
	defer clear(data)
	var queue []sample
	if json.Unmarshal(data, &queue) != nil {
		return nil
	}
	return queue
}

func (s *Store) saveQueue(state *State, queue []sample) error {
	if len(queue) == 0 {
		return s.remove(queueFile)
	}
	data, err := json.Marshal(queue)
	if err != nil {
		return err
	}
	defer clear(data)
	aead, err := newGCM(state.QueueKey)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	return s.write(queueFile, aead.Seal(nonce, nonce, data, []byte(state.queueScope())))
}

// queueScope leaves out the environment: waiting readings follow a move to another one.
func (s *State) queueScope() string {
	return "uteamup-agent-queue-v1/" + s.Tenant + "/" + s.Agent + "/" + s.Installation
}

// clear removes everything the agent wrote and then its directory if nothing else is in it.
func (s *Store) clear() error {
	names := []string{stateFile, queueFile, progressFile, statusFile, journalFile, allowlistFile, lockName, adminLock}
	leftovers, _ := filepath.Glob(s.path(".new-*"))
	for _, path := range leftovers {
		names = append(names, filepath.Base(path))
	}
	for _, name := range names {
		if err := s.remove(name); err != nil {
			return err
		}
	}
	return os.Remove(s.dir)
}
