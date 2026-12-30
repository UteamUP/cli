package cmd

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
)

type knowledgeBuildSource struct {
	Kind       string `json:"kind"`
	SourceGUID string `json:"sourceGuid"`
}

type knowledgeBuildRequestBody struct {
	RequestGUID    string                 `json:"requestGuid"`
	SubjectType    string                 `json:"subjectType"`
	SubjectGUID    string                 `json:"subjectGuid"`
	SpaceGUID      string                 `json:"spaceGuid"`
	ArticleGUID    string                 `json:"articleGuid,omitempty"`
	Locale         string                 `json:"locale"`
	Sources        []knowledgeBuildSource `json:"sources"`
	QuoteGUID      string                 `json:"quoteGuid,omitempty"`
	MaximumCredits *float64               `json:"maximumCredits,omitempty"`
}

type knowledgeBuildEstimateLine struct {
	Key     string  `json:"key"`
	Units   float64 `json:"units"`
	Credits float64 `json:"credits"`
}

type knowledgeBuildEstimateResponse struct {
	QuoteGUID      string                       `json:"quoteGuid"`
	MaximumCredits float64                      `json:"maximumCredits"`
	Lines          []knowledgeBuildEstimateLine `json:"lines"`
	ExpiresAtUTC   string                       `json:"expiresAtUtc"`
}

type knowledgeProposalCitation struct {
	Kind       string `json:"kind"`
	SourceGUID string `json:"sourceGuid"`
	Version    string `json:"version"`
}

type knowledgeProposalSection struct {
	SectionGUID string                      `json:"sectionGuid"`
	Heading     string                      `json:"heading"`
	Before      string                      `json:"before"`
	After       string                      `json:"after"`
	Citations   []knowledgeProposalCitation `json:"citations"`
	Conflict    bool                        `json:"conflict"`
}

type knowledgeBuildStatusResponse struct {
	BuildGUID   string                     `json:"buildGuid"`
	Status      string                     `json:"status"`
	ArticleGUID string                     `json:"articleGuid,omitempty"`
	ErrorCode   string                     `json:"errorCode,omitempty"`
	Sections    []knowledgeProposalSection `json:"sections,omitempty"`
}

type knowledgeProposalApproveBody struct {
	OperationGUID        string   `json:"operationGuid"`
	AcceptedSectionGUIDs []string `json:"acceptedSectionGuids"`
}

func newKnowledgeBuildCmd(clientFactory func() (*client.APIClient, error)) *cobra.Command {
	var assetRef, partRef, toolRef, chemicalRef string
	var spaceRef, articleGUID, locale, requestGUID string
	var sources []string
	var estimateOnly, acceptCap bool

	cmd := &cobra.Command{
		Use:   "build",
		Short: "Estimate or request a knowledge article build",
		RunE: func(cmd *cobra.Command, args []string) error {
			apiClient, err := clientFactory()
			if err != nil {
				return err
			}

			subjectType, subjectRef, err := pickKnowledgeSubject(assetRef, partRef, toolRef, chemicalRef)
			if err != nil {
				return err
			}
			if strings.TrimSpace(spaceRef) == "" {
				return fmt.Errorf("--space is required")
			}

			subjectGUID, err := resolveKnowledgeNamedGUID(apiClient, subjectType, subjectRef)
			if err != nil {
				return err
			}
			spaceGUID, err := resolveKnowledgeNamedGUID(apiClient, "knowledgespace", spaceRef)
			if err != nil {
				return err
			}

			parsedSources, err := parseKnowledgeBuildSources(sources)
			if err != nil {
				return err
			}

			if strings.TrimSpace(requestGUID) == "" {
				requestGUID = newKnowledgeUUID()
			}

			reqBody := knowledgeBuildRequestBody{
				RequestGUID: requestGUID,
				SubjectType: subjectType,
				SubjectGUID: subjectGUID,
				SpaceGUID:   spaceGUID,
				ArticleGUID: strings.TrimSpace(articleGUID),
				Locale:      locale,
				Sources:     parsedSources,
			}

			estResp, err := postKnowledgeBuildEstimate(apiClient, reqBody)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if estimateOnly {
				return printKnowledgeJSON(out, estResp)
			}

			if !acceptCap {
				ok, err := promptHumanCapAcceptance(cmd.InOrStdin(), out, estResp)
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("build cancelled: credit cap %.2f not accepted", estResp.MaximumCredits)
				}
			}

			reqBody.QuoteGUID = estResp.QuoteGUID
			maxCredits := estResp.MaximumCredits
			reqBody.MaximumCredits = &maxCredits

			buildResp, err := postKnowledgeBuildRequest(apiClient, reqBody)
			if err != nil {
				return err
			}
			return printKnowledgeJSON(out, buildResp)
		},
	}

	cmd.Flags().StringVar(&assetRef, "asset", "", "Asset name or GUID")
	cmd.Flags().StringVar(&partRef, "part", "", "Part name or GUID")
	cmd.Flags().StringVar(&toolRef, "tool", "", "Tool name or GUID")
	cmd.Flags().StringVar(&chemicalRef, "chemical", "", "Chemical name or GUID")
	cmd.Flags().StringVar(&spaceRef, "space", "", "Knowledge space name or GUID")
	cmd.Flags().StringVar(&articleGUID, "article", "", "Existing knowledge article GUID (optional)")
	cmd.Flags().StringVar(&locale, "locale", "en", "Target locale")
	cmd.Flags().StringArrayVar(&sources, "source", nil, "Build source as kind:guid (document, workorder, failure, rootCauseAnalysis)")
	cmd.Flags().StringVar(&requestGUID, "request-guid", "", "Stable request GUID for retries")
	cmd.Flags().BoolVar(&estimateOnly, "estimate", false, "Only estimate credits without starting the build")
	cmd.Flags().BoolVar(&acceptCap, "accept-cap", false, "Explicitly accept the quoted maximumCredits cap")

	return cmd
}

