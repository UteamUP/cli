package cmd

import (
	"errors"
	"fmt"
	"net/http"

	clierrors "github.com/uteamup/cli/internal/errors"
)

// explainAskError adds the next step to a refused stock question. The API error stays
// wrapped, so callers can still read the status and server code.
func explainAskError(op string, err error) error {
	var api *clierrors.APIError
	if !errors.As(err, &api) {
		return err
	}
	hint := map[string]map[int]string{
		"ask": {
			http.StatusBadRequest:          "unsupported question, period or source page. Use stock.spend or stock.late",
			http.StatusForbidden:           "no access. Stock answers need Preview access, AI Assistant, Stock and permission to view purchase orders",
			http.StatusConflict:            "stock data is unavailable, so there is no answer. Try again later",
			http.StatusUnprocessableEntity: "over 10,000 records, so no partial total is shown. For stock.spend, choose a shorter period with --from and --through",
		},
		"save": {
			http.StatusBadRequest: "only a supported question with a moving period can be sent weekly",
			http.StatusForbidden:  "no access. Weekly answers need Preview access, report permissions and a signed-in person with a confirmed email. API keys cannot subscribe",
			http.StatusConflict:   "already saved or unavailable. Check ut ask weekly list",
		},
		"list": {
			http.StatusForbidden: "no access. Sign in as a member of this company. API keys have no weekly answers",
		},
		"stop": {
			http.StatusForbidden: "no access. Sign in as the person who saved this weekly answer",
			http.StatusNotFound:  "no such weekly answer of yours. Check ut ask weekly list",
			http.StatusConflict:  "the weekly answer could not be stopped. Check ut ask weekly list before trying again",
		},
	}[op][api.StatusCode]
	if hint == "" {
		return err
	}
	return fmt.Errorf("%s: %w", hint, err)
}
