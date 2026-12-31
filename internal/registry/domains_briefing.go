package registry

import "github.com/uteamup/cli/internal/output"

func init() {
	Register(&Domain{
		Name:        "briefing",
		Aliases:     []string{"daily-briefing"},
		Description: "Read and answer your own day, see what needs a planner's decision, and read the role-pack briefing",
		APIPath:     "/api/dailybriefing",
		Actions: []Action{
			{
				Name: "today",
				Description: "Show your own day: jobs in order, what they wait for, deliveries and weather. " +
					"'clear' means no hold, predecessor or permit stops the job, not that every part is in stock",
				ToolName:        "UteamupBriefingMyDay",
				HTTPMethod:      "GET",
				RESTPath:        "myday",
				RejectExtraArgs: true,
				renderTable:     output.PrintDay,
			},
			{
				Name: "answer",
				Description: "Answer your whole day, or one job with --workorder. question and cannot notify the planner. " +
					"On a 409 conflict the answer was already dealt with or changed: run 'briefing today' again",
				ToolName:        "UteamupBriefingAnswer",
				HTTPMethod:      "POST",
				RESTPath:        "myday/answers",
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "answer", Description: "ok, question or cannot", Required: true, Type: "string", AllowedValues: []string{"ok", "question", "cannot"}},
					{Name: "workorder", BodyName: "workorderGuid", Description: "Job GUID from 'briefing today'; omit to answer the whole day", Type: "non-empty-uuid"},
					{Name: "note", Description: "Your reason or question, up to 500 characters", Type: "string"},
				},
			},
			{
				Name:            "decisions",
				Description:     "List what needs a planner's decision: refused jobs, open questions and unassigned work due today",
				ToolName:        "UteamupBriefingDecisions",
				HTTPMethod:      "GET",
				RESTPath:        "decisions",
				RejectExtraArgs: true,
				renderTable:     output.PrintDayDecisions,
			},
			{
				Name:        "role-pack",
				Description: "Read today's daily role-pack briefing (transcript, never SMS dispatch). This was 'briefing today' before",
				ToolName:    "UteamupBriefingDailyRead",
				HTTPMethod:  "GET",
				RESTPath:    "today",
			},
			{
				Name:        "get",
				Description: "Read one daily briefing by public GUID",
				ToolName:    "UteamupBriefingDailyRead",
				HTTPMethod:  "GET",
				RESTPath:    "{briefingGuid}",
				Args: []ArgDef{
					{Name: "briefingGuid", Description: "Public briefing GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "confirm",
				Description: "Confirm one HITL briefing decision after WorkOrder.Create recheck. SMS is not dispatched.",
				ToolName:    "UteamupBriefingDecisionPropose",
				HTTPMethod:  "POST",
				RESTPath:    "{briefingGuid}/confirm",
				Args: []ArgDef{
					{Name: "briefingGuid", Description: "Public briefing GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "option-key", BodyName: "optionKey", Description: "createWorkorder or scheduleInspection", Required: true, Type: "string"},
				},
			},
		},
	})
}
