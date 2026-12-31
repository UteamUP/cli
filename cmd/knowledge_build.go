package cmd

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"golang.org/x/term"
)

const (
	knowledgeBuildsPath = "/api/KnowledgeArticle/builds"
	// The mention-search endpoints return at most this many matches.
	knowledgeLookupLimit = 20
	knowledgeSourceKinds = "document, workorder, failure or rootCauseAnalysis"
)

// knowledgeLocales mirrors KnowledgeConstants.SupportedLocales in the backend.
var knowledgeLocales = []string{"en", "is", "pl", "de", "es", "fr", "da", "sv", "fo", "nb", "pt", "hi", "zh"}

type knowledgeClientFactory func() (*client.APIClient, error)

type knowledgeBuildSource struct {
	Kind       string `json:"kind"`
	SourceGUID string `json:"sourceGuid"`
}

type knowledgeQuote struct {
	RequestGUID    string `json:"requestGuid"`
	QuoteGUID      string `json:"quoteGuid"`
	MaximumCredits *int   `json:"maximumCredits"`
	Lines          []struct {
		Key     string `json:"key"`
		Units   int    `json:"units"`
		Credits int    `json:"credits"`
	} `json:"lines"`
	ExpiresAtUTC time.Time `json:"expiresAtUtc"`
}

type knowledgeCitation struct {
	Kind       string `json:"kind"`
	SourceGUID string `json:"sourceGuid"`
	Version    string `json:"version"`
}

type knowledgeSection struct {
	SectionGUID string              `json:"sectionGuid"`
	Heading     string              `json:"heading"`
	Before      string              `json:"before"`
	After       string              `json:"after"`
	Citations   []knowledgeCitation `json:"citations"`
	Conflict    bool                `json:"conflict"`
}

type knowledgeBuildState struct {
	BuildGUID   string             `json:"buildGuid"`
	Status      string             `json:"status"`
	ArticleGUID string             `json:"articleGuid"`
	ErrorCode   string             `json:"errorCode"`
	Sections    []knowledgeSection `json:"sections"`
}

type knowledgeCandidate struct {
	GUID  string `json:"guid"`
	Label string `json:"label"`
	Name  string `json:"name"`
	Code  string `json:"code"`
}

func (c knowledgeCandidate) title() string {
	if c.Label != "" {
		return c.Label
	}
	return c.Name
}

