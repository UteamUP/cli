package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/registry"
)

const (
	itProblemsPath = "/api/itmanagement/problems/"
	// UPMate gets two minutes on the server. Hanging up earlier hides whether the draft was made and charged.
	itRepairDraftTimeout = 3 * time.Minute
)

// Only what the text output needs. JSON and YAML pass the server's whole answer on.
type itProblemRepair struct {
	ProblemGUID string `json:"problemGuid"`
	Unavailable string `json:"unavailable"`
	Source      *struct {
		WhatWasDone string `json:"whatWasDone"`
		HeldMinutes int64  `json:"heldMinutes"`
	} `json:"source"`
	MaximumCredits *int   `json:"maximumCredits"`
	DraftVersion   string `json:"draftVersion"`
	Draft          *struct {
		AgentGUID   string          `json:"agentGuid"`
		CommandName string          `json:"commandName"`
		Values      json.RawMessage `json:"values"`
		Target      string          `json:"target"`
		Name        string          `json:"name"`
		Consequence string          `json:"consequence"`
	} `json:"draft"`
	PlanGUIDs []string `json:"planGuids"`
}

type itProblemRepairDraftResult struct {
	Outcome         string          `json:"outcome"`
	CreditsCharged  int             `json:"creditsCharged"`
	RefundUncertain bool            `json:"refundUncertain"`
	Repair          itProblemRepair `json:"repair"`
}

var itProblemRepairUnavailable = map[string]string{
	"firstTime":     "this is the first time it happened, so there is no earlier fix to build on",
	"nothingWorked": "no fix is known to hold for a day or longer. First say what fixed it on the problem's page in UteamUP",
	"noRule":        "the alert has no alert rule or no server to connect a repair to",
	"repairExists":  "a repair was already made from this fix",
	"noAccess":      "you need ITManagement.Alert.Update and ITCommand.View",
}

