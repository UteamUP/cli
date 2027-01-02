package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/registry"
)

const (
	workdayPath     = "/api/upmateassistant/workday"
	workdayMaxFiles = 5
	workdayMaxText  = 2000
)

var workdayReceiptNumber = regexp.MustCompile(`^WD-[0-9A-F]{8}-[0-9A-F]{4}$`)

// workdayInteractive reports whether a person can answer a question. Pipes, scripts and CI never get one.
var workdayInteractive = func(cmd *cobra.Command) bool {
	in, ok := cmd.InOrStdin().(*os.File)
	return ok && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

// workdayApprover reports whether a person at a real terminal can approve a change. Redirected output counts
// as a script here. The server still decides: it accepts only that person's own fresh proof.
var workdayApprover = func(cmd *cobra.Command) bool {
	out, ok := cmd.OutOrStdout().(*os.File)
	return ok && term.IsTerminal(int(out.Fd())) && workdayInteractive(cmd) && !automatedRun()
}

// workdayPrompt reads the hidden proof.
var workdayPrompt = terminalStepUpPrompt

// automatedRun recognises CI and assistants that run commands in a terminal of their own.
func automatedRun() bool {
	for _, name := range []string{"CI", "AI_AGENT", "CLAUDECODE", "CODEX_SANDBOX", "CODEX_THREAD_ID", "CURSOR_AGENT", "GEMINI_CLI", "PAPERCLIP_RUN_ID"} {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

type workdayOrder struct {
	WorkorderGuid, Number, Name string
	DueDate                     *time.Time
}

type workdayChange struct {
	Action, Note, AudioFileGuid, Reverses string
	ReportedMinutes                       *int
	DocumentGuids                         []string
	Credits                               int
}

type workdayReceipt struct {
	ReceiptGuid, ReceiptNumber, CompanyGuid, CompanyName string
	Order                                                workdayOrder
	Change                                               workdayChange
	Reversible                                           bool
	UndoUnavailableReason                                string
}

type workdayTime struct {
	StartTime       time.Time
	DurationMinutes int
	Open            bool
}

type workdayPart struct {
	Name            string
	PlannedQuantity float64
}

// workdayItem keeps nil apart from empty: a missing collection is restricted, an empty one has no rows.
type workdayItem struct {
	Order   workdayOrder
	Time    []workdayTime
	Parts   []workdayPart
	Missing []string
}

type workdayResult struct {
	Code, Message, CompanyGuid, CompanyName, ProposalGuid string
	Items                                                 []workdayItem
	Choices                                               []workdayOrder
	Order                                                 *workdayOrder
	Change                                                *workdayChange
	Missing                                               []string
	ExpiresAtUtc                                          *time.Time
	Receipt                                               *workdayReceipt
	More                                                  bool

	raw json.RawMessage
}

// workdayRun is one command: one company, one output style and at most one person answering.
type workdayRun struct {
	cmd     *cobra.Command
	api     *client.APIClient
	style   string
	actor   string
	company string
	ask     bool
	in      *bufio.Reader
	carry   string // request GUID kept while the person chooses a work order
}

// newWorkdayCommands returns the commands that sit beside the older `ut upmate` actions.
func newWorkdayCommands(factory func() (*client.APIClient, error), format *string) []*cobra.Command {
	return []*cobra.Command{
		newWorkdayTodayCmd(factory, format), newWorkdayPreviewCmd(factory, format),
		newWorkdayApplyCmd(factory, format), newWorkdayUndoCmd(factory, format),
	}
}

const workdayCompanyHelp = "Company name or GUID. Asked for when you belong to more than one"

func newWorkdayTodayCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var company string
	cmd := &cobra.Command{
		Use: "today", Args: cobra.NoArgs,
		Short: "Show my work orders, time, parts and what is missing today",
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := startWorkday(cmd, factory, *format, company, false)
			if err != nil {
				return err
			}
			result, err := r.today()
			if err != nil {
				return err
			}
			return r.finish(result, "today")
		},
	}
	cmd.Flags().StringVar(&company, "company", "", "Company name or GUID (default: the active company)")
	return cmd
}

type workdayPreviewInput struct {
	company, workorder, request, audio string
	documents, files                   []string
	dryRun                             bool
}

func newWorkdayPreviewCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var input workdayPreviewInput
	cmd := &cobra.Command{
		Use: "preview [sentence]", Args: cobra.MaximumNArgs(1),
		Short: "Prepare a note or a close-out for your approval. Saves nothing on the work order",
		Long: `Say what you did. UPMate finds the work order and shows the exact change.
Nothing is saved on the work order until a signed-in person approves the change.

Several matches are listed for you to choose from. The first match is never picked for you.
A script has to name the work order with --workorder.

Files are evidence only. --file uploads them to Documents after the work order is known.
--audio takes a recording that UteamUP has already stored and transcribed.

Examples:
  ut upmate preview "Finished WO-42 in 30 min"
  ut upmate preview "Checked the seal" --workorder WO-42 --file seal.jpg
  ut upmate preview "Finished WO-42" --dry-run`,
		RunE: func(cmd *cobra.Command, args []string) error {
			text := ""
			if len(args) > 0 {
				text = strings.TrimSpace(args[0])
			}
			files, err := input.validate(text)
			if err != nil {
				return err
			}
			r, err := startWorkday(cmd, factory, *format, input.company, true)
			if err != nil {
				return err
			}
			result, err := r.preview(text, input, files)
			if err != nil {
				return err
			}
			return r.finish(result, "preview")
		},
	}
	cmd.Flags().StringVar(&input.company, "company", "", workdayCompanyHelp)
	cmd.Flags().StringVarP(&input.workorder, "workorder", "w", "", "Work order number or GUID")
	cmd.Flags().StringArrayVarP(&input.files, "file", "f", nil, "Photo or document to upload as evidence (repeatable)")
	cmd.Flags().StringArrayVar(&input.documents, "document", nil, "GUID of a document you already uploaded (repeatable)")
	cmd.Flags().StringVar(&input.audio, "audio", "", "GUID of a stored recording with a finished transcript")
	cmd.Flags().StringVar(&input.request, "request", "", "Your own request GUID, for scripts that repeat a call")
	cmd.Flags().BoolVar(&input.dryRun, "dry-run", false, "Show the change only. Stores no proposal and uploads no files")
	return cmd
}

