package cmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

// Limits mirror POST /api/asset/{assetGuid}/ask/manual (AskManualRequest).
const (
	assetAskMaxQuestion   = 2000
	assetAskMaxPhotoBytes = 5 * 1024 * 1024
	assetAskPaidTimeout   = 2 * time.Minute
)

// assetAskCode is the only shape of detected code placed in a suggested command.
var assetAskCode = regexp.MustCompile(`^[\p{L}\p{Nd}]+(?:-[\p{L}\p{Nd}]+)*$`)

type assetAskCitation struct {
	SourceID             string    `json:"sourceId"`
	SourceType           string    `json:"sourceType"`
	SourceGUID           string    `json:"sourceGuid"`
	Title                string    `json:"title"`
	Route                string    `json:"route"`
	Excerpt              string    `json:"excerpt"`
	PageNumber           *int      `json:"pageNumber"`
	RevisionNumber       *int      `json:"revisionNumber"`
	SourceUpdatedAtUTC   string `json:"sourceUpdatedAtUtc"`
	RequiresVisualReview bool      `json:"requiresVisualReview"`
}

type assetAskUnread struct {
	DocumentGUID     string `json:"documentGuid"`
	Title            string `json:"title"`
	RevisionNumber   int    `json:"revisionNumber"`
	UnreadPages      *int   `json:"unreadPages"`
	EstimatedCredits *int   `json:"estimatedCredits"`
}

type assetAskAnswer struct {
	AssetGUID          string             `json:"assetGuid"`
	Answer             string             `json:"answer"`
	Citations          []assetAskCitation `json:"citations"`
	UnreadManuals      []assetAskUnread   `json:"unreadManuals"`
	DetectedCode       string             `json:"detectedCode"`
	PhotoCredits       *int               `json:"photoCredits"`
	SummaryCredits     *int               `json:"summaryCredits"`
	CreditsCharged     int                `json:"creditsCharged"`
	QuotaBlockedReason string             `json:"quotaBlockedReason"`
	Error              string             `json:"error"`
}

// assetAskRequest is one validated command line. Nil credits mean no paid work.
type assetAskRequest struct {
	guid, question, photo        string
	photoCredits, summaryCredits *int
}

// newAssetAskCmd builds `asset ask`. It is hand-built because a photo must never leave
// the machine before its price is confirmed, and source text needs its own safe layout.
func newAssetAskCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var question, photo string
	var photoCredits, summaryCredits int
	cmd := &cobra.Command{
		Use:   "ask <assetGuid> [question or fault code]",
		Short: "Find a fault code or question in the machine's manuals and latest repair (text search is free)",
		Long: `Search the current manuals linked to an asset and its latest matching completed repair.

Text search is free and never calls AI. The result shows the whole manual page, its
page number and version, and the recorded repair. Manuals that are not fully read are
listed with the estimated price of reading them.

Two options cost AI credits and run only when you name the exact price:
  --photo with --photo-credits   read the fault code from a photo of the screen
  --summary-credits              let AI pick the paragraph that answers the question

Run the command with only the asset GUID to see both prices. A photo is not sent until
the price is given. Needs Asset.View and AI.Use. Manuals also need Document.View, and
repairs follow your work order access.`,
		Example: `  ut asset ask <assetGuid> E-21
  ut asset ask <assetGuid>
  ut asset ask <assetGuid> --photo screen.jpg --photo-credits 1
  ut asset ask <assetGuid> E-21 --summary-credits 2 -o json`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			request := assetAskRequest{guid: args[0], question: question, photo: photo}
			if len(args) == 2 {
				if cmd.Flags().Changed("question") {
					return errors.New("give the question once, either after the asset GUID or with --question")
				}
				request.question = args[1]
			}
			if cmd.Flags().Changed("photo-credits") {
				request.photoCredits = &photoCredits
			}
			if cmd.Flags().Changed("summary-credits") {
				request.summaryCredits = &summaryCredits
			}
			asked := len(args) == 2 || cmd.Flags().Changed("question")
			if err := request.validate(asked, cmd.Flags().Changed("photo")); err != nil {
				return err
			}
			body, err := request.body()
			if err != nil {
				return err
			}
			api, err := factory()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			return request.run(ctx, api, body, cmd.OutOrStdout(), output.ParseFormat(*format))
		},
	}
	cmd.Flags().StringVarP(&question, "question", "q", "", "Question or fault code, same as the second argument")
	cmd.Flags().StringVar(&photo, "photo", "", "Photo of the machine's screen (JPEG, PNG or WebP, max 5 MiB)")
	cmd.Flags().IntVar(&photoCredits, "photo-credits", 0, "Confirm the exact price in AI credits for reading --photo")
	cmd.Flags().IntVar(&summaryCredits, "summary-credits", 0, "Confirm the exact price in AI credits for an AI-selected answer")
	return cmd
}

