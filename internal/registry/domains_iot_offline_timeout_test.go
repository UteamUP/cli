package registry

import (
	"net/http"
	"testing"
)

func TestIoTOfflineTimeoutSetAndClearUseTheScopeRoute(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	const base = "/api/iot/offline-timeouts"
	for scope, test := range map[string]struct {
		path string
		args []string
	}{
		"tenant":   {base + "/tenant", nil},
		"pipeline": {base + "/pipelines/" + guid, []string{guid}},
		"device":   {base + "/devices/" + guid, []string{guid}},
	} {
		set := "offline-timeout-" + scope + "-set"
		request, err := runIoTAction(t, set, append(append([]string{}, test.args...), "--minutes", "45")...)
		if err != nil {
			t.Fatalf("%s: %v", set, err)
		}
		if request.Method != http.MethodPut || request.URL.Path != test.path {
			t.Fatalf("%s sent %s %s", set, request.Method, request.URL)
		}
		if request, err = runIoTAction(t, set, test.args...); err == nil || request != nil {
			t.Fatalf("%s must require --minutes; err=%v request=%v", set, err, request)
		}

		unset := "offline-timeout-" + scope + "-clear"
		if request, err = runIoTAction(t, unset, test.args...); err != nil {
			t.Fatalf("%s: %v", unset, err)
		}
		if request.Method != http.MethodDelete || request.URL.Path != test.path {
			t.Fatalf("%s sent %s %s", unset, request.Method, request.URL)
		}
	}
}
