package cmd

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
)

const (
	itRepairsPath         = "/api/itmanagement/repairs"
	itRepairsNotAvailable = "servers cannot receive repairs yet, so nothing can be run or approved"
)

// Only what the text output needs. JSON and YAML pass the server's whole answer on.
type itRepairPlan struct {
	PlanGUID          string `json:"planGuid"`
	Name              string `json:"name"`
	Consequence       string `json:"consequence"`
	Action            string `json:"action"`
	Target            string `json:"target"`
	Level             string `json:"level"`
	Successes         int    `json:"successes"`
	SuccessesNeeded   int    `json:"successesNeeded"`
	AutomaticUnlocked bool   `json:"automaticUnlocked"`
	IsProtected       bool   `json:"isProtected"`
	IsActive          bool   `json:"isActive"`
}

type itRepairRun struct {
	RunGUID       string `json:"runGuid"`
	Revision      string `json:"revision"`
	PlanGUID      string `json:"planGuid"`
	AlertGUID     string `json:"alertGuid"`
	Name          string `json:"name"`
	Consequence   string `json:"consequence"`
	Target        string `json:"target"`
	State         string `json:"state"`
	Reason        string `json:"reason"`
	CreatedAtUtc  string `json:"createdAtUtc"`
	ExpiresAtUtc  string `json:"expiresAtUtc"`
	WorkorderGUID string `json:"workorderGuid"`
}

func (r itRepairRun) waiting() bool { return r.State == "suggested" || r.State == "awaitingApproval" }

type itRepairOverview struct {
	Enabled   bool           `json:"enabled"`
	Available bool           `json:"available"`
	Plans     []itRepairPlan `json:"plans"`
	Runs      []itRepairRun  `json:"runs"`
}

type itRepairDetail struct {
	Run     itRepairRun `json:"run"`
	History []struct {
		Action    string `json:"action"`
		Reason    string `json:"reason"`
		ActorGUID string `json:"actorGuid"`
		AtUtc     string `json:"atUtc"`
	} `json:"history"`
}

