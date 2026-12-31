package registry

import (
	"fmt"
	"strings"
)

func assetSisters() Action {
	return Action{
		Name: "sisters", Description: "Preview. Compare visible machines of one manufacturer and model. Only a person can confirm a pair. Does not create work",
		ToolName: "UteamupAssetSisters", HTTPMethod: "GET", RESTBasePath: "/api/v1/assets", RESTPath: "{assetGuid}/sisters",
		RejectExtraArgs: true, DisableResponseExport: true,
		Args: []ArgDef{{Name: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Source machine public GUID"}},
		Flags: []FlagDef{
			{Name: "candidate-guid", QueryName: "candidateGuid", BodyName: "candidateGuid", Type: "non-empty-uuid", Description: "Only compare this other machine. Omit --after"},
			{Name: "after", QueryName: "after", Type: "non-empty-uuid", Description: "Next cursor for this source. Omit --candidate-guid"},
			{Name: "failure-guid", QueryName: "failureGuid", BodyName: "failureGuid", Type: "non-empty-uuid", Description: "One visible failure on the source machine to consider for an inspection suggestion"},
		},
	}
}

func validateSisterQuery(action Action, args, query map[string]any) error {
	if action.ToolName != "UteamupAssetSisters" {
		return nil
	}
	if query["candidateGuid"] != nil && query["after"] != nil {
		return fmt.Errorf("use either --candidate-guid or --after")
	}
	for _, name := range []string{"candidateGuid", "after"} {
		if value := query[name]; value != nil && strings.EqualFold(strings.TrimSpace(fmt.Sprint(value)), strings.TrimSpace(fmt.Sprint(args["assetGuid"]))) {
			return fmt.Errorf("the source cannot be its own candidate or cursor")
		}
	}
	return nil
}
