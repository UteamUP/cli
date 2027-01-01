package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	itGuideServicesTool = "UteamupKnowledgeGuideServices"
	itGuideServiceTool  = "UteamupKnowledgeGuideService"
	itGuideIncidentTool = "UteamupKnowledgeGuideIncident"
	itGuideDraftTool    = "UteamupKnowledgeGuideDraft"
	itGuideDecideTool   = "UteamupKnowledgeGuideDecide"

	itGuideIncidentPath = "service-guides/incidents/{incidentGuid}"
	// The server gives UPMate two minutes and then saves. Hanging up earlier throws the draft away.
	itGuideDraftTimeout = 3 * time.Minute
)

// itKnowledgeActions mirrors ITServiceGuideController: one article per incident on each IT service.
func itKnowledgeActions() []Action {
	incident := []ArgDef{{Name: "incident-guid", BodyName: "incidentGuid", Description: "Incident GUID from \"ut it knowledge service\"", Type: "non-empty-uuid", Required: true}}
	actions := []Action{
		{
			Name:        "services",
			Description: "List IT services and how many of their incidents have no article, wait for a person or are approved",
			ToolName:    itGuideServicesTool,
			HTTPMethod:  http.MethodGet,
			RESTPath:    "service-guides",
			renderTable: renderITGuideServices,
		},
		{
			Name:        "service",
			Description: "List what can go wrong on one IT service and the state of each article",
			ToolName:    itGuideServiceTool,
			HTTPMethod:  http.MethodGet,
			RESTPath:    "service-guides/{serviceGuid}",
			Args:        []ArgDef{{Name: "service-guid", BodyName: "serviceGuid", Description: "Service GUID from \"ut it knowledge services\"", Type: "non-empty-uuid", Required: true}},
			renderTable: renderITGuideService,
		},
		{
			Name:        "show",
			Description: "Show how to fix one incident by hand, automatically and with UPMate, found from the incident or one of its alerts",
			ToolName:    itGuideIncidentTool,
			HTTPMethod:  http.MethodGet,
			RESTPath:    "service-guides/{kind}s/{targetGuid}",
			Args: []ArgDef{
				{Name: "kind", Description: "incident or alert", Type: "string", AllowedValues: []string{"incident", "alert"}, Required: true},
				{Name: "target-guid", BodyName: "targetGuid", Description: "Incident GUID or alert GUID", Type: "non-empty-uuid", Required: true},
			},
			renderTable: renderITGuideIncident,
		},
		{
			Name:        "draft",
			Description: "Show what UPMate would read and the highest price; with --confirm, let UPMate write the draft. Never publishes",
			ToolName:    itGuideDraftTool,
			HTTPMethod:  http.MethodPost,
			RESTPath:    itGuideIncidentPath + "/draft",
			Args:        incident,
			Flags: []FlagDef{
				{Name: "draft-version", BodyName: "draftVersion", Description: "Exact draft version shown without --confirm", Type: "non-empty-uuid"},
				{Name: "max-credits", BodyName: "maximumCredits", Description: "The highest price shown without --confirm", Type: "int"},
				{Name: "space-guid", BodyName: "spaceGuid", Description: "Knowledge space for a new article (default: General)", Type: "non-empty-uuid"},
				{Name: "confirm", BodyName: "confirmed", Description: "Agree to the price and start the draft", Type: "bool"},
			},
			renderTable:    renderITGuideDraft,
			checkOutcome:   checkITGuideDraft,
			minimumTimeout: itGuideDraftTimeout,
		},
		{
			Name:        "review",
			Description: "Show the article text, any suggested change and the review version to decide on",
			ToolName:    itGuideIncidentTool,
			HTTPMethod:  http.MethodGet,
			RESTPath:    itGuideIncidentPath,
			Args:        incident,
			renderTable: renderITGuideReview,
		},
	}
	for _, decision := range []struct{ name, value, description, done string }{
		{"accept-change", "accept-change", "Put UPMate's suggested change into the article", "The suggested change is now in the article."},
		{"dismiss-change", "dismiss-change", "Drop UPMate's suggested change and keep the article as it is", "The suggested change was dropped. The article was not changed."},
		{"publish", "approve", "Approve and publish the article you have reviewed", "The article is published."},
	} {
		actions = append(actions, Action{
			Name:        decision.name,
			Description: decision.description,
			ToolName:    itGuideDecideTool,
			HTTPMethod:  http.MethodPost,
			RESTPath:    itGuideIncidentPath + "/decision",
			FixedBody:   map[string]any{"decision": decision.value},
			Args:        incident,
			Flags: []FlagDef{
				{Name: "review-version", BodyName: "reviewVersion", Description: "Exact review version from \"ut it knowledge review\"", Type: "non-empty-uuid", Required: true},
				{Name: "confirm", BodyName: "confirmed", Description: "Confirm that a person has read it and decided", Type: "bool", Required: true, MustBeTrue: true},
			},
			renderTable: renderITGuideDecision(decision.done),
		})
	}
	for index := range actions {
		actions[index].Group = "knowledge"
		actions[index].RejectExtraArgs = true
		// Articles can be limited to some readers, so no copy is left in the export folder.
		actions[index].DisableResponseExport = true
		actions[index].explainError = explainITGuideError(actions[index].ToolName)
	}
	return actions
}

