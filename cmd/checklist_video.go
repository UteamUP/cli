package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

const (
	checklistVideoMaxBytes   = 20 << 20
	checklistVideoMaxSeconds = 60

	checklistVideoConsent = "Continue only if you have permission from everyone whose face or name is visible, and for AI analysis of sampled frames."
	checklistVideoWarning = "WARNING: Only sampled frames were analysed. Hazards and safety steps may be missing. Check the whole recording and add what is missing."
	checklistVideoReview  = "Not saved as a checklist. Sign in to the UteamUP web or mobile app as the same user in the same company, open this draft with the same local recording, and review it there. The CLI and API keys cannot approve it."
)

type checklistVideoPrice struct {
	MaximumCredits *int  `json:"maximumCredits"`
	MaxBytes       int64 `json:"maxBytes"`
	MaxSeconds     int   `json:"maxSeconds"`
}

type checklistVideoClip struct {
	File    string `json:"file"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
	URI     string `json:"uri"`
}

type checklistVideoStep struct {
	StepGuid         string              `json:"stepGuid"`
	Content          string              `json:"content"`
	StartMs          *int                `json:"startMs"`
	EndMs            int                 `json:"endMs"`
	EstimatedSeconds int                 `json:"estimatedSeconds"`
	Clip             *checklistVideoClip `json:"clip,omitempty"`
}

type checklistVideoDraft struct {
	DraftGuid            string               `json:"draftGuid"`
	Name                 string               `json:"name"`
	DurationMs           int                  `json:"durationMs"`
	Steps                []checklistVideoStep `json:"steps"`
	EstimatedSeconds     int                  `json:"estimatedSeconds"`
	CreditsCharged       *int                 `json:"creditsCharged"`
	CreditState          string               `json:"creditState"`
	Replayed             bool                 `json:"replayed"`
	SafetyReviewRequired bool                 `json:"safetyReviewRequired"`
	ErrorCode            *string              `json:"errorCode"`
}

func newChecklistFromVideoCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var consent bool
	var ceiling int
	var tenant string
	cmd := &cobra.Command{
		Use:   "from-video <file>",
		Short: "Draft checklist steps from a short MP4 or MOV after showing the price",
		Long: `Draft timed checklist steps from a short MP4 or MOV (at most 20 MiB and 60 seconds).

Without --confirm-privacy this only shows the current credit ceiling. Nothing is
uploaded. To continue, repeat the command with the company and the exact ceiling
you were shown. Use --confirm-privacy only with permission from everyone whose
face or name is visible, and for AI analysis of sampled frames.

Retry with the unchanged file. Identical bytes return the same draft without a
second charge. Sampling can miss hazards and safety steps. A signed-in person
must review the draft in the web or mobile app. There is no approval command.

Needs AI.Use and either Checklist.Create or TaskList.Create.`,
		Example: `  ut checklist from-video pump.mp4
  ut checklist from-video pump.mp4 --tenant <company-guid> --max-credits <shown> --confirm-privacy`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := checklistVideoStyle(*format)
			if err != nil {
				return err
			}
			path, contentType, err := checklistVideoFile(args[0])
			if err != nil {
				return err
			}
			if consent && (!cmd.Flags().Changed("max-credits") || !validPublicGUID(tenant)) {
				return errors.New("--confirm-privacy also needs --tenant and --max-credits exactly as shown by the price. Nothing was sent")
			}
			api, err := factory()
			if err != nil {
				return err
			}
			session, err := api.StartVideoChecklist(cmd.Context())
			if err != nil {
				return err
			}
			if tenant != "" && !strings.EqualFold(tenant, session.Tenant()) {
				return errors.New("the selected company is not the one in --tenant. Nothing was sent")
			}
			data, err := session.Price(cmd.Context())
			if err != nil {
				return fmt.Errorf("no price, so nothing was sent: %w", err)
			}
			var price checklistVideoPrice
			if json.Unmarshal(data, &price) != nil || price.MaximumCredits == nil || *price.MaximumCredits < 0 ||
				price.MaxBytes < 1 || price.MaxBytes > checklistVideoMaxBytes ||
				price.MaxSeconds < 1 || price.MaxSeconds > checklistVideoMaxSeconds {
				return errors.New("invalid price from UteamUP. Nothing was sent")
			}
			if !consent {
				return printChecklistVideoPrice(cmd.OutOrStdout(), style, price, session.Tenant(), path)
			}
			// Keep stdout clean for structured output, and show the price before any upload.
			if err := writeChecklistVideoPrice(cmd.ErrOrStderr(), price, session.Tenant()); err != nil {
				return err
			}
			if ceiling != *price.MaximumCredits {
				return fmt.Errorf("the ceiling is now %d credits, not %d. Nothing was sent", *price.MaximumCredits, ceiling)
			}
			video, err := security.ReadFile(path, price.MaxBytes)
			if err != nil || len(video) == 0 {
				return errors.New("cannot read the recording within the size limit. Nothing was sent")
			}
			data, err = session.Draft(cmd.Context(), video, contentType, ceiling)
			if err != nil {
				return err
			}
			return printChecklistVideoDraft(cmd.OutOrStdout(), style, data, "", path)
		},
	}
	cmd.Flags().BoolVar(&consent, "confirm-privacy", false, "Confirm permission from everyone whose face or name is visible, and for AI analysis of sampled frames")
	cmd.Flags().IntVar(&ceiling, "max-credits", 0, "Exact credit ceiling you were shown and accept")
	cmd.Flags().StringVar(&tenant, "tenant", "", "Company GUID you were shown, so the recording cannot go to another company")
	return cmd
}

func newChecklistVideoDraftCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "video-draft <draft-guid>",
		Short: "Read your own video checklist draft without another AI analysis",
		Long: `Read your own private draft again. This starts no analysis and costs no credits.

Use --file with the same local recording to add a clip reference for each step.
The file is not opened or uploaded, and the CLI cannot check that it matches.
Review and approve in the web or mobile app. There is no approval command.`,
		Example: "  ut checklist video-draft <draft-guid> --file pump.mp4 -o json",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := checklistVideoStyle(*format)
			if err != nil {
				return err
			}
			if !validPublicGUID(args[0]) {
				return errors.New("use the draft GUID from ut checklist from-video")
			}
			path := ""
			if file != "" {
				if path, _, err = checklistVideoFile(file); err != nil {
					return err
				}
			}
			api, err := factory()
			if err != nil {
				return err
			}
			session, err := api.StartVideoChecklist(cmd.Context())
			if err != nil {
				return err
			}
			data, err := session.Read(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return printChecklistVideoDraft(cmd.OutOrStdout(), style, data, args[0], path)
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Same local recording, used only for clip references")
	return cmd
}

func checklistVideoStyle(format string) (string, error) {
	style := strings.ToLower(format)
	switch style {
	case "table", "json", "yaml", "yml":
		return style, nil
	}
	return "", errors.New("choose table, json or yaml")
}

func checklistVideoFile(name string) (path, contentType string, err error) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4":
		contentType = "video/mp4"
	case ".mov":
		contentType = "video/quicktime"
	default:
		return "", "", errors.New("choose an MP4 or MOV file")
	}
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > checklistVideoMaxBytes {
		return "", "", errors.New("choose a regular, non-empty recording of at most 20 MiB")
	}
	path, err = filepath.Abs(name)
	return path, contentType, err
}

func writeChecklistVideoPrice(w io.Writer, price checklistVideoPrice, tenant string) error {
	_, err := fmt.Fprintf(w, "Credit ceiling: %d\nCompany: %s\nLimits: %d bytes, %d seconds\n%s\n",
		*price.MaximumCredits, tenant, price.MaxBytes, price.MaxSeconds, checklistVideoConsent)
	return err
}

func printChecklistVideoPrice(w io.Writer, style string, price checklistVideoPrice, tenant, path string) error {
	if style != "table" {
		return printChecklistVideoData(style, map[string]any{
			"uploaded": false, "tenantGuid": tenant, "maximumCredits": *price.MaximumCredits,
			"maxBytes": price.MaxBytes, "maxSeconds": price.MaxSeconds, "consentRequired": checklistVideoConsent,
		})
	}
	if err := writeChecklistVideoPrice(w, price, tenant); err != nil {
		return err
	}
	file := "<file>"
	if plainTableText(path) == path {
		file = "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	_, err := fmt.Fprintf(w, "Nothing was sent. To accept:\n  ut checklist from-video %s --tenant %s --max-credits %d --confirm-privacy\n",
		file, tenant, *price.MaximumCredits)
	return err
}

func (d checklistVideoDraft) valid(requested string) bool {
	if !validPublicGUID(d.DraftGuid) || (requested != "" && !strings.EqualFold(requested, d.DraftGuid)) ||
		strings.TrimSpace(d.Name) == "" || !d.SafetyReviewRequired ||
		d.DurationMs < 1 || d.DurationMs > checklistVideoMaxSeconds*1000 || len(d.Steps) == 0 ||
		(d.CreditsCharged != nil && *d.CreditsCharged < 0) {
		return false
	}
	seen := map[string]bool{}
	previous := -1
	for _, step := range d.Steps {
		id := strings.ToLower(step.StepGuid)
		if !validPublicGUID(id) || seen[id] || strings.TrimSpace(step.Content) == "" || step.EstimatedSeconds < 1 ||
			step.StartMs == nil || *step.StartMs <= previous || *step.StartMs >= step.EndMs || step.EndMs > d.DurationMs {
			return false
		}
		seen[id] = true
		previous = *step.StartMs
	}
	return true
}

func (d checklistVideoDraft) charge() string {
	if d.CreditsCharged == nil {
		return "not confirmed (" + plainTableText(d.CreditState) + ")"
	}
	return strconv.Itoa(*d.CreditsCharged) + " credits"
}

func (d checklistVideoDraft) failure() error {
	code := plainTableText(*d.ErrorCode)
	next := "No draft is ready."
	switch *d.ErrorCode {
	case "price_changed":
		next = "Run the command without --confirm-privacy to see the new ceiling."
	case "quota_exhausted":
		next = "There are not enough AI credits."
	case "video_busy":
		next = "Try again shortly with the unchanged file."
	case "request_in_progress":
		next = "Analysis is still running. Read the draft again shortly."
	case "request_conflict":
		next = "This recording already has a private draft or request that you cannot open."
	case "malware_detected":
		next = "The security scan rejected the file."
	case "video_constraints_exceeded":
		next = "Use a recording of at most 60 seconds."
	}
	message := fmt.Sprintf("%s (%s). Charged: %s", next, code, d.charge())
	if validPublicGUID(d.DraftGuid) {
		message += ". Draft: " + d.DraftGuid
	}
	return errors.New(message)
}

func printChecklistVideoDraft(w io.Writer, style string, data json.RawMessage, requested, path string) error {
	var draft checklistVideoDraft
	invalid := errors.New("invalid draft from UteamUP. Run the same command with the unchanged file to read it again")
	if json.Unmarshal(data, &draft) != nil {
		return invalid
	}
	if draft.ErrorCode != nil && *draft.ErrorCode != "" {
		return draft.failure()
	}
	if !draft.valid(requested) {
		return invalid
	}
	if path != "" {
		for i := range draft.Steps {
			step := &draft.Steps[i]
			step.Clip = &checklistVideoClip{File: path, StartMs: *step.StartMs, EndMs: step.EndMs,
				URI: checklistVideoURI(path, *step.StartMs, step.EndMs)}
		}
	}
	if style != "table" {
		return printChecklistVideoData(style, struct {
			checklistVideoDraft
			Warning string `json:"warning"`
			Review  string `json:"review"`
		}{draft, checklistVideoWarning, checklistVideoReview})
	}
	out := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(out, checklistVideoWarning)
	fmt.Fprintf(out, "Draft: %s\nID: %s\nCharged: %s\n", plainTableText(draft.Name), draft.DraftGuid, draft.charge())
	if draft.Replayed {
		fmt.Fprintln(out, "Existing draft returned. No new analysis.")
	}
	if path != "" {
		fmt.Fprintf(out, "Local recording: %s\n", plainTableText(path))
	}
	fmt.Fprintln(out, "#\tClip (seconds)\tEstimate\tStep")
	for i, step := range draft.Steps {
		fmt.Fprintf(out, "%d\t%s–%s\t%d s\t%s\n", i+1, checklistVideoSeconds(*step.StartMs), checklistVideoSeconds(step.EndMs),
			step.EstimatedSeconds, plainTableText(step.Content))
	}
	fmt.Fprintln(out, checklistVideoReview)
	return out.Flush()
}

func checklistVideoSeconds(ms int) string { return fmt.Sprintf("%d.%03d", ms/1000, ms%1000) }

// checklistVideoURI uses a media fragment, so a player shows only [start,end).
func checklistVideoURI(path string, start, end int) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String() + "#t=" + checklistVideoSeconds(start) + "," + checklistVideoSeconds(end)
}

func printChecklistVideoData(style string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return output.Print(output.ParseFormat(style), data)
}
