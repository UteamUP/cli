package cmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/aiprice"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/registry"
	"github.com/uteamup/cli/internal/security"
)

const (
	invoiceReadingPath = "/api/invoice-readings"
	// The server refuses to read a larger file.
	invoiceFileMaxBytes = 20 * 1024 * 1024
)

// invoicePollInterval is the shortest interval the server asks for.
var invoicePollInterval = 5 * time.Second

var (
	invoiceAmountPattern   = regexp.MustCompile(`^\d{1,14}(\.\d{1,10})?$`)
	invoiceCurrencyPattern = regexp.MustCompile(`^[A-Za-z]{3}$`)
)

var invoiceWarningText = map[string]string{
	"NotAnInvoice":      "The file does not look like an invoice",
	"SomeFieldsUnread":  "Some fields could not be read",
	"LinesDoNotAddUp":   "The lines do not add up to the subtotal",
	"TotalDoesNotAddUp": "Subtotal, tax and freight do not add up to the total",
	"DueBeforeInvoice":  "The due date is before the invoice date",
	"FutureDate":        "The invoice date is in the future",
}

var invoiceReadingErrorText = map[string]string{
	"NoCredits":           "there are not enough AI credits",
	"DocumentRemoved":     "the uploaded file was removed",
	"DocumentTooLarge":    "the file is too large",
	"UnsupportedDocument": "this kind of file cannot be read. Use a PDF, JPEG, PNG or WebP",
	"NoAnswer":            "the AI did not answer",
	"UnreadableAnswer":    "the AI gave no usable answer",
	"ReadingFailed":       "the reading failed",
	"Interrupted":         "the reading was interrupted",
}

type invoiceReading struct {
	GUID       string `json:"guid"`
	Status     string `json:"status"`
	ErrorCode  string `json:"errorCode"`
	Result     *invoiceReadingResult
	Warnings   []string
	Suggestion struct {
		VendorGUID          string `json:"vendorGuid"`
		VendorName          string
		PurchaseOrderNumber string
		AlreadyRecorded     bool
	}
}

type invoiceReadingResult struct {
	VendorName, VendorRegistrationNumber, InvoiceNumber   string
	InvoiceDate, DueDate, CurrencyCode                    string
	PurchaseOrderNumber, WorkReference                    string
	SubtotalAmount, TaxAmount, FreightAmount, TotalAmount json.Number
	BilledHours                                           json.Number
	UnreadableFields                                      []string
}

// invoiceField is one value of the comparison request. given is what the person typed and
// wins over what was read from the file.
type invoiceField struct {
	flag, body, label, help string
	given, value            string
	optional                bool
	valid                   func(string) bool
	hint                    string
}

func (f *invoiceField) isAmount() bool {
	switch f.flag {
	case "hours", "subtotal", "tax", "total":
		return true
	}
	return false
}

func newInvoiceFields() []*invoiceField {
	amount := invoiceAmountPattern.MatchString
	day := func(value string) bool { _, err := time.Parse(time.DateOnly, value); return err == nil }
	const amountHint, dayHint = "a number of zero or more, such as 1234.50", "a date such as 2026-12-31"
	return []*invoiceField{
		{flag: "vendor", body: "vendorGuid", label: "Contractor", help: "Contractor (vendor) GUID, when the file gives no single match", valid: validPublicGUID, hint: "a GUID"},
		{flag: "invoice-number", body: "invoiceNumber", label: "Invoice number", help: "Invoice number instead of the one read", valid: func(v string) bool { return len([]rune(v)) <= 100 }, hint: "at most 100 characters"},
		{flag: "invoice-date", body: "invoiceDate", label: "Invoice date", help: "Invoice date (yyyy-mm-dd) instead of the one read", valid: day, hint: dayHint},
		{flag: "due-date", body: "dueDate", label: "Due date", help: "Due date (yyyy-mm-dd) instead of the one read", valid: day, hint: dayHint, optional: true},
		{flag: "currency", body: "currencyCode", label: "Currency", help: "Currency code, such as ISK, instead of the one read", valid: invoiceCurrencyPattern.MatchString, hint: "a three-letter code such as ISK"},
		{flag: "hours", body: "billedHours", label: "Hours billed", help: "Hours billed instead of those read", valid: amount, hint: amountHint, optional: true},
		{flag: "subtotal", body: "subtotalAmount", label: "Subtotal", help: "Amount without tax, with freight, instead of the one read", valid: amount, hint: amountHint},
		{flag: "tax", body: "taxAmount", label: "Tax", help: "Tax amount instead of the one read (0 when there is none)", valid: amount, hint: amountHint},
		{flag: "total", body: "totalAmount", label: "Total", help: "Total with tax instead of the one read", valid: amount, hint: amountHint},
	}
}