func newKnowledgeBuildCmd(factory knowledgeClientFactory, format *string, requireHuman func(*cobra.Command) error) *cobra.Command {
	var space, article, locale, requestGUID, quoteGUID string
	var sources []string
	var estimateOnly bool
	var acceptCap int
	subjects := map[string]*string{"asset": new(string), "part": new(string), "tool": new(string), "chemical": new(string)}

	cmd := &cobra.Command{
		Use:   "build",
		Short: "Estimate or start a knowledge article build from manuals and maintenance history",
		Long: `Build a knowledge article proposal from selected documents and maintenance records.

--estimate only returns the price. Without it, the exact credit cap is shown and a
person must accept it before the build starts. To start an estimate you have already
reviewed, or to retry after a timeout, repeat the same inputs with its --request-guid,
--quote-guid and --accept-cap.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := knowledgeFormat(*format)
			if err != nil {
				return err
			}
			subjectType, subjectRef, err := pickKnowledgeSubject(subjects)
			if err != nil {
				return err
			}
			if !containsString(knowledgeLocales, locale) {
				return fmt.Errorf("--locale must be one of %s", strings.Join(knowledgeLocales, ", "))
			}
			if article != "" && !validPublicGUID(article) {
				return errors.New("--article must be a knowledge article GUID")
			}
			quoted := quoteGUID != "" || cmd.Flags().Changed("accept-cap")
			if quoted && (estimateOnly || !validPublicGUID(quoteGUID) || !validPublicGUID(requestGUID) ||
				!cmd.Flags().Changed("accept-cap") || acceptCap < 0) {
				return errors.New("to start a reviewed quote, supply --request-guid, --quote-guid and --accept-cap from the same estimate, without --estimate")
			}
			if requestGUID == "" {
				if requestGUID, err = newKnowledgeGUID(); err != nil {
					return err
				}
			} else if !validPublicGUID(requestGUID) {
				return errors.New("--request-guid must be a non-empty GUID")
			}
			if !quoted && !estimateOnly {
				if err := requireHuman(cmd); err != nil {
					return fmt.Errorf("%w. Use --estimate to see the price first", err)
				}
			}

			api, err := factory()
			if err != nil {
				return err
			}
			subjectGUID, err := resolveKnowledgeRef(cmd, api, subjectType, subjectRef)
			if err != nil {
				return err
			}
			if len(sources) == 0 {
				return missingKnowledgeSources(cmd, api, subjectType, subjectGUID)
			}
			selected, err := resolveKnowledgeSources(cmd, api, sources)
			if err != nil {
				return err
			}
			spaceGUID, err := resolveKnowledgeSpace(cmd, api, space)
			if err != nil {
				return err
			}

			body := map[string]any{
				"requestGuid": requestGUID, "subjectType": subjectType, "subjectGuid": subjectGUID,
				"spaceGuid": spaceGUID, "locale": locale, "sources": selected,
			}
			if article != "" {
				body["articleGuid"] = article
			}

			if !quoted {
				quote, err := estimateKnowledgeBuild(cmd, api, body, requestGUID)
				if err != nil {
					return err
				}
				if estimateOnly {
					return printKnowledgeQuote(cmd.OutOrStdout(), style, quote)
				}
				// The prompt goes to stderr so -o json keeps stdout parseable.
				if err := printKnowledgeQuote(cmd.ErrOrStderr(), "table", quote); err != nil {
					return err
				}
				ok, err := askKnowledge(bufio.NewReader(cmd.InOrStdin()), cmd.ErrOrStderr(),
					fmt.Sprintf("Accept a maximum of %d credits and start the build? [y/N]: ", *quote.MaximumCredits))
				if err != nil {
					return err
				}
				if !ok {
					return errors.New("build cancelled. No credits were accepted")
				}
				quoteGUID, acceptCap = quote.QuoteGUID, *quote.MaximumCredits
			}

			body["quoteGuid"], body["maximumCredits"] = quoteGUID, acceptCap
			data, err := api.CallREST(cmd.Context(), http.MethodPost, knowledgeBuildsPath, body, nil, "knowledge.build")
			if err != nil {
				return knowledgeStartError(err, requestGUID, quoteGUID, acceptCap)
			}
			state, err := parseKnowledgeBuild(data, "")
			if err != nil {
				return fmt.Errorf("the build start was not confirmed. Retry the same inputs with --request-guid %s --quote-guid %s --accept-cap %d: %w", requestGUID, quoteGUID, acceptCap, err)
			}
			return printKnowledgeBuild(cmd.OutOrStdout(), style, state)
		},
	}

	cmd.Flags().StringVar(subjects["asset"], "asset", "", "Asset name, code or GUID")
	cmd.Flags().StringVar(subjects["part"], "part", "", "Part name or GUID")
	cmd.Flags().StringVar(subjects["tool"], "tool", "", "Tool name or GUID")
	cmd.Flags().StringVar(subjects["chemical"], "chemical", "", "Chemical name or GUID")
	cmd.Flags().StringVar(&space, "space", "", "Knowledge space name or GUID. Optional when you can edit only one")
	cmd.Flags().StringVar(&article, "article", "", "Existing article GUID to propose changes to")
	cmd.Flags().StringVar(&locale, "locale", "en", "Article language: "+strings.Join(knowledgeLocales, ", "))
	cmd.Flags().StringArrayVar(&sources, "source", nil, "Source as kind:guid, repeatable. Kinds: "+knowledgeSourceKinds+". workorder also accepts a ticket number")
	cmd.Flags().StringVar(&requestGUID, "request-guid", "", "Request GUID from an earlier estimate or attempt")
	cmd.Flags().StringVar(&quoteGUID, "quote-guid", "", "Quote GUID from the reviewed estimate")
	cmd.Flags().IntVar(&acceptCap, "accept-cap", 0, "Exact maximumCredits a person accepted from the reviewed estimate")
	cmd.Flags().BoolVar(&estimateOnly, "estimate", false, "Show the price without starting the build")
	return cmd
}

func newKnowledgeProposalCmd(factory knowledgeClientFactory, format *string, requireHuman func(*cobra.Command) error) *cobra.Command {
	root := &cobra.Command{Use: "proposal", Short: "Review a knowledge build proposal", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}

	root.AddCommand(&cobra.Command{
		Use: "view <build-guid>", Short: "Show the proposed changes, sources and conflicts", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := knowledgeFormat(*format)
			if err != nil {
				return err
			}
			if !validPublicGUID(args[0]) {
				return errors.New("supply a knowledge build GUID")
			}
			api, err := factory()
			if err != nil {
				return err
			}
			state, err := getKnowledgeProposal(cmd, api, args[0])
			if err != nil {
				return err
			}
			return printKnowledgeBuild(cmd.OutOrStdout(), style, state)
		},
	})

	var operationGUID string
	approve := &cobra.Command{
		Use: "approve <build-guid>", Short: "Personally select and approve proposed sections", Args: cobra.ExactArgs(1),
		Long: `Review the proposal and choose which sections to accept. Nothing is preselected.
Needs a terminal and a personal sign-in. API keys and scripts cannot approve.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !validPublicGUID(args[0]) || operationGUID != "" && !validPublicGUID(operationGUID) {
				return errors.New("supply a knowledge build GUID, and a valid --operation-guid when retrying")
			}
			if err := requireHuman(cmd); err != nil {
				return err
			}
			api, err := factory()
			if err != nil {
				return err
			}
			return approveKnowledgeProposal(cmd, api, args[0], operationGUID)
		},
	}
	approve.Flags().StringVar(&operationGUID, "operation-guid", "", "Operation GUID from an unconfirmed approval, to retry the same selection")
	root.AddCommand(approve)
	return root
}

