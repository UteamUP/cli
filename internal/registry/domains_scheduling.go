package registry

func init() {
	scheduleActions := crudActions("Schedule")
	scheduleActions = append(scheduleActions, Action{
		Name:        "my",
		Description: "Read the authenticated user's schedule for a bounded date range",
		ToolName:    "UteamupScheduleGetMySchedule",
		HTTPMethod:  "GET",
		RESTPath:    "me",
		Flags: []FlagDef{
			{Name: "start-date", BodyName: "startDate", Description: "Inclusive start date (YYYY-MM-DD)", Required: true, Type: "string"},
			{Name: "end-date", BodyName: "endDate", Description: "Inclusive end date (YYYY-MM-DD)", Required: true, Type: "string"},
		},
	})
	Register(&Domain{
		Name:        "schedule",
		Aliases:     []string{"schedules"},
		Description: "Manage schedules",
		APIPath:     "/api/schedule",
		Actions:     scheduleActions,
	})
	Register(&Domain{
		Name:        "schedule-assignment",
		Description: "Manage schedule assignments",
		APIPath:     "/api/scheduleassignment",
		Actions: []Action{
			{
				Name:        "week",
				Description: "Read a weekly schedule using an optional team GUID",
				ToolName:    "UteamupScheduleAssignmentGetWeekByGuid",
				HTTPMethod:  "GET",
				RESTPath:    "week",
				Flags: []FlagDef{
					{Name: "week-start", Description: "UTC start date of the week", Required: true, Type: "string"},
					{Name: "team-guid", Description: "Optional tenant-scoped team GUID", Type: "string"},
				},
			},
			{
				Name:        "workorder-options",
				Description: "Rank qualified and available technicians for a workorder window",
				ToolName:    "UteamupScheduleAssignmentGetWorkorderOptions",
				// The ranked technician options exist only as an MCP tool.
				MCPOnly: true,
				Args: []ArgDef{
					{Name: "workorderGuid", Description: "Workorder GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "planned-start-utc", Description: "Planned UTC start", Required: true, Type: "string"},
					{Name: "planned-end-utc", Description: "Planned UTC end", Required: true, Type: "string"},
				},
			},
			{
				Name:              "create-by-guid",
				Description:       "Create a revalidated GUID-based workorder assignment",
				ToolName:          "UteamupScheduleAssignmentCreateByGuid",
				UseDomainBasePath: true,
				HTTPMethod:        "POST",
				Args: []ArgDef{
					{Name: "workorderGuid", Description: "Workorder GUID", Required: true, Type: "uuid"},
					{Name: "technicianGuid", Description: "Technician user GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "planned-start-utc", BodyName: "scheduledStart", Description: "Planned UTC start", Required: true, Type: "string"},
					{Name: "planned-end-utc", BodyName: "scheduledEnd", Description: "Planned UTC end", Required: true, Type: "string"},
				},
			},
			{
				Name:        "move",
				Description: "Move or reassign a booking by assignment GUID",
				ToolName:    "UteamupScheduleAssignmentMoveByGuid",
				HTTPMethod:  "PUT",
				RESTPath:    "{assignmentGuid}/move",
				Args: []ArgDef{
					{Name: "assignmentGuid", Description: "Schedule assignment GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "new-scheduled-start", Description: "New UTC booking start", Required: true, Type: "string"},
					{Name: "new-scheduled-end", Description: "New UTC booking end", Required: true, Type: "string"},
					{Name: "new-technician-guid", Description: "Optional tenant-member GUID receiving the booking", Type: "string"},
				},
			},
			{
				Name:        "status",
				Description: "Change a booking lifecycle status by assignment GUID",
				ToolName:    "UteamupScheduleAssignmentUpdateStatusByGuid",
				HTTPMethod:  "PUT",
				RESTPath:    "{assignmentGuid}/status",
				Args: []ArgDef{
					{Name: "assignmentGuid", Description: "Schedule assignment GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "status", Description: "scheduled, inTransit, onSite, inProgress, completed, interrupted, cancelled, or onHold", Required: true, Type: "string"},
				},
			},
			{
				Name:        "cancel",
				Description: "Cancel a booking by assignment GUID",
				ToolName:    "UteamupScheduleAssignmentCancelByGuid",
				HTTPMethod:  "DELETE",
				RESTPath:    "{assignmentGuid}",
				Args: []ArgDef{
					{Name: "assignmentGuid", Description: "Schedule assignment GUID", Required: true, Type: "uuid"},
				},
			},
		},
	})
	Register(&Domain{
		Name:        "shift",
		Aliases:     []string{"shifts"},
		Description: "Manage shifts",
		Actions: withReferenceArchive([]Action{
			{Name: "list", Description: "List shifts", ToolName: "UteamupShiftList", Flags: paginationFlags()},
			{Name: "get", Description: "Get a shift by GUID", ToolName: "UteamupShiftGetByGuid", Args: []ArgDef{{Name: "shiftGuid", Description: "Shift GUID", Required: true, Type: "uuid"}}, RESTPath: "by-guid/{shiftGuid}"},
			{Name: "create", Description: "Create a shift", ToolName: "UteamupShiftCreate", Flags: []FlagDef{jsonFlag()}},
			{Name: "update", Description: "Update a shift by GUID", ToolName: "UteamupShiftUpdate", Args: externalGUIDArg(), RESTPath: "by-guid/{externalGuid}", Flags: []FlagDef{jsonFlag()}},
			{Name: "delete", Description: "Delete a shift by GUID", ToolName: "UteamupShiftDelete", Args: externalGUIDArg(), RESTPath: "by-guid/{externalGuid}"},
			{Name: "pattern-list", Description: "List shift patterns by shift GUID", ToolName: "UteamupShiftPatternListByShift", HTTPMethod: "GET", RESTPath: "by-guid/{shiftGuid}/patterns", Args: []ArgDef{{Name: "shiftGuid", Description: "Shift GUID", Required: true, Type: "string"}}},
			{Name: "pattern-get", Description: "Get a shift pattern by GUID", ToolName: "UteamupShiftPatternGet", HTTPMethod: "GET", RESTPath: "patterns/by-guid/{patternGuid}", Args: []ArgDef{{Name: "patternGuid", Description: "Shift pattern GUID", Required: true, Type: "string"}}},
			{Name: "pattern-update", Description: "Update a shift pattern by GUID", ToolName: "UteamupShiftPatternUpdate", HTTPMethod: "PUT", RESTPath: "patterns/by-guid/{patternGuid}", Args: []ArgDef{{Name: "patternGuid", Description: "Shift pattern GUID", Required: true, Type: "string"}}, Flags: []FlagDef{jsonFlag()}},
			{Name: "pattern-delete", Description: "Delete a shift pattern by GUID", ToolName: "UteamupShiftPatternDelete", HTTPMethod: "DELETE", RESTPath: "patterns/by-guid/{patternGuid}", Args: []ArgDef{{Name: "patternGuid", Description: "Shift pattern GUID", Required: true, Type: "string"}}},
		}, "shift", "shifts", "Shift.Delete"),
	})
	Register(&Domain{Name: "shift-instance", Description: "Manage shift instances", Actions: []Action{
		{Name: "range", Description: "Get shift instances in a date range", ToolName: "UteamupShiftInstanceGetByRange", HTTPMethod: "GET", RESTPath: "range", Flags: []FlagDef{{Name: "date-from", Description: "Start date", Required: true, Type: "string"}, {Name: "date-to", Description: "End date", Required: true, Type: "string"}, {Name: "shift-guid", Description: "Optional shift GUID", Type: "string"}}},
		{Name: "get", Description: "Get a shift instance by GUID", ToolName: "UteamupShiftInstanceGet", Args: []ArgDef{{Name: "instanceGuid", Description: "Shift instance GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{instanceGuid}"},
		{Name: "create", Description: "Create a shift instance", ToolName: "UteamupShiftInstanceCreate", Flags: []FlagDef{jsonFlag()}},
		{Name: "update", Description: "Update a shift instance by GUID", ToolName: "UteamupShiftInstanceUpdate", Args: []ArgDef{{Name: "instanceGuid", Description: "Shift instance GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{instanceGuid}", Flags: []FlagDef{jsonFlag()}},
		{Name: "delete", Description: "Delete a shift instance by GUID", ToolName: "UteamupShiftInstanceDelete", Args: []ArgDef{{Name: "instanceGuid", Description: "Shift instance GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{instanceGuid}"},
		{Name: "generate", Description: "Generate shift instances", ToolName: "UteamupShiftInstanceGenerate", HTTPMethod: "POST", RESTPath: "generate", Flags: []FlagDef{jsonFlag()}},
		{Name: "approve", Description: "Approve a shift instance by GUID", ToolName: "UteamupShiftInstanceApprove", HTTPMethod: "PUT", Args: []ArgDef{{Name: "instanceGuid", Description: "Shift instance GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{instanceGuid}/approve"},
		{Name: "status", Description: "Set shift instance status by GUID", ToolName: "UteamupShiftInstanceSetStatus", HTTPMethod: "PUT", Args: []ArgDef{{Name: "instanceGuid", Description: "Shift instance GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{instanceGuid}/status", Flags: []FlagDef{{Name: "status", Description: "New status", Required: true, Type: "string"}}},
	}})
	Register(&Domain{Name: "shift-request", Description: "Manage shift requests", Actions: []Action{
		{Name: "mine", Description: "List my shift and leave requests", ToolName: "UteamupShiftRequestMine", HTTPMethod: "GET", RESTPath: "mine"},
		{Name: "incoming", Description: "List swap and offer requests awaiting my response", ToolName: "UteamupShiftRequestIncoming", HTTPMethod: "GET", RESTPath: "mine/counterpart"},
		{Name: "respond", Description: "Accept or decline a request affecting my shift", ToolName: "UteamupShiftRequestRespondCounterpart", HTTPMethod: "PUT", RESTPath: "mine/counterpart/by-guid/{requestGuid}/respond", Args: []ArgDef{{Name: "requestGuid", Description: "Shift request GUID", Required: true, Type: "uuid"}}, Flags: []FlagDef{{Name: "accept", Description: "Explicitly accept (true) or decline (false)", Required: true, Type: "bool"}}},
		{Name: "withdraw-mine", Description: "Withdraw my pending request using its latest concurrency token", ToolName: "UteamupShiftRequestWithdrawMine", HTTPMethod: "DELETE", RESTPath: "mine/by-guid/{requestGuid}", Args: []ArgDef{{Name: "requestGuid", Description: "Shift request GUID", Required: true, Type: "uuid"}}, Flags: []FlagDef{{Name: "concurrency-token", BodyName: "concurrencyToken", QueryName: "concurrencyToken", Description: "Token from the latest request read", Required: true, Type: "string"}}},

		{Name: "list", Description: "List shift requests", ToolName: "UteamupShiftRequestList"},
		{Name: "get", Description: "Get a shift request by GUID", ToolName: "UteamupShiftRequestGet", Args: []ArgDef{{Name: "requestGuid", Description: "Shift request GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{requestGuid}"},
		{Name: "create", Description: "Create a shift request", ToolName: "UteamupShiftRequestCreate", Flags: []FlagDef{{Name: "idempotency-key", Description: "Client-generated GUID reused only when retrying the same request", Required: true, Type: "string"}, jsonFlag()}},
		{Name: "approve", Description: "Approve a shift request by GUID", ToolName: "UteamupShiftRequestApprove", HTTPMethod: "PUT", Args: []ArgDef{{Name: "requestGuid", Description: "Shift request GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{requestGuid}/approve", Flags: []FlagDef{{Name: "concurrency-token", Description: "Concurrency token returned by the latest read", Required: true, Type: "string"}, {Name: "review-notes", Description: "Optional review notes", Type: "string"}}},
		{Name: "deny", Description: "Deny a shift request by GUID", ToolName: "UteamupShiftRequestDeny", HTTPMethod: "PUT", Args: []ArgDef{{Name: "requestGuid", Description: "Shift request GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{requestGuid}/deny", Flags: []FlagDef{{Name: "concurrency-token", Description: "Concurrency token returned by the latest read", Required: true, Type: "string"}, {Name: "review-notes", Description: "Optional review notes", Type: "string"}}},
		{Name: "withdraw", Description: "Withdraw a shift request by GUID", ToolName: "UteamupShiftRequestWithdraw", HTTPMethod: "DELETE", Args: []ArgDef{{Name: "requestGuid", Description: "Shift request GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{requestGuid}", Flags: []FlagDef{{Name: "concurrency-token", Description: "Concurrency token returned by the latest read", Required: true, Type: "string"}}},
	}})
	Register(&Domain{Name: "shift-assignment", Description: "Manage shift user assignments", APIPath: "/api/shiftuserassignment", Actions: []Action{
		{Name: "mine", Description: "List my published roster and history", ToolName: "UteamupShiftUserAssignmentMine", HTTPMethod: "GET", RESTPath: "me/range", Flags: []FlagDef{{Name: "date-from", BodyName: "dateFrom", QueryName: "dateFrom", Description: "Optional first calendar date", Type: "string"}, {Name: "date-to", BodyName: "dateTo", QueryName: "dateTo", Description: "Optional last calendar date", Type: "string"}}},
		{Name: "confirm-mine", Description: "Confirm my assigned shift or accept my offer", ToolName: "UteamupShiftUserAssignmentConfirmMine", HTTPMethod: "PUT", RESTPath: "me/by-guid/{assignmentGuid}/confirm", Args: []ArgDef{{Name: "assignmentGuid", Description: "My assignment GUID", Required: true, Type: "uuid"}}},
		{Name: "decline-mine", Description: "Decline my optional shift offer", ToolName: "UteamupShiftUserAssignmentDeclineMine", HTTPMethod: "PUT", RESTPath: "me/by-guid/{assignmentGuid}/decline", Args: []ArgDef{{Name: "assignmentGuid", Description: "My assignment GUID", Required: true, Type: "uuid"}}, Flags: []FlagDef{{Name: "reason", Description: "Optional reason for declining", Type: "string"}}},
		{Name: "self-assign", Description: "Claim an eligible published shift where direct self-assignment is enabled", ToolName: "UteamupShiftUserAssignmentSelfAssign", HTTPMethod: "POST", RESTPath: "me/self-assign", Flags: []FlagDef{{Name: "shift-instance-guid", BodyName: "shiftInstanceGuid", Description: "Published shift occurrence GUID", Required: true, Type: "uuid"}, {Name: "workforce-group-guid", BodyName: "workforceGroupGuid", Description: "Workforce group GUID", Required: true, Type: "uuid"}}},

		{Name: "instance", Description: "List assignments for a shift instance by GUID", ToolName: "UteamupShiftUserAssignmentGetByInstance", HTTPMethod: "GET", Args: []ArgDef{{Name: "instanceGuid", Description: "Shift instance GUID", Required: true, Type: "string"}}, RESTPath: "instance/by-guid/{instanceGuid}"},
		{Name: "user-date", Description: "Get a user's shift assignment for a date", ToolName: "UteamupShiftUserAssignmentGetByUserAndDate", HTTPMethod: "GET", RESTPath: "user/by-guid/{userGuid}/date/{date}", Args: []ArgDef{{Name: "userGuid", Description: "Worker public GUID", Required: true, Type: "uuid"}, {Name: "date", Description: "Date", Required: true, Type: "string"}}},
		{Name: "create", Description: "Create a shift user assignment", ToolName: "UteamupShiftUserAssignmentCreate", Flags: []FlagDef{jsonFlag()}},
		{Name: "update", Description: "Update a shift user assignment by GUID", ToolName: "UteamupShiftUserAssignmentUpdate", Args: []ArgDef{{Name: "assignmentGuid", Description: "Shift user assignment GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{assignmentGuid}", Flags: []FlagDef{jsonFlag()}},
		{Name: "delete", Description: "Delete a shift user assignment by GUID", ToolName: "UteamupShiftUserAssignmentDelete", Args: []ArgDef{{Name: "assignmentGuid", Description: "Shift user assignment GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{assignmentGuid}"},
		{Name: "unavailable", Description: "Mark a shift user assignment unavailable by GUID", ToolName: "UteamupShiftUserAssignmentMarkUnavailable", HTTPMethod: "PUT", Args: []ArgDef{{Name: "assignmentGuid", Description: "Shift user assignment GUID", Required: true, Type: "string"}}, RESTPath: "by-guid/{assignmentGuid}/unavailable", Flags: []FlagDef{{Name: "reason", Description: "Optional reason for unavailability", Type: "string"}}},
	}})
	shiftHandoverActions := []Action{
		{Name: "creation-options", Description: "Find active shifts and eligible handover recipients by name", ToolName: "UteamupShiftHandoverGetCreateOptions",
			HTTPMethod: "GET", RESTPath: "creation-options", Flags: []FlagDef{
				{Name: "kind", Description: "0 for shifts, 1 for incoming operators", Required: true, Type: "int"},
				{Name: "search", Description: "Display-name search, maximum 100 characters", Type: "string"},
				{Name: "selected-guid", BodyName: "selectedGuid", Description: "Exact public GUID to resolve", Type: "uuid"},
				{Name: "page", Default: 1, Description: "Page number, maximum 100000", Type: "int"},
				{Name: "page-size", BodyName: "pageSize", Default: 25, Description: "Items per page, maximum 100", Type: "int"},
			}},
		{Name: "list", Description: "Search tenant handovers with pagination", ToolName: "UteamupShiftHandoverSearch",
			HTTPMethod: "POST", RESTPath: "search", Flags: []FlagDef{
				{Name: "page", Short: "p", Description: "Page number", Default: 1, Type: "int"},
				{Name: "page-size", Short: "s", BodyName: "pageSize", Description: "Items per page, maximum 200", Default: 25, Type: "int"},
				{Name: "search", BodyName: "searchTerm", Description: "Search handover notes", Type: "string"},
				{Name: "status", Description: "draft, submitted, reviewed, accepted, rejected, completed, or archived", Type: "string"},
				{Name: "shift-guid", BodyName: "shiftGuid", Description: "Optional public shift GUID", Type: "uuid"},
				{Name: "operator-guid", BodyName: "operatorGuid", Description: "Filter incoming or outgoing worker by public GUID", Type: "uuid"},
			}},
		{Name: "get", Description: "Read a handover by its public GUID", ToolName: "UteamupShiftHandoverGet",
			HTTPMethod: "GET", RESTPath: "by-guid/{handoverGuid}", Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			}},
		{Name: "create", Description: "Create a handover with optional incoming operator assignment", ToolName: "UteamupShiftHandoverCreate",
			HTTPMethod: "POST", UseDomainBasePath: true, Flags: []FlagDef{jsonFlag()}},
	}
	shiftHandoverActions = append(shiftHandoverActions, Action{
		Name:        "previous",
		Description: "Get the previous handover for a shift by shift GUID",
		ToolName:    "UteamupShiftHandoverGetPrevious",
		HTTPMethod:  "GET",
		RESTPath:    "previous/by-guid/{shiftGuid}",
		Args:        []ArgDef{{Name: "shiftGuid", Description: "Shift GUID", Required: true, Type: "string"}},
	})
	shiftHandoverActions = append(shiftHandoverActions, Action{
		Name:        "generate-summary",
		Description: "Write an AI summary for a draft handover (uses AI credits; never submits). It is saved on the handover unless you add --save-draft=false.",
		ToolName:    "UteamupShiftHandoverGenerateSummary",
		HTTPMethod:  "POST",
		RESTPath:    "by-guid/{handoverGuid}/generate-summary",
		Args:        []ArgDef{{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "string"}},
		Flags: []FlagDef{
			{Name: "language", Description: "Response language code", Default: "en", Type: "string"},
			{Name: "summary-type", Description: "brief, detailed, or technical", Default: "detailed", Type: "string", BodyName: "summaryType"},
			{Name: "save-draft", BodyName: "saveDraft", Description: "Save the text on the handover. With false you only get the text: read it, then save it with shift-handover update. When left out, the server saves it.", Type: "bool"},
		},
	})
	shiftHandoverActions = append(shiftHandoverActions,
		Action{
			Name:        "update",
			Description: "Update a reviewed draft and retain its content history",
			ToolName:    "UteamupShiftHandoverUpdate",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append(handoverMutationFlags(),
				FlagDef{Name: "summary", Description: "Updated shift notes; an empty value clears them", Type: "string"},
				FlagDef{Name: "overall-assessment", BodyName: "overallAssessment", Description: "normal, minorIssues, majorIssues, or emergency", Type: "string"},
				FlagDef{Name: "incoming-operator-guid", BodyName: "incomingOperatorGuid", Description: "Active tenant worker ApplicationUser.ExternalGuid", Type: "uuid"},
			),
		},
		Action{
			Name:        "operational-baton",
			Description: "Show the deterministic action-first handover baton (zero AI credits)",
			ToolName:    "UteamupShiftHandoverGetOperationalBaton",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/operational-baton",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "operational-metrics",
			Description: "Show deterministic handover SLA, quality, rework, and overdue evidence (zero AI credits)",
			ToolName:    "UteamupShiftHandoverGetStats",
			HTTPMethod:  "GET",
			RESTPath:    "stats",
			Flags: []FlagDef{
				{Name: "from-date", BodyName: "fromDate", Description: "Optional UTC ISO-8601 window start; defaults to 30 days ago", Type: "string"},
				{Name: "to-date", BodyName: "toDate", Description: "Optional UTC ISO-8601 window end; defaults to now", Type: "string"},
			},
		},
		Action{
			Name:        "history",
			Description: "Verify and show immutable handover versions, events, and signatures",
			ToolName:    "UteamupShiftHandoverGetHistory",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/history",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "signature-create",
			Description: "Add idempotent manager or compliance evidence to the latest immutable version",
			ToolName:    "UteamupShiftHandoverCreateSignature",
			HTTPMethod:  "POST",
			RESTPath:    "by-guid/{handoverGuid}/signatures",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				{Name: "purpose", Description: "managerApproval or complianceAttestation", Required: true, Type: "string"},
				{Name: "method", Description: "Authenticated or device attestation method", Required: true, Type: "string"},
				{Name: "meaning", Description: "Explicit signer meaning (10-1000 characters)", Required: true, Type: "string"},
				{Name: "device-key-identifier", BodyName: "deviceKeyIdentifier", Description: "Optional managed-device key identifier", Type: "string"},
				{Name: "idempotency-key", BodyName: "idempotencyKey", Description: "Client-generated GUID stable across retries", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "audit-export",
			Description: "Return a portable audit manifest with verified history and manifest hash",
			ToolName:    "UteamupShiftHandoverExportAudit",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/audit-export",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "submit",
			Description: "Submit a draft handover as its designated outgoing operator",
			ToolName:    "UteamupShiftHandoverSubmit",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/submit",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverMutationFlags(),
		},
		Action{
			Name:        "pending-acceptances",
			Description: "List handovers awaiting acceptance by the current incoming operator",
			ToolName:    "UteamupShiftHandoverGetPendingAcceptances",
			HTTPMethod:  "GET",
			RESTPath:    "acceptances/pending",
		},
		Action{
			Name:        "start-review",
			Description: "Start reviewing a submitted handover as its designated incoming operator",
			ToolName:    "UteamupShiftHandoverStartReview",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/start-review",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverMutationFlags(),
		},
		Action{
			Name:        "accept",
			Description: "Accept a handover as its designated incoming operator",
			ToolName:    "UteamupShiftHandoverAccept",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/accept",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append(handoverMutationFlags(),
				FlagDef{Name: "notes", Description: "Optional acceptance notes", Type: "string"},
			),
		},
		Action{
			Name:        "complete",
			Description: "Complete an accepted handover as its designated incoming operator",
			ToolName:    "UteamupShiftHandoverComplete",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/complete",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverMutationFlags(),
		},
		Action{
			Name:        "decline-acceptance",
			Description: "Decline a handover as its designated incoming operator",
			ToolName:    "UteamupShiftHandoverDeclineAcceptance",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/decline-acceptance",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append(handoverMutationFlags(),
				FlagDef{Name: "notes", Description: "Optional decline reason", Type: "string"},
			),
		},
		Action{
			Name:        "archive",
			Description: "Archive a draft while retaining its evidence and history",
			ToolName:    "UteamupShiftHandoverDelete",
			HTTPMethod:  "DELETE",
			RESTPath:    "by-guid/{handoverGuid}",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				{Name: "concurrency-token", QueryName: "concurrencyToken", Description: "Reviewed concurrency token", Required: true, Type: "string"},
				{Name: "idempotency-key", HeaderName: "Idempotency-Key", Description: "Client-generated GUID stable across retries", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "reject",
			Description: "Reject the reviewed handover version with a recorded reason",
			ToolName:    "UteamupShiftHandoverReject",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/reject",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append(handoverMutationFlags(),
				FlagDef{Name: "reason", Description: "Reason for rejection, 1 to 2000 characters", Required: true, Type: "string"},
			),
		},
		Action{
			Name:        "carryovers",
			Description: "List carry-over items by stable handover GUID",
			ToolName:    "UteamupShiftHandoverGetCarryOvers",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/carryovers",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "carryover-create",
			Description: "Add a carry-over item to a draft or rejected handover",
			ToolName:    "UteamupShiftHandoverCreateCarryOver",
			HTTPMethod:  "POST",
			RESTPath:    "by-guid/{handoverGuid}/carryovers",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				{Name: "description", Required: true, Type: "string", Description: "Operational issue that must continue to the next shift"},
				{Name: "priority", Type: "int", Description: "Priority from 0 (highest) to 5 (lowest)"},
				{Name: "original-handover-guid", BodyName: "originalShiftHandoverGuid", Type: "uuid", Description: "Optional origin handover GUID for migrated issues"},
				handoverConcurrencyFlag(),
			},
		},
		Action{
			Name:        "carryover-update",
			Description: "Update a carry-over item by stable GUID",
			ToolName:    "UteamupShiftHandoverUpdateCarryOver",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				{Name: "description", Type: "string", Description: "Updated operational issue"},
				{Name: "status", Type: "string", Description: "active, resolved, or escalated; conversion uses carryover-convert"},
				{Name: "priority", Type: "int", Description: "Priority from 0 (highest) to 5 (lowest)"},
				handoverConcurrencyFlag(),
			},
		},
		Action{
			Name:        "carryover-delete",
			Description: "Delete an unconverted carry-over item by stable GUID",
			ToolName:    "UteamupShiftHandoverDeleteCarryOver",
			HTTPMethod:  "DELETE",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}",
			// The backend reads the concurrency token from a JSON body on this DELETE.
			JSONBody: true,
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{handoverConcurrencyFlag()},
		},
		Action{
			Name:        "carryover-convert",
			Description: "Convert a carry-over into one traceable workorder exactly once",
			ToolName:    "UteamupShiftHandoverConvertCarryOverToWorkOrder",
			HTTPMethod:  "POST",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}/convert-to-workorder",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverMutationFlags(),
		},
		Action{
			Name:        "carryover-links",
			Description: "List operational records linked to a carry-over item",
			ToolName:    "UteamupShiftHandoverGetCarryOverLinks",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}/links",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "carryover-link-create",
			Description: "Link an operational record to a carry-over without changing the source record",
			ToolName:    "UteamupShiftHandoverCreateCarryOverLink",
			HTTPMethod:  "POST",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}/links",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverItemLinkCreateFlags(),
		},
		Action{
			Name:        "carryover-link-delete",
			Description: "Remove a carry-over operational link without changing the source record",
			ToolName:    "UteamupShiftHandoverDeleteCarryOverLink",
			HTTPMethod:  "DELETE",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}/links/{linkGuid}",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
				{Name: "linkGuid", Description: "Link ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{handoverConcurrencyFlag()},
		},
		Action{
			Name:        "carryover-critical-acknowledge",
			Description: "Acknowledge an unresolved P0/P1 carry-over without resolving it",
			ToolName:    "UteamupShiftHandoverAcknowledgeCriticalCarryOver",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/carryovers/{carryOverGuid}/acknowledge-critical",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "carryOverGuid", Description: "Carry-over ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: criticalItemAcknowledgmentFlags(),
		},
		Action{
			Name:        "sections",
			Description: "List handover sections by stable handover GUID",
			ToolName:    "UteamupShiftHandoverGetSections",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/sections",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "section-create",
			Description: "Add a validated section to a draft or rejected handover",
			ToolName:    "UteamupShiftHandoverCreateSection",
			HTTPMethod:  "POST",
			RESTPath:    "by-guid/{handoverGuid}/sections",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append([]FlagDef{
				{Name: "section-type", BodyName: "sectionType", Required: true, Type: "int", Description: "Section type enum value"},
				{Name: "title", Type: "string", Description: "Section title; required for custom sections"},
				{Name: "content", Type: "string", Description: "Section content"},
				{Name: "sort-order", BodyName: "sortOrder", Type: "int", Description: "Optional unique sort order"},
				{Name: "required", BodyName: "isRequired", Type: "bool", Description: "Require completion before submit"},
			}, handoverMutationFlags()...),
		},
		Action{
			Name:        "section-update",
			Description: "Update a handover section by stable GUID",
			ToolName:    "UteamupShiftHandoverUpdateSection",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/sections/{sectionGuid}",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "sectionGuid", Description: "Section ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append([]FlagDef{
				{Name: "title", Type: "string", Description: "Updated title"},
				{Name: "content", Type: "string", Description: "Updated content"},
				{Name: "completed", BodyName: "isCompleted", Type: "bool", Description: "Completion state"},
				{Name: "sort-order", BodyName: "sortOrder", Type: "int", Description: "Unique sort order"},
			}, handoverMutationFlags()...),
		},
		Action{
			Name:        "section-delete",
			Description: "Delete an optional handover section by stable GUID",
			ToolName:    "UteamupShiftHandoverDeleteSection",
			HTTPMethod:  "DELETE",
			RESTPath:    "by-guid/{handoverGuid}/sections/{sectionGuid}",
			// The backend reads the concurrency token from a JSON body on this DELETE.
			JSONBody: true,
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "sectionGuid", Description: "Section ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverMutationFlags(),
		},
		Action{
			Name:        "sections-reorder",
			Description: "Replace the absolute order of every handover section",
			ToolName:    "UteamupShiftHandoverReorderSections",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/sections/reorder",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: append([]FlagDef{
				{Name: "section-guids", BodyName: "sectionGuids", Required: true, Type: "stringSlice", Description: "Every section GUID in the desired order"},
			}, handoverMutationFlags()...),
		},
		Action{
			Name:        "section-links",
			Description: "List operational records linked to a handover section",
			ToolName:    "UteamupShiftHandoverGetSectionLinks",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{handoverGuid}/sections/{sectionGuid}/links",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "sectionGuid", Description: "Section ExternalGuid", Required: true, Type: "uuid"},
			},
		},
		Action{
			Name:        "section-link-create",
			Description: "Link an operational record to a section without changing the source record",
			ToolName:    "UteamupShiftHandoverCreateSectionLink",
			HTTPMethod:  "POST",
			RESTPath:    "by-guid/{handoverGuid}/sections/{sectionGuid}/links",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "sectionGuid", Description: "Section ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: handoverItemLinkCreateFlags(),
		},
		Action{
			Name:        "section-link-delete",
			Description: "Remove a section operational link without changing the source record",
			ToolName:    "UteamupShiftHandoverDeleteSectionLink",
			HTTPMethod:  "DELETE",
			RESTPath:    "by-guid/{handoverGuid}/sections/{sectionGuid}/links/{linkGuid}",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "sectionGuid", Description: "Section ExternalGuid", Required: true, Type: "uuid"},
				{Name: "linkGuid", Description: "Link ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{handoverConcurrencyFlag()},
		},
		Action{
			Name:        "section-critical-acknowledge",
			Description: "Acknowledge a completed critical section as the incoming operator",
			ToolName:    "UteamupShiftHandoverAcknowledgeCriticalSection",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{handoverGuid}/sections/{sectionGuid}/acknowledge-critical",
			Args: []ArgDef{
				{Name: "handoverGuid", Description: "Shift handover ExternalGuid", Required: true, Type: "uuid"},
				{Name: "sectionGuid", Description: "Section ExternalGuid", Required: true, Type: "uuid"},
			},
			Flags: criticalItemAcknowledgmentFlags(),
		},
	)
	Register(&Domain{Name: "shift-handover", Description: "Manage shift handovers", Actions: shiftHandoverActions})
	// The `timesheet` alias covers the GUID-first TimeEntry tools plus the
	// timesheet read tools below. The weekly grid and approval queue are served by
	// TimesheetController (`/api/timesheet`), not TimeEntryController, so
	// those actions override the base path via RESTBasePath.
	timeEntryActions := []Action{
		{
			Name:         "start-timer",
			Description:  "Start a retry-safe timer for the authenticated user",
			ToolName:     "UteamupTimeEntryStartTimer",
			HTTPMethod:   "POST",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "start-timer",
			Flags: []FlagDef{
				timeEntryIdempotencyFlag(),
				{Name: "description", BodyName: "description", Description: "Work description", Type: "string"},
				{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Related workorder GUID", Type: "string"},
				{Name: "project-guid", BodyName: "projectGuid", Description: "Related project GUID", Type: "string"},
				{Name: "entry-type", BodyName: "entryType", Description: "Work, Travel, Break, or Admin", Default: "Work", Type: "string"},
				{Name: "start-mode", BodyName: "startMode", Description: "RejectIfAnyActive, RunAlongside, or PauseOthers", Default: "RejectIfAnyActive", Type: "string"},
				{Name: "transition-workorder", BodyName: "transitionWorkorderToInProgress", Description: "Atomically move an eligible workorder to In Progress", Type: "bool"},
			},
		},
		{
			Name:         "pause-timer",
			Description:  "Pause one exact running timer version",
			ToolName:     "UteamupTimeEntryPauseTimer",
			HTTPMethod:   "POST",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "pause-timer/by-guid/{externalGuid}",
			Args: []ArgDef{
				{Name: "externalGuid", Description: "Time-entry public GUID", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				timeEntryIdempotencyFlag(),
				{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Description: "Exact reviewed UpdatedAt timestamp", Required: true, Type: "string"},
			},
		},
		{
			Name:         "resume-timer",
			Description:  "Resume one exact paused timer version",
			ToolName:     "UteamupTimeEntryResumeTimer",
			HTTPMethod:   "POST",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "resume-timer/by-guid/{externalGuid}",
			Args: []ArgDef{
				{Name: "externalGuid", Description: "Time-entry public GUID", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				timeEntryIdempotencyFlag(),
				{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Description: "Exact reviewed UpdatedAt timestamp", Required: true, Type: "string"},
				{Name: "start-mode", BodyName: "startMode", Description: "RejectIfAnyActive, RunAlongside, or PauseOthers", Default: "RejectIfAnyActive", Type: "string"},
			},
		},
		{
			Name:         "stop-timer",
			Description:  "Stop the exact reviewed timer version once",
			ToolName:     "UteamupTimeEntryStopTimer",
			HTTPMethod:   "POST",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "stop-timer/by-guid/{externalGuid}",
			Args: []ArgDef{
				{Name: "externalGuid", Description: "Time-entry public GUID", Required: true, Type: "uuid"},
			},
			Flags: []FlagDef{
				timeEntryIdempotencyFlag(),
				{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Description: "Exact reviewed UpdatedAt timestamp", Required: true, Type: "string"},
			},
		},
		{
			Name:         "log-time",
			Description:  "Create one retry-safe manual time entry",
			ToolName:     "UteamupTimeEntryLogTime",
			HTTPMethod:   "POST",
			RESTBasePath: "/api/timeentry",
			Flags: []FlagDef{
				timeEntryIdempotencyFlag(),
				{Name: "description", BodyName: "description", Description: "Work description", Required: true, Type: "string"},
				{Name: "start-time", BodyName: "startTime", Description: "ISO-8601 start time", Required: true, Type: "string"},
				{Name: "end-time", BodyName: "endTime", Description: "ISO-8601 end time", Required: true, Type: "string"},
				{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Related workorder GUID", Type: "string"},
				{Name: "project-guid", BodyName: "projectGuid", Description: "Related project GUID", Type: "string"},
				{Name: "billable", BodyName: "isBillable", Description: "Mark the entry billable", Type: "bool"},
				{Name: "entry-type", BodyName: "entryType", Description: "Time-entry type", Default: "Work", Type: "string"},
			},
		},
		{
			Name:         "active-timer",
			Description:  "Read the authenticated user's active timer",
			ToolName:     "UteamupTimeEntryGetActiveTimer",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "active-timer",
		},
		{
			Name:         "active-timers",
			Description:  "Read all authenticated-user running and paused timers",
			ToolName:     "UteamupTimeEntryGetActiveTimers",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "active-timers",
		},
		{
			Name:         "summary",
			Description:  "Read a time-entry summary for a date range",
			ToolName:     "UteamupTimeEntryGetSummary",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "summary/{userId}",
			Args: []ArgDef{
				{Name: "userId", Description: "User identifier accepted by the existing summary route", Required: true, Type: "string"},
			},
			Flags: []FlagDef{
				{Name: "start-date", BodyName: "startDate", Description: "ISO-8601 range start", Required: true, Type: "string"},
				{Name: "end-date", BodyName: "endDate", Description: "ISO-8601 range end", Required: true, Type: "string"},
			},
		},
		{
			Name:         "wrench-summary",
			Description:  "Read company/team recorded productive time with whole-scope totals and paged workers",
			ToolName:     "UteamupTimeEntryWrenchSummary",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timeentry",
			RESTPath:     "wrench-time/summary",
			Flags: []FlagDef{
				{Name: "date-from", BodyName: "dateFrom", Description: "Inclusive company-local first date (YYYY-MM-DD)", Required: true, Type: "string"},
				{Name: "date-to", BodyName: "dateTo", Description: "Inclusive company-local final date (maximum 366 days)", Required: true, Type: "string"},
				{Name: "team", BodyName: "teamGuid", Description: "Optional team GUID; current roster and Team.View apply", Type: "string"},
				{Name: "page", BodyName: "page", Description: "Worker page", Type: "int", Default: 1},
				{Name: "page-size", BodyName: "pageSize", Description: "Workers per page (1-100); totals always cover all workers", Type: "int", Default: 50},
			},
		},
		{
			Name:         "weekly-mine",
			Description:  "Read the authenticated user's weekly timesheet grid",
			ToolName:     "UteamupTimesheetWeeklyMine",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timesheet",
			RESTPath:     "weekly/me",
			Flags: []FlagDef{
				{Name: "week-start", BodyName: "weekStart", Description: "ISO week start date (YYYY-MM-DD)", Required: true, Type: "string"},
			},
		},
		{
			Name:         "pending-approvals",
			Description:  "Read a page of timesheets pending approval in the active tenant",
			ToolName:     "UteamupTimesheetPendingApprovals",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timesheet",
			RESTPath:     "pending-approval/paginated",
			Flags: []FlagDef{
				{Name: "page", BodyName: "page", Type: "int", Default: 1, Description: "Page number"},
				{Name: "page-size", BodyName: "pageSize", Type: "int", Default: 25, Description: "Records per page (1-100)"},
				{Name: "search", BodyName: "search", Type: "string", Description: "Worker name or email (up to 100 characters)"},
				{Name: "week-from", BodyName: "weekFrom", Type: "string", Description: "Earliest week start (YYYY-MM-DD)"},
				{Name: "week-to", BodyName: "weekTo", Type: "string", Description: "Latest week start (YYYY-MM-DD)"},
			},
		},
		{
			Name:         "approval-history",
			Description:  "Read saved timesheet submission and approval history",
			ToolName:     "UteamupTimesheetApprovalHistory",
			HTTPMethod:   "GET",
			RESTBasePath: "/api/timesheet",
			RESTPath:     "approval-history",
			Flags: []FlagDef{
				{Name: "page", BodyName: "page", Type: "int", Default: 1, Description: "Page number"},
				{Name: "page-size", BodyName: "pageSize", Type: "int", Default: 25, Description: "Records per page (1-100)"},
				{Name: "timesheet-guid", BodyName: "timesheetGuid", Type: "string", Description: "Filter by timesheet GUID"},
			},
		},
	}
	timeEntryActions = append(timeEntryActions, workforcePreviewTimeActions()...)
	Register(&Domain{Name: "time-entry", Aliases: []string{"time", "timesheet"}, Description: "Manage time entries and timesheets", Actions: timeEntryActions})
}

func timeEntryIdempotencyFlag() FlagDef {
	return FlagDef{
		Name:               "idempotency-key",
		BodyName:           "idempotencyKey",
		HeaderName:         "Idempotency-Key",
		MirrorHeaderInBody: true,
		Description:        "Stable retry UUID sent identically in the header and body",
		Required:           true,
		Type:               "string",
	}
}

func handoverConcurrencyFlag() FlagDef {
	return FlagDef{
		Name:        "concurrency-token",
		BodyName:    "concurrencyToken",
		Description: "Latest opaque concurrency token from the handover response",
		Required:    true,
		Type:        "string",
	}
}

func handoverItemLinkCreateFlags() []FlagDef {
	return []FlagDef{
		{
			Name:        "linked-entity-type",
			BodyName:    "linkedEntityType",
			Description: "project, workOrder, asset, location, workPermit, incident, journal, or document",
			Required:    true,
			Type:        "string",
		},
		{
			Name:        "linked-entity-guid",
			BodyName:    "linkedEntityGuid",
			Description: "ExternalGuid of the operational record to link",
			Required:    true,
			Type:        "uuid",
		},
		handoverConcurrencyFlag(),
	}
}

func criticalItemAcknowledgmentFlags() []FlagDef {
	return []FlagDef{
		{
			Name:        "notes",
			Description: "Optional acknowledgement notes",
			Type:        "string",
		},
		handoverConcurrencyFlag(),
	}
}

func handoverMutationFlags() []FlagDef {
	return []FlagDef{
		{
			Name:        "concurrency-token",
			BodyName:    "concurrencyToken",
			Description: "Latest opaque concurrency token from the handover response",
			Required:    true,
			Type:        "string",
		},
		{
			Name:        "idempotency-key",
			HeaderName:  "Idempotency-Key",
			Description: "Client-generated GUID that remains stable across retries",
			Required:    true,
			Type:        "string",
		},
	}
}
