package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/aiprice"
	"github.com/uteamup/cli/internal/client"
)

// aiPrice says where the price of one paid AI action is read. Credits are never written here:
// they come from the server's price list, or from the server's own quote for the exact request.
type aiPrice struct {
	// lines prices the request from the server price list.
	lines func(args map[string]any) []aiPriceLine
	// per names the unit when the total depends on something only the server measures.
	per string
	// costPath and costField read a server quote for this request instead of the price list.
	costPath  string
	costField string
	costQuery func(args map[string]any) map[string]any
	// free skips the question when these arguments spend nothing.
	free func(args map[string]any) bool
	// accept stores the approved price where the endpoint enforces its own ceiling.
	accept func(args map[string]any, credits int)
}

type aiPriceLine struct {
	key   string
	count int
}

func listPrice(key string) aiPrice {
	return aiPrice{lines: func(map[string]any) []aiPriceLine { return []aiPriceLine{{key, 1}} }}
}

func unitPrice(key, per string) aiPrice {
	price := listPrice(key)
	price.per = per
	return price
}

func priceForEach(key, field string) aiPrice {
	return aiPrice{lines: func(args map[string]any) []aiPriceLine {
		return []aiPriceLine{{key, max(1, len(distinctValues(args[field])))}}
	}}
}

func serverQuote(path, field string) aiPrice {
	return aiPrice{costPath: path, costField: field}
}

// aiPrices lists every paid AI action as "domain/action". The asset BOM analysis is not here: its
// request file already carries the per-page and total credits the person confirmed. Neither is
// asset ask, whose own command only pays the exact price given in its flags.
var aiPrices = map[string]aiPrice{
	"asset-ai-builder/generate": {lines: aiBuilderLines},
	"asset-dossier/request": {
		costPath: "estimate", costField: "credits", costQuery: dossierEstimateQuery, accept: acceptDossierCredits,
	},
	"asset-group/document-draft-generate": {lines: groupProposalLines},
	"asset-group/links-generate":          {lines: groupProposalLines},
	"floorplan-scene/generate":            serverQuote("location/{locationGuid}/generate-estimate", "totalCredits"),
	"insights/rca-draft":                  listPrice("asset.rca-draft"),
	"knowledgeai/generate-from-text":      listPrice("knowledge.text-summary"),
	"knowledgeai/translate": {
		lines: priceForEach("knowledge.translate", "targetLanguages").lines, per: "started block of page text",
	},
	"labour-ai-buyer/create":                       serverQuote("cost", "expectedCredits"),
	"labour-ai-monitor/run":                        serverQuote("cost", "expectedCredits"),
	"labour-ai-offers/compare":                     serverQuote("cost", "expectedCredits"),
	"labour-application-ai/draft":                  serverQuote("cost", "expectedCredits"),
	"language/translate":                           priceForEach("translation.ai-language", "targetLanguages"),
	"marketplace-conversation-ai/summarize":        serverQuote("{conversationGuid}/ai-summary/cost", "expectedCredits"),
	"meter-reading/ocr":                            listPrice("meter.reading-ocr"),
	"model3d/spec-lookup":                          listPrice("model3d.spec-lookup"),
	"model3d/view-photos":                          listPrice("model3d.image-search"),
	"product-web-files/search":                     listPrice("model3d.image-search"),
	"project-copilot/bom-suggest":                  listPrice("project-copilot.bom-suggestion"),
	"project-copilot/dependencies-extract":         listPrice("project-copilot.text-extract"),
	"project-copilot/estimate":                     listPrice("project-copilot.estimate"),
	"project-copilot/image-report":                 listPrice("project-copilot.image-report"),
	"project-copilot/lessons-learned":              listPrice("project-copilot.lessons-learned"),
	"project-copilot/milestones-extract":           listPrice("project-copilot.text-extract"),
	"project-copilot/prioritize-suggest":           listPrice("project-copilot.prioritize"),
	"project-copilot/risks-extract":                listPrice("project-copilot.text-extract"),
	"project-copilot/risks-suggest":                listPrice("project-copilot.risk-suggest"),
	"project-copilot/summary":                      listPrice("project-copilot.summary"),
	"project-copilot/wbs-suggest":                  listPrice("project-copilot.wbs-suggest"),
	"radio/always-transcribe":                      alwaysTranscribePrice(),
	"radio/transcribe":                             unitPrice("transcription.batch", "started minute of speech"),
	"safety/draft-legal-report":                    listPrice("safety-incident.legal-report"),
	"shift-handover/generate-summary":              listPrice("shifthandover.summary"),
	"stock/count-from-photo":                       listPrice("stock-count.ai-analysis"),
	"stock/coverage-suggest":                       serverQuote("coverage-gaps/suggest/cost", "creditsPerRequest"),
	"stock/seasonal-insights":                      listPrice("stock-seasonal.insights"),
	"codingsystem/profile-propose":                 priceForEach("industry-code.profile-analysis", "documentGuids"),
	"upmate-agent/run":                             serverQuote("by-guid/{agentGuid}", "maxCreditsPerRun"),
	"upmate-field-service/portal-request-classify": listPrice("upmate.assistant-turn"),
	"work-permit-ai/prefill":                       listPrice("permit.ai-prefill"),
	"workorder-template/analyze":                   serverQuote("{templateGuid}/analysis/preview", "totalCreditCost"),
}

