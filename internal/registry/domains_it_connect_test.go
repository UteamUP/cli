package registry

import (
	"reflect"
	"testing"
)

func TestITConnect(t *testing.T) {
	for _, provider := range []string{"azure", "aws", "google", "server"} {
		req, err := runCodingCommand(t, "itmanagement", "connect", provider, "--action", "test", "--interval-minutes", "360", "--scope-guid", codingTestGUID)
		if err != nil || req == nil || req.method != "POST" || req.path != "/api/itmanagement/connect" ||
			!reflect.DeepEqual(req.body, map[string]any{"providers": []any{provider}, "intervalMinutes": float64(360), "action": "test", "scopeGuid": codingTestGUID}) {
			t.Fatalf("%s: %+v %v", provider, req, err)
		}
	}
	req, err := runCodingCommand(t, "itmanagement", "connect", "aws")
	if err != nil || req == nil || !reflect.DeepEqual(req.body, map[string]any{"providers": []any{"aws"}}) {
		t.Fatalf("unsafe default %+v %v", req, err)
	}
	for _, args := range [][]string{{"--secret", "x"}, {"--action", "repair"}, {"--scope-guid", "12"}} {
		req, err := runCodingCommand(t, "itmanagement", append([]string{"connect", "aws"}, args...)...)
		if err == nil || req != nil {
			t.Fatal("invalid argument reached server")
		}
	}
}
