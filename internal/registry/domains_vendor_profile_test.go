package registry

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestVendorProfileGuidRoutes(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	for _, name := range []string{"get", "get-by-guid"} {
		request, err := runUnitArchiveCommand(t, "vendor", name, guid, "--include-profile")
		if err != nil || request == nil {
			t.Fatalf("%s: %v", name, err)
		}
		if request.Method != http.MethodGet || request.URL.Path != "/api/vendor/"+guid || request.URL.RawQuery != "includeProfile=true" {
			t.Fatalf("%s sent %s %s", name, request.Method, request.URL)
		}
		request, err = runUnitArchiveCommand(t, "vendor", name, "17")
		if err == nil || request != nil {
			t.Fatalf("%s accepted an internal integer ID", name)
		}
	}
}

func TestVendorProfileWritesKeepJSONUntilALogoIsAdded(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	dir := t.TempDir()
	data := filepath.Join(dir, "record.json")
	logo := filepath.Join(dir, "mark.png")
	const model = `{"name":"Local fixture","contactGuids":[],"documentGuids":["22222222-2222-4222-8222-222222222222"],
		"contactDirectory":{"additionalEmails":["billing@example.test"],
		"locations":[{"city":"Akureyri","emails":["a@example.test","b@example.test"]},
		{"name":"West","websites":["https://example.test/west"]}]}}`
	if err := os.WriteFile(data, []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logo, []byte("mock image content"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"create", "update"} {
		args := []string{action}
		method, path := http.MethodPost, "/api/vendor"
		if action == "update" {
			method, path = http.MethodPut, path+"/"+guid
			args = append(args, guid)
		}
		args = append(args, "--from-json", data, "--include-profile")
		request, err := runUnitArchiveCommand(t, "vendor", args...)
		if err != nil || request == nil {
			t.Fatalf("%s: %v", action, err)
		}
		if request.Method != method || request.URL.Path != path || request.URL.RawQuery != "includeProfile=true" {
			t.Fatalf("%s sent %s %s", action, request.Method, request.URL)
		}
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if _, ok := payload["contactDirectory"].(map[string]any); !ok || payload["vendorGuid"] != nil || payload["includeProfile"] != nil {
			t.Fatalf("%s did not keep the nested JSON contract", action)
		}

		request, err = runUnitArchiveCommand(t, "vendor", append(args, "--logo", logo)...)
		if err != nil || request == nil {
			t.Fatalf("%s with logo: %v", action, err)
		}
		if request.Method != method || request.URL.Path != path || request.URL.RawQuery != "includeProfile=true" {
			t.Fatalf("%s sent %s %s", action, request.Method, request.URL)
		}
		if err := request.ParseMultipartForm(1024 * 1024); err != nil {
			t.Fatal(err)
		}
		form := request.MultipartForm
		if len(form.File["logoFile"]) != 1 || form.File["logoFile"][0].Header.Get("Content-Type") != "image/png" ||
			request.FormValue("Name") != "Local fixture" || request.FormValue("ClearContactLinks") != "true" ||
			request.FormValue("DocumentGuids") != "22222222-2222-4222-8222-222222222222" ||
			request.FormValue("ContactDirectory.additionalEmails") != "billing@example.test" ||
			len(form.Value["ContactDirectory.locations[0].emails"]) != 2 ||
			request.FormValue("ContactDirectory.locations[1].websites") != "https://example.test/west" {
			t.Fatalf("%s multipart profile did not preserve fields", action)
		}
	}
}

func TestVendorLogoFieldsRejectAmbiguousAndMalformedRequests(t *testing.T) {
	for _, value := range []map[string]any{
		{"clearLogo": true}, {"logoFile": "other.png"},
		{"contactDirectory": []any{}},
		{"contactDirectory": map[string]any{"locations": []any{nil}}},
		{"contactDirectory": map[string]any{"locations": []any{map[string]any{"emails": []any{"a@example.test"}}}}},
		{"contactDirectory": map[string]any{"additionalEmails": []any{nil}}},
		{"contactDirectory": map[string]any{}, "clearContactDirectory": true},
		{"contactDirectory.locations[0].city": "unbound"},
	} {
		if _, err := vendorLogoFields(value); err == nil {
			t.Fatal("expected invalid logo request to be rejected")
		}
	}
	fields, err := vendorLogoFields(map[string]any{"contactDirectory": map[string]any{"locations": []any{}}})
	if err != nil || fields["clearContactDirectory"] != true {
		t.Fatalf("lost explicit clear: %v", err)
	}
	fields, err = vendorLogoFields(map[string]any{})
	if err != nil || len(fields) != 0 {
		t.Fatalf("omitted directory changed existing values: %v", err)
	}
}
