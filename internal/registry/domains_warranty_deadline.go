package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/uteamup/cli/internal/security"
)

type warrantyDeadlineMatch struct {
	Source   struct{ FailureGuid string }
	Warranty struct {
		WarrantyGuid, Title string
		ClaimDeadline       *string
	}
}

// recordedDeadline returns the agreement's last filing day, or "" when none is recorded.
// The end of coverage is never a substitute.
func recordedDeadline(value *string) (string, error) {
	if value == nil {
		return "", nil
	}
	if _, err := time.Parse(time.DateOnly, *value); err != nil {
		return "", fmt.Errorf("the reply contains an invalid filing deadline")
	}
	return *value, nil
}

// printFilingDeadlines lists each match below the table, which shortens nested records.
// JSON and YAML already carry claimDeadline unchanged.
func printFilingDeadlines(w io.Writer, action Action, raw json.RawMessage) error {
	var matches []warrantyDeadlineMatch
	switch action.ToolName {
	case warrantyFindMoneyTool:
		var report struct {
			Candidates []struct{ Matches []warrantyDeadlineMatch }
		}
		if err := json.Unmarshal(raw, &report); err != nil {
			return fmt.Errorf("reading warranty matches: %w", err)
		}
		for _, candidate := range report.Candidates {
			matches = append(matches, candidate.Matches...)
		}
	case warrantyEvidenceTool:
		var match warrantyDeadlineMatch
		if err := json.Unmarshal(raw, &match); err != nil {
			return fmt.Errorf("reading warranty match: %w", err)
		}
		if match.Warranty.WarrantyGuid != "" {
			matches = append(matches, match)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	fmt.Fprintln(w, "\nFiling deadlines (the last day counts in full, UTC):")
	for _, match := range matches {
		deadline, err := recordedDeadline(match.Warranty.ClaimDeadline)
		if err != nil {
			return err
		}
		if deadline == "" {
			deadline = "unknown, check the warranty terms"
		}
		fmt.Fprintf(w, "  %s  warranty %s  failure %s  %s\n", deadline, security.SafeText(match.Warranty.WarrantyGuid),
			security.SafeText(match.Source.FailureGuid), security.SafeText(match.Warranty.Title))
	}
	return nil
}
