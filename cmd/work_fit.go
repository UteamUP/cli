package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	workFitPath        = "/api/workorder/"
	workFitLongest     = 31 * 24 * time.Hour
	workFitMaxFile     = 1 << 20
	workFitMaxVersions = 3
	workFitMaxMoves    = 100
)

// The records below mirror WorkFitModels.cs. Every time is UTC and every identifier is a GUID.
type fitForecast struct {
	FetchedAtUTC time.Time `json:"fetchedAtUtc"`
	IsOld        bool      `json:"isOld"`
	Attribution  string    `json:"attribution"`
}

type fitWindow struct {
	StartUTC       time.Time `json:"startUtc"`
	LatestStartUTC time.Time `json:"latestStartUtc"`
	EndUTC         time.Time `json:"endUtc"`
	State          string    `json:"state"`
	Checks         []string  `json:"checks"`
}

type fitWindows struct {
	GeneratedAtUTC time.Time    `json:"generatedAtUtc"`
	FromUTC        time.Time    `json:"fromUtc"`
	ToUTC          time.Time    `json:"toUtc"`
	Hours          float64      `json:"hours"`
	LocationName   string       `json:"locationName"`
	Windows        []fitWindow  `json:"windows"`
	Forecast       *fitForecast `json:"forecast"`
}

type fitReason struct {
	Code     string     `json:"code"`
	Value    *float64   `json:"value"`
	Limit    *float64   `json:"limit"`
	FromUTC  *time.Time `json:"fromUtc"`
	UntilUTC *time.Time `json:"untilUtc"`
}

type whatIfMove struct {
	WorkorderGUID string    `json:"workorderGuid"`
	StartUTC      time.Time `json:"startUtc"`
}

type whatIfVersion struct {
	Name  string       `json:"name,omitempty"`
	Moves []whatIfMove `json:"moves"`
}

type whatIfFile struct {
	Versions []whatIfVersion `json:"versions"`
}

type whatIfJob struct {
	WorkorderGUID string      `json:"workorderGuid"`
	Name          string      `json:"name"`
	StartUTC      time.Time   `json:"startUtc"`
	Moved         bool        `json:"moved"`
	State         string      `json:"state"`
	Reasons       []fitReason `json:"reasons"`
	Late          bool        `json:"late"`
	Overlaps      bool        `json:"overlaps"`
	// Null when no forecast applies to the work or none was found.
	Forecast *fitForecast `json:"forecast"`
}

type whatIfAnswer struct {
	Name          string      `json:"name"`
	IsCurrent     bool        `json:"isCurrent"`
	Ok            int         `json:"ok"`
	Check         int         `json:"check"`
	NotPossible   int         `json:"notPossible"`
	Late          int         `json:"late"`
	Overlaps      int         `json:"overlaps"`
	FirstStartUTC *time.Time  `json:"firstStartUtc"`
	LastEndUTC    *time.Time  `json:"lastEndUtc"`
	Jobs          []whatIfJob `json:"jobs"`
}

type whatIfResult struct {
	GeneratedAtUTC time.Time      `json:"generatedAtUtc"`
	Versions       []whatIfAnswer `json:"versions"`
}

type shutdownPlan struct {
	GUID            string    `json:"guid"`
	Title           string    `json:"title"`
	PlannedStartUTC time.Time `json:"plannedStartUtc"`
	PlannedEndUTC   time.Time `json:"plannedEndUtc"`
	Status          string    `json:"status"`
}

type shutdownLatePart struct {
	WorkorderGUID string      `json:"workorderGuid"`
	Name          string      `json:"name"`
	Missing       json.Number `json:"missing"`
	ExpectedAtUTC *time.Time  `json:"expectedAtUtc"`
}

type shutdownJob struct {
	WorkorderGUID  string     `json:"workorderGuid"`
	Name           string     `json:"name"`
	StartUTC       time.Time  `json:"startUtc"`
	ExpectedEndUTC *time.Time `json:"expectedEndUtc"`
	State          string     `json:"state"`
	Missing        []string   `json:"missing"`
}

