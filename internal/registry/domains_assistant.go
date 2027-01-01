package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/output"
)

const assistantControlsPath = "/api/assistant-controls"

var assistantAreas = []string{
	"workorders", "assets", "locations", "projects", "stock", "tools", "vendors", "documents", "journals", "purchasing",
}

type assistantMandateInput struct {
	Areas       []string    `json:"areas"`
	AmountLimit json.Number `json:"amountLimit,omitempty"`
	Currency    string      `json:"currency,omitempty"`
	ExpiresAt   time.Time   `json:"expiresAt"`
}

type assistantProposalInput struct {
	Changes []struct {
		RecordType string  `json:"recordType"`
		RecordGUID string  `json:"recordGuid"`
		Field      string  `json:"field"`
		Value      *string `json:"value,omitempty"`
	} `json:"changes"`
}

func init() {
	Register(&Domain{
		Name:        "assistant",
		Description: "See what a linked AI assistant changed, and ask for a mandate for this connection",
		APIPath:     assistantControlsPath,
		Actions: []Action{
			{
				Name:            "why",
				TopLevel:        true,
				Description:     "Explain one assistant change: who asked, what was read, who approved, and the values before and after",
				ToolName:        "UteamupAssistantWhy",
				APIKeyTool:      true,
				RESTPath:        "changes/{entryGuid}/why",
				HTTPMethod:      "GET",
				RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "entry-guid", BodyName: "entryGuid", Description: "Change GUID from ut assistant changes or ut changeset show", Required: true, Type: "non-empty-uuid"},
				},
				CheckResult: checkAssistantWhy,
				renderTable: output.RenderAssistantWhy,
			},
			{
				Name:            "changes",
				Description:     "List what one assistant connection saved, newest first (grantGuid from ut mcpconnections mine)",
				ToolName:        "UteamupAssistantChangesList",
				APIKeyTool:      true,
				RESTPath:        "connections/{grantGuid}/changes",
				HTTPMethod:      "GET",
				RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "grant-guid", BodyName: "grantGuid", Description: "Assistant connection GUID", Required: true, Type: "non-empty-uuid"},
				},
				Flags: []FlagDef{
					{Name: "page", Type: "int", Default: 1, Description: "Page number, from 1"},
					{Name: "page-size", Type: "int", Default: 25, Description: "Changes per page (1 to 100)"},
				},
				PrepareArgs: prepareAssistantPage,
				CheckResult: checkAssistantChanges,
				renderTable: output.RenderAssistantChanges,
			},
			{
				Name:            "mandate-request",
				Description:     "Ask for a mandate for this API key or assistant; a different person approves it in UteamUP",
				ToolName:        "UteamupAssistantMandateRequest",
				MCPOnly:         true,
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "areas", Type: "stringSlice", Required: true, MaxItems: len(assistantAreas), Description: "Areas to change: " + strings.Join(assistantAreas, ", ")},
					{Name: "amount-limit", Type: "decimal", Description: "Largest total amount of purchases for the whole mandate"},
					{Name: "currency", Type: "string", Description: "Three-letter currency code, required with --amount-limit"},
					{Name: "expires-at", Type: "string", Required: true, Description: "When the mandate ends, RFC 3339 with a time zone, at most 366 days from now"},
				},
				PrepareArgs: prepareAssistantMandate,
				CheckResult: checkAssistantMandate,
				FailureHint: "the mandate request was not confirmed, check the pending requests in UteamUP before asking again",
				renderTable: output.RenderAssistantMandate,
			},
		},
	})
	Register(&Domain{
		Name:        "changeset",
		Description: "Review, propose and undo groups of assistant changes",
		APIPath:     assistantControlsPath + "/changesets",
		Actions: []Action{
			{
				Name:            "show",
				Description:     "Show one group of changes with its status, its version and whether it can be undone",
				ToolName:        "UteamupAssistantChangesetShow",
				APIKeyTool:      true,
				RESTPath:        "{changesetGuid}",
				HTTPMethod:      "GET",
				RejectExtraArgs: true,
				Args:            []ArgDef{assistantChangesetArg},
				CheckResult:     checkAssistantChangesetShow,
				renderTable:     output.RenderAssistantChangeset,
			},
			{
				Name:            "undo",
				Description:     "Undo a whole group: saved at once when you are signed in, a request for a person when an API key asks",
				ToolName:        "UteamupAssistantChangesetUndo",
				APIKeyTool:      true,
				RESTPath:        "{changesetGuid}/undo",
				HTTPMethod:      "POST",
				RejectExtraArgs: true,
				Args:            []ArgDef{assistantChangesetArg},
				Flags: []FlagDef{
					{Name: "reviewed-version", BodyName: "expectedVersion", Type: "int", Required: true, Description: "Version you read with ut changeset show"},
					{Name: "confirm", Type: "bool", Required: true, MustBeTrue: true, LocalOnly: true, Description: "Confirm after reviewing the whole group"},
				},
				PrepareArgs: prepareAssistantUndo,
				CheckResult: checkAssistantUndo,
				FailureHint: "the undo was not confirmed, read the group again with ut changeset show before any further attempt",
				renderTable: output.RenderAssistantChangeset,
			},
			{
				Name:            "propose",
				Description:     "Propose 1 to 50 field changes as one group; a different person approves it in UteamUP",
				ToolName:        "UteamupAssistantChangesetPropose",
				MCPOnly:         true,
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "from-json", BodyName: "input", Type: "string", Required: true, JSONFile: true, Description: `File with {"changes":[{"recordType","recordGuid","field","value"}]}; values are text, omit value to clear the field`},
				},
				PrepareArgs: prepareAssistantProposal,
				CheckResult: checkAssistantProposal,
				FailureHint: "the proposal was not confirmed, check the pending requests in UteamUP before proposing again",
				renderTable: output.RenderAssistantChangeset,
			},
		},
	})
}

