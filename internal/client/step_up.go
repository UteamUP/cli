package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/auth"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	// StepUpHeader carries a single-use grant. Never log or store its value.
	StepUpHeader = "X-Credential-Step-Up"
	stepUpPath   = "/api/auth/credential-step-up"
	// The server keeps an emailed code and an issued grant valid for five minutes.
	stepUpLifetime = 5 * time.Minute
	workdayPurpose = "upmate-workday"
)

var proposalGUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// StepUpPrompt reads one hidden answer from the person at the terminal.
type StepUpPrompt func(label string) (string, error)

// The reasons a person is asked for. Any other purpose is refused, so a response can never make
// the CLI collect a credential for something these commands do not do. A workday approval is left
// out on purpose: it is bound to one reviewed proposal, which a refusal cannot name.
var stepUpReasons = map[string]string{
	"tenant-admin":          "company administration",
	"tenant-member-admin":   "company ownership or member access",
	"api-key-issue":         "issuing an API key",
	"iot-device-key-issue":  "issuing a device key",
	"iot-device-key-revoke": "revoking a device key",
	"edgebridge-enroll":     "EdgeBridge enrollment",
}

// WithStepUpPrompt lets a signed-in person confirm a protected change. Without a prompt, for
// example in a script, the change is refused.
func (c *APIClient) WithStepUpPrompt(prompt StepUpPrompt) *APIClient {
	c.stepUpPrompt = prompt
	return c
}

// stepUpPurpose reports which fresh confirmation the server asked for. It refused before the
// change ran, so the same request may be sent once more with proof.
func stepUpPurpose(path string, err error) (string, bool) {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		return "", false
	}
	var refusal struct{ Code, Purpose string }
	if json.Unmarshal([]byte(apiErr.Body), &refusal) != nil || refusal.Code != "STEP_UP_REQUIRED" {
		return "", false
	}
	// The ownership and member routes answer without naming their purpose.
	if refusal.Purpose == "" && strings.HasPrefix(strings.ToLower(path), "/api/tenant/") {
		refusal.Purpose = "tenant-member-admin"
	}
	return refusal.Purpose, true
}

// stepUpRequest is one confirmation. An empty what means the CLI does not know the purpose.
type stepUpRequest struct {
	what, purpose, subject string
	prompt                 StepUpPrompt
}

// ProveWorkdayApproval asks the signed-in person for fresh proof bound to one reviewed proposal and
// returns the single-use grant. Call it only after the person has agreed to that exact change.
func (c *APIClient) ProveWorkdayApproval(ctx context.Context, prompt StepUpPrompt, proposalGUID string) (string, error) {
	proposal := strings.ToLower(proposalGUID)
	if !proposalGUIDPattern.MatchString(proposal) {
		return "", errors.New("the proposal is not a GUID. Nothing was changed")
	}
	token, err := c.loadSession()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, stepUpLifetime)
	defer cancel()
	return c.proveStepUp(ctx, token, stepUpRequest{what: "Confirm it is you to approve this change.",
		purpose: workdayPurpose, subject: proposal, prompt: prompt})
}

// proveStepUp exchanges the person's own proof for a single-use grant. It tries once: repeated
// wrong answers would lock the account.
func (c *APIClient) proveStepUp(ctx context.Context, token *auth.TokenData, request stepUpRequest) (string, error) {
	if auth.IsAPIKeyPrincipal(token) || !token.IsUserSession() {
		return "", c.needsPerson("a signed-in person must confirm this change; an API key cannot. Nothing was changed")
	}
	if request.what == "" {
		return "", c.needsPerson("confirm this change in the UteamUP app. Nothing was changed")
	}
	if request.prompt == nil {
		return "", c.needsPerson("this change needs your confirmation. Run it in an interactive terminal, without --*-stdin flags. Nothing was changed")
	}

	type proof struct {
		RequiresPassword, RequiresMfa, RequiresEmailCode bool
		ChallengeToken, Grant                            string
	}
	ask := func(answers map[string]any) (proof, error) {
		var next proof
		answers["purpose"] = request.purpose
		if request.subject != "" {
			answers["providerSubject"] = request.subject
		}
		body, err := json.Marshal(answers)
		if err != nil {
			return next, err
		}
		data, err := c.sendRESTOnce(ctx, http.MethodPost, stepUpPath, "", body, "application/json", token, nil)
		if err != nil {
			var apiErr *clierrors.APIError
			if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized {
				return next, clierrors.NewAuthError("could not confirm it is you. Nothing was changed", nil)
			}
			return next, fmt.Errorf("confirming it is you, nothing was changed: %w", err)
		}
		if json.Unmarshal(data, &next) != nil {
			return next, clierrors.NewAuthError("unexpected confirmation response. Nothing was changed", nil)
		}
		return next, nil
	}
	read := func(label string) (string, error) {
		value, err := request.prompt(label)
		if err == nil && strings.TrimSpace(value) == "" {
			err = errors.New("no answer given")
		}
		if err != nil {
			return "", clierrors.NewAuthError("confirmation cancelled. Nothing was changed", err)
		}
		return value, nil
	}

	needed, err := ask(map[string]any{})
	if err != nil {
		return "", err
	}
	what := security.SafeText(request.what)
	answers := map[string]any{}
	switch {
	case needed.RequiresPassword:
		password, err := read(what + "\nPassword: ")
		if err != nil {
			return "", err
		}
		answers["password"] = password
		if needed.RequiresMfa {
			code, err := read("Authenticator or recovery code: ")
			if err != nil {
				return "", err
			}
			answers["code"] = strings.TrimSpace(code)
		}
	case needed.RequiresEmailCode && needed.ChallengeToken != "":
		code, err := read(what + "\nCode sent to your email: ")
		if err != nil {
			return "", err
		}
		answers["code"] = strings.TrimSpace(code)
		answers["challengeToken"] = needed.ChallengeToken
	default:
		return "", c.needsPerson("confirm this change in the UteamUP app. Nothing was changed")
	}
	granted, err := ask(answers)
	if err != nil {
		return "", err
	}
	if granted.Grant == "" {
		return "", clierrors.NewAuthError("could not confirm it is you. Nothing was changed", nil)
	}
	return granted.Grant, nil
}

