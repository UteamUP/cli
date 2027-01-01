package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/registry"
	"github.com/uteamup/cli/internal/security"
)

const (
	sheetPath          = "/api/workorder-sheets"
	sheetPhotoMaxBytes = 10 << 20
	sheetMaxCredits    = 100000

	sheetReview = "Nothing is recorded on the work order yet. A signed-in person must check and approve the values in the UteamUP web or mobile app. The CLI cannot approve or reject."
)

var (
	sheetStatuses   = []string{"Queued", "Reading", "NeedsSheet", "Ready", "Failed", "Approved", "Rejected"}
	sheetPhotoTypes = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}
	// Everything the server may have read on a line. None of it is shown for an unclear line.
	sheetReadValues = []string{"done", "result", "value", "workerName", "date", "start", "end"}

	sheetReasons = map[string]string{
		"needs_photo":                 "needs a photo in the app",
		"needs_electronic_signature":  "needs an electronic signature in the app",
		"several_machines_same_meter": "several machines share this meter type",
		"waits_for_another_step":      "waits for another step",

		"line_seen_twice":    "the line was seen twice",
		"handwriting":        "the handwriting is not certain",
		"text_without_mark":  "text but no mark",
		"mark":               "the mark is not certain",
		"number":             "the number is not certain",
		"not_an_option":      "not one of the printed options",
		"time":               "the date or time is not certain",
		"date_outside_sheet": "the date does not fit this sheet",
		"text_too_long":      "the text is too long",

		"sheet_code_unclear":      "the sheet code could not be read with certainty",
		"sheet_code_unknown":      "no sheet has the code that was read",
		"sheet_code_mismatch":     "the code on the photo is not the code you gave",
		"reading_failed":          "the photo could not be read",
		"ai_unavailable":          "reading is not available right now",
		"photo_unreadable":        "the photo could not be read",
		"not_a_sheet":             "no sheet lines were found on the photo",
		"price_changed":           "the price went above your ceiling",
		"credits_unavailable":     "there are not enough AI credits",
		"sheet_photo_unsupported": "the photo type or size is not supported",
		"sheet_photo_not_found":   "the photo was not found",
		"interrupted":             "the reading was interrupted",
	}
)

type sheetLine struct {
	Number   int          `json:"number"`
	Kind     string       `json:"kind"`
	Label    string       `json:"label"`
	Group    string       `json:"group"`
	Unit     string       `json:"unit"`
	MinValue *json.Number `json:"minValue"`
	MaxValue *json.Number `json:"maxValue"`
	Options  []string     `json:"options"`

	State                string `json:"state"`
	Reason               string `json:"reason"`
	Done                 bool   `json:"done"`
	Result               string `json:"result"`
	Value                string `json:"value"`
	OutOfRange           bool   `json:"outOfRange"`
	WorkerName           string `json:"workerName"`
	Date                 string `json:"date"`
	Start                string `json:"start"`
	End                  string `json:"end"`
	HandwrittenSignature bool   `json:"handwrittenSignature"`
	ChangedSincePrint    bool   `json:"changedSincePrint"`
}

type printedSheet struct {
	TicketID      string      `json:"ticketId"`
	WorkorderName string      `json:"workorderName"`
	Code          string      `json:"code"`
	PrintedAt     string      `json:"printedAt"`
	Lines         []sheetLine `json:"lines"`
	LeftOut       []struct {
		Label  string `json:"label"`
		Reason string `json:"reason"`
	} `json:"leftOut"`
}

type sheetPrice struct {
	Credits          *int `json:"credits"`
	AvailableCredits *int `json:"availableCredits"`
	CanAfford        bool `json:"canAfford"`
}

type sheetReading struct {
	ReadingGUID     string      `json:"readingGuid"`
	Status          string      `json:"status"`
	Reason          string      `json:"reason"`
	WorkorderGUID   string      `json:"workorderGuid"`
	CreditsCharged  int         `json:"creditsCharged"`
	CreatedAt       string      `json:"createdAt"`
	Revision        int         `json:"revision"`
	SheetCode       string      `json:"sheetCode"`
	PrintedAt       string      `json:"printedAt"`
	TicketID        string      `json:"ticketId"`
	WorkorderName   string      `json:"workorderName"`
	WorkorderClosed bool        `json:"workorderClosed"`
	Lines           []sheetLine `json:"lines"`
}

func (r sheetReading) valid() bool {
	return validPublicGUID(r.ReadingGUID) && slices.Contains(sheetStatuses, r.Status)
}

