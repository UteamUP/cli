package cmd

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

const (
	flowPath        = "/api/automation"
	maxFlowFile     = 2 << 20
	maxFlowGenerate = 15 * time.Minute
)

// flowCLI carries what every flow command needs: the company client and the output format.
type flowCLI struct {
	factory func() (*client.APIClient, error)
	format  *string
}

func newITFlowCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	f := flowCLI{format: format}
	// Refuse an unusable output format before a request can spend credits or change anything.
	f.factory = func() (*client.APIClient, error) {
		if _, err := f.style(); err != nil {
			return nil, err
		}
		return factory()
	}
	root := &cobra.Command{
		Use: "flow", Aliases: []string{"flows"}, Args: cobra.NoArgs,
		Short: "Draft, review, test, publish, follow and repair IT workflows",
		Long: `Draft, review, test, publish and follow IT workflows. These are the same workflows as in the web
builder, with the same roles, plan and AI credits. Nothing is published automatically.

Edit advanced settings with "show --graph" and "edit --file". On an action node, data accepts:
  forEach          1 to 25 texts, {{Item}} and {{Index}} belong to that action
  parallel         true runs sibling actions on the same path together
  timeoutSeconds   1 to 300
  continueOnError  true or false
Use forEach or parallel on one action, not both. An edge with sourceHandle "failed" is the
path taken when the action fails.

The read-only action itResourceRead takes config.resourceGuid, the GUID of a discovered IT
resource. Later nodes can use Step_<nodeId>_resourceGuid, _resourceType, _lastSeenAtUtc,
_lastHeartbeatAtUtc and _hasHeartbeat.`,
		Example: `  ut it flow create --from "When a server alert opens, read the server and notify the IT team" --max-credits 5
  ut it flow show <flow-guid>
  ut it flow step add http <flow-guid> --config step.json --after <node-id>
  ut it flow edit <flow-guid> --instruction "Wait 10 minutes before notifying" --max-credits 5
  ut it flow test <flow-guid>
  ut it flow publish <flow-guid>
  ut it flow run <flow-guid>
  ut it flow runs <flow-guid> --status failed
  ut it flow detail <run-guid>
  ut it flow rerun <run-guid> --step <step-guid>
  ut it flow diagnose <flow-guid>
  ut it flow versions <flow-guid>
  ut it flow approve <flow-guid>
  ut it flow rollback <flow-guid>`,
	}
	root.AddCommand(f.price(), f.create(), f.apply(), f.show(), f.edit(), f.test(), f.publish(),
		f.run(), f.runs(), f.detail(), f.rerun(), f.diagnose(), f.versions(), f.approve(), f.rollback(), f.step())
	return root
}

func (f flowCLI) style() (string, error) {
	switch s := strings.ToLower(*f.format); s {
	case "table", "json", "yaml", "yml":
		return s, nil
	}
	return "", errors.New("choose table, json or yaml for IT flows")
}

