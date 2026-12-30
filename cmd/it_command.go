package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/logging"
)

var (
	itCmdAgentGUID    string
	itCmdCommandGUID  string
	itCmdRevisionGUID string
	itCmdSHA256       string

	itSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ITCommandParameter describes a typed parameter on a P90 host command.
type ITCommandParameter struct {
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Choices    []string `json:"choices,omitempty"`
	Min        *int     `json:"min,omitempty"`
	Max        *int     `json:"max,omitempty"`
	Characters string   `json:"characters,omitempty"`
	MaxLength  *int     `json:"maxLength,omitempty"`
}

// ITCommandItem represents a single command in the P90 host command catalog.
type ITCommandItem struct {
	CommandGUID    string               `json:"commandGuid"`
	Name           string               `json:"name"`
	Version        int                  `json:"version"`
	SHA256         string               `json:"sha256"`
	Runtime        string               `json:"runtime"`
	TimeoutSeconds int                  `json:"timeoutSeconds"`
	MaxOutputBytes int                  `json:"maxOutputBytes"`
	Parameters     []ITCommandParameter `json:"parameters"`
	Status         string               `json:"status"`
	CanApprove     bool                 `json:"canApprove"`
}

// ITCommandListResponse represents GET /api/itmanagement/agents/{agentGuid}/commands.
type ITCommandListResponse struct {
	AgentGUID string          `json:"agentGuid"`
	Revision  string          `json:"revision"`
	Blocked   bool            `json:"blocked"`
	Commands  []ITCommandItem `json:"commands"`
	CanBlock  bool            `json:"canBlock"`
}

var itCommandCmd = &cobra.Command{
	Use:   "command",
	Short: "Manage P90 host commands",
	Long:  `List, approve, and block P90 commands registered on an IT Management host agent.`,
}

var itCommandListCmd = &cobra.Command{
	Use:   "list",
	Short: "List commands for an IT Management agent",
	RunE:  runITCommandList,
}

var itCommandApproveCmd = &cobra.Command{
	Use:   "approve",
	Short: "Approve a pending command (human session required)",
	RunE:  runITCommandApprove,
}

var itCommandBlockCmd = &cobra.Command{
	Use:   "block",
	Short: "Block a command or all commands on a host (human session required)",
	RunE:  runITCommandBlock,
}

func init() {
	itCommandCmd.AddCommand(itCommandListCmd)
	itCommandCmd.AddCommand(itCommandApproveCmd)
	itCommandCmd.AddCommand(itCommandBlockCmd)

	itCommandListCmd.Flags().StringVar(&itCmdAgentGUID, "agent", "", "Agent GUID (required)")
	_ = itCommandListCmd.MarkFlagRequired("agent")

	itCommandApproveCmd.Flags().StringVar(&itCmdAgentGUID, "agent", "", "Agent GUID (required)")
	itCommandApproveCmd.Flags().StringVar(&itCmdCommandGUID, "command", "", "Command GUID (required)")
	itCommandApproveCmd.Flags().StringVar(&itCmdRevisionGUID, "revision", "", "Catalog revision GUID (required)")
	itCommandApproveCmd.Flags().StringVar(&itCmdSHA256, "sha256", "", "Command SHA-256 (64 lowercase hex chars, required)")
	_ = itCommandApproveCmd.MarkFlagRequired("agent")
	_ = itCommandApproveCmd.MarkFlagRequired("command")
	_ = itCommandApproveCmd.MarkFlagRequired("revision")
	_ = itCommandApproveCmd.MarkFlagRequired("sha256")

	itCommandBlockCmd.Flags().StringVar(&itCmdAgentGUID, "agent", "", "Agent GUID (required)")
	itCommandBlockCmd.Flags().StringVar(&itCmdCommandGUID, "command", "", "Command GUID (omit to block all commands on the host)")
	_ = itCommandBlockCmd.MarkFlagRequired("agent")
}

func newITAPIClient() (*client.APIClient, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	profile, err := cfg.ActiveProfileConfig()
	if err != nil {
		return nil, err
	}
	resolvedName := cfg.ActiveProfile
	baseURL := strings.TrimSpace(profile.BaseURL)
	if err := client.ValidateBaseURL(baseURL); err != nil {
		return nil, err
	}
	level := logging.ParseLevel(profile.LogLevel)
	if verbose {
		level = logging.LevelDebug
	}
	retries := client.RetryOptions{
		MaxRetries: profile.MaxRetries,
		BaseDelay:  time.Second,
		MaxDelay:   10 * time.Second,
	}
	return client.NewAPIClient(baseURL, 30*time.Second, insecure, retries, logging.New(level)).
		WithProfile(resolvedName).
		WithTenant(profile.TenantGUID), nil
}

func requireHumanSession() error {
	token, err := auth.LoadToken()
	if err != nil || token == nil || !token.IsValid() {
		return fmt.Errorf("not authenticated; run \"uteamup login\" first")
	}
	switch token.AuthMethod {
	case "login", "saml", "browser":
		return nil
	default:
		return fmt.Errorf("human session required (API key sessions cannot approve or block IT commands); sign in with \"uteamup login\"")
	}
}

func fetchITCommands(ctx context.Context, api *client.APIClient, agentGUID string) (*ITCommandListResponse, error) {
	path := fmt.Sprintf("/api/itmanagement/agents/%s/commands", agentGUID)
	raw, err := api.CallRESTJSON(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var resp ITCommandListResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse command list response: %w", err)
	}
	return &resp, nil
}

func printITCommandList(resp *ITCommandListResponse) error {
	if strings.EqualFold(outputFormat, "json") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(resp)
	}
	fmt.Printf("Agent: %s  Revision: %s  Blocked: %t  CanBlock: %t\n", resp.AgentGUID, resp.Revision, resp.Blocked, resp.CanBlock)
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "COMMAND GUID\tNAME\tVER\tRUNTIME\tSTATUS\tCAN APPROVE\tSHA256")
	for _, c := range resp.Commands {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%t\t%s\n",
			c.CommandGUID, c.Name, c.Version, c.Runtime, c.Status, c.CanApprove, c.SHA256)
	}
	return w.Flush()
}