func (r *assetAskRequest) validate(asked, withPhoto bool) error {
	if !validPublicGUID(r.guid) {
		return errors.New("invalid assetGuid: must be a non-empty GUID")
	}
	r.question = strings.TrimSpace(r.question)
	if !utf8.ValidString(r.question) || len(utf16.Encode([]rune(r.question))) > assetAskMaxQuestion {
		return fmt.Errorf("the question must be valid text of at most %d characters", assetAskMaxQuestion)
	}
	switch {
	case asked && r.question == "":
		return errors.New("the question is empty")
	case withPhoto && r.photo == "":
		return errors.New("--photo needs a file")
	case withPhoto && asked:
		return errors.New("use either a question or --photo, not both")
	case r.photoCredits != nil && !withPhoto:
		return errors.New("--photo-credits needs --photo")
	case r.summaryCredits != nil && withPhoto:
		return errors.New("read the photo first, then ask about the detected code with --summary-credits")
	case r.summaryCredits != nil && !asked:
		return errors.New("--summary-credits needs a question")
	case r.photoCredits != nil && *r.photoCredits < 0, r.summaryCredits != nil && *r.summaryCredits < 0:
		return errors.New("credits cannot be negative")
	}
	return nil
}

// body leaves the photo out until its price is confirmed. The question is always sent:
// an empty one asks for prices, and the API needs a JSON body.
func (r *assetAskRequest) body() (map[string]any, error) {
	body := map[string]any{"question": r.question}
	if r.photo != "" {
		content, err := security.ReadFile(r.photo, assetAskMaxPhotoBytes)
		if err != nil {
			return nil, fmt.Errorf("cannot read photo %s (max 5 MiB, no symbolic links): %w", security.SafeText(r.photo), err)
		}
		switch http.DetectContentType(content) {
		case "image/jpeg", "image/png", "image/webp":
		default:
			return nil, fmt.Errorf("%s is not a JPEG, PNG or WebP photo", security.SafeText(r.photo))
		}
		if r.photoCredits != nil {
			body["photoBase64"] = base64.StdEncoding.EncodeToString(content)
			body["expectedPhotoCredits"] = *r.photoCredits
		}
	}
	if r.summaryCredits != nil {
		body["expectedSummaryCredits"] = *r.summaryCredits
	}
	return body, nil
}

func (r *assetAskRequest) run(ctx context.Context, api *client.APIClient, body map[string]any, w io.Writer, format output.Format) error {
	paid := r.photoCredits != nil || r.summaryCredits != nil
	if paid {
		api = api.WithMinimumTimeout(assetAskPaidTimeout)
	}
	data, err := api.CallRESTJSON(ctx, http.MethodPost, "/api/asset/"+r.guid+"/ask/manual", body, nil)
	if err != nil {
		return assetAskError(paid, err)
	}
	var answer assetAskAnswer
	if err := json.Unmarshal(data, &answer); err != nil || !answer.valid(r.guid) {
		if paid {
			return errors.New("invalid answer from UteamUP. Credits may have been charged, so check your AI usage before trying again")
		}
		return errors.New("invalid answer from UteamUP")
	}
	if r.photo != "" && r.photoCredits == nil {
		return fmt.Errorf("the photo was not sent. Reading it costs %s. Add --photo-credits %d to confirm",
			creditText(*answer.PhotoCredits), *answer.PhotoCredits)
	}
	if format == output.FormatTable {
		err = answer.print(w, r)
	} else {
		err = output.Print(format, data)
	}
	if err != nil {
		return err
	}
	return answer.failure(r)
}