// prepareITKnowledge turns a draft without --confirm into a free read of the sources and the price.
func prepareITKnowledge(cmd *cobra.Command, action Action, args map[string]any) (Action, error) {
	if action.ToolName != itGuideDraftTool {
		return action, nil
	}
	if credits, given := args["maximumCredits"].(int); given && credits < 0 {
		return action, errors.New("invalid --max-credits: must be 0 or greater")
	}
	if confirmed, _ := args["confirmed"].(bool); confirmed {
		if !cmd.Flags().Changed("draft-version") || !cmd.Flags().Changed("max-credits") {
			return action, errors.New("--confirm needs the --draft-version and --max-credits you agreed to; run the command without --confirm to see them")
		}
		return action, nil
	}
	space, _ := args["spaceGuid"].(string)
	for _, name := range []string{"draftVersion", "maximumCredits", "spaceGuid", "confirmed"} {
		delete(args, name)
	}
	action.ToolName = itGuideIncidentTool
	action.HTTPMethod = http.MethodGet
	action.RESTPath = itGuideIncidentPath
	action.minimumTimeout = 0
	action.checkOutcome = nil
	action.explainError = explainITGuideError(itGuideIncidentTool)
	action.renderTable = func(w io.Writer, data json.RawMessage) error { return renderITGuideOffer(w, data, space) }
	return action, nil
}

// explainITGuideError says what a refusal means for this command. The server's own answer is kept.
func explainITGuideError(tool string) func(error) error {
	return func(err error) error {
		var apiErr *clierrors.APIError
		answered := errors.As(err, &apiErr)
		writes := tool == itGuideDraftTool || tool == itGuideDecideTool
		switch {
		case !answered || apiErr.StatusCode >= http.StatusInternalServerError || apiErr.StatusCode == http.StatusRequestTimeout:
			var auth *clierrors.AuthError
			var signedOut *clierrors.NotAuthenticatedError
			if !writes || errors.As(err, &auth) || errors.As(err, &signedOut) {
				return err
			}
			if tool == itGuideDraftTool {
				return fmt.Errorf("it is not known whether the draft was written or charged; look at the article with \"ut it knowledge review\" before you try again: %w", err)
			}
			return fmt.Errorf("it is not known whether the decision was saved; run \"ut it knowledge review\" before you try again: %w", err)
		case apiErr.StatusCode == http.StatusForbidden:
			return fmt.Errorf("articles for IT services are a preview that may not be turned on for you, or you lack a permission this command needs: %w", err)
		case apiErr.StatusCode == http.StatusNotFound && tool == itGuideServicesTool:
			return fmt.Errorf("this server version does not have articles for IT services yet: %w", err)
		case apiErr.StatusCode == http.StatusNotFound:
			return fmt.Errorf("nothing was found for this GUID; alerts older than 180 days are not included, and an older server does not have this preview: %w", err)
		case apiErr.StatusCode == http.StatusConflict && strings.Contains(apiErr.Body, "it_service_guide_unavailable") && tool == itGuideDraftTool:
			return fmt.Errorf("UPMate cannot write here now, for example because the article is archived; nothing was charged: %w", err)
		case apiErr.StatusCode == http.StatusConflict && strings.Contains(apiErr.Body, "it_service_guide_unavailable"):
			return fmt.Errorf("the article cannot be changed this way, for example because it is archived or already published: %w", err)
		case apiErr.StatusCode == http.StatusConflict && tool == itGuideDraftTool:
			return fmt.Errorf("the sources, the price or the article changed, so nothing was drafted or charged; run \"ut it knowledge draft\" without --confirm to see the new offer: %w", err)
		case apiErr.StatusCode == http.StatusConflict:
			return fmt.Errorf("the article or the suggestion changed after you read it, so nothing was decided; run \"ut it knowledge review\" again: %w", err)
		}
		return err
	}
}

