package registry

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// Limits mirror the backend's ITScanFile v1 and ITEnvironmentScanSelectionModel checks.
const (
	itScanWrappedKeyBytes     = 384 // RSA-3072
	itScanMaxCiphertextBytes  = 2 * 1024 * 1024
	itScanMaxSelections       = 10000
	itScanMaxServiceNameRunes = 200
)

// itScanActions covers the review flow only. The CLI never scans a network, opens an inventory
// file or runs a suggested command: it moves the sealed file and shows what the server found.
func itScanActions() []Action {
	scanArg := []ArgDef{{Name: "scan-guid", BodyName: "scanGuid", Description: "Scan GUID", Type: "non-empty-uuid", Required: true}}
	return []Action{
		{
			Group: "scan", Name: "key", RejectExtraArgs: true,
			Description: "Get the company's public key for sealing an inventory file (use -o json for the whole key)",
			ToolName:    "UteamupITManagementScanKey",
			HTTPMethod:  "POST",
			RESTPath:    "scans/key",
		},
		{
			Group: "scan", Name: "upload", RejectExtraArgs: true,
			Description:         "Upload a sealed inventory file and show the review (use -o json to see every server and service)",
			ToolName:            "UteamupITManagementScanUpload",
			HTTPMethod:          "POST",
			RESTPath:            "scans/upload",
			SensitiveBodyFields: []string{"wrappedKey", "nonce", "ciphertext", "tag"},
			Flags: []FlagDef{
				{Name: "file", Short: "f", Description: "Sealed inventory file (JSON with keyGuid, wrappedKey, nonce, ciphertext and tag)", Type: "string", Required: true, RootJSONObjectFile: true},
				// The CLI cannot see inside a sealed file, so consent is only ever what the user states here.
				{Name: "confirm-network-authorization", QueryName: "confirmNetworkAuthorization", Description: "For a file with a network scan: you confirm that the company owns the scanned networks or has permission to scan them. Leave it out for a single server", Type: "bool", MustBeTrue: true},
			},
		},
		{
			Group: "scan", Name: "cloud", RejectExtraArgs: true,
			Description: "Read servers from the cloud channels that are already enrolled and show the review (use -o json to see every server and service)",
			ToolName:    "UteamupITManagementScanCloud",
			HTTPMethod:  "POST",
			RESTPath:    "scans/cloud",
		},
		{
			Group: "scan", Name: "show", RejectExtraArgs: true,
			Description: "Show a scan with each service's importance and reason (use -o json to see every server and service)",
			ToolName:    "UteamupITManagementScanShow",
			HTTPMethod:  "GET",
			RESTPath:    "scans/{scanGuid}",
			Args:        scanArg,
			Flags: []FlagDef{
				{Name: "changes-only", QueryName: "changesOnly", Description: "Only servers that are new or changed since the last scan", Type: "bool"},
			},
		},
		{
			Group: "scan", Name: "choose", RejectExtraArgs: true,
			Description: "Choose which services matter; services left out of the file keep their choice",
			ToolName:    "UteamupITManagementScanChoose",
			HTTPMethod:  "POST",
			RESTPath:    "scans/{scanGuid}/choose",
			Args:        scanArg,
			Flags: []FlagDef{
				{Name: "file", Short: "f", Description: `JSON file: {"selections":[{"hostGuid":"...","serviceName":"...","selected":true}]}`, Type: "string", Required: true, RootJSONObjectFile: true},
			},
		},
		{
			Group: "scan", Name: "import", RejectExtraArgs: true,
			Description: "Import the reviewed servers and start monitoring the chosen services; suggested commands are listed, never run",
			ToolName:    "UteamupITManagementScanImport",
			HTTPMethod:  "POST",
			RESTPath:    "scans/{scanGuid}/import",
			Args:        scanArg,
		},
		{
			Group: "scan", Name: "explain", RejectExtraArgs: true,
			Description: "Ask UPMate about an unknown service; without --approved-credits it only shows the price (needs the AI Assistant feature)",
			ToolName:    "UteamupITManagementScanExplain",
			HTTPMethod:  "POST",
			RESTPath:    "scans/{scanGuid}/explain",
			Args:        scanArg,
			Flags: []FlagDef{
				{Name: "host-guid", BodyName: "hostGuid", Description: "Server GUID (hostGuid) from the scan", Type: "non-empty-uuid", Required: true},
				{Name: "service-name", BodyName: "serviceName", Description: "Service name from the scan", Type: "string", Required: true},
				{Name: "approved-credits", BodyName: "approvedCredits", Description: "The price you were shown and accept", Type: "int"},
			},
		},
	}
}

