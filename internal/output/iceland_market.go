package output

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/uteamup/cli/internal/security"
)

const missingValue = "Missing"

func decodeTable(data json.RawMessage, target any) error {
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	return nil
}

func writeRows(rows [][]string) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = security.SafeText(cell)
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	return w.Flush()
}

func textOr(value *string, fallback string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return fallback
	}
	return *value
}

// PrintOutageReport shows one page of a draft. Figures the server lacks read Missing, never zero,
// and nothing is added up: the page may not be the whole month.
func PrintOutageReport(data json.RawMessage) error {
	var report struct {
		FromUtc        string `json:"fromUtc"`
		ToUtcExclusive string `json:"toUtcExclusive"`
		Rows           []struct {
			ChangeGUID      string   `json:"changeGuid"`
			AssetName       string   `json:"assetName"`
			ChangedAt       string   `json:"changedAt"`
			EndedAt         *string  `json:"endedAt"`
			DurationMinutes *int     `json:"durationMinutes"`
			Reason          *string  `json:"reason"`
			CrossesMonth    bool     `json:"crossesMonth"`
			MissingFields   []string `json:"missingFields"`
		} `json:"rows"`
		NextAfterGUID *string  `json:"nextAfterGuid"`
		MissingFields []string `json:"missingFields"`
	}
	if err := decodeTable(data, &report); err != nil {
		return err
	}
	fmt.Println("PREVIEW DRAFT: candidate outages for review. This cannot be submitted to a utility.")
	for _, field := range report.MissingFields {
		if field == "utilityTemplate" {
			field = "the utility's report template (utilityTemplate)"
		}
		fmt.Printf("Missing for submission: %s\n", security.SafeText(field))
	}
	fmt.Printf("Period (UTC): %s up to %s\n\n", security.SafeText(report.FromUtc), security.SafeText(report.ToUtcExclusive))
	if len(report.Rows) == 0 {
		fmt.Println("No candidate outages are recorded here. That does not show that there were none.")
	} else {
		rows := [][]string{{"ASSET", "STARTED", "ENDED", "MINUTES (WHOLE EVENT)", "CUSTOMERS", "UNSERVED KWH", "OTHER MONTH", "REASON", "CHANGE GUID"}}
		crosses := false
		for _, row := range report.Rows {
			ended, minutes, reason := textOr(row.EndedAt, missingValue), missingValue, textOr(row.Reason, missingValue)
			if slices.Contains(row.MissingFields, "endedAt") {
				ended = missingValue
			}
			if row.DurationMinutes != nil && !slices.Contains(row.MissingFields, "durationMinutes") {
				minutes = strconv.Itoa(*row.DurationMinutes)
			}
			other := "no"
			if row.CrossesMonth {
				other, crosses = "yes", true
			}
			// The contract has no value for customers or energy, only that they are missing.
			rows = append(rows, []string{row.AssetName, row.ChangedAt, ended, minutes, missingValue, missingValue, other, reason, row.ChangeGUID})
		}
		if err := writeRows(rows); err != nil {
			return err
		}
		if crosses {
			fmt.Println("\nOTHER MONTH yes: the event reaches outside this month. Its minutes cover the whole event, not this month's part.")
		}
	}
	if next := textOr(report.NextAfterGUID, ""); next != "" {
		fmt.Printf("\nThere are more events. Continue with --after-guid %s\n", security.SafeText(next))
	}
	return nil
}

// PrintAssetImportCheck shows a dry run and every row that would be left out.
func PrintAssetImportCheck(data json.RawMessage) error {
	var check struct {
		Source        string `json:"source"`
		ValidRows     int    `json:"validRows"`
		DuplicateRows int    `json:"duplicateRows"`
		Errors        []struct {
			RowNumber int    `json:"rowNumber"`
			Message   string `json:"message"`
		} `json:"errors"`
	}
	if err := decodeTable(data, &check); err != nil {
		return err
	}
	fmt.Println("DRY RUN: nothing was saved.")
	if err := writeRows([][]string{
		{"Source:", check.Source},
		{"Would be created:", strconv.Itoa(check.ValidRows)},
		{"Already registered:", strconv.Itoa(check.DuplicateRows)},
		{"Rows with a problem:", strconv.Itoa(len(check.Errors))},
	}); err != nil || len(check.Errors) == 0 {
		return err
	}
	fmt.Println()
	rows := [][]string{{"ROW", "PROBLEM"}}
	for _, problem := range check.Errors {
		rows = append(rows, []string{strconv.Itoa(problem.RowNumber), problem.Message})
	}
	return writeRows(rows)
}

