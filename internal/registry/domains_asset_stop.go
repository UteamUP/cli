package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"text/tabwriter"
	"time"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	assetStopWorkTool     = "UteamupAssetStopWork"
	assetStopAddTool      = "UteamupAssetStopAddWork"
	assetStopOverviewTool = "UteamupAssetStopOverview"
	workorderOptionsTool  = "UteamupWorkorderOptions"

	longestStopMinutes = 525_600
	unknownValue       = "unknown"
)

// assetStopActions cover an operational stop. The price per stopped hour has no command:
// only a signed-in person may record it, in UteamUP.
func assetStopActions() []Action {
	machine := []ArgDef{{Name: "assetGuid", Description: "Public GUID of the stopped machine", Required: true, Type: "non-empty-uuid"}}
	return []Action{
		{
			Name:        "stop-work",
			Description: "Show work that can be done while a machine is stopped, what blocks the rest and what the stop costs",
			ToolName:    assetStopWorkTool, HTTPMethod: "GET", RESTBasePath: "/api/workorder", RESTPath: "stop-work/{assetGuid}",
			RejectExtraArgs: true, Args: machine, renderTable: renderStopWork,
			Flags: []FlagDef{{Name: "minutes", QueryName: "minutes", Type: "int", Description: "Minutes available, 0 to 525600; omit to use the recorded expected end"}},
		},
		{
			Name:        "stop-add",
			Description: "Add chosen work orders to the current stop; refused when that makes the stop longer, which only a person can accept in UteamUP",
			ToolName:    assetStopAddTool, HTTPMethod: "POST", RESTBasePath: "/api/workorder", RESTPath: "stop-work/{assetGuid}/workorders",
			RejectExtraArgs: true, Args: machine, renderTable: renderStopWork, explainError: explainStopAddError,
			Flags: []FlagDef{{Name: "workorder", BodyName: "workorderGuids", Type: "stringSlice", Required: true, MaxItems: 25, Description: "Work order GUID; repeat or separate with commas, 1 to 25"}},
		},
		{
			Name:        "stop-overview",
			Description: "Show finished stops in a period, their time, cost per currency and stops saved; the last 12 months by default",
			ToolName:    assetStopOverviewTool, HTTPMethod: "GET", RESTBasePath: "/api/workorder", RESTPath: "stops/overview",
			RejectExtraArgs: true, renderTable: renderStopOverview,
			Flags: []FlagDef{
				{Name: "from", QueryName: "fromUtc", Type: "string", Description: "Inclusive start: YYYY-MM-DD (00:00 UTC) or a time with an offset"},
				{Name: "to", QueryName: "toUtc", Type: "string", Description: "Exclusive end: YYYY-MM-DD (00:00 UTC) or a time with an offset"},
			},
		},
	}
}

func workorderOptions() Action {
	action := Action{
		Name:        "options",
		Description: "Compare ways to finish a job while its machine is stopped; enter hours and prices you know, saves nothing",
		ToolName:    workorderOptionsTool, HTTPMethod: "GET", RESTPath: "{workorderGuid}/options",
		RejectExtraArgs: true, renderTable: renderStopOptions,
		Args: []ArgDef{{Name: "workorderGuid", Description: "Work order public GUID", Required: true, Type: "non-empty-uuid"}},
	}
	for _, route := range []struct{ flag, label string }{
		{"own-stock", "parts from own stock"}, {"other-site", "parts from another site"}, {"substitute", "a substitute part"},
		{"express", "express shipping"}, {"temporary", "a temporary repair"},
	} {
		action.Flags = append(action.Flags,
			FlagDef{Name: route.flag + "-hours", QueryName: toCamelCase(route.flag + "-hours"), Type: "decimal", Description: "Hours until the machine runs with " + route.label + ", 0 to 8760"},
			FlagDef{Name: route.flag + "-price", QueryName: toCamelCase(route.flag + "-price"), Type: "decimal", Description: "Price of " + route.label + ", in the currency of the stop price"})
	}
	return action
}

