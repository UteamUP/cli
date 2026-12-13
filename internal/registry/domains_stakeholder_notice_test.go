package registry

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

const stakeholderNoticeTestItemGUID = "66666666-6666-4666-8666-666666666666"

func TestStakeholderNoticeAndRuleActionsMirrorTheBackendRoutes(t *testing.T) {
	tests := []struct {
		domain, action, tool, method, path string
		args                               map[string]any
	}{
		{"stakeholder-notice", "channels", "UteamupStakeholderNoticeChannels", "GET", "/api/stakeholdernotices/channels", nil},
		{"stakeholder-notice", "impact", "UteamupStakeholderNoticeImpact", "GET", "/api/stakeholdernotices/impact", nil},
		{"stakeholder-notice", "send", "UteamupStakeholderNoticeSend", "POST", "/api/stakeholdernotices", nil},
		{"stakeholder-notice", "list", "UteamupStakeholderNoticeList", "GET", "/api/stakeholdernotices", nil},
		{"stakeholder-notice", "get", "UteamupStakeholderNoticeGet", "GET", "/api/stakeholdernotices/" + codingTestGUID,
			map[string]any{"noticeGuid": codingTestGUID}},
		{"notification-rule", "list", "UteamupNotificationRuleList", "GET", "/api/notificationrules", nil},
		{"notification-rule", "get", "UteamupNotificationRuleGet", "GET", "/api/notificationrules/by-guid/" + codingTestGUID,
			map[string]any{"ruleGuid": codingTestGUID}},
		{"notification-rule", "create", "UteamupNotificationRuleCreate", "POST", "/api/notificationrules", nil},
		{"notification-rule", "update", "UteamupNotificationRuleUpdate", "PUT", "/api/notificationrules/by-guid/" + codingTestGUID,
			map[string]any{"ruleGuid": codingTestGUID}},
	}
	counts := map[string]int{}
	for _, test := range tests {
		counts[test.domain]++
	}
	for name, want := range counts {
		domain := findDomain(name)
		if domain == nil {
			t.Fatalf("expected %s domain to be registered", name)
		}
		if len(domain.Actions) != want {
			t.Errorf("%s has %d actions, test covers %d", name, len(domain.Actions), want)
		}
	}
	for _, test := range tests {
		t.Run(test.domain+"/"+test.action, func(t *testing.T) {
			domain := findDomain(test.domain)
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on %s", test.action, test.domain)
			}
			if action.ToolName != test.tool || action.HTTPMethod != test.method {
				t.Errorf("tool/method = %q %q, want %q %q", action.ToolName, action.HTTPMethod, test.tool, test.method)
			}
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			if path, _ := buildRESTPath(domain, *action, args); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
		})
	}
}