// valid refuses an answer without sources, another asset's answer and unidentified sources.
func (a *assetAskAnswer) valid(guid string) bool {
	if !strings.EqualFold(a.AssetGUID, guid) || a.CreditsCharged < 0 ||
		a.PhotoCredits == nil || *a.PhotoCredits < 0 || a.SummaryCredits == nil || *a.SummaryCredits < 0 ||
		strings.TrimSpace(a.Answer) != "" && len(a.Citations) == 0 {
		return false
	}
	for _, c := range a.Citations {
		if c.SourceID == "" || !validPublicGUID(c.SourceGUID) || strings.TrimSpace(c.Excerpt) == "" {
			return false
		}
		switch c.SourceType {
		case "Document":
			if c.PageNumber == nil || *c.PageNumber < 1 || c.RevisionNumber == nil {
				return false
			}
		case "Workorder":
		default:
			return false
		}
	}
	return true
}

// failure reports paid work that did not happen, after any free result has been shown.
func (a *assetAskAnswer) failure(r *assetAskRequest) error {
	if a.QuotaBlockedReason != "" {
		return fmt.Errorf("AI credits are not available (%s)", plainTableText(a.QuotaBlockedReason))
	}
	switch a.Error {
	case "":
		return nil
	case "photo_price_required":
		return fmt.Errorf("the photo was not read. The price is now %s. Use --photo-credits %d to confirm", creditText(*a.PhotoCredits), *a.PhotoCredits)
	case "summary_price_changed":
		return fmt.Errorf("the AI answer was not run. The price is now %s. Use --summary-credits %d to confirm", creditText(*a.SummaryCredits), *a.SummaryCredits)
	case "price_changed":
		return errors.New("the price changed before the work started. Run the command with only the asset GUID to see current prices")
	case "invalid_photo":
		return errors.New("the photo was rejected. Use a JPEG, PNG or WebP photo of at most 5 MiB")
	case "invalid_question":
		return errors.New("the question was rejected. Rephrase it")
	case "no_extract":
		if r.photo != "" {
			return errors.New("no fault code was found in the photo. Type the code instead")
		}
		return errors.New("AI found no paragraph that answers the question. Read the sources instead")
	case "provider_unavailable":
		return errors.New("the AI service is not available. Text search still works")
	case "refund_pending":
		return errors.New("the AI work failed and the refund is not confirmed. Check your AI usage before trying again")
	default:
		return fmt.Errorf("UteamUP could not complete the request (%s)", plainTableText(a.Error))
	}
}

