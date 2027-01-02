package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/security"
)

const (
	maxHTTPStepFile   = 256 << 10
	maxHTTPSample     = 16000
	maxHTTPStepInputs = 50
)

// httpStepConfig lists every setting an API step may hold. Decoding is strict, so an address,
// header or key can never be saved in a workflow by mistake. The server checks the values.
type httpStepConfig struct {
	ServiceGUID string            `json:"serviceGuid"`
	Method      string            `json:"method"`
	Path        string            `json:"path"`
	Query       map[string]string `json:"query"`
	Body        json.RawMessage   `json:"body"`
	Values      []struct {
		Name          string       `json:"name"`
		Path          string       `json:"path"`
		Type          string       `json:"type"`
		Characters    string       `json:"characters"`
		MaxLength     int          `json:"maxLength"`
		Options       []string     `json:"options"`
		Min           *json.Number `json:"min"`
		Max           *json.Number `json:"max"`
		DecimalMark   *string      `json:"decimalMark"`
		ThousandsMark *string      `json:"thousandsMark"`
		Format        *string      `json:"format"`
		TimeZone      *string      `json:"timeZone"`
		Hidden        bool         `json:"hidden"`
	} `json:"values"`
	Rows *struct {
		Path string `json:"path"`
		Max  int    `json:"max"`
	} `json:"rows"`
	SampleResponse *string `json:"sampleResponse"`
}

func (f flowCLI) step() *cobra.Command {
	root := &cobra.Command{
		Use: "step", Aliases: []string{"steps"}, Args: cobra.NoArgs,
		Short: "Add and test steps that call another service",
		Long: `Add and test steps that call another service. An IT manager allows each service, its requests
and its key in the web app. Keys are never entered or shown here.

A step is a JSON file:
  {
    "serviceGuid": "<service-guid>",
    "method": "GET",
    "path": "/v1/customers/{{Entity_Title}}",
    "values": [{"name": "customerId", "path": "data.id", "type": "text"}]
  }
Later steps use a picked value as {{Value_customerId}}. A step that writes may add "body", and
"sampleResponse" with a sample answer to test against.`,
		Example: `  ut it flow step services
  ut it flow step values --file answer.json
  ut it flow step test --config step.json --input Entity_Title=web-01
  ut it flow step add http <flow-guid> --config step.json --after <node-id>`,
	}
	add := &cobra.Command{Use: "add", Args: cobra.NoArgs, Short: "Add a step to a draft"}
	add.AddCommand(f.stepAddHTTP())
	root.AddCommand(f.stepServices(), f.stepValues(), f.stepTest(), add)
	return root
}

func readHTTPStep(path string) (map[string]any, error) {
	data, err := security.ReadFile(path, maxHTTPStepFile)
	if err != nil {
		return nil, err
	}
	var config httpStepConfig
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&config); err != nil {
		// The decoder can quote file content, so only the name of an unknown setting is repeated.
		if name, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); unknown {
			return nil, fmt.Errorf("a step has no setting %s, the address, headers and keys belong to the service", plainTableText(name))
		}
		return nil, errors.New("the step is not valid JSON or has a malformed setting, see ut it flow step --help")
	}
	if !validPublicGUID(config.ServiceGUID) {
		return nil, errors.New("set serviceGuid to a service from ut it flow step services")
	}
	var raw map[string]any
	if err = decodeFlowJSON(data, &raw); err != nil {
		return nil, errors.New("the step file must hold one JSON object")
	}
	return raw, nil
}