type itGuideStep struct {
	Text    string   `json:"text"`
	OS      string   `json:"os"`
	Tested  bool     `json:"tested"`
	Sources []string `json:"sources"`
}

type itGuideText struct {
	Symptoms   []string      `json:"symptoms"`
	Steps      []itGuideStep `json:"steps"`
	Minutes    *int          `json:"minutes"`
	WithUpmate string        `json:"withUpmate"`
}

// itGuideDetail leaves out nothing a person needs to decide. The server omits null fields.
type itGuideDetail struct {
	ServiceName     string       `json:"serviceName"`
	IncidentGUID    string       `json:"incidentGuid"`
	Kind            string       `json:"kind"`
	Label           string       `json:"label"`
	Status          string       `json:"status"`
	ReviewVersion   string       `json:"reviewVersion"`
	ArticleGUID     string       `json:"articleGuid"`
	Title           string       `json:"title"`
	HTML            string       `json:"html"`
	ArticleRevision *int         `json:"articleRevision"`
	EditedByPerson  bool         `json:"editedByPerson"`
	Guide           *itGuideText `json:"guide"`
	Automatic       *struct {
		Name      string `json:"name"`
		Enabled   bool   `json:"enabled"`
		Succeeded int    `json:"succeeded"`
		Runs      int    `json:"runs"`
	} `json:"automatic"`
	Sources []struct {
		Reference string `json:"reference"`
		Kind      string `json:"kind"`
		Label     string `json:"label"`
		AtUTC     string `json:"atUtc"`
	} `json:"sources"`
	SeenOn   []string `json:"seenOn"`
	Proposal *struct {
		Reason string       `json:"reason"`
		Title  string       `json:"title"`
		HTML   string       `json:"html"`
		Guide  *itGuideText `json:"guide"`
	} `json:"proposal"`
	Offer *struct {
		Alerts         int    `json:"alerts"`
		Workorders     int    `json:"workorders"`
		Manuals        int    `json:"manuals"`
		MaximumCredits *int   `json:"maximumCredits"`
		DraftVersion   string `json:"draftVersion"`
	} `json:"offer"`
}

var (
	itGuideStatuses = map[string]string{
		"Missing":         "Missing",
		"Draft":           "Draft",
		"InReview":        "In review",
		"Approved":        "Approved",
		"ChangeSuggested": "Change suggested",
		"Archived":        "Archived",
		"Unavailable":     "Not open to you",
	}

	itGuideKinds = map[string]string{
		"Stopped":             "Stopped",
		"WontStart":           "Will not start",
		"Hung":                "Not responding",
		"Crashed":             "Crashed",
		"Slow":                "Slow",
		"QueueStuck":          "Queue is stuck",
		"StorageFull":         "Storage is full",
		"NoContact":           "No contact",
		"BackupFailed":        "Backup failed",
		"CertificateExpiring": "Certificate expires soon",
		"MissingUpdates":      "Updates are missing",
	}

	itGuideReasons = map[string]string{
		"NewSources":        "UPMate wrote a new version from the sources",
		"AutomationChanged": "the connected automatic process changed",
	}

	itGuideSystems = map[string]string{"windows": "Windows", "linux": "Linux", "macos": "macOS"}
)