var assistantChangesetArg = ArgDef{
	Name: "changeset-guid", BodyName: "changesetGuid", Description: "Group GUID (changesetGuid)", Required: true, Type: "non-empty-uuid",
}

func prepareAssistantPage(args map[string]any) (map[string]any, error) {
	page, _ := args["page"].(int)
	size, _ := args["pageSize"].(int)
	if page < 1 || size < 1 || size > 100 {
		return nil, errors.New("use --page 1 or higher and --page-size 1 to 100")
	}
	return args, nil
}

func prepareAssistantUndo(args map[string]any) (map[string]any, error) {
	if version, _ := args["expectedVersion"].(int); version < 1 {
		return nil, errors.New("--reviewed-version must be the version shown by ut changeset show")
	}
	return args, nil
}

func prepareAssistantMandate(args map[string]any) (map[string]any, error) {
	var input assistantMandateInput
	input.Areas, _ = args["areas"].([]string)
	if len(input.Areas) == 0 {
		return nil, errors.New("--areas cannot be empty")
	}
	for _, area := range input.Areas {
		if !slices.Contains(assistantAreas, area) {
			return nil, fmt.Errorf("unknown area %q, use %s", area, strings.Join(assistantAreas, ", "))
		}
	}
	input.AmountLimit, _ = args["amountLimit"].(json.Number)
	currency, _ := args["currency"].(string)
	input.Currency = strings.ToUpper(strings.TrimSpace(currency))
	if (input.AmountLimit == "") != (input.Currency == "") {
		return nil, errors.New("use --amount-limit and --currency together")
	}
	if input.Currency != "" && len(input.Currency) != 3 {
		return nil, errors.New("--currency must be a three-letter code")
	}
	text, _ := args["expiresAt"].(string)
	expires, err := time.Parse(time.RFC3339, strings.TrimSpace(text))
	if err != nil {
		return nil, errors.New("--expires-at must be RFC 3339 with a time zone, for example 2027-01-31T17:00:00Z")
	}
	input.ExpiresAt = expires.UTC()
	return map[string]any{"input": input}, nil
}

// prepareAssistantProposal refuses fields outside the contract, so a file can never
// carry an approver, a tenant or a status.
func prepareAssistantProposal(args map[string]any) (map[string]any, error) {
	data, err := json.Marshal(args["input"])
	if err != nil {
		return nil, fmt.Errorf("reading the proposal: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var input assistantProposalInput
	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("the proposal must contain only changes with recordType, recordGuid, field and a text value: %w", err)
	}
	if len(input.Changes) < 1 || len(input.Changes) > 50 {
		return nil, errors.New("propose 1 to 50 changes in one group")
	}
	for index, change := range input.Changes {
		if change.RecordType == "" || change.Field == "" || !uuidValuePattern.MatchString(change.RecordGUID) || change.RecordGUID == emptyUUIDValue {
			return nil, fmt.Errorf("change %d needs recordType, recordGuid and field", index+1)
		}
	}
	return map[string]any{"input": input}, nil
}

func readAssistantAnswer[T any](result json.RawMessage, valid func(T) bool) error {
	var answer T
	if json.Unmarshal(result, &answer) != nil || !valid(answer) {
		return errors.New("the server's answer does not match the request")
	}
	return nil
}

func sameGUID(args map[string]any, name, guid string) bool {
	return guid != "" && strings.EqualFold(strings.TrimSpace(fmt.Sprint(args[name])), guid)
}

func checkAssistantWhy(args map[string]any, result json.RawMessage) error {
	return readAssistantAnswer(result, func(why output.AssistantWhy) bool {
		return sameGUID(args, "entryGuid", why.Change.EntryGUID)
	})
}

func checkAssistantChanges(args map[string]any, result json.RawMessage) error {
	return readAssistantAnswer(result, func(page output.AssistantChangePage) bool {
		return page.Items != nil && page.Page == args["page"]
	})
}

func checkAssistantMandate(_ map[string]any, result json.RawMessage) error {
	return readAssistantAnswer(result, func(mandate output.AssistantMandate) bool {
		return mandate.MandateGUID != "" && mandate.Status == "pending"
	})
}

func checkAssistantChangesetShow(args map[string]any, result json.RawMessage) error {
	return readAssistantAnswer(result, func(set output.AssistantChangeset) bool {
		return sameGUID(args, "changesetGuid", set.ChangesetGUID) && set.Status != "" && set.Version > 0
	})
}

func checkAssistantUndo(args map[string]any, result json.RawMessage) error {
	return readAssistantAnswer(result, func(set output.AssistantChangeset) bool {
		return set.Kind == "undo" && set.ChangesetGUID != "" && sameGUID(args, "changesetGuid", set.UndoOfGUID) &&
			(set.Status == "pending" || set.Status == "applied")
	})
}

func checkAssistantProposal(_ map[string]any, result json.RawMessage) error {
	return readAssistantAnswer(result, func(set output.AssistantChangeset) bool {
		return set.Kind == "proposal" && set.ChangesetGUID != "" && set.Status == "pending"
	})
}
