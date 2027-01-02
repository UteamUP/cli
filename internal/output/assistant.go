package output

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/uteamup/cli/internal/security"
)

// AssistantPerson names who asked for or decided on something.
type AssistantPerson struct {
	UserGUID string `json:"userGuid"`
	Name     string `json:"name"`
}

// AssistantMandate is what one assistant connection asked to be allowed, or was allowed, to do.
type AssistantMandate struct {
	MandateGUID    string           `json:"mandateGuid"`
	ConnectionGUID string           `json:"connectionGuid"`
	ConnectionName string           `json:"connectionName"`
	Areas          []string         `json:"areas"`
	AmountLimit    json.Number      `json:"amountLimit"`
	Currency       string           `json:"currency"`
	SpentAmount    json.Number      `json:"spentAmount"`
	ExpiresAtUTC   string           `json:"expiresAtUtc"`
	Status         string           `json:"status"`
	Version        int              `json:"version"`
	RequestedBy    *AssistantPerson `json:"requestedBy"`
	DecidedBy      *AssistantPerson `json:"decidedBy"`
	DecidedAtUTC   string           `json:"decidedAtUtc"`
	DecisionReason string           `json:"decisionReason"`
}

// AssistantChange is one record change, saved or only proposed.
type AssistantChange struct {
	EntryGUID        string                     `json:"entryGuid"`
	ChangesetGUID    string                     `json:"changesetGuid"`
	RecordType       string                     `json:"recordType"`
	RecordGUID       string                     `json:"recordGuid"`
	Operation        string                     `json:"operation"`
	Before           map[string]json.RawMessage `json:"before"`
	After            map[string]json.RawMessage `json:"after"`
	HiddenFieldCount int                        `json:"hiddenFieldCount"`
	IsReversible     bool                       `json:"isReversible"`
	ChargedAmount    json.Number                `json:"chargedAmount"`
	Currency         string                     `json:"currency"`
	AppliedAtUTC     string                     `json:"appliedAtUtc"`
}

// AssistantChangeset is a group of changes that is saved, rejected or undone as one.
type AssistantChangeset struct {
	ChangesetGUID  string            `json:"changesetGuid"`
	ConnectionGUID string            `json:"connectionGuid"`
	ConnectionName string            `json:"connectionName"`
	Kind           string            `json:"kind"`
	Status         string            `json:"status"`
	Version        int               `json:"version"`
	ToolName       string            `json:"toolName"`
	RequestedBy    *AssistantPerson  `json:"requestedBy"`
	DecidedBy      *AssistantPerson  `json:"decidedBy"`
	CreatedAtUTC   string            `json:"createdAtUtc"`
	DecidedAtUTC   string            `json:"decidedAtUtc"`
	DecisionReason string            `json:"decisionReason"`
	UndoOfGUID     string            `json:"undoOfGuid"`
	UndoneByGUID   string            `json:"undoneByGuid"`
	CanUndo        bool              `json:"canUndo"`
	HasMoreChanges bool              `json:"hasMoreChanges"`
	Changes        []AssistantChange `json:"changes"`
}

// AssistantWhy is the stored trace behind one change.
type AssistantWhy struct {
	Change         AssistantChange   `json:"change"`
	ConnectionGUID string            `json:"connectionGuid"`
	ConnectionName string            `json:"connectionName"`
	ToolName       string            `json:"toolName"`
	RequestedBy    *AssistantPerson  `json:"requestedBy"`
	ApprovedBy     *AssistantPerson  `json:"approvedBy"`
	Mandate        *AssistantMandate `json:"mandate"`
	ReadReferences []struct {
		Tool        string   `json:"tool"`
		RecordGUIDs []string `json:"recordGuids"`
		ReadAtUTC   string   `json:"readAtUtc"`
	} `json:"readReferences"`
}

// AssistantChangePage is one page of a connection's saved changes, newest first.
type AssistantChangePage struct {
	Items      []AssistantChange `json:"items"`
	Page       int               `json:"page"`
	PageSize   int               `json:"pageSize"`
	TotalCount int64             `json:"totalCount"`
}

// RenderAssistantMandate, RenderAssistantChanges, RenderAssistantWhy and RenderAssistantChangeset
// show the answers of the assistant control tools as text.
func RenderAssistantMandate(w io.Writer, data json.RawMessage, _ map[string]any) error {
	return renderAssistant(w, data, writeAssistantMandate)
}

