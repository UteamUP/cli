package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/aiprice"
)

const (
	deskItem  = "11111111-1111-4111-8111-111111111111"
	deskJob   = "22222222-2222-4222-8222-222222222222"
	deskStock = "33333333-3333-4333-8333-333333333333"
	deskBatch = "44444444-4444-4444-8444-444444444444"
	// #nosec G101 -- test value, not a credential.
	deskToken = "signed-preview"

	deskReadyLine = `{"input":{"action":"take","quantity":2,"itemText":"legur","stockItemGuid":"` + deskItem + `"},"action":"take","quantity":2.000,"unit":"pcs","stockItemName":"Lega \u001b[31m6204","stockName":"Main","workorderNumber":"WO-2026-01042","onHandBefore":10,"onHandAfter":8.500,"questions":[]}`
	deskApplied   = `{"action":"take","stockItemName":"Lega 6204","quantity":2,"unit":"pcs","stockName":"Main","quantityBefore":10,"quantityAfter":8,"status":"Applied"}`
	deskPending   = `{"action":"receive","stockItemName":"Gloves","quantity":900,"unit":"pcs","stockName":"Main","status":"PendingApproval"}`
)

type deskReply struct {
	status int // 0 means 200; -1 drops the connection.
	body   string
}

type deskCall struct {
	route string
	body  map[string]any
}

type deskFixture struct {
	t       *testing.T
	replies []deskReply
	calls   []deskCall
	person  bool
	format  string
	out     bytes.Buffer
	err     bytes.Buffer
}

func newDeskFixture(t *testing.T, replies ...deskReply) *deskFixture {
	t.Helper()
	t.Setenv("LC_ALL", "en_US.UTF-8")
	delay := stockDeskRetryDelay
	stockDeskRetryDelay = 0
	t.Cleanup(func() { stockDeskRetryDelay = delay })
	return &deskFixture{t: t, replies: replies, person: true, format: "table"}
}

func (f *deskFixture) run(input string, args ...string) error {
	f.t.Helper()
	factory := newJournalImagesTestClient(f.t, func(w http.ResponseWriter, r *http.Request) {
		call := deskCall{route: strings.TrimPrefix(r.URL.Path, stockDeskPath)}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&call.body) != nil {
			f.t.Errorf("wrong request %s %s", r.Method, r.URL)
		}
		f.calls = append(f.calls, call)
		if len(f.calls) > len(f.replies) {
			f.t.Errorf("unexpected request %d to %s", len(f.calls), call.route)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		reply := f.replies[len(f.calls)-1]
		if reply.status < 0 {
			panic(http.ErrAbortHandler)
		}
		operation, _ := call.body["operationGuid"].(string)
		if operation == "" {
			operation = deskBatch
		}
		w.Header().Set("Content-Type", "application/json")
		if reply.status != 0 {
			w.WriteHeader(reply.status)
		}
		_, _ = io.WriteString(w, strings.ReplaceAll(reply.body, "OPERATION", operation))
	})
	cmd := newStockDeskCmd(factory, &f.format, func(*cobra.Command) bool { return f.person })
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(&f.out)
	cmd.SetErr(&f.err)
	cmd.SetArgs(args)
	return cmd.Execute()
}

func (f *deskFixture) routes() string {
	routes := make([]string, len(f.calls))
	for i, call := range f.calls {
		routes[i] = call.route
	}
	return strings.Join(routes, " ")
}

// line returns the only line sent in one request.
func (f *deskFixture) line(call int) map[string]any {
	f.t.Helper()
	lines, _ := f.calls[call].body["lines"].([]any)
	if len(lines) != 1 {
		f.t.Fatalf("request %d sent %d lines", call, len(lines))
	}
	return lines[0].(map[string]any)
}

func deskReady() deskReply {
	return deskReply{body: `{"operationGuid":"OPERATION","ready":true,"confirmationToken":"` + deskToken + `","lines":[` + deskReadyLine + `]}`}
}

func deskOpen(input, questions string) deskReply {
	return deskReply{body: `{"operationGuid":"OPERATION","ready":false,"lines":[{"input":` + input + `,"action":"take","unit":"pcs","questions":[` + questions + `]}]}`}
}

func deskRecorded(lines string) deskReply {
	return deskReply{body: `{"operationGuid":"OPERATION","confirmedAtUtc":"2026-12-31T12:00:00Z","lines":[` + lines + `]}`}
}

