package registry

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	handoverJob       = "ca9cc908-c97f-4cdc-99e5-46c1be759e8d"
	handoverOffer     = "0c67bdc8-85fd-4add-b270-6bb072690da0"
	handoverOperation = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	handoverColleague = "ce8e8f91-561f-4910-af8b-6283315d5eaa"
	handoverPhoto     = "091c5eda-a70a-44ca-993b-cfc5a11356f2"
)

func TestWorkorderHandoverSendKeepsLinesWithCommasAndSendsEmptyLists(t *testing.T) {
	base := []string{"handover-send", handoverJob, "--operation-guid", handoverOperation, "--recipient-guid",
		handoverColleague, "--machine-state", "Stopped at the gearbox", "--minutes", "40"}
	full := append(append([]string{}, base...), "--open-step", `"Fill oil, check level"`, "--open-step", "Align belt",
		"--lock", "My padlock on Q1", "--photo-guid", handoverPhoto)
	for _, test := range []struct {
		args                 []string
		steps, locks, photos []any
	}{
		{base, []any{}, []any{}, []any{}},
		{full, []any{"Fill oil, check level", "Align belt"}, []any{"My padlock on Q1"}, []any{handoverPhoto}},
	} {
		req, err := runRegisteredDomainCommand(t, "workorder", test.args...)
		if err != nil || len(req) != 1 || req[0].method != "POST" ||
			req[0].path != "/api/workorder/by-guid/"+handoverJob+"/handovers" {
			t.Fatal("expected one offer", err, req)
		}
		want := map[string]any{"operationGuid": handoverOperation, "recipientGuid": handoverColleague,
			"machineState": "Stopped at the gearbox", "minutes": float64(40),
			"openSteps": test.steps, "locks": test.locks, "photoGuids": test.photos}
		if !reflect.DeepEqual(req[0].body, want) {
			t.Fatalf("body = %#v, want %#v", req[0].body, want)
		}
	}
	for index := 2; index < len(base); index += 2 {
		missing := append(append([]string{}, base[:index]...), base[index+2:]...)
		if req, err := runRegisteredDomainCommand(t, "workorder", missing...); err == nil || len(req) != 0 {
			t.Fatalf("%s must be required", base[index])
		}
	}
}

func TestWorkorderHandoverAcceptNeedsAnExplicitConfirmation(t *testing.T) {
	base := []string{"handover-accept", handoverJob, handoverOffer}
	for _, args := range [][]string{base, append(base[:3:3], "--confirm=false"), {base[0], handoverJob, "--confirm"},
		{base[0], handoverJob, "8", "--confirm"}, append(base[:3:3], "extra", "--confirm")} {
		if req, err := runRegisteredDomainCommand(t, "workorder", args...); err == nil || len(req) != 0 {
			t.Fatalf("must reject before request: %v", args)
		}
	}
	req, err := runRegisteredDomainCommand(t, "workorder", append(base[:3:3], "--confirm")...)
	if err != nil || len(req) != 1 || req[0].method != "POST" ||
		req[0].path != "/api/workorder/by-guid/"+handoverJob+"/handovers/"+handoverOffer+"/accept" ||
		!reflect.DeepEqual(req[0].body, map[string]any{"confirm": true}) {
		t.Fatal("expected one confirmed acceptance", err, req)
	}
}

func TestWorkorderHandoversReadsOnePage(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "workorder", "handovers", handoverJob, "--page", "2")
	if err != nil || len(req) != 1 || req[0].method != "GET" || len(req[0].body) != 0 ||
		req[0].path != "/api/workorder/by-guid/"+handoverJob+"/handovers" || url.Values(req[0].query).Get("page") != "2" {
		t.Fatal("expected a single read", err, req)
	}
}

func TestHandoverRejectsInvalidBillingAndEvidenceBeforeCreatingAClient(t *testing.T) {
	send := []string{"handover-send", handoverJob, "--operation-guid", handoverOperation,
		"--recipient-guid", handoverColleague, "--machine-state", "Stopped", "--minutes", "0"}
	for _, args := range [][]string{
		{"closeout-draft", handoverJob, "--note", "  "},
		{"closeout-draft", handoverJob, "--photo", "unused.jpg"},
		{"closeout-draft", handoverJob, "--photo", "unused.jpg", "--maximum-credits", "1"},
		{"closeout-draft", handoverJob, "--photo", "unused.jpg", "--credit-tenant-guid", handoverJob, "--maximum-credits", "0"},
		{"closeout-draft", handoverJob, "--note", "done", "--maximum-credits", "50"},
		{"handovers", handoverJob, "--page", "0"},
		{"handovers", handoverJob, "--page", "100001"},
		append(append([]string{}, send...), "--photo-guid", emptyUUIDValue),
		append(append([]string{}, send...), "--photo-guid", handoverPhoto, "--photo-guid", handoverPhoto),
		append(append([]string{}, send[:len(send)-1]...), "10081"),
	} {
		format := "json"
		cmd := buildDomainCommand(findDomain("workorder"), func() (*client.APIClient, error) {
			t.Fatal("invalid input reached the client factory", args)
			return nil, nil
		}, logging.New(logging.LevelError), &format, &ExportConfig{})
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Fatal("expected validation error", args)
		}
	}
}

func TestWorkorderCloseoutDraftSendsAFormAndOnlyTheGivenFields(t *testing.T) {
	photo := filepath.Join(t.TempDir(), "meter.jpg")
	if err := os.WriteFile(photo, []byte{0xff, 0xd8, 0xff, 0xd9}, 0o600); err != nil {
		t.Fatal(err)
	}
	const tenant = "55555555-5555-4555-8555-555555555555"
	for name, test := range map[string]struct {
		args   []string
		fields map[string][]string
		files  int
	}{
		"note": {[]string{"--note", "Skipti um reim, 1,5 klst"}, map[string][]string{"note": {"Skipti um reim, 1,5 klst"}}, 0},
		"photo": {[]string{"--photo", photo, "--credit-tenant-guid", tenant, "--maximum-credits", "30"},
			map[string][]string{"creditTenantGuid": {tenant}, "maximumCredits": {"30"}}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("USERPROFILE", os.Getenv("HOME"))
			calls := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodPost || r.URL.Path != "/api/workorder/by-guid/"+handoverJob+"/closeout-prepare" || r.URL.RawQuery != "" {
					t.Errorf("route = %s %s", r.Method, r.URL)
				}
				if err := r.ParseMultipartForm(1 << 20); err != nil {
					t.Error(err)
					return
				}
				if !reflect.DeepEqual(r.MultipartForm.Value, test.fields) || len(r.MultipartForm.File["photo"]) != test.files {
					t.Errorf("form = %#v, files = %d", r.MultipartForm.Value, len(r.MultipartForm.File["photo"]))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{}`))
			}))
			defer server.Close()
			if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "closeout-fixture", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: tenant}); err != nil {
				t.Fatal(err)
			}
			api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError))
			format := "json"
			command := buildDomainCommand(findDomain("workorder"), func() (*client.APIClient, error) { return api, nil }, logging.New(logging.LevelError), &format, &ExportConfig{})
			command.SetArgs(append([]string{"closeout-draft", handoverJob}, test.args...))
			if err := command.Execute(); err != nil || calls != 1 {
				t.Fatal("expected one draft request", err, calls)
			}
		})
	}
}