func (input workdayPreviewInput) validate(text string) ([]workdayFile, error) {
	if len(utf16.Encode([]rune(text))) > workdayMaxText || strings.ContainsAny(text, "<>\x00") {
		return nil, errors.New("use plain text of at most 2000 characters, without < or >")
	}
	if text == "" && len(input.files) == 0 && len(input.documents) == 0 && input.audio == "" {
		return nil, errors.New(`say what you did, for example ut upmate preview "Finished WO-42 in 30 min"`)
	}
	if strings.ContainsAny(input.workorder, " \t\r\n<>") {
		return nil, errors.New("--workorder takes one work order number or GUID")
	}
	if len(input.files)+len(input.documents) > workdayMaxFiles {
		return nil, fmt.Errorf("attach at most %d files", workdayMaxFiles)
	}
	if input.audio != "" && !validPublicGUID(input.audio) || input.request != "" && !validPublicGUID(input.request) {
		return nil, errors.New("--audio and --request take a GUID")
	}
	seen := map[string]bool{}
	for _, id := range input.documents {
		if id = strings.ToLower(id); !validPublicGUID(id) || seen[id] {
			return nil, errors.New("--document takes different document GUIDs")
		}
		seen[id] = true
	}
	return readWorkdayFiles(input.files)
}

func newWorkdayApplyCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var company, request string
	var dryRun bool
	cmd := &cobra.Command{
		Use: "apply [work order or proposal]", Args: cobra.MaximumNArgs(1),
		Short: "Review, approve and save a prepared change",
		Long: `Shows the change again. If it is waiting for approval and you are signed in at a terminal,
you are asked whether to approve and save it. The default is no. You then confirm it is you with your
password and authenticator code, or with a code sent to your email. You get one attempt.

API keys, scripts, pipes, redirected output, assistants and --dry-run are never asked. For them an
unapproved change is not saved and the command fails. A change that is already approved is saved.

It is safe to repeat after a lost connection. You get the original receipt.

Examples:
  ut upmate apply                 # the one change that is waiting
  ut upmate apply WO-42
  ut upmate apply WO-42 --dry-run`,
		RunE: func(cmd *cobra.Command, args []string) error {
			target := ""
			if len(args) > 0 {
				target = strings.TrimSpace(args[0])
			}
			if (request == "") != (company == "") || request != "" && (!validPublicGUID(request) || !validPublicGUID(company) || !validPublicGUID(target)) {
				return errors.New("for a change prepared elsewhere, give the proposal, --request and --company as GUIDs")
			}
			r, err := openWorkday(cmd, factory, *format)
			if err != nil {
				return err
			}
			intent := workdayIntent{Company: strings.ToLower(company), Request: strings.ToLower(request), Proposal: strings.ToLower(target)}
			if request == "" {
				if intent, err = r.findIntent(target); err != nil {
					return err
				}
			}
			r.use(intent.Company)
			result, err := r.apply(intent, dryRun)
			if err != nil {
				return err
			}
			if dryRun {
				return r.finish(result, "apply-dry-run")
			}
			return r.finish(result, "apply")
		},
	}
	cmd.Flags().StringVar(&company, "company", "", "Company GUID, only with --request")
	cmd.Flags().StringVar(&request, "request", "", "Request GUID of a change prepared on another computer")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show the change and its status only")
	return cmd
}

func newWorkdayUndoCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var company, request string
	var dryRun bool
	cmd := &cobra.Command{
		Use: "undo <receipt>", Args: cobra.ExactArgs(1),
		Short: "Prepare the reversal of a saved note from its receipt number",
		Long: `Prepares a reversal. It needs its own approval in ut upmate apply, like any other change.
Only your own note on an unchanged, open work order can be reversed. A close-out is final.

Example:
  ut upmate undo WD-ABCDE123-4567`,
		RunE: func(cmd *cobra.Command, args []string) error {
			number := strings.ToUpper(strings.TrimSpace(args[0]))
			if !workdayReceiptNumber.MatchString(number) {
				return errors.New("use the receipt number, for example WD-ABCDE123-4567")
			}
			if request != "" && !validPublicGUID(request) {
				return errors.New("--request takes a GUID")
			}
			r, err := openWorkday(cmd, factory, *format)
			if err != nil {
				return err
			}
			// The receipt already names the company it was saved in.
			if company == "" {
				company = r.receiptCompany(number)
			}
			if err := r.chooseCompany(company, true); err != nil {
				return err
			}
			result, err := r.send("undo", map[string]any{"receiptNumber": number}, request, dryRun, nil)
			if err != nil {
				return err
			}
			return r.finish(result, "undo")
		},
	}
	cmd.Flags().StringVar(&company, "company", "", workdayCompanyHelp)
	cmd.Flags().StringVar(&request, "request", "", "Your own request GUID, for scripts that repeat a call")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Check whether the note can be reversed. Prepares nothing")
	return cmd
}

func openWorkday(cmd *cobra.Command, factory func() (*client.APIClient, error), format string) (*workdayRun, error) {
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
	// Checks the session against this profile and server before anything uses it.
	if _, err := api.SelectedTenantGUID(); err != nil {
		return nil, err
	}
	token, err := auth.LoadToken()
	if err != nil {
		return nil, err
	}
	if token == nil {
		return nil, &clierrors.NotAuthenticatedError{}
	}
	// One command is one session. Only the reviewed approval in apply may ask for proof, never a server refusal.
	api.PinSession(token).WithStepUpPrompt(nil)
	return &workdayRun{cmd: cmd, api: api, style: style, actor: workdayActor(token), ask: workdayInteractive(cmd),
		in: bufio.NewReader(cmd.InOrStdin())}, nil
}