func (f flowCLI) stepServices() *cobra.Command {
	return &cobra.Command{
		Use: "services", Args: cobra.NoArgs,
		Short: "List the services and requests that steps may use",
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := f.factory()
			if err != nil {
				return err
			}
			// Only these fields are printed, whatever else the server returns.
			var services []struct {
				GUID            string `json:"guid"`
				Name            string `json:"name"`
				Description     string `json:"description"`
				BaseURL         string `json:"baseUrl"`
				HasKey          bool   `json:"hasKey"`
				IsEnabled       bool   `json:"isEnabled"`
				AllowedRequests []struct {
					Method string `json:"method"`
					Path   string `json:"path"`
				} `json:"allowedRequests"`
			}
			if err = flowCall(cmd.Context(), api, http.MethodGet, "/api-services", nil, &services); err != nil {
				return err
			}
			return f.emit(services, func() {
				out := cmd.OutOrStdout()
				if len(services) == 0 {
					fmt.Fprintln(out, "No services are allowed yet. An IT manager adds them in the web app.")
					return
				}
				rows := [][]string{{"SERVICE", "NAME", "ADDRESS", "ON", "KEY STORED", "REQUESTS"}}
				for _, service := range services {
					requests := make([]string, len(service.AllowedRequests))
					for i, request := range service.AllowedRequests {
						requests[i] = request.Method + " " + request.Path
					}
					rows = append(rows, []string{service.GUID, service.Name, service.BaseURL,
						yesNo(service.IsEnabled), yesNo(service.HasKey), strings.Join(requests, ", ")})
				}
				printFlowRows(out, rows)
			})
		},
	}
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func (f flowCLI) stepValues() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use: "values --file <answer.json>", Args: cobra.NoArgs,
		Short: "List the values a sample answer offers (free, calls no other service)",
		Long: `List the values a sample JSON answer offers, with a name, path and type for each.
Remove keys and personal data from the sample first.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			data, err := security.ReadFile(file, maxHTTPStepFile)
			if err != nil {
				return err
			}
			sample := string(data)
			if !json.Valid(data) || flowTextLength(sample) > maxHTTPSample {
				return fmt.Errorf("the sample must be JSON of at most %d characters", maxHTTPSample)
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var values []struct {
				Name     string  `json:"name"`
				Path     string  `json:"path"`
				Type     string  `json:"type"`
				Hidden   bool    `json:"hidden"`
				RowsPath *string `json:"rowsPath"`
			}
			if err = flowCall(cmd.Context(), api, http.MethodPost, "/http-step/suggest-values",
				map[string]any{"sampleResponse": sample}, &values); err != nil {
				return err
			}
			return f.emit(values, func() {
				out := cmd.OutOrStdout()
				if len(values) == 0 {
					fmt.Fprintln(out, "The sample offers no values.")
					return
				}
				rows := [][]string{{"NAME", "PATH", "TYPE", "HIDDEN", "LIST"}}
				for _, value := range values {
					list := ""
					if value.RowsPath != nil {
						list = *value.RowsPath
					}
					rows = append(rows, []string{value.Name, value.Path, value.Type, yesNo(value.Hidden), list})
				}
				printFlowRows(out, rows)
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "JSON file with a sample answer (at most 16000 characters)")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func parseHTTPInputs(pairs []string) (map[string]string, error) {
	if len(pairs) > maxHTTPStepInputs {
		return nil, fmt.Errorf("use at most %d --input values", maxHTTPStepInputs)
	}
	inputs := map[string]string{}
	for _, pair := range pairs {
		name, value, found := strings.Cut(pair, "=")
		name = strings.TrimSpace(name)
		if _, repeated := inputs[name]; !found || name == "" || repeated {
			return nil, errors.New("write each --input once as name=value")
		}
		inputs[name] = value
	}
	return inputs, nil
}

type httpStepResult struct {
	Success   bool                         `json:"success"`
	Message   string                       `json:"message"`
	ErrorCode string                       `json:"errorCode,omitempty"`
	Sent      bool                         `json:"sent"`
	Status    *int                         `json:"status"`
	Values    map[string]json.RawMessage   `json:"values"`
	Rows      []map[string]json.RawMessage `json:"rows"`
}

func printHTTPStepResult(out io.Writer, result *httpStepResult) {
	if result.Sent {
		fmt.Fprint(out, "Sent to the service.")
	} else {
		fmt.Fprint(out, "Nothing was sent to the service.")
	}
	if result.Status != nil {
		fmt.Fprintf(out, " HTTP status %d.", *result.Status)
	}
	fmt.Fprintln(out)
	if result.Message != "" {
		fmt.Fprintln(out, plainTableText(result.Message))
	}
	text := func(raw json.RawMessage) string {
		var value any
		if decodeFlowJSON(raw, &value) != nil {
			return ""
		}
		return flowValue(value)
	}
	if len(result.Values) > 0 {
		rows := [][]string{{"VALUE", "RESULT"}}
		for _, name := range flowKeys(result.Values) {
			rows = append(rows, []string{name, text(result.Values[name])})
		}
		printFlowRows(out, rows)
	}
	if len(result.Rows) > 0 {
		names := flowKeys(result.Rows...)
		rows := [][]string{names}
		for _, row := range result.Rows {
			cells := make([]string, len(names))
			for i, name := range names {
				cells[i] = text(row[name])
			}
			rows = append(rows, cells)
		}
		printFlowRows(out, rows)
	}
}

func (f flowCLI) stepTest() *cobra.Command {
	var file string
	var pairs []string
	cmd := &cobra.Command{
		Use: "test --config <step.json>", Args: cobra.NoArgs,
		Short: "Test one step and show the values it picks",
		Long: `Test one step and show the values it picks. GET runs for real.
