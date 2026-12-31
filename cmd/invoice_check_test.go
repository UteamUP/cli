package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	invoiceTestWorkorder = "11111111-1111-4111-8111-111111111111"
	invoiceTestVendor    = "22222222-2222-4222-8222-222222222222"
	invoiceTestDocument  = "33333333-3333-4333-8333-333333333333"
	invoiceTestReading   = "44444444-4444-4444-8444-444444444444"

	invoiceRoutePrice   = "GET /api/invoice-readings/price"
	invoiceRouteHash    = "GET /api/document/by-hash"
	invoiceRouteUpload  = "POST /api/document/upload"
	invoiceRouteRead    = "POST /api/invoice-readings"
	invoiceRouteReading = "GET /api/invoice-readings/" + invoiceTestReading
	invoiceRouteCheck   = "POST /api/contractor-invoices/check"

	invoiceTestQueued = `{"guid":"` + invoiceTestReading + `","status":"Queued"}`
	invoiceTestReady  = `{"guid":"` + invoiceTestReading + `","status":"Ready","credits":10,"warnings":["SomeFieldsUnread"],
		"suggestion":{"vendorGuid":"` + invoiceTestVendor + `","vendorName":"Rafverk","alreadyRecorded":false},
		"result":{"isInvoice":true,"vendorName":"Rafverk\u001b[31m\u202e ehf","invoiceNumber":"R-100","invoiceDate":"2026-12-20","dueDate":null,
		"currencyCode":"ISK","subtotalAmount":100000.10,"taxAmount":24000,"freightAmount":null,"totalAmount":124000.10,"billedHours":null,
		"lines":[],"unreadableFields":["dueDate"]}}`
	invoiceTestComparison = `{"billedHours":null,"recordedHours":null,"hoursInvoicedEarlier":0,"agreedAmount":100000,"amountInvoicedEarlier":0,
		"visits":[],"differences":[],"notes":["NoArrivalRecord"]}`
)

type invoiceReply struct {
	status int
	body   string
}

type invoiceTestServer struct {
	replies map[string][]invoiceReply
	calls   []string
	bodies  map[string]map[string]any
	key     string
}

// runInvoiceCheck answers each route with its replies in order and repeats the last one.
func runInvoiceCheck(t *testing.T, style, stdin string, change map[string][]invoiceReply, extra ...string) (*invoiceTestServer, string, string, error) {
	t.Helper()
	server := &invoiceTestServer{bodies: map[string]map[string]any{}, replies: map[string][]invoiceReply{
		invoiceRoutePrice:   {{200, `{"credits":10}`}},
		invoiceRouteHash:    {{204, ""}},
		invoiceRouteUpload:  {{201, `{"guid":"` + invoiceTestDocument + `"}`}},
		invoiceRouteRead:    {{202, invoiceTestQueued}},
		invoiceRouteReading: {{200, invoiceTestReady}},
		invoiceRouteCheck:   {{200, invoiceTestComparison}},
	}}
	for route, replies := range change {
		server.replies[route] = replies
	}
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		route := r.Method + " " + r.URL.Path
		if strings.HasPrefix(route, invoiceRouteHash+"/") {
			route = invoiceRouteHash
		}
		server.calls = append(server.calls, route)
		raw, _ := io.ReadAll(r.Body)
		if route == invoiceRouteUpload {
			server.key = r.Header.Get("Idempotency-Key")
		} else if len(raw) > 0 {
			var body map[string]any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			_ = decoder.Decode(&body)
			server.bodies[route] = body
		}
		replies := server.replies[route]
		if len(replies) == 0 {
			http.NotFound(w, r)
			return
		}
		if len(replies) > 1 {
			server.replies[route] = replies[1:]
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(replies[0].status)
		_, _ = io.WriteString(w, replies[0].body)
	})
	previous := invoicePollInterval
	invoicePollInterval = time.Millisecond
	t.Cleanup(func() { invoicePollInterval = previous })

	file := writeTestImage(t, t.TempDir(), "invoice.pdf", []byte("%PDF-1.7 invoice"))
	cmd := newInvoiceCheckCmd(factory, &style)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(append([]string{file, "--workorder", invoiceTestWorkorder}, extra...))

	// JSON goes through output.Print, which writes to os.Stdout.
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = write
	runErr := cmd.Execute()
	os.Stdout = stdout
	_ = write.Close()
	printed, _ := io.ReadAll(read)
	return server, out.String() + string(printed), stderr.String(), runErr
}

