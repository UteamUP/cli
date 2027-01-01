package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

const (
	oilGUID    = "11111111-1111-4111-8111-111111111111"
	noteGUID   = "22222222-2222-4222-8222-222222222222"
	twinA      = "33333333-3333-4333-8333-333333333333"
	twinB      = "44444444-4444-4444-8444-444444444444"
	secretGUID = "55555555-5555-4555-8555-555555555555"
	formGUID   = "66666666-6666-4666-8666-666666666666"
	draftGUID  = "77777777-7777-4777-8777-777777777777"
	revision   = "88888888-8888-4888-8888-888888888888"
	retryGUID  = "99999999-9999-4999-8999-999999999999"
	recordGUID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
)

const testDefinitions = `[
 {"guid":"` + oilGUID + `","name":"Oil level","key":"oil_level","targetEntity":"WorkOrder","fieldType":"float","isRequired":true},
 {"guid":"` + noteGUID + `","name":"Athugasemd","key":"note","targetEntity":"WorkOrder","fieldType":"string"},
 {"guid":"` + twinA + `","name":"Twin","key":"twin_a","targetEntity":"WorkOrder","fieldType":"integer"},
 {"guid":"` + twinB + `","name":"Twin","key":"twin_b","targetEntity":"WorkOrder","fieldType":"dateTime"},
 {"guid":"` + secretGUID + `","name":"Secret","key":"secret","targetEntity":"WorkOrder","fieldType":"string","isHidden":true,"defaultValue":"hidden-default"}]`

const testValues = `[
 {"guid":"` + retryGUID + `","customFieldDefinitionGuid":"` + oilGUID + `","fieldName":"Oil level","fieldKey":"oil_level","fieldType":"float","targetEntity":"WorkOrder","targetEntityGuid":"` + recordGUID + `","value":"3.5"},
 {"guid":"` + retryGUID + `","customFieldDefinitionGuid":"` + noteGUID + `","fieldName":"Athugasemd","fieldKey":"note","fieldType":"string","targetEntity":"WorkOrder","targetEntityGuid":"` + recordGUID + `","value":"a\u001b[31mred\nline"},
 {"guid":"` + retryGUID + `","customFieldDefinitionGuid":"` + secretGUID + `","fieldName":"Secret","fieldKey":"secret","fieldType":"string","targetEntity":"WorkOrder","targetEntityGuid":"` + recordGUID + `","value":"hidden-value"}]`

const testForms = `[
 {"guid":"` + formGUID + `","name":"Pump check","targetEntity":"WorkOrder","isDraft":false,"revision":"` + revision + `","fields":[{"customFieldDefinitionGuid":"` + oilGUID + `","isRequired":true},{"customFieldDefinitionGuid":"` + noteGUID + `","isRequired":false}]},
 {"guid":"` + draftGUID + `","name":"New form","targetEntity":"WorkOrder","isDraft":true,"revision":"` + revision + `","fields":[{"customFieldDefinitionGuid":"` + secretGUID + `","isRequired":false}]}]`

type fieldCall struct {
	method, path, query string
	body                map[string]any
}

type fieldServer struct {
	calls []fieldCall
	fail  map[string]int // "METHOD path" to status
}