POST, PUT, PATCH and DELETE are never sent from here. Their values are read from
"sampleResponse" in the step file. Hidden values are masked.`,
		Example: `  ut it flow step test --config step.json --input Entity_Title=web-01`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			config, err := readHTTPStep(file)
			if err != nil {
				return err
			}
			inputs, err := parseHTTPInputs(pairs)
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			// confirmSend is never part of this request, so the server cannot send one that writes.
			var result httpStepResult
			if err = flowCall(cmd.Context(), api, http.MethodPost, "/http-step/test",
				map[string]any{"config": config, "inputs": inputs}, &result); err != nil {
				if flowStatus(err) == http.StatusNotFound {
					return fmt.Errorf("the service is turned off, archived or unknown, see ut it flow step services: %w", err)
				}
				return err
			}
			if err = f.emit(result, func() { printHTTPStepResult(cmd.OutOrStdout(), &result) }); err != nil {
				return err
			}
			if !result.Success {
				return fmt.Errorf("the step test failed: %s", plainTableText(firstText(result.Message, result.ErrorCode)))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "config", "", "JSON file with the step, see ut it flow step --help")
	cmd.Flags().StringArrayVar(&pairs, "input", nil, "Example value for a {{name}} in the step, as name=value (repeatable)")
	_ = cmd.MarkFlagRequired("config")
	return cmd
}

// insertHTTPStep puts the step on one outgoing path of a node and moves what followed behind it.
// It edits the raw graph so settings this CLI does not know survive.
func insertHTTPStep(graphJSON, after, path, label string, config map[string]any) (json.RawMessage, error) {
	var graph map[string]any
	if err := decodeFlowJSON([]byte(graphJSON), &graph); err != nil {
		return nil, err
	}
	nodes, ok := graph["nodes"].([]any)
	edges, edgesOK := graph["edges"].([]any)
	if !ok || (!edgesOK && graph["edges"] != nil) {
		return nil, errors.New("the saved draft has an unexpected shape, change it with ut it flow edit --file")
	}
	taken := map[string]bool{}
	var source map[string]any
	for _, item := range nodes {
		node, _ := item.(map[string]any)
		id, _ := node["id"].(string)
		taken[id] = true
		if id == after {
			source = node
		}
	}
	if source == nil {
		return nil, fmt.Errorf("the draft has no node %s, see ut it flow show", plainTableText(after))
	}
	for _, item := range edges {
		edge, _ := item.(map[string]any)
		id, _ := edge["id"].(string)
		taken[id] = true
	}
	free := func(prefix string) string {
		for i := 1; ; i++ {
			if id := fmt.Sprintf("%s%d", prefix, i); !taken[id] {
				return id
			}
		}
	}
	id := free("http")
	link := map[string]any{"id": free("http-edge"), "source": after, "target": id}
	if path != "" {
		link["sourceHandle"] = path
	}
	for _, item := range edges {
		edge, _ := item.(map[string]any)
		handle, _ := edge["sourceHandle"].(string)
		data, _ := edge["data"].(map[string]any)
		relation, _ := data["relation"].(string)
		if edge["source"] != after || !strings.EqualFold(handle, path) || relation != "" {
			continue
		}
		// The outlet and its label belong to the node before the new step.
		if text, _ := edge["label"].(string); text != "" && link["label"] == nil {
			link["label"] = text
		}
		edge["source"] = id
		delete(edge, "sourceHandle")
		delete(edge, "label")
	}
	node := map[string]any{"id": id, "type": "action", "label": label,
		"data": map[string]any{"actionType": "httpRequest", "config": config}}
	position := map[string]any{"x": 0.0, "y": 0.0}
	if from, found := source["position"].(map[string]any); found {
		for _, axis := range []string{"x", "y"} {
			if number, isNumber := from[axis].(json.Number); isNumber {
				if value, err := number.Float64(); err == nil {
					position[axis] = value + 80
				}
			}
		}
	}
	node["position"] = position
	graph["nodes"], graph["edges"] = append(nodes, node), append(edges, link)
	return json.Marshal(graph)
}

func (f flowCLI) stepAddHTTP() *cobra.Command {
	var file, after, path, label string
	var review flowReview
	cmd := &cobra.Command{
		Use: "http <flow-guid>", Args: cobra.ExactArgs(1),
		Short: "Add a step that calls an allowed service, then save it when you confirm",
		Long: `Add a step that calls an allowed service. The change is shown first and saved to the draft only
