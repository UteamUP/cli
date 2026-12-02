package security

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ValidateDedicatedAPIURL validates and normalizes a tenant's dedicated API base URL.
// Only absolute HTTPS URLs without embedded credentials, query strings, fragments,
// backslashes, control characters, or dot-path segments are accepted.
//
// It returns:
//   - baseURL: canonical origin plus any normalized path prefix (without trailing slash)
//   - origin:  canonical HTTPS origin (for origin-bound transport and TLS checks)
func ValidateDedicatedAPIURL(raw string) (baseURL string, origin string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", fmt.Errorf("dedicated API URL is empty")
	}
	if strings.ContainsAny(trimmed, "?#\\") {
		return "", "", fmt.Errorf("dedicated API URL must not include a query, fragment, or backslash")
	}
	for _, r := range trimmed {
		if r <= 0x20 || r == 0x7f {
			return "", "", fmt.Errorf("dedicated API URL must not contain whitespace or control characters")
		}
	}

	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return "", "", fmt.Errorf("dedicated API URL is malformed")
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", "", fmt.Errorf("dedicated API URL must use HTTPS")
	}
	if parsed.Opaque != "" {
		return "", "", fmt.Errorf("dedicated API URL must be an absolute HTTPS URL")
	}
	if parsed.User != nil {
		return "", "", fmt.Errorf("dedicated API URL must not include credentials")
	}
	if parsed.Hostname() == "" {
		return "", "", fmt.Errorf("dedicated API URL must include a hostname")
	}
	if parsed.ForceQuery || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.RawFragment != "" {
		return "", "", fmt.Errorf("dedicated API URL must not include a query or fragment")
	}
	if portStr := parsed.Port(); portStr != "" {
		port, convErr := strconv.Atoi(portStr)
		if convErr != nil || port < 1 || port > 65535 {
			return "", "", fmt.Errorf("dedicated API URL has an invalid port")
		}
	}

	origin, err = Origin("https://" + parsed.Host)
	if err != nil {
		return "", "", fmt.Errorf("dedicated API URL origin is invalid: %w", err)
	}

	cleanPath := strings.TrimRight(parsed.EscapedPath(), "/")
	if cleanPath != "" {
		if !strings.HasPrefix(cleanPath, "/") {
			return "", "", fmt.Errorf("dedicated API URL path is invalid")
		}
		for _, segment := range strings.Split(cleanPath[1:], "/") {
			if segment == "" || segment == "." || segment == ".." {
				return "", "", fmt.Errorf("dedicated API URL contains an invalid path segment")
			}
		}
		return origin + cleanPath, origin, nil
	}

	return origin, origin, nil
}

// JoinAPIEndpoint joins a normalized base URL and an API/MCP endpoint path so that
// a base URL already ending in "/api" never produces "/api/api/..." and "/mcp" still
// targets the root MCP endpoint.
func JoinAPIEndpoint(baseURL, endpointPath string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if endpointPath == "" {
		return base
	}
	if !strings.HasPrefix(endpointPath, "/") {
		endpointPath = "/" + endpointPath
	}
	if strings.HasSuffix(strings.ToLower(base), "/api") {
		if endpointPath == "/api" || strings.HasPrefix(endpointPath, "/api/") ||
			endpointPath == "/mcp" || strings.HasPrefix(endpointPath, "/mcp/") {
			base = base[:len(base)-len("/api")]
		}
	}
	return base + endpointPath
}