type vesselPack struct {
	PackGUID        string  `json:"packGuid"`
	VesselName      string  `json:"vesselName"`
	VoyageLabel     *string `json:"voyageLabel"`
	State           string  `json:"state"`
	PlannedReturnAt string  `json:"plannedReturnAt"`
	IsOverdue       bool    `json:"isOverdue"`
	SignedAt        *string `json:"signedAt"`
	ExpiresAt       *string `json:"expiresAt"`
	ClosedAt        *string `json:"closedAt"`
	ReleaseReason   *string `json:"releaseReason"`
	// SigningNotBefore is set only while the pack is Preparing.
	SigningNotBefore *string `json:"signingNotBefore"`
	WorkorderCount   int     `json:"workorderCount"`
	PreparedCount    int     `json:"preparedCount"`
	Contact          struct {
		State         string  `json:"state"`
		LastContactAt *string `json:"lastContactAt"`
	} `json:"contact"`
	Crew struct {
		State          string  `json:"state"`
		ReportedAt     *string `json:"reportedAt"`
		LastKnownCount *int    `json:"lastKnownCount"`
	} `json:"crew"`
	Workorders []struct {
		WorkorderGUID string  `json:"workorderGuid"`
		TicketID      *string `json:"ticketId"`
		Name          string  `json:"name"`
		IsLocked      bool    `json:"isLocked"`
	} `json:"workorders"`
}

func (p vesselPack) contact() string {
	if p.Contact.LastContactAt == nil {
		return p.Contact.State
	}
	return p.Contact.State + ", last " + *p.Contact.LastContactAt
}

// crew never lets an unknown crew read as an empty ship.
func (p vesselPack) crew() string {
	last := "never reported"
	if p.Crew.LastKnownCount != nil {
		last = fmt.Sprintf("%d in the last report, %s", *p.Crew.LastKnownCount, textOr(p.Crew.ReportedAt, "time unknown"))
	}
	if p.Crew.State == "Reported" && p.Crew.LastKnownCount != nil {
		return fmt.Sprintf("%d aboard, reported %s", *p.Crew.LastKnownCount, textOr(p.Crew.ReportedAt, "time unknown"))
	}
	if p.Crew.State == "Ended" {
		return "Voyage ended"
	}
	return "UNKNOWN who is aboard (" + last + ")"
}

func (p vesselPack) plannedReturn() string {
	if p.IsOverdue {
		return p.PlannedReturnAt + " OVERDUE"
	}
	return p.PlannedReturnAt
}

// PrintVesselPacks lists packs with what is and is not known about ship and crew.
func PrintVesselPacks(data json.RawMessage) error {
	var page struct {
		Items     []vesselPack `json:"items"`
		NextAfter *string      `json:"nextAfter"`
	}
	if err := decodeTable(data, &page); err != nil {
		return err
	}
	if len(page.Items) == 0 {
		fmt.Println("(no packs)")
		return nil
	}
	rows := [][]string{{"VESSEL", "STATE", "PLANNED RETURN", "WORK ORDERS", "CONTACT", "CREW", "PACK GUID"}}
	for _, pack := range page.Items {
		rows = append(rows, []string{pack.VesselName, pack.State, pack.plannedReturn(), strconv.Itoa(pack.WorkorderCount), pack.contact(), pack.crew(), pack.PackGUID})
	}
	if err := writeRows(rows); err != nil {
		return err
	}
	if next := textOr(page.NextAfter, ""); next != "" {
		fmt.Printf("\nThere are more packs. Continue with --after %s\n", security.SafeText(next))
	}
	return nil
}

// PrintVesselPack shows one pack and its visible work orders.
func PrintVesselPack(data json.RawMessage) error {
	var pack vesselPack
	if err := decodeTable(data, &pack); err != nil {
		return err
	}
	rows := [][]string{
		{"Pack:", pack.PackGUID}, {"Vessel:", pack.VesselName}, {"Voyage:", textOr(pack.VoyageLabel, "-")},
		{"State:", pack.State}, {"Planned return:", pack.plannedReturn()},
		{"Signed:", textOr(pack.SignedAt, "not yet")},
		{"Readable aboard until:", textOr(pack.ExpiresAt, "-")},
		{"Contact:", pack.contact()}, {"Crew:", pack.crew()},
		{"Work orders prepared:", fmt.Sprintf("%d of %d", pack.PreparedCount, pack.WorkorderCount)},
	}
	if pack.SigningNotBefore != nil {
		rows = append(rows, []string{"Cannot be signed before:", *pack.SigningNotBefore})
	}
	if pack.ClosedAt != nil {
		rows = append(rows, []string{"Closed:", *pack.ClosedAt})
	}
	if pack.ReleaseReason != nil {
		rows = append(rows, []string{"Release reason:", *pack.ReleaseReason})
	}
	if err := writeRows(rows); err != nil {
		return err
	}
	if pack.State == "Aboard" {
		fmt.Println("\nThe work orders are locked ashore until the pack is returned or released. The lock does not expire,")
		fmt.Println("also when the pack does or the Preview is switched off.")
		fmt.Println("This is not clearance to leave port: the signature and content are not verified here. Run vessel pack verify.")
		if expires, err := time.Parse(time.RFC3339, textOr(pack.ExpiresAt, "")); err == nil && time.Now().After(expires) {
			fmt.Println("EXPIRED aboard. The ship must stop using the pack, but its work can still be returned.")
		}
	}
	if pack.State == "Preparing" {
		fmt.Println("\nThe work orders are locked ashore. A departure that nobody finishes is cancelled by itself within about a day.")
		fmt.Println("NOT ready for departure. Repeat vessel pack create with the same --operation-guid, or free the work with vessel pack release.")
	}
	if len(pack.Workorders) > 0 {
		fmt.Println()
		rows = [][]string{{"WORK ORDER", "NAME", "LOCKED", "GUID"}}
		for _, work := range pack.Workorders {
			rows = append(rows, []string{textOr(work.TicketID, "-"), work.Name, yesNo(work.IsLocked), work.WorkorderGUID})
		}
		if err := writeRows(rows); err != nil {
			return err
		}
	}
	if hidden := pack.WorkorderCount - len(pack.Workorders); pack.Workorders != nil && hidden > 0 {
		fmt.Printf("\n%d work orders in the pack are not shown to you.\n", hidden)
	}
	return nil
}

