package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/config"
	clierrors "github.com/uteamup/cli/internal/errors"
)

const itPlaybooksPath = "/api/itmanagement/playbooks"

// Only what the text output needs. JSON and YAML pass the server's whole answer on.
type itPlaybook struct {
	PlaybookGUID     string `json:"playbookGuid"`
	Revision         string `json:"revision"`
	AutomationGUID   string `json:"automationGuid"`
	Name             string `json:"name"`
	ServiceKey       string `json:"serviceKey"`
	ServiceName      string `json:"serviceName"`
	Origin           string `json:"origin"`
	Enabled          bool   `json:"enabled"`
	PublishedVersion *int   `json:"publishedVersion"`
	// Kept as text: it goes back exactly as it came, so no precision is lost.
	UpdatedAt       string `json:"updatedAt"`
	Level           string `json:"level"`
	ResourceName    string `json:"resourceName"`
	RepairPlanGUID  string `json:"repairPlanGuid"`
	MaxRunsPerDay   int    `json:"maxRunsPerDay"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

type itPlaybookSteps struct {
	Nodes []struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Label string `json:"label"`
	} `json:"nodes"`
}

type itPlaybookDetail struct {
	Playbook       itPlaybook      `json:"playbook"`
	Steps          itPlaybookSteps `json:"steps"`
	TemplateUpdate *struct {
		CurrentVersion int      `json:"currentVersion"`
		LatestVersion  int      `json:"latestVersion"`
		HasOwnEdits    bool     `json:"hasOwnEdits"`
		Added          []string `json:"added"`
		Removed        []string `json:"removed"`
		Changed        []string `json:"changed"`
	} `json:"templateUpdate"`
}

type itPlaybookTemplate struct {
	Key         string          `json:"key"`
	Version     int             `json:"version"`
	Action      string          `json:"action"`
	IsProtected bool            `json:"isProtected"`
	OneAtATime  bool            `json:"oneAtATime"`
	Steps       itPlaybookSteps `json:"steps"`
}

type itPlaybookReadiness struct {
	AgentGUID string `json:"agentGuid"`
	Ready     bool   `json:"ready"`
	Commands  []struct {
		Name        string `json:"name"`
		Runtime     string `json:"runtime"`
		Status      string `json:"status"`
		Script      string `json:"script"`
		FileName    string `json:"fileName"`
		SHA256      string `json:"sha256"`
		HostCommand string `json:"hostCommand"`
	} `json:"commands"`
}

// newITPlaybookCommand hangs under "itmanagement", also reachable as "it".
func newITPlaybookCommand(newClient func() (*client.APIClient, error)) *cobra.Command {
	var asJSON bool
	root := &cobra.Command{
		Use:   "playbook",
		Short: "What happens when a service fails: create, test, turn on and turn off",
		Long: `What happens when a service fails. A new playbook is off and asks first.
Only a signed-in person can turn one on. The level and the linked repair are set in UteamUP.`,
	}
	root.PersistentFlags().BoolVar(&asJSON, "json", false, "Print JSON, the same as --output json")
	write := func(cmd *cobra.Command, raw json.RawMessage, table func(io.Writer)) error {
		if asJSON {
			outputFormat = "json"
		}
		return writeAgentOutput(cmd.OutOrStdout(), raw, table)
	}

	list := &cobra.Command{
		Use:   "list",
		Short: "List playbooks, their level and whether they are on",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var playbooks []itPlaybook
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodGet, "", nil, &playbooks)
			if err != nil {
				return err
			}
			return write(cmd, raw, func(w io.Writer) {
				table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				fmt.Fprintln(table, "PLAYBOOK GUID\tNAME\tSERVICE\tSERVER\tON\tLEVEL\tMADE BY\tTEMPLATE UPDATE")
				for _, p := range playbooks {
					printITRepairRow(table, p.PlaybookGUID, p.Name, p.ServiceName, p.ResourceName, fmt.Sprint(p.Enabled), p.Level, p.Origin,
						fmt.Sprint(p.UpdateAvailable))
				}
				_ = table.Flush()
			})
		},
	}

	templates := &cobra.Command{
		Use:   "templates",
		Short: "List the ready templates and how many steps they have",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var found []itPlaybookTemplate
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodGet, "/templates", nil, &found)
			if err != nil {
				return err
			}
			return write(cmd, raw, func(w io.Writer) {
				table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				fmt.Fprintln(table, "TEMPLATE\tVERSION\tREPAIR\tPROTECTED\tONE AT A TIME\tSTEPS")
				for _, t := range found {
					printITRepairRow(table, t.Key, fmt.Sprint(t.Version), t.Action, fmt.Sprint(t.IsProtected), fmt.Sprint(t.OneAtATime),
						fmt.Sprint(len(t.Steps.Nodes)))
				}
				_ = table.Flush()
			})
		},
	}

	show := &cobra.Command{
		Use:   "show <playbook-guid>",
		Short: "Show one playbook, its steps and any template update",
		Args:  playbookArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			var detail itPlaybookDetail
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodGet, "/"+args[0], nil, &detail)
			if err != nil {
				return err
			}
			return write(cmd, raw, func(w io.Writer) { printITPlaybook(w, detail) })
		},
	}

	var resource, service, rule, workorderTemplate, template, draft, peer, language string
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a playbook from a template or an UPMate draft. It starts turned off",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			err := errors.Join(checkGUIDFlag("server", resource), checkGUIDFlag("rule", rule), checkGUIDFlag("workorder-template", workorderTemplate))
			body := map[string]any{"resourceGuid": resource, "serviceName": service, "ruleGuid": rule,
				"workorderTemplateGuid": workorderTemplate, "language": language}
			if strings.TrimSpace(service) == "" {
				err = errors.Join(err, errors.New("--service must not be empty"))
			}
			if cmd.Flags().Changed("template") {
				if strings.TrimSpace(template) == "" {
					err = errors.Join(err, errors.New("--template must not be empty"))
				}
				body["templateKey"] = template
			}
			if cmd.Flags().Changed("draft") {
				err = errors.Join(err, checkGUIDFlag("draft", draft))
				body["generationGuid"] = draft
			}
			if cmd.Flags().Changed("stand-in") {
				err = errors.Join(err, checkGUIDFlag("stand-in", peer))
				body["peerResourceGuid"] = peer
			}
			if err != nil {
				return err
			}
			var detail itPlaybookDetail
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodPost, "", body, &detail)
			if err != nil {
				if !itRepairRefused(err) {
					return fmt.Errorf("it is not certain that the playbook was created. Look at \"uteamup it playbook list\" before trying again: %w", err)
				}
				return err
			}
			return write(cmd, raw, func(w io.Writer) { printITPlaybook(w, detail) })
		},
	}
	create.Flags().StringVar(&resource, "server", "", "GUID of the server from the IT inventory")
	create.Flags().StringVar(&service, "service", "", "Service name as the server calls it, for example Spooler")
	create.Flags().StringVar(&rule, "rule", "", "GUID of the alert rule that starts the playbook")
	create.Flags().StringVar(&workorderTemplate, "workorder-template", "", "GUID of a work order template approved for automation")
	create.Flags().StringVar(&template, "template", "", "Template name from \"it playbook templates\"")
	create.Flags().StringVar(&draft, "draft", "", "GUID of a finished UPMate workflow draft, instead of --template")
	create.Flags().StringVar(&peer, "stand-in", "", "GUID of another server doing the same job")
	create.Flags().StringVar(&language, "language", "en", "Language of the messages, for example en or is")
	for _, name := range []string{"server", "service", "rule", "workorder-template"} {
		_ = create.MarkFlagRequired(name)
	}
	create.MarkFlagsOneRequired("template", "draft")
	create.MarkFlagsMutuallyExclusive("template", "draft")

	test := &cobra.Command{
		Use:   "test <playbook-guid>",
		Short: "Walk through the saved steps. Nothing is sent, created or changed",
		Args:  playbookArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			var result struct {
				Success bool   `json:"success"`
				Message string `json:"message"`
				Steps   []struct {
					Step        string `json:"step"`
					Description string `json:"description"`
					Success     bool   `json:"success"`
					Error       string `json:"error"`
				} `json:"steps"`
			}
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodPost, "/"+args[0]+"/test", nil, &result)
			if err != nil {
				return err
			}
			if err = write(cmd, raw, func(w io.Writer) {
				fmt.Fprintf(w, "Test passed: %t\n", result.Success)
				if result.Message != "" {
					fmt.Fprintln(w, plainTableText(result.Message))
				}
				table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				fmt.Fprintln(table, "\nSTEP\tDESCRIPTION\tOK\tERROR")
				for _, s := range result.Steps {
					printITRepairRow(table, s.Step, s.Description, fmt.Sprint(s.Success), s.Error)
				}
				_ = table.Flush()
			}); err != nil {
				return err
			}
			if !result.Success {
				return errors.New("the test did not pass")
			}
			return nil
		},
	}

	enable := &cobra.Command{
		Use:   "enable <playbook-guid>",
		Short: "Show the steps, ask yes or no and turn the playbook on (a signed-in person only)",
		Args:  playbookArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireSignedInPerson("turn a playbook on"); err != nil {
				if token, _ := auth.LoadToken(); token != nil && token.IsValid() {
					// Not in the error itself: error texts lose everything after "?" in a link.
					fmt.Fprintf(cmd.ErrOrStderr(), "A signed-in person can turn it on here: %s\n", itPlaybookPage(args[0]))
				}
				return err
			}
			var detail itPlaybookDetail
			if _, err := callITPlaybooks(cmd.Context(), newClient, http.MethodGet, "/"+args[0], nil, &detail); err != nil {
				return err
			}
			// The question goes to stderr, so stdout stays valid JSON.
			if err := askYesNo(cmd, "Publish these steps and turn the playbook on?", func(w io.Writer) { printITPlaybook(w, detail) }); err != nil {
				return err
			}
			// Both values as shown. The server refuses if the playbook or a step has changed since.
			var result struct {
				Enabled  bool       `json:"enabled"`
				Playbook itPlaybook `json:"playbook"`
				Problems []struct {
					NodeID  string `json:"nodeId"`
					Message string `json:"message"`
				} `json:"problems"`
			}
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodPost, "/"+args[0]+"/enable",
				map[string]any{"revision": detail.Playbook.Revision, "expectedUpdatedAt": detail.Playbook.UpdatedAt}, &result)
			if err != nil {
				return itPlaybookUncertain(args[0], err)
			}
			if err = write(cmd, raw, func(w io.Writer) {
				if result.Enabled {
					fmt.Fprintf(w, "The playbook is on: %s\n", plainTableText(result.Playbook.Name))
					return
				}
				table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				fmt.Fprintln(table, "STEP\tPROBLEM")
				for _, p := range result.Problems {
					printITRepairRow(table, p.NodeID, p.Message)
				}
				_ = table.Flush()
			}); err != nil {
				return err
			}
			if !result.Enabled {
				return errors.New("the playbook was not turned on. Fix the steps in UteamUP first")
			}
			return nil
		},
	}

	disable := &cobra.Command{
		Use:   "disable <playbook-guid>",
		Short: "Turn a playbook off. It does not ask first",
		Args:  playbookArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			var playbook itPlaybook
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodPost, "/"+args[0]+"/disable", nil, &playbook)
			if err != nil {
				return itPlaybookUncertain(args[0], err)
			}
			if playbook.Enabled {
				return errors.New("the playbook is still on. Look at it in UteamUP")
			}
			return write(cmd, raw, func(w io.Writer) {
				fmt.Fprintf(w, "The playbook is off: %s. A repair already sent to a server is not undone.\n", plainTableText(playbook.Name))
			})
		},
	}

	var agent string
	readiness := &cobra.Command{
		Use:   "readiness <playbook-guid>",
		Short: "Show which command the server lacks, with the script and command its administrator runs there",
		Long: `Show which command the server lacks, with the script and command its administrator runs there.
Neither this command nor UteamUP runs them.`,
		Args: playbookArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkGUIDFlag("agent", agent); err != nil {
				return err
			}
			var result itPlaybookReadiness
			raw, err := callITPlaybooks(cmd.Context(), newClient, http.MethodGet, "/"+args[0]+"/readiness/"+agent, nil, &result)
			if err != nil {
				return err
			}
			for _, c := range result.Commands {
				// The administrator registers this hash, so a script that does not match it must not be passed on.
				sum := sha256.Sum256([]byte(c.Script))
				if hex.EncodeToString(sum[:]) != c.SHA256 {
					return errors.New("the script does not match its SHA-256, so it is not shown. Try again")
				}
			}
			return write(cmd, raw, func(w io.Writer) { printITPlaybookReadiness(w, result) })
		},
	}
	readiness.Flags().StringVar(&agent, "agent", "", "GUID of the agent that would carry out the repair")
	_ = readiness.MarkFlagRequired("agent")

	root.AddCommand(list, templates, show, create, test, enable, disable, readiness)
	return root
}

func playbookArg(cmd *cobra.Command, args []string) error {
	if err := cobra.ExactArgs(1)(cmd, args); err != nil {
		return err
	}
	if !validPublicGUID(args[0]) {
		return errors.New("the playbook must be a GUID")
	}
	return nil
}

func callITPlaybooks(ctx context.Context, newClient func() (*client.APIClient, error), method, path string, body map[string]any, into any) (json.RawMessage, error) {
	api, err := newClient()
	if err != nil {
		return nil, err
	}
	raw, err := api.CallRESTJSON(ctx, method, itPlaybooksPath+path, body, nil)
	if err != nil {
		var refused *clierrors.APIError
		if errors.As(err, &refused) {
			switch refused.StatusCode {
			case http.StatusForbidden:
				return nil, fmt.Errorf("you do not have access to this playbook action: %w", err)
			case http.StatusNotFound:
				return nil, fmt.Errorf("the playbook was not found: %w", err)
			case http.StatusConflict:
				return nil, fmt.Errorf("nothing was changed. Look at the playbook again: %w", err)
			}
		}
		return nil, err
	}
	if err = json.Unmarshal(raw, into); err != nil {
		return nil, fmt.Errorf("the answer from UteamUP could not be read: %w", err)
	}
	return raw, nil
}

func itPlaybookUncertain(playbook string, err error) error {
	if itRepairRefused(err) {
		return err
	}
	return fmt.Errorf("it is not certain whether the playbook was changed. Check with \"uteamup it playbook show %s\": %w", playbook, err)
}

// itPlaybookPage is where a signed-in person turns the playbook on.
func itPlaybookPage(playbook string) string {
	page := "/it-management/playbooks?playbook=" + url.QueryEscape(playbook)
	base := os.Getenv("UTEAMUP_API_BASE_URL")
	if cfg, err := config.Load(); err == nil {
		if profile, _, err := selectedProfileConfig(cfg, profileName); err == nil {
			base = profile.BaseURL
		}
	}
	if base == "" {
		base = "https://api.uteamup.com"
	}
	origin, err := auth.WebOrigin(base, os.Getenv("UTEAMUP_WEB_BASE_URL"))
	if err != nil {
		return page + " in the UteamUP web app"
	}
	return origin + page
}

func printITPlaybook(w io.Writer, d itPlaybookDetail) {
	p := d.Playbook
	version := ""
	if p.PublishedVersion != nil {
		version = fmt.Sprint(*p.PublishedVersion)
	}
	for _, line := range [][2]string{{"Playbook", p.PlaybookGUID}, {"Name", p.Name}, {"Service", p.ServiceName}, {"Server", p.ResourceName},
		{"Template", p.ServiceKey}, {"Made by", p.Origin}, {"On", fmt.Sprint(p.Enabled)}, {"Level", p.Level}, {"Repair", p.RepairPlanGUID},
		{"Most runs a day", fmt.Sprint(p.MaxRunsPerDay)}, {"Published version", version}, {"Workflow", p.AutomationGUID}} {
		if line[1] != "" {
			fmt.Fprintf(w, "%s: %s\n", line[0], plainTableText(line[1]))
		}
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "\nSTEP\tTYPE\tDESCRIPTION")
	for _, n := range d.Steps.Nodes {
		printITRepairRow(table, n.ID, n.Type, n.Label)
	}
	_ = table.Flush()
	if u := d.TemplateUpdate; u != nil {
		fmt.Fprintf(w, "\nTemplate version %d is available, this playbook has %d. Added: %d, removed: %d, changed: %d. Choose in UteamUP.\n",
			u.LatestVersion, u.CurrentVersion, len(u.Added), len(u.Removed), len(u.Changed))
		if u.HasOwnEdits {
			fmt.Fprintln(w, "You have edited these steps, so the template cannot replace them.")
		}
	}
}

func printITPlaybookReadiness(w io.Writer, r itPlaybookReadiness) {
	fmt.Fprintf(w, "Ready: %t\n", r.Ready)
	for _, c := range r.Commands {
		fmt.Fprintf(w, "\nCommand: %s (%s)\nStatus: %s\n", plainTableText(c.Name), plainTableText(c.Runtime), plainTableText(c.Status))
		if c.Status == "approved" {
			continue
		}
		fmt.Fprintf(w, "Script file: %s\nSHA-256: %s\n\n", plainTableText(c.FileName), c.SHA256)
		for line := range strings.Lines(c.Script) {
			fmt.Fprintf(w, "  %s\n", plainTableText(strings.TrimRight(line, "\n")))
		}
		fmt.Fprintf(w, "\nThe server's administrator saves the script there and then runs:\n\n  %s\n", plainTableText(c.HostCommand))
	}
	if !r.Ready {
		fmt.Fprintln(w, "\nNothing was run. The file must match the SHA-256 exactly, including the last line break.")
	}
}