// itGuideWord explains a key. A key this version does not know is shown as sent.
func itGuideWord(words map[string]string, key string) string {
	if word, known := words[key]; known {
		return word
	}
	if key == "" {
		return "not known"
	}
	return security.SafeText(key)
}

// itGuideIncidentName uses the wording from the log only when the server has no fixed name for the incident.
func itGuideIncidentName(kind, label string) string {
	if _, known := itGuideKinds[kind]; !known && label != "" {
		return security.SafeText(label)
	}
	return itGuideWord(itGuideKinds, kind)
}

func itGuideTime(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if at, err := time.Parse(layout, value); err == nil {
			return at.UTC().Format("2006-01-02 15:04")
		}
	}
	return security.SafeText(value)
}

func renderITGuideServices(w io.Writer, data json.RawMessage) error {
	var list struct {
		HasMore  bool `json:"hasMore"`
		Services []struct {
			GUID      string `json:"serviceGuid"`
			Name      string `json:"name"`
			Incidents int    `json:"incidents"`
			Missing   int    `json:"missing"`
			Waiting   int    `json:"waiting"`
			Approved  int    `json:"approved"`
			LastSeen  string `json:"lastSeenAtUtc"`
		} `json:"services"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("reading the IT services: %w", err)
	}
	if list.Services == nil {
		return errors.New("unexpected response from UteamUP: the list of services is missing")
	}
	if len(list.Services) == 0 {
		fmt.Fprintln(w, "No incidents were found in the alerts of the last 180 days, and no articles are written.")
		return nil
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "SERVICE\tINCIDENTS\tMISSING\tWAITING\tAPPROVED\tLAST SEEN (UTC)\tGUID")
	for _, service := range list.Services {
		fmt.Fprintf(table, "%s\t%d\t%d\t%d\t%d\t%s\t%s\n", security.SafeText(service.Name), service.Incidents, service.Missing,
			service.Waiting, service.Approved, itGuideTime(service.LastSeen), security.SafeText(service.GUID))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	printITGuideMore(w, list.HasMore)
	return nil
}

func renderITGuideService(w io.Writer, data json.RawMessage) error {
	var page struct {
		Name      string `json:"name"`
		HasMore   bool   `json:"hasMore"`
		Incidents []struct {
			GUID       string `json:"incidentGuid"`
			Kind       string `json:"kind"`
			Label      string `json:"label"`
			Status     string `json:"status"`
			Alerts     int    `json:"alerts"`
			Workorders int    `json:"workorders"`
			Automatic  bool   `json:"automatic"`
			LastSeen   string `json:"lastSeenAtUtc"`
		} `json:"incidents"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		return fmt.Errorf("reading the IT service: %w", err)
	}
	if page.Incidents == nil {
		return errors.New("unexpected response from UteamUP: the list of incidents is missing")
	}
	fmt.Fprintf(w, "%s\n\n", security.SafeText(page.Name))
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "INCIDENT\tARTICLE\tALERTS\tWORK ORDERS\tAUTOMATIC FIX\tLAST SEEN (UTC)\tGUID")
	for _, incident := range page.Incidents {
		automatic := "no"
		if incident.Automatic {
			automatic = "yes"
		}
		fmt.Fprintf(table, "%s\t%s\t%d\t%d\t%s\t%s\t%s\n", itGuideIncidentName(incident.Kind, incident.Label),
			itGuideWord(itGuideStatuses, incident.Status), incident.Alerts, incident.Workorders, automatic,
			itGuideTime(incident.LastSeen), security.SafeText(incident.GUID))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	printITGuideMore(w, page.HasMore)
	return nil
}

func printITGuideMore(w io.Writer, more bool) {
	if more {
		fmt.Fprintln(w, "\nThere are more alerts than one answer can read, so older incidents may be missing and the counts may be too low.")
	}
}

