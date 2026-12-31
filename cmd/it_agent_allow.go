package cmd

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/itagent"
)

// newITAgentAllowCommand hangs under "it agent", so it inherits local only: no login, no network.
func newITAgentAllowCommand() *cobra.Command {
	allow := &cobra.Command{
		Use:   "allow",
		Short: "Manage the list of commands kept on this server",
	}
	var command itagent.AllowedCommand
	add := &cobra.Command{
		Use:   "add",
		Short: "List a command on this server, or replace it with a new version",
		Long: `List a command on this server, or replace it with a new version.

The list is empty until an administrator adds to it here. It is kept in the agent's
administrator-only folder and cannot be changed over the network. The agent does not run
listed commands and does not send the list.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			list, err := itagent.Allow(command)
			if err != nil {
				return err
			}
			return writeAgentOutput(cmd.OutOrStdout(), list, func(w io.Writer) {
				fmt.Fprintf(w, "The list on this server is updated. Commands: %d. Sequence: %d.\n", len(list.Commands), list.Sequence)
			})
		},
	}
	flags := add.Flags()
	flags.StringVar(&command.Name, "name", "", "Command name: a letter, then letters, digits or _ (at most 48)")
	flags.StringVar(&command.Runtime, "runtime", "", "One of "+strings.Join(itagent.CommandRuntimes, ", "))
	flags.StringVar(&command.SHA256, "sha256", "", "SHA-256 of the command file (64 lowercase hex characters)")
	flags.StringVar(&command.PolicySHA256, "policy-sha256", "", "SHA-256 of the local policy (64 lowercase hex characters)")
	flags.StringVar(&command.RegisteredBy, "registered-by", "", "User GUID of the administrator who lists the command")
	flags.IntVar(&command.TimeoutSeconds, "timeout", 60, "Longest run time in seconds (1 to 300)")
	flags.IntVar(&command.MaxOutputBytes, "max-output", 65536, "Most output in bytes (1 to 65536)")
	for _, name := range []string{"name", "runtime", "sha256", "policy-sha256", "registered-by"} {
		_ = add.MarkFlagRequired(name)
	}
	allow.AddCommand(add)
	return allow
}
