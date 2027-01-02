package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
)

const (
	vesselPackBatchSize     = 50
	vesselPackMaxOperations = 5000
	// A repeat that brings nothing new counts against this limit; progress resets it.
	vesselPackMaxIdleRepeats = 5
	// The server prepares for up to 60 seconds before it answers.
	vesselPackTimeout = 150 * time.Second
)

// Only a new departure needs the Preview. Packs already taken stay manageable after it is switched off.
const (
	vesselDepartureHint = "A new departure needs the Preview to be on for your company and your user, and the right permissions. " +
		"When the Preview was just turned on, keep the --operation-guid and try again later. " +
		"A pack that is already Preparing stays locked until it is released or, within about a day, cancelled by itself: find it with vessel pack list, and free it with vessel pack release"
	vesselPackHint = "Packs already taken stay available when the Preview is switched off. Check that the pack belongs to the selected company, " +
		"that you have the permission, and for signed and content that you took the pack and it is still Aboard"
)

// vesselDepartureOff lists refusals after which a departure holds no work: it never started, or the
// server cancelled it while it was Preparing. Its operation GUID cannot be used again.
var vesselDepartureOff = []string{
	"vessel-pack.cancelled", "vessel-pack.offline-disabled", "vessel-pack.return-in-past", "vessel-pack.return-beyond-policy",
	"vessel-pack.workorder-not-available", "vessel-pack.workorder-closed", "vessel-pack.workorder-incomplete",
	"vessel-pack.timer-running", "vessel-pack.too-large", "vessel-pack.scope-too-large",
}

// vesselPackRepeatDelay is the pause between repeats of one request. Tests shorten it.
var vesselPackRepeatDelay = 2 * time.Second