// sendREST sends the request and, when the server asks a person for fresh proof, asks them and
// sends the identical request once more. A refused approval keeps the link where a person finishes.
func (c *APIClient) sendREST(ctx context.Context, method, path, query string, bodyBytes []byte, contentType string, token *auth.TokenData, extraHeaders map[string]string) (json.RawMessage, error) {
	result, err := c.sendRESTOnce(ctx, method, path, query, bodyBytes, contentType, token, extraHeaders)
	purpose, required := stepUpPurpose(path, err)
	if !required {
		return result, c.withPersonLink(err)
	}

	// The caller's deadline is meant for the network, not for a person finding a code.
	confirmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stepUpLifetime)
	defer cancel()
	request := stepUpRequest{purpose: purpose, prompt: c.stepUpPrompt}
	if reason, known := stepUpReasons[purpose]; known {
		request.what = fmt.Sprintf("Confirm it is you for %s (%s %s).", reason, method, strings.SplitN(path, "?", 2)[0])
	}
	grant, err := c.proveStepUp(confirmCtx, token, request)
	if err != nil {
		return nil, err
	}
	headers := maps.Clone(extraHeaders)
	if headers == nil {
		headers = map[string]string{}
	}
	headers[StepUpHeader] = grant
	result, err = c.sendRESTOnce(confirmCtx, method, path, query, bodyBytes, contentType, token, headers)
	return result, c.withPersonLink(err)
}

var (
	approvalRefused = regexp.MustCompile(`\b(approval_requires_person|approval_requires_second_person|self_approval_choice_required)\b`)
	finishURL       = regexp.MustCompile(`https://[^\s"'<>\\]+`)
	finishPath      = regexp.MustCompile(`"finishPath"\s*:\s*"(/[^"\\]*)"`)
)

// withPersonLink keeps the page where a signed-in person can finish. REST and MCP refusals name
// the same codes. Other errors pass through unchanged.
func (c *APIClient) withPersonLink(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	link := ""
	if at := approvalRefused.FindStringIndex(text); at != nil {
		link = finishURL.FindString(text[at[0]:])
	} else if strings.Contains(text, "stock_protection_required") {
		if path := finishPath.FindStringSubmatch(text); path != nil && !strings.HasPrefix(path[1], "//") {
			if origin := c.webOrigin(); origin != "" {
				link = origin + path[1]
			}
		}
	}
	parsed, parseErr := url.Parse(link)
	if link == "" || parseErr != nil || parsed.Host == "" || parsed.User != nil {
		return err
	}
	return &clierrors.PersonRequiredError{Cause: err, URL: link}
}

func (c *APIClient) needsPerson(message string) error {
	err := clierrors.NewAuthError(message, nil)
	if origin := c.webOrigin(); origin != "" {
		return &clierrors.PersonRequiredError{Cause: err, URL: origin}
	}
	return err
}

func (c *APIClient) webOrigin() string {
	origin, err := auth.WebOrigin(c.baseURL, os.Getenv("UTEAMUP_WEB_BASE_URL"))
	if err != nil {
		return ""
	}
	return origin
}