func TestStockDeskRecordsOnceAfterOneYes(t *testing.T) {
	f := newDeskFixture(t, deskReady(), deskRecorded(deskApplied))
	if err := f.run("y\n", "tók", "2 legur í verk 1042"); err != nil {
		t.Fatal(err)
	}
	operation, _ := f.calls[0].body["operationGuid"].(string)
	if f.routes() != "prepare confirm" || f.calls[0].body["text"] != "tók 2 legur í verk 1042" || !validPublicGUID(operation) {
		t.Fatalf("unexpected calls %+v", f.calls)
	}
	if confirm := f.calls[1].body; len(confirm) != 2 || confirm["operationGuid"] != operation || confirm["confirmationToken"] != deskToken {
		t.Errorf("confirmed something else: %v", confirm)
	}
	if preview := f.err.String(); !strings.Contains(preview, "2 pcs Lega") || !strings.Contains(preview, "10 → 8.5") || strings.Contains(preview, "\x1b") {
		t.Errorf("unsafe or incomplete preview: %q", preview)
	}
	if out := f.out.String(); !strings.HasPrefix(out, "Recorded.") || !strings.Contains(out, "ut stock desk undo "+operation) {
		t.Errorf("unexpected receipt: %q", out)
	}
}

func TestStockDeskRecordsNothingWithoutAYes(t *testing.T) {
	for _, input := range []string{"", "\n", "n\n", "q\n"} {
		f := newDeskFixture(t, deskReady())
		if err := f.run(input, "took 2 bearings"); err == nil || !strings.Contains(err.Error(), "Nothing was recorded") {
			t.Errorf("%q: %v", input, err)
		}
		if f.routes() != "prepare" {
			t.Errorf("%q sent %s", input, f.routes())
		}
	}
}

func TestStockDeskWithoutTerminalOnlyPreviews(t *testing.T) {
	f := newDeskFixture(t, deskReady())
	f.person = false
	if err := f.run("y\ny\n", "took 2 bearings"); err != nil {
		t.Fatal(err)
	}
	if f.routes() != "prepare" || !strings.Contains(f.out.String(), "2 pcs Lega") || !strings.Contains(f.err.String(), "Nothing was recorded") {
		t.Errorf("calls %s, out %q, err %q", f.routes(), f.out.String(), f.err.String())
	}

	f = newDeskFixture(t)
	f.person = false
	if err := f.run("y\n", "undo", deskBatch); err == nil || len(f.calls) != 0 {
		t.Errorf("undo without a person: %v, %d calls", err, len(f.calls))
	}
}

func TestStockDeskJSONPreviewWithholdsTheToken(t *testing.T) {
	f := newDeskFixture(t, deskReady())
	f.person, f.format = false, "json"
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = writer
	runErr := f.run("", "took 2 bearings")
	os.Stdout = stdout
	_ = writer.Close()
	data, _ := io.ReadAll(reader)
	if runErr != nil {
		t.Fatal(runErr)
	}
	var preview map[string]any
	if json.Unmarshal(data, &preview) != nil || preview["ready"] != true || strings.Contains(string(data), deskToken) {
		t.Errorf("unsafe or unreadable JSON: %s", data)
	}
}

