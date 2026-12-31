package registry

var contractTypes = []string{"service", "maintenance", "purchase", "lease", "license", "subscription", "other", "insurance"}

// The insurance policy fields travel in the --from-json object like every other contract field.
const contractInsuranceFieldsHelp = "An insurance policy is type Insurance with renewalDate, policyKind " +
	"(Fire, Property, Contents, Liability or Other), insurerName, deductible, sumInsured and coveredPerils " +
	"(comma-separated codes, e.g. water,fire,storm)"

const contractUpdateHelp = "Update a contract by public GUID; omitted payer fields preserve attribution, empty payerType " +
	"clears it; omitted insurance fields keep their values. " + contractInsuranceFieldsHelp

func init() {
	// APIPath is explicit because buildRESTPath would otherwise derive "/api/contract" from the
	// singular domain name, while ContractsController is [Route("api/[controller]")] and so
	// serves the PLURAL "/api/contracts" — every command 404'd.
	Register(&Domain{
		Name:        "contract",
		Aliases:     []string{"contracts"},
		APIPath:     "/api/contracts",
		Description: "Manage contracts",
		Actions: []Action{
			{Name: "list", Description: "List records", ToolName: "UteamupContractList", Flags: paginationFlags()},
			{
				Name:              "list-by-type",
				Description:       "List contracts of one type; --type insurance lists a home's insurance policies with insurer, cover and renewal date",
				ToolName:          "uteamup_contract_list_by_type",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
				RejectExtraArgs:   true,
				Flags: []FlagDef{
					{Name: "type", QueryName: "type", Description: "Contract type", Required: true, Type: "string", AllowedValues: contractTypes},
					{Name: "archived", QueryName: "archived", Description: "List only archived contracts", Type: "bool"},
				},
			},
			{
				Name: "cancel-by",
				Description: "List the last day to cancel each active contract, soonest first, with agreed and recorded visits. " +
					"Cancels nothing. Needs Contract.View",
				ToolName:        "UteamupContractListCancelBy",
				HTTPMethod:      "GET",
				RESTPath:        "cancel-by",
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "within-days", QueryName: "withinDays", Description: "Only contracts whose last day is within this many days", Type: "int"},
					{Name: "page", Short: "p", QueryName: "page", Description: "One-based page number", Default: 1, Type: "int"},
					{Name: "page-size", Short: "s", QueryName: "pageSize", Description: "Results per page, maximum 200", Default: 50, Type: "int"},
				},
			},
			{
				Name:        "get",
				Description: "Get a contract by public GUID, with its people, price and billing period",
				ToolName:    "UteamupContractGetByGuid",
				HTTPMethod:  "GET",
				RESTPath:    "by-guid/{contractGuid}",
				Args:        []ArgDef{{Name: "contractGuid", Description: "Public contract GUID", Required: true, Type: "string"}},
			},
			// ContractsController binds [FromForm] models, so create and update send form fields.
			{Name: "create", Description: "Create a contract; optional payerType Company/Private/External and payerName. " + contractInsuranceFieldsHelp, ToolName: "UteamupContractCreate", FormBody: true, Flags: []FlagDef{jsonFlag()}},
			{
				Name:        "update",
				Description: contractUpdateHelp,
				ToolName:    "UteamupContractUpdateByGuid",
				HTTPMethod:  "PUT",
				RESTPath:    "by-guid/{contractGuid}",
				FormBody:    true,
				Args:        []ArgDef{{Name: "contractGuid", Description: "Public contract GUID", Required: true, Type: "string"}},
				Flags:       []FlagDef{jsonFlag()},
			},
			{
				Name:        "delete",
				Description: "Delete a contract by public GUID. A contract with history is refused: archive it instead",
				ToolName:    "UteamupContractDeleteByGuid",
				HTTPMethod:  "DELETE",
				RESTPath:    "by-guid/{contractGuid}",
				Args:        []ArgDef{{Name: "contractGuid", Description: "Public contract GUID", Required: true, Type: "string"}},
			},
			{
				Name: "archive",
				Description: "Archive a contract: it leaves contract lists and pickers and keeps its service agreement, " +
					"invoices and work order links. Needs Contract.Delete",
				ToolName:        "UteamupContractArchive",
				HTTPMethod:      "POST",
				RESTPath:        "by-guid/{contractGuid}/archive",
				RejectExtraArgs: true,
				Args:            []ArgDef{{Name: "contractGuid", Description: "Public contract GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name:            "restore",
				Description:     "Restore an archived contract to contract lists and pickers. Needs Contract.Delete",
				ToolName:        "UteamupContractRestore",
				HTTPMethod:      "POST",
				RESTPath:        "by-guid/{contractGuid}/restore",
				RejectExtraArgs: true,
				Args:            []ArgDef{{Name: "contractGuid", Description: "Public contract GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name:        "list-for-entity",
				Description: "List contracts linked to an inventory entity public GUID",
				ToolName:    "UteamupContractListForEntity",
				RESTPath:    "{entityType}/by-guid/{entityGuid}",
				HTTPMethod:  "GET",
				Args: []ArgDef{
					{Name: "entityType", Description: "asset, tool, part, or chemical", Required: true, Type: "string", AllowedValues: []string{"asset", "tool", "part", "chemical"}},
					{Name: "entityGuid", Description: "Inventory entity public GUID", Required: true, Type: "uuid"},
				},
			},
		},
	})
	Register(&Domain{
		Name:        "contractor",
		Aliases:     []string{"contractors"},
		Description: "View contractor profiles by public GUID",
		APIPath:     "/api/v1/contractor",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List contractor profiles",
				ToolName:    "UteamupContractorProfileList",
				MCPOnly:     true,
				Flags:       paginationFlags(),
			},
			{
				Name:        "get",
				Description: "Get a contractor profile by public GUID",
				ToolName:    "UteamupContractorProfileGet",
				RESTPath:    "profile/by-guid/{profileGuid}",
				HTTPMethod:  "GET",
				Args: []ArgDef{{
					Name:        "profileGuid",
					Description: "Contractor profile public GUID",
					Required:    true,
					Type:        "uuid",
				}},
			},
		},
	})
	Register(&Domain{
		Name:        "contractor-workorder",
		Description: "Assign contractors and review bids using public GUIDs",
		APIPath:     "/api/v1/contractor/assignments",
		Actions: []Action{
			{
				Name:        "assign",
				Description: "Assign a contractor from a GUID-only JSON model",
				ToolName:    "UteamupContractorAssign",
				MCPOnly:     true,
				Flags: []FlagDef{{
					Name:        "from-json",
					BodyName:    "model",
					Description: "JSON file containing workOrderGuid and contractorProfileGuid",
					Required:    true,
					Type:        "string",
					JSONFile:    true,
				}},
			},
			{
				Name:        "assignments",
				Description: "List assignments for a work order public GUID",
				ToolName:    "UteamupContractorAssignmentList",
				RESTPath:    "workorder/{workOrderGuid}",
				HTTPMethod:  "GET",
				Args: []ArgDef{{
					Name: "workOrderGuid", Description: "Work order public GUID", Required: true, Type: "uuid",
				}},
			},
			{
				Name:        "bids",
				Description: "List bids for a work order public GUID",
				ToolName:    "UteamupContractorBidList",
				RESTPath:    "workorder/{workOrderGuid}/bids",
				HTTPMethod:  "GET",
				Args: []ArgDef{{
					Name: "workOrderGuid", Description: "Work order public GUID", Required: true, Type: "uuid",
				}},
			},
			{
				Name:        "accept-bid",
				Description: "Accept a contractor bid by public GUID",
				ToolName:    "UteamupContractorBidAccept",
				RESTPath:    "bids/{bidGuid}/accept",
				HTTPMethod:  "POST",
				Args: []ArgDef{{
					Name: "bidGuid", Description: "Contractor bid public GUID", Required: true, Type: "uuid",
				}},
			},
		},
	})
	Register(&Domain{
		Name:        "labour-rate",
		Description: "Manage GUID-first labour rate rules and schedule modifiers",
		APIPath:     "/api/labourrate",
		Actions: []Action{
			{
				Name:        "list-rules",
				Description: "List labour rate rules",
				ToolName:    "UteamupLabourRateGetRules",
				RESTPath:    "rules",
				HTTPMethod:  "GET",
			},
			{
				Name:        "create-rule",
				Description: "Create a labour rate rule from JSON",
				ToolName:    "UteamupLabourRateCreateRule",
				RESTPath:    "rules",
				HTTPMethod:  "POST",
				Flags:       []FlagDef{jsonFlag()},
			},
			{
				Name:        "update-rule",
				Description: "Update a labour rate rule by public GUID",
				ToolName:    "UteamupLabourRateUpdateRule",
				RESTPath:    "rules/{ruleGuid}",
				HTTPMethod:  "PUT",
				Args: []ArgDef{{
					Name:        "ruleGuid",
					Description: "Labour rate rule public GUID",
					Required:    true,
					Type:        "string",
				}},
				Flags: []FlagDef{jsonFlag()},
			},
			{
				Name:        "delete-rule",
				Description: "Delete a labour rate rule by public GUID",
				ToolName:    "UteamupLabourRateDeleteRule",
				RESTPath:    "rules/{ruleGuid}",
				HTTPMethod:  "DELETE",
				Args: []ArgDef{{
					Name:        "ruleGuid",
					Description: "Labour rate rule public GUID",
					Required:    true,
					Type:        "string",
				}},
			},
			{
				Name:        "list-modifiers",
				Description: "List after-hours, call-out, holiday, and other rate modifiers",
				ToolName:    "UteamupLabourRateGetModifiers",
				RESTPath:    "modifiers",
				HTTPMethod:  "GET",
			},
			{
				Name:        "create-modifier",
				Description: "Create a labour rate modifier from JSON",
				ToolName:    "UteamupLabourRateCreateModifier",
				RESTPath:    "modifiers",
				HTTPMethod:  "POST",
				Flags:       []FlagDef{jsonFlag()},
			},
			{
				Name:        "update-modifier",
				Description: "Update a labour rate modifier by public GUID",
				ToolName:    "UteamupLabourRateUpdateModifier",
				RESTPath:    "modifiers/{modifierGuid}",
				HTTPMethod:  "PUT",
				Args: []ArgDef{{
					Name:        "modifierGuid",
					Description: "Labour rate modifier public GUID",
					Required:    true,
					Type:        "string",
				}},
				Flags: []FlagDef{jsonFlag()},
			},
			{
				Name:        "delete-modifier",
				Description: "Delete a labour rate modifier by public GUID",
				ToolName:    "UteamupLabourRateDeleteModifier",
				RESTPath:    "modifiers/{modifierGuid}",
				HTTPMethod:  "DELETE",
				Args: []ArgDef{{
					Name:        "modifierGuid",
					Description: "Labour rate modifier public GUID",
					Required:    true,
					Type:        "string",
				}},
			},
		},
	})
	Register(&Domain{Name: "rental-rate", Description: "Manage rental rates", Actions: crudActions("RentalRate")})
	// Same plural-controller mismatch as "contract" above: WarrantiesController serves
	// "/api/warranties", not the derived "/api/warranty".
	Register(&Domain{
		Name:        "warranty",
		Aliases:     []string{"warranties"},
		APIPath:     "/api/warranties",
		Description: "Manage warranties",
		Actions: append(withRecordArchive(crudActions("Warranty"), "warranty", "warranties", "Warranty.Delete"), warrantyFindMoney(), warrantyEvidence(), Action{
			Name:        "list-for-entity",
			Description: "List warranties linked to an inventory entity public GUID",
			ToolName:    "UteamupWarrantyListForEntity",
			RESTPath:    "{entityType}/by-guid/{entityGuid}",
			HTTPMethod:  "GET",
			Args: []ArgDef{
				{Name: "entityType", Description: "asset, tool, part, or chemical", Required: true, Type: "string", AllowedValues: []string{"asset", "tool", "part", "chemical"}},
				{Name: "entityGuid", Description: "Inventory entity public GUID", Required: true, Type: "uuid"},
			},
		}),
	})
	Register(&Domain{Name: "commission", Aliases: []string{"commissions"}, Description: "Manage commissions", Actions: crudActions("Commission")})
}