// emit prints structured output as requested, or calls text for the default format.
func (f flowCLI) emit(value any, text func()) error {
	style, err := f.style()
	if err != nil {
		return err
	}
	if style == "table" {
		text()
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return output.Print(output.ParseFormat(style), data)
}

func flowCall(ctx context.Context, api *client.APIClient, method, path string, body map[string]any, into any) error {
	data, err := api.CallRESTJSON(ctx, method, flowPath+path, body, nil)
	if err != nil {
		return err
	}
	if len(data) == 0 || json.Unmarshal(data, into) != nil {
		return errors.New("unexpected workflow response from UteamUP")
	}
	return nil
}

func flowStatus(err error) int {
	var api *clierrors.APIError
	if errors.As(err, &api) {
		return api.StatusCode
	}
	return 0
}

// unconfirmed explains a write whose outcome is unknown, so nobody repeats it blindly.
func unconfirmed(err error, check string) error {
	if status := flowStatus(err); status >= 400 && status < 500 {
		return err
	}
	return fmt.Errorf("the result was not confirmed, check with %s before trying again: %w", check, err)
}

func flowGUID(name, value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if !validPublicGUID(value) {
		return "", fmt.Errorf("provide a non-empty %s GUID", name)
	}
	return value, nil
}

func flowTextLength(value string) int { return len(utf16.Encode([]rune(value))) }

func newFlowRequestGUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

type flowIssue struct {
	Code    string `json:"code"`
	NodeID  string `json:"nodeId,omitempty"`
	EdgeID  string `json:"edgeId,omitempty"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

type flowValidation struct {
	IsValid  bool        `json:"isValid"`
	Errors   []flowIssue `json:"errors"`
	Warnings []flowIssue `json:"warnings"`
}

type flowGeneration struct {
	GenerationGUID       string          `json:"generationGuid"`
	Status               string          `json:"status"`
	Name                 string          `json:"name"`
	Description          string          `json:"description"`
	Definition           json.RawMessage `json:"definition"`
	Explanation          string          `json:"explanation"`
	Assumptions          []string        `json:"assumptions"`
	Clarifications       []string        `json:"clarifications"`
	UnresolvedReferences []struct {
		Kind       string `json:"kind"`
		Text       string `json:"text"`
		Candidates []struct {
			GUID  string `json:"guid"`
			Label string `json:"label"`
			Hint  string `json:"hint,omitempty"`
		} `json:"candidates"`
	} `json:"unresolvedReferences"`
	Validation         *flowValidation `json:"validation"`
	CreditsCharged     int             `json:"creditsCharged"`
	Remaining          *int            `json:"remaining"`
	QuotaBlockedReason string          `json:"quotaBlockedReason"`
	Warnings           []string        `json:"warnings"`
	Error              string          `json:"error"`
}

type flowApplied struct {
	AutomationGUID string          `json:"automationGuid"`
	Name           string          `json:"name"`
	Validation     *flowValidation `json:"validation"`
}

type flowDraft struct {
	UpdatedAt              string `json:"updatedAt"`
	WorkflowDefinitionJSON string `json:"workflowDefinitionJson"`
}

func flowPrice(ctx context.Context, api *client.APIClient) (int, error) {
	var price *int
	if err := flowCall(ctx, api, http.MethodGet, "/generate/price", nil, &price); err != nil {
		return 0, err
	}
	if price == nil || *price < 0 {
		return 0, errors.New("unexpected workflow price from UteamUP")
	}
	return *price, nil
}

func (f flowCLI) price() *cobra.Command {
	return &cobra.Command{
		Use: "price", Args: cobra.NoArgs,
		Short: "Show the current AI credit price of one draft (free)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := f.factory()
			if err != nil {
				return err
			}
			price, err := flowPrice(cmd.Context(), api)
			if err != nil {
				return err
			}
			return f.emit(map[string]any{"credits": price}, func() { fmt.Fprintf(cmd.OutOrStdout(), "%d AI credits per draft\n", price) })
		},
	}
}

// flowSpend is the consent to use credits, shared by create and edit --instruction.
type flowSpend struct {
	maxCredits int
	requestID  string
	timeout    time.Duration
}

func (s *flowSpend) flags(cmd *cobra.Command) {
	cmd.Flags().IntVar(&s.maxCredits, "max-credits", 0, "Most AI credits you accept for this draft, see ut it flow price")
	cmd.Flags().StringVar(&s.requestID, "request-guid", "", "Reuse the request GUID from an interrupted attempt; a finished draft is returned without a new charge")
	cmd.Flags().DurationVar(&s.timeout, "timeout", 3*time.Minute, "How long to wait for the draft (at most 15m)")
}

// check validates the consent locally, before anything is sent.
func (s *flowSpend) check() error {
	if s.maxCredits < 0 || s.timeout < time.Second || s.timeout > maxFlowGenerate {
		return errors.New("use --max-credits 0 or more and --timeout 1s to 15m")
	}
	if s.requestID == "" {
		id, err := newFlowRequestGUID()
		s.requestID = id
		return err
	}
	id, err := flowGUID("request", s.requestID)
	s.requestID = id
	return err
}

func (s *flowSpend) generate(cmd *cobra.Command, api *client.APIClient, body map[string]any) (*flowGeneration, error) {
	price, err := flowPrice(cmd.Context(), api)
	if err != nil {
		return nil, err
	}
	if price > s.maxCredits {
		return nil, fmt.Errorf("this draft costs %d AI credits and nothing was used, run again with --max-credits %d to accept", price, price)
	}
	body["requestGuid"] = s.requestID
	fmt.Fprintf(cmd.ErrOrStderr(), "Drafting for up to %d AI credits (request %s)\n", price, s.requestID)
	var draft flowGeneration
	if err = flowCall(cmd.Context(), api.WithTimeout(s.timeout), http.MethodPost, "/generate", body, &draft); err != nil {
		if status := flowStatus(err); status >= 400 && status < 500 {
			return nil, err
		}
		return nil, fmt.Errorf("the draft was not confirmed, repeat the command with --request-guid %s to collect it: %w", s.requestID, err)
	}
	if err = draft.usable(); err != nil {
		return nil, err
	}
	return &draft, nil
}

func (g *flowGeneration) usable() error {
	if g.QuotaBlockedReason != "" {
		return fmt.Errorf("no draft was made, AI credits are unavailable: %s", plainTableText(g.QuotaBlockedReason))
	}
	if g.Error != "" {
		return fmt.Errorf("no draft was made (%d credits used): %s", g.CreditsCharged, plainTableText(g.Error))
	}
	if _, err := parseFlowGraph(g.Definition); err != nil || !validPublicGUID(g.GenerationGUID) {
		return errors.New("UteamUP returned no usable workflow draft")
	}
	return nil
}

func (f flowCLI) create() *cobra.Command {
	var from, project string
	var preview bool
	var spend flowSpend
	cmd := &cobra.Command{
		Use: "create --from <description>", Args: cobra.NoArgs,
		Short: "Draft a workflow from a description and save it turned off",
		Long: `Draft a workflow from a description and save it turned off. Uses AI credits up to --max-credits.
Without enough --max-credits the command shows the price and stops, using nothing.
Use --preview to review the draft before saving it with "ut it flow apply".`,
		Example: `  ut it flow create --from "When a server alert opens, notify the IT team" --max-credits 5`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			from = strings.TrimSpace(from)
			if n := flowTextLength(from); n < 10 || n > 2000 {
				return errors.New("describe the workflow in 10 to 2000 characters with --from")
			}
			body := map[string]any{"prompt": from}
			if project != "" {
				id, err := flowGUID("project", project)
				if err != nil {
					return err
				}
				body["projectGuid"] = id
			}
			if err := spend.check(); err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			draft, err := spend.generate(cmd, api, body)
			if err != nil {
				return err
			}
			if preview {
				return f.emit(map[string]any{"generation": draft, "saved": false}, func() {
					printFlowGeneration(cmd.OutOrStdout(), draft)
					fmt.Fprintf(cmd.OutOrStdout(), "\nNot saved. Save it turned off: ut it flow apply %s\n", draft.GenerationGUID)
				})
			}
			return f.save(cmd, api, draft.GenerationGUID, draft)
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "What the workflow should do, in your own words (10 to 2000 characters)")
	cmd.Flags().StringVar(&project, "project-guid", "", "Project whose context the draft should use")
	cmd.Flags().BoolVar(&preview, "preview", false, "Show the draft without saving a workflow")
	spend.flags(cmd)
	_ = cmd.MarkFlagRequired("from")
	return cmd
}

func (f flowCLI) apply() *cobra.Command {
	return &cobra.Command{
		Use: "apply <generation-guid>", Args: cobra.ExactArgs(1),
		Short: "Save a reviewed draft as a new workflow, turned off (no credits)",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("generation", args[0])
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			return f.save(cmd, api, id, nil)
		},
	}
}

// save turns a generation into a disabled draft. The server returns the same workflow when repeated.
func (f flowCLI) save(cmd *cobra.Command, api *client.APIClient, generation string, draft *flowGeneration) error {
	var saved flowApplied
	if err := flowCall(cmd.Context(), api, http.MethodPost, "/from-generation/"+generation, nil, &saved); err != nil {
		if flowStatus(err) == http.StatusNotFound {
			return errors.New("this draft was not found, has expired or belongs to someone else")
		}
		return fmt.Errorf("the draft was not saved, save it without new credits using ut it flow apply %s: %w", generation, err)
	}
	if !validPublicGUID(saved.AutomationGUID) {
		return errors.New("unexpected workflow response from UteamUP")
	}
	result := map[string]any{"automation": saved, "saved": true, "published": false}
	if draft != nil {
		result["generation"] = draft
	}
	return f.emit(result, func() {
		out := cmd.OutOrStdout()
		if draft != nil {
			printFlowGeneration(out, draft)
			fmt.Fprintln(out)
		} else {
			printFlowValidation(out, saved.Validation)
		}
		fmt.Fprintf(out, "Saved %q as %s. It is turned off and not published.\n", plainTableText(saved.Name), saved.AutomationGUID)
		fmt.Fprintf(out, "Next: ut it flow test %s\n", saved.AutomationGUID)
	})
}

func flowDraftOf(ctx context.Context, api *client.APIClient, id string) (*flowDraft, *flowGraph, error) {
	var draft flowDraft
	if err := flowCall(ctx, api, http.MethodGet, "/by-guid/"+id+"/workflow", nil, &draft); err != nil {
		return nil, nil, err
	}
	if draft.UpdatedAt == "" {
		return nil, nil, errors.New("unexpected workflow response from UteamUP")
	}
	if strings.TrimSpace(draft.WorkflowDefinitionJSON) == "" {
		return &draft, &flowGraph{}, nil
	}
	graph, err := parseFlowGraph([]byte(draft.WorkflowDefinitionJSON))
	if err != nil {
		return nil, nil, fmt.Errorf("the saved draft cannot be read: %w", err)
	}
	return &draft, graph, nil
}

func (f flowCLI) show() *cobra.Command {
	var graphOnly bool
	cmd := &cobra.Command{
		Use: "show <flow-guid>", Aliases: []string{"get"}, Args: cobra.ExactArgs(1),
		Short:   "Show the current draft and its revision",
		Example: "  ut it flow show <flow-guid>\n  ut it flow show <flow-guid> --graph > flow.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			draft, graph, err := flowDraftOf(cmd.Context(), api, id)
			if err != nil {
				return err
			}
			if graphOnly {
				if len(graph.Nodes) == 0 {
					return errors.New("this workflow has no draft graph")
				}
				var pretty any
				if err = decodeFlowJSON([]byte(draft.WorkflowDefinitionJSON), &pretty); err != nil {
					return err
				}
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				return encoder.Encode(pretty)
			}
			result := map[string]any{"automationGuid": id, "updatedAt": draft.UpdatedAt, "definition": json.RawMessage("null")}
			if draft.WorkflowDefinitionJSON != "" {
				result["definition"] = json.RawMessage(draft.WorkflowDefinitionJSON)
			}
			return f.emit(result, func() {
				printFlowGraph(cmd.OutOrStdout(), graph)
				fmt.Fprintf(cmd.OutOrStdout(), "\nDraft revision: %s\n", plainTableText(draft.UpdatedAt))
			})
		},
	}
	cmd.Flags().BoolVar(&graphOnly, "graph", false, "Print only the graph JSON, ready for edit --file")
	return cmd
}

// flowReview is the revision the person looked at; a write goes ahead only when it is still current.
type flowReview struct {
	revision string
	confirm  bool
}

func (r *flowReview) flags(cmd *cobra.Command, verb string) {
	cmd.Flags().BoolVar(&r.confirm, "confirm", false, verb+" the revision you reviewed")
	cmd.Flags().StringVar(&r.revision, "expected-updated-at", "", "Draft revision you reviewed, required with --confirm")
}

func (r *flowReview) check() error {
	if r.confirm != (r.revision != "") {
		return errors.New("review first without these flags, then use --confirm and --expected-updated-at together")
	}
	return nil
}

var errFlowChanged = errors.New("the draft changed after your review and nothing was changed here, review it again")

func (r *flowReview) current(updatedAt string) error {
	if r.revision == updatedAt {
		return nil
	}
	reviewed, err := time.Parse(time.RFC3339Nano, r.revision)
	latest, latestErr := time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil || latestErr != nil || !reviewed.Equal(latest) {
		return errFlowChanged
	}
	return nil
}

// flowChangeReview is a proposed graph compared with the draft, and saved when the person confirmed it.
type flowChangeReview struct {
	changes    []flowChange
	validation flowValidation
	revision   string
	saved      bool
}

func reviewFlowChange(ctx context.Context, api *client.APIClient, id string, draft *flowDraft, before *flowGraph,
	proposed json.RawMessage, review flowReview) (*flowChangeReview, error) {
	after, err := parseFlowGraph(proposed)
	if err != nil {
		return nil, err
	}
	change := &flowChangeReview{changes: diffFlow(before, after), revision: draft.UpdatedAt}
	if err = flowCall(ctx, api, http.MethodPost, "/by-guid/"+id+"/validate",
		map[string]any{"workflowDefinitionJson": string(proposed)}, &change.validation); err != nil {
		return nil, err
	}
	if !review.confirm || len(change.changes) == 0 {
		return change, nil
	}
	var result struct {
		UpdatedAt string `json:"updatedAt"`
	}
	err = flowCall(ctx, api, http.MethodPut, "/by-guid/"+id+"/workflow",
		map[string]any{"workflowDefinitionJson": string(proposed), "expectedUpdatedAt": review.revision}, &result)
	if flowStatus(err) == http.StatusConflict {
		return nil, errFlowChanged
	}
	if err != nil {
		return nil, unconfirmed(err, "ut it flow show "+id)
	}
	change.revision, change.saved = result.UpdatedAt, true
	return change, nil
}

func (c *flowChangeReview) report(id string) map[string]any {
	return map[string]any{"automationGuid": id, "changes": c.changes, "validation": c.validation,
		"updatedAt": c.revision, "saved": c.saved, "published": false}
}

// print shows the change and, when it is not saved, the exact command that saves it.
func (c *flowChangeReview) print(out io.Writer, id, command string) {
	printFlowChanges(out, c.changes)
	printFlowValidation(out, &c.validation)
	switch {
	case c.saved:
		fmt.Fprintf(out, "\nDraft saved, not published. Next: ut it flow test %s\n", id)
	case len(c.changes) > 0:
		fmt.Fprintf(out, "\nNot saved. To save this change:\n  ut it flow %s --confirm --expected-updated-at %s\n", command, shellQuote(c.revision))
	}
}

func (f flowCLI) edit() *cobra.Command {
	var instruction, file, generation string
	var spend flowSpend
	var review flowReview
	cmd := &cobra.Command{
		Use: "edit <flow-guid>", Args: cobra.ExactArgs(1),
		Short: "Compare a change with the draft, then save it when you confirm",
		Long: `Compare a change with the draft, then save it when you confirm. The published version is not changed.
Describe the change with --instruction (uses AI credits), or supply a graph with --file.
Each review prints the exact command that saves it.`,
		Example: `  ut it flow edit <flow-guid> --instruction "Notify the on-call team instead" --max-credits 5
  ut it flow edit <flow-guid> --file flow.json
  ut it flow edit <flow-guid> --file flow.json --confirm --expected-updated-at <revision>`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			if err = review.check(); err != nil {
				return err
			}
			var proposed json.RawMessage
			var source string
			switch {
			case instruction != "":
				instruction = strings.TrimSpace(instruction)
				if n := flowTextLength(instruction); n < 10 || n > 1000 {
					return errors.New("describe the change in 10 to 1000 characters")
				}
				if review.confirm {
					return errors.New("review the AI draft first, then save it with --generation")
				}
				if err = spend.check(); err != nil {
					return err
				}
			case file != "":
				data, readErr := security.ReadFile(file, maxFlowFile)
				if readErr != nil {
					return readErr
				}
				if _, err = parseFlowGraph(data); err != nil {
					return err
				}
				proposed, source = data, "--file "+shellQuote(file)
			default:
				if generation, err = flowGUID("generation", generation); err != nil {
					return err
				}
				source = "--generation " + generation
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
			var generated *flowGeneration
			if instruction != "" {
				generated, err = spend.generate(cmd, api, map[string]any{
					"prompt": instruction, "instruction": instruction, "existingAutomationGuid": id})
				if err != nil {
					return err
				}
				source = "--generation " + generated.GenerationGUID
			} else if generation != "" {
				generated = &flowGeneration{}
				if err = flowCall(cmd.Context(), api, http.MethodGet, "/generations/"+generation, nil, generated); err != nil {
					return err
				}
				if err = generated.usable(); err != nil {
					return err
				}
			}
			if generated != nil {
				proposed = generated.Definition
			}
			change, err := reviewFlowChange(cmd.Context(), api, id, draft, before, proposed, review)
			if err != nil {
				return err
			}
			result := change.report(id)
			if generated != nil {
				result["generation"] = generated
			}
			return f.emit(result, func() {
				out := cmd.OutOrStdout()
				if instruction != "" {
					printFlowNotes(out, generated)
				}
				change.print(out, id, "edit "+id+" "+source)
			})
		},
	}
	cmd.Flags().StringVar(&instruction, "instruction", "", "Describe the change in your own words (10 to 1000 characters, uses AI credits)")
	cmd.Flags().StringVar(&file, "file", "", "JSON file with the complete graph, see show --graph")
	cmd.Flags().StringVar(&generation, "generation", "", "GUID of an AI change you already reviewed (no credits)")
	spend.flags(cmd)
	review.flags(cmd, "Save")
	cmd.MarkFlagsOneRequired("instruction", "file", "generation")
	cmd.MarkFlagsMutuallyExclusive("instruction", "file", "generation")
	return cmd
}

type flowAutomation struct {
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	TriggerEntity string `json:"triggerEntity"`
	TriggerAction string `json:"triggerAction"`
}

func (f flowCLI) test() *cobra.Command {
	var decision, data string
	cmd := &cobra.Command{
		Use: "test <flow-guid>", Args: cobra.ExactArgs(1),
		Short:   "Simulate the saved draft without carrying out its actions",
		Example: `  ut it flow test <flow-guid> --approval rejected --data '{"Name":"web-01"}'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			if decision != "approved" && decision != "rejected" && decision != "timeout" {
				return errors.New("use --approval approved, rejected or timeout")
			}
			entity := map[string]any{}
			if data != "" && (decodeFlowJSON([]byte(data), &entity) != nil || entity == nil) {
				return errors.New("--data must be a JSON object")
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			var flow flowAutomation
			if err = flowCall(cmd.Context(), api, http.MethodGet, "/by-guid/"+id, nil, &flow); err != nil {
				return err
			}
			var result struct {
				Success        bool       `json:"success"`
				Result         string     `json:"result"`
				ExecutionSteps []flowStep `json:"executionSteps"`
				Error          string     `json:"error"`
			}
			if err = flowCall(cmd.Context(), api, http.MethodPost, "/test", map[string]any{
				"automationGuid": id, "entityType": flow.TriggerEntity, "action": flow.TriggerAction,
				"entityData": entity, "simulatedApprovalDecision": decision}, &result); err != nil {
				return err
			}
			if err = f.emit(result, func() {
				out := cmd.OutOrStdout()
				fmt.Fprintln(out, "Simulation of the draft. No actions were carried out.")
				printFlowSteps(out, result.ExecutionSteps)
				fmt.Fprintln(out, plainTableText(result.Result))
				if result.Success {
					fmt.Fprintf(out, "Next: ut it flow publish %s\n", id)
				}
			}); err != nil {
				return err
			}
			if !result.Success {
				return fmt.Errorf("the simulation failed: %s", plainTableText(firstText(result.Error, result.Result)))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&decision, "approval", "approved", "Approval outcome to simulate: approved, rejected or timeout")
	cmd.Flags().StringVar(&data, "data", "", "JSON object with sample trigger data")
	return cmd
}

func (f flowCLI) publish() *cobra.Command {
	var note string
	var review flowReview
	cmd := &cobra.Command{
		Use: "publish <flow-guid>", Args: cobra.ExactArgs(1),
		Short: "Review the draft, then publish that revision when you confirm",
		Long: `Review the draft, then publish that revision when you confirm. The review prints the exact command.
Protected actions must be published by a person signed in as themselves who may perform every action.
Publishing does not turn the workflow on.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := flowGUID("flow", args[0])
			if err != nil {
				return err
			}
			if err = review.check(); err != nil {
				return err
			}
			if flowTextLength(note) > 500 {
				return errors.New("use at most 500 characters for --note")
			}
			api, err := f.factory()
			if err != nil {
				return err
			}
			if review.confirm {
				return f.publishReviewed(cmd, api, id, note, review)
			}
			draft, graph, err := flowDraftOf(cmd.Context(), api, id)
			if err != nil {
				return err
			}
			var state struct {
				PublishedVersion int `json:"publishedVersion"`
			}
			if err = flowCall(cmd.Context(), api, http.MethodGet, "/by-guid/"+id+"/state", nil, &state); err != nil {
				return err
			}
			var validation flowValidation
			// Validate the graph shown here, not whatever is saved by the time the request arrives.
			if err = flowCall(cmd.Context(), api, http.MethodPost, "/by-guid/"+id+"/validate",
				map[string]any{"workflowDefinitionJson": draft.WorkflowDefinitionJSON}, &validation); err != nil {
				return err
			}
			result := map[string]any{"automationGuid": id, "published": false, "currentVersion": state.PublishedVersion,
				"updatedAt": draft.UpdatedAt, "definition": graph, "validation": validation}
			return f.emit(result, func() {
				out := cmd.OutOrStdout()
				printFlowGraph(out, graph)
				if state.PublishedVersion > 0 {
					fmt.Fprintf(out, "\nThis draft would replace published version %d.\n", state.PublishedVersion)
				} else {
					fmt.Fprintln(out, "\nNothing has been published yet.")
				}
				printFlowValidation(out, &validation)
				if validation.IsValid {
					fmt.Fprintf(out, "Not published. To publish this draft:\n  ut it flow publish %s --confirm --expected-updated-at %s\n", id, shellQuote(draft.UpdatedAt))
				}
			})
		},
	}
	cmd.Flags().StringVar(&note, "note", "", "Note shown in the version history (at most 500 characters)")
	review.flags(cmd, "Publish")
	return cmd
}

func (f flowCLI) publishReviewed(cmd *cobra.Command, api *client.APIClient, id, note string, review flowReview) error {
	body := map[string]any{"expectedUpdatedAt": review.revision}
	if note != "" {
		body["note"] = note
	}
	var result struct {
		Version    int             `json:"version"`
		Unchanged  bool            `json:"unchanged"`
		Published  bool            `json:"published"`
		Validation *flowValidation `json:"validation"`
	}
	err := flowCall(cmd.Context(), api, http.MethodPost, "/by-guid/"+id+"/publish", body, &result)
	switch {
	case flowStatus(err) == http.StatusConflict:
		return errFlowChanged
	case flowStatus(err) == http.StatusForbidden:
		return fmt.Errorf("not published, you need permission to publish and protected actions need you signed in as yourself: %w", err)
	case err != nil:
		return unconfirmed(err, "ut automation state "+id)
	}
	// Publishing succeeded; failing to read the on/off state must not look like a failed publish.
	var flow *flowAutomation
	if result.Published {
		var current flowAutomation
		if flowCall(cmd.Context(), api, http.MethodGet, "/by-guid/"+id, nil, &current) == nil {
			flow = &current
		}
	}
	report := map[string]any{"automationGuid": id, "published": result.Published, "unchanged": result.Unchanged,
		"version": result.Version, "validation": result.Validation}
	if flow != nil {
		report["enabled"] = flow.Enabled
	}
	if err = f.emit(report, func() {
		out := cmd.OutOrStdout()
		printFlowValidation(out, result.Validation)
		if !result.Published {
			return
		}
		if result.Unchanged {
			fmt.Fprintf(out, "Version %d was already published.\n", result.Version)
		} else {
			fmt.Fprintf(out, "Published version %d.\n", result.Version)
		}
		switch {
		case flow == nil:
			fmt.Fprintln(out, "Could not check whether the workflow is turned on.")
		case !flow.Enabled:
			fmt.Fprintln(out, "The workflow is turned off. Turn it on in UteamUP before it can run.")
		}
	}); err != nil {
		return err
	}
	if !result.Published {
		return errors.New("not published, fix the draft and review it again")
	}
	return nil
}
