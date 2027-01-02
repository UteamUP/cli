package registry

func associationMeetingFlags() []FlagDef {
	return []FlagDef{
		{Name: "title", BodyName: "title", Description: "Meeting title (at most 200 characters)", Required: true, Type: "string"},
		{Name: "kind", BodyName: "kind", Description: "Meeting kind: general (annual), board or residents", Required: true, Type: "string", AllowedValues: []string{"general", "board", "residents"}},
		{Name: "held-on", BodyName: "heldOn", Description: "When the meeting is or was held (ISO 8601 UTC)", Required: true, Type: "string"},
		{Name: "location", BodyName: "location", Description: "Where the meeting is held", Type: "string"},
		{Name: "agenda", BodyName: "agenda", Description: "The meeting agenda sent with the calling notice (at most 8000 characters)", Type: "string"},
		{Name: "minutes-text", BodyName: "minutesText", Description: "The meeting minutes (at most 20000 characters)", Type: "string"},
		{Name: "minutes-document-guid", BodyName: "minutesDocumentGuid", Description: "GUID of an uploaded document in this tenant with a photo or PDF of the minutes", Type: "uuid"},
	}
}

func associationArchivedFlag(what string) []FlagDef {
	return []FlagDef{{Name: "archived", QueryName: "archived", Description: "List only archived " + what, Type: "bool"}}
}

func associationUnitFlags(nameRequired bool) []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Apartment name, e.g. 0101 (at most 200 characters)", Required: nameRequired, Type: "string"},
		{Name: "ownership-share-percent", BodyName: "ownershipSharePercent", Description: "Ownership share in percent (0 to 100); all units together at most 100", Required: true, Type: "decimal"},
	}
}

func associationFundEntryFlags() []FlagDef {
	return []FlagDef{
		{Name: "occurred-on", BodyName: "occurredOn", Description: "Date of the income or expense (ISO 8601)", Required: true, Type: "string"},
		{Name: "kind", BodyName: "kind", Description: "income or expense", Required: true, Type: "string", AllowedValues: []string{"income", "expense"}},
		{Name: "amount", BodyName: "amount", Description: "Amount in the association's currency", Required: true, Type: "decimal"},
		{Name: "description", BodyName: "description", Description: "What it was (at most 300 characters)", Required: true, Type: "string"},
		{Name: "category", BodyName: "category", Description: "Budget category (at most 100 characters)", Type: "string"},
		{Name: "document-guid", BodyName: "documentGuid", Description: "GUID of an uploaded receipt or invoice in this tenant", Type: "uuid"},
	}
}

func associationFeePlanFlags() []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Plan name, e.g. Hússjóður (at most 100 characters)", Required: true, Type: "string"},
		{Name: "monthly-total", BodyName: "monthlyTotal", Description: "What all units pay together each month; split by ownership share", Required: true, Type: "decimal"},
		{Name: "starts-on", BodyName: "startsOn", Description: "First month of the plan (ISO 8601)", Required: true, Type: "string"},
		{Name: "ends-on", BodyName: "endsOn", Description: "Last month of the plan (ISO 8601); omit for no end", Type: "string"},
	}
}

