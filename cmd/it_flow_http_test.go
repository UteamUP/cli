package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	httpStep = `{"serviceGuid":"` + flowGenID + `","method":"POST","path":"/v1/orders","body":{"n":12345678901234567890},
"values":[{"name":"orderId","path":"data.id","type":"integer","min":1}],"sampleResponse":"{\"data\":{\"id\":7}}"}`
	flowBranch = `{"custom":1,"nodes":[{"id":"t","type":"trigger","label":"Alert","position":{"x":1,"y":2},"data":{}},
{"id":"c","type":"condition","label":"Big","position":{"x":10,"y":20},"extra":"kept","data":{"expression":"1"}},
{"id":"y","type":"action","label":"Yes","data":{"actionType":"notify"}},{"id":"http1","type":"end","label":"No","data":{}}],
"edges":[{"id":"a","source":"t","target":"c"},{"id":"b","source":"c","target":"y","sourceHandle":"true","label":"Yes"},
{"id":"d","source":"c","target":"http1","sourceHandle":"false"}]}`
)

func flowFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestITFlowStepIsReachable(t *testing.T) {
	for _, path := range []string{"services", "values", "test", "add http"} {
		cmd, _, err := rootCmd.Find(append([]string{"it", "flow", "step"}, strings.Fields(path)...))
		if err != nil || cmd.CommandPath() != "uteamup itmanagement flow step "+path || cmd.Short == "" {
			t.Errorf("%s: %v, %v", path, cmd.CommandPath(), err)
		}
	}
}

func TestITFlowStepTestNeverAsksToSendAWrite(t *testing.T) {
	file := flowFile(t, httpStep)
	replies := map[string]flowReply{"POST /http-step/test": {body: `{"success":true,"message":"Read the values from the sample.","sent":false,"status":null,"values":{"orderId":12345678901234567,"secret":"***"},"rows":[{"b":"x"},{"a":1}]}`}}
	out, calls, err := runFlow(t, "table", replies, "step", "test", "--config", file, "--input", "Entity_Title=a=b")
	if err != nil {
		t.Fatal(err)
	}
	body := calls[0].body
	if len(body) != 2 || body["inputs"].(map[string]any)["Entity_Title"] != "a=b" || body["config"].(map[string]any)["method"] != "POST" {
		t.Fatalf("body %v", body)
	}
	mustContain(t, out, "Nothing was sent to the service", "12345678901234567", "***")

	replies["POST /http-step/test"] = flowReply{body: `{"success":false,"message":"Value missing","sent":true,"status":200}`}
	out, _, err = runFlow(t, "table", replies, "step", "test", "--config", file)
	if err == nil || !strings.Contains(err.Error(), "Value missing") {
		t.Fatalf("got %v", err)
	}
	mustContain(t, out, "Sent to the service. HTTP status 200.")
}

func TestITFlowStepRefusesUnusableFilesBeforeSending(t *testing.T) {
	valid := flowFile(t, httpStep)
	for name, content := range map[string]string{
		"key":     strings.Replace(httpStep, `"method"`, `"key":"s3cret-value","method"`, 1),
		"confirm": strings.Replace(httpStep, `"method"`, `"confirmSend":true,"method"`, 1),
		"nested":  strings.Replace(httpStep, `"min":1`, `"token":"s3cret-value"`, 1),
		"type":    strings.Replace(httpStep, `"/v1/orders"`, `{"a":"s3cret-value"}`, 1),
		"service": strings.Replace(httpStep, flowGenID, "12", 1),
		"extra":   httpStep + " {}",
		"list":    "[]",
		"null":    "null",
	} {
		file := flowFile(t, content)
		for _, args := range [][]string{{"step", "test", "--config", file}, {"step", "add", "http", flowID, "--config", file, "--after", "t"}} {
			_, calls, err := runFlow(t, "table", nil, args...)
			if err == nil || len(calls) != 0 {
				t.Errorf("%s: %s was accepted", name, args[1])
			} else if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("%s: the error repeats file content: %v", name, err)
			}
		}
	}
	for _, args := range [][]string{
		{"step", "test", "--config", valid, "--input", "name"},
		{"step", "test", "--config", valid, "--input", "=x"},
		{"step", "test", "--config", valid, "--input", "a=1", "--input", "a=2"},
		{"step", "add", "http", "12", "--config", valid, "--after", "t"},
		{"step", "add", "http", flowID, "--config", valid},
		{"step", "add", "http", flowID, "--config", valid, "--after", "t", "--confirm"},
		{"step", "values", "--file", flowFile(t, "not json")},
		{"step", "values", "--file", flowFile(t, `"`+strings.Repeat("a", maxHTTPSample)+`"`)},
	} {
		if _, calls, err := runFlow(t, "table", nil, args...); err == nil || len(calls) != 0 {
			t.Errorf("%v was accepted", args)
		}
	}
}

