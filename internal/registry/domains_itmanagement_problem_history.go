package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"text/tabwriter"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

// itProblemHistoryAction mirrors ITProblemFixController.History. Answering what fixed it stays with a person in the web app.
func itProblemHistoryAction(problem []ArgDef) Action {
	return Action{
		Group:           "problem",
		Name:            "history",
		Description:     "Show earlier times the same IT fault happened, what fixed it and how long that held",
		ToolName:        "UteamupITManagementProblemHistory",
		HTTPMethod:      http.MethodGet,
		RESTPath:        "problems/{problemGuid}/history",
		Args:            problem,
		RejectExtraArgs: true,
		renderTable:     renderITProblemHistory,
		explainError:    explainITProblemHistoryError,
	}
}

func explainITProblemHistoryError(err error) error {
	var refused *clierrors.APIError
	if errors.As(err, &refused) {
		switch refused.StatusCode {
		case http.StatusForbidden:
			return fmt.Errorf("the history of IT problems is a preview that may be switched off for you, or you lack ITManagement.View: %w", err)
		case http.StatusNotFound:
			return fmt.Errorf("the problem was not found, or this server version does not have the history yet: %w", err)
		}
	}
	return err
}

var (
	itProblemOutcomes = map[string]string{
		"open":     "Still open",
		"watching": "Fixed less than a day ago",
		"held":     "Held",
		"returned": "Came back within a day",
	}
	itProblemFixKinds = map[string]string{
		"recoveredByItself": "Recovered by itself",
		"notAFault":         "Was not a fault",
	}
)

func renderITProblemHistory(w io.Writer, data json.RawMessage) error {
	var report struct {
		ProblemGUID     string `json:"problemGuid"`
		Cause           string `json:"cause"`
		Where           string `json:"where"`
		TimesLast30Days int    `json:"timesLast30Days"`
		AskAbout        string `json:"askAbout"`
		LastWorked      *struct {
			WhatWasDone string `json:"whatWasDone"`
			By          string `json:"by"`
			AtUTC       string `json:"atUtc"`
			HeldMinutes int64  `json:"heldMinutes"`
		} `json:"lastWorked"`
		RootCause struct {
			Recommended  bool   `json:"recommended"`
			AnalysisGUID string `json:"analysisGuid"`
		} `json:"rootCause"`
		HasMore     bool `json:"hasMore"`
		Occurrences []struct {
			ProblemGUID    string `json:"problemGuid"`
			StartedAtUTC   string `json:"startedAtUtc"`
			Outcome        string `json:"outcome"`
			HeldMinutes    *int64 `json:"heldMinutes"`
			DifferentCause bool   `json:"differentCause"`
			Note           string `json:"note"`
			Answer         *struct {
				Kind        string `json:"kind"`
				WhatWasDone string `json:"whatWasDone"`
			} `json:"answer"`
		} `json:"occurrences"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return fmt.Errorf("reading the problem history: %w", err)
	}
	if report.ProblemGUID == "" || report.Occurrences == nil {
		return errors.New("unexpected response from UteamUP: the problem or its history is missing")
	}

	fmt.Fprintf(w, "Problem: %s\n", security.SafeText(report.Cause))
	if report.Where != "" {
		fmt.Fprintf(w, "Where: %s\n", security.SafeText(report.Where))
	}
	fmt.Fprintf(w, "Times in the last 30 days: %d\n", report.TimesLast30Days)
	if fix := report.LastWorked; fix != nil {
		by := ""
		if fix.By != "" {
			by = ", by " + security.SafeText(fix.By)
		}
		fmt.Fprintf(w, "What worked last time: %s (%s UTC%s). It held for %s.\n", security.SafeText(fix.WhatWasDone),
			itGuideTime(fix.AtUTC), by, HeldFor(fix.HeldMinutes))
	} else {
		fmt.Fprintln(w, "No fix is known to hold for a day or longer.")
	}

	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "\nSTARTED (UTC)\tOUTCOME\tHELD FOR\tWHAT FIXED IT\tNOTE\tPROBLEM GUID")
	for _, entry := range report.Occurrences {
		held, fixed := "-", "-"
		if entry.HeldMinutes != nil {
			held = HeldFor(*entry.HeldMinutes)
		}
		if answer := entry.Answer; answer != nil {
			if fixed = security.SafeText(answer.WhatWasDone); answer.Kind != "fixed" || fixed == "" {
				fixed = itGuideWord(itProblemFixKinds, answer.Kind)
			}
		}
		if entry.DifferentCause {
			fixed += " (different cause)"
		}
		note := "-"
		if entry.Note != "" {
			note = security.SafeText(entry.Note)
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", itGuideTime(entry.StartedAtUTC), itGuideWord(itProblemOutcomes, entry.Outcome),
			held, fixed, note, security.SafeText(entry.ProblemGUID))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	if report.HasMore {
		fmt.Fprintln(w, "\nOlder times exist but are not shown.")
	}
	if report.AskAbout != "" {
		fmt.Fprintln(w, "\nNobody has said what fixed it the last time. Answer that on the problem's page in UteamUP.")
	}
	if report.RootCause.AnalysisGUID != "" {
		fmt.Fprintf(w, "\nRoot cause analysis: %s\n", security.SafeText(report.RootCause.AnalysisGUID))
	} else if report.RootCause.Recommended {
		fmt.Fprintln(w, "\nThis comes back often. Open a root cause analysis in UteamUP, even if the fix works.")
	}
	if report.LastWorked != nil && uuidValuePattern.MatchString(report.ProblemGUID) {
		fmt.Fprintf(w, "\nSee if this can become a repair:\n  uteamup it repair from-problem %s\n", report.ProblemGUID)
	}
	return nil
}

// HeldFor writes how long a fix held, in days and hours.
func HeldFor(minutes int64) string {
	switch {
	case minutes >= 24*60:
		return fmt.Sprintf("%d d %d h", minutes/(24*60), minutes%(24*60)/60)
	case minutes >= 60:
		return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
	}
	return fmt.Sprintf("%d min", minutes)
}