func (s *fieldServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	call := fieldCall{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery}
	if data, _ := io.ReadAll(r.Body); len(data) > 0 {
		_ = json.Unmarshal(data, &call.body)
	}
	s.calls = append(s.calls, call)
	if status := s.fail[r.Method+" "+r.URL.Path]; status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"code":"definition.changed"}`))
		return
	}
	reply := `{}`
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/customfielddefinitions/entity/"):
		reply = testDefinitions
	case strings.Contains(r.URL.Path, "/values/"), strings.Contains(r.URL.Path, "definitions/search/"):
		reply = testValues
	case strings.HasSuffix(r.URL.Path, "/archive"):
		w.WriteHeader(http.StatusNoContent)
		return
	case r.Method == "POST" && r.URL.Path == "/api/customfielddefinitions":
		reply = `{"guid":"` + noteGUID + `","name":"New","key":"new","targetEntity":"Asset","fieldType":"integer"}`
	case r.URL.Path == "/api/formdefinitions/submissions":
		data, _ := json.Marshal(call.body)
		reply = string(data)
	case strings.HasPrefix(r.URL.Path, "/api/formdefinitions/submissions/"):
		reply = `[{"submissionGuid":"` + retryGUID + `","formName":"Pump check","values":[{"customFieldDefinitionGuid":"` + oilGUID + `","value":"3.5"},{"customFieldDefinitionGuid":"` + secretGUID + `","value":"hidden-value"}]}]`
	case r.Method == "POST" && r.URL.Path == "/api/formdefinitions":
		call.body["guid"], call.body["isDraft"] = draftGUID, true
		data, _ := json.Marshal(call.body)
		reply = string(data)
	case r.URL.Path == "/api/formdefinitions":
		reply = testForms
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(reply))
}

// runFields executes a command against the fake server and returns everything it printed.
func runFields(t *testing.T, server *fieldServer, format string, args ...string) (string, error) {
	t.Helper()
	factory := newJournalImagesTestClient(t, server.ServeHTTP)
	root := &cobra.Command{Use: "ut", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(newFieldCommand(factory, &format), newFormCommand(factory, &format))
	api := func() (*client.APIClient, error) { return factory() }
	for _, domain := range registry.DefaultRegistry.BuildCommands(api, logging.New(logging.LevelError), &format, &registry.ExportConfig{}) {
		if domain.Name() == "workorder" {
			root.AddCommand(domain)
		}
	}
	stdout := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	runErr := root.Execute()
	os.Stdout = stdout
	_ = write.Close()
	printed, _ := io.ReadAll(read)
	return out.String() + string(printed), runErr
}

func (s *fieldServer) paths() string {
	var result []string
	for _, call := range s.calls {
		result = append(result, call.method+" "+strings.TrimPrefix(call.path, "/api/"))
	}
	return strings.Join(result, "\n")
}

const readDefinitions = "GET customfielddefinitions/entity/WorkOrder"

func wantCalls(t *testing.T, s *fieldServer, want ...string) {
	t.Helper()
	if got := s.paths(); got != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func TestFieldWriteSendsOnlyNamedFields(t *testing.T) {
	s := &fieldServer{}
	out, err := runFields(t, s, "table", "field", "write", "workorder", recordGUID, "--field", "oil LEVEL= 3.5", "--field", "note=a, b=c", "--clear-field", twinA)
	if err != nil {
		t.Fatal(err)
	}
	wantCalls(t, s, readDefinitions, "PUT customfielddefinitions/values/WorkOrder/"+recordGUID)
	if s.calls[0].query != "forExport=true&includeArchived=false" {
		t.Fatalf("query = %s", s.calls[0].query)
	}
	got, _ := json.Marshal(s.calls[1].body)
	want := `{"values":[{"customFieldDefinitionGuid":"` + oilGUID + `","value":"3.5"},{"customFieldDefinitionGuid":"` + noteGUID + `","value":"a, b=c"},{"customFieldDefinitionGuid":"` + twinA + `","value":null}]}`
	if string(got) != want {
		t.Fatalf("body = %s", got)
	}
	if strings.Contains(out, "hidden-value") || strings.Contains(out, "\x1b") {
		t.Fatalf("unsafe output: %q", out)
	}
}

func TestFieldWriteRefusesBadInputBeforeWriting(t *testing.T) {
	cases := map[string][]string{
		"matches several":             {"--field", "Twin=1"},
		"no available":                {"--field", "Secret=x"},
		"a number with a decimal":     {"--field", "Oil level=3,5"},
		"a whole number":              {"--field", "twin_a=1.5"},
		"an ISO date":                 {"--field", "twin_b=31.01.2027"},
		"more than once":              {"--field", "note=a", "--field", noteGUID + "=b"},
		"required and cannot":         {"--clear-field", "Oil level"},
		`use "Name=value"`:            {"--field", "note"},
		"use --clear-field":           {"--field", "note="},
		"at least one --field":        {},
		"text of at most 4000":        {"--field", "note=" + strings.Repeat("x", 4001)},
		"at most 100 custom fields":   strings.Fields(strings.Repeat("--field note=a ", 101)),
		"--clear-field cannot be emp": {"--clear-field", " "},
	}
	for want, flags := range cases {
		t.Run(want, func(t *testing.T) {
			s := &fieldServer{}
			_, err := runFields(t, s, "table", append([]string{"field", "write", "WorkOrder", recordGUID}, flags...)...)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v", err)
			}
			if strings.Contains(s.paths(), "PUT") {
				t.Fatal("wrote despite invalid input")
			}
		})
	}
}

func TestFieldReadAndSearchLeaveOutHiddenValues(t *testing.T) {
	for _, format := range []string{"table", "json", "yaml"} {
		for _, args := range [][]string{{"field", "read", "WorkOrder", recordGUID}, {"field", "search", "WorkOrder", "--field", "note", "--search", "a&b", "--limit", "5"}} {
			s := &fieldServer{}
			out, err := runFields(t, s, format, args...)
			if err != nil || !strings.Contains(out, "3.5") || strings.Contains(out, "hidden-value") || strings.Contains(out, "\x1b") {
				t.Fatalf("%s %v: %v\n%s", format, args, err, out)
			}
			if last := s.calls[len(s.calls)-1].path; !strings.Contains(last, "/entity/") {
				t.Fatalf("visibility was not checked after reading: %s", last)
			}
			if args[1] == "search" && s.calls[1].query != "fieldGuid="+noteGUID+"&limit=5&offset=0&search=a%26b" {
				t.Fatalf("query = %s", s.calls[1].query)
			}
		}
	}
}

func TestFieldListShowsHiddenDefinitionsOnlyOnRequest(t *testing.T) {
	out, err := runFields(t, &fieldServer{}, "table", "field", "list", "WorkOrder")
	if err != nil || !strings.Contains(out, "Oil level") || strings.Contains(out, "Secret") {
		t.Fatalf("%v\n%s", err, out)
	}
	s := &fieldServer{}
	out, err = runFields(t, s, "json", "field", "list", "WorkOrder", "--include-hidden")
	if err != nil || !strings.Contains(out, "Secret") || strings.Contains(out, "hidden-default") || strings.Contains(s.calls[0].query, "forExport") {
		t.Fatalf("%v %s\n%s", err, s.calls[0].query, out)
	}
}

func TestFieldCreateAndArchive(t *testing.T) {
	s := &fieldServer{}
	if _, err := runFields(t, s, "table", "field", "create", "asset", "New", "--type", "INTEGER", "--required", "--default", "7"); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(s.calls[0].body)
	if string(got) != `{"defaultValue":"7","fieldType":"integer","isHidden":false,"isRequired":true,"name":"New","sortOrder":0,"targetEntity":"Asset"}` {
		t.Fatalf("body = %s", got)
	}

	s = &fieldServer{}
	if _, err := runFields(t, s, "table", "field", "archive", "WorkOrder", "Secret"); err == nil || len(s.calls) != 0 {
		t.Fatalf("archived without confirmation: %v %v", err, s.calls)
	}
	out, err := runFields(t, s, "json", "field", "archive", "WorkOrder", "Secret", "--confirm")
	if err != nil || !strings.Contains(out, `"isArchived": true`) || strings.Contains(out, "hidden-default") {
		t.Fatalf("%v\n%s", err, out)
	}
	wantCalls(t, s, readDefinitions, "POST customfielddefinitions/"+secretGUID+"/archive")
}

func TestFieldCommandsRejectBadArgumentsWithoutARequest(t *testing.T) {
	for _, args := range [][]string{
		{"field", "list", "Vendor"}, {"field", "list", "../users"}, {"field", "read", "WorkOrder", "123"},
		{"field", "read", "WorkOrder", "00000000-0000-0000-0000-000000000000"}, {"field", "create", "Asset", "X", "--type", "blob"},
		{"field", "create", "Asset", "X", "--type", "integer", "--default", "x"}, {"field", "search", "Asset", "--limit", "201"},
		{"form", "list", "--target", "Asset"}, {"form", "submissions", "Part", recordGUID}, {"form", "submit", "Pump check", recordGUID},
	} {
		s := &fieldServer{}
		if _, err := runFields(t, s, "table", args...); err == nil || len(s.calls) != 0 {
			t.Errorf("%v: err=%v calls=%v", args, err, s.calls)
		}
	}
	if _, err := runFields(t, &fieldServer{}, "csv", "field", "list", "Asset"); err == nil {
		t.Error("accepted an unsupported format")
	}
}

func TestWorkorderUpdateSavesCustomFieldsFirst(t *testing.T) {
	put := "PUT customfielddefinitions/values/WorkOrder/" + recordGUID
	update := "PUT workorder/by-guid/" + recordGUID

	s := &fieldServer{}
	if _, err := runFields(t, s, "json", "workorder", "update", recordGUID, "--status", "4", "--field", "Oil level=3.5"); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, s, readDefinitions, put, update)
	if got, _ := json.Marshal(s.calls[2].body); string(got) != `{"status":"4"}` {
		t.Fatalf("update body = %s", got)
	}

	s = &fieldServer{}
	if out, err := runFields(t, s, "json", "workorder", "update", recordGUID, "--field", "Oil level=3.5"); err != nil || strings.Contains(out, "hidden-value") {
		t.Fatalf("%v\n%s", err, out)
	}
	wantCalls(t, s, readDefinitions, put)

	s = &fieldServer{}
	if _, err := runFields(t, s, "json", "workorder", "update", recordGUID, "--status", "4"); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, s, update)

	s = &fieldServer{}
	if _, err := runFields(t, s, "json", "workorder", "update", recordGUID, "--status", "4", "--field", "Twin=1"); err == nil {
		t.Fatal("accepted an ambiguous name")
	}
	wantCalls(t, s, readDefinitions)

	s = &fieldServer{fail: map[string]int{"PUT /api/workorder/by-guid/" + recordGUID: 400}}
	if _, err := runFields(t, s, "json", "workorder", "update", recordGUID, "--status", "9", "--field", "Oil level=3.5"); err == nil || !strings.Contains(err.Error(), "custom fields were saved, but") {
		t.Fatalf("error = %v", err)
	}
}

func TestFormListReadsDefinitionsOnce(t *testing.T) {
	s := &fieldServer{}
	out, err := runFields(t, s, "table", "form", "list", "--target", "workorder")
	if err != nil || !strings.Contains(out, "Oil level*, Athugasemd") || !strings.Contains(out, "(unavailable field)") || strings.Contains(out, "Secret") {
		t.Fatalf("%v\n%s", err, out)
	}
	wantCalls(t, s, "GET formdefinitions", readDefinitions)
	if s.calls[0].query != "targetEntity=WorkOrder" {
		t.Fatalf("query = %s", s.calls[0].query)
	}
}

func TestFormDraftNeverApproves(t *testing.T) {
	s := &fieldServer{}
	out, err := runFields(t, s, "table", "form", "draft", "WorkOrder", "Pump", "--field", "note", "--field", "twin_a", "--require", "twin_a")
	if err != nil || !strings.Contains(out, "A person must approve it") {
		t.Fatalf("%v\n%s", err, out)
	}
	wantCalls(t, s, readDefinitions, "POST formdefinitions")
	got, _ := json.Marshal(s.calls[1].body["fields"])
	if string(got) != `[{"customFieldDefinitionGuid":"`+noteGUID+`","isRequired":false},{"customFieldDefinitionGuid":"`+twinA+`","isRequired":true}]` {
		t.Fatalf("fields = %s", got)
	}
	if _, err := runFields(t, &fieldServer{}, "table", "form", "draft", "WorkOrder", "Pump", "--field", "note", "--require", "twin_a"); err == nil {
		t.Fatal("accepted a required field that is not on the form")
	}
	var format string
	for _, sub := range newFormCommand(nil, &format).Commands() {
		if strings.Contains(sub.Name(), "approve") {
			t.Fatal("the CLI must not approve forms")
		}
	}
}

func TestFormSubmit(t *testing.T) {
	s := &fieldServer{}
	out, err := runFields(t, s, "table", "form", "submit", "pump CHECK", recordGUID, "--field", "Oil level=3.5", "--submission-guid", retryGUID)
	if err != nil || !strings.Contains(out, "--submission-guid "+retryGUID+" --form-revision "+revision) || !strings.Contains(out, "Oil level: 3.5") {
		t.Fatalf("%v\n%s", err, out)
	}
	wantCalls(t, s, "GET formdefinitions", readDefinitions, "POST formdefinitions/submissions")
	got, _ := json.Marshal(s.calls[2].body)
	want := `{"formDefinitionGuid":"` + formGUID + `","formRevision":"` + revision + `","submissionGuid":"` + retryGUID + `","targetEntity":"WorkOrder","targetEntityGuid":"` + recordGUID + `","values":[{"customFieldDefinitionGuid":"` + oilGUID + `","value":"3.5"}]}`
	if string(got) != want {
		t.Fatalf("body = %s", got)
	}

	for want, args := range map[string][]string{
		"is a draft":             {"New form", "--field", "note=a"},
		"no active form":         {"Nope", "--field", "note=a"},
		"needs a value for: Oil": {"Pump check", "--field", "note=a"},
		"is not on this form":    {"Pump check", "--field", "Oil level=1", "--field", "twin_a=1"},
	} {
		s := &fieldServer{}
		_, err := runFields(t, s, "table", append([]string{"form", "submit", args[0], recordGUID}, args[1:]...)...)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(s.paths(), "POST") {
			t.Errorf("want %q, got %v\n%s", want, err, s.paths())
		}
	}

	s = &fieldServer{fail: map[string]int{"POST /api/formdefinitions/submissions": 409}}
	_, err = runFields(t, s, "table", "form", "submit", formGUID, recordGUID, "--field", "Oil level=3.5", "--submission-guid", retryGUID)
	if err == nil || !strings.Contains(err.Error(), "to retry add --submission-guid "+retryGUID) || !strings.Contains(err.Error(), "changed since it was read") {
		t.Fatalf("error = %v", err)
	}
}

func TestFormSubmissionsLeaveOutHiddenValues(t *testing.T) {
	out, err := runFields(t, &fieldServer{}, "json", "form", "submissions", "WorkOrder", recordGUID)
	if err != nil || !strings.Contains(out, "Oil level") || strings.Contains(out, "hidden-value") {
		t.Fatalf("%v\n%s", err, out)
	}
}