func approveKnowledgeProposal(cmd *cobra.Command, api *client.APIClient, buildGUID, operationGUID string) error {
	out := cmd.OutOrStdout()
	// One reader for the whole review. A new one per prompt would drop buffered input.
	in := bufio.NewReader(cmd.InOrStdin())
	for {
		state, err := getKnowledgeProposal(cmd, api, buildGUID)
		if err != nil {
			return err
		}
		if err := printKnowledgeBuild(out, "table", state); err != nil {
			return err
		}
		// A retry may find the first attempt applied. The server replays the operation.
		if state.Status != "proposed" && (operationGUID == "" || state.Status != "applied") {
			return fmt.Errorf("this build is %s and cannot be approved", state.Status)
		}
		if len(state.Sections) == 0 {
			return errors.New("there are no proposed sections to approve")
		}
		selected, err := selectKnowledgeSections(in, out, state.Sections)
		if err != nil {
			return err
		}
		if operationGUID == "" {
			if operationGUID, err = newKnowledgeGUID(); err != nil {
				return err
			}
		}
		data, err := api.CallREST(cmd.Context(), http.MethodPost, knowledgeBuildsPath+"/"+buildGUID+"/approve",
			map[string]any{"operationGuid": operationGUID, "acceptedSectionGuids": selected}, nil, "knowledge.approve")
		if knowledgeStatus(err) == http.StatusConflict {
			operationGUID = ""
			if _, err := fmt.Fprintln(out, "\nThe proposal or article changed. Nothing was approved and your choices were cleared. Review the current version."); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			if !knowledgeUncertain(err) {
				return knowledgeError(err)
			}
			return fmt.Errorf("the approval was not confirmed. Check ut knowledge build-status %s, then retry the same selection with --operation-guid %s: %w", buildGUID, operationGUID, err)
		}
		result, err := parseKnowledgeBuild(data, buildGUID)
		if err != nil || result.Status != "applied" {
			return fmt.Errorf("the approval was not confirmed. Check ut knowledge build-status %s, then retry the same selection with --operation-guid %s", buildGUID, operationGUID)
		}
		_, err = fmt.Fprintf(out, "\nApproved %d section(s). Article: %s\n", len(selected), plainTableText(result.ArticleGUID))
		return err
	}
}

func selectKnowledgeSections(in *bufio.Reader, out io.Writer, sections []knowledgeSection) ([]string, error) {
	if _, err := fmt.Fprint(out, "\nSections to accept, as numbers separated by commas (none selected, Enter cancels): "); err != nil {
		return nil, err
	}
	line, err := readKnowledgeLine(in)
	if err != nil {
		return nil, err
	}
	var selected []string
	conflicts := 0
	seen := map[int]bool{}
	for _, item := range strings.Split(line, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		n, err := strconv.Atoi(item)
		if err != nil || n < 1 || n > len(sections) || seen[n] {
			return nil, fmt.Errorf("choose each section once, by number from 1 to %d. Nothing was approved", len(sections))
		}
		seen[n] = true
		selected = append(selected, sections[n-1].SectionGUID)
		if sections[n-1].Conflict {
			conflicts++
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("approval cancelled. Nothing was approved")
	}
	question := fmt.Sprintf("Approve %d section(s)? [y/N]: ", len(selected))
	if conflicts > 0 {
		question = fmt.Sprintf("%d of your %d section(s) have conflicting sources. Approve anyway? [y/N]: ", conflicts, len(selected))
	}
	ok, err := askKnowledge(in, out, question)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("approval cancelled. Nothing was approved")
	}
	return selected, nil
}

