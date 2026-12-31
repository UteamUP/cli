package output

import (
	"encoding/json"
	"fmt"
	"github.com/uteamup/cli/internal/security"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
)

func printTable(data json.RawMessage) error {
	var raw any
	if json.Unmarshal(data, &raw) == nil {
		data, _ = json.Marshal(safeTableValue(raw))
	} else {
		data = []byte(security.SafeText(string(data)))
	}
	if data == nil || string(data) == "null" {
		fmt.Println("(no data)")
		return nil
	}

	// Try as array first
	var arr []map[string]any
	if err := json.Unmarshal(data, &arr); err == nil && len(arr) > 0 {
		return printArrayTable(arr)
	}

	// Try as paginated response (common pattern: {items: [...], totalCount: N})
	var paginated struct {
		Items      []map[string]any `json:"items"`
		TotalCount int              `json:"totalCount"`
		Page       int              `json:"page"`
		PageSize   int              `json:"pageSize"`
		// NearMissTotal counts the whole tenant, whatever the page or status filter.
		NearMissTotal *int64 `json:"nearMissTotal"`
	}
	if err := json.Unmarshal(data, &paginated); err == nil && paginated.Items != nil {
		printItems := printArrayTable
		if isCancelByList(paginated.Items) {
			printItems = printCancelByTable
		}
		if err := printItems(paginated.Items); err != nil {
			return err
		}
		if paginated.TotalCount > 0 {
			fmt.Printf("\nShowing %d of %d total (page %d)\n", len(paginated.Items), paginated.TotalCount, paginated.Page)
		}
		if paginated.NearMissTotal != nil {
			fmt.Printf("\nNear misses reported in total: %d\n", *paginated.NearMissTotal)
		}
		return nil
	}

	// Try as single object
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err == nil {
		if isInvoiceDetail(obj) {
			return printInvoiceDetail(obj)
		}
		return printObjectTable(obj)
	}

	// Fall back to raw output
	fmt.Println(string(data))
	return nil
}

func printArrayTable(items []map[string]any) error {
	if len(items) == 0 {
		fmt.Println("(no items)")
		return nil
	}

	// Collect column names from first item
	columns := collectColumns(items[0])

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	// Header
	headers := make([]string, len(columns))
	for i, col := range columns {
		headers[i] = strings.ToUpper(col)
	}
	fmt.Fprintln(w, strings.Join(headers, "\t"))

	// Separator
	seps := make([]string, len(columns))
	for i, h := range headers {
		seps[i] = strings.Repeat("-", len(h))
	}
	fmt.Fprintln(w, strings.Join(seps, "\t"))

	// Rows
	for _, item := range items {
		values := make([]string, len(columns))
		for i, col := range columns {
			values[i] = formatField(col, item[col])
		}
		fmt.Fprintln(w, strings.Join(values, "\t"))
	}

	return w.Flush()
}

// blockRenderedKeys are JSON fields that get their own dedicated block under
// the key/value table instead of being inline-formatted (which would truncate
// them to 60 chars and lose all signal). Each key here has a matching printer
// invoked after the table flush. Transition choices render first when present;
// diagnostic blocks then retain their user → app → database → audit order.
var blockRenderedKeys = map[string]bool{
	"transitionAvailability": true,
	"userActions":            true,
	"additionalNotes":        true,
	"recentApiCalls":         true,
	"recentStoreActions":     true,
	"involvedSourceFiles":    true,
	"recentSqlCommands":      true,
	"statusHistory":          true,
}