// newWorkorderSheetCmd builds `workorder sheet`. Approving and rejecting are deliberately absent:
// only a signed-in person may do that, in the web or mobile app.
func newWorkorderSheetCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use:   "sheet",
		Short: "Preview. Print a paper work sheet and read a photo of it",
		Long: `Preview. Print the open steps of a work order as a numbered paper sheet, then
read a photo of the filled-in sheet. ` + sheetReview,
	}
	root.AddCommand(
		newSheetPrintCmd(factory, format), newSheetPriceCmd(factory, format), newSheetReadCmd(factory, format),
		newSheetReadingListCmd(factory, format), newSheetReadingGetCmd(factory, format), newSheetReadingSetCodeCmd(factory, format))
	return root
}

func newSheetPrintCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	return &cobra.Command{
		Use:   "print <workorder-guid>",
		Short: "Number the open steps for paper and return the sheet code",
		Long: `Number the open steps of a work order for paper and return the sheet code.
Each run makes a new sheet with its own code. Keep the code and the line numbers
on every page. Steps that a pen cannot answer are listed separately.

Uses no AI credits. Needs WorkOrder.View or WorkOrder.View.Own.`,
		Example: "  ut workorder sheet print <workorder-guid>",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := sheetStyle(*format)
			if err != nil {
				return err
			}
			if !validPublicGUID(args[0]) {
				return errors.New("use the work order GUID")
			}
			api, err := sheetClient(factory)
			if err != nil {
				return err
			}
			data, err := callSheet(cmd.Context(), api, http.MethodPost, "/print/"+args[0], nil)
			if err != nil {
				return err
			}
			var sheet printedSheet
			if json.Unmarshal(data, &sheet) != nil || sheet.Code == "" || len(sheet.Lines) == 0 {
				return errors.New("invalid sheet from UteamUP")
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			return writePrintedSheet(cmd.OutOrStdout(), sheet)
		},
	}
}

func newSheetPriceCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	return &cobra.Command{
		Use:   "price",
		Short: "Show what reading one photo costs, without charging",
		Long:  "Show what reading one photo costs, without charging. Needs AI.Use.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := sheetStyle(*format)
			if err != nil {
				return err
			}
			api, err := sheetClient(factory)
			if err != nil {
				return err
			}
			price, data, err := readSheetPrice(cmd.Context(), api)
			if err != nil {
				return err
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			return writeSheetPrice(cmd.OutOrStdout(), price)
		},
	}
}

func newSheetReadCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var ceiling int
	var code string
	cmd := &cobra.Command{
		Use:   "read <photo>",
		Short: "Show the price, then upload a photo of a filled-in sheet for reading",
		Long: `Show the price of reading one photo and ask for your approval. Then upload the
photo as a document and queue it for reading. Use --max-credits to accept a
ceiling in advance, for example in a script. Nothing is uploaded if the price is
higher or you do not accept.

Use a JPEG, PNG or WebP photo of at most 10 MB. The same photo is not charged
twice. ` + sheetReview + `

Needs AI.Use, Document.Create or Document.Upload, and WorkOrder.Update or
WorkOrder.Update.Own.`,
		Example: `  ut workorder sheet read sheet.jpg
  ut workorder sheet read sheet.jpg --code 7K2QF-9M4XD --max-credits 10`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := sheetStyle(*format)
			if err != nil {
				return err
			}
			if err := checkSheetPhoto(args[0]); err != nil {
				return err
			}
			if cmd.Flags().Changed("code") && !sheetCodeShape(code) {
				return errors.New("--code must be the 10 characters printed on the sheet. Nothing was sent")
			}
			preset := cmd.Flags().Changed("max-credits")
			if preset && (ceiling < 1 || ceiling > sheetMaxCredits) {
				return fmt.Errorf("--max-credits must be from 1 to %d. Nothing was sent", sheetMaxCredits)
			}
			api, err := sheetClient(factory)
			if err != nil {
				return err
			}
			price, _, err := readSheetPrice(cmd.Context(), api)
			if err != nil {
				return fmt.Errorf("no price, so nothing was sent: %w", err)
			}
			// stderr keeps stdout clean for JSON and YAML.
			if err := writeSheetPrice(cmd.ErrOrStderr(), price); err != nil {
				return err
			}
			if !price.CanAfford {
				return errors.New("there are not enough AI credits. Nothing was sent")
			}
			if preset {
				if *price.Credits > ceiling {
					return fmt.Errorf("the price is %d credits, above your ceiling of %d. Nothing was sent", *price.Credits, ceiling)
				}
			} else {
				ceiling = *price.Credits
				fmt.Fprintf(cmd.ErrOrStderr(), "Upload the photo and pay up to %d credits? [y/N] ", ceiling)
				answer, _ := bufio.NewReader(io.LimitReader(cmd.InOrStdin(), 64)).ReadString('\n')
				if answer = strings.ToLower(strings.TrimSpace(answer)); answer != "y" && answer != "yes" {
					return fmt.Errorf("not accepted, so nothing was sent. To accept without a question, use --max-credits %d", ceiling)
				}
			}

			key, err := registry.NewRequestGUID()
			if err != nil {
				return err
			}
			uploaded, err := api.CallRESTUpload(cmd.Context(), http.MethodPost, "/api/document/upload", "File", args[0], nil,
				map[string]string{"Idempotency-Key": key}, "upload")
			if err != nil {
				return fmt.Errorf("the photo was not confirmed as uploaded, and no reading was started: %w", err)
			}
			var document struct {
				GUID string `json:"guid"`
			}
			if json.Unmarshal(uploaded, &document) != nil || !validPublicGUID(document.GUID) {
				return errors.New("no document GUID from UteamUP, so no reading was started")
			}
			body := map[string]any{"documentGuid": document.GUID, "maximumCredits": ceiling}
			if code != "" {
				body["sheetCode"] = code
			}
			data, err := callSheet(cmd.Context(), api, http.MethodPost, "/readings", body)
			if err != nil {
				return fmt.Errorf("the photo is saved as document %s, but the reading is not confirmed. Check ut workorder sheet reading-list before trying again; the same photo is not charged twice: %w", document.GUID, err)
			}
			return printSheetReading(cmd.OutOrStdout(), style, data)
		},
	}
	cmd.Flags().IntVar(&ceiling, "max-credits", 0, "Most credits you accept, instead of being asked")
	cmd.Flags().StringVar(&code, "code", "", "Code printed on the sheet (optional; otherwise read from the photo)")
	return cmd
}

func newSheetReadingListCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var workorder, status string
	var skip, take int
	cmd := &cobra.Command{
		Use:   "reading-list",
		Short: "List your own readings, or those of one work order, newest first",
		Long: `List your own readings, or those of one work order, newest first.
Uses no AI credits. Needs WorkOrder.View or WorkOrder.View.Own.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := sheetStyle(*format)
			if err != nil {
				return err
			}
			if skip < 0 || skip > 100000 || take < 1 || take > 100 {
				return errors.New("use --skip 0..100000 and --take 1..100")
			}
			params := map[string]any{"skip": skip, "take": take}
			if cmd.Flags().Changed("workorder") {
				if !validPublicGUID(workorder) {
					return errors.New("--workorder must be the work order GUID")
				}
				params["workorderGuid"] = workorder
			}
			if cmd.Flags().Changed("status") {
				i := slices.IndexFunc(sheetStatuses, func(s string) bool { return strings.EqualFold(s, status) })
				if i < 0 {
					return errors.New("--status must be one of " + strings.Join(sheetStatuses, ", "))
				}
				params["status"] = sheetStatuses[i]
			}
			api, err := sheetClient(factory)
			if err != nil {
				return err
			}
			data, err := callSheet(cmd.Context(), api, http.MethodGet, "/readings", params)
			if err != nil {
				return err
			}
			var rows []sheetReading
			if json.Unmarshal(data, &rows) != nil || rows == nil ||
				slices.ContainsFunc(rows, func(r sheetReading) bool { return !r.valid() }) {
				return errors.New("invalid list of readings from UteamUP")
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			out := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			if len(rows) == 0 {
				fmt.Fprintln(out, "No readings.")
				return out.Flush()
			}
			fmt.Fprintln(out, "Reading\tStatus\tWork order\tCredits\tSent (UTC)\tReason")
			for _, r := range rows {
				fmt.Fprintf(out, "%s\t%s\t%s\t%d\t%s\t%s\n", r.ReadingGUID, r.Status, sheetText(r.WorkorderGUID),
					r.CreditsCharged, plainTableText(r.CreatedAt), sheetReason(r.Reason))
			}
			fmt.Fprintln(out, "A signed-in person approves readings in the UteamUP web or mobile app.")
			return out.Flush()
		},
	}
	cmd.Flags().StringVar(&workorder, "workorder", "", "Work order GUID (default: your own readings)")
	cmd.Flags().StringVar(&status, "status", "", "Filter by "+strings.Join(sheetStatuses, ", "))
	cmd.Flags().IntVar(&skip, "skip", 0, "Readings to skip")
	cmd.Flags().IntVar(&take, "take", 50, "Readings to return (1 to 100)")
	return cmd
}

func newSheetReadingGetCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	return &cobra.Command{
		Use:   "reading-get <reading-guid>",
		Short: "Show each line of a reading and mark what is unclear",
		Long: `Show each printed line, what was read, and which lines are unclear. An unclear
line never shows a guess. A signature on paper is not an electronic signature.

` + sheetReview + `

Uses no AI credits. Needs WorkOrder.View or WorkOrder.View.Own.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := sheetStyle(*format)
			if err != nil {
				return err
			}
			if !validPublicGUID(args[0]) {
				return errors.New("use the reading GUID from ut workorder sheet read or reading-list")
			}
			api, err := sheetClient(factory)
			if err != nil {
				return err
			}
			data, err := callSheet(cmd.Context(), api, http.MethodGet, "/readings/"+args[0], nil)
			if err != nil {
				return err
			}
			return printSheetReading(cmd.OutOrStdout(), style, data)
		},
	}
}

func newSheetReadingSetCodeCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var code string
	cmd := &cobra.Command{
		Use:   "reading-set-code <reading-guid>",
		Short: "Give the sheet code when it could not be read from the photo",
		Long: `Give the sheet code for your own reading with the status NeedsSheet. Use only the
code you see on the paper. This costs nothing and records nothing on the work
order. Needs WorkOrder.Update or WorkOrder.Update.Own.`,
		Example: "  ut workorder sheet reading-set-code <reading-guid> --code 7K2QF-9M4XD",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := sheetStyle(*format)
			if err != nil {
				return err
			}
			if !validPublicGUID(args[0]) || !sheetCodeShape(code) {
				return errors.New("use the reading GUID, and in --code the 10 characters printed on the sheet")
			}
			api, err := sheetClient(factory)
			if err != nil {
				return err
			}
			path := "/readings/" + args[0]
			data, err := callSheet(cmd.Context(), api, http.MethodGet, path, nil)
			if err != nil {
				return err
			}
			var reading sheetReading
			if json.Unmarshal(data, &reading) != nil || !reading.valid() {
				return errors.New("invalid reading from UteamUP")
			}
			if reading.Status != "NeedsSheet" {
				return fmt.Errorf("this reading does not need a code (status %s). Nothing was changed", reading.Status)
			}
			data, err = callSheet(cmd.Context(), api, http.MethodPut, path+"/code",
				map[string]any{"sheetCode": code, "revision": reading.Revision})
			if err != nil {
				return err
			}
			return printSheetReading(cmd.OutOrStdout(), style, data)
		},
	}
	cmd.Flags().StringVar(&code, "code", "", "Code printed on the sheet")
	_ = cmd.MarkFlagRequired("code")
	return cmd
}

func sheetStyle(format string) (string, error) {
	switch style := strings.ToLower(format); style {
	case "table", "json", "yaml", "yml":
		return style, nil
	}
	return "", errors.New("choose table, json or yaml")
}

// sheetClient pins the company for the whole command, so a company switch in another
// process cannot come between the price, the upload and the reading.
func sheetClient(factory func() (*client.APIClient, error)) (*client.APIClient, error) {
	api, err := factory()
	if err != nil {
		return nil, err
	}
	tenant, err := api.SelectedTenantGUID()
	if err != nil {
		return nil, err
	}
	if tenant != "" {
		api = api.WithTenant(tenant)
	}
	return api, nil
}

func callSheet(ctx context.Context, api *client.APIClient, method, path string, params map[string]any) (json.RawMessage, error) {
	data, err := api.CallREST(ctx, method, sheetPath+path, params, nil, "sheet")
	var apiErr *clierrors.APIError
	if err == nil || !errors.As(err, &apiErr) {
		return data, err
	}
	var reply struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal([]byte(apiErr.Body), &reply)
	message := reply.Error
	switch {
	case reply.Code == "paper_sheets_not_available":
		message = "paper work sheets are not available for this company"
	case reply.Code == "sheet_not_found":
		message = "the reading or work order was not found"
	case message == "" && apiErr.StatusCode == http.StatusForbidden:
		message = "you do not have the permission this command needs; see --help"
	}
	if message == "" {
		return nil, err
	}
	if reply.Code != "" {
		message += " (" + reply.Code + ")"
	}
	return nil, errors.New(plainTableText(message))
}