// requireKnowledgeReviewer keeps scripts, assistants and API keys away from decisions that
// belong to a person. The server enforces its own authorization as well.
func requireKnowledgeReviewer(cmd *cobra.Command) error {
	in, ok := cmd.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(os.Stderr.Fd())) {
		return errors.New("a person must confirm this in a terminal")
	}
	token, err := auth.LoadToken()
	if err != nil {
		return err
	}
	if token == nil || auth.IsAPIKeyPrincipal(token) {
		return errors.New("sign in as yourself. An API key cannot confirm this")
	}
	return nil
}

func pickKnowledgeSubject(subjects map[string]*string) (string, string, error) {
	var kind, ref string
	for name, value := range subjects {
		if v := strings.TrimSpace(*value); v != "" {
			if kind != "" {
				return "", "", errors.New("use only one of --asset, --part, --tool or --chemical")
			}
			kind, ref = name, v
		}
	}
	if kind == "" {
		return "", "", errors.New("choose what the article is about with --asset, --part, --tool or --chemical")
	}
	return kind, ref, nil
}

// resolveKnowledgeRef accepts a GUID or an exact name or code. A paid build must not
// start from a guess, so partial matches are only listed.
func resolveKnowledgeRef(cmd *cobra.Command, api *client.APIClient, kind, ref string) (string, error) {
	if validPublicGUID(ref) {
		return ref, nil
	}
	data, err := api.CallREST(cmd.Context(), http.MethodGet, "/api/"+kind+"/mention-search",
		map[string]any{"query": ref, "limit": knowledgeLookupLimit}, nil, "knowledge.lookup")
	if err != nil {
		return "", err
	}
	var found []knowledgeCandidate
	if json.Unmarshal(data, &found) != nil {
		return "", fmt.Errorf("could not read the %s lookup. Use its GUID", kind)
	}
	return chooseKnowledgeCandidate(kind, ref, found, len(found) >= knowledgeLookupLimit)
}

func resolveKnowledgeSpace(cmd *cobra.Command, api *client.APIClient, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if validPublicGUID(ref) {
		return ref, nil
	}
	data, err := api.CallREST(cmd.Context(), http.MethodGet, "/api/knowledgespace", nil, nil, "knowledge.spaces")
	if err != nil {
		return "", err
	}
	var spaces []struct {
		knowledgeCandidate
		CanEdit bool `json:"canEdit"`
	}
	if json.Unmarshal(data, &spaces) != nil {
		return "", errors.New("could not read the knowledge spaces. Use --space with a GUID")
	}
	var editable []knowledgeCandidate
	for _, s := range spaces {
		if s.CanEdit {
			editable = append(editable, s.knowledgeCandidate)
		}
	}
	if ref == "" {
		if len(editable) == 1 && validPublicGUID(editable[0].GUID) {
			return editable[0].GUID, nil
		}
		return "", fmt.Errorf("choose a knowledge space you can edit with --space%s", listKnowledgeCandidates(editable))
	}
	return chooseKnowledgeCandidate("knowledge space", ref, editable, false)
}

func chooseKnowledgeCandidate(kind, ref string, found []knowledgeCandidate, truncated bool) (string, error) {
	var exact []knowledgeCandidate
	for _, c := range found {
		if strings.EqualFold(strings.TrimSpace(c.title()), ref) || c.Code != "" && strings.EqualFold(strings.TrimSpace(c.Code), ref) {
			exact = append(exact, c)
		}
	}
	switch {
	case len(exact) == 1 && !truncated && validPublicGUID(exact[0].GUID):
		return exact[0].GUID, nil
	case len(exact) > 0:
		return "", fmt.Errorf("%s %q is ambiguous. Use a GUID%s", kind, ref, listKnowledgeCandidates(found))
	case len(found) > 0:
		return "", fmt.Errorf("no exact match for %s %q. Use a GUID or the full name%s", kind, ref, listKnowledgeCandidates(found))
	}
	return "", fmt.Errorf("no %s named %q that you can use in this company", kind, ref)
}