// newInvoiceCheckCmd builds `invoice check <file>`. It is hand-built because it asks a person
// to confirm the price, waits for the reading and compares the result, in one run.
func newInvoiceCheckCmd(clientFactory func() (*client.APIClient, error), format *string) *cobra.Command {
	var workorder string
	var yes bool
	var timeout time.Duration
	fields := newInvoiceFields()
	cmd := &cobra.Command{
		Use:   "check <file>",
		Short: "Read a contractor invoice from a file and compare it with a work order, without saving an invoice",
		Long: `Read a contractor invoice from a photo or file and compare it with a work order.

The price in AI credits is shown first. Nothing is uploaded or charged until you
confirm it. The file is then stored as a document and read, and the values are
compared with recorded arrivals and the agreed amount. The comparison is free.

What was read is a suggestion: check it against the file. Correct a value with
its flag and run the command again. The same file is not charged twice.

No invoice is saved, accepted or paid. A signed-in person does that in the app.
A missing arrival record only means that the hours could not be compared.

Needs AI.Use, StockPurchaseOrder.View, StockPurchaseOrder.Create, WorkOrder.View,
Document.View, and Document.Create or Document.Upload.`,
		Example: `  ut invoice check invoice.pdf --workorder <workorder-guid>
  ut invoice check photo.jpg --workorder <workorder-guid> --vendor <vendor-guid>
  ut invoice check invoice.pdf --workorder <workorder-guid> --yes -o json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !validPublicGUID(workorder) {
				return errors.New("--workorder must be a work order GUID. Nothing was sent")
			}
			if timeout <= 0 {
				return errors.New("--timeout must be longer than zero. Nothing was sent")
			}
			for _, field := range fields {
				field.given = strings.TrimSpace(field.given)
				if cmd.Flags().Changed(field.flag) && (field.given == "" || !field.valid(field.given)) {
					return fmt.Errorf("--%s must be %s. Nothing was sent", field.flag, field.hint)
				}
			}
			content, err := security.ReadFile(args[0], invoiceFileMaxBytes)
			if err != nil {
				return fmt.Errorf("cannot use the file (20 MB maximum): %w. Nothing was sent", err)
			}
			if len(content) == 0 {
				return errors.New("the file is empty. Nothing was sent")
			}
			api, err := clientFactory()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			check := &invoiceCheck{
				ctx: ctx, api: api, cmd: cmd, yes: yes, timeout: timeout,
				style: output.ParseFormat(*format), file: args[0], hash: sha256.Sum256(content),
				workorder: strings.ToLower(workorder), fields: fields,
			}
			return check.run()
		},
	}
	cmd.Flags().StringVar(&workorder, "workorder", "", "Work order GUID to compare with (required)")
	cmd.Flags().BoolVar(&yes, aiprice.YesFlag, false, aiprice.YesFlagHelp)
	cmd.Flags().DurationVar(&timeout, "timeout", 10*time.Minute, "How long to wait for the reading")
	for _, field := range fields {
		cmd.Flags().StringVar(&field.given, field.flag, "", field.help)
	}
	_ = cmd.MarkFlagRequired("workorder")
	return cmd
}

type invoiceCheck struct {
	ctx       context.Context
	api       *client.APIClient
	cmd       *cobra.Command
	yes       bool
	timeout   time.Duration
	style     output.Format
	file      string
	hash      [sha256.Size]byte
	workorder string
	fields    []*invoiceField

	document   string
	readingRaw json.RawMessage
	reading    invoiceReading
	missing    []string
	request    map[string]any
	comparison json.RawMessage
}

func (c *invoiceCheck) run() error {
	credits, err := aiprice.LoadCost(c.ctx, c.api, invoiceReadingPath+"/price", "credits")
	if err != nil {
		return err
	}
	if err := c.confirm(credits); err != nil {
		return err
	}
	if err := c.upload(); err != nil {
		return err
	}
	if err := c.read(credits); err != nil {
		return err
	}
	// The reading may have cost credits, so it is always shown, also when the comparison fails.
	checkErr := c.compare()
	if err := c.print(); err != nil {
		return err
	}
	return checkErr
}

// confirm writes to stderr, so -o json on stdout stays clean.
func (c *invoiceCheck) confirm(credits int) error {
	return aiprice.Confirm(c.cmd.InOrStdin(), c.cmd.ErrOrStderr(), c.yes, aiprice.Quote{Credits: credits})
}

func (c *invoiceCheck) upload() error {
	const notRead = "The file was not read and nothing was charged"
	data, err := c.api.CallREST(c.ctx, http.MethodGet, "/api/document/by-hash/"+hex.EncodeToString(c.hash[:]), nil, nil, "find-by-hash")
	if err != nil {
		return fmt.Errorf("could not look for the file among the documents. %s: %w", notRead, err)
	}
	if len(bytes.TrimSpace(data)) == 0 { // 204: these bytes are not stored yet.
		key, err := registry.NewRequestGUID()
		if err != nil {
			return err
		}
		data, err = c.api.CallRESTUploadFiles(c.ctx, http.MethodPost, "/api/document/upload", "File", []string{c.file}, nil,
			map[string]string{"Idempotency-Key": key}, "upload")
		if err != nil {
			return fmt.Errorf("the upload was not confirmed. %s: %w", notRead, err)
		}
	}
	var document struct {
		GUID string `json:"guid"`
	}
	if json.Unmarshal(data, &document) != nil || !validPublicGUID(document.GUID) {
		return fmt.Errorf("the server returned no document. %s", notRead)
	}
	c.document = document.GUID
	return nil
}

func (c *invoiceCheck) read(credits int) error {
	for {
		data, err := c.api.CallREST(c.ctx, http.MethodPost, invoiceReadingPath,
			map[string]any{"documentGuid": c.document, "confirmedCredits": credits}, nil, "read")
		if err == nil {
			if err := c.setReading(data); err != nil {
				return err
			}
			break
		}
		changed, ok := changedInvoicePrice(err)
		if !ok {
			return fmt.Errorf("the reading was not confirmed. Run the command again, the same file is not charged twice: %w", err)
		}
		if c.yes {
			return &aiprice.Error{Message: fmt.Sprintf("The price changed from %d to %d credits. Nothing was read or charged. Run the command again to approve the new price.", credits, changed), Cause: err}
		}
		fmt.Fprintf(c.cmd.ErrOrStderr(), "The price changed from %d credits.\n", credits)
		credits = changed
		if err := c.confirm(credits); err != nil {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(c.ctx, c.timeout)
	defer cancel()
	waiting := false
	for {
		switch c.reading.Status {
		case "Ready":
			if c.reading.Result == nil {
				return errors.New("the server returned a finished reading without a result")
			}
			return nil
		case "Failed", "Blocked":
			reason, ok := invoiceReadingErrorText[c.reading.ErrorCode]
			if !ok {
				reason = "the AI could not read it (" + output.PlainText(c.reading.ErrorCode) + ")"
			}
			return &aiprice.Error{Message: fmt.Sprintf("The file was not read: %s. No credits were used.", reason)}
		case "Queued", "Reading":
		default:
			return fmt.Errorf("the server returned an unknown reading status %q", output.PlainText(c.reading.Status))
		}
		if !waiting {
			waiting = true
			fmt.Fprintln(c.cmd.ErrOrStderr(), "Waiting for the reading...")
		}
		stopped := func(err error) error {
			if ctx.Err() == nil {
				return fmt.Errorf("could not follow the reading. Run the command again, the same file is not charged twice: %w", err)
			}
			return errors.New("the reading is not finished. Run the command again to continue, the same file is not charged twice")
		}
		select {
		case <-ctx.Done():
			return stopped(ctx.Err())
		case <-time.After(invoicePollInterval):
		}
		data, err := c.api.CallREST(ctx, http.MethodGet, invoiceReadingPath+"/"+c.reading.GUID, nil, nil, "reading")
		if err != nil {
			return stopped(err)
		}
		if err := c.setReading(data); err != nil {
			return err
		}
	}
}

func (c *invoiceCheck) setReading(data json.RawMessage) error {
	var reading invoiceReading
	if json.Unmarshal(data, &reading) != nil || !validPublicGUID(reading.GUID) {
		return errors.New("the server returned an unreadable answer. Run the command again, the same file is not charged twice")
	}
	c.reading, c.readingRaw = reading, data
	return nil
}

func changedInvoicePrice(err error) (int, bool) {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		return 0, false
	}
	var body struct {
		Code    string
		Credits *int
	}
	if json.Unmarshal([]byte(apiErr.Body), &body) != nil || body.Code != "price_changed" || body.Credits == nil || *body.Credits < 0 {
		return 0, false
	}
	return *body.Credits, true
}

// compare fills the request from the file and the person's corrections and sends it to the
// free check. It never guesses a value that was not read.
func (c *invoiceCheck) compare() error {
	read := c.reading.Result
	values := map[string]string{
		"vendor": c.reading.Suggestion.VendorGUID, "invoice-number": read.InvoiceNumber,
		"invoice-date": read.InvoiceDate, "due-date": read.DueDate, "currency": read.CurrencyCode,
		"hours": read.BilledHours.String(), "subtotal": invoiceSubtotal(read), "tax": read.TaxAmount.String(), "total": read.TotalAmount.String(),
	}
	c.missing = []string{}
	c.request = map[string]any{"workorderGuid": c.workorder, "sourceDocumentGuid": c.document}
	amounts := map[string]*big.Rat{}
	for _, field := range c.fields {
		field.value = field.given
		if field.value == "" {
			field.value = strings.TrimSpace(values[field.flag])
		}
		if field.value == "" || !field.valid(field.value) {
			// A due date or hours that were not read are left out. An unusable value is not.
			if field.value != "" || !field.optional {
				c.missing = append(c.missing, "--"+field.flag)
			}
			continue
		}
		if field.isAmount() {
			amounts[field.flag], _ = new(big.Rat).SetString(field.value)
			c.request[field.body] = json.Number(field.value)
			continue
		}
		c.request[field.body] = field.value
	}
	if len(c.missing) > 0 {
		return fmt.Errorf("not compared: these values were not read or cannot be used. Check the file and add %s", strings.Join(c.missing, ", "))
	}
	gap := new(big.Rat).Add(amounts["subtotal"], amounts["tax"])
	if gap.Sub(gap, amounts["total"]); gap.Abs(gap).Cmp(big.NewRat(1, 1)) > 0 {
		return errors.New("not compared: subtotal and tax do not add up to the total. Check the file and correct --subtotal, --tax or --total")
	}

	key, err := registry.NewRequestGUID()
	if err != nil {
		return err
	}
	body := map[string]any{"idempotencyGuid": key}
	for name, value := range c.request {
		body[name] = value
	}
	data, err := c.api.CallREST(c.ctx, http.MethodPost, "/api/contractor-invoices/check", body, nil, "check")
	if err != nil {
		return invoiceCheckError(err)
	}
	var comparison map[string]any
	if json.Unmarshal(data, &comparison) != nil || comparison == nil {
		return errors.New("the server returned an unreadable comparison")
	}
	c.comparison = data
	return nil
}

// invoiceSubtotal adds freight, which the reading keeps apart, only when that explains the total.
func invoiceSubtotal(read *invoiceReadingResult) string {
	subtotal := read.SubtotalAmount.String()
	var parts []*big.Rat
	for _, value := range []string{subtotal, read.FreightAmount.String(), read.TaxAmount.String(), read.TotalAmount.String()} {
		if !invoiceAmountPattern.MatchString(value) {
			return subtotal
		}
		part, _ := new(big.Rat).SetString(value)
		parts = append(parts, part)
	}
	if parts[1].Sign() == 0 {
		return subtotal
	}
	withFreight := new(big.Rat).Add(parts[0], parts[1])
	gap := new(big.Rat).Add(withFreight, parts[2])
	if gap.Sub(gap, parts[3]); gap.Abs(gap).Cmp(big.NewRat(1, 1)) > 0 {
		return subtotal
	}
	return strings.TrimSuffix(strings.TrimRight(withFreight.FloatString(10), "0"), ".")
}

func invoiceCheckError(err error) error {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		var body struct{ Error string }
		_ = json.Unmarshal([]byte(apiErr.Body), &body)
		message := strings.TrimRight(output.PlainText(body.Error), ".")
		switch {
		case apiErr.StatusCode == http.StatusConflict && message != "":
			return fmt.Errorf("not compared: %s", message)
		case apiErr.StatusCode == http.StatusNotFound && message != "":
			return fmt.Errorf("not compared: %s. Check --workorder and --vendor", message)
		case apiErr.StatusCode == http.StatusForbidden:
			return fmt.Errorf("not compared: this needs StockPurchaseOrder.View and WorkOrder.View: %w", err)
		}
	}
	return fmt.Errorf("not compared: %w", err)
}

func (c *invoiceCheck) print() error {
	if c.style != output.FormatTable {
		report := map[string]any{
			"savedAsInvoice": false, "documentGuid": c.document, "reading": c.readingRaw,
			"checkedValues": c.request, "missing": c.missing, "comparison": nil,
		}
		if c.comparison != nil {
			report["comparison"] = c.comparison
		}
		data, err := json.Marshal(report)
		if err != nil {
			return err
		}
		return output.Print(c.style, data)
	}

	out := c.cmd.OutOrStdout()
	read := c.reading.Result
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "Read from %s. This is a suggestion: check it against the file.\n", output.PlainText(filepath.Base(c.file)))
	row := func(label, value string) { fmt.Fprintf(w, "  %s:\t%s\n", label, output.PlainText(value)) }
	row("Name on invoice", orNotRead(read.VendorName))
	if read.VendorRegistrationNumber != "" {
		row("Registration number", read.VendorRegistrationNumber)
	}
	for _, field := range c.fields {
		value := orNotRead(field.value)
		if field.flag == "vendor" {
			switch {
			case field.value == "":
				value = "no single match. Find the GUID with ut vendor list"
			case field.given == "":
				value = strings.TrimSpace(c.reading.Suggestion.VendorName + " " + field.value)
			}
		}
		switch {
		case field.given != "":
			value += " (entered by you)"
		case field.flag == "subtotal" && field.value != read.SubtotalAmount.String():
			value += " (with freight " + read.FreightAmount.String() + ")"
		}
		row(field.label, value)
	}
	if read.PurchaseOrderNumber != "" {
		row("Purchase order", read.PurchaseOrderNumber)
	}
	if read.WorkReference != "" {
		row("Work reference", read.WorkReference)
	}
	row("Document", c.document)
	if err := w.Flush(); err != nil {
		return err
	}
	var remarks []string
	for _, warning := range c.reading.Warnings {
		text, ok := invoiceWarningText[warning]
		if !ok {
			text = output.PlainText(warning)
		}
		remarks = append(remarks, text)
	}
	if len(read.UnreadableFields) > 0 {
		remarks = append(remarks, "Printed but not readable: "+output.PlainText(strings.Join(read.UnreadableFields, ", ")))
	}
	if c.reading.Suggestion.AlreadyRecorded {
		remarks = append(remarks, "This invoice number is already recorded for the contractor")
	}
	if len(remarks) > 0 {
		fmt.Fprintln(out, "\nCheck in the file:")
		for _, remark := range remarks {
			fmt.Fprintln(out, "  - "+remark)
		}
	}
	if c.comparison == nil {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(c.comparison))
	decoder.UseNumber()
	var comparison map[string]any
	if err := decoder.Decode(&comparison); err != nil {
		return err
	}
	fmt.Fprintln(out)
	if err := output.WriteInvoiceComparison(out, comparison); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, "\nNo invoice was saved or paid.")
	return err
}

func orNotRead(value string) string {
	if strings.TrimSpace(value) == "" {
		return "not read"
	}
	return value
}
