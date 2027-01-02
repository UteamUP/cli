package registry

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

func init() {
	Register(&Domain{
		Name:        "webhook",
		Aliases:     []string{"webhooks"},
		Description: "Send UteamUP events to Slack, Microsoft Teams or your own HTTPS address",
		APIPath:     "/api/webhooks",
		Actions: []Action{
			{
				Name: "create",
				Description: "Create a webhook subscription. A json webhook needs a signing secret of 16 to 512 characters, " +
					"given with --secret-file or --secret-stdin; Slack and Teams need none. The address is masked in the output",
				// REST only: there is no MCP tool for webhook subscriptions.
				ToolName:        "WebhookSubscriptionCreate",
				HTTPMethod:      "POST",
				RESTPath:        "subscriptions",
				RejectExtraArgs: true,
				// A Slack or Teams address lets anyone who has it post to the channel.
				SensitiveBodyFields: []string{"url"},
				MaskedURLFields:     []string{"url"},
				Flags: []FlagDef{
					{Name: "name", Description: "Name shown in UteamUP", Required: true, Type: "string"},
					{Name: "url", Description: "HTTPS address that receives the events", Required: true, Type: "string"},
					{Name: "events", Description: "Comma-separated event types, e.g. alert.critical,approval.requested,workorder.created", Required: true, Type: "stringSlice"},
					{Name: "format", Description: "slack, teams or json; omit to let the address decide", Type: "string", AllowedValues: []string{"slack", "teams", "json"}},
					{Name: "secret", Description: "Signing secret for json webhooks", Type: "string", Sensitive: true, Hidden: true},
				},
			},
		},
	})
}

// prepareWebhookCreate trims the event names and refuses an empty list, because
// the server reads an empty list as "every event".
func prepareWebhookCreate(domain *Domain, action Action, args map[string]any) error {
	if domain.Name != "webhook" || action.Name != "create" {
		return nil
	}
	values, _ := args["events"].([]string)
	events := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			events = append(events, value)
		}
	}
	if len(events) == 0 {
		return fmt.Errorf("--events needs at least one event type")
	}
	args["events"] = events
	return nil
}

// maskURLFields keeps only the scheme and host of the named root fields.
func maskURLFields(data json.RawMessage, fields []string) (json.RawMessage, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil {
		// The parse error is not wrapped: it could quote the address.
		return nil, fmt.Errorf("the request succeeded, but its response could not be read safely")
	}
	for _, field := range fields {
		raw, exists := payload[field]
		if !exists {
			continue
		}
		masked := "[REDACTED]"
		var address string
		if json.Unmarshal(raw, &address) == nil {
			if parsed, err := url.Parse(address); err == nil && parsed.Scheme != "" && parsed.Host != "" {
				masked = parsed.Scheme + "://" + parsed.Host + "/[REDACTED]"
			}
		}
		encoded, err := json.Marshal(masked)
		if err != nil {
			return nil, err
		}
		payload[field] = encoded
	}
	return json.Marshal(payload)
}
