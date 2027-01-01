package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
)

const (
	// The server accepts at most 25 machines in one request and saves each machine on its own.
	handoverGroupSize = 25
	// One group can take longer than an ordinary request.
	handoverGroupTimeout = 4 * time.Minute
)

// What a person does about a stopped machine. An unknown reason is shown in plain words.
var handoverAdvice = map[string]string{
	"CheckDeliveryDate":     "Record the delivery date",
	"RecordsChanged":        "The record changed after you reviewed it. Run the command again",
	"CompareExistingSerial": "Another asset has this serial number. Compare them",
	"SerialMissing":         "Add a serial number, or confirm there is none with --no-serial <deliverable-guid>",
	"ReviewQuantity":        "Split the deliverable: one machine, one asset",
	"DeliverableBlocked":    "Clear the block on the deliverable first",
	"CheckWarrantyDates":    "The recorded warranty starts on another day than the delivery",
	"ReviewWarranty":        "Several warranties, or an asset without one. Use the warranty pages",
	"CommissioningRefused":  "The server refused to create the asset",
	"NotAllowed":            "You do not have access. If a warranty is already recorded, Warranty.Update is needed too",
	"MachineUnavailable":    "Not a machine in this project",
}

// Findings of a check that need more than their own words. Apply adds these links to an asset
// that already exists, so the person sends the machine again.
var handoverFindingAdvice = map[string]string{
	"SpareNotLinked":    "Spare part is not linked to its asset. Run apply again to add it",
	"DocumentNotLinked": "Document is not linked to its asset. Run apply again to add it",
}

type handoverMachine struct {
	DeliverableGuid, Description                          string
	AssetGuid, RecordedDelivery, ManualGuid, SerialNumber *string
	ManualVersion                                         *int
	LinkedToAsset                                         *bool
}

type handoverCheck struct {
	ProjectGuid        string
	Complete           *bool // absent on servers that only offer the first preview
	SourceLimitReached bool
	Sections           []struct {
		Kind                string
		Observed, Supported *int
		LimitReached        bool
	}
	Findings []struct {
		Section, Reason string
		RecordGuid      *string
		Blocking        bool
	}
	Machines []handoverMachine
}

type handoverOutcome struct {
	DeliverableGuid, Outcome                                     string
	Reason, Detail, AssetGuid                                    *string
	DocumentsAttached, SparePartsLinked, MaintenancePlansCreated int
}

type handoverReply struct {
	ProjectGuid       string
	Complete          bool
	RemainingMachines *int
	Machines          []handoverOutcome
}

type handoverOptions struct {
	machines, noSerial []string
	warrantyMonths     int
	skipPlans          bool
}

// newProjectHandoverCommand builds `project handover check|apply`. Apply is hand-built because a
// person reviews the machines in the terminal before anything is sent.
func newProjectHandoverCommand(factory func() (*client.APIClient, error), format *string, atTerminal func() bool) *cobra.Command {
	root := &cobra.Command{
		Use: "handover", Short: "Check a project handover and hand reviewed machines over to operations (Preview)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.AddCommand(&cobra.Command{
		Use: "check <project-guid>", Args: cobra.ExactArgs(1),
		Short: "Show what is ready and what is missing. Changes nothing",
		Long: `Show machines, serial numbers, documents, warranties, spare parts, planned
maintenance and readiness for one project. Changes nothing.

"Complete: yes" is shown only when the server says every section could be read
and nothing is left to settle. Needs Project.View. Same as project handover-check.`,
		RunE: handoverCheckRun(factory, format),
	})
	var options handoverOptions
	apply := &cobra.Command{
		Use: "apply <project-guid>", Args: cobra.ExactArgs(1),
		Short: "Review the machines, confirm, and create their assets in groups of 25",
		Long: `Hand the delivered machines of one project over to operations.

The command reads a fresh check and lists each machine with its delivery date and
serial number. Nothing is sent until you type yes. Machines are then sent in
groups of up to 25, and each one is saved on its own. A machine that is stopped
is left as it was, with the reason. Running the command again is safe.

Sign in as a person and run it in a terminal. An API key, pipe or script cannot
hand over machines. Needs Project.Update and Asset.Create, MaintenancePlan.Create
unless --skip-maintenance-plans is used, and Warranty.Create with --warranty-months.
A machine with a recorded warranty that does not cover its asset yet also needs
Warranty.Update. Machines that already have an asset are sent too, so that missing
spare parts, documents and plans are added.`,
		Example: `  ut project handover apply <project-guid>
  ut project handover apply <project-guid> --machine <deliverable-guid>
  ut project handover apply <project-guid> --no-serial <deliverable-guid> --warranty-months 24`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHandoverApply(cmd, factory, *format, atTerminal, args[0], options)
		},
	}
	apply.Flags().StringSliceVar(&options.machines, "machine", nil, "Only this deliverable GUID (repeatable). Default: every machine with a delivery date")
	apply.Flags().StringSliceVar(&options.noSerial, "no-serial", nil, "Confirm that this deliverable GUID has no serial number (repeatable)")
	apply.Flags().IntVar(&options.warrantyMonths, "warranty-months", 0, "Warranty from delivery for new assets without a recorded warranty (1 to 240)")
	apply.Flags().BoolVar(&options.skipPlans, "skip-maintenance-plans", false, "Do not create the planned maintenance entered for these machines")
	root.AddCommand(apply)
	return root
}

func stdinIsTerminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

func handoverPath(project string) string {
	return "/api/projects/" + project + "/service-readiness/handover/"
}

func handoverCheckRun(factory func() (*client.APIClient, error), format *string) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		project := strings.ToLower(args[0])
		if !validPublicGUID(project) {
			return errors.New("use one project GUID")
		}
		api, err := factory()
		if err != nil {
			return err
		}
		check, data, err := readHandover(cmd, api, project)
		if err != nil {
			return err
		}
		if style := output.ParseFormat(*format); style != output.FormatTable {
			return output.Print(style, data)
		}
		return writeHandoverCheck(cmd.OutOrStdout(), check)
	}
}

func readHandover(cmd *cobra.Command, api *client.APIClient, project string) (handoverCheck, json.RawMessage, error) {
	var check handoverCheck
	data, err := api.CallREST(cmd.Context(), http.MethodGet, handoverPath(project)+"check", nil, nil, "handover.check")
	if err != nil {
		if handoverStatus(err) == http.StatusForbidden {
			return check, nil, fmt.Errorf("the check needs Project.View, and the preview must be switched on for this company: %w", err)
		}
		return check, nil, err
	}
	if json.Unmarshal(data, &check) != nil || !strings.EqualFold(check.ProjectGuid, project) {
		return check, nil, errors.New("unexpected handover check response")
	}
	return check, data, nil
}

func handoverStatus(err error) int {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode
	}
	return 0
}