func startWorkday(cmd *cobra.Command, factory func() (*client.APIClient, error), format, company string, write bool) (*workdayRun, error) {
	r, err := openWorkday(cmd, factory, format)
	if err != nil {
		return nil, err
	}
	return r, r.chooseCompany(company, write)
}

// use sends every later request to the chosen company, whatever the profile default is.
func (r *workdayRun) use(company string) {
	r.company = strings.ToLower(company)
	r.api.WithTenant(r.company)
}

// chooseCompany never lets a saved default company decide where a change goes.
func (r *workdayRun) chooseCompany(wanted string, write bool) error {
	wanted = strings.TrimSpace(wanted)
	if validPublicGUID(wanted) {
		r.use(wanted)
		return nil
	}
	if wanted == "" && !write {
		if active, err := r.api.SelectedTenantGUID(); err == nil && validPublicGUID(active) {
			r.use(active)
			return nil
		}
	}
	token, err := auth.LoadToken()
	if err != nil {
		return err
	}
	if token == nil {
		return &clierrors.NotAuthenticatedError{}
	}
	if auth.IsAPIKeyPrincipal(token) {
		return errors.New("name the company with --company <guid> when you use an API key")
	}
	all, err := auth.FetchAllTenantsContext(r.cmd.Context(), token.AccessToken, token.APIOrigin, insecure)
	if err != nil {
		return err
	}
	var companies []auth.TenantInfo
	for _, c := range all {
		if c.IsActive && validPublicGUID(c.GUID) && (wanted == "" || strings.EqualFold(strings.TrimSpace(c.Name), wanted)) {
			companies = append(companies, c)
		}
	}
	if len(companies) == 0 {
		return errors.New("no active company with that name. See ut tenant list")
	}
	index := 0
	if len(companies) > 1 {
		labels := make([]string, len(companies))
		for i, c := range companies {
			labels[i] = plainTableText(c.Name) + "  " + c.GUID
		}
		if index, err = r.pick("Which company?", labels, "name the company with --company"); err != nil {
			return err
		}
	}
	r.use(companies[index].GUID)
	return nil
}

// pick asks a person to choose. Without one it lists the options and fails, and never takes the first.
func (r *workdayRun) pick(question string, labels []string, hint string) (int, error) {
	w := r.cmd.ErrOrStderr()
	fmt.Fprintln(w, question)
	for i, label := range labels {
		fmt.Fprintf(w, "  %d. %s\n", i+1, label)
	}
	if !r.ask {
		return 0, errors.New("nothing was saved: " + hint)
	}
	fmt.Fprintf(w, "Choose 1-%d, or press Enter to cancel: ", len(labels))
	line, _ := r.in.ReadString('\n')
	choice, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || choice < 1 || choice > len(labels) {
		return 0, errors.New("cancelled. Nothing was saved")
	}
	return choice - 1, nil
}

func (r *workdayRun) pickOrder(orders []workdayOrder, more bool) (string, error) {
	labels := make([]string, len(orders))
	for i, o := range orders {
		labels[i] = o.label()
	}
	question := "Which work order?"
	if more {
		question = "Which work order? There are more matches. Name the number if it is not listed."
	}
	index, err := r.pick(question, labels, "name the work order with --workorder")
	if err != nil {
		return "", err
	}
	return orders[index].WorkorderGuid, nil
}

func (o workdayOrder) label() string {
	label := plainTableText(o.Number) + "  " + plainTableText(o.Name)
	if o.DueDate != nil {
		label += "  due " + o.DueDate.Format("2006-01-02")
	}
	return label
}

