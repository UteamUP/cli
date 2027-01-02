package registry

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	itScanTestGUID = "7d0f1b52-3c64-4a8e-9b1f-2a6c5d4e3f21"
	itScanTestHost = "0b9e6a37-58d1-4c2f-8e70-91f3a2b4c5d6"
)

func itScanTestFile(t *testing.T, content any) string {
	t.Helper()
	data, ok := content.(string)
	if !ok {
		encoded, err := json.Marshal(content)
		if err != nil {
			t.Fatal(err)
		}
		data = string(encoded)
	}
	path := filepath.Join(t.TempDir(), "scan.json")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func itScanBase64(size int) string {
	return base64.StdEncoding.EncodeToString(make([]byte, size))
}

func itScanSealedFile() map[string]any {
	return map[string]any{
		"keyGuid": itScanTestGUID, "wrappedKey": itScanBase64(384), "nonce": itScanBase64(12),
		"ciphertext": itScanBase64(64), "tag": itScanBase64(16),
	}
}

func itScanChoice(name string, selected any) map[string]any {
	return map[string]any{"hostGuid": itScanTestHost, "serviceName": name, "selected": selected}
}

func TestITScanCommandsSendTheContractRequests(t *testing.T) {
	sealed := itScanSealedFile()
	choices := map[string]any{"selections": []any{itScanChoice("MSSQL$PROD", true), itScanChoice("Spooler", false)}}
	question := []string{"scan", "explain", itScanTestGUID, "--host-guid", itScanTestHost, "--service-name", "acme-sync"}
	cases := []struct {
		name, method, path, query string
		args                      []string
		body                      map[string]any
	}{
		{"key", http.MethodPost, "key", "", []string{"scan", "key"}, nil},
		{"upload", http.MethodPost, "upload", "", []string{"scan", "upload", "--file", itScanTestFile(t, sealed)}, sealed},
		{"upload network", http.MethodPost, "upload", "confirmNetworkAuthorization=true", []string{"scan", "upload", "--file", itScanTestFile(t, sealed), "--confirm-network-authorization"}, sealed},
		{"cloud", http.MethodPost, "cloud", "", []string{"scan", "cloud"}, nil},
		{"show", http.MethodGet, itScanTestGUID, "", []string{"scan", "show", itScanTestGUID}, nil},
		{"show changes", http.MethodGet, itScanTestGUID, "changesOnly=true", []string{"scan", "show", itScanTestGUID, "--changes-only"}, nil},
		{"choose", http.MethodPost, itScanTestGUID + "/choose", "", []string{"scan", "choose", itScanTestGUID, "--file", itScanTestFile(t, choices)}, choices},
		{"import", http.MethodPost, itScanTestGUID + "/import", "", []string{"scan", "import", itScanTestGUID}, nil},
		{"explain price", http.MethodPost, itScanTestGUID + "/explain", "", question,
			map[string]any{"hostGuid": itScanTestHost, "serviceName": "acme-sync", "approvedCredits": nil}},
		{"explain confirmed", http.MethodPost, itScanTestGUID + "/explain", "", append(question[:len(question):len(question)], "--approved-credits", "3"),
			map[string]any{"hostGuid": itScanTestHost, "serviceName": "acme-sync", "approvedCredits": float64(3)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			if request.method != tc.method || request.path != "/api/itmanagement/scans/"+tc.path || request.query.Encode() != tc.query {
				t.Errorf("request = %s %s ?%s", request.method, request.path, request.query.Encode())
			}
			if !reflect.DeepEqual(request.body, tc.body) {
				t.Errorf("body = %#v, want %#v", request.body, tc.body)
			}
		})
	}
}

func TestITScanUploadRefusesAnythingButASealedFile(t *testing.T) {
	with := func(field string, value any) map[string]any {
		file := itScanSealedFile()
		file[field] = value
		return file
	}
	missing := itScanSealedFile()
	delete(missing, "tag")
	cases := map[string]any{
		"unsealed inventory": map[string]any{"sourceType": "File", "hosts": []any{map[string]any{"hostname": "secret-host"}}},
		"extra field":        with("password", "secret-host"),
		"missing tag":        missing,
		"empty key GUID":     with("keyGuid", emptyUUIDValue),
		"short wrapped key":  with("wrappedKey", itScanBase64(256)),
		"wrong nonce":        with("nonce", itScanBase64(16)),
		"short tag":          with("tag", itScanBase64(12)),
		"empty ciphertext":   with("ciphertext", ""),
		"large ciphertext":   with("ciphertext", itScanBase64(itScanMaxCiphertextBytes+1)),
		"url-safe base64":    with("ciphertext", "secret-host__"),
		"line breaks":        with("ciphertext", "AAAA\nAAAA"),
		"number":             with("ciphertext", 12),
		"duplicate field":    `{"keyGuid":"` + itScanTestGUID + `","keyGuid":"` + itScanTestGUID + `"}`,
		"list":               `[]`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", "scan", "upload", "--file", itScanTestFile(t, content))
			if err == nil || request != nil {
				t.Fatalf("error = %v, sent = %v", err, request != nil)
			}
			if strings.Contains(err.Error(), "secret-host") {
				t.Errorf("error repeats file content: %v", err)
			}
		})
	}
}

