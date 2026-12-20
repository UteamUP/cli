package registry

import (
	"strings"
	"testing"
)

// The workorder-quote-request domain mirrors the RFQ MCP tools from UTE-4318
// and the GUID routes on WorkorderQuoteRequestController. A typo in a tool
// name or route ships a command that always 404s.

func quoteRequestDomain(t *testing.T) *Domain {
	t.Helper()
	d := findDomain("workorder-quote-request")
	if d == nil {
		t.Fatal("expected workorder-quote-request domain to be registered")
	}
	return d
}

func TestQuoteRequestDomainPathAndAlias(t *testing.T) {
	d := quoteRequestDomain(t)
	if d.APIPath != "/api/workorder-quote-requests" {
		t.Errorf("APIPath = %q, want /api/workorder-quote-requests", d.APIPath)
	}
	hasAlias := false
	for _, alias := range d.Aliases {
		if alias == "rfq" {
			hasAlias = true
		}
	}
	if !hasAlias {
		t.Errorf("expected the rfq alias, got %v", d.Aliases)
	}
}

func TestQuoteRequestActionsMatchBackendContract(t *testing.T) {
	d := quoteRequestDomain(t)
	cases := []struct {
		name, tool, method, path string
		mcpOnly                  bool
	}{
		{"list", "UteamupWorkorderQuoteRequestList", "", "workorder/by-guid/{workorderGuid}", false},
		{"get", "UteamupWorkorderQuoteRequestGet", "", "by-guid/{quoteRequestGuid}", false},
		{"project-list", "UteamupWorkorderQuoteRequestList", "", "project/{projectGuid}", false},
		{"project-get", "UteamupWorkorderQuoteRequestGet", "", "project/{projectGuid}/{quoteRequestGuid}", false},
		{"orders", "UteamupWorkorderQuoteRequestOrders", "", "workorder/by-guid/{workorderGuid}/purchase-orders", false},
		{"project-orders", "UteamupWorkorderQuoteRequestOrders", "", "project/{projectGuid}/purchase-orders", false},
		{"mail-routes", "UteamupWorkorderQuoteRequestMailRoutes", "", "", true},
		{"create", "UteamupWorkorderQuoteRequestCreate", "", "", true},
		{"send", "UteamupWorkorderQuoteRequestSend", "", "", true},
		{"accept", "UteamupWorkorderQuoteRequestAccept", "POST", "by-guid/{quoteRequestGuid}/suppliers/by-guid/{supplierGuid}/accept", false},
		{"project-accept", "UteamupWorkorderQuoteRequestAccept", "POST", "project/{projectGuid}/{quoteRequestGuid}/suppliers/by-guid/{supplierGuid}/accept", false},
		{"record-reply", "UteamupWorkorderQuoteRequestRecordReply", "", "", true},
		{"record-customer-reply", "UteamupWorkorderQuoteRequestRecordCustomerReply", "", "", true},
	}
	for _, c := range cases {
		a := findAction(d, c.name)
		if a == nil {
			t.Errorf("expected %s action", c.name)
			continue
		}
		if a.ToolName != c.tool {
			t.Errorf("%s: tool = %q, want %q", c.name, a.ToolName, c.tool)
		}
		if a.HTTPMethod != c.method || a.RESTPath != c.path || a.MCPOnly != c.mcpOnly {
			t.Errorf("%s: route = %s %q mcpOnly=%v, want %s %q mcpOnly=%v",
				c.name, a.HTTPMethod, a.RESTPath, a.MCPOnly, c.method, c.path, c.mcpOnly)
		}
	}
	if len(d.Actions) != len(cases) {
		t.Errorf("workorder-quote-request has %d actions, want %d", len(d.Actions), len(cases))
	}
}

func TestQuoteReplyDownloadsUseTheSeparateDocumentPermission(t *testing.T) {
	domain := quoteRequestDomain(t)
	for _, name := range []string{"get", "project-get"} {
		action := findAction(domain, name)
		if action == nil || !strings.Contains(action.Description, "documentGuid") || !strings.Contains(action.Description, "Document.View") {
			t.Errorf("%s must explain how to download saved reply files", name)
		}
	}
	documents := findDomain("document-upload")
	if documents == nil {
		t.Fatal("document-upload domain is required to fetch a reply attachment")
	}
	download := findAction(documents, "download-link")
	if download == nil || !download.MCPOnly || !download.DisableResponseExport || len(download.Args) != 1 ||
		download.Args[0].Name != "documentGuid" || download.Args[0].Type != "uuid" || !download.Args[0].Required {
		t.Fatal("saved attachments require a separate, non-exported download link by document GUID")
	}
}