// PrintVesselCandidates lists work that can be taken and the latest allowed return.
func PrintVesselCandidates(data json.RawMessage) error {
	var candidates struct {
		MaxReturnAt string `json:"maxReturnAt"`
		Items       []struct {
			WorkorderGUID string  `json:"workorderGuid"`
			TicketID      *string `json:"ticketId"`
			Name          string  `json:"name"`
			DueDate       *string `json:"dueDate"`
		} `json:"items"`
		Truncated bool `json:"truncated"`
	}
	if err := decodeTable(data, &candidates); err != nil {
		return err
	}
	fmt.Printf("Latest return allowed: %s\n\n", security.SafeText(candidates.MaxReturnAt))
	if len(candidates.Items) == 0 {
		fmt.Println("(no work orders to take)")
		return nil
	}
	rows := [][]string{{"WORK ORDER", "NAME", "DUE", "GUID"}}
	for _, work := range candidates.Items {
		rows = append(rows, []string{textOr(work.TicketID, "-"), work.Name, textOr(work.DueDate, "-"), work.WorkorderGUID})
	}
	if err := writeRows(rows); err != nil {
		return err
	}
	if candidates.Truncated {
		fmt.Println("\nMore work matches than is listed. Choose an earlier --return-at to narrow it.")
	}
	return nil
}

// PrintVesselSigned summarises the manifest. The names of the crew stay in the JSON output.
func PrintVesselSigned(data json.RawMessage) error {
	var signed struct {
		Manifest string `json:"manifest"`
	}
	if err := decodeTable(data, &signed); err != nil {
		return err
	}
	var manifest struct {
		PackGUID              string            `json:"packGuid"`
		VesselName            string            `json:"vesselName"`
		IssuedAt              string            `json:"issuedAt"`
		PlannedReturnAt       string            `json:"plannedReturnAt"`
		ExpiresAt             string            `json:"expiresAt"`
		Crew                  []json.RawMessage `json:"crew"`
		UnavailableComponents []string          `json:"unavailableComponents"`
		Workorders            []struct {
			WorkorderGUID  string   `json:"workorderGuid"`
			ContentSha256  string   `json:"contentSha256"`
			AllowedActions []string `json:"allowedActions"`
		} `json:"workorders"`
	}
	if err := decodeTable(json.RawMessage(signed.Manifest), &manifest); err != nil {
		return err
	}
	fmt.Println("The signature was NOT verified here, so this is not clearance to leave port. Run vessel pack verify. Use -o json for the exact signed manifest.")
	rows := [][]string{
		{"Pack:", manifest.PackGUID}, {"Vessel:", manifest.VesselName}, {"Issued:", manifest.IssuedAt},
		{"Planned return:", manifest.PlannedReturnAt}, {"Readable aboard until:", manifest.ExpiresAt},
		{"Crew in the vessel's teams:", strconv.Itoa(len(manifest.Crew))},
	}
	if len(manifest.UnavailableComponents) > 0 {
		rows = append(rows, []string{"NOT in the pack:", strings.Join(manifest.UnavailableComponents, ", ")})
	}
	if err := writeRows(rows); err != nil {
		return err
	}
	fmt.Println()
	rows = [][]string{{"WORK ORDER GUID", "ALLOWED ABOARD", "CONTENT SHA-256"}}
	for _, work := range manifest.Workorders {
		rows = append(rows, []string{work.WorkorderGUID, strings.Join(work.AllowedActions, ", "), work.ContentSha256})
	}
	return writeRows(rows)
}

