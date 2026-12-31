package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const askSavedID = "66cc6169-2266-4fca-8f26-986a06678dbf"
const askSaved = `{"scheduleGuid":"66cc6169-2266-4fca-8f26-986a06678dbf","metric":"stock.late","period":"asOf","isActive":true,"maturity":"Preview","dayOfWeek":"Monday","timeOfDay":"08:00","format":"csv","timeZone":"Atlantic/Reykjavik","nextRunAtUtc":"2027-01-04T08:00:00Z"}`

func TestWeeklyPersonalSaveListAndStop(t *testing.T) {
	for _, v := range []struct {
		args                          []string
		method, path, reply, contains string
	}{
		{[]string{"weekly", "save", "Hvaða pantanir eru seinar?", "--confirm"}, "POST", askWeeklyPath, askSaved, "08:00"},
		{[]string{"weekly", "list"}, "GET", askWeeklyPath, "[" + askSaved + "]", askSavedID},
		{[]string{"weekly", "stop", askSavedID, "--confirm"}, "DELETE", askWeeklyPath + "/" + askSavedID, `{"scheduleGuid":"` + askSavedID + `","stopped":true}`, "stopped"},
	} {
		t.Run(v.method, func(t *testing.T) {
			factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != v.method || r.URL.RequestURI() != v.path {
					t.Errorf("unexpected weekly request %s %s", r.Method, r.URL.RequestURI())
				}
				if v.method == "POST" {
					var payload map[string]any
					if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload) != 2 || payload["question"] != v.args[2] || payload["confirm"] != true {
						t.Error("unexpected weekly request body")
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, v.reply)
			})
			var out bytes.Buffer
			format := "table"
			command := newAskCommand(factory, &format)
			command.SetOut(&out)
			command.SetArgs(v.args)
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), v.contains) {
				t.Fatalf("missing weekly receipt %q", out.String())
			}
		})
	}
}

func TestWeeklyInvalidOrUnconfirmedCommandsNeverSend(t *testing.T) {
	for _, args := range [][]string{
		{"weekly", "save", "stock.spend"}, {"weekly", "stop", askSavedID}, {"weekly", "stop", "../someone-else", "--confirm"},
		{"weekly", "stop", "00000000-0000-0000-0000-000000000000", "--confirm"},
		{"weekly", "save", "stock.spend", "--confirm", "--email", "other@example.test"},
		{"weekly", "save", "stock.late", "--confirm", "--from", "2026-01-01"},
	} {
		format := "table"
		cmd := newAskCommand(nil, &format)
		cmd.SetArgs(args)
		cmd.SetErr(io.Discard)
		cmd.SetOut(io.Discard)
		if err := cmd.Execute(); err == nil {
			t.Fatalf("did not reject %v", args)
		}
	}
}

func TestWeeklyRejectsMismatchedReceipts(t *testing.T) {
	format := "table"
	command := newAskCommand(nil, &format)
	command.SetOut(io.Discard)
	if printWeeklyReply(command, format, "save", json.RawMessage(askSaved), []string{"stock.spend"}) == nil {
		t.Fatal("wrong metric")
	}
	if printWeeklyReply(command, format, "stop", json.RawMessage(`{"stopped":true,"scheduleGuid":"other"}`), []string{askSavedID}) == nil {
		t.Fatal("wrong receipt")
	}
	for _, body := range []string{"null", "[" + askSaved + "," + askSaved + "]", "[" + strings.Replace(askSaved, "Monday", "Tuesday", 1) + "]"} {
		if printWeeklyReply(command, format, "list", json.RawMessage(body), nil) == nil {
			t.Fatal("accepted invalid weekly list")
		}
	}
}