func newKnowledgeProposalCmd(clientFactory func() (*client.APIClient, error)) *cobra.Command {
	proposalCmd := &cobra.Command{
		Use:   "proposal",
		Short: "View or approve a knowledge build proposal",
	}

	viewCmd := &cobra.Command{
		Use:   "view <buildGuid>",
		Short: "View a knowledge build proposal",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			apiClient, err := clientFactory()
			if err != nil {
				return err
			}
			prop, err := getKnowledgeBuildProposal(apiClient, args[0])
			if err != nil {
				return err
			}
			renderKnowledgeProposal(cmd.OutOrStdout(), prop)
			return nil
		},
	}

	approveCmd := &cobra.Command{
		Use:   "approve <buildGuid>",
		Short: "Interactively review and approve selected proposal sections",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			apiClient, err := clientFactory()
			if err != nil {
				return err
			}
			buildGUID := args[0]
			in := cmd.InOrStdin()
			out := cmd.OutOrStdout()

			for {
				prop, err := getKnowledgeBuildProposal(apiClient, buildGUID)
				if err != nil {
					return err
				}
				renderKnowledgeProposal(out, prop)

				selected, confirmed, err := promptHumanProposalSelection(in, out, prop.Sections)
				if err != nil {
					return err
				}
				if !confirmed {
					return fmt.Errorf("proposal approval cancelled")
				}

				body := knowledgeProposalApproveBody{
					OperationGUID:        newKnowledgeUUID(),
					AcceptedSectionGUIDs: selected,
				}
				statusCode, respBody, err := postKnowledgeProposalApprove(apiClient, buildGUID, body)
				if statusCode == http.StatusConflict {
					fmt.Fprintln(out, "Proposal changed (409 Conflict). Clearing selections and refreshing...")
					continue
				}
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "Approved %d section(s): %s\n", len(selected), strings.TrimSpace(string(respBody)))
				return nil
			}
		},
	}

	proposalCmd.AddCommand(viewCmd)
	proposalCmd.AddCommand(approveCmd)
	return proposalCmd
}

func pickKnowledgeSubject(assetRef, partRef, toolRef, chemicalRef string) (string, string, error) {
	candidates := []struct {
		kind string
		val  string
	}{
		{"asset", strings.TrimSpace(assetRef)},
		{"part", strings.TrimSpace(partRef)},
		{"tool", strings.TrimSpace(toolRef)},
		{"chemical", strings.TrimSpace(chemicalRef)},
	}
	var chosenKind, chosenVal string
	count := 0
	for _, c := range candidates {
		if c.val != "" {
			chosenKind = c.kind
			chosenVal = c.val
			count++
		}
	}
	if count == 0 {
		return "", "", fmt.Errorf("one of --asset, --part, --tool, or --chemical is required")
	}
	if count > 1 {
		return "", "", fmt.Errorf("specify only one of --asset, --part, --tool, or --chemical")
	}
	return chosenKind, chosenVal, nil
}

func parseKnowledgeBuildSources(raw []string) ([]knowledgeBuildSource, error) {
	out := make([]knowledgeBuildSource, 0, len(raw))
	for _, item := range raw {
		parts := strings.SplitN(strings.TrimSpace(item), ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid --source %q: expected kind:guid", item)
		}
		switch parts[0] {
		case "document", "workorder", "failure", "rootCauseAnalysis":
			out = append(out, knowledgeBuildSource{Kind: parts[0], SourceGUID: parts[1]})
		default:
			return nil, fmt.Errorf("invalid source kind %q: must be document, workorder, failure, or rootCauseAnalysis", parts[0])
		}
	}
	return out, nil
}

