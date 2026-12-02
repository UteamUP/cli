package security

import "testing"

func TestValidateDedicatedAPIURL_ValidOriginsAndPaths(t *testing.T) {
	cases := []struct {
		name       string
		raw        string
		wantBase   string
		wantOrigin string
	}{
		{
			name:       "clean origin",
			raw:        "https://vesturberg.api.uteamup.com",
			wantBase:   "https://vesturberg.api.uteamup.com",
			wantOrigin: "https://vesturberg.api.uteamup.com",
		},
		{
			name:       "uppercase host default port and trailing slash",
			raw:        "  https://VESTURBERG.API.UTEAMUP.COM:443/  ",
			wantBase:   "https://vesturberg.api.uteamup.com",
			wantOrigin: "https://vesturberg.api.uteamup.com",
		},
		{
			name:       "explicit non-default port",
			raw:        "https://tenant.api.uteamup.com:8443/",
			wantBase:   "https://tenant.api.uteamup.com:8443",
			wantOrigin: "https://tenant.api.uteamup.com:8443",
		},
		{
			name:       "origin with /api path",
			raw:        "https://vesturberg.api.uteamup.com/api/",
			wantBase:   "https://vesturberg.api.uteamup.com/api",
			wantOrigin: "https://vesturberg.api.uteamup.com",
		},
		{
			name:       "origin with custom path prefix",
			raw:        "https://dedicated.example.com/v1/api",
			wantBase:   "https://dedicated.example.com/v1/api",
			wantOrigin: "https://dedicated.example.com",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotBase, gotOrigin, err := ValidateDedicatedAPIURL(tc.raw)
			if err != nil {
				t.Fatalf("ValidateDedicatedAPIURL(%q) unexpected error: %v", tc.raw, err)
			}
			if gotBase != tc.wantBase {
				t.Errorf("baseURL = %q, want %q", gotBase, tc.wantBase)
			}
			if gotOrigin != tc.wantOrigin {
				t.Errorf("origin = %q, want %q", gotOrigin, tc.wantOrigin)
			}
		})
	}
}

func TestValidateDedicatedAPIURL_RejectsMalformedAndUnsafeURLs(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"http://vesturberg.api.uteamup.com",
		"ftp://vesturberg.api.uteamup.com",
		"javascript:alert(1)",
		"vesturberg.api.uteamup.com",
		"/api/assets",
		"https://",
		"https:///api",
		"https://user:pass@vesturberg.api.uteamup.com",
		"https://token@vesturberg.api.uteamup.com",
		"https://vesturberg.api.uteamup.com?tenant=1",
		"https://vesturberg.api.uteamup.com?",
		"https://vesturberg.api.uteamup.com#frag",
		"https://vesturberg.api.uteamup.com#",
		"https://vesturberg.api.uteamup.com\\evil",
		"https://vesturberg.api.uteamup.com/a b",
		"https://vesturberg.api.uteamup.com/\nfoo",
		"https://vesturberg.api.uteamup.com/../other",
		"https://vesturberg.api.uteamup.com/./api",
		"https://vesturberg.api.uteamup.com//api",
		"https://vesturberg.api.uteamup.com:0",
		"https://vesturberg.api.uteamup.com:70000",
		"https://vesturberg.api.uteamup.com:abc",
	}

	for _, raw := range invalid {
		t.Run(raw, func(t *testing.T) {
			if base, origin, err := ValidateDedicatedAPIURL(raw); err == nil {
				t.Fatalf("ValidateDedicatedAPIURL(%q) accepted (%q, %q), want error", raw, base, origin)
			}
		})
	}
}

func TestJoinAPIEndpoint_AppendsAPIPathOnce(t *testing.T) {
	cases := []struct {
		baseURL string
		path    string
		want    string
	}{
		{"https://vesturberg.api.uteamup.com", "/api/asset", "https://vesturberg.api.uteamup.com/api/asset"},
		{"https://vesturberg.api.uteamup.com/", "/api/asset", "https://vesturberg.api.uteamup.com/api/asset"},
		{"https://vesturberg.api.uteamup.com/api", "/api/asset", "https://vesturberg.api.uteamup.com/api/asset"},
		{"https://vesturberg.api.uteamup.com/api/", "/api/asset", "https://vesturberg.api.uteamup.com/api/asset"},
		{"https://vesturberg.api.uteamup.com/API", "/api/asset", "https://vesturberg.api.uteamup.com/api/asset"},
		{"https://vesturberg.api.uteamup.com", "/mcp", "https://vesturberg.api.uteamup.com/mcp"},
		{"https://vesturberg.api.uteamup.com/api", "/mcp", "https://vesturberg.api.uteamup.com/mcp"},
		{"https://vesturberg.api.uteamup.com/prefix/api", "/api/workorder", "https://vesturberg.api.uteamup.com/prefix/api/workorder"},
		{"https://vesturberg.api.uteamup.com/prefix/api", "/mcp", "https://vesturberg.api.uteamup.com/prefix/mcp"},
	}

	for _, tc := range cases {
		if got := JoinAPIEndpoint(tc.baseURL, tc.path); got != tc.want {
			t.Errorf("JoinAPIEndpoint(%q, %q) = %q, want %q", tc.baseURL, tc.path, got, tc.want)
		}
	}
}