func TestQuoteRequestMCPToolNamesAreSnakeCase(t *testing.T) {
	d := quoteRequestDomain(t)
	want := map[string]string{
		"orders":         "uteamup_workorder_quote_request_orders",
		"project-orders": "uteamup_workorder_quote_request_orders",
		"mail-routes":    "uteamup_workorder_quote_request_mail_routes",
		"create":         "uteamup_workorder_quote_request_create",
		"send":           "uteamup_workorder_quote_request_send",
	}
	for name, tool := range want {
		if got := mcpToolName(findAction(d, name).ToolName); got != tool {
			t.Errorf("%s: MCP tool = %q, want %q", name, got, tool)
		}
	}
}

func TestQuoteRequestRESTPathsAreGuidKeyed(t *testing.T) {
	d := quoteRequestDomain(t)
	const qr = "11111111-1111-1111-1111-111111111111"
	const sup = "22222222-2222-2222-2222-222222222222"
	const wo = "33333333-3333-3333-3333-333333333333"
	cases := []struct {
		action string
		args   map[string]any
		want   string
	}{
		{"orders", map[string]any{"workorderGuid": wo}, "/api/workorder-quote-requests/workorder/by-guid/" + wo + "/purchase-orders"},
		{"project-orders", map[string]any{"projectGuid": wo}, "/api/workorder-quote-requests/project/" + wo + "/purchase-orders"},
		{"list", map[string]any{"workorderGuid": wo}, "/api/workorder-quote-requests/workorder/by-guid/" + wo},
		{"get", map[string]any{"quoteRequestGuid": qr}, "/api/workorder-quote-requests/by-guid/" + qr},
		{"accept", map[string]any{"quoteRequestGuid": qr, "supplierGuid": sup, "currency": "ISK"},
			"/api/workorder-quote-requests/by-guid/" + qr + "/suppliers/by-guid/" + sup + "/accept"},
	}
	for _, c := range cases {
		a := findAction(d, c.action)
		got, consumed := buildRESTPath(d, *a, c.args)
		if got != c.want {
			t.Errorf("%s: path = %q, want %q", c.action, got, c.want)
		}
		for _, name := range consumed {
			if name == "currency" {
				t.Errorf("%s: body field currency must not be consumed by the path", c.action)
			}
		}
	}
	for _, name := range []string{"list", "get", "send", "accept"} {
		for _, arg := range findAction(d, name).Args {
			if arg.Type != "uuid" || !arg.Required {
				t.Errorf("%s: arg %s must be a required uuid, got %+v", name, arg.Name, arg)
			}
		}
	}
}

// create addresses the work order by GUID and send previews unless the user
// explicitly passes --confirmed, matching the MCP confirmation gate.
func TestQuoteRequestCreateAndSendFlags(t *testing.T) {
	d := quoteRequestDomain(t)
	flags := map[string]FlagDef{}
	for _, f := range findAction(d, "create").Flags {
		flags[f.Name] = f
	}
	for name, body := range map[string]string{
		"workorder-guid": "workorderGuid", "vendor-guids": "vendorGuids", "supplier-emails": "supplierEmails",
		"document-guids": "documentGuids", "attachment-urls": "attachmentUrls",
		"sender-mode": "senderMode", "sender-email": "senderEmail",
		"project-guid": "projectGuid", "customer-offer-file": "customerOffer",
	} {
		f, ok := flags[name]
		if !ok || f.BodyName != body {
			t.Errorf("create: flag %s must map to %s, got %+v", name, body, f)
		}
	}
	for _, name := range []string{"subject", "body"} {
		if !flags[name].Required {
			t.Errorf("create: flag %s must be required", name)
		}
	}
	if flags["workorder-guid"].Required || flags["project-guid"].Required || !flags["customer-offer-file"].JSONFile {
		t.Error("create must support either source and read a structured customer offer")
	}
	if !strings.Contains(flags["customer-offer-file"].Description, "priced lines") {
		t.Error("create customer offer file must accept priced lines as well as a typed total")
	}
	for _, name := range []string{"list", "get", "project-list", "project-get"} {
		action := findAction(d, name)
		if action == nil || !strings.Contains(action.Description, "variance") {
			t.Errorf("%s must mention quoted versus estimated versus actual variance", name)
		}
	}
	if _, ok := flags["workorder-id"]; ok {
		t.Error("create must not accept an integer work order id")
	}

	send := findAction(d, "send")
	if len(send.Flags) != 3 || send.Flags[0].Name != "confirmed" || send.Flags[0].Type != "bool" || send.Flags[0].Default != false ||
		send.Flags[1].BodyName != "reviewedRevision" || send.Flags[1].Type != "non-empty-uuid" || send.Flags[2].BodyName != "projectGuid" {
		t.Errorf("send: expected --confirmed defaulting to false, --reviewed-revision and optional --project-guid, got %+v", send.Flags)
	}
}
