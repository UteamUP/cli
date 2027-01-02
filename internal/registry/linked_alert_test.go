package registry

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	linkedAlertGUID     = "22222222-2222-4222-8222-222222222222"
	linkedWorkorderGUID = "11111111-1111-4111-8111-111111111111"
)

func TestIoTAlertLifecycleSendsReasonAndNote(t *testing.T) {
	for _, verb := range []string{"acknowledge", "resolve"} {
		t.Run(verb, func(t *testing.T) {
			path := "/api/iot/alerts/" + linkedAlertGUID + "/" + verb
			for _, test := range []struct {
				flags []string
				body  map[string]any
			}{
				{nil, nil},
				{[]string{"--reason-code", "fixed", "--note", "Fan replaced"}, map[string]any{"reasonCode": "fixed", "note": "Fan replaced"}},
			} {
				requests, err := runRegisteredDomainCommand(t, "iot", append([]string{"alert-" + verb, linkedAlertGUID}, test.flags...)...)
				if err != nil || len(requests) != 1 {
					t.Fatalf("requests = %d, error = %v", len(requests), err)
				}
				if requests[0].method != http.MethodPost || requests[0].path != path || !reflect.DeepEqual(requests[0].body, test.body) {
					t.Errorf("request = %+v, want POST %s with %v", requests[0], path, test.body)
				}
			}
			for _, args := range [][]string{
				{"alert-" + verb, "42"},
				{"alert-" + verb, emptyUUIDValue},
				{"alert-" + verb, linkedAlertGUID, "extra"},
				{"alert-" + verb, linkedAlertGUID, "--reason-code", "done"},
			} {
				if requests, err := runRegisteredDomainCommand(t, "iot", args...); err == nil || len(requests) != 0 {
					t.Errorf("%v: requests = %d, error = %v; want a local rejection", args, len(requests), err)
				}
			}
		})
	}
}

func TestIoTAlertResolveSurfacesPendingRecovery(t *testing.T) {
	requests, _, err := runRegisteredDomainCommandWith(t, "iot", func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusConflict)
		_, _ = response.Write([]byte(`{"code":"iot_recovery_pending","message":"The sensor has not recovered."}`))
	}, "alert-resolve", linkedAlertGUID)
	if len(requests) != 1 || err == nil || !strings.Contains(err.Error(), "409") || !strings.Contains(err.Error(), "The sensor has not recovered.") {
		t.Fatalf("requests = %d, error = %v; want one request and the server's 409 reason", len(requests), err)
	}
}

func TestIoTAlertByWorkorderAcceptsNoContent(t *testing.T) {
	requests, _, err := runRegisteredDomainCommandWith(t, "iot", func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusNoContent)
	}, "alert-by-workorder", linkedWorkorderGUID)
	if err != nil || len(requests) != 1 || requests[0].method != http.MethodGet ||
		requests[0].path != "/api/iot/alerts/by-workorder/"+linkedWorkorderGUID {
		t.Fatalf("requests = %+v, error = %v", requests, err)
	}
}

func TestCompleteReportsTheStoredLinkedAlertState(t *testing.T) {
	completePath := "/api/workorder/by-guid/" + linkedWorkorderGUID + "/complete"
	payload := writeRegistryJSONFixture(t, `{"resolveLinkedAlert": true}`)
	for _, test := range []struct {
		name   string
		flags  []string
		status int
		alert  string
		stderr string
	}{
		{"resolved", []string{"--resolve-linked-alert"}, 200, `{"alertGuid":"` + linkedAlertGUID + `","resolvedAt":"2026-12-31T08:00:00Z"}`, "is resolved"},
		{"still open", []string{"--resolve-linked-alert"}, 200, `{"alertGuid":"` + linkedAlertGUID + `","resolvedAt":null}`, "is still open"},
		{"from json", []string{"--from-json", payload}, 200, `{"alertGuid":"` + linkedAlertGUID + `"}`, "is still open"},
		{"no link", []string{"--resolve-linked-alert"}, 204, "", "no linked IoT alert"},
		{"unreadable", []string{"--resolve-linked-alert"}, 403, `{}`, "could not be checked"},
		{"unexpected body", []string{"--resolve-linked-alert"}, 200, `{}`, "could not be checked"},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests, stderr, err := runRegisteredDomainCommandWith(t, "workorder", func(response http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodPost {
					_, _ = response.Write([]byte(`{}`))
					return
				}
				response.WriteHeader(test.status)
				_, _ = response.Write([]byte(test.alert))
			}, append([]string{"complete", linkedWorkorderGUID}, test.flags...)...)
			if err != nil {
				t.Fatalf("a completed workorder must not fail on the alert check: %v", err)
			}
			if len(requests) != 2 || requests[0].path != completePath ||
				!reflect.DeepEqual(requests[0].body, map[string]any{"resolveLinkedAlert": true}) ||
				requests[1].path != "/api/iot/alerts/by-workorder/"+linkedWorkorderGUID {
				t.Fatalf("requests = %+v, want the opted-in completion then an alert read", requests)
			}
			if !strings.Contains(stderr, test.stderr) {
				t.Errorf("stderr = %q, want %q", stderr, test.stderr)
			}
		})
	}
}

func TestCompleteLeavesTheLinkedAlertAloneByDefault(t *testing.T) {
	for _, flags := range [][]string{nil, {"--resolve-linked-alert=false"}} {
		requests, stderr, err := runRegisteredDomainCommandWith(t, "workorder", func(response http.ResponseWriter, _ *http.Request) {
			_, _ = response.Write([]byte(`{}`))
		}, append([]string{"complete", linkedWorkorderGUID}, flags...)...)
		if err != nil || len(requests) != 1 || stderr != "" || requests[0].body["resolveLinkedAlert"] == true {
			t.Errorf("%v: requests = %+v, stderr = %q, error = %v; want only the completion", flags, requests, stderr, err)
		}
	}
}