func RenderAssistantChanges(w io.Writer, data json.RawMessage, _ map[string]any) error {
	return renderAssistant(w, data, writeAssistantChanges)
}

func RenderAssistantWhy(w io.Writer, data json.RawMessage, _ map[string]any) error {
	return renderAssistant(w, data, writeAssistantWhy)
}

func RenderAssistantChangeset(w io.Writer, data json.RawMessage, _ map[string]any) error {
	return renderAssistant(w, data, writeAssistantChangeset)
}

func renderAssistant[T any](dst io.Writer, data json.RawMessage, write func(io.Writer, T)) error {
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("reading the assistant answer: %w", err)
	}
	w := tabwriter.NewWriter(dst, 0, 2, 2, ' ', 0)
	write(w, value)
	return w.Flush()
}

// assistantText escapes control characters and drops invisible formatting characters, so
// record values cannot change what the terminal shows.
func assistantText(value string) string {
	return security.SafeText(strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, value))
}

func assistantLine(w io.Writer, label, value string) {
	if value != "" {
		fmt.Fprintf(w, "%s\t%s\n", label, assistantText(value))
	}
}

func (p *AssistantPerson) label() string {
	switch {
	case p == nil:
		return ""
	case p.Name == "":
		return p.UserGUID
	}
	return p.Name
}

func assistantName(name, guid string) string {
	return strings.TrimSpace(name + " " + guid)
}

var assistantMandateStatus = map[string]string{
	"pending":  "Requested, not approved. Nothing new is allowed until a different person approves it in UteamUP.",
	"approved": "Approved.",
	"expired":  "Expired. It no longer allows anything.",
	"rejected": "Rejected. It allows nothing.",
	"revoked":  "Revoked. It no longer allows anything.",
	"replaced": "Replaced by a newer mandate.",
}

func assistantStatus(texts map[string]string, status string) string {
	if text := texts[status]; text != "" {
		return text
	}
	return "Status: " + assistantText(status)
}

func writeAssistantMandate(w io.Writer, m AssistantMandate) {
	fmt.Fprintln(w, assistantStatus(assistantMandateStatus, m.Status))
	writeAssistantMandateDetails(w, m)
}

func writeAssistantMandateDetails(w io.Writer, m AssistantMandate) {
	assistantLine(w, "Mandate", m.MandateGUID)
	assistantLine(w, "Assistant", assistantName(m.ConnectionName, m.ConnectionGUID))
	assistantLine(w, "Areas", strings.Join(m.Areas, ", "))
	if m.AmountLimit == "" {
		assistantLine(w, "Purchases", "no amount")
	} else {
		assistantLine(w, "Purchases", fmt.Sprintf("up to %s %s in total, %s used", m.AmountLimit, m.Currency, m.SpentAmount))
	}
	assistantLine(w, "Ends (UTC)", m.ExpiresAtUTC)
	assistantLine(w, "Requested by", m.RequestedBy.label())
	assistantLine(w, "Decided by", m.DecidedBy.label())
	assistantLine(w, "Decided (UTC)", m.DecidedAtUTC)
	assistantLine(w, "Reason", m.DecisionReason)
	assistantLine(w, "Version", fmt.Sprint(m.Version))
}

func assistantValue(values map[string]json.RawMessage, field string) string {
	raw, ok := values[field]
	if !ok {
		return "not recorded"
	}
	var text *string
	if json.Unmarshal(raw, &text) != nil {
		return string(raw)
	}
	if text == nil || *text == "" {
		return "empty"
	}
	return *text
}

func writeAssistantChange(w io.Writer, c AssistantChange) {
	when := c.AppliedAtUTC
	if when == "" {
		when = "not saved"
	}
	fmt.Fprintln(w, assistantText(fmt.Sprintf("%s %s %s · %s", c.RecordType, c.RecordGUID, c.Operation, when)))
	assistantLine(w, "  Change", c.EntryGUID)
	fields := map[string]bool{}
	for field := range c.Before {
		fields[field] = true
	}
	for field := range c.After {
		fields[field] = true
	}
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		assistantLine(w, "  "+assistantText(field), assistantValue(c.Before, field)+" → "+assistantValue(c.After, field))
	}
	if c.HiddenFieldCount > 0 {
		assistantLine(w, "  Other fields", fmt.Sprintf("%d more changed, values are not kept", c.HiddenFieldCount))
	}
	if c.ChargedAmount != "" {
		assistantLine(w, "  Purchase", c.ChargedAmount.String()+" "+c.Currency)
	}
}

