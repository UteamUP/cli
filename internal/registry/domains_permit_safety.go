package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
)

const (
	permitClashesTool       = "UteamupWorkPermitClashes"
	permitHistoryTool       = "UteamupWorkPermitPreWorkHistory"
	nearMissTool            = "UteamupSafetyincidentNearMiss"
	capaFailureCompareTool  = "UteamupCapaFailureComparison"
	permitClashLimit        = 100
	nearMissSummaryMaxUnits = 1000
)

func init() {
	Register(&Domain{
		Name:        "nearmiss",
		Aliases:     []string{"near-miss"},
		Description: "Report near misses. Reports are anonymous and are counted for the tenant",
		APIPath:     "/api/safetyincident",
		Actions: []Action{{
			Name: "add", Description: "Report a near miss in one sentence. Leave out names and other personal details",
			ToolName: nearMissTool, HTTPMethod: "POST", RESTPath: "near-miss", RejectExtraArgs: true,
			Args: []ArgDef{{Name: "summary", Description: "What nearly happened, in quotes (1-1000 characters)", Required: true, Type: "string"}},
			Flags: []FlagDef{
				{Name: "client-guid", Type: "non-empty-uuid", Description: "GUID of this report. The CLI generates and prints one if omitted; pass the same value to retry"},
				{Name: "occurred-at", Type: "string", Description: "When it happened, with a time zone (2026-12-31T08:30:00Z). Defaults to now"},
				{Name: "location-guid", Type: "non-empty-uuid", Description: "Location GUID"},
				{Name: "asset-guid", Type: "non-empty-uuid", Description: "Asset GUID"},
				{Name: "document-guid", Type: "non-empty-uuid", Description: "GUID of a photo you have already uploaded (needs Document.View)"},
			},
		}},
	})

	Register(&Domain{
		Name:        "evidence-pack",
		Aliases:     []string{"evidence-packs"},
		Description: "Build the evidence package an auditor asks for",
		APIPath:     "/api/quality/audits",
		Actions: []Action{{
			Name: "create", Description: "Queue the evidence package of one audit. Find the audit with audit search first; the same key returns the current status",
			ToolName: "UteamupQualityAuditEvidencePack", HTTPMethod: "POST", RESTPath: "evidence-packs", RejectExtraArgs: true,
			Args: []ArgDef{qualityAuditPublicGUIDArgument("auditGuid", "Audit public GUID")},
			Flags: []FlagDef{{
				Name: "idempotency-key", Type: "string", HeaderName: "Idempotency-Key", GenerateGUIDIfEmpty: true,
				Description: "Key of this request (8-128 bytes). The CLI generates and prints one if omitted; pass the same value to read the status",
			}},
		}},
	})
}

func permitSafetyActions() []Action {
	return []Action{
		{
			Name: "clashes", Description: "List permits that overlap this permit in place and time. An empty list is not an approval",
			ToolName: permitClashesTool, HTTPMethod: "GET", RESTBasePath: "/api/workpermit", RESTPath: "clashes", RejectExtraArgs: true,
			Args: []ArgDef{{Name: "work-permit-guid", QueryName: "permitGuid", Description: "Work permit GUID", Required: true, Type: "non-empty-uuid"}},
		},
		{
			Name: "history", Description: "List up to five earlier incidents at a location or on an asset before work starts. Shows no names",
			ToolName: permitHistoryTool, HTTPMethod: "GET", RESTBasePath: "/api/workpermit", RESTPath: "pre-work-history", RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "location-guid", QueryName: "locationGuid", Description: "Location GUID. Give this, --asset-guid or both", Type: "non-empty-uuid"},
				{Name: "asset-guid", QueryName: "assetGuid", Description: "Asset GUID. Give this, --location-guid or both", Type: "non-empty-uuid"},
			},
		},
	}
}

func auditMeasurementActions() []Action {
	audit := []ArgDef{qualityAuditPublicGUIDArgument("auditGuid", "Audit public GUID")}
	return []Action{
		{
			Name: "measurement-add", Description: "Record a measured value with its limits. The server returns WithinLimits, Warning or LimitReached",
			ToolName: "UteamupQualityAuditRecordMeasurement", HTTPMethod: "POST", RESTPath: "{auditGuid}/measurements",
			RejectExtraArgs: true, Args: audit,
			Flags: []FlagDef{
				{Name: "metric", Description: "What was measured (up to 100 characters)", Required: true, Type: "string"},
				{Name: "unit", Description: "Unit of the value and the limits (up to 32 characters)", Required: true, Type: "string"},
				{Name: "value", Description: "Measured value", Required: true, Type: "decimal"},
				{Name: "minimum", Description: "Lower limit", Required: true, Type: "decimal"},
				{Name: "maximum", Description: "Upper limit", Required: true, Type: "decimal"},
				{Name: "warning-margin", Description: "Distance from a limit at which a warning starts; at most half the range", Required: true, Type: "decimal"},
			},
		},
		{
			Name: "measurements", Description: "List the last 100 recorded measurements of an audit",
			ToolName: "UteamupQualityAuditMeasurements", HTTPMethod: "GET", RESTPath: "{auditGuid}/measurements",
			RejectExtraArgs: true, Args: audit,
		},
	}
}

