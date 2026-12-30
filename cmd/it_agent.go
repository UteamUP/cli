package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

const (
	maxITAllowlistCommands = 64
	minITTimeoutSeconds    = 1
	maxITTimeoutSeconds    = 300
	minITOutputBytes       = 1
	maxITOutputBytes       = 65536
)

var (
	itAllowName           string
	itAllowRuntime        string
	itAllowSHA256         string
	itAllowPolicySHA256   string
	itAllowTimeoutSeconds int
	itAllowMaxOutputBytes int
	itAllowRegisteredBy   string
	itAllowStorePath      string

	itCommandNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,47}$`)
	itAllowedRuntimes    = map[string]bool{
		"powershell": true,
		"cmd":        true,
		"bat":        true,
		"bash":       true,
		"sh":         true,
		"zsh":        true,
		"python":     true,
		"program":    true,
	}
)

// LocalAllowlistCommand represents a single P90 command entry in the local host allowlist.
type LocalAllowlistCommand struct {
	Name             string               `json:"name"`
	Version          int                  `json:"version"`
	SHA256           string               `json:"sha256"`
	RegisteredByGUID string               `json:"registeredByGuid"`
	PolicySHA256     string               `json:"policySha256"`
	Runtime          string               `json:"runtime"`
	TimeoutSeconds   int                  `json:"timeoutSeconds"`
	MaxOutputBytes   int                  `json:"maxOutputBytes"`
	Parameters       []ITCommandParameter `json:"parameters"`
}

// LocalAllowlistStore represents the local-only P90 host allowlist file.
type LocalAllowlistStore struct {
	Sequence int64                   `json:"sequence"`
	Commands []LocalAllowlistCommand `json:"commands"`
}

// itAgentCmd is the root for P69/P90 agent commands; P69 (UTE-6853) attaches enroll/status/update/remove.
var itAgentCmd = &cobra.Command{
	Use:   "agent",
	Short: "Manage local IT Management host agent",
	Long:  `Manage the local IT Management host agent and its local-only command allowlist.`,
}

var itAgentAllowCmd = &cobra.Command{
	Use:   "allow",
	Short: "Manage the local-only host command allowlist",
}

var itAgentAllowAddCmd = &cobra.Command{
	Use:   "add",
	Short: "Add or update a command in the local-only host allowlist (no network)",
	RunE:  runITAgentAllowAdd,
}

func init() {
	itAgentCmd.AddCommand(itAgentAllowCmd)
	itAgentAllowCmd.AddCommand(itAgentAllowAddCmd)

	itAgentAllowAddCmd.Flags().StringVar(&itAllowName, "name", "", "Command name ([A-Za-z][A-Za-z0-9_]{0,47}, required)")
	itAgentAllowAddCmd.Flags().StringVar(&itAllowRuntime, "runtime", "", "Runtime (powershell|cmd|bat|bash|sh|zsh|python|program, required)")
	itAgentAllowAddCmd.Flags().StringVar(&itAllowSHA256, "sha256", "", "Command SHA-256 (64 lowercase hex chars, required)")
	itAgentAllowAddCmd.Flags().StringVar(&itAllowPolicySHA256, "policy-sha256", "", "Local policy SHA-256 (64 lowercase hex chars, required)")
	itAgentAllowAddCmd.Flags().IntVar(&itAllowTimeoutSeconds, "timeout", 60, "Timeout in seconds (1..300)")
	itAgentAllowAddCmd.Flags().IntVar(&itAllowMaxOutputBytes, "max-output", 65536, "Max output bytes (1..65536)")
	itAgentAllowAddCmd.Flags().StringVar(&itAllowRegisteredBy, "registered-by", "", "Locally authenticated IT admin GUID (required)")
	itAgentAllowAddCmd.Flags().StringVar(&itAllowStorePath, "store", "", "Path to local allowlist JSON file (defaults to ~/.uteamup/it-agent-allowlist.json)")

	_ = itAgentAllowAddCmd.MarkFlagRequired("name")
	_ = itAgentAllowAddCmd.MarkFlagRequired("runtime")
	_ = itAgentAllowAddCmd.MarkFlagRequired("sha256")
	_ = itAgentAllowAddCmd.MarkFlagRequired("policy-sha256")
	_ = itAgentAllowAddCmd.MarkFlagRequired("registered-by")
}

func defaultITAllowlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to resolve home directory: %w", err)
	}
	return filepath.Join(home, ".uteamup", "it-agent-allowlist.json"), nil
}

func runITAgentAllowAdd(cmd *cobra.Command, args []string) error {
	name := strings.TrimSpace(itAllowName)
	runtimeVal := strings.TrimSpace(itAllowRuntime)
	sha256Hex := strings.TrimSpace(itAllowSHA256)
	policySHA256Hex := strings.TrimSpace(itAllowPolicySHA256)
	registeredBy := strings.TrimSpace(itAllowRegisteredBy)

	if !itCommandNamePattern.MatchString(name) {
		return fmt.Errorf("invalid --name %q: must match [A-Za-z][A-Za-z0-9_]{0,47}", itAllowName)
	}
	if !itAllowedRuntimes[runtimeVal] {
		return fmt.Errorf("invalid --runtime %q: must be one of powershell, cmd, bat, bash, sh, zsh, python, program", itAllowRuntime)
	}
	if !itSHA256Pattern.MatchString(sha256Hex) {
		return fmt.Errorf("invalid --sha256: must be 64 lowercase hex characters")
	}
	if !itSHA256Pattern.MatchString(policySHA256Hex) {
		return fmt.Errorf("invalid --policy-sha256: must be 64 lowercase hex characters")
	}
	if !tenantGUIDPattern.MatchString(registeredBy) {
		return fmt.Errorf("invalid --registered-by GUID: %q", itAllowRegisteredBy)
	}
	if itAllowTimeoutSeconds < minITTimeoutSeconds || itAllowTimeoutSeconds > maxITTimeoutSeconds {
		return fmt.Errorf("invalid --timeout %d: must be between %d and %d", itAllowTimeoutSeconds, minITTimeoutSeconds, maxITTimeoutSeconds)
	}
	if itAllowMaxOutputBytes < minITOutputBytes || itAllowMaxOutputBytes > maxITOutputBytes {
		return fmt.Errorf("invalid --max-output %d: must be between %d and %d", itAllowMaxOutputBytes, minITOutputBytes, maxITOutputBytes)
	}

	storePath := strings.TrimSpace(itAllowStorePath)
	if storePath == "" {
		var err error
		storePath, err = defaultITAllowlistPath()
		if err != nil {
			return err
		}
	}

	var store LocalAllowlistStore
	if data, err := os.ReadFile(storePath); err == nil {
		if len(data) > 0 {
			if err := json.Unmarshal(data, &store); err != nil {
				return fmt.Errorf("failed to parse local allowlist %s: %w", storePath, err)
			}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to read local allowlist %s: %w", storePath, err)
	}

	updated := false
	for i := range store.Commands {
		if strings.EqualFold(store.Commands[i].Name, name) {
			store.Commands[i].Version++
			store.Commands[i].SHA256 = sha256Hex
			store.Commands[i].PolicySHA256 = policySHA256Hex
			store.Commands[i].RegisteredByGUID = registeredBy
			store.Commands[i].Runtime = runtimeVal
			store.Commands[i].TimeoutSeconds = itAllowTimeoutSeconds
			store.Commands[i].MaxOutputBytes = itAllowMaxOutputBytes
			updated = true
			break
		}
	}

	if !updated {
		if len(store.Commands) >= maxITAllowlistCommands {
			return fmt.Errorf("local allowlist limit reached (%d commands max)", maxITAllowlistCommands)
		}
		store.Commands = append(store.Commands, LocalAllowlistCommand{
			Name:             name,
			Version:          1,
			SHA256:           sha256Hex,
			RegisteredByGUID: registeredBy,
			PolicySHA256:     policySHA256Hex,
			Runtime:          runtimeVal,
			TimeoutSeconds:   itAllowTimeoutSeconds,
			MaxOutputBytes:   itAllowMaxOutputBytes,
			Parameters:       []ITCommandParameter{},
		})
	}

	store.Sequence++

	if err := os.MkdirAll(filepath.Dir(storePath), 0o700); err != nil {
		return fmt.Errorf("failed to create allowlist directory: %w", err)
	}
	encoded, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize local allowlist: %w", err)
	}
	if err := os.WriteFile(storePath, encoded, 0o600); err != nil {
		return fmt.Errorf("failed to write local allowlist %s: %w", storePath, err)
	}

	if strings.EqualFold(outputFormat, "json") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(store)
	}
	fmt.Printf("Local allowlist updated (%s): sequence=%d commands=%d\n", storePath, store.Sequence, len(store.Commands))
	return nil
}
