package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = original }()
	run()
	writer.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func runComplianceDue(t *testing.T, domain, format, upcoming, overdue string, args ...string) (string, []string, error) {
	t.Helper()
	source := complianceDueSources[domain]
	var calls []string
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/"+source.overdue) {
			_, _ = w.Write([]byte(overdue))
			return
		}
		_, _ = w.Write([]byte(upcoming))
	})
	cmd := newComplianceDueCmd(source, factory, &format)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(args)
	var err error
	out := captureStdout(t, func() {
		cmd.SetOut(os.Stdout)
		err = cmd.Execute()
	})
	return out, calls, err
}

func TestComplianceDueListsOverdueFirstAndEachRowOnce(t *testing.T) {
	out, calls, err := runComplianceDue(t, "asset-calibration", "json",
		`[{"guid":"AA","name":"crossed"},{"guid":"bb","name":"soon"}]`, `[{"guid":"aa","name":"crossed"}]`, "--days", "60")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "GET /api/assetcalibration/due-soon?days=60,GET /api/assetcalibration/overdue" {
		t.Fatalf("calls = %v", calls)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if len(rows) != 2 || rows[0]["dueState"] != "overdue" || rows[1]["name"] != "soon" || rows[1]["dueState"] != "dueSoon" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestComplianceDueUsesInspectionRoutesAndShowsTools(t *testing.T) {
	out, calls, err := runComplianceDue(t, "asset-certification", "table", `[]`,
		`[{"guid":"aa","name":"Lift check","toolName":"Hoist 3","nextCertificationDueDate":"2026-12-01T00:00:00Z"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "GET /api/assetcertification/expiring-soon?days=30,GET /api/assetcertification/expired" {
		t.Fatalf("calls = %v", calls)
	}
	for _, want := range []string{"Lift check", "Hoist 3", "2026-12-01", "overdue"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
}

func TestComplianceDueEmptyListAndBadWindow(t *testing.T) {
	if out, _, err := runComplianceDue(t, "asset-calibration", "json", `[]`, `[]`); err != nil || strings.TrimSpace(out) != "[]" {
		t.Errorf("empty JSON = %q, err %v", out, err)
	}
	if out, _, err := runComplianceDue(t, "asset-calibration", "table", `[]`, `[]`); err != nil || !strings.Contains(out, "No calibrations") {
		t.Errorf("empty table = %q, err %v", out, err)
	}
	for _, days := range []string{"0", "366"} {
		if _, calls, err := runComplianceDue(t, "asset-calibration", "json", `[]`, `[]`, "--days", days); err == nil || len(calls) != 0 {
			t.Errorf("--days %s: calls %v, err %v", days, calls, err)
		}
	}
}

func TestCalibrationShortNamesReachDue(t *testing.T) {
	for _, name := range []string{"calibration", "certification"} {
		for _, action := range []string{"due", "record", "results", "attach-certificate"} {
			found, _, err := rootCmd.Find([]string{name, action})
			if err != nil || found.Name() != action {
				t.Errorf("%s %s resolves to %v, err %v", name, action, found, err)
			}
		}
	}
}
