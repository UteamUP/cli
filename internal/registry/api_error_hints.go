package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	clierrors "github.com/uteamup/cli/internal/errors"
)

// apiErrorHints says what to do about refusals whose response is only a stable code.
// workorder.at-sea can answer any command that changes a work order.
var apiErrorHints = map[string]string{
	"workorder.at-sea":                    "the work order is aboard a ship and locked ashore until the pack is returned or released; see vessel pack get <packGuid>",
	"vessel-pack.changed":                 "the pack or its work changed at the same time; try again shortly with the same values",
	"vessel-pack.closed":                  "the pack is already returned, released or cancelled, and unlocking may have occurred; check vessel pack get <packGuid> and vessel pack receipt <packGuid>, preserve your file, and review any late changes manually",
	"vessel-pack.cancelled":               "this departure was cancelled and nothing is locked; correct the work orders and start again with a new --operation-guid",
	"vessel-pack.not-aboard":              "the pack is not signed yet, or it was cancelled",
	"vessel-pack.timer-running":           "stop the running timer on the work orders before departure",
	"vessel-pack.workorder-not-available": "a work order is outside the vessel's scope or you may not change it; see vessel pack candidates",
	"vessel-pack.workorder-closed":        "a work order is no longer open; see vessel pack candidates",
	"vessel-pack.workorder-incomplete":    "a work order could not be prepared in full; open it once in the app and try again",
	"vessel-pack.too-large":               "the work is too large for one pack; take fewer work orders",
	"vessel-pack.return-in-past":          "the planned return must be in the future",
	"vessel-pack.return-beyond-policy":    "the planned return is later than the company's offline limit; vessel pack candidates shows the latest date",
	"vessel-pack.offline-disabled":        "the company has not enabled offline work",
	"vessel-pack.unavailable":             "the company's database has not been updated for ship packs yet, so the ship must not depart with one; try again when an administrator has updated it",
	"vessel-pack.scope-too-large":         "the vessel covers too much equipment for a complete list; narrow its scope in the app",
	"vessel-pack.crew-unknown":            "someone in --crew-user-guid is neither in the vessel's crew teams nor the person who took the pack",
	"vessel-pack.signing-unavailable":     "the server has no signing key, so no pack can be signed and the ship must not depart with one; try again when an administrator has set it up",
	"vessel-pack.operations-missing":      "the server count does not match the declared number of changes (it may be missing changes or have more); check vessel pack receipt <packGuid> and compare both sides before retrying",
	"vessel-pack.operations-unsettled":    "some changes are still being entered; run the same command again",
	"vessel-pack.review-required":         "some changes need a person; check vessel pack receipt <packGuid> and compare both sides, then name each one you accept with --accept-unapplied (only works while Aboard)",
	"vessel-pack.too-many-operations":     "a pack holds at most 5000 changes",
}

// apiErrorCode returns the stable code of a refusal, or nothing.
func apiErrorCode(apiErr *clierrors.APIError) string {
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal([]byte(apiErr.Body), &refusal)
	return refusal.Code
}

// explainAPIError keeps the original error and appends what the caller can do about it.
func explainAPIError(action Action, err error) error {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	code := apiErrorCode(apiErr)
	if hint := apiErrorHints[code]; hint != "" {
		return fmt.Errorf("%w\n%s", err, hint)
	}
	if code == "" && action.DeniedHint != "" &&
		(apiErr.StatusCode == http.StatusForbidden || apiErr.StatusCode == http.StatusNotFound) {
		return fmt.Errorf("%w\n%s", err, action.DeniedHint)
	}
	return err
}

// omitResponseFields removes root fields from an object response without touching the other values.
func omitResponseFields(data json.RawMessage, fields []string) (json.RawMessage, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		// Never fall back to the original: it may hold what must be left out.
		return nil, fmt.Errorf("reading response: %w", err)
	}
	for _, field := range fields {
		delete(object, field)
	}
	return json.Marshal(object)
}