func init() {
	guidArg := func(name, description string) ArgDef {
		return ArgDef{Name: name, Description: description, Required: true, Type: "non-empty-uuid"}
	}
	meetingArg := []ArgDef{guidArg("meetingGuid", "GUID of the meeting")}
	voteArg := []ArgDef{guidArg("voteGuid", "GUID of the vote")}
	noticeArg := []ArgDef{guidArg("noticeGuid", "GUID of the notice")}
	unitArg := []ArgDef{guidArg("unitGuid", "GUID of the unit (apartment)")}
	reportArg := []ArgDef{guidArg("reportGuid", "GUID of the fault report")}
	entryArg := []ArgDef{guidArg("entryGuid", "GUID of the house fund entry")}
	planArg := []ArgDef{guidArg("planGuid", "GUID of the dues plan")}
	yearArg := ArgDef{Name: "year", Description: "Year, e.g. 2026", Required: true, Type: "int"}

	Register(&Domain{
		Name:    "association",
		Aliases: []string{"housing-association"},
		Description: "UteamUP Home housing association: meetings, votes, notices, units, fault reports and the house fund " +
			"(reads, voting and reporting a fault need Tenant.View, the rest Tenant.Update)",
		APIPath: "/api/association",
		Actions: append([]Action{
			{
				Name: "meetings-list", Description: "List meetings with their minutes, newest first",
				ToolName: "uteamup_association_meetings_list", HTTPMethod: "GET", RESTPath: "meetings",
				RejectExtraArgs: true,
			},
			{
				Name: "meeting-get", Description: "Show one meeting and its minutes",
				ToolName: "uteamup_association_meeting_get", HTTPMethod: "GET", RESTPath: "meetings/{meetingGuid}",
				Args: meetingArg, RejectExtraArgs: true,
			},
			{
				Name: "meeting-create", Description: "Record a meeting (Tenant.Update)",
				ToolName: "uteamup_association_meeting_create", HTTPMethod: "POST", RESTPath: "meetings",
				Flags: associationMeetingFlags(), RejectExtraArgs: true,
			},
			{
				Name: "meeting-update", Description: "Replace a meeting's details and minutes; an omitted optional flag clears that value (Tenant.Update)",
				ToolName: "uteamup_association_meeting_update", HTTPMethod: "PUT", RESTPath: "meetings/{meetingGuid}",
				Args: meetingArg, Flags: associationMeetingFlags(), RejectExtraArgs: true,
			},
			{
				Name: "meeting-delete", Description: "Remove a meeting (Tenant.Update)",
				ToolName: "uteamup_association_meeting_delete", HTTPMethod: "DELETE", RESTPath: "meetings/{meetingGuid}",
				Args: meetingArg, RejectExtraArgs: true,
			},
			{
				Name: "meeting-notice-send", Description: "Send the meeting's calling notice to every member and record when it went out (Tenant.Update)",
				ToolName: "uteamup_association_meeting_notice_send", HTTPMethod: "POST", RESTPath: "meetings/{meetingGuid}/send-notice",
				Args: meetingArg, RejectExtraArgs: true,
			},
			{
				Name: "attendance-get", Description: "Who attended a meeting, unit by unit, with the quorum numbers",
				ToolName: "uteamup_association_attendance_get", HTTPMethod: "GET", RESTPath: "meetings/{meetingGuid}/attendance",
				Args: meetingArg, RejectExtraArgs: true,
			},
			{
				Name: "attendance-set", Description: "Replace a meeting's attendance; units left out were not present (Tenant.Update)",
				ToolName: "uteamup_association_attendance_set", HTTPMethod: "PUT", RESTPath: "meetings/{meetingGuid}/attendance",
				Args: meetingArg,
				Flags: []FlagDef{
					{Name: "units-file", BodyName: "units", Description: "JSON file with a list of { unitGuid, attendeeName, isProxy }", Required: true, Type: "string", JSONFile: true},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "votes-list", Description: "List votes with Yes/No/Abstain counts, whether each is open and your own answer; per-unit votes also give units and share",
				ToolName: "uteamup_association_votes_list", HTTPMethod: "GET", RESTPath: "votes",
				RejectExtraArgs: true,
			},
			{
				Name: "vote-create", Description: "Ask the members a Yes/No/Abstain question (Tenant.Update)",
				ToolName: "uteamup_association_vote_create", HTTPMethod: "POST", RESTPath: "votes",
				Flags: []FlagDef{
					{Name: "title", BodyName: "title", Description: "The question (at most 200 characters)", Required: true, Type: "string"},
					{Name: "description", BodyName: "description", Description: "Background for the members (at most 4000 characters)", Type: "string"},
					{Name: "closes-at", BodyName: "closesAt", Description: "When the vote closes (ISO 8601 UTC, in the future); omit to keep it open until closed", Type: "string"},
					{Name: "counting", BodyName: "counting", Description: "perPerson (one answer per member, the default) or perUnit (one per apartment, counted by units and share)", Type: "string", AllowedValues: []string{"perPerson", "perUnit"}},
					{Name: "meeting-guid", BodyName: "meetingGuid", Description: "GUID of the association's meeting the question is put to", Type: "uuid"},
					{Name: "tender-guid", BodyName: "tenderGuid", Description: "GUID of the association's own request for bids the question is about", Type: "uuid"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "ballot-cast", Description: "Cast or change your answer while the vote is open",
				ToolName: "uteamup_association_ballot_cast", HTTPMethod: "POST", RESTPath: "votes/{voteGuid}/ballot",
				Args: voteArg,
				Flags: []FlagDef{
					{Name: "choice", BodyName: "choice", Description: "Your answer: yes, no or abstain", Required: true, Type: "string", AllowedValues: []string{"yes", "no", "abstain"}},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "unit-ballot-record", Description: "Record an apartment's answer on a per-unit vote, given at a meeting or by proxy (Tenant.Update)",
				ToolName: "uteamup_association_unit_ballot_record", HTTPMethod: "PUT", RESTPath: "votes/{voteGuid}/unit-ballots/{unitGuid}",
				Args: []ArgDef{voteArg[0], unitArg[0]},
				Flags: []FlagDef{
					{Name: "choice", BodyName: "choice", Description: "The unit's answer: yes, no or abstain", Required: true, Type: "string", AllowedValues: []string{"yes", "no", "abstain"}},
					{Name: "is-proxy", BodyName: "isProxy", Description: "The answer was given by proxy", Type: "bool"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "vote-close", Description: "Close a vote now (Tenant.Update)",
				ToolName: "uteamup_association_vote_close", HTTPMethod: "POST", RESTPath: "votes/{voteGuid}/close",
				Args: voteArg, RejectExtraArgs: true,
			},
			{
				Name: "notices-list", Description: "List the board's notices, newest first",
				ToolName: "uteamup_association_notices_list", HTTPMethod: "GET", RESTPath: "notices",
				RejectExtraArgs: true,
			},
			{
				Name: "notice-post", Description: "Post a notice; every other member gets a notification and a push (Tenant.Update)",
				ToolName: "uteamup_association_notice_post", HTTPMethod: "POST", RESTPath: "notices",
				Flags: []FlagDef{
					{Name: "title", BodyName: "title", Description: "Notice title (at most 200 characters)", Required: true, Type: "string"},
					{Name: "body", BodyName: "body", Description: "Notice text (at most 4000 characters)", Required: true, Type: "string"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "notice-delete", Description: "Remove a notice (Tenant.Update)",
				ToolName: "uteamup_association_notice_delete", HTTPMethod: "DELETE", RESTPath: "notices/{noticeGuid}",
				Args: noticeArg, RejectExtraArgs: true,
			},
			{
				Name: "units-list", Description: "List the units (apartments) with ownership share and residents, and the total share",
				ToolName: "uteamup_association_units_list", HTTPMethod: "GET", RESTPath: "units",
				Flags: associationArchivedFlag("units"), RejectExtraArgs: true,
			},
			{
				Name: "unit-create", Description: "Add a unit on a new location, or on one of the association's locations with --location-guid (Tenant.Update)",
				ToolName: "uteamup_association_unit_create", HTTPMethod: "POST", RESTPath: "units",
				Flags: append(associationUnitFlags(false),
					FlagDef{Name: "location-guid", BodyName: "locationGuid", Description: "GUID of an existing location of the association to make a unit", Type: "uuid"}),
				RejectExtraArgs: true,
			},
			{
				Name: "unit-update", Description: "Rename a unit or change its ownership share (Tenant.Update)",
				ToolName: "uteamup_association_unit_update", HTTPMethod: "PUT", RESTPath: "units/{unitGuid}",
				Args: unitArg, Flags: associationUnitFlags(true), RejectExtraArgs: true,
			},
			{
				Name: "unit-archive", Description: "Archive a unit; its location, ballots and dues history stay (Tenant.Update)",
				ToolName: "uteamup_association_unit_archive", HTTPMethod: "POST", RESTPath: "units/{unitGuid}/archive",
				Args: unitArg, RejectExtraArgs: true,
			},
			{
				Name: "unit-restore", Description: "Restore an archived unit (Tenant.Update)",
				ToolName: "uteamup_association_unit_restore", HTTPMethod: "POST", RESTPath: "units/{unitGuid}/restore",
				Args: unitArg, RejectExtraArgs: true,
			},
			{
				Name: "unit-residents-set", Description: "Set who lives in a unit; members left out no longer live there (Tenant.Update)",
				ToolName: "uteamup_association_unit_residents_set", HTTPMethod: "PUT", RESTPath: "units/{unitGuid}/residents",
				Args: unitArg,
				Flags: []FlagDef{
					{Name: "user-guids", BodyName: "userGuids", Description: "GUIDs of the members who live in the unit (repeatable or comma-separated; empty clears)", Required: true, Type: "stringSlice"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "unit-statement", Description: "A unit's statement for a sale: ownership share, current dues and what is unpaid (Tenant.Update)",
				ToolName: "uteamup_association_unit_statement", HTTPMethod: "GET", RESTPath: "fund/unit-statement/{unitGuid}",
				Args: unitArg, RejectExtraArgs: true,
			},
			{
				Name: "reports-list", Description: "List fault reports, newest first",
				ToolName: "uteamup_association_reports_list", HTTPMethod: "GET", RESTPath: "reports",
				Flags: associationArchivedFlag("fault reports"), RejectExtraArgs: true,
			},
			{
				Name: "report-get", Description: "Show one fault report",
				ToolName: "uteamup_association_report_get", HTTPMethod: "GET", RESTPath: "reports/{reportGuid}",
				Args: reportArg, RejectExtraArgs: true,
			},
			{
				Name: "report-create", Description: "Report a fault in the building; the board is notified",
				ToolName: "uteamup_association_report_create", HTTPMethod: "POST", RESTPath: "reports",
				Flags: []FlagDef{
					{Name: "title", BodyName: "title", Description: "What is wrong (at most 200 characters)", Required: true, Type: "string"},
					{Name: "description", BodyName: "description", Description: "More detail (at most 4000 characters)", Type: "string"},
					{Name: "place", BodyName: "place", Description: "Where, e.g. stairwell 2nd floor (at most 200 characters)", Type: "string"},
					{Name: "photo-document-guid", BodyName: "photoDocumentGuid", Description: "GUID of an uploaded picture in this tenant", Type: "uuid"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "report-status-set", Description: "Set a fault report's status and the board's note; the reporter is notified (Tenant.Update)",
				ToolName: "uteamup_association_report_status_set", HTTPMethod: "PUT", RESTPath: "reports/{reportGuid}/status",
				Args: reportArg,
				Flags: []FlagDef{
					{Name: "status", BodyName: "status", Description: "new, inProgress or done", Required: true, Type: "string", AllowedValues: []string{"new", "inProgress", "done"}},
					{Name: "board-note", BodyName: "boardNote", Description: "Note to the reporter (at most 2000 characters)", Type: "string"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "report-archive", Description: "Archive a fault report (Tenant.Update)",
				ToolName: "uteamup_association_report_archive", HTTPMethod: "POST", RESTPath: "reports/{reportGuid}/archive",
				Args: reportArg, RejectExtraArgs: true,
			},
			{
				Name: "report-restore", Description: "Restore an archived fault report (Tenant.Update)",
				ToolName: "uteamup_association_report_restore", HTTPMethod: "POST", RESTPath: "reports/{reportGuid}/restore",
				Args: reportArg, RejectExtraArgs: true,
			},
			{
				Name: "fund-entries-list", Description: "List the house fund's income and expenses, newest first",
				ToolName: "uteamup_association_fund_entries_list", HTTPMethod: "GET", RESTPath: "fund/entries",
				Flags: append([]FlagDef{{Name: "year", QueryName: "year", Description: "Year (default this year)", Type: "int"}},
					associationArchivedFlag("entries")...),
				RejectExtraArgs: true,
			},
			{
				Name: "fund-entry-create", Description: "Record income or an expense in the house fund; no money moves (Tenant.Update)",
				ToolName: "uteamup_association_fund_entry_create", HTTPMethod: "POST", RESTPath: "fund/entries",
				Flags: associationFundEntryFlags(), RejectExtraArgs: true,
			},
			{
				Name: "fund-entry-update", Description: "Replace a house fund entry; an omitted optional flag clears that value (Tenant.Update)",
				ToolName: "uteamup_association_fund_entry_update", HTTPMethod: "PUT", RESTPath: "fund/entries/{entryGuid}",
				Args: entryArg, Flags: associationFundEntryFlags(), RejectExtraArgs: true,
			},
			{
				Name: "fund-entry-archive", Description: "Archive a house fund entry (Tenant.Update)",
				ToolName: "uteamup_association_fund_entry_archive", HTTPMethod: "POST", RESTPath: "fund/entries/{entryGuid}/archive",
				Args: entryArg, RejectExtraArgs: true,
			},
			{
				Name: "fund-entry-restore", Description: "Restore an archived house fund entry (Tenant.Update)",
				ToolName: "uteamup_association_fund_entry_restore", HTTPMethod: "POST", RESTPath: "fund/entries/{entryGuid}/restore",
				Args: entryArg, RejectExtraArgs: true,
			},
			{
				Name: "fee-plans-list", Description: "List the dues plans",
				ToolName: "uteamup_association_fee_plans_list", HTTPMethod: "GET", RESTPath: "fund/fee-plans",
				Flags: associationArchivedFlag("plans"), RejectExtraArgs: true,
			},
			{
				Name: "fee-plan-create", Description: "Add a dues plan, split over the units by ownership share (Tenant.Update)",
				ToolName: "uteamup_association_fee_plan_create", HTTPMethod: "POST", RESTPath: "fund/fee-plans",
				Flags: associationFeePlanFlags(), RejectExtraArgs: true,
			},
			{
				Name: "fee-plan-update", Description: "Replace a dues plan; an omitted --ends-on clears the end (Tenant.Update)",
				ToolName: "uteamup_association_fee_plan_update", HTTPMethod: "PUT", RESTPath: "fund/fee-plans/{planGuid}",
				Args: planArg, Flags: associationFeePlanFlags(), RejectExtraArgs: true,
			},
			{
				Name: "fee-plan-archive", Description: "Archive a dues plan; its paid ticks stay (Tenant.Update)",
				ToolName: "uteamup_association_fee_plan_archive", HTTPMethod: "POST", RESTPath: "fund/fee-plans/{planGuid}/archive",
				Args: planArg, RejectExtraArgs: true,
			},
			{
				Name: "fee-plan-restore", Description: "Restore an archived dues plan (Tenant.Update)",
				ToolName: "uteamup_association_fee_plan_restore", HTTPMethod: "POST", RESTPath: "fund/fee-plans/{planGuid}/restore",
				Args: planArg, RejectExtraArgs: true,
			},
			{
				Name: "fees-list", Description: "What each unit owes for a month and whether it is paid; without Tenant.Update only your own unit",
				ToolName: "uteamup_association_fees_list", HTTPMethod: "GET", RESTPath: "fund/fees",
				Flags: []FlagDef{
					{Name: "year", QueryName: "year", Description: "Year (default this year)", Type: "int"},
					{Name: "month", QueryName: "month", Description: "Month 1 to 12 (default this month)", Type: "int"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "fee-paid-set", Description: "Tick a unit's dues for one month paid or unpaid (Tenant.Update)",
				ToolName: "uteamup_association_fee_paid_set", HTTPMethod: "PUT", RESTPath: "fund/fees/{planGuid}/units/{unitGuid}/{year}/{month}",
				Args: []ArgDef{planArg[0], unitArg[0], yearArg, {Name: "month", Description: "Month 1 to 12", Required: true, Type: "int"}},
				Flags: []FlagDef{
					{Name: "paid", BodyName: "paid", Description: "true marks the month paid, false unpaid", Required: true, Type: "bool"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "budget-get", Description: "The house fund budget of one year, line by line",
				ToolName: "uteamup_association_budget_get", HTTPMethod: "GET", RESTPath: "fund/budget/{year}",
				Args: []ArgDef{yearArg}, RejectExtraArgs: true,
			},
			{
				Name: "budget-set", Description: "Replace the budget of one year; lines left out are removed (Tenant.Update)",
				ToolName: "uteamup_association_budget_set", HTTPMethod: "PUT", RESTPath: "fund/budget/{year}",
				Args: []ArgDef{yearArg},
				Flags: []FlagDef{
					{Name: "lines-file", BodyName: "lines", Description: "JSON file with a list of { category, amount }", Required: true, Type: "string", JSONFile: true},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "fund-summary", Description: "House fund balance, a year's income and expenses by category against the budget, and unpaid dues",
				ToolName: "uteamup_association_fund_summary", HTTPMethod: "GET", RESTPath: "fund/summary",
				Flags:           []FlagDef{{Name: "year", QueryName: "year", Description: "Year (default this year)", Type: "int"}},
				RejectExtraArgs: true,
			},
		}, associationLeakActions()...),
	})
}