func alwaysTranscribePrice() aiPrice {
	price := unitPrice("transcription.realtime", "minute of speech")
	price.free = func(args map[string]any) bool { return args["enabled"] != true }
	return price
}

func distinctValues(value any) map[string]struct{} {
	seen := map[string]struct{}{}
	add := func(item any) {
		if text := strings.ToLower(strings.TrimSpace(fmt.Sprint(item))); text != "" {
			seen[text] = struct{}{}
		}
	}
	switch items := value.(type) {
	case []string:
		for _, item := range items {
			add(item)
		}
	case []any:
		for _, item := range items {
			add(item)
		}
	}
	return seen
}

// aiBuilderLines prices each requested kind, e.g. OperatingSpecs as asset-ai-builder.operating-specs.
func aiBuilderLines(args map[string]any) []aiPriceLine {
	var lines []aiPriceLine
	for kind := range distinctValues(args["kinds"]) {
		lines = append(lines, aiPriceLine{"asset-ai-builder." + strings.ReplaceAll(kind, "-", ""), 1})
	}
	return lines
}

func groupProposalLines(args map[string]any) []aiPriceLine {
	lines := []aiPriceLine{{"asset.dependency.generate", 1}}
	if documents := len(distinctValues(args["documentGuids"])); documents > 0 {
		lines = append(lines, aiPriceLine{"asset.dependency.document-analysis", documents})
	}
	return lines
}

func dossierEstimateQuery(args map[string]any) map[string]any {
	query := map[string]any{"subjectGuid": args["subjectGuid"], "subjectType": args["subjectType"]}
	if options, ok := args["options"].(map[string]any); ok {
		for _, name := range []string{"includeWebResearch", "includeDiagram", "createAsInfographic"} {
			if value, exists := options[name]; exists {
				query[name] = value
			}
		}
	}
	return query
}

// acceptDossierCredits sets the job's own ceiling, so a long job is never charged above the
// approved price. A ceiling in the caller's options file is kept.
func acceptDossierCredits(args map[string]any, credits int) {
	options, ok := args["options"].(map[string]any)
	if !ok {
		options = map[string]any{}
		args["options"] = options
	}
	if options["maxCredits"] == nil {
		options["maxCredits"] = credits
	}
}

// priceKey ignores hyphens and case, so an enum name such as OperatingSpecs finds its price.
func priceKey(key string) string {
	return strings.ToLower(strings.ReplaceAll(key, "-", ""))
}

func (p aiPrice) quote(ctx context.Context, api *client.APIClient, domain *Domain, action Action, args map[string]any) (aiprice.Quote, error) {
	if p.costPath != "" {
		path, _ := buildRESTPath(domain, Action{RESTBasePath: action.RESTBasePath, RESTPath: p.costPath}, args)
		if p.costQuery != nil {
			path = appendQueryParameters(path, p.costQuery(args))
		}
		credits, err := aiprice.LoadCost(ctx, api, path, p.costField)
		return aiprice.Quote{Credits: credits, Per: p.per}, err
	}
	listed, err := aiprice.LoadPrices(ctx, api)
	if err != nil {
		return aiprice.Quote{}, err
	}
	prices := make(aiprice.PriceList, len(listed))
	for key, credits := range listed {
		prices[priceKey(key)] = credits
	}
	quote := aiprice.Quote{Per: p.per}
	for _, line := range p.lines(args) {
		credits, err := prices.Credits(priceKey(line.key))
		if err != nil {
			return aiprice.Quote{}, err
		}
		quote.Credits += credits * line.count
	}
	return quote, nil
}

func confirmAIPrice(cmd *cobra.Command, quote aiprice.Quote) error {
	yes, _ := cmd.Flags().GetBool(aiprice.YesFlag)
	return aiprice.Confirm(cmd.InOrStdin(), cmd.ErrOrStderr(), yes, quote)
}

// approveAIPrice shows the live price and returns the credits the person approved.
func approveAIPrice(cmd *cobra.Command, price aiPrice, api *client.APIClient, domain *Domain, action Action, args map[string]any) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	quote, err := price.quote(ctx, api, domain, action, args)
	if err != nil {
		return 0, err
	}
	return quote.Credits, confirmAIPrice(cmd, quote)
}

// approveChangedPrice asks again when the server refused the approved price. --yes approves only
// the price that was shown, so a script stops here instead of paying a price nobody saw.
func approveChangedPrice(cmd *cobra.Command, quote aiprice.Quote) error {
	if yes, _ := cmd.Flags().GetBool(aiprice.YesFlag); yes {
		return aiprice.PriceChanged(quote)
	}
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "The price changed and nothing was charged.")
	return confirmAIPrice(cmd, quote)
}

// hasAnswerContent reports whether a refused answer still carries something to show, such as the
// rule-based stock suggestions that work without AI.
func hasAnswerContent(result json.RawMessage) bool {
	var body map[string]any
	if json.Unmarshal(result, &body) != nil {
		return false
	}
	for name, value := range body {
		if strings.EqualFold(name, "warnings") || strings.EqualFold(name, "processingSteps") {
			continue
		}
		if items, ok := value.([]any); ok && len(items) > 0 {
			return true
		}
	}
	return false
}
