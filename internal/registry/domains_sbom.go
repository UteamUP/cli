package registry

import (
	"fmt"
	"regexp"
	"strings"
)

const sbomAffectedTool = "uteamup_it_management_security_affected"

var cveIDPattern = regexp.MustCompile(`^CVE-[0-9]{4}-[0-9]{4,19}$`)

func init() {
	Register(&Domain{
		Name:        "sbom",
		Description: "Inspect SBOM-affected assets and linked work orders",
		APIPath:     "/api/itmanagement/security",
		Actions: []Action{
			{
				Name:            "affected",
				Description:     "List candidate assets and linked work orders for one CVE ID or part GUID (no assurance)",
				ToolName:        sbomAffectedTool,
				HTTPMethod:      "GET",
				RESTPath:        "affected",
				RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "target", Description: "CVE ID or part public GUID", Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "cve-id", BodyName: "cveId", Description: "CVE identifier (for example CVE-2024-1234)", Type: "string"},
					{Name: "part-guid", BodyName: "partGuid", Description: "Part public GUID", Type: "string"},
					{Name: "page", Description: "Page number (default 1)", Type: "int", Default: 1},
					{Name: "page-size", BodyName: "pageSize", Description: "Page size (default 50)", Type: "int", Default: 50},
				},
			},
		},
	})
}

// prepareSBOMAffected maps the positional target to cveId or partGuid and requires exactly one of them.
func prepareSBOMAffected(action Action, args map[string]any) error {
	if action.ToolName != sbomAffectedTool {
		return nil
	}
	text := func(key string) string {
		value, _ := args[key].(string)
		delete(args, key)
		return strings.TrimSpace(value)
	}
	target, cveID, partGUID := text("target"), text("cveId"), text("partGuid")

	given := 0
	for _, value := range []string{target, cveID, partGUID} {
		if value != "" {
			given++
		}
	}
	if given != 1 {
		return fmt.Errorf("provide exactly one CVE ID or part GUID")
	}
	if uuidValuePattern.MatchString(target) {
		partGUID = target
	} else if target != "" {
		cveID = target
	}

	if partGUID != "" {
		if !uuidValuePattern.MatchString(partGUID) || partGUID == emptyUUIDValue {
			return fmt.Errorf("the part GUID must be a non-empty GUID")
		}
		args["partGuid"] = partGUID
	} else {
		cveID = strings.ToUpper(cveID)
		if !cveIDPattern.MatchString(cveID) {
			return fmt.Errorf("use a CVE ID such as CVE-2024-1234 or a part GUID")
		}
		args["cveId"] = cveID
	}
	for _, key := range []string{"page", "pageSize"} {
		if value, ok := args[key].(int); ok && value < 1 {
			return fmt.Errorf("page and page size must be at least 1")
		}
	}
	return nil
}
