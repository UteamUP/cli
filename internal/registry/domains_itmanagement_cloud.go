package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	itCloudListTool    = "UteamupITManagementCloudList"
	itCloudShowTool    = "UteamupITManagementCloudShow"
	itCloudOutagesTool = "UteamupITManagementCloudOutages"

	itCloudPageSize = 200
	// The server reads at most this many services into one answer, and puts at most
	// itCloudAnswerLimit of them in each outages list.
	itCloudServiceLimit = 5000
	itCloudAnswerLimit  = 200
)

var itCloudStatusKeys = []string{
	"healthy", "failing", "down", "providerOutage", "maintenance", "off", "offStillBilled", "reclaimed",
	"sleeping", "startsItself", "changing", "recovering", "noAccess", "removed", "unknown",
}

// These mirror ITCloudController, which only reads stored data and never calls the cloud.
func itCloudListAction() Action {
	return Action{
		Group:       "cloud",
		Name:        "list",
		Description: "List cloud services with one plain status each, those that need attention first; not known never means OK",
		ToolName:    itCloudListTool,
		HTTPMethod:  "GET",
		RESTPath:    "cloud",
		Flags: []FlagDef{
			{Name: "provider", Description: "azure, aws or google (only Azure is read so far)", Type: "string", AllowedValues: []string{"azure", "aws", "google"}},
			{Name: "status", Description: "Only this status: " + strings.Join(itCloudStatusKeys, ", "), Type: "string", AllowedValues: itCloudStatusKeys},
			{Name: "attention", BodyName: "attentionOnly", Description: "Only services that need attention", Type: "bool"},
			{Name: "include-removed", BodyName: "includeRemoved", Description: "Also list services the cloud no longer has", Type: "bool"},
			{Name: "search", Description: "Part of the service name", Type: "string"},
			{Name: "page", Description: "Page number", Type: "int", Default: 1},
			{Name: "page-size", BodyName: "pageSize", Description: "Services per page (1-200)", Type: "int", Default: 50},
		},
		RejectExtraArgs: true,
		renderTable:     renderITCloudList,
		explainError:    explainITCloudError,
	}
}

func itCloudShowAction() Action {
	return Action{
		Group:       "cloud",
		Name:        "show",
		Description: "Show one cloud service by GUID or exact name, and the declared outage behind its status",
		ToolName:    itCloudShowTool,
		HTTPMethod:  "GET",
		RESTPath:    "cloud/{serviceGuid}",
		Args: []ArgDef{
			{Name: "guid-or-name", BodyName: "serviceGuid", Description: "Service GUID, or its exact name; a name that several services have is refused", Type: "string", Required: true},
		},
		RejectExtraArgs: true,
		renderTable:     renderITCloudService,
		explainError:    explainITCloudShowError,
	}
}

func itCloudOutagesAction() Action {
	return Action{
		Group:           "cloud",
		Name:            "outages",
		Description:     "Answer whether a fault is at the cloud provider or on your side, and how many services are not known",
		ToolName:        itCloudOutagesTool,
		HTTPMethod:      "GET",
		RESTPath:        "cloud/outages",
		RejectExtraArgs: true,
		renderTable:     renderITCloudOutages,
		explainError:    explainITCloudError,
	}
}

// explainITCloudError says what a 404 means here. Without it the answer reads as "no cloud services".
func explainITCloudError(err error) error {
	if !isITCloudNotFound(err) {
		return err
	}
	return fmt.Errorf("cloud status is a preview that is not turned on here, or this server version does not have it yet; this does not mean that you have no cloud services: %w", err)
}

// explainITCloudShowError covers the one route where the server also answers 404 for an unknown GUID.
func explainITCloudShowError(err error) error {
	if !isITCloudNotFound(err) {
		return err
	}
	return fmt.Errorf("either no cloud service has this GUID or cloud status is not turned on here; \"ut it cloud list\" shows which: %w", err)
}