// newITRepairFromProblemCommand reads the offer and can pay for a draft. It never approves: the backend
// accepts that only from a signed-in person, who edits the steps in the web app first.
func newITRepairFromProblemCommand(newClient func() (*client.APIClient, error),
	write func(*cobra.Command, json.RawMessage, func(io.Writer)) error) *cobra.Command {
	var agentGUID string
	cmd := &cobra.Command{
		Use:   "from-problem <problem-guid>",
		Short: "Show if what worked last time can become a repair, and let UPMate draft it",
		Long: `Show if what worked last time can become a repair. Reading is free.
With --agent, UPMate drafts a repair for that server. The price is shown first and you answer yes or no, so it
needs a terminal. A draft runs nothing. A signed-in person edits and approves it in UteamUP.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !validPublicGUID(args[0]) {
				return errors.New("the problem must be a GUID")
			}
			drafting := cmd.Flags().Changed("agent")
			if drafting && !validPublicGUID(agentGUID) {
				return errors.New("--agent must be a GUID")
			}
			api, err := newClient()
			if err != nil {
				return err
			}
			path := itProblemsPath + args[0] + "/repair"
			page := "the problem's page in UteamUP"
			if link := clierrors.PersonLink(api.NeedsPersonAt("", "/it-management?tab=problems&problemGuid="+args[0])); link != "" {
				page = link
			}

			raw, err := api.CallRESTJSON(cmd.Context(), http.MethodGet, path, nil, nil)
			if err != nil {
				return explainITProblemRepair(err, args[0], false)
			}
			var offer itProblemRepair
			if err = json.Unmarshal(raw, &offer); err != nil {
				return fmt.Errorf("the answer from UteamUP could not be read: %w", err)
			}
			if offer.ProblemGUID == "" || offer.MaximumCredits == nil || *offer.MaximumCredits < 0 {
				return errors.New("unexpected answer from UteamUP: the problem or the price is missing")
			}
			if !drafting {
				return write(cmd, raw, func(w io.Writer) {
					printITProblemRepair(w, offer, page)
					if offer.Unavailable == "" {
						fmt.Fprintf(w, "\nLet UPMate draft a repair. You see the price again and answer yes or no:\n  uteamup it repair from-problem %s --agent <agent GUID>\n", args[0])
					}
				})
			}
			if offer.Unavailable != "" {
				return fmt.Errorf("UPMate cannot draft a repair: %s. Nothing was charged", itProblemRepairReason(offer.Unavailable))
			}
			if !validPublicGUID(offer.DraftVersion) {
				return errors.New("unexpected answer from UteamUP: the draft version is missing. Nothing was charged")
			}
			if err = askYesNo(cmd, fmt.Sprintf("Let UPMate draft this repair for at most %d AI credits?", *offer.MaximumCredits), func(w io.Writer) {
				printITProblemRepair(w, offer, page)
				fmt.Fprintf(w, "\nServer (agent GUID): %s\nOnly a finished draft costs credits. Nothing runs on the server.\n", agentGUID)
				if offer.Draft != nil {
					fmt.Fprintln(w, "The new draft replaces the one above.")
				}
			}); err != nil {
				return err
			}

			// Version and price as shown. The server refuses if the fix or the price has changed since.
			raw, err = api.WithMinimumTimeout(itRepairDraftTimeout).CallRESTJSON(cmd.Context(), http.MethodPost, path+"/draft", map[string]any{
				"agentGuid": agentGUID, "draftVersion": offer.DraftVersion, "maximumCredits": *offer.MaximumCredits, "confirmed": true}, nil)
			if err != nil {
				return explainITProblemRepair(err, args[0], true)
			}
			var result itProblemRepairDraftResult
			if err = json.Unmarshal(raw, &result); err != nil || result.Outcome == "" {
				return fmt.Errorf("it is not certain that a draft was made or charged. Look with \"uteamup it repair from-problem %s\" before you try again", args[0])
			}
			if err = write(cmd, raw, func(w io.Writer) {
				if result.Outcome == "drafted" {
					fmt.Fprintln(w, "UPMate made a draft. Nothing has run and nothing is set up.")
				}
				fmt.Fprintf(w, "Charged: %d AI credits\n", result.CreditsCharged)
				if result.RefundUncertain {
					fmt.Fprintln(w, "The refund is not confirmed. Check your credits in UteamUP.")
				}
				if result.Outcome == "drafted" {
					fmt.Fprintln(w)
					printITProblemRepairDraft(w, result.Repair, page)
				}
			}); err != nil {
				return err
			}
			switch result.Outcome {
			case "drafted":
				return nil
			case "noCommands":
				return errors.New("no draft was made. This server has no approved commands, or its commands are blocked")
			case "noMatch":
				return errors.New("no draft was made. None of the server's approved commands does what worked last time")
			case "notEnoughCredits":
				return errors.New("no draft was made. Your company does not have enough AI credits left. Add credits in UteamUP and try again")
			case "failed":
				return errors.New("no draft was made. UPMate could not finish. Try again later")
			}
			return fmt.Errorf("no draft was confirmed. The server answered %s", plainTableText(result.Outcome))
		},
	}
	cmd.Flags().StringVar(&agentGUID, "agent", "", "Agent GUID of the server to repair. Asks UPMate for a draft, which costs credits")
	return cmd
}

func explainITProblemRepair(err error, problem string, drafting bool) error {
	var refused *clierrors.APIError
	var auth *clierrors.AuthError
	var signedOut *clierrors.NotAuthenticatedError
	answered := errors.As(err, &refused)
	switch {
	case errors.As(err, &auth), errors.As(err, &signedOut):
		return err
	case answered && refused.StatusCode == http.StatusForbidden && drafting:
		return fmt.Errorf("you cannot draft this repair. The preview may be switched off, you lack ITManagement.Alert.Update or ITCommand.View, or the API key does not belong to a person: %w", err)
	case answered && refused.StatusCode == http.StatusForbidden:
		return fmt.Errorf("repairs from earlier fixes are a preview that may be switched off for you, or you lack ITManagement.View: %w", err)
	case answered && refused.StatusCode == http.StatusNotFound && drafting:
		return fmt.Errorf("the problem or the server was not found: %w", err)
	case answered && refused.StatusCode == http.StatusNotFound:
		return fmt.Errorf("the problem was not found, or this server version does not have this preview yet: %w", err)
	case answered && refused.StatusCode == http.StatusConflict && drafting:
		return fmt.Errorf("nothing was drafted or charged. The fix or the price has changed, run the command again to see it: %w", err)
	case drafting && (!answered || refused.StatusCode >= http.StatusInternalServerError || refused.StatusCode == http.StatusRequestTimeout):
		return fmt.Errorf("it is not certain that a draft was made or charged. Look with \"uteamup it repair from-problem %s\" before you try again: %w", problem, err)
	}
	return err
}

func itProblemRepairReason(code string) string {
	if reason, known := itProblemRepairUnavailable[code]; known {
		return reason
	}
	return plainTableText(code)
}

func printITProblemRepair(w io.Writer, r itProblemRepair, page string) {
	if r.Source != nil {
		fmt.Fprintf(w, "What worked last time: %s\n", plainTableText(r.Source.WhatWasDone))
		fmt.Fprintf(w, "It held for: %s\n", registry.HeldFor(r.Source.HeldMinutes))
	} else {
		fmt.Fprintln(w, "No fix is known to hold for a day or longer.")
	}
	for _, plan := range r.PlanGUIDs {
		fmt.Fprintf(w, "Repair already made: %s\n", plainTableText(plan))
	}
	if r.Unavailable != "" {
		fmt.Fprintf(w, "UPMate cannot draft a repair: %s.\n", itProblemRepairReason(r.Unavailable))
	} else {
		fmt.Fprintf(w, "Highest price: %d AI credits\n", *r.MaximumCredits)
	}
	if r.Draft != nil {
		fmt.Fprintln(w)
		printITProblemRepairDraft(w, r, page)
	}
}

func printITProblemRepairDraft(w io.Writer, r itProblemRepair, page string) {
	if d := r.Draft; d != nil {
		target := plainTableText(d.Target)
		fmt.Fprintf(w, "Draft: %s\nServer (agent GUID): %s\nConsequence: %s\n", plainTableText(d.Name), plainTableText(d.AgentGUID), plainTableText(d.Consequence))
		values := ""
		var compact bytes.Buffer
		if json.Compact(&compact, d.Values) == nil && compact.String() != "{}" && compact.String() != "null" {
			values = " with " + plainTableText(compact.String())
		}
		fmt.Fprintf(w, "  1. Check %s\n  2. Run \"%s\"%s\n  3. Check %s again\n  4. Open a work order if it did not help\n",
			target, plainTableText(d.CommandName), values, target)
	}
	fmt.Fprintf(w, "A signed-in person edits and approves the draft here:\n  %s\n", page)
}
