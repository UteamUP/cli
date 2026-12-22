package registry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

// TestBugsAndFeaturesUpdateStatusExpectedFromStatus runs update-status against a
// local server: a cancellation must carry expectedFromStatus in the PATCH body,
// and a missing or unknown value must fail before any request is sent.
func TestBugsAndFeaturesUpdateStatusExpectedFromStatus(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	tests := []struct {
		name     string
		args     []string
		wantBody map[string]any
		wantErr  string
	}{
		{
			name:     "cancel sends expected status",
			args:     []string{"Cancelled", "--expected-from-status", "New", "--note", "Duplicate"},
			wantBody: map[string]any{"toStatus": "Cancelled", "expectedFromStatus": "New", "note": "Duplicate"},
		},
		{
			name:     "camelCase status from API output is accepted",
			args:     []string{"cancelled", "--expected-from-status", "inProgress"},
			wantBody: map[string]any{"toStatus": "cancelled", "expectedFromStatus": "inProgress"},
		},
		{
			name:     "other transitions do not need the flag",
			args:     []string{"Validated"},
			wantBody: map[string]any{"toStatus": "Validated"},
		},
		{name: "cancel without flag", args: []string{"Cancelled"}, wantErr: "--expected-from-status is required when cancelling"},
		{name: "lowercase cancel without flag", args: []string{"cancelled"}, wantErr: "--expected-from-status is required when cancelling"},
		{name: "empty flag", args: []string{"Cancelled", "--expected-from-status", " "}, wantErr: "cannot be empty"},
		{name: "unknown status", args: []string{"Cancelled", "--expected-from-status", "Open"}, wantErr: "must be one of New, Validated"},
	}

	domain := findDomain("bugsandfeatures")
	if domain == nil {
		t.Fatal("bugsandfeatures domain not registered")
	}
	var action Action
	for _, candidate := range domain.Actions {
		if candidate.Name == "update-status" {
			action = candidate
		}
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)

			var body map[string]any
			requests := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.Method != http.MethodPatch || r.URL.Path != "/api/bugsandfeatures/"+guid+"/status" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			}))
			defer server.Close()
			if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "isolated-test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}

			logger := logging.New(logging.LevelError)
			format := "json"
			command := buildActionCommand(domain, action, func() (*client.APIClient, error) {
				return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
			}, logger, &format, nil)
			command.SetArgs(append([]string{guid}, tt.args...))
			err := command.Execute()

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				if requests != 0 {
					t.Fatalf("invalid input sent %d requests", requests)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if requests != 1 || !reflect.DeepEqual(body, tt.wantBody) {
				t.Fatalf("requests = %d, body = %v, want %v", requests, body, tt.wantBody)
			}
		})
	}
}