func (r *workdayRun) today() (workdayResult, error) {
	return r.call(http.MethodGet, "today", map[string]any{"companyGuid": r.company})
}

var workdayCodes = map[string]bool{
	"today": true, "company_required": true, "choose": true, "no_match": true, "missing": true, "preview": true,
	"pending": true, "approved": true, "applied": true, "invalid": true, "denied": true, "conflict": true,
	"stale": true, "ineligible": true,
}

// call returns every answer the workday API gives, refusals included. An error means the outcome is unknown
// or the request was stopped before it reached the workday.
func (r *workdayRun) call(method, op string, body map[string]any) (workdayResult, error) {
	return r.callWith(method, op, body, nil)
}

func (r *workdayRun) callWith(method, op string, body map[string]any, headers map[string]string) (workdayResult, error) {
	var result workdayResult
	data, err := r.api.CallREST(r.cmd.Context(), method, workdayPath+"/"+op, body, headers, "upmate."+op)
	var refused *clierrors.APIError
	if errors.As(err, &refused) && refused.StatusCode < http.StatusInternalServerError {
		if json.Unmarshal([]byte(refused.Body), &result) == nil && workdayCodes[result.Code] {
			result.raw = json.RawMessage(refused.Body)
			return result, nil
		}
	}
	if err != nil {
		return result, err
	}
	if json.Unmarshal(data, &result) != nil || !workdayCodes[result.Code] || !result.belongsTo(r.company) {
		return workdayResult{}, errors.New("unexpected answer from the server")
	}
	result.raw = data
	return result, nil
}

// belongsTo refuses an answer about another company, or one too incomplete to act on.
func (result workdayResult) belongsTo(company string) bool {
	if result.CompanyGuid != "" && !strings.EqualFold(result.CompanyGuid, company) {
		return false
	}
	switch result.Code {
	case "applied":
		c := result.Receipt
		return c != nil && strings.EqualFold(c.CompanyGuid, company) && workdayReceiptNumber.MatchString(c.ReceiptNumber)
	case "preview", "missing":
		return result.CompanyGuid != ""
	case "choose":
		for _, o := range result.Choices {
			if !validPublicGUID(o.WorkorderGuid) {
				return false
			}
		}
	}
	return true
}

// reviewable reports whether the result shows one exact stored proposal.
func (result workdayResult) reviewable() bool {
	return validPublicGUID(result.ProposalGuid) && result.Order != nil && result.Change != nil && result.ExpiresAtUtc != nil
}

func (r *workdayRun) preview(text string, input workdayPreviewInput, files []workdayFile) (workdayResult, error) {
	body := map[string]any{}
	if text != "" {
		body["text"] = text
	}
	if input.audio != "" {
		body["audioFileGuid"] = strings.ToLower(input.audio)
	}
	documents := make([]string, len(input.documents))
	for i, id := range input.documents {
		documents[i] = strings.ToLower(id)
	}
	if len(documents) > 0 {
		body["documentGuids"] = documents
	}
	if input.workorder != "" {
		order, answer, err := r.findOrder(input.workorder)
		if err != nil || order == "" {
			return answer, err
		}
		body["workorderGuid"] = order
	}
	// Find the work order before any file leaves this computer.
	if len(files) > 0 {
		answer, err := r.resolve(body, input.request, true, nil)
		if err != nil {
			return answer, err
		}
		if input.dryRun {
			fmt.Fprintf(r.cmd.ErrOrStderr(), "Dry run: %d file(s) checked, none uploaded.\n", len(files))
			if text == "" && input.audio == "" && len(documents) == 0 {
				return answer, errors.New("add a sentence to preview. A dry run does not upload files")
			}
			return answer, nil
		}
		// Files alone are refused as empty here, once the work order is known. Anything else that is not a
		// clean preview has to be sorted out before files are stored.
		filesOnly := answer.Code == "invalid" && text == "" && body["workorderGuid"] != nil
		if answer.Code != "preview" && !filesOnly {
			return answer, nil
		}
		if answer.Order != nil {
			body["workorderGuid"] = answer.Order.WorkorderGuid
		}
	}
	return r.resolve(body, input.request, input.dryRun, files)
}