func resolveKnowledgeNamedGUID(apiClient *client.APIClient, kind, ref string) (string, error) {
	if isLikelyUUID(ref) {
		return ref, nil
	}
	endpoint := "/api/" + kind + "?search=" + url.QueryEscape(ref)
	resp, err := apiClient.DoRequest("GET", endpoint, nil, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("failed to resolve %s %q: HTTP %d", kind, ref, resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var items []struct {
		GUID string `json:"guid"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return "", fmt.Errorf("invalid %s lookup response: %w", kind, err)
	}
	if len(items) == 0 {
		return "", fmt.Errorf("no %s found matching %q", kind, ref)
	}
	if len(items) > 1 {
		choices := make([]string, 0, len(items))
		for _, it := range items {
			choices = append(choices, fmt.Sprintf("%s (%s)", it.Name, it.GUID))
		}
		return "", fmt.Errorf("ambiguous %s %q: matches %s", kind, ref, strings.Join(choices, ", "))
	}
	return items[0].GUID, nil
}

func postKnowledgeBuildEstimate(apiClient *client.APIClient, reqBody knowledgeBuildRequestBody) (*knowledgeBuildEstimateResponse, error) {
	resp, err := apiClient.DoRequest("POST", "/api/KnowledgeArticle/builds/estimate", reqBody, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("estimate failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out knowledgeBuildEstimateResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func postKnowledgeBuildRequest(apiClient *client.APIClient, reqBody knowledgeBuildRequestBody) (*knowledgeBuildStatusResponse, error) {
	resp, err := apiClient.DoRequest("POST", "/api/KnowledgeArticle/builds", reqBody, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("build request failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out knowledgeBuildStatusResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func getKnowledgeBuildProposal(apiClient *client.APIClient, buildGUID string) (*knowledgeBuildStatusResponse, error) {
	resp, err := apiClient.DoRequest("GET", "/api/KnowledgeArticle/builds/"+url.PathEscape(buildGUID)+"/proposal", nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("proposal fetch failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out knowledgeBuildStatusResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func postKnowledgeProposalApprove(apiClient *client.APIClient, buildGUID string, body knowledgeProposalApproveBody) (int, []byte, error) {
	resp, err := apiClient.DoRequest("POST", "/api/KnowledgeArticle/builds/"+url.PathEscape(buildGUID)+"/approve", body, nil)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode == http.StatusConflict {
		return resp.StatusCode, raw, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, raw, fmt.Errorf("proposal approve failed (fail-closed): HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return resp.StatusCode, raw, nil
}

func renderKnowledgeProposal(out io.Writer, prop *knowledgeBuildStatusResponse) {
	fmt.Fprintf(out, "Build: %s (status: %s)\n", prop.BuildGUID, prop.Status)
	for i, s := range prop.Sections {
		conflictTag := ""
		if s.Conflict {
			conflictTag = " [CONFLICT]"
		}
		fmt.Fprintf(out, "\n[%d] %s (%s)%s\n", i+1, s.Heading, s.SectionGUID, conflictTag)
		fmt.Fprintf(out, "  Before: %s\n", s.Before)
		fmt.Fprintf(out, "  After:  %s\n", s.After)
		for _, c := range s.Citations {
			fmt.Fprintf(out, "  Citation: %s %s (version %s)\n", c.Kind, c.SourceGUID, c.Version)
		}
	}
}

func promptHumanCapAcceptance(in io.Reader, out io.Writer, est *knowledgeBuildEstimateResponse) (bool, error) {
	fmt.Fprintf(out, "Quote %s: maximumCredits=%.2f (expires %s)\n", est.QuoteGUID, est.MaximumCredits, est.ExpiresAtUTC)
	fmt.Fprint(out, "Accept credit cap and start build? [y/N]: ")
	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return false, err
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes", nil
}

func promptHumanProposalSelection(in io.Reader, out io.Writer, sections []knowledgeProposalSection) ([]string, bool, error) {
	// Empty selection by default: no replacements preselected.
	fmt.Fprint(out, "\nEnter comma-separated section GUIDs to approve (none preselected): ")
	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return nil, false, err
	}
	raw := strings.TrimSpace(line)
	if raw == "" {
		return nil, false, nil
	}
	valid := make(map[string]bool, len(sections))
	for _, s := range sections {
		valid[s.SectionGUID] = true
	}
	var selected []string
	for _, part := range strings.Split(raw, ",") {
		g := strings.TrimSpace(part)
		if g == "" {
			continue
		}
		if !valid[g] {
			return nil, false, fmt.Errorf("unknown section GUID %q", g)
		}
		selected = append(selected, g)
	}
	if len(selected) == 0 {
		return nil, false, nil
	}
	fmt.Fprintf(out, "Confirm approval of %d section(s)? [y/N]: ", len(selected))
	confirmLine, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return nil, false, err
	}
	ans := strings.ToLower(strings.TrimSpace(confirmLine))
	return selected, ans == "y" || ans == "yes", nil
}

func printKnowledgeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func isLikelyUUID(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) == 36 && s[8] == '-' && s[13] == '-' && s[18] == '-' && s[23] == '-'
}

func newKnowledgeUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func init() {
	_ = os.Stdin
}