func printObjectTable(obj map[string]any) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	_, isComplianceSchedule := obj["awaitingResult"]
	keys := collectColumns(obj)
	for _, key := range keys {
		if isComplianceSchedule && key == "results" {
			continue
		}
		// Block-rendered keys are printed below the inline table so long lists
		// and free-form text don't get truncated to 57 chars inline.
		if blockRenderedKeys[key] {
			continue
		}
		fmt.Fprintf(w, "%s:\t%s\n", key, formatField(key, obj[key]))
	}

	if err := w.Flush(); err != nil {
		return err
	}

	if isComplianceSchedule {
		if err := printComplianceResults(obj["results"]); err != nil {
			return err
		}
	}

	// Lifecycle choices are actionable response metadata, so render them before
	// the diagnostic and audit blocks.
	if availability, ok := obj["transitionAvailability"]; ok {
		printTransitionAvailabilityBlock(availability)
	}
	if v, ok := obj["userActions"]; ok {
		printUserActionsBlock(v)
	}
	if v, ok := obj["additionalNotes"]; ok {
		printAdditionalNotesBlock(v)
	}
	if v, ok := obj["recentApiCalls"]; ok {
		printRecentAPICallsBlock(v)
	}
	if v, ok := obj["recentStoreActions"]; ok {
		printRecentStoreActionsBlock(v)
	}
	if v, ok := obj["involvedSourceFiles"]; ok {
		printStringListBlock("Source files involved", v)
	}
	if v, ok := obj["recentSqlCommands"]; ok {
		printStringListBlock("Recent SQL commands", v)
	}
	if hist, ok := obj["statusHistory"]; ok {
		printStatusHistoryBlock(hist)
	}

	return nil
}

// printComplianceResults lists calibration or inspection results on their own rows,
// so the result GUID that attach-certificate needs is readable in full.
func printComplianceResults(value any) error {
	items, _ := value.([]any)
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if result, ok := item.(map[string]any); ok {
			rows = append(rows, map[string]any{
				"guid": result["guid"], "outcome": result["outcome"], "performedAt": result["performedAt"],
				"dueDateAfter": result["dueDateAfter"], "certificateNumber": result["certificateNumber"],
				"certificateAttached": result["certificateDocumentGuid"] != nil,
			})
		}
	}
	fmt.Println("\nResults:")
	return printArrayTable(rows)
}

func printTransitionAvailabilityBlock(value any) {
	fmt.Println()
	fmt.Println("Transition availability:")

	availability, ok := value.(map[string]any)
	if !ok {
		fmt.Println("  (unavailable: malformed response)")
		return
	}
	printTransitionBlockedReason("  ", availability)

	options, ok := availability["options"].([]any)
	if !ok || len(options) == 0 {
		if stringVal(availability["blockedReasonCode"]) == "" &&
			stringVal(availability["blockedReason"]) == "" {
			fmt.Println("  (no transitions)")
		}
		return
	}

	for _, value := range options {
		option, ok := value.(map[string]any)
		if !ok {
			fmt.Println("  - (unavailable: malformed option)")
			continue
		}
		state := "blocked"
		if available, ok := option["isAvailable"].(bool); ok && available {
			state = "available"
		}
		fmt.Printf(
			"  - %s -> %s  [%s]\n",
			stringVal(option["actionKey"]),
			stringVal(option["toStatus"]),
			state,
		)
		printTransitionRequirements(option["requirements"])
		printTransitionRoles("    eligible roles", option["eligibleRoles"])
		printTransitionApproval(option["approval"])
		printTransitionBlockedReason("    ", option)
	}
}

func printTransitionRequirements(value any) {
	requirements, ok := value.(map[string]any)
	if !ok {
		fmt.Println("    requirements: unavailable")
		return
	}
	fmt.Printf(
		"    requirements: reason=%s, evidence=%s, decision=%s, independentActor=%s, attestation=%s\n",
		yesNo(requirements["requiresReason"]),
		yesNo(requirements["requiresEvidence"]),
		yesNo(requirements["requiresDecision"]),
		yesNo(requirements["requiresIndependentActor"]),
		yesNo(requirements["requiresAttestation"]),
	)
}

func printTransitionApproval(value any) {
	if value == nil {
		return
	}
	approval, ok := value.(map[string]any)
	if !ok {
		fmt.Println("    approval: unavailable")
		return
	}
	fmt.Printf(
		"    approval: %s, minimum approvers=%s\n",
		stringVal(approval["decisionKind"]),
		stringVal(approval["minimumApprovers"]),
	)
	printTransitionRoles("    required roles", approval["requiredRoles"])
}