func TestStakeholderNoticeImpactSendsTheAudienceOnTheQuery(t *testing.T) {
	request, err := runCodingCommand(t, "stakeholder-notice", "impact",
		"--code-guid", codingTestGUID, "--starts-at", "2027-01-10T08:00:00Z", "--ends-at", "2027-01-10T16:00:00Z",
		"--channels", "19", "--recipient-user-guids", codingTestGUID+","+stakeholderNoticeTestItemGUID,
		"--recipient-role-guids", stakeholderNoticeTestItemGUID, "--include-partner-tenants")
	if err != nil {
		t.Fatalf("impact: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/stakeholdernotices/impact" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	query := request.query
	if query.Get("codeGuid") != codingTestGUID || query.Get("startsAt") != "2027-01-10T08:00:00Z" ||
		query.Get("endsAt") != "2027-01-10T16:00:00Z" || query.Get("channels") != "19" || query.Get("includePartnerTenants") != "true" {
		t.Errorf("query = %v", query)
	}
	users := query["recipientUserGuids"]
	if len(users) != 2 || users[0] != codingTestGUID || users[1] != stakeholderNoticeTestItemGUID {
		t.Errorf("recipientUserGuids = %v, want each GUID repeated on the query", users)
	}
	if roles := query["recipientRoleGuids"]; len(roles) != 1 || roles[0] != stakeholderNoticeTestItemGUID {
		t.Errorf("recipientRoleGuids = %v", roles)
	}
	if len(request.body) != 0 {
		t.Errorf("impact sent a body: %#v", request.body)
	}
}

func TestStakeholderNoticeImpactDefaultsToInApp(t *testing.T) {
	request, err := runCodingCommand(t, "stakeholder-notice", "impact",
		"--code-guid", codingTestGUID, "--starts-at", "2027-01-10T08:00:00Z", "--ends-at", "2027-01-10T16:00:00Z")
	if err != nil {
		t.Fatalf("impact: %v", err)
	}
	if request.query.Get("channels") != "1" {
		t.Errorf("channels = %q, want the in-app default 1", request.query.Get("channels"))
	}
}

func TestStakeholderNoticeSendSendsTheConfirmedNotice(t *testing.T) {
	request, err := runCodingCommand(t, "stakeholder-notice", "send",
		"--code-guid", codingTestGUID, "--starts-at", "2027-01-10T08:00:00Z", "--ends-at", "2027-01-10T16:00:00Z",
		"--title", "Planned outage", "--message", "Line out 08-16", "--channels", "19",
		"--recipient-user-guids", stakeholderNoticeTestItemGUID, "--include-partner-tenants",
		"--plan-guid", stakeholderNoticeTestItemGUID, "--confirm")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/stakeholdernotices" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	want := map[string]any{
		"codeGuid": codingTestGUID, "startsAt": "2027-01-10T08:00:00Z", "endsAt": "2027-01-10T16:00:00Z",
		"title": "Planned outage", "message": "Line out 08-16", "channels": float64(19), "includePartnerTenants": true,
		"planGuid": stakeholderNoticeTestItemGUID, "confirm": true,
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	users, ok := request.body["recipientUserGuids"].([]any)
	if !ok || len(users) != 1 || users[0] != stakeholderNoticeTestItemGUID {
		t.Errorf("recipientUserGuids = %#v", request.body["recipientUserGuids"])
	}
}

func TestStakeholderNoticeSendRequiresAnExplicitConfirm(t *testing.T) {
	base := []string{"send", "--code-guid", codingTestGUID, "--starts-at", "2027-01-10T08:00:00Z",
		"--ends-at", "2027-01-10T16:00:00Z", "--title", "Planned outage"}
	cases := [][]string{
		base,
		append(append([]string{}, base...), "--confirm=false"),
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "stakeholder-notice", args...)
		if err == nil {
			t.Fatalf("%v: expected a confirm error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestNotificationRuleCreateSendsTheAlertingFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recipients.json")
	content := `{"userGuids":["` + stakeholderNoticeTestItemGUID + `"],"roleGuids":[],"partnerTenants":true,` +
		`"teams":{"teamId":"team-1","channelId":"channel-1"}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write recipients: %v", err)
	}
	request, err := runCodingCommand(t, "notification-rule", "create",
		"--trigger-type", "PartnerChangePlanned", "--channels", "113", "--code-guid", codingTestGUID,
		"--minimum-criticality", "A", "--recipient-group-file", path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/notificationrules" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.body["triggerType"] != "PartnerChangePlanned" || request.body["channels"] != float64(113) ||
		request.body["codeGuid"] != codingTestGUID || request.body["minimumCriticality"] != "A" {
		t.Errorf("body = %#v", request.body)
	}
	group, ok := request.body["recipientGroup"].(map[string]any)
	if !ok || group["partnerTenants"] != true {
		t.Fatalf("recipientGroup = %#v", request.body["recipientGroup"])
	}
	if teams, ok := group["teams"].(map[string]any); !ok || teams["channelId"] != "channel-1" {
		t.Errorf("recipientGroup.teams = %#v", group["teams"])
	}
	if _, sent := request.body["isActive"]; sent {
		t.Errorf("isActive sent without --active: %#v", request.body)
	}
}

func TestNotificationRuleUpdateTargetsTheRuleGuid(t *testing.T) {
	request, err := runCodingCommand(t, "notification-rule", "update", codingTestGUID,
		"--trigger-type", "WeatherAlertOnCode", "--active=false")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if request.method != http.MethodPut || request.path != "/api/notificationrules/by-guid/"+codingTestGUID {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.body["isActive"] != false || request.body["triggerType"] != "WeatherAlertOnCode" {
		t.Errorf("body = %#v", request.body)
	}
	if _, leaked := request.body["ruleGuid"]; leaked {
		t.Errorf("ruleGuid leaked into the body: %#v", request.body)
	}
}

func TestStakeholderNoticeAndRuleRejectInvalidInputBeforeSending(t *testing.T) {
	cases := []struct {
		domain string
		args   []string
	}{
		{"stakeholder-notice", []string{"impact", "--starts-at", "s", "--ends-at", "e"}},
		{"stakeholder-notice", []string{"impact", "--code-guid", "nope", "--starts-at", "s", "--ends-at", "e"}},
		{"stakeholder-notice", []string{"send", "--code-guid", codingTestGUID, "--starts-at", "s", "--ends-at", "e", "--confirm"}},
		{"stakeholder-notice", []string{"send", "--code-guid", codingTestGUID, "--starts-at", "s", "--ends-at", "e",
			"--title", "x", "--plan-guid", "nope", "--confirm"}},
		{"stakeholder-notice", []string{"get", "not-a-guid"}},
		{"notification-rule", []string{"create"}},
		{"notification-rule", []string{"create", "--trigger-type", "PlanNotice", "--minimum-criticality", "Extreme"}},
		{"notification-rule", []string{"create", "--trigger-type", "PlanNotice", "--code-guid", "nope"}},
		{"notification-rule", []string{"update", "not-a-guid", "--trigger-type", "PlanNotice"}},
	}
	for _, test := range cases {
		request, err := runCodingCommand(t, test.domain, test.args...)
		if err == nil {
			t.Fatalf("%s %v: expected a validation error", test.domain, test.args)
		}
		if request != nil {
			t.Fatalf("%s %v: sent %s %s", test.domain, test.args, request.method, request.path)
		}
	}
}
