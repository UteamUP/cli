package registry

import (
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testWarrantyGUID = "11111111-1111-4111-8111-111111111111"

type warrantyRequest struct {
	method, path, query, contentType string
	form                             map[string][]string
}

// runWarrantyCommand runs one warranty command and returns the single request it sent, or nil.
func runWarrantyCommand(t *testing.T, args ...string) (*warrantyRequest, error) {
	t.Helper()
	var got *warrantyRequest
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		if got != nil {
			t.Errorf("more than one request: %s %s", r.Method, r.URL)
		}
		mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		got = &warrantyRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, contentType: mediaType}
		if mediaType == "multipart/form-data" {
			got.form = map[string][]string{}
			reader := multipart.NewReader(r.Body, params["boundary"])
			for {
				part, err := reader.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Errorf("read form: %v", err)
					break
				}
				value, _ := io.ReadAll(part)
				got.form[part.FormName()] = append(got.form[part.FormName()], string(value))
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	format := "json"
	command := buildDomainCommand(findDomain("warranty"), factory, logger, &format, &ExportConfig{})
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(args)
	err := command.Execute()
	return got, err
}

func warrantyJSON(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "warranty.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWarrantyGetAndDeleteUseTheGuidRoutes(t *testing.T) {
	for _, tc := range []struct{ action, method, path string }{
		{"get", http.MethodGet, "/api/warranties/by-guid/" + testWarrantyGUID},
		{"delete", http.MethodPost, "/api/warranties/by-guid/" + testWarrantyGUID + "/archive"},
	} {
		got, err := runWarrantyCommand(t, tc.action, testWarrantyGUID)
		if err != nil || got == nil {
			t.Fatalf("%s: request %v, err %v", tc.action, got, err)
		}
		if got.method != tc.method || got.path != tc.path || got.query != "" {
			t.Errorf("%s = %s %s?%s, want %s %s", tc.action, got.method, got.path, got.query, tc.method, tc.path)
		}
	}
}

func TestWarrantyCreateAndUpdateSendFormFields(t *testing.T) {
	// Recording, omitting and clearing the filing day must stay three different requests.
	for _, deadline := range []struct {
		name, json string
		want       []string
	}{
		{"record", `,"claimDeadline":"2027-05-04"`, []string{"2027-05-04"}},
		{"omit", ``, nil},
		{"clear", `,"claimDeadline":null`, []string{""}},
		{"clear in Pascal case", `,"ClaimDeadline":null`, []string{""}},
	} {
		for _, tc := range []struct {
			method, path string
			args         []string
		}{
			{http.MethodPost, "/api/warranties", []string{"create"}},
			{http.MethodPut, "/api/warranties/by-guid/" + testWarrantyGUID, []string{"update", testWarrantyGUID}},
		} {
			t.Run(tc.args[0]+" "+deadline.name, func(t *testing.T) {
				file := warrantyJSON(t, `{"title":"Pump","coverageValue":1500,"notes":null,"assetGuids":["a","b"]`+deadline.json+`}`)
				got, err := runWarrantyCommand(t, append(tc.args, "--from-json", file)...)
				if err != nil || got == nil {
					t.Fatalf("request %v, err %v", got, err)
				}
				if got.method != tc.method || got.path != tc.path || got.contentType != "multipart/form-data" {
					t.Errorf("got %s %s as %s, want %s %s as form data", got.method, got.path, got.contentType, tc.method, tc.path)
				}
				// Other null fields are still left out.
				want := map[string][]string{"Title": {"Pump"}, "CoverageValue": {"1500"}, "AssetGuids": {"a", "b"}}
				if deadline.want != nil {
					want["ClaimDeadline"] = deadline.want
				}
				if !reflect.DeepEqual(got.form, want) {
					t.Errorf("form = %v, want %v", got.form, want)
				}
			})
		}
	}
}

func TestWarrantyRecordCommandsRefuseBadGuidsBeforeSending(t *testing.T) {
	for _, action := range []string{"get", "update", "delete"} {
		for _, guid := range []string{"42", emptyUUIDValue} {
			if got, err := runWarrantyCommand(t, action, guid); err == nil || got != nil {
				t.Errorf("%s %s must be refused before sending; request %v, err %v", action, guid, got, err)
			}
		}
	}
}

func TestWarrantyUpdateHelpExplainsTheDeadline(t *testing.T) {
	description := findDomainAction(t, "warranty", "update").Description
	for _, want := range []string{"YYYY-MM-DD", "omit it to keep", "null to clear"} {
		if !strings.Contains(description, want) {
			t.Errorf("update help is missing %q: %s", want, description)
		}
	}
}