func printTransitionRoles(label string, value any) {
	entries, ok := value.([]any)
	if !ok || len(entries) == 0 {
		fmt.Printf("%s: (none)\n", label)
		return
	}
	roles := make([]string, 0, len(entries))
	for _, value := range entries {
		role, ok := value.(map[string]any)
		if !ok {
			roles = append(roles, "unavailable")
			continue
		}
		roleKey := stringVal(role["roleKey"])
		permissionKey := stringVal(role["permissionKey"])
		if permissionKey != "" {
			roles = append(roles, fmt.Sprintf("%s (%s)", roleKey, permissionKey))
		} else {
			roles = append(roles, roleKey)
		}
	}
	fmt.Printf("%s: %s\n", label, strings.Join(roles, ", "))
}

func printTransitionBlockedReason(indent string, value map[string]any) {
	code := stringVal(value["blockedReasonCode"])
	reason := stringVal(value["blockedReason"])
	if code == "" && reason == "" {
		return
	}
	if code == "" {
		fmt.Printf("%sblocked: %s\n", indent, reason)
		return
	}
	if reason == "" {
		fmt.Printf("%sblocked: %s\n", indent, code)
		return
	}
	fmt.Printf("%sblocked: %s - %s\n", indent, code, reason)
}

func yesNo(value any) string {
	if enabled, ok := value.(bool); ok {
		if enabled {
			return "yes"
		}
		return "no"
	}
	return "unavailable"
}

// printStatusHistoryBlock renders the `statusHistory` array as a chronological
// block of one line per transition. Used by `bugs get` so a human (or the
// uteamup-debug skill) can see the full audit trail without following up with
// `-o json` and jq. Only intended for the single-object path; list output
// intentionally skips this to stay scannable.
func printStatusHistoryBlock(v any) {
	entries, ok := v.([]any)
	if !ok || len(entries) == 0 {
		fmt.Println()
		fmt.Println("History: (none)")
		return
	}

	rows := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		if m, ok := e.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return stringVal(rows[i]["changedAtUtc"]) < stringVal(rows[j]["changedAtUtc"])
	})

	// Reserve ~60 chars for ts + status arrow + author + separators.
	noteBudget := terminalWidth() - 60
	if noteBudget < 20 {
		noteBudget = 20
	}

	fmt.Println()
	fmt.Println("History:")
	for _, r := range rows {
		ts := stringVal(r["changedAtUtc"])
		from := stringVal(r["fromStatus"])
		to := stringVal(r["toStatus"])
		author := stringVal(r["changedByUserEmail"])
		if author == "" {
			author = stringVal(r["changedByUserId"])
		}
		note := stringVal(r["note"])
		if len(note) > noteBudget {
			note = note[:noteBudget-3] + "..."
		}
		fmt.Printf("  %s  %s -> %s  %s  %s\n", ts, from, to, author, note)
	}
}

// printUserActionsBlock renders the per-page user-action trail as a numbered
// list of "user → <verb> <target>" lines. Each entry is `{type, target,
// oldValue?, newValue?, ts}`. Skipped silently when the field is null/empty
// so unrelated `bugs get` calls don't grow noisy.
func printUserActionsBlock(v any) {
	entries, ok := v.([]any)
	if !ok || len(entries) == 0 {
		return
	}
	fmt.Println()
	fmt.Println("User actions:")
	for i, e := range entries {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		typ := stringVal(m["type"])
		target := stringVal(m["target"])
		old := stringVal(m["oldValue"])
		newv := stringVal(m["newValue"])
		line := fmt.Sprintf("user → %s %s", typ, target)
		if old != "" || newv != "" {
			if old != "" && newv != "" {
				line += fmt.Sprintf(" → %s → %s", old, newv)
			} else if newv != "" {
				line += fmt.Sprintf(" → %s", newv)
			}
		}
		fmt.Printf("  %d. %s\n", i+1, line)
	}
}

// printAdditionalNotesBlock renders the freeform admin notes as an indented
// paragraph below the inline table. Skipped when null or empty.
func printAdditionalNotesBlock(v any) {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return
	}
	fmt.Println()
	fmt.Println("Additional notes:")
	for _, line := range strings.Split(s, "\n") {
		fmt.Printf("  %s\n", line)
	}
}

