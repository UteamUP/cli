package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/security"
)

var itSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type itCommandParameter struct {
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Choices    []string `json:"choices,omitempty"`
	Min        *int     `json:"min,omitempty"`
	Max        *int     `json:"max,omitempty"`
	Characters string   `json:"characters,omitempty"`
	MaxLength  *int     `json:"maxLength,omitempty"`
}

type itCommandItem struct {
	CommandGUID    string               `json:"commandGuid"`
	Name           string               `json:"name"`
	Version        int64                `json:"version"`
	SHA256         string               `json:"sha256"`
	Runtime        string               `json:"runtime"`
	TimeoutSeconds int                  `json:"timeoutSeconds"`
	MaxOutputBytes int                  `json:"maxOutputBytes"`
	Parameters     []itCommandParameter `json:"parameters"`
	Status         string               `json:"status"`
	CanApprove     bool                 `json:"canApprove"`
}

// itCommandCatalog is GET /api/itmanagement/agents/{agentGuid}/commands.
type itCommandCatalog struct {
	AgentGUID string          `json:"agentGuid"`
	Revision  string          `json:"revision"`
	Blocked   bool            `json:"blocked"`
	Commands  []itCommandItem `json:"commands"`
	CanBlock  bool            `json:"canBlock"`
}

// newITCommandCommand hangs under "itmanagement", also reachable as "it". The factory is the
// one every domain command uses, so --profile decides which company a decision reaches.
func newITCommandCommand(newClient func() (*client.APIClient, error)) *cobra.Command {
	root := &cobra.Command{
		Use:   "command",
		Short: "Review the commands a server has listed",
		Long:  "List, approve and block the commands a server has listed. Nothing here runs a command.",
	}

	var listAgent string
	list := &cobra.Command{
		Use:   "list",
		Short: "Show the commands a server has listed",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkGUIDFlag("agent", listAgent); err != nil {
				return err
			}
			api, err := newClient()
			if err != nil {
				return err
			}
			return showITCommands(cmd, api, listAgent)
		},
	}
	list.Flags().StringVar(&listAgent, "agent", "", "Agent GUID")
	_ = list.MarkFlagRequired("agent")

	var approveAgent, approveCommand, revision, digest string
	approve := &cobra.Command{
		Use:   "approve",
		Short: "Approve one listed command (a signed-in person only)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := errors.Join(checkGUIDFlag("agent", approveAgent), checkGUIDFlag("command", approveCommand),
				checkGUIDFlag("revision", revision)); err != nil {
				return err
			}
			if !itSHA256Pattern.MatchString(digest) {
				return errors.New("--sha256 must be 64 lowercase hex characters")
			}
			return changeITCommands(cmd, newClient, approveAgent, "/"+approveCommand+"/approve",
				map[string]any{"revision": revision, "sha256": digest})
		},
	}
	approve.Flags().StringVar(&approveAgent, "agent", "", "Agent GUID")
	approve.Flags().StringVar(&approveCommand, "command", "", "Command GUID")
	approve.Flags().StringVar(&revision, "revision", "", "Revision GUID of the list you reviewed")
	approve.Flags().StringVar(&digest, "sha256", "", "SHA-256 of the command you reviewed")
	for _, name := range []string{"agent", "command", "revision", "sha256"} {
		_ = approve.MarkFlagRequired(name)
	}

	var blockAgent, blockCommand string
	block := &cobra.Command{
		Use:   "block",
		Short: "Block one command, or every command on a server (a signed-in person only)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkGUIDFlag("agent", blockAgent); err != nil {
				return err
			}
			action := "/block"
			// An empty --command, for example from an unset variable, must not block the whole server.
			if cmd.Flags().Changed("command") {
				if err := checkGUIDFlag("command", blockCommand); err != nil {
					return err
				}
				action = "/" + blockCommand + "/block"
			}
			return changeITCommands(cmd, newClient, blockAgent, action, nil)
		},
	}
	block.Flags().StringVar(&blockAgent, "agent", "", "Agent GUID")
	block.Flags().StringVar(&blockCommand, "command", "", "Command GUID (leave out to block every command on the server)")
	_ = block.MarkFlagRequired("agent")

	root.AddCommand(list, approve, block)
	return root
}

func checkGUIDFlag(name, value string) error {
	if !tenantGUIDPattern.MatchString(value) {
		return fmt.Errorf("--%s must be a GUID", name)
	}
	return nil
}

// requireSignedInPerson gives an API key a clear answer before anything is sent. The backend decides.
func requireSignedInPerson(action string) error {
	token, err := auth.LoadToken()
	if err != nil || token == nil || !token.IsValid() {
		return errors.New("not signed in. Run \"uteamup login\" first")
	}
	if !token.IsUserSession() {
		return fmt.Errorf("a signed-in person must do this. An API key cannot %s. Run \"uteamup login\"", action)
	}
	return nil
}

func itCommandsPath(agent string) string { return "/api/itmanagement/agents/" + agent + "/commands" }

func changeITCommands(cmd *cobra.Command, newClient func() (*client.APIClient, error), agent, action string, body map[string]any) error {
	if err := requireSignedInPerson("approve or block"); err != nil {
		return err
	}
	api, err := newClient()
	if err != nil {
		return err
	}
	if _, err = api.CallRESTJSON(cmd.Context(), http.MethodPost, itCommandsPath(agent)+action, body, nil); err != nil {
		return err
	}
	if err = showITCommands(cmd, api, agent); err != nil {
		return fmt.Errorf("the change is saved, but the new list could not be shown: %w", err)
	}
	return nil
}

func showITCommands(cmd *cobra.Command, api *client.APIClient, agent string) error {
	catalog, err := fetchITCommands(cmd.Context(), api, agent)
	if err != nil {
		return err
	}
	return writeAgentOutput(cmd.OutOrStdout(), catalog, func(w io.Writer) {
		fmt.Fprintf(w, "Agent: %s  Revision: %s  Blocked: %t  Can block: %t\n",
			security.SafeText(catalog.AgentGUID), security.SafeText(catalog.Revision), catalog.Blocked, catalog.CanBlock)
		table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(table, "COMMAND GUID\tNAME\tVERSION\tRUNTIME\tSTATUS\tCAN APPROVE\tSHA256")
		for _, c := range catalog.Commands {
			fmt.Fprintf(table, "%s\t%s\t%d\t%s\t%s\t%t\t%s\n", security.SafeText(c.CommandGUID), security.SafeText(c.Name),
				c.Version, security.SafeText(c.Runtime), security.SafeText(c.Status), c.CanApprove, security.SafeText(c.SHA256))
		}
		_ = table.Flush()
	})
}

func fetchITCommands(ctx context.Context, api *client.APIClient, agent string) (*itCommandCatalog, error) {
	raw, err := api.CallRESTJSON(ctx, http.MethodGet, itCommandsPath(agent), nil, nil)
	if err != nil {
		return nil, err
	}
	catalog := &itCommandCatalog{}
	if err = json.Unmarshal(raw, catalog); err != nil {
		return nil, fmt.Errorf("the command list could not be read: %w", err)
	}
	return catalog, nil
}
