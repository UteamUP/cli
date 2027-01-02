package cmd

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	fitOK          = "ok"
	fitCheck       = "check"
	fitNotPossible = "notPossible"
	fitTime        = "2006-01-02 15:04"
	// The server stops at these counts without saying so.
	fitWindowLimit    = 50
	shutdownListLimit = 200
)

var fitStates = map[string]deskText{
	fitOK:          {"OK", "Í lagi"},
	fitCheck:       {"Check", "Athuga"},
	fitNotPossible: {"Not possible", "Ekki hægt"},
}

var fitReasons = map[string]deskText{
	"wind":           {"wind", "vindur"},
	"gust":           {"gusts", "vindhviður"},
	"waves":          {"waves", "ölduhæð"},
	"rain":           {"rain", "úrkoma"},
	"production":     {"production is running", "framleiðsla er í gangi"},
	"machineBusy":    {"the machine must keep running", "vélin þarf að vera í gangi"},
	"machineStop":    {"the machine must be stopped", "vélin þarf að vera stopp"},
	"locationClosed": {"the location is closed", "staðurinn er lokaður"},
	"noEstimate":     {"no time estimate, one hour is assumed", "tímaáætlun vantar, miðað er við eina klukkustund"},
	"noForecast":     {"no forecast", "spá vantar"},
	"forecastOld":    {"the forecast is old", "spáin er gömul"},
	"beyondForecast": {"later than the forecast reaches", "lengra fram en spáin nær"},
	"noPosition":     {"the location has no coordinates", "hnit staðarins vantar"},
	"notInPlan":      {"weather is not in your subscription", "veður er ekki í áskriftinni"},
}

var fitUnits = map[string]string{"wind": "m/s", "gust": "m/s", "waves": "m", "rain": "mm"}

var shutdownStatuses = map[string]deskText{
	"Planned":    {"Planned", "Áætlað"},
	"InProgress": {"In progress", "Í gangi"},
	"Completed":  {"Completed", "Lokið"},
	"Cancelled":  {"Cancelled", "Hætt við"},
}

var shutdownStates = map[string]deskText{
	"done":    {"Done", "Lokið"},
	"ready":   {"Ready", "Tilbúið"},
	"blocked": {"Blocked", "Stöðvað"},
	"unknown": {"Not known", "Ekki vitað"},
}

var shutdownMissing = map[string]deskText{
	"part":          {"part", "varahlutur"},
	"tool":          {"tool", "verkfæri"},
	"chemical":      {"chemical", "efni"},
	"permit":        {"permit", "leyfi"},
	"predecessor":   {"earlier work", "undanfari"},
	"shutdown":      {"lockout to confirm", "staðfesta læsingu"},
	"qualification": {"qualification", "réttindi"},
	"drawing":       {"drawing", "teikning"},
	"hold":          {"on hold", "í bið"},
}

func (f *workFit) label(labels map[string]deskText, code string) string {
	if text, known := labels[code]; known {
		return text[f.lang]
	}
	return plainTableText(code)
}

func (f *workFit) labels(labels map[string]deskText, codes []string) string {
	texts := make([]string, len(codes))
	for i, code := range codes {
		texts[i] = f.label(labels, code)
	}
	return strings.Join(texts, ", ")
}

func (f *workFit) say(format string, args ...any) {
	_, _ = fmt.Fprintf(f.cmd.OutOrStdout(), format+"\n", args...)
}