func TestStockDeskAnswersGoIntoTheSameBatch(t *testing.T) {
	const said = `{"action":"take","quantity":2,"unit":"box","itemText":"legur","workorderText":"dæla"}`
	twoItems := `{"code":"item","message":"m","candidates":[{"guid":"` + deskStock + `","name":"A"},{"guid":"` + deskItem + `","name":"B","onHand":4.0,"unit":"pcs"}]}`
	oneJob := `{"code":"workorder","message":"m","candidates":[{"guid":"` + deskJob + `","name":"Pump","detail":"WO-1"}]}`
	tests := []struct {
		name, input, questions, answers string
		want                            map[string]any
		absent                          []string
	}{
		{"item by number", said, twoItems, "2\n", map[string]any{"stockItemGuid": deskItem}, nil},
		{"item by name", said, twoItems, "SKU-77\n", map[string]any{"itemText": "SKU-77"}, []string{"stockItemGuid"}},
		{"job by number", said, oneJob, "1\n", map[string]any{"workorderGuid": deskJob}, []string{"noWorkorder"}},
		{"no job", said, oneJob, "2\n", map[string]any{"noWorkorder": true}, []string{"workorderGuid", "workorderText"}},
		{"another job", said, oneJob, "#1042\n", map[string]any{"workorderText": "#1042"}, []string{"workorderGuid", "noWorkorder"}},
		{"pack size", said, `{"code":"packSize"}`, "0\nx1\n012,5\n", map[string]any{"unitsPerPack": 12.5, "quantity": 2.0, "unit": "box"}, nil},
		{"unit", said, `{"code":"unit"}`, "7\n", map[string]any{"quantity": 7.0, "unit": "pcs"}, []string{"unitsPerPack"}},
		{"quantity keeps the pack", `{"action":"take","unit":"box"}`, `{"code":"quantity"}`, "0\n3\n", map[string]any{"quantity": 3.0, "unit": "box"}, nil},
		{"action", `{"quantity":2}`, `{"code":"action"}`, "9\n3\n", map[string]any{"action": "receive"}, nil},
		{"destination", said, `{"code":"destination","candidates":[{"guid":"` + deskStock + `","name":"Van"}]}`, "1\n", map[string]any{"destinationStockGuid": deskStock}, nil},
		{"stock elsewhere", said, `{"code":"insufficientStock","candidates":[{"guid":"` + deskItem + `","name":"B"}]}`, "1\n", map[string]any{"stockItemGuid": deskItem, "quantity": 2.0}, nil},
		{"less than asked", said, `{"code":"insufficientStock"}`, "1\n1\n", map[string]any{"quantity": 1.0, "unit": "pcs"}, nil},
		{"return without job", said, `{"code":"notTaken"}`, "2\n", map[string]any{"noWorkorder": true}, []string{"workorderText"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			f := newDeskFixture(t, deskOpen(test.input, test.questions), deskReady(), deskRecorded(deskApplied))
			if err := f.run(test.answers+"y\n", "took 2 boxes"); err != nil {
				t.Fatalf("%v\n%s", err, f.err.String())
			}
			if f.routes() != "prepare prepare confirm" || f.calls[0].body["operationGuid"] != f.calls[1].body["operationGuid"] ||
				f.calls[1].body["operationGuid"] != f.calls[2].body["operationGuid"] {
				t.Fatalf("the batch changed identity: %+v", f.calls)
			}
			line := f.line(1)
			for key, want := range test.want {
				if line[key] != want {
					t.Errorf("%s is %v, want %v", key, line[key], want)
				}
			}
			for _, key := range test.absent {
				if value, sent := line[key]; sent {
					t.Errorf("%s was still sent as %v", key, value)
				}
			}
		})
	}
}

func TestStockDeskLeavesOutLinesThatCannotBeSettled(t *testing.T) {
	open := `{"operationGuid":"OPERATION","ready":false,"lines":[{"input":{"action":"take","itemText":"serial"},"questions":[{"code":"trackedItem"}]},` + deskReadyLine + `]}`
	f := newDeskFixture(t, deskReply{body: open}, deskReady(), deskRecorded(deskApplied))
	if err := f.run("y\ny\n", "took 1 serial and 2 bearings"); err != nil {
		t.Fatal(err)
	}
	if line := f.line(1); line["stockItemGuid"] != deskItem {
		t.Errorf("kept the wrong line: %v", line)
	}

	f = newDeskFixture(t, deskOpen(`{"action":"take"}`, `{"code":"quantity"}`))
	if err := f.run("x\n", "took bearings"); err == nil || f.routes() != "prepare" {
		t.Errorf("an empty batch continued: %v, %s", err, f.routes())
	}
}

func TestStockDeskTranslatesTheCodeAndExplainsARepeatedQuestion(t *testing.T) {
	question := `{"code":"packSize","message":"SERVER TEXT"}`
	said := `{"action":"take","quantity":2,"unit":"kassi"}`
	f := newDeskFixture(t, deskOpen(said, question), deskOpen(said, question))
	t.Setenv("LC_ALL", "is_IS.UTF-8")
	if err := f.run("12\nq\n", "tók 2 kassa"); err == nil || !strings.Contains(err.Error(), "Ekkert var skráð") {
		t.Fatal(err)
	}
	first, second, _ := strings.Cut(f.err.String(), "SERVER TEXT")
	if strings.Count(first, deskQuestions["packSize"][1]) != 2 || strings.Contains(second, "SERVER TEXT") {
		t.Errorf("unexpected questions: %s", f.err.String())
	}
}