func readITGuideDetail(w io.Writer, data json.RawMessage) (itGuideDetail, error) {
	var detail itGuideDetail
	if err := json.Unmarshal(data, &detail); err != nil {
		return detail, fmt.Errorf("reading the incident: %w", err)
	}
	if detail.Status == "" || detail.IncidentGUID == "" {
		return detail, errors.New("unexpected response from UteamUP: the incident or its status is missing")
	}
	fmt.Fprintf(w, "%s: %s\n", security.SafeText(detail.ServiceName), itGuideIncidentName(detail.Kind, detail.Label))
	fmt.Fprintf(w, "Article: %s\n", itGuideWord(itGuideStatuses, detail.Status))
	return detail, nil
}

func renderITGuideIncident(w io.Writer, data json.RawMessage) error {
	detail, err := readITGuideDetail(w, data)
	if err != nil {
		return err
	}
	detail.printArticleName(w)
	if detail.EditedByPerson || detail.ArticleGUID != "" && detail.Guide == nil {
		printITGuideHTML(w, "Article text", detail.HTML)
	}
	if guide := detail.Guide; guide != nil {
		if detail.EditedByPerson {
			fmt.Fprintln(w, "\nA person edited the article. Below is what UPMate last wrote, which may differ from the text above.")
		}
		if len(guide.Symptoms) > 0 {
			fmt.Fprintln(w, "\nSymptoms:")
			for _, symptom := range guide.Symptoms {
				fmt.Fprintf(w, "  - %s\n", security.SafeText(symptom))
			}
		}
		heading := "By hand"
		if guide.Minutes != nil {
			heading += fmt.Sprintf(" (about %d minutes)", *guide.Minutes)
		}
		fmt.Fprintf(w, "\n%s:\n", heading)
		for index, step := range guide.Steps {
			fmt.Fprintf(w, "  %d. %s\n", index+1, step)
		}
	}
	if way := detail.Automatic; way != nil {
		state := "off"
		if way.Enabled {
			state = "on"
		}
		fmt.Fprintf(w, "\nAutomatically: the process \"%s\" is connected and %s. It succeeded in %d of %d runs.\n",
			security.SafeText(way.Name), state, way.Succeeded, way.Runs)
	} else {
		fmt.Fprintln(w, "\nAutomatically: no process is connected, or you may not see it.")
	}
	if detail.Guide != nil && detail.Guide.WithUpmate != "" {
		fmt.Fprintf(w, "\nWith UPMate: %s\n", security.SafeText(detail.Guide.WithUpmate))
	}
	if len(detail.Sources) > 0 {
		fmt.Fprintln(w, "\nSources:")
		for _, source := range detail.Sources {
			line := fmt.Sprintf("%s (%s): %s", security.SafeText(source.Reference), security.SafeText(source.Kind), security.SafeText(source.Label))
			if source.AtUTC != "" {
				line += ", " + itGuideTime(source.AtUTC) + " UTC"
			}
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
	if len(detail.SeenOn) > 0 {
		fmt.Fprintf(w, "\nSeen on: %s\n", security.SafeText(strings.Join(detail.SeenOn, ", ")))
	}
	if detail.Status == "ChangeSuggested" {
		detail.printCommand(w, "See the suggested change", "review", "")
	}
	if detail.Offer != nil {
		detail.printCommand(w, "See what a draft from UPMate costs", "draft", "")
	}
	return nil
}

func (detail itGuideDetail) printArticleName(w io.Writer) {
	if detail.ArticleGUID == "" {
		return
	}
	revision := ""
	if detail.ArticleRevision != nil {
		revision = fmt.Sprintf(", revision %d", *detail.ArticleRevision)
	}
	fmt.Fprintf(w, "Title: %s (%s%s)\n", security.SafeText(detail.Title), security.SafeText(detail.ArticleGUID), revision)
}

// String marks every step the server has not called tested, also when it said nothing.
func (step itGuideStep) String() string {
	var notes []string
	if step.OS != "" && step.OS != "any" {
		notes = append(notes, itGuideWord(itGuideSystems, step.OS))
	}
	if step.Tested {
		notes = append(notes, "Tested")
	} else {
		notes = append(notes, "Not tested")
	}
	if len(step.Sources) > 0 {
		notes = append(notes, security.SafeText(strings.Join(step.Sources, ", ")))
	}
	return security.SafeText(step.Text) + " [" + strings.Join(notes, "; ") + "]"
}

// printCommand prints the next command only from valid GUIDs, so nothing from a log can end up in it.
func (detail itGuideDetail) printCommand(w io.Writer, purpose, name, flags string) {
	if uuidValuePattern.MatchString(detail.IncidentGUID) {
		fmt.Fprintf(w, "\n%s:\n  %s\n", purpose, strings.TrimSpace("ut it knowledge "+name+" "+detail.IncidentGUID+" "+flags))
	}
}

func renderITGuideOffer(w io.Writer, data json.RawMessage, space string) error {
	detail, err := readITGuideDetail(w, data)
	if err != nil {
		return err
	}
	offer := detail.Offer
	if offer == nil {
		fmt.Fprintln(w, "\nUPMate cannot draft here. There is nothing for it to read, the article is archived, or you may not write it.")
		return nil
	}
	if offer.MaximumCredits == nil || !uuidValuePattern.MatchString(offer.DraftVersion) {
		return errors.New("unexpected response from UteamUP: the price or the draft version is missing")
	}
	fmt.Fprintf(w, "\nUPMate would read: alerts %d, work orders %d, manuals %d\n", offer.Alerts, offer.Workorders, offer.Manuals)
	fmt.Fprintf(w, "Highest price: %d AI credits\n", *offer.MaximumCredits)
	fmt.Fprintf(w, "Draft version: %s\n", offer.DraftVersion)
	fmt.Fprintln(w, "\nNothing has been drafted or charged. UPMate never publishes.")
	if detail.ArticleGUID != "" {
		fmt.Fprintln(w, "If a person edited or approved the article, it stays as it is and UPMate only suggests a change.")
	}
	flags := fmt.Sprintf("--draft-version %s --max-credits %d", offer.DraftVersion, *offer.MaximumCredits)
	if space != "" {
		flags += " --space-guid " + space
	}
	detail.printCommand(w, "To agree to the price and start", "draft", flags+" --confirm")
	return nil
}

type itGuideDraftResult struct {
	Outcome         string `json:"outcome"`
	CreditsCharged  int    `json:"creditsCharged"`
	RefundUncertain bool   `json:"refundUncertain"`
	ArticleGUID     string `json:"articleGuid"`
}

func renderITGuideDraft(w io.Writer, data json.RawMessage) error {
	var result itGuideDraftResult
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("reading the draft result: %w", err)
	}
	switch result.Outcome {
	case "Drafted":
		fmt.Fprintln(w, "UPMate wrote a draft. It is not published.")
	case "Updated":
		fmt.Fprintln(w, "UPMate updated the draft. It is not published.")
	case "ChangeSuggested":
		fmt.Fprintln(w, "UPMate suggested a change. The article is as it was.")
	case "NotEnoughCredits", "Failed":
		// checkITGuideDraft tells why.
	default:
		fmt.Fprintf(w, "Outcome: %s\n", itGuideWord(nil, result.Outcome))
	}
	fmt.Fprintf(w, "Charged: %d AI credits\n", result.CreditsCharged)
	if result.ArticleGUID != "" {
		fmt.Fprintf(w, "Article GUID: %s\n", security.SafeText(result.ArticleGUID))
	}
	if result.written() {
		fmt.Fprintln(w, "Read it with \"ut it knowledge review\" before you decide.")
	}
	return nil
}

func (result itGuideDraftResult) written() bool {
	return result.Outcome == "Drafted" || result.Outcome == "Updated" || result.Outcome == "ChangeSuggested"
}

// checkITGuideDraft makes the command fail when no draft was written, because the server answers 200 for that too.
func checkITGuideDraft(data json.RawMessage) error {
	var result itGuideDraftResult
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("reading the draft result: %w", err)
	}
	switch {
	case result.written():
		return nil
	case result.Outcome == "NotEnoughCredits":
		return errors.New("there are not enough AI credits, so nothing was drafted or charged")
	case result.Outcome == "Failed" && result.RefundUncertain:
		return errors.New("UPMate could not write the draft, and it is not confirmed that the credits were refunded; check your AI credits")
	case result.Outcome == "Failed" && result.CreditsCharged == 0:
		return errors.New("UPMate could not write the draft; nothing was charged")
	case result.Outcome == "Failed":
		return fmt.Errorf("UPMate could not write the draft, and %d AI credits were not refunded", result.CreditsCharged)
	}
	return fmt.Errorf("it is not known whether a draft was written: the server answered %q", result.Outcome)
}