// newITRepairCommand hangs under "itmanagement", also reachable as "it".
func newITRepairCommand(newClient func() (*client.APIClient, error)) *cobra.Command {
	var asJSON bool
	connect := newClient
	// Refuse an unusable output format before anything is sent.
	newClient = func() (*client.APIClient, error) {
		if _, err := knowledgeFormat(outputFormat); err != nil {
			return nil, err
		}
		return connect()
	}
	root := &cobra.Command{
		Use:   "repair",
		Short: "See, ask for, answer and stop server repairs",
		Long: `See, ask for, answer and stop server repairs. Repairs are set up and turned on by a person in UteamUP.
"run" and "approve" show the consequence and ask yes or no, so they need a terminal.
"from-problem" shows if what worked last time can become a repair, and lets UPMate draft it for a price you accept.`,
	}
	root.PersistentFlags().BoolVar(&asJSON, "json", false, "Print JSON, the same as --output json")
	write := func(cmd *cobra.Command, raw json.RawMessage, table func(io.Writer)) error {
		return writeITAnswer(cmd.OutOrStdout(), asJSON, raw, table)
	}

	list := &cobra.Command{
		Use:   "list",
		Short: "List repairs and recent runs, including those waiting for an answer",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := newClient()
			if err != nil {
				return err
			}
			var overview itRepairOverview
			raw, err := callITRepairs(cmd.Context(), api, http.MethodGet, "", nil, &overview)
			if err != nil {
				return err
			}
			return write(cmd, raw, func(w io.Writer) { printITRepairs(w, overview) })
		},
	}

	get := &cobra.Command{
		Use:   "get <run-guid>",
		Short: "Show one repair run and its history",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !validPublicGUID(args[0]) {
				return errors.New("the run must be a GUID")
			}
			api, err := newClient()
			if err != nil {
				return err
			}
			var detail itRepairDetail
			raw, err := callITRepairs(cmd.Context(), api, http.MethodGet, "/runs/"+args[0], nil, &detail)
			if err != nil {
				return err
			}
			return write(cmd, raw, func(w io.Writer) {
				printITRepairRun(w, detail.Run)
				table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				fmt.Fprintln(table, "\nTIME (UTC)\tACTION\tREASON\tBY")
				for _, e := range detail.History {
					printITRepairRow(table, e.AtUtc, e.Action, e.Reason, e.ActorGUID)
				}
				_ = table.Flush()
			})
		},
	}

	var planGUID, alertGUID, requestKey string
	run := &cobra.Command{
		Use:   "run",
		Short: "Ask for a repair for an open alert. It then waits for a person's approval",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !validPublicGUID(planGUID) || !validPublicGUID(alertGUID) {
				return errors.New("--plan and --alert must be GUIDs")
			}
			if requestKey == "" && !cmd.Flags().Changed("request-key") {
				requestKey = rand.Text()
			}
			if len(requestKey) < 8 || len(requestKey) > 64 {
				return errors.New("--request-key must be 8 to 64 characters")
			}
			api, err := newClient()
			if err != nil {
				return err
			}
			var overview itRepairOverview
			if _, err = callITRepairs(cmd.Context(), api, http.MethodGet, "", nil, &overview); err != nil {
				return err
			}
			if !overview.Available {
				return errors.New(itRepairsNotAvailable)
			}
			if !overview.Enabled {
				return errors.New("server repairs are turned off. A person with approval access turns them on in UteamUP")
			}
			var plan *itRepairPlan
			for i := range overview.Plans {
				if strings.EqualFold(overview.Plans[i].PlanGUID, planGUID) {
					plan = &overview.Plans[i]
				}
			}
			if plan == nil {
				return errors.New("the repair was not found. See \"uteamup it repair list\"")
			}
			if !plan.IsActive {
				return errors.New("this repair is not active")
			}
			if err = confirmITRepair(cmd, plan.Name, plan.Target, plan.Consequence,
				"Ask for this repair? It waits for a person's approval."); err != nil {
				return err
			}
			var created itRepairRun
			raw, err := callITRepairs(cmd.Context(), api, http.MethodPost, "/runs",
				map[string]any{"planGuid": planGUID, "alertGuid": alertGUID, "requestKey": requestKey}, &created)
			if err != nil {
				if !itRepairRefused(err) {
					return fmt.Errorf("it is not certain that the repair was asked for. Try again with --request-key %s to avoid asking twice: %w",
						plainTableText(requestKey), err)
				}
				return err
			}
			return write(cmd, raw, func(w io.Writer) { printITRepairRun(w, created) })
		},
	}
	run.Flags().StringVar(&planGUID, "plan", "", "Repair plan GUID from \"it repair list\"")
	run.Flags().StringVar(&alertGUID, "alert", "", "Open alert GUID from \"it alerts\"")
	run.Flags().StringVar(&requestKey, "request-key", "", "Your own key, 8 to 64 characters. Reuse it when trying again (default: a new key)")
	_ = run.MarkFlagRequired("plan")
	_ = run.MarkFlagRequired("alert")

	var reject bool
	approve := &cobra.Command{
		Use:   "approve <run-guid>",
		Short: "Approve a waiting repair, or reject it with --reject (a signed-in person only)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !validPublicGUID(args[0]) {
				return errors.New("the run must be a GUID")
			}
			api, err := newClient()
			if err != nil {
				return err
			}
			// The backend decides. This only gives an API key a clear answer before anything is sent.
			person, _, err := api.SessionPrincipal()
			if err != nil {
				return err
			}
			if !person {
				return errors.New("a signed-in person must do this. An API key cannot approve or reject a repair. Run \"uteamup login\"")
			}
			question := "Reject this repair?"
			if !reject {
				var overview itRepairOverview
				if _, err = callITRepairs(cmd.Context(), api, http.MethodGet, "", nil, &overview); err != nil {
					return err
				}
				if !overview.Available {
					return errors.New(itRepairsNotAvailable + ". You can still reject with --reject")
				}
				question = "Approve this repair? It is then sent to the server."
			}
			var detail itRepairDetail
			if _, err = callITRepairs(cmd.Context(), api, http.MethodGet, "/runs/"+args[0], nil, &detail); err != nil {
				return err
			}
			if !detail.Run.waiting() {
				return fmt.Errorf("this repair is not waiting for an answer. Its state is %s", plainTableText(detail.Run.State))
			}
			if err = confirmITRepair(cmd, detail.Run.Name, detail.Run.Target, detail.Run.Consequence, question); err != nil {
				return err
			}
			// The revision that was shown. The server refuses the answer if the run has changed since.
			var decided itRepairRun
			raw, err := callITRepairs(cmd.Context(), api, http.MethodPost, "/runs/"+args[0]+"/decision",
				map[string]any{"revision": detail.Run.Revision, "approve": !reject}, &decided)
			if err != nil {
				if !itRepairRefused(err) {
					return fmt.Errorf("it is not certain that your answer was saved. Check with \"uteamup it repair get %s\": %w", args[0], err)
				}
				return err
			}
			return write(cmd, raw, func(w io.Writer) { printITRepairRun(w, decided) })
		},
	}
	approve.Flags().BoolVar(&reject, "reject", false, "Say no to the repair instead")

	stop := &cobra.Command{
		Use:   "stop-all",
		Short: "Turn all server repairs off now and cancel everything not yet sent",
		Long: `Turn all server repairs off now and cancel everything not yet sent. It does not ask first.
A person turns repairs on again in UteamUP.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := newClient()
			if err != nil {
				return err
			}
			var result struct {
				CancelledRuns int `json:"cancelledRuns"`
			}
			raw, err := callITRepairs(cmd.Context(), api, http.MethodPost, "/stop-all", nil, &result)
			if err != nil {
				if !itRepairRefused(err) {
					return fmt.Errorf("it is not certain that repairs were stopped. Run the command again, it is safe to repeat: %w", err)
				}
				return err
			}
			return write(cmd, raw, func(w io.Writer) {
				fmt.Fprintf(w, "All server repairs are off. Cancelled: %d. A repair already sent to a server is not undone.\n", result.CancelledRuns)
			})
		},
	}

	root.AddCommand(list, get, run, approve, stop, newITRepairFromProblemCommand(newClient, write))
	return root
}

func callITRepairs(ctx context.Context, api *client.APIClient, method, path string, body map[string]any, into any) (json.RawMessage, error) {
	raw, err := api.CallRESTJSON(ctx, method, itRepairsPath+path, body, nil)
	if err != nil {
		var refused *clierrors.APIError
		if errors.As(err, &refused) {
			switch refused.StatusCode {
			case http.StatusForbidden:
				return nil, fmt.Errorf("you do not have access to this server repair action: %w", err)
			case http.StatusNotFound:
				return nil, fmt.Errorf("the repair was not found: %w", err)
			case http.StatusConflict:
				return nil, fmt.Errorf("nothing was changed. The repair is closed or has changed, look at it again: %w", err)
			}
		}
		return nil, err
	}
	if err = json.Unmarshal(raw, into); err != nil {
		return nil, fmt.Errorf("the answer from UteamUP could not be read: %w", err)
	}
	return raw, nil
}

// itRepairRefused is true when the server said no, so nothing happened. After any other error the
// request may have been carried out.
func itRepairRefused(err error) bool {
	var refused *clierrors.APIError
	return errors.As(err, &refused) && refused.StatusCode >= 400 && refused.StatusCode < 500
}

// confirmITRepair shows the consequence before the question.
func confirmITRepair(cmd *cobra.Command, name, target, consequence, question string) error {
	if strings.TrimSpace(consequence) == "" {
		return errors.New("nothing was sent. The server did not say what this repair does")
	}
	return askYesNo(cmd, question, func(w io.Writer) {
		fmt.Fprintf(w, "Repair: %s\nTarget: %s\nConsequence: %s\n", plainTableText(name), plainTableText(target), plainTableText(consequence))
	})
}

// askYesNo shows what is about to happen and then asks. It writes to stderr, so stdout stays valid
// JSON. Only a clear yes from a terminal continues.
func askYesNo(cmd *cobra.Command, question string, show func(io.Writer)) error {
	in := cmd.InOrStdin()
	if file, ok := in.(*os.File); ok && !term.IsTerminal(int(file.Fd())) {
		return errors.New("run this in a terminal: a person has to read what happens and answer yes or no")
	}
	w := cmd.ErrOrStderr()
	show(w)
	fmt.Fprintf(w, "\n%s [y/N] ", question)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("nothing was sent. The answer could not be read: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return errors.New("nothing was sent")
}

// writeITAnswer prints the table, or the server's whole answer as JSON or YAML.
func writeITAnswer(w io.Writer, asJSON bool, raw json.RawMessage, table func(io.Writer)) error {
	if asJSON {
		outputFormat = "json"
	}
	style, err := knowledgeFormat(outputFormat)
	if err != nil {
		return err
	}
	if style != "table" {
		return writeKnowledgeData(w, style, raw)
	}
	table(w)
	return nil
}

func printITRepairs(w io.Writer, o itRepairOverview) {
	fmt.Fprintf(w, "Repairs are on: %t\n", o.Enabled)
	if !o.Available {
		fmt.Fprintln(w, "Servers cannot receive repairs yet. Nothing can be run or approved.")
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "\nPLAN GUID\tNAME\tACTION\tTARGET\tLEVEL\tACTIVE\tPROTECTED\tAUTOMATIC\tSUCCESSES\tCONSEQUENCE")
	for _, p := range o.Plans {
		automatic := "locked"
		if p.AutomaticUnlocked {
			automatic = "unlocked"
		}
		printITRepairRow(table, p.PlanGUID, p.Name, p.Action, p.Target, p.Level, fmt.Sprint(p.IsActive), fmt.Sprint(p.IsProtected),
			automatic, fmt.Sprintf("%d of %d", p.Successes, p.SuccessesNeeded), p.Consequence)
	}
	_ = table.Flush()
	fmt.Fprintln(table, "\nRUN GUID\tNAME\tTARGET\tSTATE\tREASON\tCREATED (UTC)\tEXPIRES (UTC)\tALERT GUID")
	for _, r := range o.Runs {
		printITRepairRow(table, r.RunGUID, r.Name, r.Target, r.State, r.Reason, r.CreatedAtUtc, r.ExpiresAtUtc, r.AlertGUID)
	}
	_ = table.Flush()
}

func printITRepairRun(w io.Writer, r itRepairRun) {
	for _, line := range [][2]string{{"Run", r.RunGUID}, {"Repair", r.Name}, {"Target", r.Target}, {"Consequence", r.Consequence},
		{"State", r.State}, {"Reason", r.Reason}, {"Expires (UTC)", r.ExpiresAtUtc}, {"Work order", r.WorkorderGUID}} {
		if line[1] != "" {
			fmt.Fprintf(w, "%s: %s\n", line[0], plainTableText(line[1]))
		}
	}
	if r.waiting() {
		fmt.Fprintln(w, "Waiting for a signed-in person's answer. Nothing runs until then.")
	}
}

func printITRepairRow(w io.Writer, cells ...string) {
	for i, cell := range cells {
		cells[i] = plainTableText(cell)
	}
	fmt.Fprintln(w, strings.Join(cells, "\t"))
}