func TestStockDeskUsesAIOnlyAfterTheShownPrice(t *testing.T) {
	unreadable := deskReply{body: `{"operationGuid":"OPERATION","unreadable":true,"aiCreditsRequired":3,"lines":[]}`}

	f := newDeskFixture(t, unreadable)
	if err := f.run("n\n", "wziąłem dwa"); err == nil || f.routes() != "prepare" || !strings.Contains(f.err.String(), "credits: 3") {
		t.Errorf("declined: %v, %s, %q", err, f.routes(), f.err.String())
	}

	f = newDeskFixture(t, unreadable, deskReady(), deskRecorded(deskApplied))
	if err := f.run("y\ny\n", "wziąłem dwa"); err != nil || f.routes() != "prepare prepare/read confirm" ||
		f.calls[0].body["operationGuid"] != f.calls[1].body["operationGuid"] {
		t.Errorf("accepted: %v, %s", err, f.routes())
	}

	for name, reply := range map[string]deskReply{
		"quota":   {body: `{"operationGuid":"OPERATION","unreadable":true,"aiCreditsRequired":3,"quotaBlockedReason":"QuotaExceeded","lines":[]}`},
		"failed":  {body: `{"operationGuid":"OPERATION","unreadable":true,"aiCreditsRequired":3,"error":"no answer","lines":[]}`},
		"dropped": {status: http.StatusBadGateway, body: `{}`},
	} {
		f = newDeskFixture(t, unreadable, reply)
		err := f.run("y\ny\n", "wziąłem dwa")
		var failure *aiprice.Error
		if !errors.As(err, &failure) || f.routes() != "prepare prepare/read" {
			t.Errorf("%s: %v, %s", name, err, f.routes())
		}
	}
}

func TestStockDeskResendsALostConfirmationUnchanged(t *testing.T) {
	f := newDeskFixture(t, deskReady(), deskReply{status: -1}, deskReply{status: http.StatusServiceUnavailable, body: `{}`}, deskRecorded(deskApplied))
	if err := f.run("y\n", "took 2 bearings"); err != nil {
		t.Fatal(err)
	}
	if f.routes() != "prepare confirm confirm confirm" {
		t.Fatalf("sent %s", f.routes())
	}
	for _, call := range f.calls[2:] {
		if call.body["operationGuid"] != f.calls[1].body["operationGuid"] || call.body["confirmationToken"] != deskToken {
			t.Errorf("resent another batch: %v", call.body)
		}
	}

	lost := deskReply{status: -1}
	f = newDeskFixture(t, deskReady(), lost, lost, lost)
	err := f.run("y\n", "took 2 bearings")
	if err == nil || !strings.Contains(err.Error(), "--operation-guid "+f.calls[0].body["operationGuid"].(string)) {
		t.Errorf("no way back to the batch: %v", err)
	}
}

func TestStockDeskShowsABatchThatWasAlreadyRecorded(t *testing.T) {
	recorded := strings.Replace(deskRecorded(deskApplied).body, `"lines"`, `"replayed":true,"lines"`, 1)
	f := newDeskFixture(t, deskReply{body: `{"operationGuid":"OPERATION","ready":false,"lines":[],"alreadyConfirmed":` + recorded + `}`})
	if err := f.run("y\n", "--operation-guid", deskBatch, "took 2 bearings"); err != nil {
		t.Fatal(err)
	}
	if f.routes() != "prepare" || f.calls[0].body["operationGuid"] != deskBatch || !strings.Contains(f.out.String(), "already recorded") {
		t.Errorf("%s: %s", f.routes(), f.out.String())
	}
}

func TestStockDeskConflictOffersANewPreview(t *testing.T) {
	conflict := deskReply{status: http.StatusConflict, body: `{"error":"Lega 6204 is no longer in Main."}`}
	f := newDeskFixture(t, deskReady(), conflict, deskReady(), deskRecorded(deskApplied))
	if err := f.run("y\ny\ny\n", "took 2 bearings"); err != nil {
		t.Fatal(err)
	}
	if f.routes() != "prepare confirm prepare confirm" || f.line(2)["stockItemGuid"] != deskItem || !strings.Contains(f.err.String(), "no longer in Main") {
		t.Errorf("%s: %s", f.routes(), f.err.String())
	}

	f = newDeskFixture(t, deskReady(), conflict)
	if err := f.run("y\nn\n", "took 2 bearings"); err == nil || f.routes() != "prepare confirm" {
		t.Errorf("declined: %v, %s", err, f.routes())
	}
}

