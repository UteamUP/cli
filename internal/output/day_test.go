package output

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestPrintDayShowsEveryPartOfTheDay(t *testing.T) {
	out := captureStdout(t, func() {
		if err := PrintDay(os.Stdout, json.RawMessage(`{
			"date":"2026-12-31","timeZoneId":"Atlantic/Reykjavik","preparedAtUtc":"2026-12-31T06:30:00Z","totalCount":60,
			"answer":{"answer":"question","note":"Which van?","reply":"The blue one"},
			"items":[
				{"workorderGuid":"guid-1","code":"WO-1","name":"Pump\u001b[31m\tcheck","state":"clear","preferredStart":"08:00","emergency":true},
				{"workorderGuid":"guid-2","code":"WO-2","name":"Valve","state":"waiting","waitingFor":["hold","permit"],
				 "answer":{"answer":"cannot","waitingForPlanner":true}}],
			"deliveries":[{"orderNumber":"PO-7","vendorName":"Acme","status":"Shipped"}],
			"weather":[{"locationName":"Harbour","temperatureCelsius":-2.4,"windSpeedKmh":90,"severe":true}]}`)); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{
		"2026-12-31 (Atlantic/Reykjavik)", "question (Which van?); planner: The blue one",
		"guid-1", "guid-2", "emergency", "waiting: hold, permit", "cannot; waiting for planner",
		"Showing 2 jobs; 60 are open today.", "Parts in stock are not checked",
		"PO-7", "Acme", "Harbour", "-2 °C", "90 km/h", "severe", "prepared 2026-12-31T06:30:00Z",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Error("a job name reached the terminal with control characters")
	}
}

func TestPrintDaySaysWhenNothingWasPrepared(t *testing.T) {
	out := captureStdout(t, func() {
		if err := PrintDay(os.Stdout, json.RawMessage(`{"date":"2026-12-31","timeZoneId":"UTC","items":[],"totalCount":0}`)); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "No jobs today.") || !strings.Contains(out, "have not been prepared") {
		t.Error(out)
	}
}

func TestPrintDayDecisionsKeepsLaterNotesAndSaysWhenCut(t *testing.T) {
	out := captureStdout(t, func() {
		// The API leaves null fields out, so the first row has no note or worker.
		if err := PrintDayDecisions(os.Stdout, json.RawMessage(`{"hasMore":true,"items":[
			{"kind":"unassigned","date":"2026-12-31","workorderName":"Fan"},
			{"kind":"cannot","date":"2026-12-31","workerName":"Anna","note":"No van"}]}`)); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"unassigned", "Fan", "Anna", "No van", "More decisions are waiting"} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q:\n%s", want, out)
		}
	}
}