func renderITGuideReview(w io.Writer, data json.RawMessage) error {
	detail, err := readITGuideDetail(w, data)
	if err != nil {
		return err
	}
	if detail.ArticleGUID == "" {
		switch detail.Status {
		case "Missing":
			fmt.Fprintln(w, "\nNo article is written about this incident yet, so there is nothing to review.")
			if detail.Offer != nil {
				detail.printCommand(w, "See what a draft from UPMate costs", "draft", "")
			}
		default:
			fmt.Fprintln(w, "\nYou may not open this article, so you cannot review it.")
		}
		return nil
	}
	detail.printArticleName(w)
	if detail.EditedByPerson {
		fmt.Fprintln(w, "A person edited this text after UPMate wrote it.")
	}
	printITGuideHTML(w, "Article text", detail.HTML)
	printITGuideUntested(w, detail.Guide, detail.EditedByPerson)
	if change := detail.Proposal; change != nil {
		fmt.Fprintf(w, "\nSuggested change: %s\n", itGuideWord(itGuideReasons, change.Reason))
		fmt.Fprintf(w, "New title: %s\n", security.SafeText(change.Title))
		printITGuideHTML(w, "New text", change.HTML)
		printITGuideUntested(w, change.Guide, false)
	} else if detail.Status == "ChangeSuggested" {
		fmt.Fprintln(w, "\nA change is suggested, but you may not see it.")
	}
	fmt.Fprintln(w, "\nCheck that no names of people or other private details are left. Use -o json for the exact HTML.")
	if !uuidValuePattern.MatchString(detail.ReviewVersion) {
		fmt.Fprintln(w, "\nThe server gave no review version, so you cannot decide on this article.")
		return nil
	}
	fmt.Fprintf(w, "Review version: %s\n", detail.ReviewVersion)
	flags := "--review-version " + detail.ReviewVersion + " --confirm"
	if detail.Proposal != nil {
		detail.printCommand(w, "To put the change into the article", "accept-change", flags)
		detail.printCommand(w, "To drop the change", "dismiss-change", flags)
	}
	if detail.Status == "Draft" || detail.Status == "InReview" {
		detail.printCommand(w, "To approve and publish the article", "publish", flags)
	}
	return nil
}