// findOrder turns a work order number into the one the server means by it.
func (r *workdayRun) findOrder(wanted string) (string, workdayResult, error) {
	if validPublicGUID(wanted) {
		return strings.ToLower(wanted), workdayResult{}, nil
	}
	answer, err := r.send("preview", map[string]any{"text": wanted}, "", true, nil)
	if err == nil && (answer.Code == "preview" || answer.Code == "applied") {
		err = errors.New("unexpected answer from the server")
	}
	if err != nil || answer.Code != "choose" {
		return "", answer, err
	}
	var exact []workdayOrder
	for _, o := range answer.Choices {
		if strings.EqualFold(o.Number, wanted) {
			exact = append(exact, o)
		}
	}
	switch len(exact) {
	case 0:
		return "", answer, fmt.Errorf("no work order of yours has the number %s. Nothing was saved", plainTableText(wanted))
	case 1:
		return exact[0].WorkorderGuid, answer, nil
	}
	order, err := r.pickOrder(exact, answer.More)
	return order, answer, err
}

// resolve sends the preview and, when the server cannot tell which work order is meant, asks the person.
func (r *workdayRun) resolve(body map[string]any, request string, dryRun bool, files []workdayFile) (workdayResult, error) {
	result, err := r.send("preview", body, request, dryRun, files)
	if err != nil || body["workorderGuid"] != nil || result.Code != "choose" && result.Code != "no_match" {
		return result, err
	}
	if !r.ask {
		return result, nil // finish lists the choices and fails
	}
	orders, more := result.Choices, result.More
	if len(orders) == 0 {
		mine, err := r.today()
		if err != nil {
			return mine, err
		}
		if mine.Code != "today" || len(mine.Items) == 0 {
			return result, nil
		}
		for _, item := range mine.Items {
			orders = append(orders, item.Order)
		}
		more = mine.More
	}
	order, err := r.pickOrder(orders, more)
	if err != nil {
		return result, err
	}
	body["workorderGuid"] = order
	return r.send("preview", body, request, dryRun, files)
}

// send runs one preview or undo. A real one is remembered first, so repeating the same command after a lost
// connection continues the same request instead of preparing a second change.
func (r *workdayRun) send(op string, body map[string]any, request string, dryRun bool, files []workdayFile) (workdayResult, error) {
	payload := map[string]any{"companyGuid": r.company}
	for k, v := range body {
		payload[k] = v
	}
	if dryRun {
		id, err := registry.NewRequestGUID()
		if err != nil {
			return workdayResult{}, err
		}
		payload["requestGuid"], payload["dryRun"] = id, true
		return r.call(http.MethodPost, op, payload)
	}
	intent, err := r.beginIntent(op, body, files, request)
	if err != nil {
		return workdayResult{}, err
	}
	payload["requestGuid"] = intent.Request
	if len(files) > 0 {
		documents, err := r.upload(files, intent.Request)
		if err != nil {
			return workdayResult{}, err
		}
		already, _ := body["documentGuids"].([]string)
		payload["documentGuids"] = append(append([]string{}, already...), documents...)
	}
	result, err := r.call(http.MethodPost, op, payload)
	if err != nil {
		return result, workdayUnconfirmed("to continue", err)
	}
	if (result.Code == "pending" || result.Code == "approved") && !result.reviewable() {
		return workdayResult{}, errors.New("the server did not return a complete proposal. Nothing was saved")
	}
	if result.Code == "choose" || result.Code == "no_match" {
		r.carry = intent.Request
	}
	return result, r.recordIntent(intent, result)
}

