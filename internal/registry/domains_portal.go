package registry

import "github.com/uteamup/cli/internal/client"

// portal is what a customer can do with their own portal access. Company and customer come from
// the signed token, never from a flag. The customer-portal-* domains are the employee commands.
func init() {
	Register(&Domain{
		Name:        "portal",
		Description: "See your own requests and visits as a customer, and send a new request",
		APIPath:     "/api/customer-portal",
		Actions: []Action{
			{
				Group:           "requests",
				Name:            "list",
				Description:     "List the requests you have sent",
				ToolName:        "UteamupPortalRequestsList",
				RESTPath:        "requests",
				CustomerPortal:  true,
				explainError:    client.ExplainPortalDenial,
				RejectExtraArgs: true,
			},
			{
				Group:           "requests",
				Name:            "get",
				Description:     "Show one of your requests",
				ToolName:        "UteamupPortalRequestsGet",
				RESTPath:        "requests/{requestGuid}",
				CustomerPortal:  true,
				explainError:    client.ExplainPortalDenial,
				RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "requestGuid", Description: "Request GUID from \"ut portal requests list\"", Required: true, Type: "non-empty-uuid"},
				},
			},
			{
				Group:           "requests",
				Name:            "create",
				Description:     "Send a new request to the company",
				ToolName:        "UteamupPortalRequestsCreate",
				RESTPath:        "requests",
				CustomerPortal:  true,
				explainError:    client.ExplainPortalDenial,
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "description", Description: "What you need done (5 to 4000 characters)", Required: true, Type: "string"},
					{Name: "priority-hint", BodyName: "priorityHint", Description: "How urgent it is for you, from 0 to 5", Type: "int"},
					{Name: "asset-guid", BodyName: "assetGuid", Description: "GUID of the equipment the request is about", Type: "non-empty-uuid"},
					{Name: "location-guid", BodyName: "locationGuid", Description: "GUID of the location the request is about", Type: "non-empty-uuid"},
					{Name: "service-type-guid", BodyName: "serviceTypeGuid", Description: "GUID of the service you are asking for", Type: "non-empty-uuid"},
					{Name: "idempotency-key", HeaderName: "Idempotency-Key", GenerateGUIDIfEmpty: true, Description: "Key of up to 64 characters that deduplicates retries. If omitted the CLI generates one and prints it; pass it again to retry safely.", Type: "string"},
				},
			},
			{
				Group:           "visits",
				Name:            "list",
				Description:     "List your visits, earliest first (at most 200)",
				ToolName:        "UteamupPortalVisitsList",
				RESTPath:        "appointments",
				CustomerPortal:  true,
				explainError:    client.ExplainPortalDenial,
				RejectExtraArgs: true,
			},
		},
	})
}
