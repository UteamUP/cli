package plancheck

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	clierrors "github.com/uteamup/cli/internal/errors"
)

type messages struct {
	status, version, checked, shadow, findings, preview string
	noFindings, yes, no, unknownCode                    string
	statuses, codes, actions                            map[string]string
}

var catalog = map[string]messages{
	"en": {
		status: "Status", version: "Version", checked: "Checked", shadow: "Shadow",
		findings: "Findings", preview: "Planned steps (not carried out)",
		noFindings: "none", yes: "yes", no: "no", unknownCode: "Unknown blocker",
		statuses: map[string]string{
			statusClean: "clean", statusBlocked: "blocked",
			statusIncomplete: "incomplete data", statusWaived: "waived by a person",
		},
		codes: map[string]string{
			"PC001": "Parts", "PC002": "Qualification for the work", "PC003": "Permit",
			"PC004": "Conflict or unavailable", "PC005": "Hours", "PC006": "Missing data",
			"PC007": "Other blocker",
		},
		actions: map[string]string{"completeData": "Complete the missing data"},
	},
	"is": {
		status: "Staða", version: "Útgáfa", checked: "Athugað", shadow: "Skuggakeyrsla",
		findings: "Frávik", preview: "Fyrirhuguð skref (ekki framkvæmd)",
		noFindings: "engin", yes: "já", no: "nei", unknownCode: "Óþekkt hindrun",
		statuses: map[string]string{
			statusClean: "án frávika", statusBlocked: "hindrun",
			statusIncomplete: "ófullnægjandi gögn", statusWaived: "undanþága veitt af manneskju",
		},
		codes: map[string]string{
			"PC001": "Varahlutir", "PC002": "Réttindi til verks", "PC003": "Leyfi",
			"PC004": "Árekstur eða ótiltækileiki", "PC005": "Tímar", "PC006": "Gögn vantar",
			"PC007": "Önnur hindrun",
		},
		actions: map[string]string{"completeData": "Fylla út gögn sem vantar"},
	},
}

// ResolveLocale returns "en" or "is". An explicit unsupported locale is an
// error; an unsupported environment locale falls back to English.
func ResolveLocale(explicit string) (string, error) {
	if explicit != "" {
		if locale := language(explicit); catalog[locale].status != "" {
			return locale, nil
		}
		return "", clierrors.NewValidationError("locale", "use en or is")
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			if language(value) == "is" {
				return "is", nil
			}
			break
		}
	}
	return "en", nil
}

func language(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if end := strings.IndexAny(value, "_-.@"); end >= 0 {
		value = value[:end]
	}
	return value
}

// Write prints a readable summary in a locale returned by ResolveLocale.
func (r *Result) Write(w io.Writer, locale string) error {
	text := catalog[locale]
	version, shadow := r.Version, text.no
	if version == "" {
		version = "-"
	}
	if r.Shadow {
		shadow = text.yes
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", text.status, text.statuses[r.Status])
	fmt.Fprintf(&b, "%s: %s\n", text.version, version)
	fmt.Fprintf(&b, "%s: %d\n", text.checked, r.CheckedCount)
	fmt.Fprintf(&b, "%s: %s\n", text.shadow, shadow)
	if len(r.Findings) == 0 {
		fmt.Fprintf(&b, "%s: %s\n", text.findings, text.noFindings)
	} else {
		fmt.Fprintf(&b, "%s (%d):\n", text.findings, len(r.Findings))
		for _, finding := range r.Findings {
			text.writeItem(&b, finding, true)
		}
	}
	if len(r.Preview) > 0 {
		fmt.Fprintf(&b, "%s (%d):\n", text.preview, len(r.Preview))
		for _, step := range r.Preview {
			text.writeItem(&b, step, step.Code != "")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func (m messages) writeItem(b *strings.Builder, item Item, withCode bool) {
	var parts []string
	if withCode {
		label := m.codes[item.Code]
		if label == "" {
			label = m.unknownCode
		}
		parts = append(parts, item.Code+" "+label)
	}
	if item.Action != "" {
		label := m.actions[item.Action]
		if label == "" {
			label = item.Action
		}
		parts = append(parts, label)
	}
	keys := make([]string, 0, len(item.GUIDs))
	for key := range item.GUIDs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts = append(parts, key+"="+item.GUIDs[key])
	}
	fmt.Fprintf(b, "  - %s\n", strings.Join(parts, " · "))
}
