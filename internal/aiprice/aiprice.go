// Package aiprice shows the server's AI credit price before a paid command runs,
// asks for confirmation, and explains in one line when the AI did not answer.
package aiprice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"

	"golang.org/x/term"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	// ExitCode is the process exit code when the AI did not run or did not answer.
	ExitCode = 3
	// PriceListPath returns credits per unit for every AI operation, before discounts.
	PriceListPath = "/api/billing/ai-operation-prices"
	// YesFlag approves the shown price without a question.
	YesFlag = "yes"
	// YesFlagHelp describes YesFlag on every paid command.
	YesFlagHelp = "Approve the shown AI credit price without a question (for scripts)"

	nothingCharged = "Nothing was run or charged."
)

// Error says that the AI did not run or did not answer.
type Error struct {
	Message string
	Cause   error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Cause }

// ExitCode lets main report AI failures separately from other errors.
func (e *Error) ExitCode() int { return ExitCode }

func notRun(format string, args ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, args...)}
}

// PriceList maps an AI operation key to credits per unit.
type PriceList map[string]int

// Credits returns the listed price. A missing price never falls back to a guess.
func (p PriceList) Credits(key string) (int, error) {
	credits, ok := p[key]
	if !ok || credits < 0 {
		return 0, notRun("The server has no AI credit price for %s. %s", key, nothingCharged)
	}
	return credits, nil
}

// Quote is the price a person approves. Per is empty when Credits is the whole price.
type Quote struct {
	Credits int
	Per     string
}

func (q Quote) String() string {
	unit := "AI credits"
	if q.Credits == 1 {
		unit = "AI credit"
	}
	if q.Per != "" {
		return fmt.Sprintf("%d %s per %s", q.Credits, unit, q.Per)
	}
	return fmt.Sprintf("up to %d %s", q.Credits, unit)
}

type restCaller interface {
	CallREST(ctx context.Context, method, path string, params map[string]any, extraHeaders map[string]string, actionName string) (json.RawMessage, error)
}

// LoadPrices reads the live server price list.
func LoadPrices(ctx context.Context, api restCaller) (PriceList, error) {
	data, err := api.CallREST(ctx, http.MethodGet, PriceListPath, nil, nil, "prices")
	if err != nil {
		return nil, &Error{Message: "Could not read the AI credit price: " + security.SafeText(err.Error()) + ". " + nothingCharged, Cause: err}
	}
	var prices PriceList
	if json.Unmarshal(data, &prices) != nil || prices == nil {
		return nil, notRun("The server returned an unreadable AI credit price list. %s", nothingCharged)
	}
	return prices, nil
}

// LoadCost reads a server quote for one exact request, such as a cost or estimate route.
func LoadCost(ctx context.Context, api restCaller, path, field string) (int, error) {
	data, err := api.CallREST(ctx, http.MethodGet, path, nil, nil, "cost")
	if err != nil {
		return 0, &Error{Message: "Could not read the AI credit price: " + security.SafeText(err.Error()) + ". " + nothingCharged, Cause: err}
	}
	var body map[string]any
	if json.Unmarshal(data, &body) == nil {
		if value, ok := body[field].(float64); ok && value >= 0 && value <= math.MaxInt32 && value == math.Trunc(value) {
			return int(value), nil
		}
	}
	return 0, notRun("The server returned no AI credit price. %s", nothingCharged)
}

// Confirm shows the price and returns nil only when the person approved it. The price goes to
// out, normally stderr, so machine-readable output on stdout stays clean.
func Confirm(in io.Reader, out io.Writer, yes bool, quote Quote) error {
	if quote.Credits == 0 {
		_, _ = fmt.Fprintln(out, "This AI command costs 0 AI credits.")
		return nil
	}
	if yes {
		_, _ = fmt.Fprintf(out, "This command uses AI and costs %s.\n", quote)
		return nil
	}
	if file, ok := in.(*os.File); ok && !term.IsTerminal(int(file.Fd())) {
		return notRun("This command uses AI and costs %s. Add --yes to approve the price in a script. %s", quote, nothingCharged)
	}
	_, _ = fmt.Fprintf(out, "This command uses AI and costs %s. Continue? [y/N] ", quote)
	switch strings.ToLower(strings.TrimSpace(readLine(in))) {
	case "y", "yes", "j", "já":
		return nil
	}
	return notRun("You did not approve the price. %s", nothingCharged)
}

// readLine takes one line and leaves the rest for a later question about a changed price.
func readLine(in io.Reader) string {
	var line []byte
	next := make([]byte, 1)
	for len(line) < 64 {
		n, err := in.Read(next)
		if n == 1 {
			if next[0] == '\n' {
				break
			}
			line = append(line, next[0])
		}
		if err != nil {
			break
		}
	}
	return string(line)
}

