package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
)

type flowRecovery struct {
	AutomationGUID      string `json:"automationGuid"`
	PublishedVersion    int    `json:"publishedVersion"`
	ConsecutiveFailures int    `json:"consecutiveFailures"`
	Paused              bool   `json:"paused"`
	RecoveryGUID        string `json:"recoveryGuid"`
	Status              string `json:"status"`
	Reason              string `json:"reason"`
	RunGUID             string `json:"runGuid"`
	NodeID              string `json:"nodeId"`
	ErrorCode           string `json:"errorCode"`
	FromResourceGUID    string `json:"fromResourceGuid"`
	ToResourceGUID      string `json:"toResourceGuid"`
	ComparedRuns        int    `json:"comparedRuns"`
	MatchingFailures    int    `json:"matchingFailures"`
	PreviousVersion     *int   `json:"previousVersion"`
	ExpectedUpdatedAt   string `json:"expectedUpdatedAt"`
	CanApprove          bool   `json:"canApprove"`
	CanRollback         bool   `json:"canRollback"`
}

var errRecoveryChanged = errors.New("nothing was changed here. The workflow, the inventory or a limit changed after your review, run ut it flow diagnose again")

var flowRecoveryReasons = map[string]string{
	"monitoring":              "No repair is needed or proposed.",
	"reviewRequired":          "The cause is not clear enough for a repair. A person must review the failed run.",
	"checkInfrastructure":     "The server or service did not respond as expected. The workflow itself is probably not the cause.",
	"reviewAllowedAction":     "The step uses an action that is not available. A person must review it.",
	"checkInventory":          "No single confirmed replacement was found in the IT inventory.",
	"repeatedFailure":         "The same failure was already diagnosed for this version. A person must review it.",
	"weeklyLimit":             "The limit for repairs in one week is reached. A person must review it.",
	"resourceMoved":           "The IT resource this step reads was replaced in the inventory.",
	"repairFailed":            "The repair failed, so the previous version was restored.",
	"manualRollback":          "A person rolled the repair back.",
	"priorVersionUnavailable": "The previous version could not be restored. A person must review the workflow.",
}

// flowRecoveryCall reads or decides a recovery, keeping the raw reply for json and yaml output.
func flowRecoveryCall(ctx context.Context, api *client.APIClient, method, id, action string, body map[string]any) (*flowRecovery, json.RawMessage, error) {
	var raw json.RawMessage
	if err := flowCall(ctx, api, method, "/by-guid/"+id+"/recovery"+action, body, &raw); err != nil {
		return nil, nil, err
	}
	var recovery flowRecovery
	if json.Unmarshal(raw, &recovery) != nil || recovery.AutomationGUID != id || recovery.Status == "" || recovery.ExpectedUpdatedAt == "" {
		return nil, nil, errors.New("unexpected workflow response from UteamUP")
	}
	return &recovery, raw, nil
}

func readFlowRecovery(ctx context.Context, api *client.APIClient, id string) (*flowRecovery, json.RawMessage, error) {
	recovery, raw, err := flowRecoveryCall(ctx, api, http.MethodGet, id, "", nil)
	switch flowStatus(err) {
	case http.StatusForbidden:
		err = fmt.Errorf("you need Automation.View and ITManagement.View, and the company needs Automations, Workflow Builder and IT Management: %w", err)
	case http.StatusNotFound:
		err = fmt.Errorf("no diagnosis is available. The workflow must be published and read from the IT inventory: %w", err)
	}
	return recovery, raw, err
}

