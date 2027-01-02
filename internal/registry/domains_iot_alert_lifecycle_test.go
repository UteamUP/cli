package registry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

func TestIoTAlertLifecycleSendsOnlyWhatWasAsked(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	for _, tc := range []struct {
		action string
		args   []string
		path   string
		body   map[string]any
	}{
		{"alert-acknowledge", []string{guid, "--note", "Seen"}, "/api/iot/alerts/" + guid + "/acknowledge", map[string]any{"note": "Seen"}},
		{"alert-resolve", []string{guid, "--reason-code", "fixed", "--note", "Back online"}, "/api/iot/alerts/" + guid + "/resolve",
			map[string]any{"reasonCode": "fixed", "note": "Back online"}},
		{"alert-bulk-resolve", []string{"--alert-guids", guid}, "/api/iot/alerts/bulk-resolve", map[string]any{"alertGuids": []any{guid}}},
		{"alert-bulk-resolve", []string{"--alert-type", "2", "--device-guid", guid}, "/api/iot/alerts/bulk-resolve",
			map[string]any{"alertType": float64(2), "deviceGuid": guid}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			var body map[string]any
			var method, path string
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method, path = r.Method, r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{}`))
			}))
			defer server.Close()
			if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}
			logger := logging.New(logging.LevelError)
			format := "json"
			factory := func() (*client.APIClient, error) {
				return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{}, logger), nil
			}
			command := buildActionCommand(findDomain("iot"), findIoTAction(t, tc.action), factory, logger, &format, nil)
			command.SetArgs(tc.args)
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			if method != http.MethodPost || path != tc.path || !reflect.DeepEqual(body, tc.body) {
				t.Fatalf("sent %s %s %v, want POST %s %v", method, path, body, tc.path, tc.body)
			}
		})
	}
}

func TestIoTAlertLifecycleRefusesAMissingOrEmptyGuidBeforeSending(t *testing.T) {
	for _, action := range []string{"alert-acknowledge", "alert-resolve"} {
		for _, args := range [][]string{nil, {"00000000-0000-0000-0000-000000000000"}, {"not-a-guid"}} {
			if request, err := runIoTAction(t, action, args...); err == nil || request != nil {
				t.Fatalf("%s %v must be refused before any request; err=%v request=%v", action, args, err, request)
			}
		}
	}
}
