package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/uteamup/cli/internal/aiprice"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/plancheck"
)

const (
	stockDeskPath     = "/api/stock/desk/"
	stockDeskAttempts = 3
)

var (
	stockDeskRetryDelay = time.Second
	stockDeskNumber     = regexp.MustCompile(`^\d{1,10}([.,]\d{1,6})?$`)
)

// deskInput mirrors StockDeskLineInputModel. Answers go here and the batch is prepared again.
type deskInput struct {
	Action               string      `json:"action,omitempty"`
	Quantity             json.Number `json:"quantity,omitempty"`
	Unit                 string      `json:"unit,omitempty"`
	UnitsPerPack         json.Number `json:"unitsPerPack,omitempty"`
	ItemText             string      `json:"itemText,omitempty"`
	Code                 string      `json:"code,omitempty"`
	StockItemGUID        string      `json:"stockItemGuid,omitempty"`
	WorkorderText        string      `json:"workorderText,omitempty"`
	WorkorderGUID        string      `json:"workorderGuid,omitempty"`
	NoWorkorder          bool        `json:"noWorkorder,omitempty"`
	FromText             string      `json:"fromText,omitempty"`
	ToText               string      `json:"toText,omitempty"`
	DestinationStockGUID string      `json:"destinationStockGuid,omitempty"`
}

type deskCandidate struct {
	GUID   string      `json:"guid"`
	Name   string      `json:"name"`
	Detail string      `json:"detail"`
	OnHand json.Number `json:"onHand"`
	Unit   string      `json:"unit"`
}

type deskQuestion struct {
	Code       string          `json:"code"`
	Message    string          `json:"message"`
	Candidates []deskCandidate `json:"candidates"`
}

type deskLine struct {
	Input                deskInput      `json:"input"`
	Action               string         `json:"action"`
	Quantity             json.Number    `json:"quantity"`
	Unit                 string         `json:"unit"`
	UnitsPerPack         json.Number    `json:"unitsPerPack"`
	StockItemName        string         `json:"stockItemName"`
	StockName            string         `json:"stockName"`
	DestinationStockName string         `json:"destinationStockName"`
	WorkorderNumber      string         `json:"workorderNumber"`
	WorkorderName        string         `json:"workorderName"`
	OnHandBefore         json.Number    `json:"onHandBefore"`
	OnHandAfter          json.Number    `json:"onHandAfter"`
	NeedsApproval        bool           `json:"needsApproval"`
	Questions            []deskQuestion `json:"questions"`
}

type deskPreview struct {
	OperationGUID     string          `json:"operationGuid"`
	Lines             []deskLine      `json:"lines"`
	Ready             bool            `json:"ready"`
	ConfirmationToken string          `json:"confirmationToken"`
	Unreadable        bool            `json:"unreadable"`
	AICreditsRequired *int            `json:"aiCreditsRequired"`
	CreditsCharged    int             `json:"creditsCharged"`
	AlreadyConfirmed  json.RawMessage `json:"alreadyConfirmed"`
}

type deskResultLine struct {
	Action               string      `json:"action"`
	StockItemName        string      `json:"stockItemName"`
	Quantity             json.Number `json:"quantity"`
	Unit                 string      `json:"unit"`
	StockName            string      `json:"stockName"`
	DestinationStockName string      `json:"destinationStockName"`
	WorkorderNumber      string      `json:"workorderNumber"`
	QuantityBefore       json.Number `json:"quantityBefore"`
	QuantityAfter        json.Number `json:"quantityAfter"`
	Status               string      `json:"status"`
}

type deskResult struct {
	OperationGUID  string           `json:"operationGuid"`
	ConfirmedAtUTC time.Time        `json:"confirmedAtUtc"`
	UndoneAtUTC    *time.Time       `json:"undoneAtUtc"`
	Replayed       bool             `json:"replayed"`
	Lines          []deskResultLine `json:"lines"`
}

// deskError shows one clear line and keeps the cause for exit codes and links.
type deskError struct {
	message string
	cause   error
}

func (e *deskError) Error() string { return e.message }
func (e *deskError) Unwrap() error { return e.cause }

// deskText holds English and Icelandic. Server codes are translated, never the server's English text.
type deskText [2]string

var deskActionOrder = []string{"take", "return", "receive", "move", "count"}

var deskActions = map[string]deskText{
	"take":    {"Take", "Úttekt"},
	"return":  {"Return", "Skil"},
	"receive": {"Receive", "Móttaka"},
	"move":    {"Move", "Flutningur"},
	"count":   {"Count", "Talning"},
}

