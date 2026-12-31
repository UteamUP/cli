package registry

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
)

// runStockTable runs one stock command in the default table format against a given server.
func runStockTable(t *testing.T, handler http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "stock-test", AuthMethod: "login",
		ExpiresAt: time.Now().Add(time.Hour), TenantGUID: "55555555-5555-4555-8555-555555555555"}); err != nil {
		t.Fatal(err)
	}
	api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError))
	format := "table"
	command := buildDomainCommand(findDomain("stock"), func() (*client.APIClient, error) { return api, nil },
		logging.New(logging.LevelError), &format, &ExportConfig{})
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(args)
	var err error
	out := captureRegistryStdout(t, func() { err = command.Execute() })
	return out, err
}

func TestStockAnswersCanBePagedFromTheDefaultTable(t *testing.T) {
	const cursor = "22222222-2222-4222-8222-222222222222"
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("before") == cursor {
			_, _ = w.Write([]byte(`{"items":[{"orderNumber":"PO-OLD","answer":{"decision":"unavailable"}}],"before":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":[],"before":"` + cursor + `"}`))
	}
	first, err := runStockTable(t, handler, "po-answers")
	if err != nil || !strings.Contains(first, "--before "+cursor) {
		t.Fatalf("next page is hidden: %v\n%s", err, first)
	}
	second, err := runStockTable(t, handler, "po-answers", "--before", cursor)
	if err != nil || !strings.Contains(second, "PO-OLD") || strings.Contains(second, "--before") {
		t.Fatalf("wrong last page: %v\n%s", err, second)
	}
}

func TestStockDemandTablePrintsTheReviewThatDraftsAccept(t *testing.T) {
	review := strings.Repeat("A1", 32)
	out, err := runStockTable(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"months":6,"lines":[],"review":"` + review + `","canDraft":true}`))
	}, "demand", "--months", "6")
	if err != nil || !strings.Contains(out, review) {
		t.Fatalf("review value is incomplete: %v\n%s", err, out)
	}
}

func TestStockCommandsPreserveDeniedAndChangedResponses(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusConflict} {
		for _, args := range [][]string{{"demand"}, {"po-answers"},
			{"po-answers", "--order-guid", "11111111-1111-4111-8111-111111111111"},
			{"demand-drafts", "--review", strings.Repeat("A1", 32), "--confirm"}} {
			requests := 0
			out, err := runStockTable(t, func(w http.ResponseWriter, _ *http.Request) {
				requests++
				w.WriteHeader(status)
			}, args...)
			var apiErr *clierrors.APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != status || requests != 1 || out != "" {
				t.Fatalf("%v: status %d gave requests=%d err=%v output=%q", args, status, requests, err, out)
			}
		}
	}
}