func readSheetPrice(ctx context.Context, api *client.APIClient) (sheetPrice, json.RawMessage, error) {
	var price sheetPrice
	data, err := callSheet(ctx, api, http.MethodGet, "/price", nil)
	if err != nil {
		return price, nil, err
	}
	if json.Unmarshal(data, &price) != nil || price.Credits == nil || price.AvailableCredits == nil ||
		*price.Credits < 1 || *price.Credits > sheetMaxCredits {
		return price, nil, errors.New("invalid price from UteamUP")
	}
	return price, data, nil
}

func writeSheetPrice(w io.Writer, price sheetPrice) error {
	_, err := fmt.Fprintf(w, "Price: %d credits for one photo\nAvailable: %d credits\n", *price.Credits, *price.AvailableCredits)
	return err
}

func checkSheetPhoto(path string) error {
	want := sheetPhotoTypes[strings.ToLower(filepath.Ext(path))]
	if want == "" {
		return errors.New("choose a JPEG, PNG or WebP photo")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > sheetPhotoMaxBytes {
		return errors.New("choose a regular, non-empty photo of at most 10 MB")
	}
	data, err := security.ReadFile(path, sheetPhotoMaxBytes)
	if err != nil {
		return errors.New("cannot read the photo")
	}
	if http.DetectContentType(data) != want {
		return errors.New("the file content is not the photo type its name says")
	}
	return nil
}

// sheetCodeShape only catches obvious slips before anything is uploaded; the server decides if the code is right.
func sheetCodeShape(code string) bool {
	count := 0
	for _, r := range code {
		switch {
		case r == '-' || r == ' ':
		case r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			count++
		default:
			return false
		}
	}
	return count == 10 && len(code) <= 32
}

func sheetText(value string) string {
	if value == "" {
		return "-"
	}
	return plainTableText(value)
}

func sheetReason(code string) string {
	if text := sheetReasons[code]; text != "" {
		return text
	}
	return sheetText(code)
}

func (l sheetLine) name() string {
	name := l.Label
	if name == "" {
		name = map[string]string{"Time": "Time worked", "WorkerSignature": "Worker signature", "CustomerSignature": "Customer signature"}[l.Kind]
	}
	if l.Group != "" {
		name = l.Group + ": " + name
	}
	return sheetText(name)
}

// blank is the answer field to fill in with a pen.
func (l sheetLine) blank() string {
	const field = "__________"
	switch l.Kind {
	case "Checkbox", "Task":
		return "[ ]"
	case "PassFail":
		return "[ ] Pass  [ ] Fail  [ ] Flag"
	case "Select":
		return field + " (" + plainTableText(strings.Join(l.Options, " / ")) + ")"
	case "Time":
		return "Name " + field + "  Date " + field + "  Start _____  End _____"
	case "Measurement", "Meter":
		text := field
		if l.Unit != "" {
			text += " " + plainTableText(l.Unit)
		}
		switch {
		case l.MinValue != nil && l.MaxValue != nil:
			text += fmt.Sprintf(" (%s to %s)", *l.MinValue, *l.MaxValue)
		case l.MinValue != nil:
			text += fmt.Sprintf(" (at least %s)", *l.MinValue)
		case l.MaxValue != nil:
			text += fmt.Sprintf(" (at most %s)", *l.MaxValue)
		}
		return text
	}
	return field + field
}

// answer is what was read. Only a line in the state Read has a value; everything else says why not.
func (l sheetLine) answer() string {
	var text string
	switch l.State {
	case "Read":
		switch l.Kind {
		case "Checkbox", "Task":
			if text = "UNCLEAR: check the paper"; l.Done {
				text = "Done"
			}
		case "PassFail":
			text = sheetText(l.Result)
		case "Time":
			text = fmt.Sprintf("%s, %s %s to %s (local time)", sheetText(l.WorkerName), sheetText(l.Date), sheetText(l.Start), sheetText(l.End))
		case "WorkerSignature", "CustomerSignature":
			text = "Signed by hand on paper; not an electronic signature"
		default:
			if text = sheetText(l.Value); l.Unit != "" {
				text += " " + plainTableText(l.Unit)
			}
		}
	case "Blank":
		text = "Blank"
	case "NotOnPhoto":
		text = "Not on the photo"
	default:
		text = "UNCLEAR: check the paper"
		if l.Reason != "" {
			text += " (" + sheetReason(l.Reason) + ")"
		}
	}
	if l.OutOfRange && l.State == "Read" {
		text += "; OUT OF RANGE"
	}
	if l.ChangedSincePrint {
		text += "; CHANGED since printing, cannot be recorded"
	}
	return text
}

func writePrintedSheet(w io.Writer, sheet printedSheet) error {
	out := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintf(out, "Sheet code: %s\nWork order: %s %s\nPrinted (UTC): %s\n\n", plainTableText(sheet.Code),
		plainTableText(sheet.TicketID), plainTableText(sheet.WorkorderName), plainTableText(sheet.PrintedAt))
	fmt.Fprintln(out, "No.\tStep\tAnswer")
	for _, line := range sheet.Lines {
		fmt.Fprintf(out, "%d\t%s\t%s\n", line.Number, line.name(), line.blank())
	}
	if len(sheet.LeftOut) > 0 {
		fmt.Fprintln(out, "\nCannot be answered on paper:")
		for _, item := range sheet.LeftOut {
			fmt.Fprintf(out, "- %s: %s\n", sheetText(item.Label), sheetReason(item.Reason))
		}
	}
	fmt.Fprintln(out, "\nKeep the code and the line numbers on every page.")
	return out.Flush()
}

func printSheetReading(w io.Writer, style string, data json.RawMessage) error {
	var reading sheetReading
	if json.Unmarshal(data, &reading) != nil || !reading.valid() {
		return errors.New("invalid reading from UteamUP")
	}
	review := sheetReview
	switch reading.Status {
	case "Approved":
		review = "A person has approved this reading."
	case "Rejected":
		review = "A person has rejected this reading. Nothing was recorded from it."
	}
	if style != "table" {
		return printSheetReadingData(style, data, review)
	}

	out := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintf(out, "Reading: %s\nStatus: %s\n", reading.ReadingGUID, reading.Status)
	if reading.Reason != "" {
		fmt.Fprintf(out, "Reason: %s\n", sheetReason(reading.Reason))
	}
	if reading.TicketID != "" || reading.WorkorderName != "" {
		fmt.Fprintf(out, "Work order: %s %s\n", plainTableText(reading.TicketID), plainTableText(reading.WorkorderName))
	}
	if reading.SheetCode != "" {
		fmt.Fprintf(out, "Sheet code: %s, printed %s (UTC)\n", plainTableText(reading.SheetCode), plainTableText(reading.PrintedAt))
	}
	fmt.Fprintf(out, "Charged: %d credits\n", reading.CreditsCharged)
	if reading.WorkorderClosed {
		fmt.Fprintln(out, "The work order is closed.")
	}
	if len(reading.Lines) > 0 {
		unclear := 0
		fmt.Fprintln(out, "\nNo.\tStep\tOn the paper")
		for _, line := range reading.Lines {
			answer := line.answer()
			if strings.HasPrefix(answer, "UNCLEAR") {
				unclear++
			}
			fmt.Fprintf(out, "%d\t%s\t%s\n", line.Number, line.name(), answer)
		}
		fmt.Fprintf(out, "\nUnclear lines: %d\n", unclear)
	}
	switch reading.Status {
	case "Queued", "Reading":
		fmt.Fprintf(out, "Read the result shortly: ut workorder sheet reading-get %s\n", reading.ReadingGUID)
	case "NeedsSheet":
		fmt.Fprintf(out, "Give the code printed on the sheet: ut workorder sheet reading-set-code %s --code <code>\n", reading.ReadingGUID)
	}
	fmt.Fprintln(out, review)
	return out.Flush()
}

// printSheetReadingData keeps the server's fields, adds the review note, and removes any value from an unclear line.
func printSheetReadingData(style string, data json.RawMessage, review string) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var reading map[string]any
	if err := decoder.Decode(&reading); err != nil {
		return errors.New("invalid reading from UteamUP")
	}
	lines, _ := reading["lines"].([]any)
	for _, item := range lines {
		line, ok := item.(map[string]any)
		if !ok || line["state"] != "Unclear" {
			continue
		}
		for _, field := range sheetReadValues {
			if _, present := line[field]; present {
				line[field] = nil
			}
		}
	}
	reading["review"] = review
	clean, err := json.Marshal(reading)
	if err != nil {
		return err
	}
	return output.Print(output.ParseFormat(style), clean)
}
