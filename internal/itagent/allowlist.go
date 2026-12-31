package itagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

const (
	allowlistFile      = "allowlist.json"
	maxAllowedCommands = 64
	maxAllowedSeconds  = 300
	maxAllowedOutput   = 65536
)

var (
	commandName   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,47}$`)
	commandDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// CommandRuntimes are the runtimes a listed command may name.
	CommandRuntimes = []string{"powershell", "cmd", "bat", "bash", "sh", "zsh", "python", "program"}
)

// AllowedCommand is one command an administrator listed on this server. Nothing runs it yet.
type AllowedCommand struct {
	Name           string `json:"name"`
	Version        int64  `json:"version"`
	SHA256         string `json:"sha256"`
	RegisteredBy   string `json:"registeredByGuid"`
	PolicySHA256   string `json:"policySha256"`
	Runtime        string `json:"runtime"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
	MaxOutputBytes int    `json:"maxOutputBytes"`
	// Parameters stays empty until typed parameters can be registered.
	Parameters []json.RawMessage `json:"parameters"`
}

// Allowlist is the list kept on this server. Sequence grows on every change.
type Allowlist struct {
	Sequence int64            `json:"sequence"`
	Commands []AllowedCommand `json:"commands"`
}

func (c *AllowedCommand) check() error {
	if !commandName.MatchString(c.Name) {
		return errors.New("--name must start with a letter and have at most 48 letters, digits or _")
	}
	if !slices.Contains(CommandRuntimes, c.Runtime) {
		return fmt.Errorf("--runtime must be one of %s", strings.Join(CommandRuntimes, ", "))
	}
	if !commandDigest.MatchString(c.SHA256) {
		return errors.New("--sha256 must be 64 lowercase hex characters")
	}
	if !commandDigest.MatchString(c.PolicySHA256) {
		return errors.New("--policy-sha256 must be 64 lowercase hex characters")
	}
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > maxAllowedSeconds {
		return fmt.Errorf("--timeout must be 1 to %d seconds", maxAllowedSeconds)
	}
	if c.MaxOutputBytes < 1 || c.MaxOutputBytes > maxAllowedOutput {
		return fmt.Errorf("--max-output must be 1 to %d bytes", maxAllowedOutput)
	}
	guid, err := ParseGUID(c.RegisteredBy)
	if err != nil {
		return fmt.Errorf("--registered-by %w", err)
	}
	c.RegisteredBy = guid
	return nil
}

// Allow adds a command to the list on this server, or replaces it with a higher version.
// It needs an administrator and an enrollment, and uses no network.
func Allow(command AllowedCommand) (*Allowlist, error) {
	if err := command.check(); err != nil {
		return nil, err
	}
	h, err := defaultHost()
	if err != nil {
		return nil, err
	}
	return h.allow(command)
}

func (h *host) allow(command AllowedCommand) (*Allowlist, error) {
	if err := command.check(); err != nil {
		return nil, err
	}
	// The lock covers reading and writing, so two administrators cannot overwrite each other.
	store, unlock, err := h.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if _, err = store.LoadState(); err != nil {
		return nil, err
	}
	list, err := store.loadAllowlist()
	if err != nil {
		return nil, err
	}
	command.Version, command.Parameters = 1, []json.RawMessage{}
	at := slices.IndexFunc(list.Commands, func(c AllowedCommand) bool { return strings.EqualFold(c.Name, command.Name) })
	if at >= 0 {
		command.Version = list.Commands[at].Version + 1
		list.Commands[at] = command
	} else {
		if len(list.Commands) >= maxAllowedCommands {
			return nil, fmt.Errorf("the list is full: at most %d commands", maxAllowedCommands)
		}
		list.Commands = append(list.Commands, command)
	}
	list.Sequence++
	return list, store.writeJSON(allowlistFile, list)
}

// loadAllowlist returns an empty list if none was saved. A damaged list is an error: starting
// over would make the sequence go back.
func (s *Store) loadAllowlist() (*Allowlist, error) {
	list := &Allowlist{}
	err := s.readJSON(allowlistFile, list)
	if errors.Is(err, fs.ErrNotExist) {
		return &Allowlist{Commands: []AllowedCommand{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the saved command list cannot be read: %w", err)
	}
	valid := list.Sequence > 0 && len(list.Commands) <= maxAllowedCommands
	for i := range list.Commands {
		valid = valid && list.Commands[i].Version > 0 && list.Commands[i].check() == nil
	}
	if !valid {
		return nil, errors.New("the saved command list is damaged")
	}
	return list, nil
}