// printITGuideUntested repeats the steps nobody has confirmed, because the article text marks them in its own language.
func printITGuideUntested(w io.Writer, guide *itGuideText, edited bool) {
	if guide == nil {
		return
	}
	var untested []itGuideStep
	for _, step := range guide.Steps {
		if !step.Tested {
			untested = append(untested, step)
		}
	}
	if len(untested) == 0 {
		return
	}
	note := ""
	if edited {
		note = " in UPMate's last version"
	}
	fmt.Fprintf(w, "\nNot tested%s, %d of %d steps:\n", note, len(untested), len(guide.Steps))
	for _, step := range untested {
		fmt.Fprintf(w, "  - %s\n", step)
	}
}

func renderITGuideDecision(done string) func(io.Writer, json.RawMessage) error {
	return func(w io.Writer, data json.RawMessage) error {
		fmt.Fprintln(w, done)
		detail, err := readITGuideDetail(w, data)
		if err != nil {
			return err
		}
		detail.printArticleName(w)
		if detail.Status == "Draft" || detail.Status == "InReview" {
			fmt.Fprintln(w, "It is not published. Review it again before you publish, because the review version has changed.")
		}
		return nil
	}
}

var (
	itGuideTag  = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)((?:"[^"]*"|'[^']*'|[^'">])*)>`)
	itGuideLink = regexp.MustCompile(`(?i)(?:^|\s)(?:href|src)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"']+))`)
	itGuideGap  = regexp.MustCompile(`[ \t\r\n]+`)
)

