package registry

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// Custom AI-credit requests CLI surface — a tenant asks for a non-catalog credit amount (e.g. 500,000/month
// billed annually); global admins review them. Paid fulfilment is owned by the provider-neutral billing
// order and settlement flow. Mirrors the backend AiCreditRequestController
// (GUID-first per Guidelines/ApiGuidelines.md):
//
//   submit   POST /api/aicreditrequest                 (body = flags, camelCased; tenant owner)
//   mine     GET  /api/aicreditrequest/mine            (current tenant's requests)
//   pending  GET  /api/aicreditrequest/pending         (global-admin review queue)
//   reject   POST /api/aicreditrequest/{guid}/reject
//
//   answer-options GET /api/aicreditrequest/{guid}/answer-options
//   answer POST /api/aicreditrequest/{guid}/answer
//
// The two Preview answer routes are REST-only and require a signed-in administrator.

func init() {
	Register(&Domain{
		Name:        "aicreditrequest",
		Aliases:     []string{"aicreditrequests", "creditrequest", "creditrequests"},
		Description: "Submit and review custom AI-credit requests",
		APIPath:     "/api/aicreditrequest",
		Actions: []Action{
			{
				Name:              "submit",
				Description:       "Submit a custom AI-credit request for the current tenant (tenant owner).",
				ToolName:          "UteamupAiCreditRequestSubmit",
				UseDomainBasePath: true,
				HTTPMethod:        "POST",
				Flags: []FlagDef{
					{Name: "requested-monthly-credits", BodyName: "requestedMonthlyCredits", Description: "Credits wanted per month (required)", Required: true, Type: "int"},
					{Name: "billing-cycle", BodyName: "billingCycle", Description: "Billing cycle: monthly or annual (default annual)", Type: "string"},
					{Name: "note", Description: "Optional context (use case, timeline, budget)", Type: "string"},
				},
			},
			{
				Name:        "mine",
				Description: "List the current tenant's custom AI-credit requests",
				ToolName:    "UteamupAiCreditRequestMine",
				RESTPath:    "mine",
			},
			{
				Name:        "pending",
				Description: "List pending custom AI-credit requests across all tenants (global-admin only)",
				ToolName:    "UteamupAiCreditRequestPending",
				RESTPath:    "pending",
			},
			{
				Name: "answer-options", Description: "Preview. Review one-time grants already applied in the active company. Requires a signed-in global administrator.",
				ToolName: "UteamupAiCreditRequestAnswerOptions", HTTPMethod: "GET", RESTPath: "{guid}/answer-options",
				RejectExtraArgs: true, DisableResponseExport: true,
				Args:  []ArgDef{{Name: "guid", Type: "non-empty-uuid", Description: "Pending request GUID", Required: true}},
				Flags: []FlagDef{{Name: "page", Description: "Page of 25 grants, starting at 1", Type: "int", Default: 1}},
			},
			{
				Name: "answer", Description: "Preview. Permanently record an answer visible to the company without issuing credits or creating a subscription. Requires a signed-in global administrator.",
				ToolName: "UteamupAiCreditRequestAnswer", HTTPMethod: "POST", RESTPath: "{guid}/answer",
				RejectExtraArgs: true, DisableResponseExport: true, JSONBody: true,
				SensitiveBodyFields: []string{"explanation"},
				Args:                []ArgDef{{Name: "guid", Type: "non-empty-uuid", Description: "Pending request GUID", Required: true}},
				Flags: []FlagDef{
					{Name: "company-guid", BodyName: "tenantGuid", Type: "non-empty-uuid", Description: "Company GUID returned by answer-options", Required: true},
					{Name: "grant-guid", BodyName: "grantGuid", Type: "non-empty-uuid", Description: "Previously applied grant GUID from answer-options"},
					{Name: "granted-amount", BodyName: "grantedAmount", Type: "int", Description: "Amount on the reviewed grant"},
					{Name: "other", Type: "bool", Description: "Describe another resolution without citing a grant"},
					{Name: "explanation", Type: "string", Description: "Explanation visible to the requesting company (1-1000 characters)", Required: true, Sensitive: true},
					{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm this final answer"},
				},
			},
			{
				Name:        "reject",
				Description: "Reject a pending request with a reason (global-admin only)",
				ToolName:    "UteamupAiCreditRequestReject",
				HTTPMethod:  "POST",
				RESTPath:    "{guid}/reject",
				Args:        []ArgDef{{Name: "guid", Description: "Request GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "reason", Description: "Reason for rejecting the request (required)", Required: true, Type: "string"},
				},
			},
		},
	})
}

func validateCreditRequestAnswer(action Action, args map[string]any) error {
	switch action.ToolName {
	case "UteamupAiCreditRequestAnswerOptions":
		if page, _ := args["page"].(int); page < 1 || page > 2147483647/25 {
			return fmt.Errorf("--page must be a positive page number")
		}
	case "UteamupAiCreditRequestAnswer":
		explanation, _ := args["explanation"].(string)
		explanation = strings.TrimSpace(explanation)
		if explanation == "" || len(utf16.Encode([]rune(explanation))) > 1000 {
			return fmt.Errorf("provide a non-blank --explanation of at most 1000 characters")
		}
		args["explanation"] = explanation
		other, _ := args["other"].(bool)
		_, grant := args["grantGuid"]
		amount, hasAmount := args["grantedAmount"].(int)
		if (other && (grant || hasAmount)) || (!other && (!grant || !hasAmount || amount <= 0 || amount > 2147483647)) {
			return fmt.Errorf("choose --grant-guid and --granted-amount from answer-options, or choose --other")
		}
	}
	return nil
}