func printFlowRecovery(out io.Writer, r *flowRecovery) {
	state := "not paused"
	if r.Paused {
		state = "paused, handle incidents manually"
	}
	fmt.Fprintf(out, "Published version %d, %s. Failures in a row: %d\n", r.PublishedVersion, state, r.ConsecutiveFailures)
	reason, known := flowRecoveryReasons[r.Reason]
	if !known {
		reason = r.Reason
	}
	fmt.Fprintf(out, "Repair status: %s. %s\n", plainTableText(r.Status), plainTableText(reason))
	if r.RecoveryGUID == "" {
		return
	}
	if r.NodeID != "" {
		fmt.Fprintf(out, "Failed step: %s (%s)\n", plainTableText(r.NodeID), plainTableText(firstText(r.ErrorCode, "no error code")))
	}
	if r.RunGUID != "" {
		fmt.Fprintf(out, "Failed run: ut it flow detail %s\n", plainTableText(r.RunGUID))
	}
	if r.FromResourceGUID != "" && r.ToResourceGUID != "" {
		fmt.Fprintln(out)
		printFlowRows(out, [][]string{{"STEP", "SETTING", "BEFORE REPAIR", "WITH REPAIR"},
			{r.NodeID, "resourceGuid", r.FromResourceGUID, r.ToResourceGUID}})
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "%d of %d earlier runs failed the same way. This compares history only: nothing was run, and it does not prove a repair works.\n",
		r.MatchingFailures, r.ComparedRuns)
}

func (f flowCLI) diagnose() *cobra.Command {
	return &cobra.Command{
		Use: "diagnose <flow-guid>", Args: cobra.ExactArgs(1),
		Short: "Show why an IT workflow is failing and any proposed repair (no credits)",
		Long: `Show why an IT workflow is failing and any proposed repair. Uses no AI credits, runs nothing and
changes nothing. Requires Automation.View and ITManagement.View.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			recovery, raw, err := readFlowRecovery(cmd.Context(), api, id)
			if err != nil {
				return err
			}
			return f.emit(raw, func() {
				out := cmd.OutOrStdout()
				printFlowRecovery(out, recovery)
				switch recovery.Status {
				case "proposed":
					fmt.Fprintf(out, "Review the repair: ut it flow approve %s\n", id)
				case "active":
					fmt.Fprintf(out, "Undo the repair: ut it flow rollback %s\n", id)
				}
			})
		},
	}
}

func (f flowCLI) versions() *cobra.Command {
	return &cobra.Command{
		Use: "versions <flow-guid>", Args: cobra.ExactArgs(1),
		Short: "List published versions and which one is in use",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var raw json.RawMessage
			if err = flowCall(cmd.Context(), api, http.MethodGet, "/by-guid/"+id+"/versions", nil, &raw); err != nil {
				return err
			}
			var versions []struct {
				Version             int    `json:"version"`
				Note                string `json:"note"`
				PublishedByUserGUID string `json:"publishedByUserGuid"`
				PublishedAtUtc      string `json:"publishedAtUtc"`
				IsCurrent           bool   `json:"isCurrent"`
			}
			if json.Unmarshal(raw, &versions) != nil || versions == nil {
				return errors.New("unexpected workflow response from UteamUP")
			}
			return f.emit(raw, func() {
				out := cmd.OutOrStdout()
				if len(versions) == 0 {
					fmt.Fprintln(out, "Nothing has been published yet.")
					return
				}
				rows := [][]string{{"VERSION", "IN USE", "PUBLISHED", "BY", "NOTE"}}
				for _, v := range versions {
					current := ""
					if v.IsCurrent {
						current = "yes"
					}
					rows = append(rows, []string{strconv.Itoa(v.Version), current, v.PublishedAtUtc, v.PublishedByUserGUID, v.Note})
				}
				printFlowRows(out, rows)
			})
		},
	}
}

func (f flowCLI) approve() *cobra.Command {
	return f.decideRecovery("approve", "Review a proposed repair, then publish it when you confirm",
		`Review a proposed repair, then publish it when you confirm. The review prints the exact command.
Approving publishes a new version and turns the workflow back on.`)
}

func (f flowCLI) rollback() *cobra.Command {
	return f.decideRecovery("rollback", "Review an active repair, then undo it when you confirm",
		`Review an active repair, then undo it when you confirm. The review prints the exact command.
Rolling back restores the version from before the repair and leaves the workflow paused.`)
}

func (f flowCLI) decideRecovery(action, short, long string) *cobra.Command {
	var recoveryGUID string
	var review flowReview
	cmd := &cobra.Command{
		Use: action + " <flow-guid>", Args: cobra.ExactArgs(1), Short: short,
		Long: long + `
A person signed in as themselves must confirm, API keys are refused. Requires Automation.View,
ITManagement.View, Automation.Update and Automation.Publish.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			if review.confirm != (review.revision != "") || review.confirm != (recoveryGUID != "") {
				return errors.New("review first without these flags, then use --confirm, --recovery-guid and --expected-updated-at together")
			}
			if review.confirm {
				if recoveryGUID, err = flowGUID("recovery", recoveryGUID); err != nil {
					return err
				}
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			if review.confirm {
				return f.confirmRecovery(cmd, api, action, id, recoveryGUID, review.revision)
			}
			recovery, raw, err := readFlowRecovery(cmd.Context(), api, id)
			if err != nil {
				return err
			}
			wanted, allowed := "proposed", recovery.CanApprove
			if action == "rollback" {
				wanted, allowed = "active", recovery.CanRollback
			}
			return f.emit(map[string]any{"recovery": raw, "changed": false}, func() {
				out := cmd.OutOrStdout()
				printFlowRecovery(out, recovery)
				switch {
				case allowed && validPublicGUID(recovery.RecoveryGUID):
					effect := "This publishes the repair and turns the workflow back on."
					if action == "rollback" {
						effect = "This undoes the repair and leaves the workflow paused."
						if recovery.PreviousVersion != nil {
							effect = fmt.Sprintf("This restores version %d and leaves the workflow paused.", *recovery.PreviousVersion)
						}
					}
					fmt.Fprintf(out, "\nNothing has been changed. %s To confirm:\n  ut it flow %s %s --confirm --recovery-guid %s --expected-updated-at %s\n",
						effect, action, id, recovery.RecoveryGUID, shellQuote(recovery.ExpectedUpdatedAt))
				case recovery.Status == wanted:
					fmt.Fprintf(out, "\nNothing has been changed. %s\n", recoveryNeedsPerson(id))
				default:
					fmt.Fprintf(out, "\nThere is no %s repair to %s.\n", wanted, map[string]string{"approve": "approve", "rollback": "roll back"}[action])
				}
			})
		},
	}
	cmd.Flags().StringVar(&recoveryGUID, "recovery-guid", "", "Repair you reviewed, required with --confirm")
	cmd.Flags().BoolVar(&review.confirm, "confirm", false, "Confirm the repair and revision you reviewed")
	cmd.Flags().StringVar(&review.revision, "expected-updated-at", "", "Workflow revision you reviewed, required with --confirm")
	return cmd
}

