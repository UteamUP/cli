package auth

import "strings"

// customerPrincipalType marks the session of a customer who signs in to a company's portal.
const customerPrincipalType = "customer"

// PortalIdentity describes who a session belongs to, as far as the token says. It only selects
// a message and a tenant header; the backend authorizes every portal request itself.
type PortalIdentity struct {
	// Known is false for a token the CLI cannot read, where only the backend can tell.
	Known      bool
	IsCustomer bool
	TenantGUID string
}

// ReadPortalIdentity reads the portal claims that sign-in puts on a customer's token.
func ReadPortalIdentity(token *TokenData) PortalIdentity {
	if token == nil {
		return PortalIdentity{}
	}
	claims, err := readAccessTokenMetadata(token.AccessToken)
	if err != nil {
		return PortalIdentity{}
	}
	identity := PortalIdentity{Known: true, IsCustomer: claims.PrincipalType == customerPrincipalType}
	if identity.IsCustomer && isValidTenantGUID(claims.PortalTenantGUID) {
		identity.TenantGUID = strings.TrimSpace(claims.PortalTenantGUID)
	}
	return identity
}