func listKnowledgeCandidates(found []knowledgeCandidate) string {
	var b strings.Builder
	for _, c := range found {
		fmt.Fprintf(&b, "\n  %s  %s", plainTableText(c.GUID), plainTableText(c.title()))
		if c.Code != "" {
			fmt.Fprintf(&b, " (%s)", plainTableText(c.Code))
		}
	}
	return b.String()
}

func resolveKnowledgeSources(cmd *cobra.Command, api *client.APIClient, raw []string) ([]knowledgeBuildSource, error) {
	sources := make([]knowledgeBuildSource, 0, len(raw))
	for _, item := range raw {
		kind, ref, ok := strings.Cut(strings.TrimSpace(item), ":")
		ref = strings.TrimSpace(ref)
		if !ok || ref == "" || !containsString([]string{"document", "workorder", "failure", "rootCauseAnalysis"}, kind) {
			return nil, fmt.Errorf("invalid --source %q. Use kind:guid with %s", item, knowledgeSourceKinds)
		}
		if !validPublicGUID(ref) {
			if kind != "workorder" {
				return nil, fmt.Errorf("--source %q needs a GUID", item)
			}
			guid, err := resolveKnowledgeRef(cmd, api, kind, ref)
			if err != nil {
				return nil, err
			}
			ref = guid
		}
		source := knowledgeBuildSource{Kind: kind, SourceGUID: strings.ToLower(ref)}
		for _, s := range sources {
			if s == source {
				return nil, fmt.Errorf("--source %q is listed more than once", item)
			}
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// missingKnowledgeSources never picks sources for the user. It lists attached documents instead.
func missingKnowledgeSources(cmd *cobra.Command, api *client.APIClient, kind, guid string) error {
	const message = "select at least one --source"
	data, err := api.CallREST(cmd.Context(), http.MethodGet, "/api/"+kind+"/by-guid/"+guid+"/documents", nil, nil, "knowledge.documents")
	if err != nil {
		return fmt.Errorf("%s. The attached documents could not be listed: %w", message, err)
	}
	var documents []struct {
		GUID     string `json:"guid"`
		FileName string `json:"fileName"`
	}
	if json.Unmarshal(data, &documents) != nil || len(documents) == 0 {
		return errors.New(message + " as kind:guid with " + knowledgeSourceKinds)
	}
	var b strings.Builder
	for _, d := range documents {
		fmt.Fprintf(&b, "\n  --source document:%s  %s", plainTableText(d.GUID), plainTableText(d.FileName))
	}
	return fmt.Errorf("%s. Attached documents:%s", message, b.String())
}

func estimateKnowledgeBuild(cmd *cobra.Command, api *client.APIClient, body map[string]any, requestGUID string) (*knowledgeQuote, error) {
	data, err := api.CallREST(cmd.Context(), http.MethodPost, knowledgeBuildsPath+"/estimate", body, nil, "knowledge.estimate")
	if err != nil {
		return nil, knowledgeError(err)
	}
	var quote knowledgeQuote
	if json.Unmarshal(data, &quote) != nil || !validPublicGUID(quote.QuoteGUID) || quote.MaximumCredits == nil ||
		*quote.MaximumCredits < 0 || *quote.MaximumCredits > math.MaxInt32 || quote.ExpiresAtUTC.IsZero() {
		return nil, errors.New("the server did not return a usable price. Nothing was started")
	}
	quote.RequestGUID = requestGUID
	return &quote, nil
}

func getKnowledgeProposal(cmd *cobra.Command, api *client.APIClient, buildGUID string) (*knowledgeBuildState, error) {
	data, err := api.CallREST(cmd.Context(), http.MethodGet, knowledgeBuildsPath+"/"+buildGUID+"/proposal", nil, nil, "knowledge.proposal")
	if err != nil {
		return nil, knowledgeError(err)
	}
	return parseKnowledgeBuild(data, buildGUID)
}

func parseKnowledgeBuild(data json.RawMessage, buildGUID string) (*knowledgeBuildState, error) {
	invalid := errors.New("the server returned an unexpected knowledge build")
	var state knowledgeBuildState
	if json.Unmarshal(data, &state) != nil || !validPublicGUID(state.BuildGUID) ||
		buildGUID != "" && !strings.EqualFold(buildGUID, state.BuildGUID) ||
		!containsString([]string{"queued", "running", "proposed", "applied", "failed", "obsolete"}, state.Status) {
		return nil, invalid
	}
	seen := map[string]bool{}
	for _, s := range state.Sections {
		id := strings.ToLower(s.SectionGUID)
		if !validPublicGUID(id) || seen[id] {
			return nil, invalid
		}
		seen[id] = true
	}
	return &state, nil
}

func printKnowledgeQuote(out io.Writer, style string, quote *knowledgeQuote) error {
	if style != "table" {
		return writeKnowledgeData(out, style, quote)
	}
	var b strings.Builder
	for _, l := range quote.Lines {
		fmt.Fprintf(&b, "%s: %d units, %d credits\n", plainTableText(l.Key), l.Units, l.Credits)
	}
	fmt.Fprintf(&b, "Maximum credits: %d\nPrice valid until: %s\nRequest GUID: %s\nQuote GUID: %s\n",
		*quote.MaximumCredits, quote.ExpiresAtUTC.UTC().Format(time.RFC3339), quote.RequestGUID, quote.QuoteGUID)
	_, err := io.WriteString(out, b.String())
	return err
}

func printKnowledgeBuild(out io.Writer, style string, state *knowledgeBuildState) error {
	if style != "table" {
		return writeKnowledgeData(out, style, state)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Build: %s\nStatus: %s\n", state.BuildGUID, state.Status)
	if state.ArticleGUID != "" {
		fmt.Fprintf(&b, "Article: %s\n", plainTableText(state.ArticleGUID))
	}
	if state.ErrorCode != "" {
		fmt.Fprintf(&b, "Error: %s\n", plainTableText(state.ErrorCode))
	}
	for i, s := range state.Sections {
		fmt.Fprintf(&b, "\n[%d] %s\n", i+1, plainTableText(s.Heading))
		if s.Conflict {
			b.WriteString("  CONFLICT: the sources disagree. Compare the versions below.\n")
		}
		writeKnowledgeText(&b, "Before", s.Before)
		writeKnowledgeText(&b, "After", s.After)
		for _, c := range s.Citations {
			fmt.Fprintf(&b, "  Source: %s %s, version %s\n", plainTableText(c.Kind), plainTableText(c.SourceGUID), plainTableText(c.Version))
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// writeKnowledgeText keeps line breaks but never lets source text control the terminal.
func writeKnowledgeText(b *strings.Builder, label, text string) {
	fmt.Fprintf(b, "  %s:\n", label)
	if strings.TrimSpace(text) == "" {
		b.WriteString("    (empty)\n")
		return
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		fmt.Fprintf(b, "    %s\n", plainTableText(line))
	}
}

func writeKnowledgeData(out io.Writer, style string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if out == io.Writer(os.Stdout) {
		return output.Print(output.ParseFormat(style), data)
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
}

func knowledgeFormat(format string) (string, error) {
	switch s := strings.ToLower(format); s {
	case "table", "json", "yaml", "yml":
		return s, nil
	}
	return "", errors.New("choose table, json or yaml")
}

func askKnowledge(in *bufio.Reader, out io.Writer, question string) (bool, error) {
	if _, err := fmt.Fprint(out, question); err != nil {
		return false, err
	}
	line, err := readKnowledgeLine(in)
	if err != nil {
		return false, err
	}
	line = strings.ToLower(line)
	return line == "y" || line == "yes", nil
}

func readKnowledgeLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func knowledgeStatus(err error) int {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode
	}
	return 0
}

// knowledgeUncertain reports whether the server may have acted despite the error.
func knowledgeUncertain(err error) bool {
	status := knowledgeStatus(err)
	return status == 0 || status == http.StatusRequestTimeout || status >= 500 && status != http.StatusNotImplemented
}

func knowledgeStartError(err error, requestGUID, quoteGUID string, maximum int) error {
	if knowledgeUncertain(err) {
		return fmt.Errorf("the build start was not confirmed. Retry the same inputs with --request-guid %s --quote-guid %s --accept-cap %d: %w", requestGUID, quoteGUID, maximum, err)
	}
	if knowledgeStatus(err) == http.StatusConflict {
		return fmt.Errorf("the quote or sources changed. Run a new --estimate and review the price again: %w", err)
	}
	return knowledgeError(err)
}

func knowledgeError(err error) error {
	switch knowledgeStatus(err) {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("you do not have access to knowledge builds here: %w", err)
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return fmt.Errorf("not found, or knowledge builds are not available on this server yet: %w", err)
	}
	return err
}

func newKnowledgeGUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("could not create a request GUID: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func containsString(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
