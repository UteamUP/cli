package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/itagent"
	"github.com/uteamup/cli/internal/security"
)

// localOnly marks commands that never use a UteamUP login. The agent has its own identity. The
// nearest mark wins, so one command in a local group can still require a login with "false".
const localOnly = "uteamup-local-only"

func isLocalOnly(cmd *cobra.Command) bool {
	for ; cmd != nil; cmd = cmd.Parent() {
		if mark := cmd.Annotations[localOnly]; mark != "" {
			return mark == "true"
		}
	}
	return false
}

// newITAgentCommand is the P69 host agent. It hangs under "uteamup it", so the line shown
// on the web works as written.
func newITAgentCommand(factory func() (*client.APIClient, error)) *cobra.Command {
	agent := &cobra.Command{
		Use:   "agent",
		Short: "Connect this server to IT Management (Preview)",
		Long: `Connect this server to UteamUP IT Management.

Everything is off after enrollment. A person approves the server on the web and chooses what
may be read: uptime, processor, memory, disks, services and pending restart. The agent never
reads files, passwords or the screen, never runs commands and opens no ports.

Run these commands as administrator on the server itself.`,
		Annotations: map[string]string{localOnly: "true"},
	}

	var enroll itagent.EnrollOptions
	enrollCmd := &cobra.Command{
		Use:   "enroll",
		Short: "Register this server with a setup code from the web",
		Example: `  sudo uteamup it agent enroll --platform linux --tenant <GUID> --agent <GUID>
  # The setup code is asked for and not shown while you type`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			enroll.Version = buildVersion
			enroll.Code = func() ([]byte, error) { return promptSetupCode(cmd.ErrOrStderr()) }
			result, err := itagent.Enroll(cmd.Context(), enroll)
			if result == nil {
				return err
			}
			// The code is spent, so the reviewer needs these even if the service did not start.
			if writeErr := writeAgentOutput(cmd.OutOrStdout(), result, func(w io.Writer) { showEnrollment(w, result) }); writeErr != nil {
				return errors.Join(err, writeErr)
			}
			return err
		},
	}
	enrollCmd.Flags().StringVar(&enroll.Platform, "platform", "", "Operating system of this server: windows, darwin or linux")
	enrollCmd.Flags().StringVar(&enroll.Tenant, "tenant", "", "Tenant GUID from the web")
	enrollCmd.Flags().StringVar(&enroll.Agent, "agent", "", "Agent GUID from the web")
	enrollCmd.Flags().StringVar(&enroll.Name, "name", "", "Name shown to the reviewer (default: the name of this server)")
	enrollCmd.Flags().StringVar(&enroll.Proxy, "proxy", "", "Proxy to go out through, for example http://proxy.example.com:8080")
	for _, name := range []string{"platform", "tenant", "agent"} {
		_ = enrollCmd.MarkFlagRequired(name)
	}

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show the enrollment, the service and what may be read",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			report, err := itagent.GetReport()
			if err != nil {
				return err
			}
			return writeAgentOutput(cmd.OutOrStdout(), report, func(w io.Writer) { showReport(w, report) })
		},
	}

	var program, manifest, signature string
	updateCmd := &cobra.Command{
		Use:   "update",
		Short: "Install a signed version, and go back by itself if it does not work",
		Example: `  sudo uteamup it agent update --package ./uteamup --release ./agent-release.json
  # The signature is read from ./agent-release.json.sig`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if signature == "" {
				signature = manifest + ".sig"
			}
			result, err := itagent.Update(cmd.Context(), program, manifest, signature)
			if err != nil {
				return err
			}
			return writeAgentOutput(cmd.OutOrStdout(), result, func(w io.Writer) {
				switch result.Outcome {
				case "installed":
					fmt.Fprintf(w, "Updated from %s to %s. The agent is running.\n", result.From, result.To)
				case "current":
					fmt.Fprintf(w, "Version %s is already installed.\n", result.To)
				default:
					fmt.Fprintf(w, "Not yet: %s.\n", result.Detail)
				}
			})
		},
	}
	updateCmd.Flags().StringVar(&program, "package", "", "The new uteamup program file")
	updateCmd.Flags().StringVar(&manifest, "release", "", "The signed release description (JSON)")
	updateCmd.Flags().StringVar(&signature, "signature", "", "The signature file (default: the release file name with .sig)")
	_ = updateCmd.MarkFlagRequired("package")
	_ = updateCmd.MarkFlagRequired("release")

	var confirm bool
	removeCmd := &cobra.Command{
		Use:   "remove",
		Short: "Stop the agent and delete its program, keys and waiting readings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !confirm {
				return errors.New("this deletes the keys of this enrollment. Add --confirm to continue")
			}
			if err := itagent.Remove(); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "The agent is removed. Revoke this server in UteamUP too, so its enrollment is closed there.")
			return nil
		},
	}
	removeCmd.Flags().BoolVar(&confirm, "confirm", false, "Confirm that the agent is removed")

	runCmd := &cobra.Command{
		Use: "run", Short: "Run the agent (used by the service)", Hidden: true, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := itagent.StateDir()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			err = itagent.RunService(ctx, dir, buildVersion)
			if itagent.Stopped(err) { // a clean exit, so the service manager does not restart it
				fmt.Fprintln(cmd.ErrOrStderr(), err)
				return nil
			}
			return err
		},
	}
	checkCmd := &cobra.Command{
		Use: "check", Short: "Open the enrollment and print the version (used by update)", Hidden: true, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := itagent.Check(); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), buildVersion)
			return nil
		},
	}

	agent.AddCommand(enrollCmd, statusCmd, updateCmd, removeCmd, runCmd, checkCmd,
		newITAgentVerifyCommand(), newITAgentTrustCommand(factory))
	return agent
}