with --confirm. Nothing is published and the service is not called.

The step goes right after the node in --after. Whatever followed that node then follows the
new step. Use --path when the node has several outlets, for example true or false after a
condition, approved or rejected after an approval, or failed after an action.`,
		Example: `  ut it flow step add http <flow-guid> --config step.json --after <node-id> --label "Find customer"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			if err = review.check(); err != nil {
				return err
			}
			after, path, label = strings.TrimSpace(after), strings.TrimSpace(path), strings.TrimSpace(label)
			if after == "" || label == "" {
				return errors.New("--after and --label cannot be empty")
			}
			config, err := readHTTPStep(file)
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			draft, before, err := flowDraftOf(cmd.Context(), api, id)
			if err != nil {
				return err
			}
			if review.confirm {
				if err = review.current(draft.UpdatedAt); err != nil {
					return err
				}
			}
			if len(before.Nodes) == 0 {
				return errors.New("this workflow has no draft graph to add a step to")
			}
			proposed, err := insertHTTPStep(draft.WorkflowDefinitionJSON, after, path, label, config)
			if err != nil {
				return err
			}
			change, err := reviewFlowChange(cmd.Context(), api, id, draft, before, proposed, review)
			if err != nil {
				return err
			}
			return f.emit(change.report(id), func() {
				source := "--config " + shellQuote(file) + " --after " + shellQuote(after) + " --label " + shellQuote(label)
				if path != "" {
					source += " --path " + shellQuote(path)
				}
				change.print(cmd.OutOrStdout(), id, "step add http "+id+" "+source)
			})
		},
	}
	cmd.Flags().StringVar(&file, "config", "", "JSON file with the step, see ut it flow step --help")
	cmd.Flags().StringVar(&after, "after", "", "ID of the node the step follows, see ut it flow show")
	cmd.Flags().StringVar(&path, "path", "", "Outlet of that node: true, false, approved, rejected, done or failed")
	cmd.Flags().StringVar(&label, "label", "Call service", "Name of the step")
	review.flags(cmd, "Save")
	_ = cmd.MarkFlagRequired("config")
	_ = cmd.MarkFlagRequired("after")
	return cmd
}