var deskQuestions = map[string]deskText{
	"action":            {"Was it taken, returned, received, moved or counted?", "Var þetta tekið, skilað, móttekið, flutt eða talið?"},
	"quantity":          {"How many?", "Hve mikið?"},
	"item":              {"Which item is it?", "Hvaða vara er þetta?"},
	"workorder":         {"Which work order does it belong to?", "Hvaða verki tilheyrir þetta?"},
	"unit":              {"What is the quantity in the unit the item is counted in?", "Hvert er magnið í einingunni sem varan er talin í?"},
	"packSize":          {"How many stock units are in one pack?", "Hve margar lagereiningar eru í einum pakka?"},
	"destination":       {"Where was it moved to?", "Hvert var þetta flutt?"},
	"insufficientStock": {"There is not enough in stock there.", "Það er ekki nóg til á þessum stað."},
	"notTaken":          {"The work order does not hold that much of the item.", "Verkið er ekki með svona mikið af vörunni."},
	"unavailable":       {"The item cannot be taken from there now.", "Ekki er hægt að taka vöruna þaðan núna."},
	"trackedItem":       {"The item is tracked by serial number or lot. Record it on the item itself.", "Varan er rakin eftir raðnúmeri eða lotu. Skráðu hana á vörunni sjálfri."},
}

var deskStatuses = map[string]deskText{
	"Applied":         {"recorded", "skráð"},
	"PendingApproval": {"waiting for approval, stock has not changed", "bíður samþykkis, lagerstaðan er óbreytt"},
	"NoChange":        {"no change", "engin breyting"},
}

type stockDesk struct {
	cmd       *cobra.Command
	api       *client.APIClient
	in        *bufio.Reader
	talk      io.Writer
	style     string
	lang      int
	sentence  string
	operation string
	// answered remembers which questions each line has had, to explain why one is asked again.
	answered []map[string]bool
}

func (d *stockDesk) tr(english, icelandic string) string { return deskText{english, icelandic}[d.lang] }

func (d *stockDesk) label(labels map[string]deskText, code string) string {
	if text, known := labels[code]; known {
		return text[d.lang]
	}
	return plainTableText(code)
}

func (d *stockDesk) say(format string, args ...any) { _, _ = fmt.Fprintf(d.talk, format+"\n", args...) }