// PrintVesselVerified keeps the signature apart from the question whether every file is here. It
// never calls a ship ready.
func PrintVesselVerified(data json.RawMessage) error {
	var result struct {
		PackGUID              string   `json:"packGuid"`
		VesselName            string   `json:"vesselName"`
		Environment           string   `json:"environment"`
		ExpiresAt             string   `json:"expiresAt"`
		CheckedAt             string   `json:"checkedAt"`
		WorkorderCount        int      `json:"workorderCount"`
		DocumentsRequired     int      `json:"documentsRequired"`
		DocumentsVerified     int      `json:"documentsVerified"`
		FilesComplete         bool     `json:"filesComplete"`
		Folder                string   `json:"folder"`
		UnavailableComponents []string `json:"unavailableComponents"`
		WorkordersWithGaps    []struct {
			WorkorderGUID         string   `json:"workorderGuid"`
			UnavailableComponents []string `json:"unavailableComponents"`
		} `json:"workordersWithGaps"`
	}
	if err := decodeTable(data, &result); err != nil {
		return err
	}
	files := "NOT COMPLETE"
	if result.FilesComplete {
		files = "all saved and checked"
	}
	folder := result.Folder
	if folder == "" {
		folder = "nothing was saved"
	}
	rows := [][]string{
		{"Pack:", result.PackGUID}, {"Vessel:", result.VesselName}, {"Environment:", result.Environment},
		{"Signature:", "verified"}, {"Files for use without contact:", files},
		{"Work orders:", strconv.Itoa(result.WorkorderCount)},
		{"Documents checked:", fmt.Sprintf("%d of %d", result.DocumentsVerified, result.DocumentsRequired)},
		{"Folder:", folder}, {"Readable aboard until:", result.ExpiresAt}, {"Checked:", result.CheckedAt},
	}
	if err := writeRows(rows); err != nil {
		return err
	}
	if len(result.WorkordersWithGaps) > 0 {
		fmt.Println("\nThe server could not include this. Missing does not mean that there is nothing:")
		rows = [][]string{{"WORK ORDER GUID", "MISSING"}}
		for _, work := range result.WorkordersWithGaps {
			rows = append(rows, []string{work.WorkorderGUID, strings.Join(work.UnavailableComponents, ", ")})
		}
		if err := writeRows(rows); err != nil {
			return err
		}
	}
	if len(result.UnavailableComponents) > 0 {
		fmt.Printf("\nNot in the pack, so tell the crew it is unavailable aboard: %s\n", security.SafeText(strings.Join(result.UnavailableComponents, ", ")))
	}
	return nil
}

// PrintVesselReceipt shows totals for the pack and each change in this answer.
func PrintVesselReceipt(data json.RawMessage) error {
	var receipt struct {
		PackGUID          string  `json:"packGuid"`
		State             string  `json:"state"`
		ClosedAt          *string `json:"closedAt"`
		OperationCount    int     `json:"operationCount"`
		Applied           int     `json:"applied"`
		NeedsReview       int     `json:"needsReview"`
		AcceptedUnapplied int     `json:"acceptedUnapplied"`
		Operations        []struct {
			OperationGUID string  `json:"operationGuid"`
			WorkorderGUID string  `json:"workorderGuid"`
			Kind          string  `json:"kind"`
			State         string  `json:"state"`
			Code          *string `json:"code"`
			CapturedAt    string  `json:"capturedAt"`
		} `json:"operations"`
	}
	if err := decodeTable(data, &receipt); err != nil {
		return err
	}
	if err := writeRows([][]string{
		{"Pack:", receipt.PackGUID}, {"State:", receipt.State}, {"Closed:", textOr(receipt.ClosedAt, "no")},
		{"Changes received:", strconv.Itoa(receipt.OperationCount)}, {"Entered:", strconv.Itoa(receipt.Applied)},
		{"Needs review:", strconv.Itoa(receipt.NeedsReview)}, {"Accepted without entry:", strconv.Itoa(receipt.AcceptedUnapplied)},
	}); err != nil {
		return err
	}
	if len(receipt.Operations) > 0 {
		fmt.Println()
		rows := [][]string{{"CHANGE", "WORK ORDER", "KIND", "STATE", "REASON", "MADE ABOARD"}}
		for _, operation := range receipt.Operations {
			rows = append(rows, []string{operation.OperationGUID, operation.WorkorderGUID, operation.Kind, operation.State, textOr(operation.Code, "-"), operation.CapturedAt})
		}
		if err := writeRows(rows); err != nil {
			return err
		}
	}
	if receipt.NeedsReview > 0 {
		fmt.Println("\nA person must settle the changes marked NeedsReview. vessel pack receipt -o json shows what the ship sent.")
	}
	return nil
}
