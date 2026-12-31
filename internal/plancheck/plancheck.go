// Package plancheck holds the client side of the shared plan check
// (GET /api/plancheck). The server decides every rule. This package only
// validates the request, reads the answer and refuses to turn an unreadable or
// partial answer into a clean one.
package plancheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	clierrors "github.com/uteamup/cli/internal/errors"
)

// Path is the shared read-only REST endpoint.
const Path = "/api/plancheck"

// Process exit codes. Any other failure uses the CLI's usual exit code 1.
const (
	ExitClean      = 0
	ExitBlocked    = 3
	ExitIncomplete = 4
)

const (
	statusClean      = "clean"
	statusBlocked    = "blocked"
	statusIncomplete = "incomplete"
	statusWaived     = "waived"
)

const unknownKey = "unknown"

var (
	isoWeekPattern = regexp.MustCompile(`^\d{4}-W(0[1-9]|[1-4]\d|5[0-3])$`)
	guidPattern    = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	keyPattern     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,63}$`)
	versionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:+/=-]{0,255}$`)

	errUnreadable = errors.New("the plan check answer could not be read, so nothing was confirmed")
)

const emptyGUID = "00000000-0000-0000-0000-000000000000"

func validGUID(value string) bool {
	return guidPattern.MatchString(value) && value != emptyGUID
}

// Query selects exactly one week, work order or maintenance plan. RunGUID
// selects a schedule draft and only applies to a week.
type Query struct {
	Week          string
	RunGUID       string
	WorkorderGUID string
	PlanGUID      string
}

// Validate checks the shape of the selection. The server owns every other rule,
// including whether week 53 exists in the chosen year.
func (q Query) Validate() error {
	selected := 0
	for _, value := range []string{q.Week, q.WorkorderGUID, q.PlanGUID} {
		if value != "" {
			selected++
		}
	}
	if selected != 1 {
		return clierrors.NewValidationError("target", "choose exactly one week, work order or maintenance plan")
	}
	if q.Week != "" && !isoWeekPattern.MatchString(q.Week) {
		return clierrors.NewValidationError("week", "use an ISO week such as 2027-W03")
	}
	if q.RunGUID != "" && q.Week == "" {
		return clierrors.NewValidationError("run", "a draft can only be checked together with a week")
	}
	for field, value := range map[string]string{"run": q.RunGUID, "workorder": q.WorkorderGUID, "plan": q.PlanGUID} {
		if value != "" && !validGUID(value) {
			return clierrors.NewValidationError(field, "use the public GUID")
		}
	}
	return nil
}

// Params returns the query parameters of the REST contract.
func (q Query) Params() map[string]any {
	params := map[string]any{}
	for key, value := range map[string]string{
		"week":          q.Week,
		"runGuid":       strings.ToLower(q.RunGUID),
		"workorderGuid": strings.ToLower(q.WorkorderGUID),
		"planGuid":      strings.ToLower(q.PlanGUID),
	} {
		if value != "" {
			params[key] = value
		}
	}
	return params
}

// Item is one finding or preview step: a fixed code, an action key and public
// GUIDs. Everything else the server might send is dropped, so free text such as
// an absence reason can never reach the terminal.
type Item struct {
	Code   string
	Action string
	GUIDs  map[string]string
}

// UnmarshalJSON keeps only the code, the action and valid "...Guid" references.
func (i *Item) UnmarshalJSON(data []byte) error {
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errUnreadable
	}
	*i = Item{GUIDs: map[string]string{}}
	i.Code = safeKey(fields["code"])
	i.Action = safeKey(fields["action"])
	for key, value := range fields {
		text, ok := value.(string)
		if ok && strings.HasSuffix(key, "Guid") && keyPattern.MatchString(key) && validGUID(text) {
			i.GUIDs[key] = text
		}
	}
	return nil
}

// MarshalJSON writes the same flat shape as the REST contract.
func (i Item) MarshalJSON() ([]byte, error) {
	fields := make(map[string]string, len(i.GUIDs)+2)
	for key, value := range i.GUIDs {
		fields[key] = value
	}
	if i.Code != "" {
		fields["code"] = i.Code
	}
	if i.Action != "" {
		fields["action"] = i.Action
	}
	return json.Marshal(fields)
}

// safeKey returns "" for an absent key and "unknown" for one that is not a key.
func safeKey(value any) string {
	if value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok || !keyPattern.MatchString(text) {
		return unknownKey
	}
	return text
}

// Result is a plan check answer that has passed Decode.
type Result struct {
	Status       string `json:"status"`
	Version      string `json:"version"`
	Shadow       bool   `json:"shadow"`
	CheckedCount int    `json:"checkedCount"`
	Findings     []Item `json:"findings"`
	Preview      []Item `json:"preview"`
}

// Decode reads a REST answer. A missing required field or an unknown status is
// an error. A clean or waived answer without a version or any checked item is
// reported as incomplete, and a clean answer with findings as blocked.
func Decode(data []byte) (*Result, error) {
	var raw struct {
		Status       string  `json:"status"`
		Version      string  `json:"version"`
		Shadow       *bool   `json:"shadow"`
		CheckedCount *int    `json:"checkedCount"`
		Findings     *[]Item `json:"findings"`
		Preview      []Item  `json:"preview"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, errUnreadable
	}
	if raw.Shadow == nil || raw.CheckedCount == nil || raw.Findings == nil {
		return nil, errUnreadable
	}
	result := &Result{
		Status:       raw.Status,
		Version:      raw.Version,
		Shadow:       *raw.Shadow,
		CheckedCount: *raw.CheckedCount,
		Findings:     *raw.Findings,
		Preview:      raw.Preview,
	}
	if !versionPattern.MatchString(result.Version) {
		result.Version = ""
	}
	if result.Preview == nil {
		result.Preview = []Item{}
	}
	for index := range result.Findings {
		if result.Findings[index].Code == "" {
			result.Findings[index].Code = unknownKey
		}
	}

	hasEvidence := result.Version != "" && result.CheckedCount > 0
	switch result.Status {
	case statusClean:
		if len(result.Findings) > 0 {
			result.Status = statusBlocked
		} else if !hasEvidence {
			result.Status = statusIncomplete
		}
	case statusWaived:
		if !hasEvidence {
			result.Status = statusIncomplete
		}
	case statusBlocked, statusIncomplete:
	default:
		return nil, errUnreadable
	}
	return result, nil
}

// ExitCode maps a decoded result to the documented process exit code.
func (r *Result) ExitCode() int {
	switch r.Status {
	case statusClean:
		return ExitClean
	case statusIncomplete:
		return ExitIncomplete
	default:
		return ExitBlocked
	}
}

// RequestError hides the server's error text, which is not part of the
// contract and could describe people or another company.
func RequestError(err error) error {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.StatusCode {
	case 401:
		return errors.New("the plan check needs a new sign-in (HTTP 401)")
	case 403:
		return errors.New("you do not have access to this plan check (HTTP 403)")
	case 404:
		return errors.New("the plan check or the selected record was not found (HTTP 404)")
	default:
		return fmt.Errorf("the plan check failed (HTTP %d)", apiErr.StatusCode)
	}
}