// prepareITScan checks a scan request before it is sent. Errors name the field, never its content.
func prepareITScan(action Action, args map[string]any) error {
	switch action.ToolName {
	case "UteamupITManagementScanUpload":
		return validateITScanFile(args)
	case "UteamupITManagementScanChoose":
		return validateITScanSelections(args)
	case "UteamupITManagementScanExplain":
		if name, _ := args["serviceName"].(string); !validITScanServiceName(name) {
			return fmt.Errorf("--service-name must be 1 to %d characters", itScanMaxServiceNameRunes)
		}
		credits, given := args["approvedCredits"].(int)
		if !given {
			// The API reads an explicit null as "tell me the price".
			args["approvedCredits"] = nil
		} else if credits < 0 {
			return fmt.Errorf("--approved-credits cannot be negative")
		}
	}
	return nil
}

func validateITScanFile(args map[string]any) error {
	fields := []struct {
		name     string
		min, max int
	}{
		{"wrappedKey", itScanWrappedKeyBytes, itScanWrappedKeyBytes},
		{"nonce", 12, 12},
		{"ciphertext", 1, itScanMaxCiphertextBytes},
		{"tag", 16, 16},
	}
	// An exact field count also stops an unsealed inventory from leaving the computer.
	if !validITScanGUID(args["keyGuid"]) || len(args) != len(fields)+1 {
		return fmt.Errorf("--file is not a sealed inventory file: it must hold exactly keyGuid, wrappedKey, nonce, ciphertext and tag")
	}
	for _, field := range fields {
		text, _ := args[field.name].(string)
		// The decoder skips line breaks; the API does not accept them as standard base64.
		decoded, err := base64.StdEncoding.Strict().DecodeString(text)
		if err != nil || strings.ContainsAny(text, "\r\n") || len(decoded) < field.min || len(decoded) > field.max {
			return fmt.Errorf("--file is not a valid sealed inventory file: %s is missing, damaged or has the wrong size", field.name)
		}
	}
	return nil
}

func validateITScanSelections(args map[string]any) error {
	selections, _ := args["selections"].([]any)
	// scanGuid is the only other field; it moves to the route.
	if len(args) != 2 || len(selections) == 0 || len(selections) > itScanMaxSelections {
		return fmt.Errorf("--file must hold only \"selections\", a list of 1 to %d choices", itScanMaxSelections)
	}
	seen := make(map[string]struct{}, len(selections))
	for index, entry := range selections {
		choice, _ := entry.(map[string]any)
		name, _ := choice["serviceName"].(string)
		_, selected := choice["selected"].(bool)
		if len(choice) != 3 || !validITScanGUID(choice["hostGuid"]) || !validITScanServiceName(name) || !selected {
			return fmt.Errorf("selection %d must hold exactly hostGuid (GUID), serviceName (text) and selected (true or false)", index+1)
		}
		key := strings.ToLower(choice["hostGuid"].(string) + "/" + name)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("selection %d repeats a service that is already in the file", index+1)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validITScanGUID(value any) bool {
	text, _ := value.(string)
	return uuidValuePattern.MatchString(text) && text != emptyUUIDValue
}

func validITScanServiceName(name string) bool {
	return strings.TrimSpace(name) != "" && len([]rune(name)) <= itScanMaxServiceNameRunes
}