func writeAssistantChanges(w io.Writer, page AssistantChangePage) {
	if len(page.Items) == 0 {
		fmt.Fprintln(w, "No saved changes on this page.")
	}
	for _, change := range page.Items {
		writeAssistantChange(w, change)
		assistantLine(w, "  Group", change.ChangesetGUID)
	}
	fmt.Fprintf(w, "Page %d, %d changes in total.\n", page.Page, page.TotalCount)
	if int64(page.Page)*int64(page.PageSize) < page.TotalCount {
		fmt.Fprintf(w, "More: add --page %d\n", page.Page+1)
	}
}

func writeAssistantWhy(w io.Writer, why AssistantWhy) {
	writeAssistantChange(w, why.Change)
	assistantLine(w, "Group", why.Change.ChangesetGUID)
	assistantLine(w, "Assistant", assistantName(why.ConnectionName, why.ConnectionGUID))
	assistantLine(w, "Tool", why.ToolName)
	assistantLine(w, "Requested by", why.RequestedBy.label())
	approved := why.ApprovedBy.label()
	if why.ApprovedBy == nil {
		approved = "no approval recorded"
	}
	assistantLine(w, "Approved by", approved)
	if len(why.ReadReferences) == 0 {
		assistantLine(w, "Read before", "nothing recorded")
	}
	for _, read := range why.ReadReferences {
		assistantLine(w, "Read before", strings.TrimSpace(read.ReadAtUTC+" "+read.Tool+" "+strings.Join(read.RecordGUIDs, ", ")))
	}
	fmt.Fprintln(w, "The list of what was read can be incomplete.")
	if why.Mandate != nil {
		fmt.Fprintln(w, "Mandate: "+assistantStatus(assistantMandateStatus, why.Mandate.Status))
		writeAssistantMandateDetails(w, *why.Mandate)
	}
}

func (s AssistantChangeset) headline() string {
	if s.Kind == "undo" {
		switch s.Status {
		case "pending":
			return "Undo requested, not done. Nothing is put back until a different person approves it in UteamUP."
		case "applied":
			return "Undo saved. The earlier values are back."
		case "rejected":
			return "Undo rejected. Nothing was put back."
		}
	}
	return assistantStatus(map[string]string{
		"pending":  "Proposed, not saved. Nothing changes until a different person approves it in UteamUP.",
		"applied":  "Saved.",
		"rejected": "Rejected. Nothing was saved.",
		"undone":   "Saved earlier, then undone.",
	}, s.Status)
}

func writeAssistantChangeset(w io.Writer, s AssistantChangeset) {
	fmt.Fprintln(w, s.headline())
	assistantLine(w, "Group", s.ChangesetGUID)
	assistantLine(w, "Version", fmt.Sprint(s.Version))
	assistantLine(w, "Assistant", assistantName(s.ConnectionName, s.ConnectionGUID))
	assistantLine(w, "Tool", s.ToolName)
	assistantLine(w, "Created (UTC)", s.CreatedAtUTC)
	assistantLine(w, "Requested by", s.RequestedBy.label())
	assistantLine(w, "Decided by", s.DecidedBy.label())
	assistantLine(w, "Decided (UTC)", s.DecidedAtUTC)
	assistantLine(w, "Reason", s.DecisionReason)
	assistantLine(w, "Undoes", s.UndoOfGUID)
	assistantLine(w, "Undone by", s.UndoneByGUID)
	for _, change := range s.Changes {
		writeAssistantChange(w, change)
	}
	if s.HasMoreChanges {
		fmt.Fprintf(w, "Only the first %d changes are shown. The group is always undone as a whole.\n", len(s.Changes))
	}
	if s.Status == "applied" && s.Kind != "undo" {
		if s.CanUndo {
			assistantLine(w, "Undo", fmt.Sprintf("ut changeset undo %s --reviewed-version %d --confirm", s.ChangesetGUID, s.Version))
		} else {
			assistantLine(w, "Undo", "not possible for this group")
		}
	}
}