func TestITFlowStepListsServicesAndValues(t *testing.T) {
	services := map[string]flowReply{"GET /api-services": {body: `[{"guid":"` + flowGenID + `","name":"ERP\u001b[31m","baseUrl":"https://erp.example.com","hasKey":true,"key":"s3cret-value","isEnabled":true,"allowedRequests":[{"method":"GET","path":"/v1/orders/{id}"}]}]`}}
	for _, format := range []string{"table", "json"} {
		out, _, err := runFlow(t, format, services, "step", "services")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "s3cret") || strings.Contains(out, "\x1b") {
			t.Errorf("%s output shows a key or control characters", format)
		}
		if format == "table" {
			mustContain(t, out, flowGenID, "GET /v1/orders/{id}", "KEY STORED")
		}
	}

	sample := `{"items":[{"id":7}]}`
	out, calls, err := runFlow(t, "table", map[string]flowReply{"POST /http-step/suggest-values": {body: `[{"name":"id","path":"id","type":"integer","hidden":false,"rowsPath":"items"}]`}},
		"step", "values", "--file", flowFile(t, sample))
	if err != nil || calls[0].body["sampleResponse"] != sample {
		t.Fatalf("calls %v, err %v", calls, err)
	}
	mustContain(t, out, "integer", "items")
}

func TestITFlowStepAddHTTPIsReviewedThenSaved(t *testing.T) {
	file := flowFile(t, httpStep)
	replies := map[string]flowReply{
		"GET /by-guid/" + flowID + "/workflow":  {body: flowDraftBody(flowBranch)},
		"POST /by-guid/" + flowID + "/validate": {body: flowValid},
	}
	args := []string{"step", "add", "http", flowID, "--config", file, "--after", "c", "--path", "true", "--label", "Create order"}
	out, reviewed, err := runFlow(t, "table", replies, args...)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "+ node Create order (http2)", "Not saved", "step add http "+flowID, "--path 'true' --confirm --expected-updated-at '"+flowRev+"'")

	replies["PUT /by-guid/"+flowID+"/workflow"] = flowReply{body: `{"updatedAt":"2026-12-31T00:00:00Z"}`}
	confirm := append(args, "--confirm", "--expected-updated-at", flowRev)
	out, calls, err := runFlow(t, "table", replies, confirm...)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "Draft saved, not published")
	last := calls[len(calls)-1]
	graph, _ := last.body["workflowDefinitionJson"].(string)
	if last.body["expectedUpdatedAt"] != flowRev || graph != reviewed[1].body["workflowDefinitionJson"] {
		t.Fatal("the saved graph must be the one that was reviewed")
	}
	mustContain(t, graph, `"custom":1`, `"extra":"kept"`, "12345678901234567890", `"actionType":"httpRequest"`)
	saved, err := parseFlowGraph([]byte(graph))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, edge := range saved.Edges {
		paths = append(paths, edge.Source+">"+edge.Target+":"+edge.SourceHandle+":"+edge.Label)
	}
	if got := strings.Join(paths, " "); got != "t>c:: http2>y:: c>http1:false: c>http2:true:Yes" {
		t.Fatalf("paths %s", got)
	}

	replies["PUT /by-guid/"+flowID+"/workflow"] = flowReply{status: 409, body: `{}`}
	if _, _, err = runFlow(t, "table", replies, confirm...); err != errFlowChanged {
		t.Errorf("got %v", err)
	}
	if _, calls, err = runFlow(t, "table", replies, "step", "add", "http", flowID, "--config", file, "--after", "missing"); err == nil || len(calls) != 1 {
		t.Errorf("an unknown node was accepted: %v", err)
	}
}