// itGuidePlain turns article HTML into lines. Only formatting is dropped: all text is kept, also hidden
// text, and link and media addresses are written out, so a reader sees what they approve.
func itGuidePlain(source string) []string {
	var text strings.Builder
	var lists []int // The next number of each open list; -1 is a list without numbers.
	var links []string
	preformatted := 0
	write := func(value string) {
		if preformatted == 0 {
			value = itGuideGap.ReplaceAllString(value, " ")
		}
		text.WriteString(html.UnescapeString(value))
	}
	address := func(attributes string) string {
		if found := itGuideLink.FindStringSubmatch(attributes); found != nil {
			value := html.UnescapeString(found[1] + found[2] + found[3])
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "data:") {
				return "stored in the text" // The whole file would fill the terminal.
			}
			return value
		}
		return ""
	}
	at := 0
	for _, tag := range itGuideTag.FindAllStringSubmatchIndex(source, -1) {
		write(source[at:tag[0]])
		at = tag[1]
		closing := tag[2] != tag[3]
		attributes := source[tag[6]:tag[7]]
		switch name := strings.ToLower(source[tag[4]:tag[5]]); name {
		case "ol", "ul":
			if closing {
				if len(lists) > 0 {
					lists = lists[:len(lists)-1]
				}
			} else if name == "ol" {
				lists = append(lists, 1)
			} else {
				lists = append(lists, -1)
			}
			text.WriteString("\n")
		case "li":
			if closing {
				break
			}
			mark := "- "
			if last := len(lists) - 1; last >= 0 && lists[last] > 0 {
				mark = fmt.Sprintf("%d. ", lists[last])
				lists[last]++
			}
			text.WriteString("\n" + strings.Repeat("  ", max(len(lists)-1, 0)) + mark)
		case "a":
			if !closing {
				links = append(links, address(attributes))
			} else if last := len(links) - 1; last >= 0 {
				if links[last] != "" {
					text.WriteString(" (" + links[last] + ")")
				}
				links = links[:last]
			}
		case "img", "iframe", "video", "audio", "source", "embed", "object":
			if !closing {
				text.WriteString(strings.TrimSpace("["+name+" "+address(attributes)) + "]")
			}
		case "pre":
			if closing {
				preformatted = max(preformatted-1, 0)
			} else {
				preformatted++
			}
			text.WriteString("\n")
		case "td", "th":
			if closing {
				text.WriteString(" | ")
			}
		case "h1", "h2", "h3", "h4", "h5", "h6":
			text.WriteString("\n")
			if !closing {
				text.WriteString("\n")
			}
		case "p", "div", "br", "tr", "table", "blockquote", "hr", "section", "details", "summary":
			text.WriteString("\n")
		}
	}
	write(source[at:])

	var lines []string
	for _, line := range strings.Split(text.String(), "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line == "" && (len(lines) == 0 || lines[len(lines)-1] == "") {
			continue
		}
		lines = append(lines, security.SafeText(line))
	}
	if last := len(lines) - 1; last >= 0 && lines[last] == "" {
		lines = lines[:last]
	}
	return lines
}

func printITGuideHTML(w io.Writer, heading, source string) {
	fmt.Fprintf(w, "\n%s:\n", heading)
	lines := itGuidePlain(source)
	if len(lines) == 0 {
		fmt.Fprintln(w, "  (empty)")
	}
	for _, line := range lines {
		fmt.Fprintln(w, strings.TrimRight("  "+line, " "))
	}
}
