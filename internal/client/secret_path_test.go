package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/logging"
)

const exportToken = "tok_very-secret.value"

// captureStderr returns everything the logger writes while fn runs.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = writer
	defer func() { os.Stderr = original }()
	done := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(reader)
		done <- string(data)
	}()
	fn()
	_ = writer.Close()
	return <-done
}

func TestSensorExportTokenNeverReachesLogsOrErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := sensorExportPathPrefix + exportToken

	echoing := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			t.Errorf("request path = %s, want the real token", r.URL.Path)
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"instance":"` + r.URL.Path + `"}`))
	}))
	defer echoing.Close()
	unreachable := httptest.NewTLSServer(http.NotFoundHandler())
	unreachable.Close()

	for name, baseURL := range map[string]string{"server error": echoing.URL, "network error": unreachable.URL} {
		t.Run(name, func(t *testing.T) {
			if err := auth.SaveToken(&auth.TokenData{APIOrigin: baseURL, AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
				TenantGUID: "44444444-4444-4444-8444-444444444444"}); err != nil {
				t.Fatal(err)
			}
			var callErr error
			logs := captureStderr(t, func() {
				api := NewAPIClient(baseURL, 2*time.Second, true,
					RetryOptions{MaxRetries: 1, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond}, logging.New(logging.LevelDebug))
				_, callErr = api.CallREST(context.Background(), http.MethodGet, path, nil, nil, "sensor-export-redeem")
			})
			if callErr == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(callErr.Error(), exportToken) {
				t.Errorf("error leaked the token: %v", callErr)
			}
			if !strings.Contains(logs, redactedPathValue) {
				t.Errorf("expected a redacted request in the logs: %s", logs)
			}
			if strings.Contains(logs, exportToken) {
				t.Errorf("logs leaked the token: %s", logs)
			}
		})
	}
}

func TestRedactSecretPathLeavesOtherPathsAlone(t *testing.T) {
	for _, path := range []string{"/api/asset/1", "/api/sensor-exports", "/api/sensor-exports/"} {
		if got := redactSecretPath(path); got != path {
			t.Errorf("redactSecretPath(%q) = %q", path, got)
		}
	}
	if got := redactSecretPath("/API/sensor-exports/abc"); got != sensorExportPathPrefix+redactedPathValue {
		t.Errorf("redactSecretPath = %q", got)
	}
}