func recoveryNeedsPerson(id string) string {
	return "A person signed in as themselves, with permission to update and publish, must review it in UteamUP at /automations/" + id
}

func (f flowCLI) confirmRecovery(cmd *cobra.Command, api *client.APIClient, action, id, recoveryGUID, revision string) error {
	recovery, raw, err := flowRecoveryCall(cmd.Context(), api, http.MethodPost, id, "/"+action,
		map[string]any{"recoveryGuid": recoveryGUID, "expectedUpdatedAt": revision})
	switch {
	case flowStatus(err) == http.StatusConflict:
		return errRecoveryChanged
	case flowStatus(err) == http.StatusForbidden:
		return fmt.Errorf("nothing was changed. %s: %w", recoveryNeedsPerson(id), err)
	case err != nil:
		return unconfirmed(err, "ut it flow diagnose "+id)
	}
	// The server can answer a rollback with "manual": paused, but the previous version is not back.
	done := recovery.Status == "active"
	if action == "rollback" {
		done = recovery.Status == "rolledBack"
	}
	if err = f.emit(map[string]any{"recovery": raw, "changed": done}, func() {
		out := cmd.OutOrStdout()
		printFlowRecovery(out, recovery)
		switch {
		case done && action == "approve":
			fmt.Fprintf(out, "\nPublished version %d and turned the workflow on.\nFollow it: ut it flow runs %s\nUndo it: ut it flow rollback %s\n", recovery.PublishedVersion, id, id)
		case done:
			fmt.Fprintf(out, "\nRestored version %d. The workflow is paused until a person has reviewed it.\n", recovery.PublishedVersion)
		}
	}); err != nil {
		return err
	}
	if !done {
		return fmt.Errorf("the %s did not complete, the repair status is %s. Review the workflow in UteamUP at /automations/%s",
			action, plainTableText(recovery.Status), id)
	}
	return nil
}
