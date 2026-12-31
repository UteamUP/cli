package registry

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/client"
)

const sapRecord = "8ec480af-590b-4415-9f6d-826c50233ffc"

func TestSapReadsUseTheExactRoutes(t *testing.T) {
	for _, test := range []struct {
		args  []string
		path  string
		query map[string]string
	}{
		{[]string{"status"}, "/api/sap/status", nil},
		{[]string{"link", "show", "asset", sapRecord}, "/api/sap/links/asset/" + sapRecord, nil},
		{[]string{"link", "show", "location", sapRecord}, "/api/sap/links/location/" + sapRecord, nil},
		{[]string{"link", "show", "workorder", sapRecord}, "/api/sap/links/workorder/" + sapRecord, nil},
		{[]string{"link", "show", "stockItem", sapRecord}, "/api/sap/links/stockItem/" + sapRecord, nil},
		{[]string{"link", "find", "--kind", "asset", "--number", "000000000010004711"}, "/api/sap/links",
			map[string]string{"kind": "asset", "sapNumber": "000000000010004711"}},
		{[]string{"link", "find", "--kind", "location", "--number", "AB-01/2 #3&x=%"}, "/api/sap/links",
			map[string]string{"kind": "location", "sapNumber": "AB-01/2 #3&x=%"}},
		{[]string{"records"}, "/api/sap/records", nil},
		{[]string{"records", "--kind", "stockItem", "--state", "missingInSap", "--page", "2"}, "/api/sap/records",
			map[string]string{"kind": "stockItem", "state": "missingInSap", "page": "2"}},
	} {
		requests, err := runRegisteredDomainCommand(t, "sap", test.args...)
		if err != nil || len(requests) != 1 {
			t.Fatalf("%v: %+v, %v", test.args, requests, err)
		}
		request := requests[0]
		if request.method != "GET" || request.path != test.path || len(request.body) != 0 || len(request.query) != len(test.query) {
			t.Errorf("%v: unexpected request %+v", test.args, request)
		}
		for name, want := range test.query {
			if got := request.query[name]; len(got) != 1 || got[0] != want {
				t.Errorf("%v: %s = %v, want %q", test.args, name, got, want)
			}
		}
	}
}

func TestSapRefusesInvalidInputBeforeTheNetwork(t *testing.T) {
	for _, args := range [][]string{
		{"status", "extra"},
		{"link", "show", "asset"},
		{"link", "show", "purchaseOrder", sapRecord},
		{"link", "show", "asset", "42"},
		{"link", "show", "asset", emptyUUIDValue},
		{"link", "show", "asset", sapRecord, "extra"},
		{"link", "find", "--kind", "asset"},
		{"link", "find", "--number", "1"},
		{"link", "find", "--kind", "asset", "--number", " "},
		{"link", "find", "--kind", "Asset", "--number", "1"},
		{"records", "--kind", "vendor"},
		{"records", "--state", "missing"},
		{"records", "asset"},
	} {
		if requests, err := runRegisteredDomainCommand(t, "sap", args...); err == nil || len(requests) != 0 {
			t.Errorf("%v: requests=%d err=%v", args, len(requests), err)
		}
	}
}

func TestSapOffersOnlyTheFourReads(t *testing.T) {
	want := map[string]string{
		"status":    "uteamup_sap_status_get",
		"link show": "uteamup_sap_link_show",
		"link find": "uteamup_sap_link_find",
		"records":   "uteamup_sap_records_list",
	}
	actions := findDomain("sap").Actions
	if len(actions) != len(want) {
		t.Errorf("got %d actions, want %d", len(actions), len(want))
	}
	for _, action := range actions {
		name := strings.TrimSpace(action.Group + " " + action.Name)
		if want[name] != action.ToolName || action.HTTPMethod != "GET" {
			t.Errorf("unexpected action %s: %s %s", name, action.HTTPMethod, action.ToolName)
		}
	}
}

func TestSapLinkReportsNoContentAsNullAndKeepsErrors(t *testing.T) {
	status := http.StatusNoContent
	api := projectTransportClient(t, "apikey", client.RetryOptions{}, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	})
	for _, args := range [][]string{
		{"link", "show", "asset", sapRecord},
		{"link", "find", "--kind", "asset", "--number", "10004711"},
	} {
		status = http.StatusNoContent
		printed, err := captureSapOutput(t, func() error { return executeProjectTransport(t, api, "sap", args) })
		if err != nil || strings.TrimSpace(printed) != "null" {
			t.Errorf("%v: printed %q, %v", args, printed, err)
		}
		status = http.StatusForbidden
		printed, err = captureSapOutput(t, func() error { return executeProjectTransport(t, api, "sap", args) })
		if err == nil || strings.Contains(printed, "null") {
			t.Errorf("%v: a denied read must fail, printed %q", args, printed)
		}
	}
}

func captureSapOutput(t *testing.T, run func() error) (string, error) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	original := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = original }()
	runErr := run()
	_ = writer.Close()
	printed, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(printed), runErr
}