func init() {
	pack := []ArgDef{{Name: "packGuid", Description: "GUID of the pack", Required: true, Type: "non-empty-uuid"}}
	connector := func(required bool, query string) FlagDef {
		return FlagDef{Name: "connector-guid", BodyName: "connectorGuid", QueryName: query, Description: "GUID of the vessel's connector", Required: required, Type: "non-empty-uuid"}
	}
	actions := []Action{
		{
			Name: "list", Description: "Preview: packs with contact and crew state, newest first, 25 at a time (EdgeConnector.View)",
			ToolName: "UteamupVesselPacksList", HTTPMethod: "GET", UseDomainBasePath: true,
			Flags: []FlagDef{connector(false, "connectorGuid"),
				{Name: "after", QueryName: "after", Description: "Continue after this pack GUID (nextAfter of the previous page)", Type: "non-empty-uuid"}},
			Table: output.PrintVesselPacks,
		},
		{
			Name: "get", Description: "Preview: one pack and the work orders in it that you may see (EdgeConnector.View)",
			ToolName: "UteamupVesselPackGet", HTTPMethod: "GET", RESTPath: "{packGuid}", Args: pack, Table: output.PrintVesselPack,
		},
		{
			Name: "candidates", Description: "Preview: open work the vessel can take, and the latest return date allowed (EdgeConnector.Operate)",
			ToolName: "VesselPackCandidates", HTTPMethod: "GET", RESTPath: "candidates", HumanOnly: true,
			Flags: []FlagDef{connector(true, "connectorGuid"),
				{Name: "return-at", QueryName: "returnAtUtc", Description: "Planned return with time zone, e.g. 2027-02-01T08:00:00Z", Type: "string"}},
			Prepare: func(cmd *cobra.Command, _ map[string]any) error { return checkInstantFlag(cmd, "return-at") },
			Table:   output.PrintVesselCandidates,
		},
		{
			Name: "create", Description: "Preview: take a signed work pack to sea and lock its work orders ashore. The server waits 15 minutes before it signs; run it again with the same --operation-guid after that, until the pack is Aboard (EdgeConnector.Operate)",
			ToolName: "VesselPackIssue", HTTPMethod: "POST", UseDomainBasePath: true, HumanOnly: true, MinimumTimeout: vesselPackTimeout,
			Flags: []FlagDef{connector(true, ""),
				{Name: "planned-return-at", BodyName: "plannedReturnAt", Description: "Planned return with time zone, e.g. 2027-02-01T08:00:00Z", Required: true, Type: "string"},
				{Name: "workorder-guid", BodyName: "workorderGuids", Description: "Work order GUID from candidates; repeat or separate with commas (at most 100)", Required: true, Type: "stringSlice", MaxItems: 100},
				{Name: "voyage-label", BodyName: "voyageLabel", Description: "Voyage name shown ashore (at most 200 characters)", Type: "string"},
				{Name: "operation-guid", BodyName: "operationGuid", Description: "Identity of this departure; generated and printed when left out. Reuse it with the same values to continue", Type: "non-empty-uuid"},
			},
			Prepare: prepareVesselPackCreate, Send: sendVesselPackCreate, Table: output.PrintVesselPack,
		},
		{
			Name: "signed", Description: "Preview: the signed manifest of a pack you took, with its expiry and what it leaves out. This command does not verify the signature; use verify (EdgeConnector.Operate)",
			ToolName: "VesselPackSigned", HTTPMethod: "GET", RESTPath: "{packGuid}/signed", Args: pack, HumanOnly: true, Table: output.PrintVesselSigned,
		},
		{
			Name: "verify", Description: "Preview: check the signature of a pack you took, then save and check every work order, drawing, manual and photo it names. Run it before departure; it fails when a file or other information is missing (EdgeConnector.Operate, Document.View)",
			ToolName: "VesselPackVerify", HTTPMethod: "GET", RESTPath: "{packGuid}/signed", Args: pack, HumanOnly: true, MinimumTimeout: vesselPackTimeout,
			Flags:   []FlagDef{{Name: "output-dir", Description: "Existing folder. The files are saved in a new folder inside it when all of them have been checked", Required: true, Type: "string"}},
			Collect: verifyVesselPack, Table: output.PrintVesselVerified,
		},
		{
			Name: "content", Description: "Preview: save the exact prepared content of one work order; drawings, manuals and photos are not in it, so use verify before departure (EdgeConnector.Operate)",
			ToolName: "VesselPackContent", HTTPMethod: "GET", RESTPath: "{packGuid}/workorders/{workorderGuid}/content", HumanOnly: true,
			Args:                 append(append([]ArgDef{}, pack...), ArgDef{Name: "workorderGuid", Description: "GUID of a work order in the pack", Required: true, Type: "non-empty-uuid"}),
			Flags:                []FlagDef{{Name: "output-file", Description: "File to write (default vessel-pack-<workorderGuid>.json)", Type: "string"}},
			DownloadResponseBody: true, DownloadOutputFlag: "output-file", DownloadDefaultName: "vessel-pack-{workorderGuid}.json",
		},
		{
			Name: "contact", Description: "Preview: record that the ship has contact, and optionally who is aboard (EdgeConnector.Operate)",
			ToolName: "VesselPackContact", HTTPMethod: "POST", RESTPath: "{packGuid}/contact", Args: pack, HumanOnly: true,
			Flags: []FlagDef{
				{Name: "crew-user-guid", BodyName: "crewAboardUserGuids", Description: "Everyone aboard now; repeat or separate with commas (at most 200). Leave out when the crew was not reported", Type: "stringSlice", MaxItems: 200},
				{Name: "nobody-aboard", Description: "Report that nobody is aboard", Type: "bool", LocalOnly: true},
			},
			Prepare: prepareVesselPackContact, Table: output.PrintVesselPack, SensitiveBodyFields: []string{"crewAboardUserGuids"},
		},
		{
			Name: "return", Description: "Preview: send back changes made aboard, 50 at a time, and close the pack with --final. Safe to repeat with the same file (EdgeConnector.Operate)",
			ToolName: "VesselPackReturn", HTTPMethod: "POST", RESTPath: "{packGuid}/return", Args: pack, HumanOnly: true, MinimumTimeout: vesselPackTimeout,
			Flags: []FlagDef{
				{Name: "operations-file", BodyName: "operations", Description: "JSON file with a list of changes in the order they were made (at most 5000). Give each change its own new random operationGuid, keep it on every retry, and upload photos as documents first", Type: "string", JSONFile: true},
				{Name: "final", BodyName: "final", Description: "Close the pack and unlock the work ashore; needs --declared-operation-count", Type: "bool"},
				{Name: "declared-operation-count", BodyName: "declaredOperationCount", Description: "With --final: how many changes the ship holds in total", Type: "int"},
				{Name: "accept-unapplied", BodyName: "acceptUnappliedOperationGuids", Description: "With --final: operation GUID you reviewed and accept will not be entered; repeat or separate with commas", Type: "stringSlice", MaxItems: vesselPackMaxOperations},
			},
			Prepare: prepareVesselPackReturn, Send: sendVesselPackReturn, Table: output.PrintVesselReceipt, SensitiveBodyFields: []string{"operations"},
		},
		{
			Name: "receipt", Description: "Preview: what came back and what a person must still enter by hand (EdgeConnector.View)",
			ToolName: "VesselPackReceipt", HTTPMethod: "GET", RESTPath: "{packGuid}/receipt", Args: pack, Table: output.PrintVesselReceipt,
		},
		{
			Name: "release", Description: "Preview: unlock the work ashore without a return, for example after the ship's device was lost or when a Preparing pack cannot be finished (EdgeConnector.Manage)",
			ToolName: "VesselPackRelease", HTTPMethod: "POST", RESTPath: "{packGuid}/release", Args: pack, HumanOnly: true,
			Flags: []FlagDef{
				{Name: "reason", BodyName: "reason", Description: "Why, kept on the pack (5 to 1000 characters)", Required: true, Type: "string"},
				{Name: "confirm", Description: "Confirm that later changes from the ship will not be entered automatically", Required: true, Type: "bool", MustBeTrue: true, LocalOnly: true},
			},
			Table: output.PrintVesselPack, SensitiveBodyFields: []string{"reason"},
		},
	}
	for i := range actions {
		actions[i].Group = "pack"
		actions[i].RejectExtraArgs = true
		// Packs name the crew, so they are never copied to the automatic export folder.
		actions[i].DisableResponseExport = true
		actions[i].DeniedHint = vesselPackHint
		if actions[i].Name == "create" || actions[i].Name == "candidates" {
			actions[i].DeniedHint = vesselDepartureHint
		}
	}
	Register(&Domain{
		Name:        "vessel",
		Description: "Preview: signed work packs for ships that work without contact",
		APIPath:     "/api/v1/vessel-packs",
		Actions:     actions,
	})
}