// workdayUnconfirmed explains a lost answer. A clear refusal is not one.
func workdayUnconfirmed(why string, err error) error {
	if !workdayUncertain(err) {
		return err
	}
	return fmt.Errorf("the change was not confirmed. Run the same command again %s: %w", why, err)
}

// workdayUncertain reports whether the server may have acted although no clear answer arrived.
func workdayUncertain(err error) bool {
	var refused *clierrors.APIError
	var signedOut *clierrors.NotAuthenticatedError
	var stopped *clierrors.AuthError
	return !(errors.As(err, &refused) && refused.StatusCode < http.StatusInternalServerError ||
		errors.As(err, &signedOut) || errors.As(err, &stopped))
}

// apply shows the stored change first and only asks the server to save one that is approved.
func (r *workdayRun) apply(intent workdayIntent, dryRun bool) (workdayResult, error) {
	body := r.applyBody(intent, true)
	review, err := r.call(http.MethodPost, "apply", body)
	if err != nil {
		return review, err
	}
	if review.Code == "approved" || review.Code == "pending" {
		if !review.reviewable() || !strings.EqualFold(review.ProposalGuid, intent.Proposal) {
			return workdayResult{}, errors.New("the server did not return the change to review. Nothing was saved")
		}
	}
	if dryRun {
		return review, nil
	}
	if review.Code == "pending" && r.canApprove(review) {
		if err := r.recordIntent(intent, review); err != nil {
			return review, err
		}
		if review, err = r.approve(intent, review); err != nil {
			return review, err
		}
	} else if review.Code == "approved" {
		r.printReview(r.cmd.ErrOrStderr(), review)
	}
	if review.Code != "approved" {
		return review, r.recordIntent(intent, review)
	}
	result, err := r.call(http.MethodPost, "apply", r.applyBody(intent, false))
	if err != nil {
		if workdayUncertain(err) {
			// The change may be saved. Reading it again returns the receipt and never saves twice.
			if again, readErr := r.call(http.MethodPost, "apply", body); readErr == nil && again.Code == "applied" {
				return again, r.recordIntent(intent, again)
			}
		}
		return result, workdayUnconfirmed("to get the receipt", err)
	}
	return result, r.recordIntent(intent, result)
}

// finish prints the answer and fails unless the command did what it was asked to do.
func (r *workdayRun) finish(result workdayResult, op string) error {
	if r.style != "table" {
		if len(result.raw) > 0 {
			if err := output.Print(output.ParseFormat(r.style), result.raw); err != nil {
				return err
			}
		}
	} else if err := r.printTable(result); err != nil {
		return err
	}
	switch result.Code {
	case "today":
		if op == "today" {
			return nil
		}
	case "applied":
		return nil
	case "preview":
		if op != "apply" {
			return nil
		}
	case "pending", "approved":
		if op == "apply" {
			return errors.New("not saved. A signed-in person has to approve this change. Run ut upmate apply in your own terminal, or approve it in UteamUP")
		}
		if r.style == "table" && op != "apply-dry-run" {
			fmt.Fprintln(r.cmd.ErrOrStderr(), "Nothing is saved yet. To review, approve and save it, run: ut upmate apply")
		}
		return nil
	}
	return errors.New(workdayRefusal(result))
}

func workdayRefusal(result workdayResult) string {
	why := map[string]string{
		"company_required": "name the company with --company",
		"choose":           "name the work order with --workorder",
		"no_match":         "nothing of yours matched. Name the work order with --workorder",
		"missing":          "finish what is missing, then run the command again",
		"denied":           "your access does not allow this",
		"invalid":          "the request was not accepted",
		"conflict":         "this request GUID was already used for another change",
		"stale":            "the work order changed or the time ran out. Prepare the change again",
		"ineligible":       "this cannot be changed or reversed",
	}[result.Code]
	if why == "" {
		why = "unexpected answer from the server"
	}
	return fmt.Sprintf("nothing was saved (%s): %s", result.Code, why)
}
