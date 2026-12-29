package registry

import (
	"fmt"
	"strings"
)

func vendorProfileActions() []Action {
	guid := []ArgDef{{Name: "vendorGuid", Description: "Vendor public GUID", Required: true, Type: "non-empty-uuid"}}
	profile := FlagDef{Name: "include-profile", Description: "Return the supplier logo and contact directory", Type: "bool", QueryName: "includeProfile"}
	model := jsonFlag()
	model.Required = true
	model.Description = "Complete vendor JSON. Include documentGuids to retain links. Omit contactDirectory to preserve it or supply additionalEmails, primaryLocationEmails, primaryLocationWebsites and locations with emails and websites. Use clearLogo to remove the logo."
	logo := FlagDef{Name: "logo", Description: "PNG or JPEG vendor logo file (up to 2 MB)", Type: "string", UploadFile: true, BodyName: "logoFile"}
	sensitive := []string{"email", "phoneNumber", "street", "contactDirectory", "Email", "PhoneNumber", "Street", "ContactDirectory"}
	get := Action{Name: "get", Description: "Get a vendor by public GUID", ToolName: "UteamupVendorGet",
		HTTPMethod: "GET", RESTPath: "{vendorGuid}", Args: guid, Flags: []FlagDef{profile}, RejectExtraArgs: true}
	byGUID := get
	byGUID.Name = "get-by-guid"
	return []Action{
		crudActions("Vendor")[0], get,
		{Name: "create", Description: "Create a vendor with an optional logo and locations", ToolName: "UteamupVendorCreate",
			Flags: []FlagDef{model, logo, profile}, RejectExtraArgs: true, SensitiveBodyFields: sensitive},
		{Name: "update", Description: "Replace a vendor by public GUID using a complete vendor record", ToolName: "UteamupVendorUpdate",
			RESTPath: "{vendorGuid}", Args: guid, Flags: []FlagDef{model, logo, profile}, RejectExtraArgs: true, SensitiveBodyFields: sensitive},
		byGUID,
	}
}

// Only the mixed logo + model request needs ASP.NET's indexed multipart fields.
// Normal writes keep their JSON shape. Never serialize a nested object as a string.
func vendorLogoFields(input map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(input))
	var clearDirectory, clearLinks, directorySupplied, contactsSupplied bool
	for key, value := range input {
		if strings.ContainsAny(key, ".[]\r\n") || strings.EqualFold(key, "logoFile") {
			return nil, fmt.Errorf("use vendor model fields and supply the logo with --logo")
		}
		switch strings.ToLower(key) {
		case "clearlogo":
			if value != false && value != nil {
				return nil, fmt.Errorf("clearLogo and --logo cannot be used together")
			}
		case "clearcontactdirectory", "clearcontactlinks":
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("vendor clear flags must be booleans")
			}
			if strings.EqualFold(key, "clearContactDirectory") {
				clearDirectory = flag
			} else {
				clearLinks = flag
			}
		case "contactdirectory":
			if value != nil {
				directorySupplied = true
				if err := appendVendorDirectory(out, value); err != nil {
					return nil, err
				}
			}
		case "contactguids":
			if list, ok := value.([]any); ok && len(list) == 0 {
				out["clearContactLinks"] = true
			} else {
				contactsSupplied = value != nil
				out[key] = value
			}
		default:
			out[key] = value
		}
	}
	if clearDirectory && directorySupplied || clearLinks && contactsSupplied {
		return nil, fmt.Errorf("cannot clear and replace vendor contacts in one request")
	}
	if clearDirectory {
		out["clearContactDirectory"] = true
	}
	if clearLinks {
		out["clearContactLinks"] = true
	}
	return out, nil
}

func appendVendorDirectory(out map[string]any, value any) error {
	directory, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("contactDirectory must be an object")
	}
	const prefix = "contactDirectory."
	before := len(out)
	for key, entry := range directory {
		switch strings.ToLower(key) {
		case "additionalemails", "primarylocationemails", "primarylocationwebsites":
			items, ok := entry.([]any)
			if !ok {
				return fmt.Errorf("vendor contact lists must be arrays")
			}
			if err := validateVendorContactList(items); err != nil {
				return err
			}
			if len(items) > 0 {
				out[prefix+key] = items
			}
		case "locations":
			rows, ok := entry.([]any)
			if !ok {
				return fmt.Errorf("locations must be an array")
			}
			for index, item := range rows {
				row, ok := item.(map[string]any)
				if !ok || len(row) == 0 {
					return fmt.Errorf("locations[%d] must be a nonempty object", index)
				}
				hasAddress := false
				for field, content := range row {
					switch strings.ToLower(field) {
					case "name", "street", "city", "state", "postalcode", "country":
						if content != nil {
							text, ok := content.(string)
							if !ok {
								return fmt.Errorf("invalid vendor location text at index %d", index)
							}
							hasAddress = hasAddress || strings.TrimSpace(text) != ""
						}
					case "emails", "websites":
						items, ok := content.([]any)
						if !ok || validateVendorContactList(items) != nil {
							return fmt.Errorf("invalid vendor contacts at index %d", index)
						}
					default:
						return fmt.Errorf("unknown vendor location field at index %d", index)
					}
					out[fmt.Sprintf("%slocations[%d].%s", prefix, index, field)] = content
				}
				if !hasAddress {
					return fmt.Errorf("locations[%d] needs a name or address", index)
				}
			}
		default:
			return fmt.Errorf("unknown contactDirectory field")
		}
	}
	if len(out) == before {
		out["clearContactDirectory"] = true
	}
	return nil
}

func validateVendorContactList(items []any) error {
	for _, item := range items {
		text, ok := item.(string)
		if !ok || strings.TrimSpace(text) == "" {
			return fmt.Errorf("vendor contact lists require nonempty text")
		}
	}
	return nil
}