// prepareAssetStop rejects input the API would refuse and turns dates into explicit UTC.
func prepareAssetStop(action Action, args, query map[string]any) error {
	switch action.ToolName {
	case assetStopWorkTool:
		if minutes, ok := query["minutes"].(int); ok && (minutes < 0 || minutes > longestStopMinutes) {
			return fmt.Errorf("invalid --minutes: must be from 0 to %d", longestStopMinutes)
		}
	case assetStopAddTool:
		values, _ := args["workorderGuids"].([]string)
		if len(values) == 0 {
			return fmt.Errorf("--workorder needs at least one GUID")
		}
		seen := map[string]bool{}
		guids := make([]string, 0, len(values))
		for _, value := range values {
			guid := strings.ToLower(strings.TrimSpace(value))
			if !uuidValuePattern.MatchString(guid) || guid == emptyUUIDValue {
				return fmt.Errorf("invalid --workorder: must be a non-empty GUID")
			}
			if seen[guid] {
				return fmt.Errorf("--workorder contains %s more than once", guid)
			}
			seen[guid] = true
			guids = append(guids, guid)
		}
		args["workorderGuids"] = guids
	case assetStopOverviewTool:
		times := map[string]time.Time{}
		for name, flag := range map[string]string{"fromUtc": "from", "toUtc": "to"} {
			value, ok := query[name].(string)
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				parsed, err = time.Parse(time.DateOnly, value)
			}
			if err != nil {
				return fmt.Errorf("invalid --%s: use YYYY-MM-DD or a time such as 2026-01-31T08:00:00Z", flag)
			}
			times[name] = parsed
			query[name] = parsed.UTC().Format(time.RFC3339Nano)
		}
		if len(times) == 2 && !times["fromUtc"].Before(times["toUtc"]) {
			return fmt.Errorf("--from must be before --to")
		}
	case workorderOptionsTool:
		for _, flag := range action.Flags {
			value, ok := query[flag.QueryName].(json.Number)
			if !ok {
				continue
			}
			limit := int64(1_000_000_000)
			if strings.HasSuffix(flag.Name, "-hours") {
				limit = 8760
			}
			number, ok := new(big.Rat).SetString(value.String())
			if !ok || number.Sign() < 0 || number.Cmp(new(big.Rat).SetInt64(limit)) > 0 {
				return fmt.Errorf("invalid --%s: must be from 0 to %d", flag.Name, limit)
			}
		}
	}
	return nil
}

// explainStopAddError says what a refusal means. The CLI never accepts a longer stop.
func explainStopAddError(err error) error {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		return err
	}
	var refusal struct {
		Code    string `json:"code"`
		Minutes *int   `json:"minutes"`
	}
	if json.Unmarshal([]byte(apiErr.Body), &refusal) != nil {
		return err
	}
	var reason string
	switch refusal.Code {
	case "stopLonger":
		longer := "longer"
		if refusal.Minutes != nil {
			longer = fmt.Sprintf("%d minutes longer", *refusal.Minutes)
		}
		reason = "this makes the stop " + longer + ". A person must accept a longer stop in UteamUP"
	case "notStopped":
		reason = "the machine is not recorded as stopped"
	case "notReady":
		reason = "a chosen work order is not ready for this stop. Read asset stop-work first"
	case "changed":
		reason = "the stop or a work order changed. Read asset stop-work again"
	default:
		return err
	}
	return fmt.Errorf("nothing was added: %s: %w", reason, err)
}

type stopWorkView struct {
	AssetName        string       `json:"assetName"`
	IsStopped        *bool        `json:"isStopped"`
	StartedAtUtc     *string      `json:"startedAtUtc"`
	ExpectedEndAtUtc *string      `json:"expectedEndAtUtc"`
	RemainingMinutes *json.Number `json:"remainingMinutes"`
	PlannedMinutes   *json.Number `json:"plannedMinutes"`
	OverrunMinutes   *json.Number `json:"overrunMinutes"`
	WithoutEstimate  *json.Number `json:"withoutEstimate"`
	NotChecked       *json.Number `json:"notChecked"`
	Machines         []struct {
		AssetGUID         string       `json:"assetGuid"`
		Name              string       `json:"name"`
		DelayMinutes      *json.Number `json:"delayMinutes"`
		RecordedAsStopped *bool        `json:"recordedAsStopped"`
	} `json:"machines"`
	Jobs []struct {
		WorkorderGUID    string       `json:"workorderGuid"`
		Name             string       `json:"name"`
		Ticket           *string      `json:"ticket"`
		EstimatedMinutes *json.Number `json:"estimatedMinutes"`
		State            string       `json:"state"`
		InStop           *bool        `json:"inStop"`
		Fits             *bool        `json:"fits"`
		Reasons          []string     `json:"reasons"`
	} `json:"jobs"`
	Blocked []struct {
		Reason string       `json:"reason"`
		Count  *json.Number `json:"count"`
	} `json:"blocked"`
	Cost *struct {
		PerHour  *json.Number `json:"perHour"`
		Currency *string      `json:"currency"`
		SoFar    *json.Number `json:"soFar"`
		Expected *json.Number `json:"expected"`
		Missing  *string      `json:"missing"`
	} `json:"cost"`
}