func TestInvoiceCheckShowsPriceFirstThenReadsAndCompares(t *testing.T) {
	server, out, stderr, err := runInvoiceCheck(t, "table", "y\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{invoiceRoutePrice, invoiceRouteHash, invoiceRouteUpload, invoiceRouteRead, invoiceRouteReading, invoiceRouteCheck}
	if !slices.Equal(server.calls, want) {
		t.Fatalf("calls = %v", server.calls)
	}
	if !validPublicGUID(server.key) {
		t.Errorf("Idempotency-Key = %q", server.key)
	}
	if !strings.Contains(stderr, "up to 10 AI credits") {
		t.Errorf("price is not shown: %q", stderr)
	}
	if body := server.bodies[invoiceRouteRead]; body["documentGuid"] != invoiceTestDocument || body["confirmedCredits"] != json.Number("10") {
		t.Errorf("reading request = %v", body)
	}
	body := server.bodies[invoiceRouteCheck]
	for name, value := range map[string]any{
		"vendorGuid": invoiceTestVendor, "workorderGuid": invoiceTestWorkorder, "sourceDocumentGuid": invoiceTestDocument,
		"invoiceNumber": "R-100", "invoiceDate": "2026-12-20", "currencyCode": "ISK",
		"subtotalAmount": json.Number("100000.10"), "taxAmount": json.Number("24000"), "totalAmount": json.Number("124000.10"),
	} {
		if body[name] != value {
			t.Errorf("%s = %v, want %v", name, body[name], value)
		}
	}
	for _, name := range []string{"billedHours", "dueDate"} {
		if _, sent := body[name]; sent {
			t.Errorf("%s was not read and must be left out", name)
		}
	}
	for _, text := range []string{"This is a suggestion", "Some fields could not be read", "No differences in what could be compared",
		"Could not be compared:", "no arrival is recorded", "No invoice was saved or paid"} {
		if !strings.Contains(out, text) {
			t.Errorf("missing %q in:\n%s", text, out)
		}
	}
	if strings.ContainsAny(out, "\x1b\u202e") {
		t.Errorf("text from the file reached the terminal unescaped: %q", out)
	}
}

func TestInvoiceCheckSendsNothingBeforeThePriceIsApproved(t *testing.T) {
	for name, stdin := range map[string]string{"no": "n\n", "enter": "\n", "no answer": ""} {
		t.Run(name, func(t *testing.T) {
			server, out, _, err := runInvoiceCheck(t, "table", stdin, nil)
			if err == nil || !strings.Contains(err.Error(), "Nothing was run or charged") {
				t.Fatalf("error = %v", err)
			}
			if !slices.Equal(server.calls, []string{invoiceRoutePrice}) || out != "" {
				t.Fatalf("calls = %v, output = %q", server.calls, out)
			}
		})
	}
}

func TestInvoiceCheckRefusesBadInputBeforeAnyRequest(t *testing.T) {
	for _, extra := range [][]string{
		{"--workorder", "12"}, {"--vendor", "12"}, {"--hours", "-1"}, {"--total", "1.234,50"},
		{"--invoice-date", "20.12.2026"}, {"--currency", "kr."}, {"--invoice-number", " "}, {"--timeout", "0s"},
	} {
		server, _, _, err := runInvoiceCheck(t, "table", "y\n", nil, extra...)
		if err == nil || !strings.Contains(err.Error(), "Nothing was sent") || len(server.calls) != 0 {
			t.Errorf("%v: error = %v, calls = %v", extra, err, server.calls)
		}
	}
}

func TestInvoiceCheckScriptGetsCleanJSONAndReusesTheStoredFile(t *testing.T) {
	server, out, _, err := runInvoiceCheck(t, "json", "", map[string][]invoiceReply{
		invoiceRouteHash: {{200, `{"guid":"` + invoiceTestDocument + `"}`}},
		invoiceRouteRead: {{202, invoiceTestReady}},
	}, "--yes", "--hours", "6.50")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(server.calls, []string{invoiceRoutePrice, invoiceRouteHash, invoiceRouteRead, invoiceRouteCheck}) {
		t.Fatalf("calls = %v", server.calls)
	}
	if got := server.bodies[invoiceRouteCheck]["billedHours"]; got != json.Number("6.50") {
		t.Errorf("billedHours = %v", got)
	}
	var report struct {
		SavedAsInvoice *bool
		DocumentGUID   string `json:"documentGuid"`
		Reading        map[string]any
		CheckedValues  map[string]any
		Comparison     map[string]any
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, out)
	}
	if report.SavedAsInvoice == nil || *report.SavedAsInvoice || report.DocumentGUID != invoiceTestDocument ||
		report.Reading["status"] != "Ready" || report.CheckedValues["invoiceNumber"] != "R-100" || report.Comparison["notes"] == nil {
		t.Fatalf("report = %s", out)
	}
}