// printRecentAPICallsBlock renders the API trail as one line per call:
// "<status> <method> <endpoint>  <duration>ms  (called from <file>)".
// Failed calls (status >= 400) are prefixed with "!" so they jump out in a
// scan. Skipped when null or empty.
func printRecentAPICallsBlock(v any) {
	entries, ok := v.([]any)
	if !ok || len(entries) == 0 {
		return
	}
	fmt.Println()
	fmt.Println("Recent API calls:")
	for _, e := range entries {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		statusStr := stringVal(m["status"])
		marker := " "
		if n, ok := m["status"].(float64); ok && n >= 400 {
			marker = "!"
		}
		fmt.Printf("  %s %s %s %s  %sms",
			marker,
			statusStr,
			stringVal(m["method"]),
			stringVal(m["endpoint"]),
			stringVal(m["durationMs"]),
		)
		if from := stringVal(m["calledFromFile"]); from != "" {
			fmt.Printf("  (from %s)", from)
		}
		fmt.Println()
	}
}

// printRecentStoreActionsBlock renders the Pinia store-action trail as one
// line per invocation: "<outcome> <store>/<action>  <duration>ms".
// Skipped when null or empty.
func printRecentStoreActionsBlock(v any) {
	entries, ok := v.([]any)
	if !ok || len(entries) == 0 {
		return
	}
	fmt.Println()
	fmt.Println("Recent store actions:")
	for _, e := range entries {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		outcome := stringVal(m["outcome"])
		marker := " "
		if outcome == "error" {
			marker = "!"
		}
		fmt.Printf("  %s %s %s/%s",
			marker,
			outcome,
			stringVal(m["store"]),
			stringVal(m["action"]),
		)
		if d := stringVal(m["durationMs"]); d != "" && d != "<nil>" {
			fmt.Printf("  %sms", d)
		}
		fmt.Println()
	}
}

// printStringListBlock renders an array of strings as a numbered list under
// the given heading. Used for `involvedSourceFiles` and `recentSqlCommands`.
// Skipped when null or empty.
func printStringListBlock(heading string, v any) {
	entries, ok := v.([]any)
	if !ok || len(entries) == 0 {
		return
	}
	fmt.Println()
	fmt.Printf("%s:\n", heading)
	for i, e := range entries {
		s, ok := e.(string)
		if !ok {
			s = fmt.Sprintf("%v", e)
		}
		fmt.Printf("  %d. %s\n", i+1, s)
	}
}

func stringVal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// terminalWidth returns the caller's terminal width in columns, preferring
// the COLUMNS env var and falling back to 160 so long notes don't wrap on
// desktop-sized terminals that don't export COLUMNS.
func terminalWidth() int {
	if col := os.Getenv("COLUMNS"); col != "" {
		if w, err := strconv.Atoi(col); err == nil && w > 40 {
			return w
		}
	}
	return 160
}

func collectColumns(obj map[string]any) []string {
	// Prioritize common columns first, then alphabetical
	priority := []string{"id", "name", "title", "status", "type", "createdAt", "updatedAt"}
	seen := make(map[string]bool)
	var columns []string

	for _, col := range priority {
		if _, ok := obj[col]; ok {
			columns = append(columns, col)
			seen[col] = true
		}
	}

	var remaining []string
	for key := range obj {
		if !seen[key] {
			remaining = append(remaining, key)
		}
	}
	sort.Strings(remaining)
	columns = append(columns, remaining...)

	return columns
}

// fullLinkKeys are links a person has to open, so they are never shortened.
var fullLinkKeys = map[string]bool{"visitUrl": true, "reviewUrl": true}

func formatField(key string, v any) string {
	if link, ok := v.(string); ok && fullLinkKeys[key] {
		return link
	}
	return formatValue(v)
}

func formatValue(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		if runes := []rune(val); len(runes) > 60 {
			return string(runes[:57]) + "..."
		}
		return val
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%.2f", val)
	case bool:
		if val {
			return "yes"
		}
		return "no"
	case map[string]any, []any:
		b, _ := json.Marshal(val)
		s := string(b)
		if len(s) > 60 {
			return s[:57] + "..."
		}
		return s
	default:
		return fmt.Sprintf("%v", val)
	}
}

func safeTableValue(value any) any {
	switch v := value.(type) {
	case string:
		return security.SafeText(v)
	case []any:
		for i, item := range v {
			v[i] = safeTableValue(item)
		}
		return v
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[security.SafeText(key)] = safeTableValue(item)
		}
		return out
	default:
		return value
	}
}
