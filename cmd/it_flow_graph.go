package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
)

type flowNode struct {
	ID    string         `json:"id"`
	Type  string         `json:"type"`
	Label string         `json:"label"`
	Data  map[string]any `json:"data"`
}

type flowEdge struct {
	Source       string         `json:"source"`
	Target       string         `json:"target"`
	SourceHandle string         `json:"sourceHandle,omitempty"`
	Label        string         `json:"label,omitempty"`
	Data         map[string]any `json:"data,omitempty"`
}

type flowGraph struct {
	Nodes []flowNode `json:"nodes"`
	Edges []flowEdge `json:"edges"`
}

// decodeFlowJSON keeps numbers exact and rejects anything after the first value.
func decodeFlowJSON(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected content after the JSON value")
	}
	return nil
}

// parseFlowGraph reads enough to show and compare a graph. The server validates its meaning.
func parseFlowGraph(data []byte) (*flowGraph, error) {
	var graph flowGraph
	if err := decodeFlowJSON(data, &graph); err != nil {
		return nil, fmt.Errorf("the workflow graph is not valid JSON: %w", err)
	}
	if len(graph.Nodes) == 0 {
		return nil, errors.New("the workflow graph has no nodes")
	}
	seen := map[string]bool{}
	for _, node := range graph.Nodes {
		if node.ID == "" || seen[node.ID] {
			return nil, errors.New("every node in the workflow graph needs its own id")
		}
		seen[node.ID] = true
	}
	return &graph, nil
}

func flowValue(value any) string {
	if text, ok := value.(string); ok {
		return text
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return "?"
	}
	return strings.TrimSpace(out.String())
}