func capaFailureComparisonActions() []Action {
	action := func(name, method, description string) Action {
		return Action{
			Name: name, Description: description, ToolName: capaFailureCompareTool, HTTPMethod: method,
			RESTPath: "{correctivePreventiveActionGuid}/failure-comparison", RejectExtraArgs: true,
			Args:  []ArgDef{correctivePreventiveActionGUIDArgument()},
			Flags: []FlagDef{{Name: "asset-guid", QueryName: "assetGuid", Description: "Asset whose failures are compared", Required: true, Type: "non-empty-uuid"}},
		}
	}
	return []Action{
		action("failure-comparison", "GET", "Read the last recorded failure count before and after a CAPA"),
		action("failure-comparison-capture", "POST", "Count and record failures before and after a CAPA over equal periods. Does not approve the CAPA"),
	}
}

func prepareSafetyRequest(cmd *cobra.Command, action Action, args, query map[string]any) error {
	switch action.ToolName {
	case permitHistoryTool:
		if query["locationGuid"] == nil && query["assetGuid"] == nil {
			return fmt.Errorf("give --location-guid, --asset-guid or both")
		}
	case nearMissTool:
		summary := strings.TrimSpace(fmt.Sprint(args["summary"]))
		// The server counts UTF-16 units.
		if units := len(utf16.Encode([]rune(summary))); units < 1 || units > nearMissSummaryMaxUnits {
			return fmt.Errorf("summary must be 1 to %d characters", nearMissSummaryMaxUnits)
		}
		args["summary"] = summary
		if value := args["occurredAt"]; value != nil {
			occurred, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(fmt.Sprint(value)))
			if err != nil {
				return fmt.Errorf("invalid --occurred-at: use a date and time with a time zone, such as 2026-12-31T08:30:00Z")
			}
			args["occurredAt"] = occurred.UTC().Format(time.RFC3339Nano)
		}
		if args["clientGuid"] == nil {
			generated, err := newRequestGUID()
			if err != nil {
				return fmt.Errorf("generate --client-guid: %w", err)
			}
			args["clientGuid"] = generated
			fmt.Fprintf(cmd.ErrOrStderr(), "Using generated --client-guid %s; pass it again to retry this report safely.\n", generated)
		}
	}
	return nil
}

// explainSafetyError tells the caller how to repeat a near miss whose outcome is
// unknown. A new GUID or a second photo upload would count the event twice.
func explainSafetyError(action Action, args map[string]any, err error) error {
	if action.ToolName != nearMissTool {
		return err
	}
	var auth *clierrors.AuthError
	var signedOut *clierrors.NotAuthenticatedError
	if errors.As(err, &auth) || errors.As(err, &signedOut) {
		return err
	}
	var api *clierrors.APIError
	if errors.As(err, &api) && api.StatusCode < 500 && !strings.Contains(api.Body, "near_miss_retry") {
		return err
	}
	photo := ""
	if document := args["documentGuid"]; document != nil {
		photo = fmt.Sprintf(" and --document-guid %v (do not upload the photo again)", document)
	}
	return fmt.Errorf("%w\nThe report may not be saved. Run the same command with the same details, --client-guid %v%s", err, args["clientGuid"], photo)
}

// presentSafetyResult adds the limits of a safety answer on stderr. JSON and YAML
// keep the server's codes; only the table shows them in the terminal language.
func presentSafetyResult(cmd *cobra.Command, action Action, format output.Format, result json.RawMessage) (json.RawMessage, error) {
	note := func(text string) { fmt.Fprintln(cmd.ErrOrStderr(), text) }
	switch action.ToolName {
	case permitClashesTool:
		rows, err := safetyRows(result)
		if err != nil {
			return nil, fmt.Errorf("overlapping permits could not be read; do not approve the permit from this answer: %w", err)
		}
		switch {
		case len(rows) == 0:
			note("No overlapping permits were found. This does not approve the permit or assess the work.")
		case len(rows) >= permitClashLimit:
			note(fmt.Sprintf("At least %d overlapping permits; the list may be incomplete. The server refuses approval while permits overlap.", len(rows)))
		default:
			note(fmt.Sprintf("Overlapping permits: %d. The server refuses approval while permits overlap.", len(rows)))
		}
	case permitHistoryTool:
		rows, err := safetyRows(result)
		if err != nil {
			return nil, fmt.Errorf("earlier incidents could not be read: %w", err)
		}
		if len(rows) == 0 {
			note("No earlier incidents are recorded here. This does not assess the work.")
			return result, nil
		}
		if format != output.FormatTable {
			return result, nil
		}
		language := terminalLanguage()
		for _, row := range rows {
			if code, ok := row["summary"].(string); ok {
				row["summary"] = incidentLabel(code, language)
			}
		}
		return json.Marshal(rows)
	case capaFailureCompareTool:
		// ASP.NET answers 204 without a body when nothing is recorded.
		if trimmed := bytes.TrimSpace(result); len(trimmed) == 0 || string(trimmed) == "null" {
			note("No comparison is recorded for this CAPA and asset.")
			return json.RawMessage("null"), nil
		}
	}
	return result, nil
}