type shutdownReadiness struct {
	Plan           shutdownPlan       `json:"plan"`
	GeneratedAtUTC time.Time          `json:"generatedAtUtc"`
	Total          int                `json:"total"`
	Done           int                `json:"done"`
	Ready          int                `json:"ready"`
	Blocked        int                `json:"blocked"`
	Locks          int                `json:"locks"`
	Permits        int                `json:"permits"`
	Unknown        int                `json:"unknown"`
	ExpectedEndUTC *time.Time         `json:"expectedEndUtc"`
	OnTime         *bool              `json:"onTime"`
	LateParts      []shutdownLatePart `json:"lateParts"`
	Jobs           []shutdownJob      `json:"jobs"`
	Truncated      bool               `json:"truncated"`
}

// workFit runs one read. None of these commands changes anything on the server.
type workFit struct {
	cmd   *cobra.Command
	api   *client.APIClient
	style string
	lang  int
}

func newWorkFit(cmd *cobra.Command, factory func() (*client.APIClient, error), format string) (*workFit, error) {
	style := strings.ToLower(format)
	switch style {
	case "table", "json", "yaml", "yml":
	default:
		return nil, errors.New("choose table, json or yaml")
	}
	api, err := factory()
	if err != nil {
		return nil, err
	}
	f := &workFit{cmd: cmd, api: api, style: style}
	if terminalIsIcelandic() {
		f.lang = 1
	}
	return f, nil
}

func (f *workFit) tr(english, icelandic string) string { return deskText{english, icelandic}[f.lang] }

// call reads the answer into a typed value and keeps the server's own JSON for json and yaml output.
func (f *workFit) call(method, route string, params map[string]any, into any, needs string) (json.RawMessage, error) {
	data, err := f.api.CallREST(f.cmd.Context(), method, workFitPath+route, params, nil, "workorder.fit")
	if err != nil {
		return nil, f.explain(err, needs)
	}
	if json.Unmarshal(data, into) != nil {
		return nil, f.unexpected()
	}
	return data, nil
}

func (f *workFit) unexpected() error {
	return errors.New(f.tr("the server returned an answer this version does not understand", "þjónninn skilaði svari sem þessi útgáfa skilur ekki"))
}

func (f *workFit) explain(err error, needs string) error {
	message := ""
	switch deskStatus(err) {
	case http.StatusForbidden:
		message = f.tr("You do not have access to this. Needed: ", "Þú hefur ekki aðgang að þessu. Það þarf: ") + needs
	case http.StatusNotFound:
		message = f.tr("Not found. Check the GUID. The server may also not have this feature yet.",
			"Fannst ekki. Athugaðu GUID-ið. Einnig getur verið að þjónninn sé ekki kominn með þetta.")
	case http.StatusConflict:
		message = f.tr("Someone else changed this at the same time. Try again.", "Einhver annar breytti þessu á sama tíma. Reyndu aftur.")
	case http.StatusBadRequest:
		message = f.tr("The server did not accept the request.", "Þjónninn tók ekki við beiðninni.")
		if reason := workFitReasonText(err); reason != "" {
			message += " (" + reason + ")"
		}
	case http.StatusServiceUnavailable:
		if workFitCode(err) != "tooSlow" {
			return err
		}
		message = f.tr("The comparison took too long. Send fewer jobs.", "Samanburðurinn tók of langan tíma. Sendu færri verk.")
	default:
		return err
	}
	return &deskError{message, err}
}

func workFitBody(err error) string {
	var api *clierrors.APIError
	if errors.As(err, &api) {
		return strings.TrimSpace(api.Body)
	}
	return ""
}

func workFitCode(err error) string {
	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal([]byte(workFitBody(err)), &body)
	return body.Code
}

// workFitReasonText shows the server's sentence, which arrives as plain text or as a JSON string.
func workFitReasonText(err error) string {
	body := workFitBody(err)
	var text string
	if json.Unmarshal([]byte(body), &text) == nil {
		body = text
	}
	if body == "" || strings.ContainsAny(body[:1], "{[<") || len(body) > 300 {
		return ""
	}
	return plainTableText(body)
}

func newScheduleFitCommands(factory func() (*client.APIClient, error), format *string) []*cobra.Command {
	return []*cobra.Command{newNextWindowCmd(factory, format), newWhatIfCmd(factory, format)}
}

func newNextWindowCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var location, from, to string
	var hours, maxWind float64
	var dry bool
	cmd := &cobra.Command{
		Use:   "next-window [workorder-guid]",
		Short: "Show the next good time for a work order, or for work at a location",
		Long: `Shows when the work can start, based on weather, production, stops and access to the location.
Give a work order, or a location with what the work needs. The answer also shows when the forecast
was fetched and warns when it is old. Nothing is changed. Look at the conditions on site before you start.

Needs WorkOrder.View or WorkOrder.View.Own. A location also needs Weather.Read.`,
		Example: "  ut schedule next-window \"$WORKORDER_GUID\"\n" +
			"  ut schedule next-window --location \"$LOCATION_GUID\" --hours 6 --dry --max-wind 10\n" +
			"  ut schedule next-window \"$WORKORDER_GUID\" --from 2027-01-11T00:00:00Z --to 2027-01-18T00:00:00Z",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			place := cmd.Flags().Changed("location")
			if place == (len(args) == 1) {
				return errors.New("give a work order GUID or --location, not both")
			}
			params, err := workFitPeriod(from, to, time.Now())
			if err != nil {
				return err
			}
			var route string
			needs := "WorkOrder.View"
			if place {
				guid, err := flowGUID("location", location)
				if err != nil {
					return err
				}
				if !(hours >= 0.25 && hours <= 240) {
					return errors.New("--hours must be 0.25 to 240")
				}
				params["locationGuid"], params["hours"], params["dry"] = guid, strconv.FormatFloat(hours, 'f', -1, 64), dry
				if cmd.Flags().Changed("max-wind") {
					if !(maxWind >= 1 && maxWind <= 60) {
						return errors.New("--max-wind must be 1 to 60 m/s")
					}
					params["maxWindMs"] = strconv.FormatFloat(maxWind, 'f', -1, 64)
				}
				route, needs = "fit/windows", "WorkOrder.View, Weather.Read"
			} else {
				for _, name := range []string{"hours", "dry", "max-wind"} {
					if cmd.Flags().Changed(name) {
						return fmt.Errorf("--%s only works with --location, a work order has its own needs", name)
					}
				}
				guid, err := flowGUID("work order", args[0])
				if err != nil {
					return err
				}
				route = guid + "/fit/windows"
			}
			fit, err := newWorkFit(cmd, factory, *format)
			if err != nil {
				return err
			}
			var answer fitWindows
			data, err := fit.call(http.MethodGet, route, params, &answer, needs)
			if err != nil {
				return err
			}
			return fit.printWindows(data, answer, place && !cmd.Flags().Changed("max-wind"))
		},
	}
	cmd.Flags().StringVar(&location, "location", "", "Location GUID, for work that is not registered yet")
	cmd.Flags().Float64Var(&hours, "hours", 4, "With --location: how many hours the work takes, 0.25 to 240")
	cmd.Flags().BoolVar(&dry, "dry", false, "With --location: the work must stay dry")
	cmd.Flags().Float64Var(&maxWind, "max-wind", 0, "With --location: highest mean wind in m/s, 1 to 60")
	cmd.Flags().StringVar(&from, "from", "", "Start of the period, for example 2027-01-11T00:00:00Z (default now)")
	cmd.Flags().StringVar(&to, "to", "", "End of the period, up to 31 days later (default 7 days later)")
	return cmd
}

// workFitPeriod leaves defaults to the server, but refuses a period that could only give an empty answer.
func workFitPeriod(from, to string, now time.Time) (map[string]any, error) {
	params := map[string]any{}
	start := now
	for _, flag := range []struct{ name, key, raw string }{{"from", "fromUtc", from}, {"to", "toUtc", to}} {
		if flag.raw == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(flag.raw))
		if err != nil {
			return nil, fmt.Errorf("--%s needs a time with a zone, for example 2027-01-11T08:00:00Z", flag.name)
		}
		params[flag.key] = at.UTC().Format(time.RFC3339)
		if flag.name == "from" {
			start = at
			continue
		}
		if !at.After(start) || !at.After(now) || at.Sub(start) > workFitLongest {
			return nil, errors.New("choose a period of up to 31 days that has not passed")
		}
	}
	return params, nil
}

func newWhatIfCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:   "what-if --from-json <file>",
		Short: "Compare one to three versions of the schedule side by side, without saving",
		Long: `Compares one to three versions with the schedule in force: what is possible, late or overlaps other
work of the same person. Nothing is saved or moved. Each version has up to 100 moves:

  {"versions": [{"name": "Later", "moves": [{"workorderGuid": "...", "startUtc": "2027-01-11T08:00:00Z"}]}]}

Needs Schedule.View and WorkOrder.View or WorkOrder.View.Own.`,
		Example: "  ut schedule what-if --from-json versions.json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			content, err := security.ReadFile(path, workFitMaxFile)
			if err != nil {
				return fmt.Errorf("reading the versions: %w", err)
			}
			versions, err := parseWhatIf(content)
			if err != nil {
				return err
			}
			fit, err := newWorkFit(cmd, factory, *format)
			if err != nil {
				return err
			}
			var answer whatIfResult
			data, err := fit.call(http.MethodPost, "fit/what-if", map[string]any{"versions": versions}, &answer, "Schedule.View, WorkOrder.View")
			if err != nil {
				return err
			}
			return fit.printWhatIf(data, answer, len(versions))
		},
	}
	cmd.Flags().StringVar(&path, "from-json", "", "JSON file with one to three versions")
	_ = cmd.MarkFlagRequired("from-json")
	return cmd
}

func parseWhatIf(content []byte) ([]whatIfVersion, error) {
	var file whatIfFile
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields() // A misspelled field must not silently drop a move.
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("the file must hold versions with moves, and times with a zone such as 2027-01-11T08:00:00Z: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected content after the JSON value")
	}
	if len(file.Versions) < 1 || len(file.Versions) > workFitMaxVersions {
		return nil, errors.New("give one to three versions")
	}
	for i := range file.Versions {
		version := &file.Versions[i]
		version.Name = strings.TrimSpace(version.Name)
		if flowTextLength(version.Name) > 100 {
			return nil, fmt.Errorf("version %d: the name can be up to 100 characters", i+1)
		}
		if len(version.Moves) < 1 || len(version.Moves) > workFitMaxMoves {
			return nil, fmt.Errorf("version %d: give 1 to 100 moves", i+1)
		}
		seen := map[string]bool{}
		for j := range version.Moves {
			move := &version.Moves[j]
			guid, err := flowGUID("work order", move.WorkorderGUID)
			if err != nil {
				return nil, fmt.Errorf("version %d, move %d: %w", i+1, j+1, err)
			}
			if seen[guid] {
				return nil, fmt.Errorf("version %d moves work order %s twice", i+1, guid)
			}
			if move.StartUTC.IsZero() {
				return nil, fmt.Errorf("version %d, move %d: startUtc is missing", i+1, j+1)
			}
			seen[guid] = true
			move.WorkorderGUID, move.StartUTC = guid, move.StartUTC.UTC()
		}
	}
	return file.Versions, nil
}

func newShutdownCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use:     "shutdown",
		Aliases: []string{"shutdowns"},
		Short:   "See major shutdowns and whether the restart is on time",
	}
	root.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List major shutdowns with their GUID, newest first",
		Long:  "Lists major shutdowns with their planned period and status. Needs Schedule.View.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fit, err := newWorkFit(cmd, factory, *format)
			if err != nil {
				return err
			}
			var plans []shutdownPlan
			data, err := fit.call(http.MethodGet, "shutdowns", nil, &plans, "Schedule.View")
			if err != nil {
				return err
			}
			return fit.printShutdowns(data, plans)
		},
	}, &cobra.Command{
		Use:   "readiness <shutdown-guid>",
		Short: "Show work, lockouts, late parts and whether the restart is on time",
		Long: `Shows whether a major shutdown is ready: work, lockouts a person must confirm, late parts and the
expected end. When the end cannot be worked out, the answer is "not known". Nothing is confirmed or changed.
Find the GUID with ut shutdown list. Needs Schedule.View and WorkOrder.View.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			guid, err := flowGUID("shutdown", args[0])
			if err != nil {
				return err
			}
			fit, err := newWorkFit(cmd, factory, *format)
			if err != nil {
				return err
			}
			var answer shutdownReadiness
			data, err := fit.call(http.MethodGet, "shutdowns/"+guid+"/readiness", nil, &answer, "Schedule.View, WorkOrder.View")
			if err != nil {
				return err
			}
			if !strings.EqualFold(answer.Plan.GUID, guid) {
				return fit.unexpected()
			}
			return fit.printReadiness(data, answer)
		},
	})
	return root
}