func flowKeys[V any](maps ...map[string]V) []string {
	var keys []string
	for _, m := range maps {
		for key := range m {
			if !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	slices.Sort(keys)
	return keys
}

func (n flowNode) settings() string {
	var parts []string
	for _, key := range flowKeys(n.Data) {
		if value := n.Data[key]; value != nil && value != "" {
			parts = append(parts, key+"="+flowValue(value))
		}
	}
	return strings.Join(parts, " ")
}

func (g *flowGraph) name(id string) string {
	for _, node := range g.Nodes {
		if node.ID == id && node.Label != "" {
			return node.Label + " (" + id + ")"
		}
	}
	return id
}

func (g *flowGraph) edgeText(edge flowEdge) string {
	text := g.name(edge.Source) + " -> " + g.name(edge.Target)
	if edge.SourceHandle != "" {
		text += " [" + edge.SourceHandle + "]"
	}
	if edge.Label != "" {
		text += " " + edge.Label
	}
	if len(edge.Data) > 0 {
		text += " " + flowValue(edge.Data)
	}
	return text
}

type flowChange struct {
	Change string `json:"change"` // added, removed or changed
	Kind   string `json:"kind"`   // node or edge
	Target string `json:"target"`
	Field  string `json:"field,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// diffFlow lists everything that affects a run. Canvas positions are left out.
func diffFlow(before, after *flowGraph) []flowChange {
	changes := []flowChange{}
	old := map[string]flowNode{}
	for _, node := range before.Nodes {
		old[node.ID] = node
	}
	for _, node := range after.Nodes {
		name := after.name(node.ID)
		previous, found := old[node.ID]
		if !found {
			changes = append(changes, flowChange{Change: "added", Kind: "node", Target: name, After: strings.TrimSpace(node.Type + " " + node.settings())})
			continue
		}
		delete(old, node.ID)
		field := func(key string, from, to any) {
			if a, b := flowValue(from), flowValue(to); a != b {
				changes = append(changes, flowChange{Change: "changed", Kind: "node", Target: name, Field: key, Before: a, After: b})
			}
		}
		field("type", previous.Type, node.Type)
		field("label", previous.Label, node.Label)
		for _, key := range flowKeys(previous.Data, node.Data) {
			field(key, previous.Data[key], node.Data[key])
		}
	}
	for _, node := range before.Nodes {
		if _, removed := old[node.ID]; removed {
			changes = append(changes, flowChange{Change: "removed", Kind: "node", Target: before.name(node.ID), Before: strings.TrimSpace(node.Type + " " + node.settings())})
		}
	}
	key := func(edge flowEdge) string {
		return flowValue([]any{edge.Source, edge.Target, edge.SourceHandle, edge.Label, edge.Data})
	}
	missing := func(from, in *flowGraph, change string) {
		count := map[string]int{}
		for _, edge := range in.Edges {
			count[key(edge)]++
		}
		for _, edge := range from.Edges {
			if count[key(edge)]--; count[key(edge)] < 0 {
				changes = append(changes, flowChange{Change: change, Kind: "edge", Target: from.edgeText(edge)})
			}
		}
	}
	missing(after, before, "added")
	missing(before, after, "removed")
	return changes
}

func firstText(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func printFlowRows(out io.Writer, rows [][]string) {
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = plainTableText(cell)
		}
		fmt.Fprintln(table, strings.Join(safe, "\t"))
	}
	_ = table.Flush()
}

func printFlowGraph(out io.Writer, graph *flowGraph) {
	if len(graph.Nodes) == 0 {
		fmt.Fprintln(out, "This workflow has no draft graph.")
		return
	}
	rows := [][]string{{"NODE", "TYPE", "NAME", "SETTINGS"}}
	for _, node := range graph.Nodes {
		rows = append(rows, []string{node.ID, node.Type, node.Label, node.settings()})
	}
	printFlowRows(out, rows)
	if len(graph.Edges) > 0 {
		fmt.Fprintln(out, "\nPaths")
	}
	for _, edge := range graph.Edges {
		fmt.Fprintln(out, "  "+plainTableText(graph.edgeText(edge)))
	}
}

func printFlowChanges(out io.Writer, changes []flowChange) {
	if len(changes) == 0 {
		fmt.Fprintln(out, "No changes to the draft.")
		return
	}
	for _, c := range changes {
		sign := map[string]string{"added": "+", "removed": "-", "changed": "~"}[c.Change]
		line := sign + " " + c.Kind + " " + c.Target
		if c.Change == "changed" {
			line += ", " + c.Field + ": " + c.Before + " => " + c.After
		} else if detail := c.Before + c.After; detail != "" {
			line += ": " + detail
		}
		fmt.Fprintln(out, plainTableText(line))
	}
}

func printFlowValidation(out io.Writer, validation *flowValidation) {
	if validation == nil {
		return
	}
	print := func(level string, issues []flowIssue) {
		for _, issue := range issues {
			where := firstText(issue.NodeID, issue.EdgeID)
			if where != "" {
				where = " (" + where + ")"
			}
			fmt.Fprintln(out, plainTableText(level+where+": "+firstText(issue.Message, issue.Code)))
		}
	}
	print("Error", validation.Errors)
	print("Warning", validation.Warnings)
	if !validation.IsValid {
		fmt.Fprintln(out, "This draft cannot be published until the errors are fixed.")
	}
}

func printFlowNotes(out io.Writer, draft *flowGeneration) {
	line := func(prefix, text string) {
		if text != "" {
			fmt.Fprintln(out, plainTableText(prefix+text))
		}
	}
	line("", draft.Name)
	line("", draft.Explanation)
	for _, text := range draft.Assumptions {
		line("Assumption: ", text)
	}
	for _, text := range draft.Clarifications {
		line("Question to settle before publishing: ", text)
	}
	for _, reference := range draft.UnresolvedReferences {
		text := reference.Kind + " " + reference.Text
		for _, candidate := range reference.Candidates {
			text += "; " + candidate.Label + " " + candidate.GUID
		}
		line("Not matched to one record: ", text)
	}
	for _, text := range draft.Warnings {
		line("Warning: ", text)
	}
	fmt.Fprintf(out, "AI credits used: %d\n\n", draft.CreditsCharged)
}

func printFlowGeneration(out io.Writer, draft *flowGeneration) {
	printFlowNotes(out, draft)
	if graph, err := parseFlowGraph(draft.Definition); err == nil {
		printFlowGraph(out, graph)
	}
	printFlowValidation(out, draft.Validation)
}
