package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/security"
)

const tokenFileName = "token.json"

// TokenData holds cached authentication tokens and tenant context.
type TokenData struct {
	APIOrigin           string    `json:"apiOrigin"`
	AccessToken         string    `json:"accessToken"`
	RefreshToken        string    `json:"refreshToken,omitempty"`
	ExpiresAt           time.Time `json:"expiresAt"`
	AuthMethod          string    `json:"authMethod"` // "login", "saml", "browser", or "apikey"
	Email               string    `json:"email,omitempty"`
	Profile             string    `json:"profile"`
	TenantID            int       `json:"tenantId,omitempty"`
	TenantGUID          string    `json:"tenantGuid,omitempty"`
	TenantName          string    `json:"tenantName,omitempty"`
	DedicatedAPIEnabled bool      `json:"dedicatedApiEnabled,omitempty"`
	DedicatedAPIURL     string    `json:"dedicatedApiUrl,omitempty"`
	DedicatedTenantGUID string    `json:"dedicatedTenantGuid,omitempty"`
	DedicatedResolved   bool      `json:"dedicatedResolved,omitempty"`
}

// ClearDedicatedRoute wipes all cached dedicated-API routing state from the token.
func (t *TokenData) ClearDedicatedRoute() {
	if t == nil {
		return
	}
	t.DedicatedAPIEnabled = false
	t.DedicatedAPIURL = ""
	t.DedicatedTenantGUID = ""
	t.DedicatedResolved = false
}

// ApplyDedicatedRoute clears any previous dedicated route and records the
// authoritative directory result for tenantGUID. If enabled is true and rawURL is
// missing or invalid, DedicatedAPIEnabled stays true with an empty DedicatedAPIURL
// so data requests fail closed instead of falling back to the shared API.
func (t *TokenData) ApplyDedicatedRoute(tenantGUID string, enabled bool, rawURL string) error {
	if t == nil {
		return nil
	}
	t.ClearDedicatedRoute()
	route, err := NewDedicatedRoute(tenantGUID, enabled, rawURL)
	t.DedicatedTenantGUID = route.TenantGUID
	t.DedicatedResolved = true
	t.DedicatedAPIEnabled = route.Enabled
	t.DedicatedAPIURL = route.BaseURL
	return err
}

// IsUserSession reports whether the token is a person's session (password, company SSO or
// browser sign-in), which can be renewed and revoked. An API-key token is neither.
func (t *TokenData) IsUserSession() bool {
	return t.AuthMethod == "login" || t.AuthMethod == "saml" || t.AuthMethod == "browser"
}

// IsValid returns true if the token exists and is not expired (with 5-minute margin).
func (t *TokenData) IsValid() bool {
	if t.AccessToken == "" {
		return false
	}
	return time.Now().Before(t.ExpiresAt.Add(-5 * time.Minute))
}

// tokenPath returns ~/.uteamup/token.json.
func tokenPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, tokenFileName), nil
}

// LoadToken reads the cached token from disk.
func LoadToken() (*TokenData, error) {
	path, err := tokenPath()
	if err != nil {
		return nil, err
	}

	data, err := security.ReadPrivateFile(path, security.MaximumConfigFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading token: %w", err)
	}

	var token TokenData
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, fmt.Errorf("parsing token: %w", err)
	}

	return &token, nil
}

// SaveToken writes the token to disk with 0600 permissions.
func SaveToken(token *TokenData) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}

	data, err := json.MarshalIndent(token, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling token: %w", err)
	}

	path := filepath.Join(dir, tokenFileName)
	return security.WriteFile(path, data)
}

// ClearToken deletes the cached token file.
func ClearToken() error {
	path, err := tokenPath()
	if err != nil {
		return err
	}
	err = security.RemoveFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// ValidateBinding fails closed for legacy caches and changed profiles or origins.
func (t *TokenData) ValidateBinding(baseURL, profile string) error {
	origin, err := security.Origin(baseURL)
	if err != nil {
		return err
	}
	if t == nil || t.APIOrigin != origin || t.Profile != profile {
		return fmt.Errorf("session does not match selected profile and API origin; sign in again")
	}
	return nil
}

func LoadTokenForOrigin(baseURL, profile string) (*TokenData, error) {
	token, err := LoadToken()
	if err != nil {
		return nil, err
	}
	if err := token.ValidateBinding(baseURL, profile); err != nil {
		return nil, err
	}
	return token, nil
}