func runITCommandList(cmd *cobra.Command, args []string) error {
	agentGUID := strings.TrimSpace(itCmdAgentGUID)
	if !tenantGUIDPattern.MatchString(agentGUID) {
		return fmt.Errorf("invalid --agent GUID: %q", itCmdAgentGUID)
	}
	api, err := newITAPIClient()
	if err != nil {
		return err
	}
	resp, err := fetchITCommands(cmd.Context(), api, agentGUID)
	if err != nil {
		return err
	}
	return printITCommandList(resp)
}

func runITCommandApprove(cmd *cobra.Command, args []string) error {
	agentGUID := strings.TrimSpace(itCmdAgentGUID)
	commandGUID := strings.TrimSpace(itCmdCommandGUID)
	revisionGUID := strings.TrimSpace(itCmdRevisionGUID)
	sha256Hex := strings.TrimSpace(itCmdSHA256)

	if !tenantGUIDPattern.MatchString(agentGUID) {
		return fmt.Errorf("invalid --agent GUID: %q", itCmdAgentGUID)
	}
	if !tenantGUIDPattern.MatchString(commandGUID) {
		return fmt.Errorf("invalid --command GUID: %q", itCmdCommandGUID)
	}
	if !tenantGUIDPattern.MatchString(revisionGUID) {
		return fmt.Errorf("invalid --revision GUID: %q", itCmdRevisionGUID)
	}
	if !itSHA256Pattern.MatchString(sha256Hex) {
		return fmt.Errorf("invalid --sha256: must be 64 lowercase hex characters")
	}

	if err := requireHumanSession(); err != nil {
		return err
	}

	api, err := newITAPIClient()
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/itmanagement/agents/%s/commands/%s/approve", agentGUID, commandGUID)
	body := map[string]any{
		"revision": revisionGUID,
		"sha256":   sha256Hex,
	}
	if _, err := api.CallRESTJSON(cmd.Context(), http.MethodPost, path, body, nil); err != nil {
		return err
	}
	resp, err := fetchITCommands(cmd.Context(), api, agentGUID)
	if err != nil {
		return err
	}
	return printITCommandList(resp)
}

func runITCommandBlock(cmd *cobra.Command, args []string) error {
	agentGUID := strings.TrimSpace(itCmdAgentGUID)
	commandGUID := strings.TrimSpace(itCmdCommandGUID)

	if !tenantGUIDPattern.MatchString(agentGUID) {
		return fmt.Errorf("invalid --agent GUID: %q", itCmdAgentGUID)
	}
	if commandGUID != "" && !tenantGUIDPattern.MatchString(commandGUID) {
		return fmt.Errorf("invalid --command GUID: %q", itCmdCommandGUID)
	}

	if err := requireHumanSession(); err != nil {
		return err
	}

	api, err := newITAPIClient()
	if err != nil {
		return err
	}
	var path string
	if commandGUID != "" {
		path = fmt.Sprintf("/api/itmanagement/agents/%s/commands/%s/block", agentGUID, commandGUID)
	} else {
		path = fmt.Sprintf("/api/itmanagement/agents/%s/commands/block", agentGUID)
	}
	if _, err := api.CallRESTJSON(cmd.Context(), http.MethodPost, path, nil, nil); err != nil {
		return err
	}
	resp, err := fetchITCommands(cmd.Context(), api, agentGUID)
	if err != nil {
		return err
	}
	return printITCommandList(resp)
}