func TestITScanUploadAcceptsTheLargestFile(t *testing.T) {
	file := itScanSealedFile()
	file["ciphertext"] = itScanBase64(itScanMaxCiphertextBytes)
	request, err := runCodingCommand(t, "itmanagement", "scan", "upload", "--file", itScanTestFile(t, file))
	if err != nil || request == nil {
		t.Fatalf("error = %v, sent = %v", err, request != nil)
	}
}

func TestITScanChooseRefusesUnclearChoices(t *testing.T) {
	cases := map[string]any{
		"no selections":   map[string]any{},
		"empty list":      map[string]any{"selections": []any{}},
		"extra root":      map[string]any{"selections": []any{itScanChoice("DNS", true)}, "force": true},
		"scan GUID":       map[string]any{"selections": []any{itScanChoice("DNS", true)}, "scanGuid": itScanTestHost},
		"text selected":   map[string]any{"selections": []any{itScanChoice("DNS", "yes")}},
		"blank service":   map[string]any{"selections": []any{itScanChoice(" ", true)}},
		"bad host":        map[string]any{"selections": []any{map[string]any{"hostGuid": "dc01", "serviceName": "DNS", "selected": true}}},
		"extra field":     map[string]any{"selections": []any{map[string]any{"hostGuid": itScanTestHost, "serviceName": "DNS", "selected": true, "command": "x"}}},
		"not an object":   map[string]any{"selections": []any{"DNS"}},
		"same twice":      map[string]any{"selections": []any{itScanChoice("DNS", true), itScanChoice("dns", false)}},
		"too long a name": map[string]any{"selections": []any{itScanChoice(strings.Repeat("a", 201), true)}},
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", "scan", "choose", itScanTestGUID, "--file", itScanTestFile(t, content))
			if err == nil || request != nil {
				t.Fatalf("error = %v, sent = %v", err, request != nil)
			}
		})
	}
}

func TestITScanCommandsRejectInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"scan", "key", "extra"},
		{"scan", "cloud", "10.0.0.0/8"},
		{"scan", "upload"},
		{"scan", "upload", "--file", itScanTestFile(t, itScanSealedFile()), "--confirm-network-authorization=false"},
		{"scan", "upload", "--file", filepath.Join(t.TempDir(), "missing.json")},
		{"scan", "show"},
		{"scan", "show", "not-a-guid"},
		{"scan", "show", emptyUUIDValue},
		{"scan", "choose", itScanTestGUID},
		{"scan", "import"},
		{"scan", "import", "not-a-guid"},
		{"scan", "import", itScanTestGUID, "extra"},
		{"scan", "explain", itScanTestGUID, "--service-name", "x"},
		{"scan", "explain", itScanTestGUID, "--host-guid", itScanTestHost},
		{"scan", "explain", itScanTestGUID, "--host-guid", itScanTestHost, "--service-name", " "},
		{"scan", "explain", itScanTestGUID, "--host-guid", itScanTestHost, "--service-name", "x", "--approved-credits", "-1"},
		{"scan", "explain", itScanTestGUID, "--host-guid", itScanTestHost, "--service-name", "x", "--approved-credits", "1.5"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "itmanagement", args...)
		if err == nil || request != nil {
			t.Errorf("%v: error = %v, sent = %v", args, err, request != nil)
		}
	}
}

func TestITScanUploadKeepsTheFileOutOfDiagnostics(t *testing.T) {
	for _, action := range itScanActions() {
		if action.Name != "upload" {
			continue
		}
		redacted, _ := redactSensitiveActionValues(action, itScanSealedFile(), nil)
		for _, field := range []string{"wrappedKey", "nonce", "ciphertext", "tag"} {
			if redacted[field] != "[REDACTED]" {
				t.Errorf("%s is logged", field)
			}
		}
		return
	}
	t.Fatal("upload action is missing")
}
