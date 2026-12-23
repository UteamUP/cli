package registry

// Project planning domains: stages, output items, the budget summary, the
// risk register, deterministic insights (conflicts/portfolio), and the
// configurable cost budget thresholds.
//
// The project-scoped controllers route under /api/projects (plural — like
// ProjectCopilotController), NOT the /api/project base the `project` domain
// auto-derives, hence dedicated domains with an explicit APIPath;
// CostBudgetThresholdController is tenant-scoped under
// /api/costbudgetthresholds. The runtime in registry.go calls
// apiClient.CallREST(...), so action Name + RESTPath build the URL;
// positional arg names must literally match the `{placeholder}` tokens.
//
// REST surface (Guid-keyed):
//
//	GET    /api/projects/{projectGuid}/stages                       — list stages
//	GET    /api/projects/{projectGuid}/stages/{stageGuid}           — fetch one stage
//	POST   /api/projects/{projectGuid}/stages                       — create stage
//	PUT    /api/projects/{projectGuid}/stages/{stageGuid}           — full update (incl. status)
//	DELETE /api/projects/{projectGuid}/stages/{stageGuid}           — delete stage
//	POST   /api/projects/{projectGuid}/stages/{stageGuid}/advance   — advance past the stage gate
//	PUT    /api/projects/{projectGuid}/stages/reorder               — reorder (body: stageGuids)
//	PUT    /api/projects/{projectGuid}/stages/{stageGuid}/status    — status-only transition
//
//	GET    /api/projects/{projectGuid}/stages/{stageGuid}/criteria                  — list gate criteria
//	POST   /api/projects/{projectGuid}/stages/{stageGuid}/criteria                  — add a criterion
//	PUT    /api/projects/{projectGuid}/stages/{stageGuid}/criteria/{criterionGuid}  — full update
//	DELETE /api/projects/{projectGuid}/stages/{stageGuid}/criteria/{criterionGuid}  — delete criterion
//	PUT    /api/projects/{projectGuid}/stages/{stageGuid}/criteria/reorder          — reorder (body: criterionGuids)
//
//	GET    /api/projects/{projectGuid}/outputitems                    — list output items
//	GET    /api/projects/{projectGuid}/outputitems/{itemGuid}         — fetch one item
//	POST   /api/projects/{projectGuid}/outputitems                    — create item
//	PUT    /api/projects/{projectGuid}/outputitems/{itemGuid}         — full update
//	DELETE /api/projects/{projectGuid}/outputitems/{itemGuid}         — delete item
//	POST   /api/projects/{projectGuid}/outputitems/{itemGuid}/deliver — mark delivered
//
//	GET    /api/projects/{projectGuid}/bom                          — list BOM lines
//	GET    /api/projects/{projectGuid}/bom/{itemGuid}               — fetch one BOM line
//	POST   /api/projects/{projectGuid}/bom                          — create BOM line
//	PUT    /api/projects/{projectGuid}/bom/{itemGuid}              — full update
//	DELETE /api/projects/{projectGuid}/bom/{itemGuid}              — delete BOM line
//
//	GET    /api/projects/{projectGuid}/budget                       — budget summary
//
//	GET    /api/projects/{projectGuid}/risks                        — list risks (?status=)
//	GET    /api/projects/{projectGuid}/risks/{riskGuid}             — fetch one risk
//	POST   /api/projects/{projectGuid}/risks                        — create risk
//	PUT    /api/projects/{projectGuid}/risks/{riskGuid}             — full update (incl. status)
//	DELETE /api/projects/{projectGuid}/risks/{riskGuid}             — delete risk
//	PUT    /api/projects/{projectGuid}/risks/{riskGuid}/status      — status-only transition
//
//	GET    /api/projects/{projectGuid}/conflicts                    — PM scheduling conflicts
//	GET    /api/projects/portfolio                                  — cross-project portfolio (?page=&pageSize=&status=)
//
//	GET    /api/costbudgetthresholds                                — list thresholds
//	POST   /api/costbudgetthresholds                                — create threshold
//	PUT    /api/costbudgetthresholds/{thresholdGuid}                — full update
//	DELETE /api/costbudgetthresholds/{thresholdGuid}                — delete threshold
func init() {
	Register(&Domain{
		Name:        "project-stage",
		Aliases:     []string{"project-stages", "stages"},
		Description: "Manage project stages: gated phases with ordering, milestones, gate criteria, and status derived from their work orders",
		APIPath:     "/api/projects",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List the stages of a project in order",
				ToolName:    "UteamupProjectStageList",
				RESTPath:    "{projectGuid}/stages",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
			},
			{
				Name:        "get",
				Description: "Get a single project stage by GUID",
				ToolName:    "UteamupProjectStageGet",
				RESTPath:    "{projectGuid}/stages/{stageGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "create",
				Description: "Create a stage on a project",
				ToolName:    "UteamupProjectStageCreate",
				RESTPath:    "{projectGuid}/stages",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "name", Description: "Stage display name", Required: true, Type: "string"},
					{Name: "order", Description: "Ordering position (1 = first)", Required: true, Type: "int"},
					{Name: "gate-criteria-json", Description: "Deprecated and ignored on write — manage criteria with `ut project-stage add-criterion`", Type: "string"},
					{Name: "start-date", Description: "Optional planned start date (ISO 8601, e.g. 2026-07-01)", Type: "string"},
					{Name: "due-date", Description: "Optional planned due date / milestone (ISO 8601)", Type: "string"},
				},
			},
			{
				Name:        "update",
				Description: "Full update of a stage (PUT — supply every field you want kept)",
				ToolName:    "UteamupProjectStageUpdate",
				RESTPath:    "{projectGuid}/stages/{stageGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "name", Description: "Stage display name", Required: true, Type: "string"},
					{Name: "order", Description: "Ordering position (1 = first)", Required: true, Type: "int"},
					{Name: "status", Description: "Stage status: NotStarted, InProgress, Completed, Blocked, Skipped, or Cancelled", Required: true, Type: "string"},
					{Name: "gate-criteria-json", Description: "Deprecated and ignored on write — manage criteria with `ut project-stage update-criterion`", Type: "string"},
					{Name: "start-date", Description: "Optional planned start date (ISO 8601)", Type: "string"},
					{Name: "due-date", Description: "Optional planned due date / milestone (ISO 8601)", Type: "string"},
					{Name: "confirm-no-gate-criteria", Description: "Confirm completing a stage that has no gate criteria (needs status-reason; otherwise it fails with stage_completion_reason_required)", Type: "bool"},
					{Name: "confirm-skip", Description: "Confirm skipping the stage and leaving its gate unchecked (needs status-reason; otherwise it fails with stage_skip_reason_required)", Type: "bool"},
					{Name: "confirm-cancel", Description: "Confirm cancelling the stage and leaving its gate unchecked (needs status-reason; otherwise it fails with stage_cancel_reason_required)", Type: "bool"},
					{Name: "status-reason", Description: "Why the status changes, kept in the project history; required to complete a stage that has no gate criteria and to skip or cancel any stage (max 1000 characters)", Type: "string"},
				},
			},
			{
				Name:        "delete",
				Description: "Delete a stage from a project",
				ToolName:    "UteamupProjectStageDelete",
				RESTPath:    "{projectGuid}/stages/{stageGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "advance",
				Description: "Advance the project past this stage's gate (marks it complete and moves on)",
				ToolName:    "UteamupProjectStageAdvance",
				HTTPMethod:  "POST",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/advance",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "confirm-no-gate-criteria", Description: "Confirm completing a stage that has no gate criteria (needs status-reason; otherwise it fails with stage_completion_reason_required)", Type: "bool"},
					{Name: "status-reason", Description: "Why the status changes, kept in the project history; required to complete a stage that has no gate criteria (max 1000 characters)", Type: "string"},
				},
			},
			{
				Name:        "reorder",
				Description: "Reorder a project's stages — pass exactly the project's stage GUIDs in the desired order",
				ToolName:    "UteamupProjectStageReorder",
				HTTPMethod:  "PUT",
				RESTPath:    "{projectGuid}/stages/reorder",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "stage-guids", Description: "Stage GUIDs in the desired order (comma-separated or repeated)", Required: true, Type: "stringSlice"},
				},
			},
			{
				Name:        "set-status",
				Description: "Status-only transition for a stage (does not touch name/order/dates)",
				ToolName:    "UteamupProjectStageSetStatus",
				HTTPMethod:  "PUT",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/status",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "status", Description: "New status: NotStarted, InProgress, Completed, Blocked, Skipped, or Cancelled", Required: true, Type: "string"},
					{Name: "confirm-no-gate-criteria", Description: "Confirm completing a stage that has no gate criteria (needs status-reason; otherwise it fails with stage_completion_reason_required)", Type: "bool"},
					{Name: "confirm-skip", Description: "Confirm skipping the stage and leaving its gate unchecked (needs status-reason; otherwise it fails with stage_skip_reason_required)", Type: "bool"},
					{Name: "confirm-cancel", Description: "Confirm cancelling the stage and leaving its gate unchecked (needs status-reason; otherwise it fails with stage_cancel_reason_required)", Type: "bool"},
					{Name: "status-reason", Description: "Why the status changes, kept in the project history; required to complete a stage that has no gate criteria and to skip or cancel any stage (max 1000 characters)", Type: "string"},
				},
			},
			{
				Name:        "assign-workorder",
				Description: "Assign a work order to this stage; one on no project is adopted onto the project, one on a different project is refused",
				ToolName:    "UteamupProjectStageAssignWorkorder",
				HTTPMethod:  "PUT",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/workorders/{workorderGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
					{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "unassign-workorder",
				Description: "Remove a work order from this stage (clears its stage assignment)",
				ToolName:    "UteamupProjectStageUnassignWorkorder",
				HTTPMethod:  "DELETE",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/workorders/{workorderGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
					{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "criteria",
				Description: "List a stage's gate criteria — isMet true (met), false (unmet, blocks the gate), or null (never assessed, does not block)",
				ToolName:    "UteamupProjectStageCriteriaList",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/criteria",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "add-criterion",
				Description: "Add a gate criterion to a stage; pass --workorder-guid to have it met by a work order's completion instead of a checkbox",
				ToolName:    "UteamupProjectStageCriterionCreate",
				HTTPMethod:  "POST",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/criteria",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "label", Description: "What has to be true, e.g. 'Drawings approved'", Required: true, Type: "string"},
					{Name: "order", Description: "Position within the stage; omit or 0 to append", Type: "int"},
					{Name: "is-met", Description: "Met state for a hand-ticked criterion. Ignored when --workorder-guid is set", Type: "bool"},
					{Name: "workorder-guid", Description: "Optional work order that answers this criterion; it is then met only when that work order completes", Type: "string"},
				},
			},
			{
				Name:        "update-criterion",
				Description: "Full update of a gate criterion (PUT). Marking one met is refused while its linked work order is unfinished",
				ToolName:    "UteamupProjectStageCriterionUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/criteria/{criterionGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
					{Name: "criterionGuid", Description: "Criterion GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "label", Description: "What has to be true", Required: true, Type: "string"},
					{Name: "order", Description: "Position within the stage; omit or 0 to leave unchanged", Type: "int"},
					{Name: "is-met", Description: "Met state for a hand-ticked criterion", Type: "bool"},
					{Name: "workorder-guid", Description: "Work order that answers this criterion; pass an empty GUID to unlink it", Type: "string"},
				},
			},
			{
				Name:        "delete-criterion",
				Description: "Delete a gate criterion (the linked work order, if any, is left alone)",
				ToolName:    "UteamupProjectStageCriterionDelete",
				HTTPMethod:  "DELETE",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/criteria/{criterionGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
					{Name: "criterionGuid", Description: "Criterion GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "reorder-criteria",
				Description: "Reorder a stage's gate criteria — pass exactly the stage's criterion GUIDs in the desired order",
				ToolName:    "UteamupProjectStageCriteriaReorder",
				HTTPMethod:  "PUT",
				RESTPath:    "{projectGuid}/stages/{stageGuid}/criteria/reorder",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "stageGuid", Description: "Stage GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "criterion-guids", Description: "Criterion GUIDs in the desired order (comma-separated or repeated)", Required: true, Type: "stringSlice"},
				},
			},
		},
	})

	Register(&Domain{
		Name:        "project-output",
		Aliases:     []string{"project-outputs", "output-items"},
		Description: "Manage project output items (deliverables) with expected/actual quantities and delivery state",
		APIPath:     "/api/projects",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List the output items of a project",
				ToolName:    "UteamupProjectOutputItemList",
				RESTPath:    "{projectGuid}/outputitems",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
			},
			{
				Name:        "get",
				Description: "Get a single output item by GUID",
				ToolName:    "UteamupProjectOutputItemGet",
				RESTPath:    "{projectGuid}/outputitems/{itemGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "Output item GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "create",
				Description: "Create an output item on a project",
				ToolName:    "UteamupProjectOutputItemCreate",
				RESTPath:    "{projectGuid}/outputitems",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "description", Description: "Description of this output/deliverable", Required: true, Type: "string"},
					{Name: "expected-quantity", Description: "Expected quantity of this output", Required: true, Type: "float"},
					{Name: "customer-guid", Description: "Optional customer GUID to whom this output is delivered", Type: "string"},
				},
			},
			{
				Name:        "update",
				Description: "Full update of an output item (PUT — supply every field you want kept)",
				ToolName:    "UteamupProjectOutputItemUpdate",
				RESTPath:    "{projectGuid}/outputitems/{itemGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "Output item GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "description", Description: "Description of this output/deliverable", Required: true, Type: "string"},
					{Name: "expected-quantity", Description: "Expected quantity of this output", Required: true, Type: "float"},
					// Defaults keep the PUT body deterministic: an omitted flag still
					// sends 0.0 / false, matching the backend's non-nullable DTO fields.
					{Name: "actual-quantity", Description: "Actual quantity produced/delivered so far", Default: 0.0, Type: "float"},
					{Name: "is-delivered", Description: "Whether this output has been fully delivered", Default: false, Type: "bool"},
					{Name: "customer-guid", Description: "Optional customer GUID to whom this output is delivered", Type: "string"},
				},
			},
			{
				Name:        "delete",
				Description: "Delete an output item from a project",
				ToolName:    "UteamupProjectOutputItemDelete",
				RESTPath:    "{projectGuid}/outputitems/{itemGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "Output item GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "deliver",
				Description: "Mark an output item as delivered (optionally recording the final quantity)",
				ToolName:    "UteamupProjectOutputItemDeliver",
				HTTPMethod:  "POST",
				RESTPath:    "{projectGuid}/outputitems/{itemGuid}/deliver",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "Output item GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					// No Default on purpose: when omitted the field stays out of the
					// body and the backend keeps the current actual quantity.
					{Name: "actual-quantity", Description: "Optional final delivered quantity; when omitted the current actual quantity is kept", Type: "float"},
				},
			},
		},
	})

	Register(&Domain{
		Name:        "project-budget",
		Aliases:     []string{"budget"},
		Description: "Project budget summary: budget, estimated cost, computed actual cost, variance, utilisation",
		APIPath:     "/api/projects",
		Actions: []Action{
			{
				Name:        "get",
				Description: "Get the budget summary for a project",
				ToolName:    "UteamupProjectBudgetGet",
				RESTPath:    "{projectGuid}/budget",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
			},
		},
	})

	Register(&Domain{
		Name:        "project-risk",
		Aliases:     []string{"project-risks", "risks"},
		Description: "Manage the project risk register: probability/impact scored risks with mitigation plans and status transitions",
		APIPath:     "/api/projects",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List the risks of a project sorted by score descending, optionally filtered by status",
				ToolName:    "UteamupProjectRiskList",
				RESTPath:    "{projectGuid}/risks",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "status", Description: "Optional status filter: Open, Mitigating, Accepted, or Closed", Type: "string"},
				},
			},
			{
				Name:        "get",
				Description: "Get a single project risk by GUID",
				ToolName:    "UteamupProjectRiskGet",
				RESTPath:    "{projectGuid}/risks/{riskGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "create",
				Description: "Create a risk on a project's risk register",
				ToolName:    "UteamupProjectRiskCreate",
				RESTPath:    "{projectGuid}/risks",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "title", Description: "Short title of the risk", Required: true, Type: "string"},
					{Name: "description", Description: "Optional longer description of the risk", Type: "string"},
					{Name: "category", Description: "Risk category: Technical, Schedule, Cost, Resource, Safety, External, or Other (backend defaults to Other when omitted)", Type: "string"},
					{Name: "probability", Description: "Probability of occurrence (1 = rare … 5 = almost certain)", Required: true, Type: "int"},
					{Name: "impact", Description: "Impact when it occurs (1 = negligible … 5 = severe)", Required: true, Type: "int"},
					{Name: "mitigation-plan", Description: "Optional plan for mitigating this risk", Type: "string"},
					{Name: "owner-guid", Description: "Optional risk owner (user's external GUID)", Type: "string"},
					{Name: "review-date", Description: "Optional next review date (ISO 8601, e.g. 2026-08-01)", Type: "string"},
				},
			},
			{
				Name:        "update",
				Description: "Full update of a risk (PUT — supply every field you want kept)",
				ToolName:    "UteamupProjectRiskUpdate",
				RESTPath:    "{projectGuid}/risks/{riskGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
				},
				// PUT binds ProjectRiskUpdateModel : ProjectRiskCreateModel — title,
				// probability, impact, status AND category are required so a full
				// update never silently resets a field (an omitted category falls
				// back to the backend initializer "Other").
				Flags: []FlagDef{
					{Name: "title", Description: "Short title of the risk", Required: true, Type: "string"},
					{Name: "description", Description: "Optional longer description of the risk", Type: "string"},
					{Name: "category", Description: "Risk category: Technical, Schedule, Cost, Resource, Safety, External, or Other", Required: true, Type: "string"},
					{Name: "probability", Description: "Probability of occurrence (1 = rare … 5 = almost certain)", Required: true, Type: "int"},
					{Name: "impact", Description: "Impact when it occurs (1 = negligible … 5 = severe)", Required: true, Type: "int"},
					{Name: "status", Description: "Risk status: Open, Mitigating, Accepted, or Closed", Required: true, Type: "string"},
					{Name: "mitigation-plan", Description: "Optional plan for mitigating this risk", Type: "string"},
					{Name: "owner-guid", Description: "Optional risk owner (user's external GUID)", Type: "string"},
					{Name: "review-date", Description: "Optional next review date (ISO 8601)", Type: "string"},
				},
			},
			{
				Name:        "delete",
				Description: "Delete a risk from a project's risk register",
				ToolName:    "UteamupProjectRiskDelete",
				RESTPath:    "{projectGuid}/risks/{riskGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "set-status",
				Description: "Status-only transition for a risk (does not touch title/scores/plan)",
				ToolName:    "UteamupProjectRiskSetStatus",
				HTTPMethod:  "PUT",
				RESTPath:    "{projectGuid}/risks/{riskGuid}/status",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "status", Description: "New status: Open, Mitigating, Accepted, or Closed", Required: true, Type: "string"},
				},
			},
			{
				Name:        "list-workorders",
				Description: "List the work orders linked to this risk as mitigation actions",
				ToolName:    "UteamupProjectRiskListWorkorders",
				RESTPath:    "{projectGuid}/risks/{riskGuid}/workorders",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "link-workorder",
				Description: "Link a work order to this risk as a mitigation action (idempotent; the work order must already belong to the project)",
				ToolName:    "UteamupProjectRiskLinkWorkorder",
				HTTPMethod:  "POST",
				RESTPath:    "{projectGuid}/risks/{riskGuid}/workorders/{workorderGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
					{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "unlink-workorder",
				Description: "Remove a work order link from this risk",
				ToolName:    "UteamupProjectRiskUnlinkWorkorder",
				HTTPMethod:  "DELETE",
				RESTPath:    "{projectGuid}/risks/{riskGuid}/workorders/{workorderGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "riskGuid", Description: "Risk GUID", Required: true, Type: "string"},
					{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "string"},
				},
			},
		},
	})

	Register(&Domain{
		Name:        "project-insights",
		Aliases:     []string{"insights"},
		Description: "Deterministic project insights: PM scheduling conflicts and the cross-project portfolio overview (no AI, no credits)",
		APIPath:     "/api/projects",
		Actions: []Action{
			{
				Name:        "conflicts",
				Description: "Scheduling conflicts between the project's open workorders and open PM workorders outside the project",
				ToolName:    "UteamupProjectGetConflicts",
				RESTPath:    "{projectGuid}/conflicts",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
			},
			{
				Name:        "portfolio",
				Description: "Paginated portfolio overview of the tenant's non-template projects, sorted by schedule risk descending",
				ToolName:    "UteamupProjectGetPortfolio",
				RESTPath:    "portfolio",
				Flags: append(paginationFlags(),
					FlagDef{Name: "status", Description: "Optional project status filter (0=Planning, 1=Active, 2=OnHold, 3=Completed, 4=Cancelled)", Type: "int"},
					FlagDef{Name: "search", Description: "Search project name, code or owner across every page", Type: "string"},
					FlagDef{Name: "sort-by", Description: "scheduleRisk, name, endDate, budgetBurn or priority", Default: "scheduleRisk", Type: "string"},
					FlagDef{Name: "sort-descending", Description: "Sort descending", Default: true, Type: "bool"},
					FlagDef{Name: "owner-guid", Description: "Filter by project owner GUID", Type: "string"},
					FlagDef{Name: "priority", Description: "Optional project priority", Type: "int"},
					FlagDef{Name: "overdue-only", Description: "Only unfinished projects past their end date", Type: "bool"},
				),
			},
		},
	})

	Register(&Domain{
		Name:        "cost-budget-threshold",
		Aliases:     []string{"cost-budget-thresholds", "budget-thresholds"},
		Description: "Configurable budget alert thresholds (Project and Workorder) consumed by the nightly cost rollup",
		APIPath:     "/api/costbudgetthresholds",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List the tenant's budget thresholds",
				ToolName:    "UteamupCostBudgetThresholdList",
			},
			{
				Name:        "create",
				Description: "Create a budget threshold",
				ToolName:    "UteamupCostBudgetThresholdCreate",
				Flags: []FlagDef{
					{Name: "name", Description: "Display name (e.g. \"80% Warning\")", Required: true, Type: "string"},
					// Defaults mirror the backend DTO initializers, so an omitted flag
					// sends the same value the backend would have applied anyway.
					{Name: "entity-type", Description: "Entity type the threshold applies to: Project or Workorder", Default: "Project", Type: "string"},
					{Name: "threshold-percentage", Description: "Threshold percentage of budget, 1–1000 (e.g. 80 for 80%)", Required: true, Type: "float"},
					{Name: "severity", Description: "Notification severity when triggered: Info, Warning, or Critical", Default: "Warning", Type: "string"},
					{Name: "is-active", Description: "Whether this threshold is active", Default: true, Type: "bool"},
				},
			},
			{
				Name:        "update",
				Description: "Full update of a budget threshold (PUT — supply every field you want kept)",
				ToolName:    "UteamupCostBudgetThresholdUpdate",
				RESTPath:    "{thresholdGuid}",
				Args:        []ArgDef{{Name: "thresholdGuid", Description: "Threshold GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "name", Description: "Display name (e.g. \"80% Warning\")", Required: true, Type: "string"},
					{Name: "entity-type", Description: "Entity type the threshold applies to: Project or Workorder", Default: "Project", Type: "string"},
					{Name: "threshold-percentage", Description: "Threshold percentage of budget, 1–1000 (e.g. 80 for 80%)", Required: true, Type: "float"},
					{Name: "severity", Description: "Notification severity when triggered: Info, Warning, or Critical", Default: "Warning", Type: "string"},
					{Name: "is-active", Description: "Whether this threshold is active", Default: true, Type: "bool"},
				},
			},
			{
				Name:        "delete",
				Description: "Delete a budget threshold",
				ToolName:    "UteamupCostBudgetThresholdDelete",
				RESTPath:    "{thresholdGuid}",
				Args:        []ArgDef{{Name: "thresholdGuid", Description: "Threshold GUID", Required: true, Type: "string"}},
			},
		},
	})

	Register(&Domain{
		Name:        "project-bom",
		Aliases:     []string{"project-boms", "bom"},
		Description: "Manage a project's bill of materials: planned resource lines (StockItem/Chemical/Part/Tool/Asset) with required/actual quantities and consumption state",
		APIPath:     "/api/projects",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List the BOM lines of a project",
				ToolName:    "UteamupProjectBomList",
				RESTPath:    "{projectGuid}/bom",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
			},
			{
				Name:        "get",
				Description: "Get a single BOM line by GUID",
				ToolName:    "UteamupProjectBomGet",
				RESTPath:    "{projectGuid}/bom/{itemGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "BOM line GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "create",
				Description: "Create a BOM line on a project",
				ToolName:    "UteamupProjectBomCreate",
				RESTPath:    "{projectGuid}/bom",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "item-type", Description: "Item type: StockItem, Chemical, Part, Tool, or Asset", Required: true, Type: "string"},
					{Name: "item-guid", Description: "External GUID of the referenced catalog item (of the matching item type)", Required: true, Type: "string"},
					{Name: "quantity-required", Description: "Quantity of this item required for the project", Required: true, Type: "float"},
					{Name: "project-stage-guid", BodyName: "projectStageGuid", Description: "Optional stage GUID of this same project the material is needed for", Type: "uuid"},
					{Name: "needed-date", BodyName: "neededDate", Description: "Optional YYYY-MM-DD the material must be on site", Type: "string"},
				},
			},
			{
				Name:        "update",
				Description: "Edit a material plan; read the line first and retain its item identity and recorded stock usage",
				ToolName:    "UteamupProjectBomUpdate",
				RESTPath:    "{projectGuid}/bom/{itemGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "BOM line GUID", Required: true, Type: "string"},
				},
				// PUT binds ProjectBomItemUpdateModel : ProjectBomItemCreateModel —
				// itemType, itemGuid and quantityRequired are required on the create
				// base, so a full update must send them. quantityActual/isConsumed
				// carry defaults matching the backend's non-nullable DTO fields, so an
				// omitted flag still sends 0.0 / false rather than dropping the field.
				Flags: []FlagDef{
					{Name: "item-type", Description: "Item type: StockItem, Chemical, Part, Tool, or Asset", Required: true, Type: "string"},
					{Name: "item-guid", Description: "External GUID of the referenced catalog item (of the matching item type)", Required: true, Type: "string"},
					{Name: "quantity-required", Description: "Quantity of this item required for the project", Required: true, Type: "float"},
					{Name: "quantity-actual", Description: "Current recorded stock usage (copy from get); manually editable only for Asset allocations", Default: 0.0, Type: "float"},
					{Name: "is-consumed", Description: "Advisory only; completion is derived from actual and required quantities", Default: false, Type: "bool"},
					{Name: "project-stage-guid", BodyName: "projectStageGuid", Description: "Optional stage GUID of this same project; omitted clears the stage", Type: "uuid"},
					{Name: "needed-date", BodyName: "neededDate", Description: "Optional YYYY-MM-DD the material must be on site; omitted clears it", Type: "string"},
				},
			},
			{
				Name:        "delete",
				Description: "Delete an unused BOM line; lines with usage, reservation history or assigned units are retained",
				ToolName:    "UteamupProjectBomDelete",
				RESTPath:    "{projectGuid}/bom/{itemGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "string"},
					{Name: "itemGuid", Description: "BOM line GUID", Required: true, Type: "string"},
				},
			},
		},
	})
}