func safetyRows(result json.RawMessage) ([]map[string]any, error) {
	var rows []map[string]any
	if err := json.Unmarshal(result, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, fmt.Errorf("the response has no list")
	}
	return rows, nil
}

// terminalLanguage follows the POSIX order and falls back to English.
func terminalLanguage() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		language, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(value, "-", "_")), "_")
		language, _, _ = strings.Cut(language, ".")
		if language == "no" || language == "nn" {
			language = "nb"
		}
		return language
	}
	return "en"
}

// incidentLabel shows an unknown code unchanged so a new server category is not hidden.
func incidentLabel(code, language string) string {
	labels, known := incidentLabels[code]
	if !known {
		return code
	}
	if label := labels[language]; label != "" {
		return label
	}
	return labels["en"]
}

var incidentLabels = map[string]map[string]string{
	"near_miss": {
		"en": "Near miss", "is": "Næstum-slys", "pl": "Zdarzenie potencjalnie wypadkowe", "de": "Beinaheunfall",
		"es": "Cuasiaccidente", "fr": "Presqu'accident", "da": "Nærved-ulykke", "sv": "Tillbud", "fo": "Næstan-óhapp",
		"nb": "Nestenulykke", "pt": "Quase acidente", "hi": "बाल-बाल बची दुर्घटना", "zh": "未遂事故",
	},
	"amputation": {
		"en": "Amputation", "is": "Aflimun", "pl": "Amputacja", "de": "Amputation", "es": "Amputación", "fr": "Amputation",
		"da": "Amputation", "sv": "Amputation", "fo": "Amputatión", "nb": "Amputasjon", "pt": "Amputação", "hi": "अंग-विच्छेदन", "zh": "截肢",
	},
	"eye_loss": {
		"en": "Loss of an eye", "is": "Augnmissir", "pl": "Utrata oka", "de": "Verlust eines Auges", "es": "Pérdida de un ojo",
		"fr": "Perte d'un œil", "da": "Tab af et øje", "sv": "Förlust av ett öga", "fo": "Mist eyga", "nb": "Tap av et øye",
		"pt": "Perda de um olho", "hi": "आँख की क्षति", "zh": "失去眼睛",
	},
	"fatal_incident": {
		"en": "Fatal incident", "is": "Banaslys", "pl": "Wypadek śmiertelny", "de": "Tödlicher Unfall", "es": "Accidente mortal",
		"fr": "Accident mortel", "da": "Dødsulykke", "sv": "Dödsolycka", "fo": "Deyðsvanlukka", "nb": "Dødsulykke",
		"pt": "Acidente mortal", "hi": "घातक दुर्घटना", "zh": "死亡事故",
	},
	"hospitalization": {
		"en": "Hospitalization", "is": "Innlögn á sjúkrahús", "pl": "Hospitalizacja", "de": "Krankenhausaufenthalt",
		"es": "Hospitalización", "fr": "Hospitalisation", "da": "Hospitalsindlæggelse", "sv": "Sjukhusvistelse",
		"fo": "Innløga á sjúkrahús", "nb": "Sykehusinnleggelse", "pt": "Hospitalização", "hi": "अस्पताल में भर्ती", "zh": "住院",
	},
	"recordable_incident": {
		"en": "Recordable incident", "is": "Skráningarskylt slys", "pl": "Wypadek podlegający rejestracji",
		"de": "Meldepflichtiger Unfall", "es": "Accidente registrable", "fr": "Accident à enregistrer",
		"da": "Registreringspligtig ulykke", "sv": "Registreringspliktig olycka", "fo": "Skrásetingarskyldug vanlukka",
		"nb": "Registreringspliktig ulykke", "pt": "Acidente de registo obrigatório", "hi": "दर्ज करने योग्य दुर्घटना", "zh": "应记录事故",
	},
	"incident": {
		"en": "Incident", "is": "Atvik", "pl": "Zdarzenie", "de": "Vorfall", "es": "Incidente", "fr": "Incident", "da": "Hændelse",
		"sv": "Händelse", "fo": "Hending", "nb": "Hendelse", "pt": "Incidente", "hi": "घटना", "zh": "事件",
	},
}