func promptSetupCode(w io.Writer) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, errors.New("run this in a terminal: the setup code is typed or pasted there and is never part of the command")
	}
	fmt.Fprint(w, "Setup code (not shown): ")
	code, err := term.ReadPassword(fd)
	fmt.Fprintln(w)
	if err != nil {
		return nil, errors.New("the setup code could not be read")
	}
	start, end := 0, len(code)
	for start < end && code[start] <= ' ' {
		start++
	}
	for end > start && code[end-1] <= ' ' {
		end--
	}
	return code[start:end], nil
}

func writeAgentOutput(w io.Writer, value any, table func(io.Writer)) error {
	switch strings.ToLower(outputFormat) {
	case "json":
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	case "yaml":
		// Through JSON, so both formats use the same field names.
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		var generic map[string]any
		if err = json.Unmarshal(data, &generic); err != nil {
			return err
		}
		return yaml.NewEncoder(w).Encode(generic)
	}
	table(w)
	return nil
}

func showEnrollment(w io.Writer, e *itagent.Enrollment) {
	if e.Unconfirmed {
		fmt.Fprintln(w, "The connection dropped before UteamUP answered. Look on the web for this server before creating a new code.")
	} else {
		fmt.Fprintln(w, "This server is registered and waits for approval. Nothing is read or sent until then.")
	}
	fmt.Fprintf(w, "\nCompare both with the web before approving:\n  Installation GUID:    %s\n  Key generation GUID:  %s\n\n", e.Installation, e.KeyGeneration)
	fmt.Fprintf(w, "Name:         %s\nKey storage:  %s\nConnects to:  %s\n", e.Name, e.KeyStorage, e.APIOrigin)
}

func showReport(w io.Writer, r *itagent.Report) {
	when := func(t *time.Time) string {
		if t == nil {
			return "never"
		}
		return t.Local().Format("2006-01-02 15:04:05")
	}
	reads := "nothing"
	if len(r.Reads) > 0 {
		reads = strings.Join(r.Reads, ", ")
	}
	line := func(name, value string) { fmt.Fprintf(w, "%-21s%s\n", name+":", security.SafeText(value)) }
	line("State", r.State)
	if r.Problem != "" {
		line("Problem", r.Problem)
	}
	line("Service", r.Service)
	line("Version", r.Version)
	line("May read", reads)
	line("Last contact", when(r.LastContact))
	line("Last check", when(r.CheckedAt))
	line("Waiting to be sent", fmt.Sprint(r.Waiting))
	if r.Dropped > 0 {
		line("Not sent", fmt.Sprint(r.Dropped))
	}
	if r.ClockOff != 0 {
		line("Clock", fmt.Sprintf("off by %d seconds compared with UteamUP", r.ClockOff))
	}
	line("Name", r.Name)
	line("Installation GUID", r.Installation)
	line("Key generation GUID", r.KeyGeneration)
	line("Agent GUID", r.Agent)
	line("Tenant GUID", r.Tenant)
	line("Connects to", r.APIOrigin)
	line("Key storage", r.KeyStorage)
	line("Certificate until", when(&r.Certificate))
}