func runHandoverApply(cmd *cobra.Command, factory func() (*client.APIClient, error), format string, atTerminal func() bool,
	project string, options handoverOptions) error {
	project = strings.ToLower(project)
	if !validPublicGUID(project) {
		return errors.New("use one project GUID")
	}
	if cmd.Flags().Changed("warranty-months") && (options.warrantyMonths < 1 || options.warrantyMonths > 240) {
		return errors.New("use --warranty-months 1 to 240")
	}
	// The server enforces this too. Saying it first saves the person a review that cannot be sent.
	token, err := auth.LoadToken()
	if err != nil {
		return fmt.Errorf("checking who is signed in: %w", err)
	}
	if token == nil || !token.IsUserSession() || auth.IsAPIKeyPrincipal(token) {
		return errors.New("an API key cannot hand over machines. Sign in as a person with ut login, then run this again. Nothing was changed")
	}
	if !atTerminal() {
		return errors.New("run this in a terminal: a person must review and confirm the machines. Nothing was changed")
	}

	api, err := factory()
	if err != nil {
		return err
	}
	check, _, err := readHandover(cmd, api, project)
	if err != nil {
		return err
	}
	send, skipped, err := selectHandoverMachines(check, options)
	if err != nil {
		return err
	}

	// The review goes to stderr so that stdout holds only the result.
	review := cmd.ErrOrStderr()
	if err := writeHandoverReview(review, send, skipped, options); err != nil {
		return err
	}
	if len(send) == 0 {
		if check.SourceLimitReached {
			return errors.New("the project has more machines than the check can list. Nothing was changed")
		}
		return errors.New("no machine with a recorded delivery date to hand over. Nothing was changed")
	}
	if _, err := fmt.Fprintf(review, "\nHand over %d machine(s)? Type yes to confirm: ", len(send)); err != nil {
		return err
	}
	answer, err := bufio.NewReader(io.LimitReader(cmd.InOrStdin(), 100)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("reading your confirmation, nothing was changed: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "yes") {
		return errors.New("not confirmed. Nothing was changed")
	}
	return sendHandover(cmd, api.WithMinimumTimeout(handoverGroupTimeout), output.ParseFormat(format), project, send, options)
}

// selectHandoverMachines returns the machines to send and those without a delivery date. The date
// is never guessed, because the warranty starts on it.
func selectHandoverMachines(check handoverCheck, options handoverOptions) (send, skipped []handoverMachine, err error) {
	known := map[string]bool{}
	for _, machine := range check.Machines {
		id := strings.ToLower(machine.DeliverableGuid)
		if !validPublicGUID(id) || known[id] {
			return nil, nil, errors.New("unexpected machine in the handover check. Nothing was changed")
		}
		known[id] = true
	}
	for _, id := range append(append([]string{}, options.machines...), options.noSerial...) {
		if !known[strings.ToLower(id)] {
			return nil, nil, fmt.Errorf("%s is not a machine in this handover check. Nothing was changed", plainTableText(id))
		}
	}
	for _, machine := range check.Machines {
		if len(options.machines) > 0 && !containsGUID(options.machines, machine.DeliverableGuid) {
			continue
		}
		if handoverText(machine.RecordedDelivery) == "" {
			skipped = append(skipped, machine)
		} else {
			send = append(send, machine)
		}
	}
	return send, skipped, nil
}

func containsGUID(list []string, guid string) bool {
	for _, item := range list {
		if strings.EqualFold(item, guid) {
			return true
		}
	}
	return false
}

func sendHandover(cmd *cobra.Command, api *client.APIClient, style output.Format, project string, send []handoverMachine, options handoverOptions) error {
	names := map[string]string{}
	for _, machine := range send {
		names[strings.ToLower(machine.DeliverableGuid)] = machine.Description
	}
	var results []handoverOutcome
	var last handoverReply
	var lastCheck json.RawMessage
	var failure error
	for start := 0; start < len(send); start += handoverGroupSize {
		group := send[start:min(start+handoverGroupSize, len(send))]
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Sending %d to %d of %d\n", start+1, start+len(group), len(send))
		data, err := api.CallREST(cmd.Context(), http.MethodPost, handoverPath(project)+"apply", handoverBody(group, options), nil, "handover.apply")
		if err != nil {
			failure = handoverSendError(err)
			break
		}
		reply := handoverReply{}
		if json.Unmarshal(data, &reply) != nil || !reply.answers(project, group) {
			failure = errors.New("the server did not confirm this group. Run ut project handover check before you continue")
			break
		}
		var raw struct{ Check json.RawMessage }
		_ = json.Unmarshal(data, &raw)
		last, lastCheck = reply, raw.Check
		results = append(results, reply.Machines...)
	}

	blocked := 0
	for _, result := range results {
		if strings.EqualFold(result.Outcome, "blocked") {
			blocked++
		}
	}
	// Only the fresh check after the last group can say that the handover is finished.
	complete := failure == nil && last.Complete
	if style == output.FormatTable {
		if err := writeHandoverResult(cmd.OutOrStdout(), results, names, len(send), last.RemainingMachines, complete); err != nil {
			return err
		}
	} else if err := printHandoverResult(style, project, results, len(send), last.RemainingMachines, lastCheck, complete); err != nil {
		return err
	}
	if failure != nil {
		return failure
	}
	if blocked > 0 {
		return fmt.Errorf("%d machine(s) stopped and were left as they were. Settle the reasons and run this again", blocked)
	}
	return nil
}

func handoverBody(group []handoverMachine, options handoverOptions) map[string]any {
	machines := make([]map[string]any, 0, len(group))
	for _, machine := range group {
		item := map[string]any{"deliverableGuid": machine.DeliverableGuid, "reviewedDelivery": *machine.RecordedDelivery}
		if containsGUID(options.noSerial, machine.DeliverableGuid) {
			item["confirmNoSerial"] = true
		}
		// An asset that already exists gets its warranty on the warranty pages.
		if options.warrantyMonths > 0 && handoverText(machine.AssetGuid) == "" {
			item["warrantyMonths"] = options.warrantyMonths
		}
		machines = append(machines, item)
	}
	return map[string]any{"machines": machines, "createMaintenancePlans": !options.skipPlans}
}

// answers reports whether the reply covers exactly the machines that were sent.
func (r handoverReply) answers(project string, group []handoverMachine) bool {
	if !strings.EqualFold(r.ProjectGuid, project) || len(r.Machines) != len(group) {
		return false
	}
	waiting := map[string]bool{}
	for _, machine := range group {
		waiting[strings.ToLower(machine.DeliverableGuid)] = true
	}
	for _, result := range r.Machines {
		id := strings.ToLower(result.DeliverableGuid)
		if !waiting[id] || handoverOutcomeText(result.Outcome) == "" {
			return false
		}
		delete(waiting, id)
	}
	return true
}

func handoverOutcomeText(outcome string) string {
	switch strings.ToLower(outcome) {
	case "applied":
		return "Created"
	case "alreadyapplied":
		return "Already there"
	case "blocked":
		return "Stopped"
	}
	return ""
}

func handoverSendError(err error) error {
	switch status := handoverStatus(err); {
	case status == http.StatusForbidden:
		return fmt.Errorf("the server refused this group. Sign in as a person with ut login; an API key cannot do this. "+
			"You need Project.Update, Asset.Create, MaintenancePlan.Create (or --skip-maintenance-plans) and Warranty.Create for --warranty-months. Run ut project handover check to see what is saved: %w", err)
	case status >= 400 && status < 500:
		return fmt.Errorf("the server refused this group. Run ut project handover check before you continue: %w", err)
	}
	return fmt.Errorf("no answer for this group, so some of its machines may have been saved. Run this command again; repeating is safe: %w", err)
}

func handoverText(value *string) string {
	if value == nil {
		return ""
	}
	return plainTableText(strings.TrimSpace(*value))
}

func handoverOr(value *string, missing string) string {
	if text := handoverText(value); text != "" {
		return text
	}
	return missing
}

// handoverWords turns a server code such as PlanNotCreated into plain words.
func handoverWords(code string) string {
	var b strings.Builder
	for i, c := range plainTableText(code) {
		if i > 0 && unicode.IsUpper(c) {
			b.WriteByte(' ')
			c = unicode.ToLower(c)
		}
		b.WriteRune(c)
	}
	return b.String()
}

func handoverSection(kind string) string {
	if kind == "MaintenancePlans" {
		return "Planned maintenance"
	}
	return handoverWords(kind)
}

func writeHandoverCheck(dst io.Writer, check handoverCheck) error {
	complete := "no"
	if check.Complete == nil {
		complete = "unknown, this server does not report it"
	} else if *check.Complete {
		complete = "yes"
	}
	w := tabwriter.NewWriter(dst, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(w, "Preview · Project %s\nComplete: %s\n\nSECTION\tFOUND\tREADY\n", plainTableText(check.ProjectGuid), complete)
	for _, section := range check.Sections {
		if section.Observed == nil || section.Supported == nil {
			reason := "not available to you"
			if section.LimitReached {
				reason = "too many records to check"
			}
			_, _ = fmt.Fprintf(w, "%s\tunknown\t%s\n", handoverSection(section.Kind), reason)
			continue
		}
		_, _ = fmt.Fprintf(w, "%s\t%d\t%d\n", handoverSection(section.Kind), *section.Observed, *section.Supported)
	}
	if len(check.Machines) > 0 {
		_, _ = fmt.Fprint(w, "\nMACHINE\tDELIVERED\tSERIAL NUMBER\tASSET\tDELIVERABLE\n")
		for _, machine := range check.Machines {
			_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", plainTableText(machine.Description), handoverOr(machine.RecordedDelivery, "not recorded"),
				handoverOr(machine.SerialNumber, "none shown"), handoverOr(machine.AssetGuid, "none shown"), plainTableText(machine.DeliverableGuid))
		}
	}
	if len(check.Findings) > 0 {
		_, _ = fmt.Fprint(w, "\nTO SETTLE\tREASON\tBLOCKS\tRECORD\n")
		for _, finding := range check.Findings {
			blocks := "no"
			if finding.Blocking {
				blocks = "yes"
			}
			reason := handoverFindingAdvice[finding.Reason]
			if reason == "" {
				reason = handoverWords(finding.Reason)
			}
			_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", handoverSection(finding.Section), reason, blocks, handoverOr(finding.RecordGuid, "-"))
		}
	}
	return w.Flush()
}

func writeHandoverReview(dst io.Writer, send, skipped []handoverMachine, options handoverOptions) error {
	w := tabwriter.NewWriter(dst, 0, 0, 2, ' ', 0)
	if len(send) > 0 {
		_, _ = fmt.Fprint(w, "MACHINE\tDELIVERED\tSERIAL NUMBER\tASSET\tDELIVERABLE\n")
	}
	for _, machine := range send {
		serial := handoverText(machine.SerialNumber)
		if serial == "" {
			serial = "none shown"
			if containsGUID(options.noSerial, machine.DeliverableGuid) {
				serial = "none, you confirm this"
			}
		}
		asset := "created if missing"
		if handoverText(machine.AssetGuid) != "" {
			asset = "exists, adds missing links"
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", plainTableText(machine.Description), handoverText(machine.RecordedDelivery), serial, asset, plainTableText(machine.DeliverableGuid))
	}
	if len(skipped) > 0 {
		_, _ = fmt.Fprint(w, "\nNOT SENT\tREASON\tDELIVERABLE\n")
		for _, machine := range skipped {
			_, _ = fmt.Fprintf(w, "%s\t%s\t%s\n", plainTableText(machine.Description), handoverAdvice["CheckDeliveryDate"], plainTableText(machine.DeliverableGuid))
		}
	}
	if len(send) > 0 {
		_, _ = fmt.Fprintln(w)
		if options.skipPlans {
			_, _ = fmt.Fprintln(w, "Planned maintenance will not be created.")
		} else {
			_, _ = fmt.Fprintln(w, "Planned maintenance entered for these machines will be created.")
		}
		if options.warrantyMonths > 0 {
			_, _ = fmt.Fprintf(w, "New assets without a recorded warranty get %d months from delivery.\n", options.warrantyMonths)
		}
	}
	return w.Flush()
}

func (o handoverOutcome) note() string {
	if !strings.EqualFold(o.Outcome, "blocked") {
		return fmt.Sprintf("%d documents, %d spare parts, %d maintenance plans", o.DocumentsAttached, o.SparePartsLinked, o.MaintenancePlansCreated)
	}
	code := handoverText(o.Reason)
	note := handoverAdvice[code]
	if note == "" {
		note = handoverWords(code)
	}
	if note == "" {
		note = "No reason given"
	}
	if detail := handoverText(o.Detail); detail != "" {
		note += ": " + detail
	}
	return note
}

func writeHandoverResult(dst io.Writer, results []handoverOutcome, names map[string]string, sent int, remaining *int, complete bool) error {
	w := tabwriter.NewWriter(dst, 0, 0, 2, ' ', 0)
	if len(results) > 0 {
		_, _ = fmt.Fprint(w, "MACHINE\tRESULT\tDETAILS\tASSET\tDELIVERABLE\n")
	}
	for _, result := range results {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", plainTableText(names[strings.ToLower(result.DeliverableGuid)]), handoverOutcomeText(result.Outcome),
			result.note(), handoverOr(result.AssetGuid, "-"), plainTableText(result.DeliverableGuid))
	}
	if len(results) > 0 {
		_, _ = fmt.Fprintln(w)
	}
	if complete {
		_, _ = fmt.Fprintln(w, "Handover complete.")
		return w.Flush()
	}
	_, _ = fmt.Fprintf(w, "Handover is not finished. %d of %d machines answered.", len(results), sent)
	if remaining != nil {
		_, _ = fmt.Fprintf(w, " %d without an asset.", *remaining)
	}
	_, _ = fmt.Fprintln(w, " See what is left with ut project handover check.")
	return w.Flush()
}

func printHandoverResult(style output.Format, project string, results []handoverOutcome, sent int, remaining *int, check json.RawMessage, complete bool) error {
	machines := make([]map[string]any, 0, len(results))
	for _, r := range results {
		machines = append(machines, map[string]any{"deliverableGuid": r.DeliverableGuid, "outcome": r.Outcome, "reason": r.Reason, "detail": r.Detail,
			"assetGuid": r.AssetGuid, "documentsAttached": r.DocumentsAttached, "sparePartsLinked": r.SparePartsLinked, "maintenancePlansCreated": r.MaintenancePlansCreated})
	}
	data, err := json.Marshal(map[string]any{"projectGuid": project, "complete": complete, "requested": sent,
		"remainingMachines": remaining, "machines": machines, "check": check})
	if err != nil {
		return err
	}
	return output.Print(style, data)
}