func renderStopWork(out io.Writer, raw json.RawMessage) error {
	var view stopWorkView
	if err := json.Unmarshal(raw, &view); err != nil {
		return fmt.Errorf("reading stop work: %w", err)
	}
	w := newStopWriter(out)
	w.row("Machine:", view.AssetName)
	w.row("Stopped:", stopYesNo(view.IsStopped))
	w.row("Started:", stopText(view.StartedAtUtc))
	w.row("Expected end:", stopText(view.ExpectedEndAtUtc))
	w.row("Time left:", stopMinutes(view.RemainingMinutes))
	w.row("Planned work:", stopMinutes(view.PlannedMinutes))
	w.row("Longer than the time left by:", stopMinutes(view.OverrunMinutes))
	w.row("Chosen work without an estimate:", stopNumber(view.WithoutEstimate))
	w.row("Work orders not checked:", stopNumber(view.NotChecked))
	if view.Cost == nil {
		w.row("Cost:", "not shown (needs AssetCost.View)")
	} else {
		w.row("Cost per hour:", stopMoney(view.Cost.PerHour, view.Cost.Currency))
		w.row("Cost so far:", stopMoney(view.Cost.SoFar, view.Cost.Currency))
		w.row("Expected cost:", stopMoney(view.Cost.Expected, view.Cost.Currency))
		w.missingCost(view.Cost.Missing)
	}

	w.section("Machines in this stop", len(view.Machines))
	if len(view.Machines) > 0 {
		w.row("NAME", "DELAY", "RECORDED AS STOPPED", "GUID")
		for _, m := range view.Machines {
			w.row(m.Name, stopMinutes(m.DelayMinutes), stopYesNo(m.RecordedAsStopped), m.AssetGUID)
		}
	}
	w.section("Work", len(view.Jobs))
	if len(view.Jobs) > 0 {
		w.row("STATE", "FITS", "ESTIMATE", "IN STOP", "TICKET", "NAME", "GUID", "REASONS")
		for _, j := range view.Jobs {
			ticket := "-"
			if j.Ticket != nil {
				ticket = *j.Ticket
			}
			w.row(stopState(j.State), stopYesNo(j.Fits), stopMinutes(j.EstimatedMinutes), stopYesNo(j.InStop),
				ticket, j.Name, j.WorkorderGUID, strings.Join(j.Reasons, ", "))
		}
	}
	w.section("Work that cannot be done now", len(view.Blocked))
	for _, b := range view.Blocked {
		w.row(b.Reason, stopNumber(b.Count))
	}
	return w.Flush()
}