func isITCloudNotFound(err error) bool {
	var apiErr *clierrors.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// prepareITCloud checks paging and turns a service name into its GUID, because the REST route takes only a GUID.
func prepareITCloud(ctx context.Context, action Action, args map[string]any, api *client.APIClient) error {
	switch action.ToolName {
	case itCloudListTool:
		if page, ok := args["page"].(int); ok && page < 1 {
			return errors.New("invalid --page: must be 1 or greater")
		}
		if size, ok := args["pageSize"].(int); ok && (size < 1 || size > itCloudPageSize) {
			return fmt.Errorf("invalid --page-size: must be between 1 and %d", itCloudPageSize)
		}
	case itCloudShowTool:
		wanted := strings.TrimSpace(fmt.Sprint(args["serviceGuid"]))
		if wanted == "" {
			return errors.New("give the service's GUID or exact name")
		}
		if !uuidValuePattern.MatchString(wanted) {
			guid, err := findITCloudService(ctx, api, wanted)
			if err != nil {
				return err
			}
			wanted = guid
		}
		args["serviceGuid"] = wanted
	}
	return nil
}

// findITCloudService returns the GUID of the only service with this name. It reads every page of the search,
// so a second service with the same name is never missed, and refuses when it cannot be sure.
func findITCloudService(ctx context.Context, api *client.APIClient, name string) (string, error) {
	var matches []itCloudService
	seen := map[string]bool{}
	truncated := false
	for page := 1; page <= itCloudServiceLimit/itCloudPageSize; page++ {
		response, err := api.CallREST(ctx, http.MethodGet, "/api/itmanagement/cloud",
			map[string]any{"search": name, "page": page, "pageSize": itCloudPageSize}, nil, "list")
		if err != nil {
			return "", explainITCloudError(err)
		}
		list, err := readITCloudList(response)
		if err != nil {
			return "", err
		}
		truncated = truncated || list.Truncated
		for _, service := range list.Services {
			if strings.EqualFold(strings.TrimSpace(service.Name), name) && !seen[service.GUID] {
				seen[service.GUID] = true
				matches = append(matches, service)
			}
		}
		if len(list.Services) == 0 || page*itCloudPageSize >= list.TotalItems {
			break
		}
	}

	if len(matches) > 1 {
		var lines strings.Builder
		for _, match := range matches {
			fmt.Fprintf(&lines, "\n  %s  %s", security.SafeText(match.GUID), itCloudPlace(match))
		}
		return "", fmt.Errorf("%d services are named %q; run the command again with the right GUID:%s", len(matches), name, lines.String())
	}
	if truncated {
		hint := ""
		if len(matches) == 1 {
			hint = "; one match is " + security.SafeText(matches[0].GUID)
		}
		return "", fmt.Errorf("there are more services than one answer can read, so %q may not be the only one with its name; use a GUID instead%s", name, hint)
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no cloud service that UteamUP has found is named %q; \"ut it cloud list --search\" finds part of a name, and a removed service is shown by its GUID", name)
	}
	// The GUID becomes part of the next route.
	if !uuidValuePattern.MatchString(matches[0].GUID) {
		return "", errors.New("unexpected cloud response from UteamUP: the service has no valid GUID")
	}
	return matches[0].GUID, nil
}

type itCloudService struct {
	GUID                   string `json:"serviceGuid"`
	Name                   string `json:"name"`
	Provider               string `json:"provider"`
	Kind                   string `json:"kind"`
	Location               string `json:"location"`
	ResourceGroup          string `json:"resourceGroup"`
	ConnectionName         string `json:"connectionName"`
	AssetGUID              string `json:"assetGuid"`
	Status                 string `json:"status"`
	Reason                 string `json:"reason"`
	RepairHeldReason       string `json:"repairHeldReason"`
	SinceUTC               string `json:"sinceUtc"`
	EstimatedEndUTC        string `json:"estimatedEndUtc"`
	StartsAtUTC            string `json:"startsAtUtc"`
	CheckedAtUTC           string `json:"checkedAtUtc"`
	Summary                string `json:"summary"`
	InstancesTotal         *int   `json:"instancesTotal"`
	InstancesRunning       *int   `json:"instancesRunning"`
	Requests               *int64 `json:"requests"`
	ServerErrors           *int64 `json:"serverErrors"`
	AutoShutdownTime       string `json:"autoShutdownTime"`
	AutoShutdownTimeZone   string `json:"autoShutdownTimeZone"`
	MaintenanceTitle       string `json:"maintenanceTitle"`
	MaintenanceStartsAtUTC string `json:"maintenanceStartsAtUtc"`
}