func (a *assetAskAnswer) print(w io.Writer, r *assetAskRequest) error {
	var b strings.Builder
	if r.question == "" && r.photo == "" {
		fmt.Fprintf(&b, "Text search: free\nRead a code from a photo: %s (--photo FILE --photo-credits %d)\nAI-selected answer: %s (--summary-credits %d)\n",
			creditText(*a.PhotoCredits), *a.PhotoCredits, creditText(*a.SummaryCredits), *a.SummaryCredits)
		_, err := io.WriteString(w, b.String())
		return err
	}
	if a.DetectedCode != "" {
		fmt.Fprintf(&b, "Code: %s\n\n", plainTableText(a.DetectedCode))
	}
	// A free answer repeats the first source word for word, so only a selected one is shown.
	if answer := strings.TrimSpace(a.Answer); answer != "" &&
		answer != strings.TrimSpace(a.Citations[0].Excerpt+" ["+a.Citations[0].SourceID+"]") {
		b.WriteString("Answer, quoted from the source:\n")
		quoteSource(&b, answer)
		b.WriteString("\n")
	}
	hasManual := false
	for _, c := range a.Citations {
		if c.SourceType == "Document" {
			hasManual = true
			fmt.Fprintf(&b, "[%s] Manual: %s, page %d, version %d", plainTableText(c.SourceID), plainTableText(c.Title), *c.PageNumber, *c.RevisionNumber)
		} else {
			fmt.Fprintf(&b, "[%s] Latest repair: %s", plainTableText(c.SourceID), plainTableText(c.Title))
		}
		b.WriteString(sourceDate(c.SourceUpdatedAtUTC))
		b.WriteString("\n")
		if c.RequiresVisualReview {
			b.WriteString("Check the original page. This text may be missing figures or contain reading errors.\n")
		}
		if c.Route != "" {
			fmt.Fprintf(&b, "Open in the app: %s\n", plainTableText(c.Route))
		}
		quoteSource(&b, c.Excerpt)
		b.WriteString("\n")
	}
	if len(a.Citations) == 0 && a.Error == "" && a.QuotaBlockedReason == "" {
		b.WriteString("No match in the manuals and repairs you can see.\n\n")
	}
	if len(a.UnreadManuals) > 0 {
		b.WriteString("Manuals that are not fully read:\n")
		for _, m := range a.UnreadManuals {
			pages, price := "page count unknown", "price needs measuring first"
			if m.UnreadPages != nil {
				pages = fmt.Sprintf("%d unread pages", *m.UnreadPages)
			}
			if m.EstimatedCredits != nil {
				price = "about " + creditText(*m.EstimatedCredits) + " to read"
			}
			fmt.Fprintf(&b, "- %s, version %d: %s, %s\n", plainTableText(m.Title), m.RevisionNumber, pages, price)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Charged: %s\n", creditText(a.CreditsCharged))
	if hasManual && r.summaryCredits == nil {
		if r.photo == "" {
			fmt.Fprintf(&b, "AI-selected answer: %s. Repeat the question with --summary-credits %d\n", creditText(*a.SummaryCredits), *a.SummaryCredits)
		} else if assetAskCode.MatchString(a.DetectedCode) {
			fmt.Fprintf(&b, "AI-selected answer: %s. Run: ut asset ask %s %s --summary-credits %d\n", creditText(*a.SummaryCredits), r.guid, a.DetectedCode, *a.SummaryCredits)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// quoteSource prints every source line behind a marker, so manual text can neither control
// the terminal nor pass for a message from the CLI.
func quoteSource(b *strings.Builder, text string) {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n", "\u2028", "\n", "\u2029", "\n", "\t", "    ").Replace(text)
	for _, line := range strings.Split(strings.Trim(text, "\n"), "\n") {
		b.WriteString("  | " + plainTableText(line) + "\n")
	}
}

// sourceDate reads the API's UTC time, which can arrive without a zone. An unreadable date
// must not hide the source, so it is reported as unknown.
func sourceDate(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if at, err := time.Parse(layout, value); err == nil && at.Year() > 1 {
			return ", " + at.UTC().Format("2006-01-02 15:04") + " UTC"
		}
	}
	return ", date unknown"
}

func creditText(credits int) string {
	if credits == 1 {
		return "1 AI credit"
	}
	return fmt.Sprintf("%d AI credits", credits)
}

func assetAskError(paid bool, err error) error {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("asset not found in the active company, or it is archived: %w", err)
		case http.StatusForbidden:
			return fmt.Errorf("you need Asset.View and AI.Use to ask about this asset: %w", err)
		}
		if apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 {
			return err
		}
	}
	if paid {
		return fmt.Errorf("the result was not confirmed. Credits may have been charged, so check your AI usage before trying again: %w", err)
	}
	return err
}