func renderStopOverview(out io.Writer, raw json.RawMessage) error {
	var view struct {
		FromUtc          *string      `json:"fromUtc"`
		ToUtc            *string      `json:"toUtc"`
		Stops            *json.Number `json:"stops"`
		StoppedMinutes   *json.Number `json:"stoppedMinutes"`
		StopsSaved       *json.Number `json:"stopsSaved"`
		StopsWithoutCost *json.Number `json:"stopsWithoutCost"`
		Costs            *[]struct {
			Currency *string      `json:"currency"`
			Cost     *json.Number `json:"cost"`
			Stops    *json.Number `json:"stops"`
		} `json:"costs"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return fmt.Errorf("reading stop overview: %w", err)
	}
	w := newStopWriter(out)
	w.row("From:", stopText(view.FromUtc))
	w.row("To:", stopText(view.ToUtc))
	w.row("Stops:", stopNumber(view.Stops))
	w.row("Stopped time:", stopMinutes(view.StoppedMinutes))
	w.row("Stops saved:", stopNumber(view.StopsSaved))
	if view.Costs == nil {
		w.row("Cost:", "not shown (needs AssetCost.View)")
		return w.Flush()
	}
	w.row("Stops with unknown cost:", stopNumber(view.StopsWithoutCost))
	w.section("Known cost per currency", len(*view.Costs))
	for _, c := range *view.Costs {
		w.row(stopMoney(c.Cost, c.Currency), "stops: "+stopNumber(c.Stops))
	}
	return w.Flush()
}

func renderStopOptions(out io.Writer, raw json.RawMessage) error {
	var view struct {
		Name        string       `json:"name"`
		CostPerHour *json.Number `json:"costPerHour"`
		Currency    *string      `json:"currency"`
		MissingCost *string      `json:"missingCost"`
		Parts       *[]struct {
			Name        string       `json:"name"`
			Needed      *json.Number `json:"needed"`
			OwnStock    *json.Number `json:"ownStock"`
			OtherSites  *json.Number `json:"otherSites"`
			Substitutes []struct {
				PartGUID string       `json:"partGuid"`
				Name     string       `json:"name"`
				Free     *json.Number `json:"free"`
			} `json:"substitutes"`
		} `json:"parts"`
		Routes []struct {
			Route     string       `json:"route"`
			Available *bool        `json:"available"`
			Hours     *json.Number `json:"hours"`
			Price     *json.Number `json:"price"`
			StopCost  *json.Number `json:"stopCost"`
			Total     *json.Number `json:"total"`
			Missing   []string     `json:"missing"`
			Cheapest  bool         `json:"cheapest"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return fmt.Errorf("reading work order options: %w", err)
	}
	w := newStopWriter(out)
	w.row("Work order:", view.Name)
	w.row("Cost per stopped hour:", stopMoney(view.CostPerHour, view.Currency))
	w.missingCost(view.MissingCost)

	w.section("Options", len(view.Routes))
	if len(view.Routes) > 0 {
		w.row("OPTION", "AVAILABLE", "HOURS", "PRICE", "STOP COST", "TOTAL", "CHEAPEST", "MISSING")
		for _, r := range view.Routes {
			cheapest := ""
			if r.Cheapest {
				cheapest = "yes"
			}
			w.row(r.Route, stopYesNo(r.Available), stopNumber(r.Hours), stopNumber(r.Price),
				stopNumber(r.StopCost), stopNumber(r.Total), cheapest, strings.Join(r.Missing, ", "))
		}
	}
	if view.Parts == nil {
		w.row()
		w.row("Parts: not shown (you cannot see stock)")
		return w.Flush()
	}
	w.section("Parts", len(*view.Parts))
	if len(*view.Parts) > 0 {
		w.row("PART", "NEEDED", "OWN STOCK", "OTHER SITES")
	}
	substitutes := false
	for _, p := range *view.Parts {
		w.row(p.Name, stopNumber(p.Needed), stopNumber(p.OwnStock), stopNumber(p.OtherSites))
		for _, s := range p.Substitutes {
			substitutes = true
			w.row("  possible substitute: "+s.Name, "free: "+stopNumber(s.Free), s.PartGUID)
		}
	}
	if substitutes {
		w.row()
		w.row("A person decides whether a substitute fits.")
	}
	return w.Flush()
}

type stopWriter struct{ *tabwriter.Writer }

func newStopWriter(out io.Writer) stopWriter {
	return stopWriter{tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)}
}

func (w stopWriter) row(cells ...string) {
	for i, cell := range cells {
		cells[i] = security.SafeText(cell)
	}
	fmt.Fprintln(w, strings.Join(cells, "\t"))
}

func (w stopWriter) section(title string, count int) {
	w.row()
	if count == 0 {
		w.row(title + ": none")
		return
	}
	w.row(title + ":")
}

func (w stopWriter) missingCost(code *string) {
	if code == nil {
		return
	}
	reason := *code
	switch reason {
	case "rate":
		reason = "no price per hour is recorded; a signed-in person records it in UteamUP"
	case "currency":
		reason = "the prices are in different currencies"
	case "access":
		reason = "not shown (needs AssetCost.View)"
	}
	w.row("Why the cost is missing:", reason)
}

// stopState never presents anything but the server's own "ready" as ready.
func stopState(state string) string {
	switch state {
	case "ready":
		return "ready"
	case "confirmShutdown":
		return "NOT READY: a person must confirm the shutdown"
	case "missing":
		return "NOT READY: something is missing"
	case "unchecked":
		return "NOT CHECKED"
	default:
		return "NOT READY: " + unknownValue
	}
}

func stopText(value *string) string {
	if value == nil {
		return unknownValue
	}
	return *value
}

func stopNumber(value *json.Number) string {
	if value == nil {
		return unknownValue
	}
	return value.String()
}

func stopMinutes(value *json.Number) string {
	if value == nil {
		return unknownValue
	}
	return value.String() + " min"
}

func stopMoney(value *json.Number, currency *string) string {
	if value == nil {
		return unknownValue
	}
	if currency == nil {
		return value.String() + " (currency " + unknownValue + ")"
	}
	return value.String() + " " + *currency
}

func stopYesNo(value *bool) string {
	if value == nil {
		return unknownValue
	}
	if *value {
		return "yes"
	}
	return "no"
}