// personAtTerminal keeps scripts, pipes and assistants from confirming a stock movement.
func personAtTerminal(cmd *cobra.Command) bool {
	in, ok := cmd.InOrStdin().(*os.File)
	return ok && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

func newStockDesk(cmd *cobra.Command, factory func() (*client.APIClient, error), format string) (*stockDesk, error) {
	style := strings.ToLower(format)
	switch style {
	case "table", "json", "yaml", "yml":
	default:
		return nil, errors.New("choose table, json or yaml for the stock desk")
	}
	locale, err := plancheck.ResolveLocale("")
	if err != nil {
		return nil, err
	}
	api, err := factory()
	if err != nil {
		return nil, err
	}
	desk := &stockDesk{cmd: cmd, api: api, in: bufio.NewReader(cmd.InOrStdin()), talk: cmd.ErrOrStderr(), style: style}
	if locale == "is" {
		desk.lang = 1
	}
	return desk, nil
}

func newStockDeskCmd(factory func() (*client.APIClient, error), format *string, person func(*cobra.Command) bool) *cobra.Command {
	var operation string
	root := &cobra.Command{
		Use:   "desk <sentence>",
		Short: "Preview: record stock movements from one sentence, after you confirm them",
		Long: `Preview. Say what you took, returned, received, moved or counted, in Icelandic or English.
The command shows every movement, asks about anything unclear and records the whole batch after one yes.
Without a terminal it only shows the preview. AI is used only if you choose it after seeing the price.`,
		Example: "  ut stock desk \"tók 2 legur í verk 1042\"\n  ut stock desk \"received 3 boxes of gloves\"\n  ut stock desk undo",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sentence := strings.TrimSpace(strings.Join(args, " "))
			if sentence == "" || !utf8.ValidString(sentence) || flowTextLength(sentence) > 1000 {
				return errors.New("describe the stock movements in 1 to 1000 characters")
			}
			if operation != "" && !validPublicGUID(operation) {
				return errors.New("use the batch GUID shown by ut stock desk")
			}
			desk, err := newStockDesk(cmd, factory, *format)
			if err != nil {
				return err
			}
			desk.sentence, desk.operation = sentence, operation
			// One GUID per batch, kept through every question and resend, so it is recorded once.
			if desk.operation == "" {
				if desk.operation, err = newFlowRequestGUID(); err != nil {
					return err
				}
			}
			return desk.run(person(cmd))
		},
	}
	root.Flags().StringVar(&operation, "operation-guid", "", "Batch GUID from an earlier run whose answer was lost")
	root.AddCommand(&cobra.Command{
		Use:   "undo [batch-guid]",
		Short: "Preview: undo one of your stock desk batches, or your latest from the last 24 hours",
		Long: `Preview. Undoes the whole batch or nothing. It is refused if any of the items has moved since.
Without a GUID it undoes your latest batch from the last 24 hours. A person must confirm in a terminal.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && !validPublicGUID(args[0]) {
				return errors.New("use the batch GUID shown by ut stock desk")
			}
			desk, err := newStockDesk(cmd, factory, *format)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				desk.operation = args[0]
			}
			return desk.undo(person(cmd))
		},
	})
	return root
}

func (d *stockDesk) run(person bool) error {
	data, preview, err := d.prepare(nil)
	if err != nil {
		return err
	}
	if !person {
		return d.previewOnly(data, preview)
	}
	aiOffered := false
	for {
		if deskHasValue(preview.AlreadyConfirmed) {
			return d.printResult(preview.AlreadyConfirmed, false)
		}
		if preview.AICreditsRequired != nil && !aiOffered {
			aiOffered = true
			read, err := d.offerAI(preview)
			if err != nil {
				return err
			}
			if read != nil {
				preview = read
				continue
			}
		}
		if preview.Unreadable {
			return errors.New(d.unreadable())
		}
		if !preview.Ready {
			inputs, err := d.settle(preview.Lines)
			if err != nil {
				return err
			}
			if _, preview, err = d.prepare(inputs); err != nil {
				return err
			}
			continue
		}

		d.printPreview(d.talk, preview)
		yes, err := d.yes(d.tr("Record this? [y/N] ", "Skrá þetta? [j/N] "))
		if err != nil {
			return err
		}
		if !yes {
			return d.cancelled()
		}
		result, err := d.confirm(preview.ConfirmationToken)
		if err == nil {
			return d.printResult(result, false)
		}
		if deskStatus(err) != http.StatusConflict {
			return err
		}
		d.say("%s", err.Error())
		if yes, askErr := d.yes(d.tr("Nothing was recorded. Make a new preview? [y/N] ", "Ekkert var skráð. Gera nýja forskoðun? [j/N] ")); askErr != nil || !yes {
			return err
		}
		inputs := make([]deskInput, len(preview.Lines))
		for i, line := range preview.Lines {
			inputs[i] = line.Input
		}
		if _, preview, err = d.prepare(inputs); err != nil {
			return err
		}
	}
}

// prepare stores nothing. Answered lines replace the sentence, which is still sent as the source text.
func (d *stockDesk) prepare(lines []deskInput) (json.RawMessage, *deskPreview, error) {
	body := map[string]any{"operationGuid": d.operation, "text": d.sentence}
	if len(lines) > 0 {
		body["lines"] = lines
	}
	data, err := d.api.CallREST(d.cmd.Context(), http.MethodPost, stockDeskPath+"prepare", body, nil, "stock.desk.prepare")
	if err != nil {
		return nil, nil, d.explain(err)
	}
	preview, err := d.readPreview(data)
	return data, preview, err
}

func (d *stockDesk) readPreview(data json.RawMessage) (*deskPreview, error) {
	var preview deskPreview
	broken := json.Unmarshal(data, &preview) != nil || !strings.EqualFold(preview.OperationGUID, d.operation)
	if !broken && !preview.Unreadable && !deskHasValue(preview.AlreadyConfirmed) {
		open := 0
		for _, line := range preview.Lines {
			open += len(line.Questions)
		}
		broken = len(preview.Lines) == 0 || preview.Ready != (open == 0) || preview.Ready && preview.ConfirmationToken == ""
	}
	if broken {
		return nil, errors.New(d.tr("The server returned an incomplete preview. Nothing was recorded.",
			"Þjónninn skilaði ófullkominni forskoðun. Ekkert var skráð."))
	}
	return &preview, nil
}

// offerAI returns nil when the person declines. The request is never repeated, because it costs credits.
func (d *stockDesk) offerAI(preview *deskPreview) (*deskPreview, error) {
	if preview.Unreadable {
		d.say("%s", d.tr("The sentence could not be read without AI.", "Ekki tókst að lesa setninguna án gervigreindar."))
	} else {
		d.say("%s", d.tr("No movement was recognised in part of the sentence. You can answer yourself for free.",
			"Hluti setningarinnar segir ekki hvað var gert. Þú getur svarað því án kostnaðar."))
	}
	yes, err := d.yes(fmt.Sprintf(d.tr("Read it with AI? Price in AI credits: %d [y/N] ", "Lesa hana með gervigreind? Verð í gervigreindareiningum: %d [j/N] "),
		*preview.AICreditsRequired))
	if err != nil || !yes {
		return nil, err
	}
	data, err := d.api.CallREST(d.cmd.Context(), http.MethodPost, stockDeskPath+"prepare/read",
		map[string]any{"operationGuid": d.operation, "text": d.sentence}, nil, "stock.desk.read")
	if err != nil {
		if _, reviewed := aiprice.ReviewError(err); reviewed != err {
			return nil, reviewed
		}
		return nil, d.explain(err)
	}
	read, err := d.readPreview(data)
	if err != nil {
		return nil, err
	}
	if read.CreditsCharged > 0 {
		d.say(d.tr("AI credits used: %d", "Notaðar gervigreindareiningar: %d"), read.CreditsCharged)
	}
	if read.Unreadable {
		if _, err := aiprice.Review(data); err != nil {
			return nil, err
		}
	}
	return read, nil
}

// confirm resends the same batch when the answer is lost. The server records one operation GUID once.
func (d *stockDesk) confirm(token string) (json.RawMessage, error) {
	data, unknown, err := d.send("confirm", map[string]any{"operationGuid": d.operation, "confirmationToken": token}, true)
	if err == nil {
		if _, err = d.readResult(data); err == nil {
			return data, nil
		}
		unknown = true
	}
	if unknown {
		return nil, &deskError{fmt.Sprintf(d.tr(
			"No clear answer arrived, so it is not known whether the batch was recorded. Run the same sentence again with --operation-guid %s. The batch is recorded only once.",
			"Ekkert skýrt svar barst og því er óvíst hvort þetta var skráð. Keyrðu sömu setningu aftur með --operation-guid %s. Skammturinn er aðeins skráður einu sinni."),
			d.operation), err}
	}
	return nil, d.explain(err)
}

// send reports unknown when an earlier or the last attempt may have reached the server unseen.
func (d *stockDesk) send(route string, body map[string]any, repeatable bool) (data json.RawMessage, unknown bool, err error) {
	for attempt := 1; ; attempt++ {
		data, err = d.api.CallREST(d.cmd.Context(), http.MethodPost, stockDeskPath+route, body, nil, "stock.desk."+route)
		if err == nil {
			return data, false, nil
		}
		retryable := client.IsRetryable(err)
		unknown = unknown || retryable
		if !retryable || !repeatable || attempt == stockDeskAttempts {
			// The server looks for the recorded batch first, so a conflict means it is not there.
			return nil, unknown && deskStatus(err) != http.StatusConflict, err
		}
		select {
		case <-d.cmd.Context().Done():
			return nil, true, err
		case <-time.After(stockDeskRetryDelay):
		}
	}
}

func (d *stockDesk) undo(person bool) error {
	if !person {
		return errors.New(d.tr("A person must confirm this in a terminal. Nothing was undone.", "Manneskja þarf að staðfesta þetta í skel. Ekkert var afturkallað."))
	}
	question := d.tr("Undo your latest stock desk batch from the last 24 hours? [y/N] ", "Afturkalla síðasta skammtinn þinn af lagerborðinu frá síðasta sólarhring? [j/N] ")
	// The client drops an empty body, and the server refuses a request without one.
	body := map[string]any{"operationGuid": nil}
	if d.operation != "" {
		question = fmt.Sprintf(d.tr("Undo stock desk batch %s? [y/N] ", "Afturkalla skammt %s? [j/N] "), d.operation)
		body["operationGuid"] = d.operation
	}
	yes, err := d.yes(question)
	if err != nil {
		return err
	}
	if !yes {
		return errors.New(d.tr("Cancelled. Nothing was undone.", "Hætt við. Ekkert var afturkallað."))
	}
	// Without a GUID a resend could undo the batch before the one that was just undone.
	data, unknown, err := d.send("undo", body, d.operation != "")
	if err == nil {
		var result *deskResult
		if result, err = d.readResult(data); err == nil && result.UndoneAtUTC != nil {
			return d.printResult(data, true)
		}
		unknown = true
	}
	if unknown {
		return &deskError{d.tr(
			"No clear answer arrived, so it is not known whether the batch was undone. Check the stock first. Then use ut stock desk undo <batch-guid>, because undo without a GUID could undo an earlier batch.",
			"Ekkert skýrt svar barst og því er óvíst hvort skammturinn var afturkallaður. Skoðaðu lagerstöðuna fyrst. Notaðu svo ut stock desk undo <guid skammts>, því án GUID gæti eldri skammtur verið afturkallaður."), err}
	}
	if deskStatus(err) == http.StatusNotFound {
		return &deskError{d.tr("There is no batch to undo, or the stock desk is not turned on for this company.",
			"Enginn skammtur fannst til að afturkalla, eða ekki er kveikt á lagerborðinu hjá fyrirtækinu."), err}
	}
	return d.explain(err)
}

func (d *stockDesk) readResult(data json.RawMessage) (*deskResult, error) {
	var result deskResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	if !validPublicGUID(result.OperationGUID) || d.operation != "" && !strings.EqualFold(result.OperationGUID, d.operation) ||
		result.ConfirmedAtUTC.IsZero() || len(result.Lines) == 0 {
		return nil, errors.New("incomplete stock desk receipt")
	}
	return &result, nil
}

// settle asks every open question once per round and returns the lines that are left.
func (d *stockDesk) settle(lines []deskLine) ([]deskInput, error) {
	if len(d.answered) != len(lines) {
		d.answered = make([]map[string]bool, len(lines))
	}
	d.say("%s", d.tr("Type x to leave a line out, or q to stop without recording.", "Sláðu inn x til að sleppa línu eða q til að hætta án þess að skrá."))
	var inputs []deskInput
	var answered []map[string]bool
	for i, line := range lines {
		input, asked, dropped := line.Input, d.answered[i], false
		if asked == nil {
			asked = map[string]bool{}
		}
		if len(line.Questions) > 0 {
			d.printLine(d.talk, i+1, line)
		}
		for _, question := range line.Questions {
			// A quantity that was said but refused needs its reason the first time too.
			d.printQuestion(d.talk, question, asked[question.Code] || question.Code == "quantity" && input.Quantity != "")
			asked[question.Code] = true
			drop, err := d.answer(&input, line, question)
			if err != nil {
				return nil, err
			}
			if drop {
				dropped = true
				break
			}
		}
		if !dropped {
			inputs, answered = append(inputs, input), append(answered, asked)
		}
	}
	if len(inputs) == 0 {
		return nil, d.cancelled()
	}
	d.answered = answered
	return inputs, nil
}

func (d *stockDesk) answer(input *deskInput, line deskLine, question deskQuestion) (drop bool, err error) {
	candidates := make([]string, len(question.Candidates))
	for i, candidate := range question.Candidates {
		candidates[i] = d.candidate(candidate)
	}
	setQuantity := func(value json.Number) {
		input.Quantity = value
		if line.Unit != "" {
			input.Unit, input.UnitsPerPack = line.Unit, ""
		}
	}
	changeQuantity := d.tr("Change the quantity", "Breyta magninu")
	noJob := d.tr("No work order", "Ekkert verk")
	inUnit := ""
	if line.Unit != "" {
		inUnit = " (" + plainTableText(line.Unit) + ")"
	}
	askQuantity := func() (bool, error) {
		value, drop, err := d.number(d.tr("Quantity", "Magn")+inUnit+": ", input.Action == "count")
		if err == nil && !drop {
			setQuantity(value)
		}
		return drop, err
	}

	switch question.Code {
	case "action":
		options := make([]string, len(deskActionOrder))
		for i, action := range deskActionOrder {
			options[i] = d.label(deskActions, action)
		}
		choice, _, drop, err := d.pick(options, "")
		if err != nil || drop {
			return drop, err
		}
		input.Action = deskActionOrder[choice]
	case "item":
		choice, text, drop, err := d.pick(candidates, d.tr("Number, or another name or item number: ", "Númer, eða annað heiti eða vörunúmer: "))
		if err != nil || drop {
			return drop, err
		}
		input.StockItemGUID, input.Code = "", ""
		if choice >= 0 {
			input.StockItemGUID = question.Candidates[choice].GUID
		} else {
			input.ItemText = text
		}
	case "workorder":
		if input.Action != "take" && input.Action != "return" {
			// Other movements cannot belong to a work order, so leaving it out is the only answer.
			if _, _, drop, err := d.pick([]string{noJob}, ""); err != nil || drop {
				return drop, err
			}
			input.NoWorkorder, input.WorkorderGUID, input.WorkorderText = true, "", ""
			return false, nil
		}
		choice, text, drop, err := d.pick(append(candidates, noJob),
			d.tr("Number in the list, or a work order as #1042: ", "Númer í listanum, eða verk sem #1042: "))
		if err != nil || drop {
			return drop, err
		}
		input.WorkorderGUID, input.WorkorderText, input.NoWorkorder = "", text, choice == len(candidates)
		if choice >= 0 && choice < len(candidates) {
			input.WorkorderGUID = question.Candidates[choice].GUID
		}
	case "destination":
		choice, text, drop, err := d.pick(candidates, d.tr("Number, or another stock location: ", "Númer, eða annar lagerstaður: "))
		if err != nil || drop {
			return drop, err
		}
		input.DestinationStockGUID = ""
		if choice >= 0 {
			input.DestinationStockGUID = question.Candidates[choice].GUID
		} else {
			input.ToText = text
		}
	case "quantity":
		// A pack the person already named keeps its unit; only the count was missing.
		value, drop, err := d.number(d.tr("Quantity", "Magn")+d.saidUnit(*input, inUnit)+": ", input.Action == "count")
		if err != nil || drop {
			return drop, err
		}
		input.Quantity = value
	case "unit":
		return askQuantity()
	case "packSize":
		value, drop, err := d.number(fmt.Sprintf(d.tr("%s in one %s: ", "%s í einum pakka (%s): "), plainTableText(line.Unit), plainTableText(input.Unit)), false)
		if err != nil || drop {
			return drop, err
		}
		input.UnitsPerPack = value
	case "insufficientStock":
		choice, _, drop, err := d.pick(append(candidates, changeQuantity), "")
		if err != nil || drop {
			return drop, err
		}
		if choice == len(candidates) {
			return askQuantity()
		}
		input.StockItemGUID = question.Candidates[choice].GUID
	case "notTaken":
		choice, _, drop, err := d.pick([]string{changeQuantity, noJob}, "")
		if err != nil || drop {
			return drop, err
		}
		if choice == 0 {
			return askQuantity()
		}
		input.NoWorkorder, input.WorkorderGUID, input.WorkorderText = true, "", ""
	case "unavailable":
		if _, _, drop, err := d.pick([]string{changeQuantity}, ""); err != nil || drop {
			return drop, err
		}
		return askQuantity()
	default:
		// A tracked item, or a question this version does not know, cannot be settled here.
		yes, err := d.yes(d.tr("Leave this line out? [y/N] ", "Sleppa þessari línu? [j/N] "))
		if err != nil {
			return false, err
		}
		if !yes {
			return false, d.cancelled()
		}
		return true, nil
	}
	return false, nil
}

func (d *stockDesk) saidUnit(input deskInput, fallback string) string {
	if input.Unit != "" {
		return " (" + plainTableText(input.Unit) + ")"
	}
	return fallback
}

func (d *stockDesk) ask(question string) (string, error) {
	_, _ = fmt.Fprint(d.talk, question)
	answer, err := d.in.ReadString('\n')
	answer = strings.TrimSpace(answer)
	if err != nil && answer == "" || strings.EqualFold(answer, "q") {
		return "", d.cancelled()
	}
	return answer, nil
}

func (d *stockDesk) yes(question string) (bool, error) {
	answer, err := d.ask(question)
	switch strings.ToLower(answer) {
	case "y", "yes", "j", "já":
		return true, err
	}
	return false, err
}

// pick returns the chosen option, or -1 with free text when a prompt for text was given.
func (d *stockDesk) pick(options []string, freeText string) (choice int, text string, drop bool, err error) {
	for i, option := range options {
		d.say("     %d) %s", i+1, option)
	}
	prompt := freeText
	if prompt == "" {
		prompt = d.tr("Number: ", "Númer: ")
	}
	for {
		answer, err := d.ask(prompt)
		if err != nil {
			return -1, "", false, err
		}
		if strings.EqualFold(answer, "x") {
			return -1, "", true, nil
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(options) {
			return n - 1, "", false, nil
		}
		if freeText != "" && answer != "" && utf8.ValidString(answer) && flowTextLength(answer) <= 200 {
			return -1, answer, false, nil
		}
	}
}

func (d *stockDesk) number(question string, allowZero bool) (json.Number, bool, error) {
	for {
		answer, err := d.ask(question)
		if err != nil || strings.EqualFold(answer, "x") {
			return "", err == nil, err
		}
		if !stockDeskNumber.MatchString(answer) {
			continue
		}
		whole, fraction, decimal := strings.Cut(strings.Replace(answer, ",", ".", 1), ".")
		if whole = strings.TrimLeft(whole, "0"); whole == "" { // JSON numbers have no leading zeros.
			whole = "0"
		}
		if whole == "0" && strings.Trim(fraction, "0") == "" && !allowZero {
			continue
		}
		if decimal {
			whole += "." + fraction
		}
		return json.Number(whole), false, nil
	}
}

func (d *stockDesk) cancelled() error {
	return errors.New(d.tr("Cancelled. Nothing was recorded.", "Hætt við. Ekkert var skráð."))
}

func (d *stockDesk) unreadable() string {
	return d.tr("The sentence could not be read. Nothing was recorded. Try for example: took 2 bearings for job 1042",
		"Ekki tókst að lesa setninguna. Ekkert var skráð. Prófaðu til dæmis: tók 2 legur í verk 1042")
}

// previewOnly is for scripts and pipes. The confirmation token is withheld so nothing can confirm for a person.
func (d *stockDesk) previewOnly(data json.RawMessage, preview *deskPreview) error {
	if deskHasValue(preview.AlreadyConfirmed) {
		return d.printResult(preview.AlreadyConfirmed, false)
	}
	if d.style == "table" {
		d.printPreview(d.cmd.OutOrStdout(), preview)
	} else {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return err
		}
		delete(fields, "confirmationToken")
		safe, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		if err := output.Print(output.ParseFormat(d.style), safe); err != nil {
			return err
		}
	}
	d.say("%s", d.tr("Nothing was recorded. Run the command in a terminal to answer questions and confirm.",
		"Ekkert var skráð. Keyrðu skipunina í skel til að svara spurningum og staðfesta."))
	return nil
}

func (d *stockDesk) printPreview(w io.Writer, preview *deskPreview) {
	_, _ = fmt.Fprintln(w, d.tr("Stock desk preview", "Forskoðun lagerborðs"))
	if preview.Unreadable {
		_, _ = fmt.Fprintln(w, d.unreadable())
	}
	for i, line := range preview.Lines {
		d.printLine(w, i+1, line)
		for _, question := range line.Questions {
			d.printQuestion(w, question, false)
			for _, candidate := range question.Candidates {
				_, _ = fmt.Fprintf(w, "     - %s\n", d.candidate(candidate))
			}
		}
	}
	if preview.AICreditsRequired != nil {
		_, _ = fmt.Fprintf(w, d.tr("AI can read the sentence in a terminal. Price in AI credits: %d\n", "Gervigreind getur lesið setninguna í skel. Verð í gervigreindareiningum: %d\n"), *preview.AICreditsRequired)
	}
}

func (d *stockDesk) printLine(w io.Writer, number int, line deskLine) {
	action, name, quantity, unit := line.Action, line.StockItemName, line.Quantity, line.Unit
	if action == "" {
		action = line.Input.Action
	}
	if name == "" {
		name = line.Input.ItemText
	}
	if name == "" {
		name = line.Input.Code
	}
	if quantity == "" { // Not settled yet: show what was said.
		quantity, unit = line.Input.Quantity, line.Input.Unit
	}
	text := d.movement(action, name, quantity, unit, line.StockName, line.DestinationStockName, line.WorkorderNumber)
	if line.WorkorderName != "" {
		text += " " + plainTableText(line.WorkorderName)
	}
	_, _ = fmt.Fprintf(w, "%d. %s\n", number, text)
	if line.UnitsPerPack != "" {
		_, _ = fmt.Fprintf(w, "   %s: %s × %s %s\n", d.tr("Packs", "Pakkar"), d.quantity(line.Input.Quantity), d.quantity(line.UnitsPerPack), plainTableText(line.Unit))
	}
	if line.OnHandAfter != "" {
		_, _ = fmt.Fprintf(w, "   %s: %s → %s\n", d.tr("In stock", "Á lager"), d.quantity(line.OnHandBefore), d.quantity(line.OnHandAfter))
	}
	if line.NeedsApproval {
		_, _ = fmt.Fprintf(w, "   %s\n", d.tr("Needs approval before stock changes.", "Þarf samþykki áður en lagerstaðan breytist."))
	}
}

func (d *stockDesk) movement(action, name string, quantity json.Number, unit, stock, destination, job string) string {
	text := d.label(deskActions, action)
	if text == "" {
		text = "?"
	}
	text += ":"
	for _, part := range []string{d.quantity(quantity), plainTableText(unit), plainTableText(name)} {
		if part != "" {
			text += " " + part
		}
	}
	if stock != "" {
		text += " · " + plainTableText(stock)
	}
	if destination != "" {
		text += " → " + plainTableText(destination)
	}
	if job != "" {
		text += " · " + d.tr("work order ", "verk ") + plainTableText(job)
	}
	return text
}

func (d *stockDesk) printQuestion(w io.Writer, question deskQuestion, again bool) {
	text := d.label(deskQuestions, question.Code)
	_, known := deskQuestions[question.Code]
	if question.Code == "item" && len(question.Candidates) == 0 {
		text = d.tr("The item was not found. ", "Varan fannst ekki. ") + text
	}
	// These details exist only in the server's text: why stock is held, or why an answer was refused.
	if question.Message != "" && (again || !known || question.Code == "unavailable") {
		text += " (" + plainTableText(question.Message) + ")"
	}
	_, _ = fmt.Fprintf(w, "   ? %s\n", text)
}

func (d *stockDesk) candidate(candidate deskCandidate) string {
	text := plainTableText(candidate.Name)
	if candidate.Detail != "" {
		text += " · " + plainTableText(candidate.Detail)
	}
	if candidate.OnHand != "" {
		text += fmt.Sprintf(" · %s %s %s", d.tr("in stock", "á lager"), d.quantity(candidate.OnHand), plainTableText(candidate.Unit))
	}
	return strings.TrimSpace(text)
}

func (d *stockDesk) quantity(value json.Number) string {
	text := value.String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	if d.lang == 1 {
		text = strings.Replace(text, ".", ",", 1)
	}
	return text
}

func (d *stockDesk) printResult(data json.RawMessage, undo bool) error {
	result, err := d.readResult(data)
	if err != nil {
		return err
	}
	if d.style != "table" {
		return output.Print(output.ParseFormat(d.style), data)
	}
	w, pending := d.cmd.OutOrStdout(), 0
	for _, line := range result.Lines {
		if line.Status == "PendingApproval" {
			pending++
		}
	}
	title := d.tr("Recorded.", "Skráð.")
	switch {
	case result.UndoneAtUTC != nil && (result.Replayed || !undo):
		title = d.tr("This batch has already been undone.", "Þessi skammtur hefur þegar verið afturkallaður.")
	case result.UndoneAtUTC != nil:
		title = d.tr("Undone.", "Afturkallað.")
	case pending == len(result.Lines):
		title = d.tr("Sent for approval. Stock has not changed.", "Sent í samþykki. Lagerstaðan er óbreytt.")
	case pending > 0:
		title = d.tr("Partly recorded. Some lines wait for approval.", "Skráð að hluta. Sumar línur bíða samþykkis.")
	case result.Replayed:
		title = d.tr("This batch was already recorded. Nothing was recorded again.", "Þessi skammtur var þegar skráður. Ekkert var skráð aftur.")
	}
	_, _ = fmt.Fprintln(w, title)
	for i, line := range result.Lines {
		text := d.movement(line.Action, line.StockItemName, line.Quantity, line.Unit, line.StockName, line.DestinationStockName, line.WorkorderNumber)
		if result.UndoneAtUTC == nil {
			text += " · " + d.label(deskStatuses, line.Status)
			if line.Status == "Applied" && line.QuantityBefore != "" && line.QuantityAfter != "" {
				text += fmt.Sprintf(" (%s → %s)", d.quantity(line.QuantityBefore), d.quantity(line.QuantityAfter))
			}
		}
		_, _ = fmt.Fprintf(w, "%d. %s\n", i+1, text)
	}
	if result.UndoneAtUTC == nil {
		_, _ = fmt.Fprintf(w, "%s: ut stock desk undo %s\n", d.tr("Undo", "Afturkalla"), result.OperationGUID)
	}
	return nil
}

func (d *stockDesk) explain(err error) error {
	reason := deskReason(err)
	message := ""
	switch deskStatus(err) {
	case http.StatusForbidden:
		message = d.tr("You do not have access to record these stock movements. Stock.View and StockTransaction.Create are needed, and Stock.Update to move stock.",
			"Þú hefur ekki aðgang til að skrá þessar lagerhreyfingar. Það þarf Stock.View og StockTransaction.Create, og Stock.Update til að flytja.")
	case http.StatusNotFound:
		message = d.tr("The stock desk is not turned on for this company, or this server does not have it yet.",
			"Ekki er kveikt á lagerborðinu hjá fyrirtækinu, eða þjónninn er ekki kominn með það.")
	case http.StatusConflict:
		message = d.tr("The stock changed or the preview expired.", "Lagerinn breyttist eða forskoðunin rann út.")
	case http.StatusBadRequest:
		message = d.tr("The server did not accept the request.", "Þjónninn tók ekki við beiðninni.")
	default:
		return err
	}
	if reason != "" {
		message += " (" + reason + ")"
	}
	return &deskError{message, err}
}

func deskStatus(err error) int {
	var api *clierrors.APIError
	if errors.As(err, &api) {
		return api.StatusCode
	}
	return 0
}

func deskReason(err error) string {
	var api *clierrors.APIError
	var body struct {
		Error string `json:"error"`
	}
	if !errors.As(err, &api) || json.Unmarshal([]byte(api.Body), &body) != nil {
		return ""
	}
	return plainTableText(strings.TrimSpace(body.Error))
}

func deskHasValue(data json.RawMessage) bool {
	return len(data) > 0 && string(data) != "null"
}
