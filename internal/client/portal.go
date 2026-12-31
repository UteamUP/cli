package client

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/uteamup/cli/internal/auth"
	clierrors "github.com/uteamup/cli/internal/errors"
)

// UsePortalCustomer prepares the client for a customer-portal request. It refuses a session
// that is readably not a portal customer, and names the company in the signed token, which the
// backend requires on every portal request. A token the CLI cannot read is left to the backend.
func (c *APIClient) UsePortalCustomer() error {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return &clierrors.NotAuthenticatedError{}
	}
	identity := auth.ReadPortalIdentity(token)
	if !identity.Known {
		return nil
	}
	if !identity.IsCustomer {
		return clierrors.NewAuthError("you are not signed in as a portal customer. "+
			"\"ut portal\" is for customers who were invited to a company's portal; sign in with that account using \"ut login\". "+
			"Employees can use \"ut customer-portal-work-request\"", nil)
	}
	if identity.TenantGUID == "" {
		return clierrors.NewAuthError("your portal session does not name a company; run \"ut login\" again", nil)
	}
	if c.tenant != "" && !strings.EqualFold(c.tenant, identity.TenantGUID) {
		return clierrors.NewAuthError(fmt.Sprintf(
			"the selected tenant %s is not the company whose portal you signed in to (%s); clear UTEAMUP_TENANT_GUID or the profile's tenantGuid",
			c.tenant, identity.TenantGUID), nil)
	}
	c.WithTenant(identity.TenantGUID)
	return nil
}

// ExplainPortalDenial adds what a customer can do about a refused portal request. The original
// API error stays available to errors.As.
func ExplainPortalDenial(err error) error {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.StatusCode {
	case http.StatusUnauthorized:
		return fmt.Errorf("your portal session was not accepted; run \"ut login\" again: %w", err)
	case http.StatusForbidden:
		return fmt.Errorf("your account does not have this portal access; ask the company that invited you to turn it on: %w", err)
	}
	return err
}