type itCloudConnection struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	ScopesTotal int    `json:"scopesTotal"`
	ScopesRead  int    `json:"scopesRead"`
}

type itCloudOutage struct {
	Provider     string `json:"provider"`
	TrackingID   string `json:"trackingId"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	Active       bool   `json:"active"`
	StartedAtUTC string `json:"startedAtUtc"`
	UpdatedAtUTC string `json:"updatedAtUtc"`
	EndedAtUTC   string `json:"endedAtUtc"`
	PortalURL    string `json:"portalUrl"`
	Impact       []struct {
		Service string   `json:"service"`
		Regions []string `json:"regions"`
	} `json:"impact"`
}

type itCloudList struct {
	Services   []itCloudService `json:"services"`
	TotalItems int              `json:"totalItems"`
	Page       int              `json:"page"`
	PageSize   int              `json:"pageSize"`
	Providers  []struct {
		Provider       string `json:"provider"`
		Total          int    `json:"total"`
		NeedsAttention int    `json:"needsAttention"`
	} `json:"providers"`
	Connections   []itCloudConnection `json:"connections"`
	ActiveOutages int                 `json:"activeOutages"`
	Truncated     bool                `json:"truncated"`
}

var (
	itCloudProviders = map[string]string{"azure": "Azure", "aws": "AWS", "google": "Google Cloud"}

	itCloudStatuses = map[string]string{
		"healthy":        "OK",
		"failing":        "failing",
		"down":           "down",
		"providerOutage": "outage at the cloud provider",
		"maintenance":    "maintenance by the cloud provider",
		"off":            "off",
		"offStillBilled": "off, still billed",
		"reclaimed":      "taken back by the cloud",
		"sleeping":       "sleeping",
		"startsItself":   "stopped, starts again by itself",
		"changing":       "changing",
		"recovering":     "recovering by itself",
		"noAccess":       "not known, no access",
		"removed":        "removed",
		"unknown":        "not known",
	}

	itCloudReasons = map[string]string{
		"notRead":        "never read",
		"late":           "the last reading is too old",
		"noHealthSignal": "the cloud gives no health signal",
		"platformFault":  "fault in the cloud platform",
		"declaredOutage": "part of a declared outage",
		"byUser":         "done by a person",
		"autoShutdown":   "turned off on a schedule",
		"scaledToZero":   "scaled to zero",
		"degraded":       "the cloud reports reduced health",
		"serverErrors":   "many server errors",
		"openAlert":      "has an open alert",
	}

	itCloudHeldReasons = map[string]string{
		"removed":        "the service no longer exists",
		"noAccess":       "its state is not known",
		"unknown":        "its state is not known",
		"reclaimed":      "the cloud took it back",
		"maintenance":    "the cloud provider is doing maintenance",
		"providerOutage": "the cloud provider has to fix it",
		"intentional":    "it is off on purpose",
		"changing":       "it is changing right now",
		"cloudRepairs":   "the cloud replaces its instances by itself",
	}

	itCloudConnectionStates = map[string]string{
		"accessMissing": "access is missing",
		"notOn":         "cloud status is not turned on for this connection",
		"notRead":       "not read yet",
		"error":         "the last read failed",
	}
)

// itCloudText explains a key. A key this version does not know is shown as sent, and a missing one is never good news.
func itCloudText(texts map[string]string, key string) string {
	if text, known := texts[key]; known {
		return text
	}
	if key == "" {
		return "not known"
	}
	return security.SafeText(key)
}

// itCloudTime also accepts a time without an offset, which the server writes for some stored UTC values.
func itCloudTime(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if at, err := time.Parse(layout, value); err == nil {
			return at.UTC().Format("2006-01-02 15:04")
		}
	}
	return security.SafeText(value)
}

func itCloudPlace(service itCloudService) string {
	var parts []string
	for _, part := range []string{service.Kind, service.ResourceGroup, service.Location, service.ConnectionName} {
		if part != "" {
			parts = append(parts, security.SafeText(part))
		}
	}
	return strings.Join(parts, ", ")
}

func itCloudCount(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

func readITCloudList(data json.RawMessage) (itCloudList, error) {
	var list itCloudList
	if err := json.Unmarshal(data, &list); err != nil {
		return list, fmt.Errorf("reading the cloud services: %w", err)
	}
	if list.Services == nil {
		return list, errors.New("unexpected cloud response from UteamUP: the list of services is missing")
	}
	return list, nil
}

func printITCloudServices(w io.Writer, heading string, services []itCloudService) error {
	if len(services) == 0 {
		return nil
	}
	if heading != "" {
		fmt.Fprintf(w, "\n%s\n", heading)
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "NAME\tKIND\tLOCATION\tSTATUS\tWHY\tSINCE (UTC)\tCHECKED (UTC)\tGUID")
	for _, service := range services {
		reason, checked := "", "never"
		if service.Reason != "" {
			reason = itCloudText(itCloudReasons, service.Reason)
		}
		if service.CheckedAtUTC != "" {
			checked = itCloudTime(service.CheckedAtUTC)
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", security.SafeText(service.Name), security.SafeText(service.Kind),
			security.SafeText(service.Location), itCloudText(itCloudStatuses, service.Status), reason,
			itCloudTime(service.SinceUTC), checked, security.SafeText(service.GUID))
	}
	return table.Flush()
}

// printITCloudGaps names every connection that is not fully read, also when nothing was found.
func printITCloudGaps(w io.Writer, connections []itCloudConnection) {
	if len(connections) == 0 {
		fmt.Fprintln(w, "\nNo cloud connection is set up, so nothing is read from the cloud.")
		return
	}
	heading := "\nNot fully read, so problems may be missing:\n"
	for _, connection := range connections {
		if connection.isRead() {
			continue
		}
		state := "only partly read"
		if connection.State != "ok" {
			state = itCloudText(itCloudConnectionStates, connection.State)
		}
		if connection.ScopesRead < connection.ScopesTotal {
			state += fmt.Sprintf(" (%d of %d subscriptions can be read)", connection.ScopesRead, connection.ScopesTotal)
		}
		fmt.Fprintf(w, "%s  %s: %s\n", heading, security.SafeText(connection.Name), state)
		heading = ""
	}
}

func (connection itCloudConnection) isRead() bool {
	return connection.State == "ok" && connection.ScopesRead >= connection.ScopesTotal
}

func renderITCloudList(w io.Writer, data json.RawMessage) error {
	list, err := readITCloudList(data)
	if err != nil {
		return err
	}
	for _, provider := range list.Providers {
		verb := "need"
		if provider.NeedsAttention == 1 {
			verb = "needs"
		}
		fmt.Fprintf(w, "%s: %s, %d %s attention\n", itCloudText(itCloudProviders, provider.Provider),
			itCloudCount(provider.Total, "service", "services"), provider.NeedsAttention, verb)
	}
	if list.ActiveOutages > 0 {
		fmt.Fprintf(w, "%s declared by the cloud provider. See \"ut it cloud outages\".\n", itCloudCount(list.ActiveOutages, "active outage", "active outages"))
	}
	switch {
	case len(list.Services) > 0:
		if len(list.Providers) > 0 || list.ActiveOutages > 0 {
			fmt.Fprintln(w)
		}
		if err := printITCloudServices(w, "", list.Services); err != nil {
			return err
		}
	case list.TotalItems > 0:
		fmt.Fprintf(w, "This page is empty. The list has %s.\n", itCloudCount(list.TotalItems, "service", "services"))
	case len(list.Providers) > 0:
		fmt.Fprintln(w, "No service matches these filters.")
	default:
		fmt.Fprintln(w, "No cloud services found in the data that could be read.")
	}
	if len(list.Services) > 0 && list.Page*list.PageSize < list.TotalItems {
		fmt.Fprintf(w, "\n%d services match. Next page: --page %d\n", list.TotalItems, list.Page+1)
	}
	if list.Truncated {
		fmt.Fprintln(w, "\nThere are more services than one answer can read, so the list and the counts are incomplete.")
	}
	printITCloudGaps(w, list.Connections)
	return nil
}

func renderITCloudService(w io.Writer, data json.RawMessage) error {
	var detail struct {
		Service *itCloudService `json:"service"`
		Outage  *itCloudOutage  `json:"outage"`
	}
	if err := json.Unmarshal(data, &detail); err != nil {
		return fmt.Errorf("reading the cloud service: %w", err)
	}
	if detail.Service == nil {
		return errors.New("unexpected cloud response from UteamUP: the service is missing")
	}
	service := *detail.Service
	status := itCloudText(itCloudStatuses, service.Status)
	if service.Reason != "" {
		status += " (" + itCloudText(itCloudReasons, service.Reason) + ")"
	}
	fmt.Fprintf(w, "%s: %s\n\n", security.SafeText(service.Name), status)

	at := func(value string) string {
		if value == "" {
			return ""
		}
		return itCloudTime(value) + " UTC"
	}
	checked := at(service.CheckedAtUTC)
	if checked == "" {
		checked = "never"
	}
	held, instances, errorsText, shutdown, maintenance := "", "", "", "", security.SafeText(service.MaintenanceTitle)
	if service.RepairHeldReason != "" {
		held = itCloudText(itCloudHeldReasons, service.RepairHeldReason)
	}
	if service.InstancesTotal != nil {
		running := "not known"
		if service.InstancesRunning != nil {
			running = fmt.Sprint(*service.InstancesRunning)
		}
		instances = fmt.Sprintf("%s of %d running", running, *service.InstancesTotal)
	}
	if service.ServerErrors != nil {
		errorsText = fmt.Sprint(*service.ServerErrors)
		if service.Requests != nil {
			errorsText += fmt.Sprintf(" of %d requests", *service.Requests)
		}
	}
	if service.AutoShutdownTime != "" {
		shutdown = security.SafeText(strings.TrimSpace(service.AutoShutdownTime + " " + service.AutoShutdownTimeZone))
	}
	if service.MaintenanceStartsAtUTC != "" {
		maintenance = strings.TrimSpace(maintenance + " from " + at(service.MaintenanceStartsAtUTC))
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, line := range [][2]string{
		{"Checked", checked},
		{"Since", at(service.SinceUTC)},
		{"Expected end", at(service.EstimatedEndUTC)},
		{"Starts again", at(service.StartsAtUTC)},
		{"Do not repair now", held},
		{"The cloud says", security.SafeText(service.Summary)},
		{"Instances", instances},
		{"Server errors", errorsText},
		{"Turns off daily at", shutdown},
		{"Maintenance", maintenance},
		{"Cloud", itCloudText(itCloudProviders, service.Provider)},
		{"Kind", security.SafeText(service.Kind)},
		{"Location", security.SafeText(service.Location)},
		{"Resource group", security.SafeText(service.ResourceGroup)},
		{"Connection", security.SafeText(service.ConnectionName)},
		{"Asset GUID", security.SafeText(service.AssetGUID)},
		{"Service GUID", security.SafeText(service.GUID)},
	} {
		if line[1] != "" {
			fmt.Fprintf(table, "%s\t%s\n", line[0], line[1])
		}
	}
	if err := table.Flush(); err != nil {
		return err
	}
	if detail.Outage != nil {
		fmt.Fprintln(w, "\nDeclared outage:")
		printITCloudOutage(w, *detail.Outage)
	}
	return nil
}

func printITCloudOutage(w io.Writer, outage itCloudOutage) {
	state := "ended"
	if outage.Active {
		state = "active"
	}
	fmt.Fprintf(w, "  %s, %s: %s\n", itCloudText(itCloudProviders, outage.Provider), state, security.SafeText(outage.Title))
	var times []string
	for _, moment := range [][2]string{{"started", outage.StartedAtUTC}, {"updated", outage.UpdatedAtUTC}, {"ended", outage.EndedAtUTC}} {
		if moment[1] != "" {
			times = append(times, moment[0]+" "+itCloudTime(moment[1])+" UTC")
		}
	}
	if len(times) > 0 {
		fmt.Fprintf(w, "    %s\n", strings.Join(times, ", "))
	}
	for _, impact := range outage.Impact {
		line := security.SafeText(impact.Service)
		if len(impact.Regions) > 0 {
			line += ": " + security.SafeText(strings.Join(impact.Regions, ", "))
		}
		fmt.Fprintf(w, "    %s\n", line)
	}
	for _, line := range []string{outage.Summary, outage.PortalURL} {
		if line != "" {
			fmt.Fprintf(w, "    %s\n", security.SafeText(line))
		}
	}
	if outage.TrackingID != "" {
		fmt.Fprintf(w, "    Tracking ID %s\n", security.SafeText(outage.TrackingID))
	}
}

type itCloudOutages struct {
	Outages    []itCloudOutage  `json:"outages"`
	AtProvider []itCloudService `json:"atProvider"`
	AtUs       []itCloudService `json:"atUs"`
	// Nil means that the server did not say, which is not the same as none.
	NotKnown    *int                `json:"notKnown"`
	Connections []itCloudConnection `json:"connections"`
}

// answer says whose fault it is in one sentence. It never clears anyone while part of the picture is missing.
func (response itCloudOutages) answer() string {
	outages, maintenance, active := 0, 0, 0
	provider := ""
	name := func(key string) {
		switch text := itCloudText(itCloudProviders, key); provider {
		case "", text:
			provider = text
		default:
			provider = "The cloud providers"
		}
	}
	for _, service := range response.AtProvider {
		if service.Status == "maintenance" {
			maintenance++
		} else {
			outages++
		}
		name(service.Provider)
	}
	for _, outage := range response.Outages {
		if outage.Active {
			active++
			if len(response.AtProvider) == 0 {
				name(outage.Provider)
			}
		}
	}

	var faults []string
	if outages > 0 {
		faults = append(faults, itCloudLimited(outages, len(response.AtProvider))+" hit by an outage")
	}
	if maintenance > 0 {
		faults = append(faults, itCloudLimited(maintenance, len(response.AtProvider))+" in maintenance")
	}
	atProvider := strings.Join(faults, " and ")
	atUs := itCloudLimited(len(response.AtUs), len(response.AtUs)) + " down or failing"

	complete := response.NotKnown != nil && *response.NotKnown == 0 && len(response.Connections) > 0
	for _, connection := range response.Connections {
		complete = complete && connection.isRead()
	}
	switch {
	case len(response.AtProvider) > 0 && len(response.AtUs) > 0:
		return fmt.Sprintf("Both. %s: %s. Your side: %s.", provider, atProvider, atUs)
	case len(response.AtProvider) > 0:
		return fmt.Sprintf("%s: %s. No fault is known on your side.", provider, atProvider)
	case len(response.AtUs) > 0 && active > 0:
		return fmt.Sprintf("Your side: %s. %s has %s, but none is known to affect your services.", atUs, provider, itCloudCount(active, "active outage", "active outages"))
	case len(response.AtUs) > 0:
		return fmt.Sprintf("Your side: %s. No fault is known at the cloud provider.", atUs)
	case active > 0:
		return fmt.Sprintf("%s has %s, but none of your services is known to be affected.", provider, itCloudCount(active, "active outage", "active outages"))
	case !complete:
		return "Cannot tell. No fault is known, but not everything could be read."
	default:
		return "No fault at the cloud provider or on your side."
	}
}

// itCloudLimited marks a count as a minimum when the server may have cut its list short.
func itCloudLimited(count, listed int) string {
	text := itCloudCount(count, "service", "services")
	if listed >= itCloudAnswerLimit {
		return "at least " + text
	}
	return text
}

func renderITCloudOutages(w io.Writer, data json.RawMessage) error {
	var response itCloudOutages
	if err := json.Unmarshal(data, &response); err != nil {
		return fmt.Errorf("reading the cloud outages: %w", err)
	}
	if response.AtProvider == nil || response.AtUs == nil {
		return errors.New("unexpected cloud response from UteamUP: the lists of affected services are missing")
	}
	fmt.Fprintln(w, response.answer())
	switch {
	case response.NotKnown == nil:
		fmt.Fprintln(w, "Not known: the server did not say how many services it could not judge.")
	case *response.NotKnown == 0:
		fmt.Fprintln(w, "Not known: 0 services.")
	default:
		fmt.Fprintf(w, "Not known: %s. They may be broken too. See \"ut it cloud list --status unknown\" and \"--status noAccess\".\n", itCloudCount(*response.NotKnown, "service", "services"))
	}
	if err := errors.Join(
		printITCloudServices(w, "At the cloud provider:", response.AtProvider),
		printITCloudServices(w, "On your side:", response.AtUs),
	); err != nil {
		return err
	}
	if len(response.Outages) > 0 {
		fmt.Fprintln(w, "\nDeclared outages (ended ones are shown for 7 days):")
		for _, outage := range response.Outages {
			printITCloudOutage(w, outage)
		}
	}
	printITCloudGaps(w, response.Connections)
	return nil
}