func (f *workFit) number(value float64) string {
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if f.lang == 1 {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text
}

func (f *workFit) at(t *time.Time) string {
	if t == nil || t.IsZero() {
		return f.tr("not known", "ekki vitað")
	}
	return t.UTC().Format(fitTime)
}

func (f *workFit) oldForecast(fetched *time.Time) string {
	return fmt.Sprintf(f.tr("WARNING: the forecast is old, fetched %s UTC. Do not rely on it.",
		"VIÐVÖRUN: spáin er gömul, sótt %s UTC. Ekki treysta á hana."), f.at(fetched))
}

// structured prints the server's answer. A warning goes to stderr, so that it does not break the JSON.
func (f *workFit) structured(data json.RawMessage, warning string) (bool, error) {
	done, err := printStructured(f.cmd.OutOrStdout(), f.style, data)
	if done && err == nil && warning != "" {
		_, _ = fmt.Fprintln(f.cmd.ErrOrStderr(), warning)
	}
	return done, err
}

func (f *workFit) printWindows(data json.RawMessage, answer fitWindows, noWindLimit bool) error {
	if answer.GeneratedAtUTC.IsZero() || answer.Forecast != nil && answer.Forecast.FetchedAtUTC.IsZero() {
		return f.unexpected()
	}
	warning := ""
	if answer.Forecast != nil && answer.Forecast.IsOld {
		warning = f.oldForecast(&answer.Forecast.FetchedAtUTC)
	}
	if done, err := f.structured(data, warning); done {
		return err
	}

	if answer.LocationName != "" {
		f.say("%s: %s", f.tr("Location", "Staður"), plainTableText(answer.LocationName))
	}
	f.say(f.tr("Period: %s to %s UTC. The work takes %s h.", "Tímabil: %s til %s UTC. Verkið tekur %s klst."),
		f.at(&answer.FromUTC), f.at(&answer.ToUTC), f.number(answer.Hours))
	switch {
	case answer.Forecast == nil:
		f.say("%s", f.tr("Forecast: none was used. The work has no weather needs, or no forecast is available.",
			"Spá: engin var notuð. Verkið er óháð veðri eða engin spá er til."))
	case warning != "":
		f.say("%s", warning)
	default:
		f.say(f.tr("Forecast fetched %s UTC. %s", "Spá sótt %s UTC. %s"), f.at(&answer.Forecast.FetchedAtUTC), plainTableText(answer.Forecast.Attribution))
	}
	if noWindLimit {
		f.say("%s", f.tr("No wind limit was given. Only the limits of the location count. Use --max-wind to set one.",
			"Engin vindmörk voru gefin. Aðeins mörk staðarins gilda. Notaðu --max-wind til að setja mörk."))
	}

	if len(answer.Windows) == 0 {
		f.say("\n%s", f.tr("No good time is known in this period.", "Enginn góður tími er þekktur á tímabilinu."))
		return nil
	}
	next := answer.Windows[0]
	for _, window := range answer.Windows {
		if window.State == fitOK {
			next = window
			break
		}
	}
	if next.State == fitOK {
		f.say(f.tr("\nNext good time: %s UTC", "\nNæsti góði tími: %s UTC"), f.at(&next.StartUTC))
	} else {
		f.say(f.tr("\nNo time is OK without a check. The first one to check: %s UTC", "\nEnginn tími er í lagi án athugunar. Sá fyrsti til að athuga: %s UTC"), f.at(&next.StartUTC))
	}
	rows := [][]string{{f.tr("Start", "Byrja"), f.tr("Latest start", "Byrja í síðasta lagi"), f.tr("Ends by", "Lýkur í síðasta lagi"),
		f.tr("Answer", "Svar"), f.tr("Check first", "Athuga fyrst")}}
	for _, window := range answer.Windows {
		rows = append(rows, []string{f.at(&window.StartUTC), f.at(&window.LatestStartUTC), f.at(&window.EndUTC),
			f.label(fitStates, window.State), f.labels(fitReasons, window.Checks)})
	}
	printFlowRows(f.cmd.OutOrStdout(), rows)
	if len(answer.Windows) >= fitWindowLimit {
		f.say(f.tr("Only the first %d times are shown.", "Aðeins fyrstu %d tímarnir eru sýndir."), fitWindowLimit)
	}
	return nil
}

func (f *workFit) reason(reason fitReason) string {
	text := f.label(fitReasons, reason.Code)
	if unit := fitUnits[reason.Code]; unit != "" && reason.Value != nil {
		text += " " + f.number(*reason.Value) + " " + unit
		if reason.Limit != nil {
			text += fmt.Sprintf(f.tr(" (limit %s)", " (mörk %s)"), f.number(*reason.Limit))
		}
	}
	switch {
	case reason.Code == "forecastOld" && reason.FromUTC != nil:
		text += fmt.Sprintf(f.tr(", fetched %s", ", sótt %s"), f.at(reason.FromUTC))
	case reason.FromUTC != nil && reason.UntilUTC != nil:
		text += fmt.Sprintf(" %s – %s", f.at(reason.FromUTC), f.at(reason.UntilUTC))
	case reason.UntilUTC != nil:
		text += fmt.Sprintf(f.tr(" (until %s)", " (til %s)"), f.at(reason.UntilUTC))
	}
	return text
}

func (f *workFit) printWhatIf(data json.RawMessage, answer whatIfResult, sent int) error {
	if len(answer.Versions) != sent+1 || !answer.Versions[0].IsCurrent {
		return f.unexpected()
	}
	// Each job has the forecast of its own location. The warning names the oldest one.
	forecasts := map[string]*fitForecast{}
	var oldest *fitForecast
	for _, version := range answer.Versions {
		for _, job := range version.Jobs {
			if job.Forecast == nil {
				continue
			}
			if job.Forecast.FetchedAtUTC.IsZero() {
				return f.unexpected()
			}
			guid := strings.ToLower(job.WorkorderGUID)
			if known := forecasts[guid]; known == nil || job.Forecast.FetchedAtUTC.Before(known.FetchedAtUTC) {
				forecasts[guid] = job.Forecast
			}
			if job.Forecast.IsOld && (oldest == nil || job.Forecast.FetchedAtUTC.Before(oldest.FetchedAtUTC)) {
				oldest = job.Forecast
			}
		}
	}
	warning := ""
	if oldest != nil {
		warning = f.oldForecast(&oldest.FetchedAtUTC)
	}
	if done, err := f.structured(data, warning); done {
		return err
	}

	names := []string{f.tr("In force", "Gildandi")}
	for i, version := range answer.Versions[1:] {
		name := fmt.Sprintf(f.tr("Version %d", "Útgáfa %d"), i+1)
		if version.Name != "" {
			name = shortFitText(version.Name)
		}
		names = append(names, name)
	}
	f.say("%s", f.tr("Comparison only. Nothing was saved. All times are UTC.", "Aðeins samanburður. Ekkert var vistað. Allir tímar eru UTC."))
	if warning != "" {
		f.say("%s", warning)
	}
	f.say("")

	rows := [][]string{append([]string{""}, names...)}
	add := func(title string, cell func(whatIfAnswer) string) {
		row := []string{title}
		for _, version := range answer.Versions {
			row = append(row, cell(version))
		}
		rows = append(rows, row)
	}
	add(f.label(fitStates, fitOK), func(v whatIfAnswer) string { return strconv.Itoa(v.Ok) })
	add(f.label(fitStates, fitCheck), func(v whatIfAnswer) string { return strconv.Itoa(v.Check) })
	add(f.label(fitStates, fitNotPossible), func(v whatIfAnswer) string { return strconv.Itoa(v.NotPossible) })
	add(f.tr("Late", "Of seint"), func(v whatIfAnswer) string { return strconv.Itoa(v.Late) })
	add(f.tr("Overlaps", "Skarast"), func(v whatIfAnswer) string { return strconv.Itoa(v.Overlaps) })
	add(f.tr("First start", "Fyrsta byrjun"), func(v whatIfAnswer) string { return f.at(v.FirstStartUTC) })
	add(f.tr("Last end", "Síðustu lok"), func(v whatIfAnswer) string { return f.at(v.LastEndUTC) })
	printFlowRows(f.cmd.OutOrStdout(), rows)

	f.say("")
	rows = [][]string{append(append([]string{f.tr("Work", "Verk")}, names...), f.tr("Forecast fetched", "Spá sótt"))}
	var notes [][]string
	for _, job := range answer.Versions[0].Jobs {
		title := shortFitText(job.Name) + " (" + shortFitGUID(job.WorkorderGUID) + ")"
		row := []string{title}
		for i, version := range answer.Versions {
			cell := "–"
			for _, other := range version.Jobs {
				if !strings.EqualFold(other.WorkorderGUID, job.WorkorderGUID) {
					continue
				}
				cell = f.whatIfCell(other)
				// The reasons of a job that stays put are the same as in the schedule in force.
				if i == 0 || other.Moved {
					for _, reason := range other.Reasons {
						notes = append(notes, []string{names[i], title, f.reason(reason)})
					}
				}
			}
			row = append(row, cell)
		}
		rows = append(rows, append(row, f.forecastCell(forecasts[strings.ToLower(job.WorkorderGUID)])))
	}
	printFlowRows(f.cmd.OutOrStdout(), rows)
	if len(notes) > 0 {
		f.say("\n%s", f.tr("Reasons", "Ástæður"))
		printFlowRows(f.cmd.OutOrStdout(), notes)
	}
	return nil
}

func (f *workFit) whatIfCell(job whatIfJob) string {
	parts := []string{f.at(&job.StartUTC), f.label(fitStates, job.State)}
	if job.Moved {
		parts = append(parts, f.tr("moved", "fært"))
	}
	if job.Late {
		parts = append(parts, f.tr("late", "of seint"))
	}
	if job.Overlaps {
		parts = append(parts, f.tr("overlaps", "skarast"))
	}
	return strings.Join(parts, " · ")
}

func (f *workFit) forecastCell(forecast *fitForecast) string {
	if forecast == nil {
		return f.tr("none", "engin")
	}
	text := f.at(&forecast.FetchedAtUTC)
	if forecast.IsOld {
		text += " · " + f.tr("OLD", "GÖMUL")
	}
	return text
}

func shortFitText(value string) string {
	if runes := []rune(value); len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return value
}

func shortFitGUID(value string) string {
	if len(value) > 8 {
		return value[:8]
	}
	return value
}

func (f *workFit) printShutdowns(data json.RawMessage, plans []shutdownPlan) error {
	if done, err := f.structured(data, ""); done {
		return err
	}
	if len(plans) == 0 {
		f.say("%s", f.tr("No major shutdowns.", "Engin stór stopp."))
		return nil
	}
	rows := [][]string{{"GUID", f.tr("Title", "Heiti"), f.tr("Start (UTC)", "Byrjun (UTC)"), f.tr("End (UTC)", "Lok (UTC)"), f.tr("Status", "Staða")}}
	for _, plan := range plans {
		rows = append(rows, []string{plan.GUID, plan.Title, f.at(&plan.PlannedStartUTC), f.at(&plan.PlannedEndUTC), f.label(shutdownStatuses, plan.Status)})
	}
	printFlowRows(f.cmd.OutOrStdout(), rows)
	if len(plans) >= shutdownListLimit {
		f.say(f.tr("Only the newest %d are shown.", "Aðeins nýjustu %d eru sýnd."), shutdownListLimit)
	}
	return nil
}

// onTime never turns a missing answer into a yes.
func (f *workFit) onTime(answer shutdownReadiness) string {
	if answer.OnTime != nil {
		if *answer.OnTime {
			return f.tr("yes", "já")
		}
		return f.tr("NO", "NEI")
	}
	text := f.tr("not known", "ekki vitað")
	switch {
	case answer.Total == 0:
		text += f.tr(", no work is in the plan", ", engin verk eru í áætluninni")
	case answer.Unknown > 0:
		text += fmt.Sprintf(f.tr(", open work without a known end: %d", ", opin verk án þekktra loka: %d"), answer.Unknown)
	}
	return text
}

func (f *workFit) printReadiness(data json.RawMessage, answer shutdownReadiness) error {
	if done, err := f.structured(data, ""); done {
		return err
	}
	f.say("%s · %s", plainTableText(answer.Plan.Title), f.label(shutdownStatuses, answer.Plan.Status))
	f.say("%s\n", f.tr("All times are UTC.", "Allir tímar eru UTC."))
	end := f.at(answer.ExpectedEndUTC)
	if answer.ExpectedEndUTC != nil && (answer.Unknown > 0 || answer.Truncated) {
		end += f.tr(" at the earliest", " í fyrsta lagi")
	}
	rows := [][]string{
		{f.tr("Planned", "Áætlað"), f.at(&answer.Plan.PlannedStartUTC) + " – " + f.at(&answer.Plan.PlannedEndUTC)},
		{f.tr("Expected end", "Vænt lok"), end},
		{f.tr("Restart on time", "Gangsetning á réttum tíma"), f.onTime(answer)},
		{f.tr("Work", "Verk"), fmt.Sprintf(f.tr("%d total, %d done, %d ready, %d blocked", "%d alls, %d lokið, %d tilbúin, %d stöðvuð"),
			answer.Total, answer.Done, answer.Ready, answer.Blocked)},
		{f.tr("Lockouts to confirm", "Læsingar til að staðfesta"), strconv.Itoa(answer.Locks)},
		{f.tr("Missing permits", "Leyfi vantar"), strconv.Itoa(answer.Permits)},
	}
	printFlowRows(f.cmd.OutOrStdout(), rows)
	if answer.Truncated {
		f.say(f.tr("Only the first %d jobs are counted, so there is more work than this.", "Aðeins fyrstu %d verkin eru talin, verkin eru því fleiri."), len(answer.Jobs))
	}

	names := map[string]string{}
	for _, job := range answer.Jobs {
		names[job.WorkorderGUID] = shortFitText(job.Name)
	}
	if len(answer.LateParts) > 0 {
		f.say("\n%s", f.tr("Late parts", "Seinir hlutir"))
		rows = [][]string{{f.tr("Part", "Hlutur"), f.tr("Missing", "Vantar"), f.tr("Expected", "Væntanlegt"), f.tr("Work", "Verk")}}
		for _, part := range answer.LateParts {
			name, missing := part.Name, part.Missing.String()
			if name == "" {
				name = f.tr("not known", "ekki vitað")
			}
			if missing == "" {
				missing = f.tr("not known", "ekki vitað")
			} else if f.lang == 1 {
				missing = strings.Replace(missing, ".", ",", 1)
			}
			rows = append(rows, []string{shortFitText(name), missing, f.at(part.ExpectedAtUTC), names[part.WorkorderGUID]})
		}
		printFlowRows(f.cmd.OutOrStdout(), rows)
	}
	if len(answer.Jobs) > 0 {
		f.say("")
		rows = [][]string{{f.tr("Work", "Verk"), f.tr("Start", "Byrjun"), f.tr("Expected end", "Vænt lok"), f.tr("State", "Staða"), f.tr("Missing", "Vantar")}}
		for _, job := range answer.Jobs {
			rows = append(rows, []string{shortFitText(job.Name), f.at(&job.StartUTC), f.at(job.ExpectedEndUTC),
				f.label(shutdownStates, job.State), f.labels(shutdownMissing, job.Missing)})
		}
		printFlowRows(f.cmd.OutOrStdout(), rows)
	}
	return nil
}