func TestStockDeskNeverCallsAPendingLineRecorded(t *testing.T) {
	for lines, want := range map[string]string{
		deskPending:                     "Sent for approval. Stock has not changed.",
		deskApplied + "," + deskPending: "Partly recorded.",
	} {
		f := newDeskFixture(t, deskReady(), deskRecorded(lines))
		if err := f.run("y\n", "received 900 gloves"); err != nil {
			t.Fatal(err)
		}
		if out := f.out.String(); !strings.HasPrefix(out, want) || !strings.Contains(out, "waiting for approval") {
			t.Errorf("unexpected receipt: %s", out)
		}
	}
}

func TestStockDeskExplainsRefusals(t *testing.T) {
	for status, want := range map[int]string{
		http.StatusNotFound:  "not turned on",
		http.StatusForbidden: "StockTransaction.Create",
	} {
		f := newDeskFixture(t, deskReply{status: status, body: `{}`})
		if err := f.run("", "took 2 bearings"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
	// A preview for another batch, or a ready one with open questions, must not be confirmed.
	for _, body := range []string{
		strings.Replace(deskReady().body, "OPERATION", deskBatch, 1),
		strings.Replace(deskReady().body, `"questions":[]`, `"questions":[{"code":"item"}]`, 1),
		strings.Replace(deskReady().body, deskToken, "", 1),
	} {
		f := newDeskFixture(t, deskReply{body: body})
		if err := f.run("y\n", "took 2 bearings"); err == nil || f.routes() != "prepare" {
			t.Errorf("accepted %s: %v", body, err)
		}
	}
	for _, args := range [][]string{{" "}, {strings.Repeat("a", 1001)}, {"--operation-guid", "1", "took 2"}, {"undo", "latest"}} {
		f := newDeskFixture(t)
		if err := f.run("y\n", args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestStockDeskUndo(t *testing.T) {
	undone := deskReply{body: strings.Replace(deskRecorded(deskApplied).body, `"lines"`, `"undoneAtUtc":"2026-12-31T12:05:00Z","lines"`, 1)}

	f := newDeskFixture(t, undone)
	if err := f.run("y\n", "undo"); err != nil || f.routes() != "undo" || f.calls[0].body == nil || f.calls[0].body["operationGuid"] != nil || !strings.HasPrefix(f.out.String(), "Undone.") {
		t.Errorf("latest: %v, %+v, %s", err, f.calls, f.out.String())
	}

	f = newDeskFixture(t)
	if err := f.run("n\n", "undo"); err == nil || len(f.calls) != 0 {
		t.Errorf("declined: %v, %d calls", err, len(f.calls))
	}

	// Only an undo that names its batch may be sent again.
	f = newDeskFixture(t, deskReply{status: -1}, undone)
	if err := f.run("y\n", "undo", deskBatch); err != nil || f.routes() != "undo undo" || f.calls[1].body["operationGuid"] != deskBatch {
		t.Errorf("named: %v, %+v", err, f.calls)
	}
	f = newDeskFixture(t, deskReply{status: -1})
	if err := f.run("y\n", "undo"); err == nil || f.routes() != "undo" || !strings.Contains(err.Error(), "earlier batch") {
		t.Errorf("lost answer: %v, %s", err, f.routes())
	}

	for status, want := range map[int]string{http.StatusNotFound: "no batch to undo", http.StatusConflict: "has moved since"} {
		f = newDeskFixture(t, deskReply{status: status, body: `{"error":"Lega has moved since."}`})
		if err := f.run("y\n", "undo"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestStockDeskIsPartOfTheStockCommand(t *testing.T) {
	for _, path := range [][]string{{"stock", "desk"}, {"stock", "desk", "undo"}} {
		found, _, err := rootCmd.Find(path)
		if err != nil || found.Name() != path[len(path)-1] || found.Flags().Lookup("yes") != nil {
			t.Errorf("%v: %v", path, err)
		}
	}
}