func prepareVesselPackCreate(cmd *cobra.Command, body map[string]any) error {
	if err := checkInstantFlag(cmd, "planned-return-at"); err != nil {
		return err
	}
	if _, err := cleanGUIDList(cmd, body, "workorder-guid", "workorderGuids"); err != nil {
		return err
	}
	if body["operationGuid"] == nil {
		generated, err := newRequestGUID()
		if err != nil {
			return fmt.Errorf("generate --operation-guid: %w", err)
		}
		body["operationGuid"] = generated
	}
	// Printed before sending: after a lost answer it is the only way back to the same departure.
	fmt.Fprintf(cmd.ErrOrStderr(), "Departure --operation-guid %s; use it again with the same values to continue.\n", body["operationGuid"])
	return nil
}

// sendVesselPackCreate repeats one unchanged request while the server is still preparing the pack.
// It stops at once when the server says it cannot sign yet, instead of blocking for 15 minutes.
func sendVesselPackCreate(cmd *cobra.Command, body map[string]any, send requestSender) (json.RawMessage, error) {
	var last json.RawMessage
	packGUID, prepared, idle := "", -1, 0
	for {
		result, err := send(body)
		if err != nil {
			idle++
			var refusal *clierrors.APIError
			if errors.As(err, &refusal) && refusal.StatusCode < 500 && !client.IsRetryable(err) {
				code := apiErrorCode(refusal)
				if containsExact(vesselDepartureOff, code) {
					// The last answer said the work was locked, so it is no longer worth showing.
					return nil, fmt.Errorf("there is no departure and it holds no work; correct the cause and start again with a new --operation-guid: %w", err)
				}
				if code == keyReusedCode {
					return last, fmt.Errorf("--operation-guid %s already belongs to a departure with other values or by another person, so this request confirms nothing. "+
						"Find that departure with vessel pack list. Repeat its original values to continue it; only a different departure needs a new --operation-guid: %w", body["operationGuid"], err)
				}
				if last == nil && code == "vessel-pack.changed" {
					return nil, fmt.Errorf("someone ashore is probably saving this work, and this request locked nothing; try again shortly with --operation-guid %s and the same values: %w", body["operationGuid"], err)
				}
				if last != nil {
					return last, fmt.Errorf("the pack was not prepared and its work may still be locked; try again later with --operation-guid %s and the same values, or check it with vessel pack get %s and free it with vessel pack release %s --reason \"...\" --confirm: %w", body["operationGuid"], packGUID, packGUID, err)
				}
				return nil, err
			}
			if !vesselRepeatable(err) || idle >= vesselPackMaxIdleRepeats {
				return last, fmt.Errorf("the pack is not confirmed aboard, so the ship must not depart with it; continue later with --operation-guid %s and the same values: %w", body["operationGuid"], err)
			}
			time.Sleep(vesselPackRepeatDelay)
			continue
		}
		var pack struct {
			PackGUID         string     `json:"packGuid"`
			State            string     `json:"state"`
			WorkorderCount   int        `json:"workorderCount"`
			PreparedCount    int        `json:"preparedCount"`
			SigningNotBefore *time.Time `json:"signingNotBefore"`
		}
		if err := json.Unmarshal(result, &pack); err != nil {
			return nil, fmt.Errorf("reading the pack: %w", err)
		}
		last, packGUID = result, pack.PackGUID
		if pack.State == "Aboard" {
			return result, nil
		}
		if pack.State != "Preparing" {
			return result, fmt.Errorf("the pack is %s, not aboard", pack.State)
		}
		if pack.SigningNotBefore != nil && time.Now().Before(*pack.SigningNotBefore) {
			return result, fmt.Errorf("the work is locked, but the pack cannot be signed before %s and the ship must not depart yet; run the command again after that with --operation-guid %s and the same values",
				pack.SigningNotBefore.UTC().Format(time.RFC3339), body["operationGuid"])
		}
		if pack.PreparedCount > prepared {
			prepared, idle = pack.PreparedCount, 0
		} else {
			idle++
		}
		if idle >= vesselPackMaxIdleRepeats {
			return result, fmt.Errorf("the pack is still being prepared and its work is locked; continue with --operation-guid %s and the same values, or free the work with vessel pack release %s --reason \"...\" --confirm", body["operationGuid"], packGUID)
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Preparing: %d of %d work orders ready.\n", pack.PreparedCount, pack.WorkorderCount)
		time.Sleep(vesselPackRepeatDelay)
	}
}

func prepareVesselPackContact(cmd *cobra.Command, body map[string]any) error {
	nobody, _ := cmd.Flags().GetBool("nobody-aboard")
	crew, err := cleanGUIDList(cmd, body, "crew-user-guid", "crewAboardUserGuids")
	if err != nil {
		return err
	}
	// The API reads an empty list as nobody aboard, so it is never sent by accident.
	if cmd.Flags().Changed("crew-user-guid") && len(crew) == 0 {
		return fmt.Errorf("--crew-user-guid cannot be empty; use --nobody-aboard when nobody is aboard")
	}
	if nobody && len(crew) > 0 {
		return fmt.Errorf("use either --crew-user-guid or --nobody-aboard")
	}
	if nobody {
		body["crewAboardUserGuids"] = []string{}
		return nil
	}
	return sendsField("crewAboardUserGuids")(cmd, body)
}

func prepareVesselPackReturn(cmd *cobra.Command, body map[string]any) error {
	final, _ := cmd.Flags().GetBool("final")
	declared := cmd.Flags().Changed("declared-operation-count")
	if final != declared {
		return fmt.Errorf("--final and --declared-operation-count must be used together")
	}
	if count, _ := cmd.Flags().GetInt("declared-operation-count"); count < 0 || count > vesselPackMaxOperations {
		return fmt.Errorf("invalid --declared-operation-count: must be between 0 and %d", vesselPackMaxOperations)
	}
	if !final && cmd.Flags().Changed("accept-unapplied") {
		return fmt.Errorf("--accept-unapplied needs --final")
	}
	if _, err := cleanGUIDList(cmd, body, "accept-unapplied", "acceptUnappliedOperationGuids"); err != nil {
		return err
	}
	if !cmd.Flags().Changed("operations-file") {
		if !final {
			return fmt.Errorf("give --operations-file, --final or both")
		}
		body["operations"] = []any{}
		return nil
	}
	operations, ok := body["operations"].([]any)
	if !ok || len(operations) == 0 {
		return fmt.Errorf("--operations-file must contain a list with at least one change")
	}
	if len(operations) > vesselPackMaxOperations {
		return fmt.Errorf("--operations-file has %d changes; a pack holds at most %d", len(operations), vesselPackMaxOperations)
	}
	seen := make(map[string]bool, len(operations))
	for index, operation := range operations {
		guid, err := checkVesselOperation(operation)
		if err != nil {
			return fmt.Errorf("--operations-file change %d: %w", index+1, err)
		}
		if seen[guid] {
			return fmt.Errorf("--operations-file change %d: operationGuid is used twice", index+1)
		}
		seen[guid] = true
	}
	return nil
}

var vesselOperationParts = []string{"task", "checklist", "completion"}

// checkVesselOperation finds what the API would refuse for a whole batch, before the first batch is sent.
func checkVesselOperation(value any) (string, error) {
	operation, ok := value.(map[string]any)
	if !ok {
		return "", fmt.Errorf("must be an object")
	}
	for key := range operation {
		if !containsExact([]string{"operationGuid", "workorderGuid", "kind", "capturedAt", "task", "checklist", "completion"}, key) {
			return "", fmt.Errorf("unknown field %q", key)
		}
	}
	for _, field := range []string{"operationGuid", "workorderGuid"} {
		if guid, _ := operation[field].(string); !uuidValuePattern.MatchString(guid) || guid == emptyUUIDValue {
			return "", fmt.Errorf("%s must be a non-empty GUID", field)
		}
	}
	kind, _ := operation["kind"].(string)
	if !containsExact(vesselOperationParts, kind) {
		return "", fmt.Errorf("kind must be one of %s", strings.Join(vesselOperationParts, ", "))
	}
	for _, part := range vesselOperationParts {
		if (operation[part] != nil) != (part == kind) {
			return "", fmt.Errorf("fill exactly the %q part for kind %q", kind, kind)
		}
	}
	captured, _ := operation["capturedAt"].(string)
	if _, err := time.Parse(time.RFC3339, captured); err != nil {
		return "", fmt.Errorf("capturedAt needs a date, time and time zone, e.g. 2027-01-20T14:30:00Z")
	}
	return strings.ToLower(operation["operationGuid"].(string)), nil
}

type vesselOperationState struct {
	OperationGUID string  `json:"operationGuid"`
	State         string  `json:"state"`
	Code          *string `json:"code"`
}

// keyReusedCode means that an operation GUID belongs to another request. As a 409 it refuses the
// whole request; on one change in a receipt the server kept that change for a person. Neither
// confirms that anything was entered, and sending it again never helps.
const keyReusedCode = "idempotency.key-reused"

// errVesselReceipt marks an answer that does not match what was sent. It confirms nothing.
var errVesselReceipt = errors.New("the server's answer does not match what was sent")

// checkVesselReceipt compares a receipt with its batch, whatever order the server answers in.
func checkVesselReceipt(packGUID string, operations []any, receipt map[string]json.RawMessage, states []vesselOperationState) error {
	var answered string
	if json.Unmarshal(receipt["packGuid"], &answered) != nil || !strings.EqualFold(answered, packGUID) {
		return fmt.Errorf("%w: it is for another pack", errVesselReceipt)
	}
	waiting := make(map[string]bool, len(operations))
	for _, operation := range operations {
		fields, _ := operation.(map[string]any)
		guid, _ := fields["operationGuid"].(string)
		waiting[strings.ToLower(guid)] = true
	}
	for _, state := range states {
		guid := strings.ToLower(state.OperationGUID)
		if !waiting[guid] {
			return fmt.Errorf("%w: it names a change twice or one that was not sent", errVesselReceipt)
		}
		delete(waiting, guid)
		if !containsExact([]string{"Applying", "Applied", "NeedsReview", "AcceptedUnapplied"}, state.State) {
			return fmt.Errorf("%w: it has an unknown state", errVesselReceipt)
		}
	}
	if len(waiting) > 0 {
		return fmt.Errorf("%w: %d of %d changes are missing from it", errVesselReceipt, len(waiting), len(operations))
	}
	return nil
}

// vesselBatchError says what to do about a batch that is not confirmed.
func vesselBatchError(err error, first, last, total int, packGUID string) error {
	var refusal *clierrors.APIError
	switch {
	case errors.As(err, &refusal) && apiErrorCode(refusal) == keyReusedCode:
		return fmt.Errorf("changes %d to %d of %d were refused together and none of them was entered by this request: an operationGuid among them already belongs to other content or another pack. "+
			"Sending the same file again does not help. Compare the file with vessel pack receipt %s. If a change was edited after it was sent, put its original content back. "+
			"Only a change that was never entered may get a new random operationGuid. The pack was not closed: %w", first, last, total, packGUID, err)
	case errors.As(err, &refusal) && apiErrorCode(refusal) == "vessel-pack.closed":
		return fmt.Errorf("changes %d to %d of %d were refused because the pack is already closed and unlocking may have occurred; do not send again—preserve your file and check vessel pack get %s and vessel pack receipt %s: %w", first, last, total, packGUID, packGUID, err)
	case errors.Is(err, errVesselReceipt):
		return fmt.Errorf("changes %d to %d of %d are not confirmed and the pack was not closed; check vessel pack receipt %s before you continue: %w", first, last, total, packGUID, err)
	}
	return fmt.Errorf("changes %d to %d of %d are not confirmed; run the same command again with the same file: %w", first, last, total, err)
}

// sendVesselPackReturn sends the changes in order and closes the pack only when every one is settled.
// Each change keeps its identity, so running the same command again never enters it twice.
func sendVesselPackReturn(cmd *cobra.Command, body map[string]any, send requestSender) (json.RawMessage, error) {
	operations, _ := body["operations"].([]any)
	final, _ := body["final"].(bool)
	packGUID := cmd.Flags().Arg(0)
	accepted := map[string]bool{}
	guids, _ := body["acceptUnappliedOperationGuids"].([]string)
	for _, guid := range guids {
		accepted[strings.ToLower(guid)] = true
	}

	var receipt map[string]json.RawMessage
	results := []json.RawMessage{}
	merged := func() json.RawMessage {
		if receipt == nil {
			return nil
		}
		receipt["operations"], _ = json.Marshal(results)
		data, _ := json.Marshal(receipt)
		return data
	}
	review, reused, unsettled, closedLate := 0, 0, 0, 0
	for start := 0; start < len(operations); start += vesselPackBatchSize {
		end := min(start+vesselPackBatchSize, len(operations))
		next, batch, states, err := sendVesselBatch(packGUID, operations[start:end], send)
		if next != nil {
			receipt = next
			results = append(results, batch...)
		}
		if err != nil {
			return merged(), vesselBatchError(err, start+1, end, len(operations), packGUID)
		}
		for _, state := range states {
			switch {
			case state.State == "Applying":
				unsettled++
			case state.State == "NeedsReview" && state.Code != nil && *state.Code == "vessel-pack.closed":
				closedLate++
			case state.State == "NeedsReview" && !accepted[strings.ToLower(state.OperationGUID)]:
				if state.Code != nil && *state.Code == keyReusedCode {
					reused++
				} else {
					review++
				}
			}
		}
		if len(operations) > vesselPackBatchSize {
			fmt.Fprintf(cmd.ErrOrStderr(), "Sent %d of %d changes.\n", end, len(operations))
		}
	}
	closing := ""
	if final {
		closing = " The pack was not closed."
	}
	if unsettled > 0 {
		return merged(), fmt.Errorf("%d changes are still being entered; run the same command again with the same file.%s", unsettled, closing)
	}
	if closedLate > 0 {
		return merged(), fmt.Errorf("%d changes arrived after the pack was already closed (vessel-pack.closed); unlocking may have occurred. Keep the file, check vessel pack get %s and vessel pack receipt %s, and review late changes by hand.%s",
			closedLate, packGUID, packGUID, closing)
	}
	if reused > 0 {
		others := ""
		if review > 0 {
			others = fmt.Sprintf(" %d other changes also need a person.", review)
		}
		return merged(), fmt.Errorf("%d changes were kept but not entered, because their operationGuid already belongs to another request (%s). Sending them again does not help. "+
			"A person must check each one, enter it by hand if it is missing, and then name it with --accept-unapplied.%s%s", reused, keyReusedCode, others, closing)
	}
	if review > 0 {
		return merged(), fmt.Errorf("%d changes need a person. Fix the cause and send the same file again, or enter them by hand and name each one with --accept-unapplied.%s", review, closing)
	}
	if !final {
		return merged(), nil
	}
	request := map[string]any{"operations": []any{}, "final": true, "declaredOperationCount": body["declaredOperationCount"]}
	if len(guids) > 0 {
		request["acceptUnappliedOperationGuids"] = guids
	}
	closed, err := repeatVesselRequest(request, send)
	if err != nil {
		return merged(), fmt.Errorf("the pack is not confirmed closed: %w", err)
	}
	var last map[string]json.RawMessage
	var answer struct {
		PackGUID          string            `json:"packGuid"`
		State             string            `json:"state"`
		Count             *int              `json:"operationCount"`
		Applied           *int              `json:"applied"`
		AcceptedUnapplied *int              `json:"acceptedUnapplied"`
		NeedsReview       *int              `json:"needsReview"`
		Operations        []json.RawMessage `json:"operations"`
	}
	if json.Unmarshal(closed, &last) != nil || json.Unmarshal(closed, &answer) != nil ||
		!strings.EqualFold(answer.PackGUID, packGUID) || answer.State != "Returned" ||
		answer.Count == nil || *answer.Count < 0 || fmt.Sprint(*answer.Count) != fmt.Sprint(body["declaredOperationCount"]) ||
		answer.Applied == nil || *answer.Applied < 0 ||
		answer.AcceptedUnapplied == nil || *answer.AcceptedUnapplied < 0 ||
		answer.NeedsReview == nil || *answer.NeedsReview != 0 ||
		*answer.Applied+*answer.AcceptedUnapplied != *answer.Count {
		return merged(), fmt.Errorf("the pack is not confirmed closed; check vessel pack receipt %s: %w", packGUID, errVesselReceipt)
	}
	return closed, nil
}

// sendVesselBatch repeats one batch while the connection fails or the server has not settled it.
func sendVesselBatch(packGUID string, operations []any, send requestSender) (map[string]json.RawMessage, []json.RawMessage, []vesselOperationState, error) {
	for attempt := 1; ; attempt++ {
		data, err := repeatVesselRequest(map[string]any{"operations": operations, "final": false}, send)
		if err != nil {
			return nil, nil, nil, err
		}
		var receipt map[string]json.RawMessage
		var results []json.RawMessage
		var states []vesselOperationState
		if json.Unmarshal(data, &receipt) != nil || json.Unmarshal(receipt["operations"], &results) != nil || json.Unmarshal(receipt["operations"], &states) != nil {
			return nil, nil, nil, fmt.Errorf("%w: it cannot be read", errVesselReceipt)
		}
		// A wrong receipt is not passed on: it must not look like a result.
		if err := checkVesselReceipt(packGUID, operations, receipt, states); err != nil {
			return nil, nil, nil, err
		}
		settled := true
		for _, state := range states {
			settled = settled && state.State != "Applying"
		}
		if settled || attempt >= vesselPackMaxIdleRepeats {
			return receipt, results, states, nil
		}
		time.Sleep(vesselPackRepeatDelay)
	}
}

// vesselRepeatable leaves out every 503: the server asked for a pause, not for the same request again.
func vesselRepeatable(err error) bool {
	var refusal *clierrors.APIError
	if errors.As(err, &refusal) && refusal.StatusCode == http.StatusServiceUnavailable {
		return false
	}
	return client.IsRetryable(err)
}

// repeatVesselRequest is safe because the API recognises a repeated return.
func repeatVesselRequest(body map[string]any, send requestSender) (json.RawMessage, error) {
	for attempt := 1; ; attempt++ {
		data, err := send(body)
		if err == nil || !vesselRepeatable(err) || attempt >= vesselPackMaxIdleRepeats {
			return data, err
		}
		time.Sleep(vesselPackRepeatDelay)
	}
}

// checkInstantFlag requires a time zone, so a return date never depends on where the command runs.
func checkInstantFlag(cmd *cobra.Command, name string) error {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	value, _ := cmd.Flags().GetString(name)
	if _, err := time.Parse(time.RFC3339, value); err != nil {
		return fmt.Errorf("invalid --%s: needs a date, time and time zone, e.g. 2027-02-01T08:00:00Z", name)
	}
	return nil
}

func cleanGUIDList(cmd *cobra.Command, body map[string]any, flag, field string) ([]string, error) {
	if !cmd.Flags().Changed(flag) {
		return nil, nil
	}
	values, _ := cmd.Flags().GetStringSlice(flag)
	clean := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if !uuidValuePattern.MatchString(value) || value == emptyUUIDValue {
			return nil, fmt.Errorf("invalid --%s: every value must be a non-empty GUID", flag)
		}
		clean = append(clean, value)
	}
	body[field] = clean
	return clean, nil
}
