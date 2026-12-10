package registry

import (
	"encoding/json"
	"net/http"
	"testing"
)

const testPropertyGUID = "33000000-0000-0000-0000-000000000001"

// The homeproperty commands mirror HomePropertyController (api/homeproperty); every property is
// addressed by GUID and the tenant comes from the session.
func TestHomePropertyCommandsMatchTheBackendRoutes(t *testing.T) {
	d := findDomain("homeproperty")
	if d == nil {
		t.Fatal("expected homeproperty domain to be registered")
	}
	if d.APIPath != "/api/homeproperty" {
		t.Fatalf("APIPath = %q, want /api/homeproperty", d.APIPath)
	}

	property := map[string]any{"propertyGuid": testPropertyGUID}
	cases := []struct {
		action, method, tool string
		args                 map[string]any
		path                 string
	}{
		{"list", "GET", "uteamup_homeproperty_list", nil, "/api/homeproperty"},
		{"get", "GET", "uteamup_homeproperty_get", property, "/api/homeproperty/" + testPropertyGUID},
		{"create", "POST", "uteamup_homeproperty_create", nil, "/api/homeproperty"},
		{"update", "PUT", "uteamup_homeproperty_update", property, "/api/homeproperty/" + testPropertyGUID},
		{"archive", "POST", "uteamup_homeproperty_archive", property, "/api/homeproperty/" + testPropertyGUID + "/archive"},
		{"restore", "POST", "uteamup_homeproperty_restore", property, "/api/homeproperty/" + testPropertyGUID + "/restore"},
		{"condition", "GET", "uteamup_homeproperty_condition_sheet", property, "/api/homeproperty/" + testPropertyGUID + "/condition"},
	}
	if len(d.Actions) != len(cases) {
		t.Errorf("homeproperty has %d actions, want %d", len(d.Actions), len(cases))
	}
	for _, c := range cases {
		action := findAction(d, c.action)
		if action == nil {
			t.Errorf("expected %s action on homeproperty", c.action)
			continue
		}
		if action.MCPOnly || !action.RejectExtraArgs {
			t.Errorf("%s must call REST and reject extra arguments", c.action)
		}
		if action.HTTPMethod != c.method || action.ToolName != c.tool {
			t.Errorf("%s = %s via %s, want %s via %s", c.action, action.HTTPMethod, action.ToolName, c.method, c.tool)
		}
		args := c.args
		if args == nil {
			args = map[string]any{}
		}
		if path, _ := buildRESTPath(d, *action, args); path != c.path {
			t.Errorf("%s path = %q, want %q", c.action, path, c.path)
		}
		if len(action.Args) != len(c.args) {
			t.Errorf("%s takes %d positional args, want %d", c.action, len(action.Args), len(c.args))
		}
		for _, arg := range action.Args {
			if arg.Type != "non-empty-uuid" {
				t.Errorf("%s positional %s must be a non-empty GUID", c.action, arg.Name)
			}
		}
		for name := range flagsToMap(action.Flags) {
			switch name {
			case "id", "asset-id", "location-id", "tenant-id", "tenant-guid":
				t.Errorf("%s must not take an identity or integer id flag (--%s)", c.action, name)
			}
		}
	}
}

func TestHomePropertyFlagsMapToTheBackendModel(t *testing.T) {
	d := findDomain("homeproperty")
	create := flagsToMap(findAction(d, "create").Flags)
	update := flagsToMap(findAction(d, "update").Flags)

	want := map[string]string{
		"name": "name", "kind": "kind", "street": "street", "postal-code": "postalCode", "city": "city", "country": "country",
		"area-sq-m": "areaSqM", "build-year": "buildYear", "construction-material": "constructionMaterial", "heating-type": "heatingType",
		"roof-renewed-year": "roofRenewedYear", "pipes-renewed-year": "pipesRenewedYear", "electrics-renewed-year": "electricsRenewedYear",
		"windows-renewed-year": "windowsRenewedYear", "drains-renewed-year": "drainsRenewedYear",
		"has-leak-sensors": "hasLeakSensors", "has-smoke-detectors": "hasSmokeDetectors",
		"has-fire-extinguisher": "hasFireExtinguisher", "has-security-system": "hasSecuritySystem",
		"fire-valuation": "fireValuation", "notes": "notes",
	}
	for name, body := range want {
		if create[name].BodyName != body || update[name].BodyName != body {
			t.Errorf("--%s must map to %s on create and update", name, body)
		}
	}
	if len(update) != len(want) {
		t.Errorf("update has %d flags, want %d", len(update), len(want))
	}
	if create["location-guid"].BodyName != "locationGuid" || len(create) != len(want)+1 {
		t.Errorf("create must add only --location-guid, got %d flags", len(create))
	}
	if _, ok := update["location-guid"]; ok {
		t.Error("update must not move the property to another location")
	}
	if !create["name"].Required || !create["kind"].Required {
		t.Error("--name and --kind are required")
	}
	for _, kind := range []string{"home", "summerHouse", "abroad", "apartmentBlock", "rowHouse"} {
		if !containsExact(create["kind"].AllowedValues, kind) {
			t.Errorf("--kind must allow %s", kind)
		}
	}
	for _, decimal := range []string{"area-sq-m", "fire-valuation"} {
		if create[decimal].Type != "decimal" {
			t.Errorf("--%s must be a decimal", decimal)
		}
	}
}

func TestHomePropertyCreateSendsTheFactsAsJSON(t *testing.T) {
	var body map[string]any
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/homeproperty" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"guid":"` + testPropertyGUID + `"}`))
	})
	format := "json"
	d := findDomain("homeproperty")
	command := buildActionCommand(d, *findAction(d, "create"), factory, logger, &format, nil)
	command.SetArgs([]string{"--name", "Sumarbústaður", "--kind", "summerHouse", "--build-year", "1998", "--has-leak-sensors", "--fire-valuation", "42500000"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if body["kind"] != "summerHouse" || body["hasLeakSensors"] != true || body["buildYear"] != float64(1998) {
		t.Errorf("body = %v", body)
	}
	if body["fireValuation"] != float64(42500000) {
		t.Errorf("fireValuation = %v, want the number 42500000", body["fireValuation"])
	}
}

func TestHomePropertyRejectsBadInputBeforeAnyRequest(t *testing.T) {
	cases := []struct {
		name, action string
		args         []string
	}{
		{"unknown kind", "create", []string{"--name", "Hús", "--kind", "castle"}},
		{"missing kind", "create", []string{"--name", "Hús"}},
		{"integer property id", "get", []string{"12"}},
		{"empty property GUID", "condition", []string{"00000000-0000-0000-0000-000000000000"}},
		{"non-GUID location", "create", []string{"--name", "Hús", "--kind", "home", "--location-guid", "3"}},
		{"valuation that is not a number", "update", []string{testPropertyGUID, "--name", "Hús", "--kind", "home", "--fire-valuation", "lots"}},
		{"extra positional argument", "list", []string{testPropertyGUID}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("no request may be sent, got %s %s", r.Method, r.URL.Path)
			})
			format := "json"
			d := findDomain("homeproperty")
			command := buildActionCommand(d, *findAction(d, c.action), factory, logger, &format, nil)
			command.SilenceUsage = true
			command.SilenceErrors = true
			command.SetArgs(c.args)
			if err := command.Execute(); err == nil {
				t.Fatal("expected the command to fail")
			}
		})
	}
}