func TestInvoiceCheckAsksAgainWhenThePriceChanges(t *testing.T) {
	changed := map[string][]invoiceReply{invoiceRouteRead: {
		{409, `{"code":"price_changed","error":"The price changed.","credits":15}`}, {202, invoiceTestReady}}}

	server, _, stderr, err := runInvoiceCheck(t, "table", "y\ny\n", changed)
	if err != nil {
		t.Fatal(err)
	}
	if server.bodies[invoiceRouteRead]["confirmedCredits"] != json.Number("15") || !strings.Contains(stderr, "up to 15 AI credits") {
		t.Fatalf("body = %v, stderr = %q", server.bodies[invoiceRouteRead], stderr)
	}

	server, _, _, err = runInvoiceCheck(t, "table", "", changed, "--yes")
	if err == nil || !strings.Contains(err.Error(), "from 10 to 15 credits") || slices.Contains(server.calls, invoiceRouteCheck) {
		t.Fatalf("a script must not accept a new price: error = %v, calls = %v", err, server.calls)
	}
}

func TestInvoiceCheckNamesMissingValuesInsteadOfGuessing(t *testing.T) {
	unread := strings.NewReplacer(`"vendorGuid":"`+invoiceTestVendor+`"`, `"vendorGuid":null`, `"taxAmount":24000`, `"taxAmount":null`).Replace(invoiceTestReady)
	server, out, _, err := runInvoiceCheck(t, "table", "y\n", map[string][]invoiceReply{invoiceRouteReading: {{200, unread}}})
	if err == nil || !strings.Contains(err.Error(), "--vendor, --tax") {
		t.Fatalf("error = %v", err)
	}
	if slices.Contains(server.calls, invoiceRouteCheck) || !strings.Contains(out, "R-100") {
		t.Fatalf("calls = %v, output = %q", server.calls, out)
	}

	_, _, _, err = runInvoiceCheck(t, "table", "y\n", nil, "--total", "500000")
	if err == nil || !strings.Contains(err.Error(), "do not add up") {
		t.Fatalf("error = %v", err)
	}
}

func TestInvoiceCheckAddsFreightOnlyWhenItExplainsTheTotal(t *testing.T) {
	freight := strings.NewReplacer(`"freightAmount":null`, `"freightAmount":5000.5`, `"totalAmount":124000.10`, `"totalAmount":129000.60`).Replace(invoiceTestReady)
	server, out, _, err := runInvoiceCheck(t, "table", "y\n", map[string][]invoiceReply{invoiceRouteReading: {{200, freight}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := server.bodies[invoiceRouteCheck]["subtotalAmount"]; got != json.Number("105000.6") || !strings.Contains(out, "with freight 5000.5") {
		t.Fatalf("subtotalAmount = %v, output:\n%s", got, out)
	}
}

func TestInvoiceCheckExplainsReadingsAndRefusals(t *testing.T) {
	status := func(value, code string) string {
		return `{"guid":"` + invoiceTestReading + `","status":"` + value + `","errorCode":"` + code + `"}`
	}
	for name, tc := range map[string]struct {
		change map[string][]invoiceReply
		extra  []string
		want   string
	}{
		"failed":           {change: map[string][]invoiceReply{invoiceRouteReading: {{200, status("Failed", "UnsupportedDocument")}}}, want: "Use a PDF"},
		"no credits":       {change: map[string][]invoiceReply{invoiceRouteReading: {{200, status("Blocked", "NoCredits")}}}, want: "not enough AI credits"},
		"not finished":     {change: map[string][]invoiceReply{invoiceRouteReading: {{200, invoiceTestQueued}}}, extra: []string{"--timeout", "50ms"}, want: "not finished"},
		"already recorded": {change: map[string][]invoiceReply{invoiceRouteCheck: {{409, `{"error":"This invoice number is already recorded for the contractor."}`}}}, want: "already recorded for the contractor"},
		"no work order":    {change: map[string][]invoiceReply{invoiceRouteCheck: {{404, `{"error":"Work order was not found."}`}}}, want: "Check --workorder and --vendor"},
		"no price":         {change: map[string][]invoiceReply{invoiceRoutePrice: {{200, `{}`}}}, want: "Nothing was run or charged"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, _, err := runInvoiceCheck(t, "table", "y\n", tc.change, tc.extra...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestInvoiceCheckIsRegisteredUnderInvoice(t *testing.T) {
	cmd, _, err := rootCmd.Find([]string{"invoice", "check"})
	if err != nil || cmd.Name() != "check" {
		t.Fatalf("command = %v, error = %v", cmd, err)
	}
	if !strings.Contains(cmd.Long, "No invoice is saved, accepted or paid") {
		t.Fatal("help must say that no invoice is saved, accepted or paid")
	}
}