type outcome struct {
	creditCost *int
	reason     string
	failed     bool
	detail     string
}

func readOutcome(data []byte) outcome {
	var body map[string]any
	if json.Unmarshal(data, &body) != nil {
		return outcome{}
	}
	// Some answers use PascalCase, so names are matched without case.
	fields := make(map[string]any, len(body))
	for name, value := range body {
		fields[strings.ToLower(name)] = value
	}
	text := func(names ...string) string {
		for _, name := range names {
			if value, ok := fields[name].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
		return ""
	}
	var result outcome
	if cost, ok := fields["creditcost"].(float64); ok && cost >= 0 && cost <= math.MaxInt32 && cost == math.Trunc(cost) {
		value := int(cost)
		result.creditCost = &value
	}
	result.reason = text("quotablockedreason")
	succeeded, known := fields["issuccess"].(bool)
	if !known {
		succeeded, known = fields["success"].(bool)
	}
	code := text("errorcode", "code")
	result.detail = text("errormessage", "errorsummary", "error", "message")
	if result.detail == "" {
		result.detail = code
	}
	status := text("status")
	result.failed = known && !succeeded ||
		!known && (text("error", "errormessage", "errorcode") != "" || strings.EqualFold(status, "failed"))
	if result.reason == "" && (code == "price_changed" || text("error") == "price_changed") {
		result.reason = "price_changed"
	}
	return result
}

// Review reads the answer to a paid command. A non-nil quote is a new price that must be approved
// before the command is sent again. A non-nil error says in one line why there is no AI answer.
func Review(data json.RawMessage) (*Quote, error) {
	result := readOutcome(data)
	switch strings.ToLower(result.reason) {
	case "", "none", "consumed":
		if !result.failed {
			return nil, nil
		}
		message := "The AI did not answer."
		if result.detail != "" {
			message = "The AI did not answer: " + strings.TrimRight(security.SafeText(result.detail), ". ") + "."
		}
		return nil, notRun("%s", message)
	case "price_changed", "confirmation_required":
		if result.creditCost != nil {
			return &Quote{Credits: *result.creditCost}, nil
		}
		return nil, notRun("The AI credit price changed. %s Run the command again to see the new price.", nothingCharged)
	case "pricing_unavailable":
		return nil, notRun("The AI credit price is not available right now. %s", nothingCharged)
	case "refund_pending":
		return nil, notRun("The AI did not answer. The credits are waiting to be refunded.")
	case "quotaexceeded", "quota_exceeded", "quota_blocked":
		return nil, notRun("There are not enough AI credits, so the AI did not run.")
	case "plannoteligible", "plan_not_eligible":
		return nil, notRun("The plan does not include this AI feature, so the AI did not run.")
	case "subscriptionlapsed", "subscription_lapsed":
		return nil, notRun("The subscription is not active, so the AI did not run.")
	}
	return nil, notRun("The AI did not run: %s.", security.SafeText(result.reason))
}

// ReviewError turns a failed paid request into one clear line when the cause is the AI. Other
// errors, such as a missing record or permission, are returned unchanged with a nil quote.
func ReviewError(err error) (*Quote, error) {
	var api *clierrors.APIError
	if errors.As(err, &api) {
		if readOutcome([]byte(api.Body)).reason != "" {
			return Review(json.RawMessage(api.Body))
		}
		switch api.StatusCode {
		case http.StatusPaymentRequired:
			return nil, &Error{Message: "There are not enough AI credits, or the plan does not include this AI feature. The AI did not run.", Cause: err}
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return nil, &Error{Message: "The AI did not answer. Run \"ut ai balance\" to see your credits before you try again.", Cause: err}
		}
		return nil, err
	}
	var timeout interface{ Timeout() bool }
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout() {
		return nil, &Error{Message: "No AI answer arrived in time. Credits may have been used: run \"ut ai balance\" before you try again.", Cause: err}
	}
	return nil, err
}

// PriceChanged is returned to scripts: --yes approves the shown price, never a later one.
func PriceChanged(quote Quote) error {
	return notRun("The price changed and the command now costs %s. %s Run it again to approve the new price.", quote, nothingCharged)
}

// Annotate adds context to an error and keeps the AI exit code when the cause is the AI.
func Annotate(context string, err error) error {
	message := context + ": " + security.SafeText(err.Error())
	var failure *Error
	if errors.As(err, &failure) {
		return &Error{Message: message, Cause: err}
	}
	return errors.New(message)
}
