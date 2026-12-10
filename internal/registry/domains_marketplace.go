package registry

// Marketplace CLI surface — mirrors the Marketplace MCP tools (read-oriented plus
// offer submission via the portal tools; identity comes from the Bearer token).
//
// Every action needs an explicit route. With no APIPath and no RESTPath the builder
// derives "/api/" + domain name and appends nothing, so all 20 actions collapsed onto
// GET /api/marketplace — which no controller serves, and the whole domain 404'd.
//
// The surface spans four controllers, hence the per-action RESTBasePath:
//
//	MarketplaceController             /api/marketplace                (listings, facets, settings, transactions)
//	MarketplaceRequirementController  /api/marketplace/requirements
//	MarketplaceMessageController      /api/marketplace/messages
//	MarketplaceSavedSearchController  /api/marketplace/saved-searches
const (
	mpRequirementsPath  = "/api/marketplace/requirements"
	mpMessagesPath      = "/api/marketplace/messages"
	mpSavedSearchesPath = "/api/marketplace/saved-searches"
)

func init() {
	Register(&Domain{
		Name:        "marketplace",
		Aliases:     []string{"mp"},
		APIPath:     "/api/marketplace",
		Description: "Browse the cross-tenant marketplace: listings, requirements, offers, transactions",
		Actions: []Action{
			{
				Name:        "browse",
				Description: "Browse cross-tenant listings (tenant listings + wholesaler catalogs)",
				ToolName:    "UteamupMarketplaceBrowse",
				RESTPath:    "listings",
				Flags: []FlagDef{
					{Name: "search", Description: "Search term", Type: "string"},
					{Name: "item-type", Description: "Part | Tool | Chemical | Asset | Labor", Type: "string"},
					{Name: "condition", Description: "New | LikeNew | Good | Fair | ForParts", Type: "string"},
					{Name: "source-kind", Description: "TenantListing | WholesalerCatalog", Type: "string"},
					{Name: "seller-tenant-guid", Description: "Show only this tenant seller's listings", Type: "string"},
					{Name: "wholesaler-guid", Description: "Show only this wholesaler's catalogue rows", Type: "string"},
					{Name: "near-latitude", Description: "Latitude for a 'tenants near me' sort (pass with --near-longitude)", Type: "float"},
					{Name: "near-longitude", Description: "Longitude for a 'tenants near me' sort (pass with --near-latitude)", Type: "float"},
					{Name: "page", Description: "Page number", Type: "float", Default: 1.0},
					{Name: "page-size", Description: "Page size", Type: "float", Default: 20.0},
				},
			},
			{
				Name:        "listing-get",
				Description: "Get one cross-tenant listing by GUID",
				ToolName:    "UteamupMarketplaceListingGet",
				RESTPath:    "listings/{guid}",
				Flags: []FlagDef{
					{Name: "guid", Short: "g", Description: "Listing GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "listing-report",
				Description: "Report a listing for moderation review",
				ToolName:    "UteamupMarketplaceListingReport",
				RESTPath:    "listings/{guid}/report",
				HTTPMethod:  "POST",
				Flags: []FlagDef{
					{Name: "guid", Short: "g", Description: "Listing GUID", Required: true, Type: "string"},
					{Name: "reason", Short: "r", Description: "Illegal | Prohibited | Misleading | Offensive | WrongCategory | Other", Required: true, Type: "string"},
					{Name: "details", Description: "Optional details for the moderation team", Type: "string"},
				},
			},
			{
				Name:        "listing-update",
				Description: "Change the price, quantity or description of your own listing; omitted flags stay unchanged",
				ToolName:    "UteamupMarketplaceListingUpdate",
				HTTPMethod:  "PATCH",
				RESTPath:    "items/{guid}/terms",
				Flags: []FlagDef{
					{Name: "guid", Short: "g", Description: "Listing GUID", Required: true, Type: "string"},
					{Name: "base-price", BodyName: "basePrice", Description: "New base price in the listing's currency", Type: "decimal"},
					{Name: "quantity", BodyName: "quantity", Description: "New quantity; a stock-backed listing must be withdrawn and relisted instead", Type: "decimal"},
					{Name: "description", BodyName: "description", Description: "New description (up to 2000 characters)", Type: "string"},
				},
			},
			{
				Name:        "list-from-stock",
				Description: "List surplus stock on Trade from an existing stock item",
				ToolName:    "UteamupMarketplaceListFromStock",
				HTTPMethod:  "POST",
				RESTPath:    "listings/from-stock/{stockItemGuid}",
				Args:        []ArgDef{{Name: "stockItemGuid", Description: "Stock item GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "listing-type", BodyName: "listingType", Description: "Listing type: Sale (default), Rental, or Exchange", Default: "Sale", Type: "string"},
					{Name: "price", BodyName: "price", Description: "Listing price (required)", Required: true, Type: "float"},
					{Name: "currency", BodyName: "currency", Description: "ISO 4217 currency code", Default: "USD", Type: "string"},
					{Name: "quantity", BodyName: "quantity", Description: "Quantity to list (quantity-tracked items)", Type: "float"},
					{Name: "unit-guids", BodyName: "unitGuids", Description: "Serialized units to hold under the listing", Type: "stringSlice"},
					{Name: "title", BodyName: "title", Description: "Listing title (optional)", Type: "string"},
					{Name: "description", BodyName: "description", Description: "Listing description (optional)", Type: "string"},
				},
			},
			{
				Name:        "messages-list",
				Description: "List buyer↔seller message threads on a listing or a transaction",
				ToolName:    "UteamupMarketplaceMessagesList",
				// REST splits this across messages/listing/{guid} and messages/transaction/{guid};
				// a single RESTPath template cannot express the either/or, so route via the tool.
				MCPOnly: true,
				Flags: []FlagDef{
					{Name: "listing-guid", Description: "Listing GUID (pass this OR --transaction-guid)", Type: "string"},
					{Name: "transaction-guid", Description: "Transaction GUID (pass this OR --listing-guid)", Type: "string"},
					{Name: "page", Description: "Page number", Type: "float", Default: 1.0},
					{Name: "page-size", Description: "Page size", Type: "float", Default: 20.0},
				},
			},
			{
				Name:         "message-send",
				Description:  "Send a buyer↔seller message on a listing or a transaction",
				ToolName:     "UteamupMarketplaceMessageSend",
				RESTBasePath: mpMessagesPath,
				HTTPMethod:   "POST",
				Flags: []FlagDef{
					{Name: "listing-guid", Description: "Listing GUID (for a listing thread)", Type: "string"},
					{Name: "transaction-guid", Description: "Transaction GUID (for a transaction thread)", Type: "string"},
					{Name: "parent-guid", Description: "Parent message GUID to reply to", Type: "string"},
					{Name: "body", Short: "b", Description: "Message body", Required: true, Type: "string"},
				},
			},
			{
				Name:         "message-thread",
				Description:  "Get one message thread (root + replies) by root message GUID",
				ToolName:     "UteamupMarketplaceMessageThreadGet",
				RESTBasePath: mpMessagesPath,
				RESTPath:     "{guid}/thread",
				Flags: []FlagDef{
					{Name: "guid", Short: "g", Description: "Root message GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:         "requirements",
				Description:  "List open anonymous stock requirements visible to your tenant",
				ToolName:     "UteamupMarketplaceRequirementsList",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "open",
				Flags: []FlagDef{
					{Name: "page", Description: "Page number (1-based)", Type: "int", Default: 1},
					{Name: "page-size", Description: "Page size (1-100)", Type: "int", Default: 20},
					{Name: "search", Description: "Search item name, anonymous code or type", Type: "string"},
				},
			},
			{
				Name:         "requirement-draft-create",
				Description:  "Create a private tenant-owned marketplace requirement draft",
				ToolName:     "UteamupMarketplaceRequirementCreateDraft",
				RESTBasePath: mpRequirementsPath,
				HTTPMethod:   "POST",
				Flags: []FlagDef{
					{Name: "stock-item-guid", Description: "Optional tenant stock item GUID", Type: "uuid"},
					{Name: "item-name", Description: "Item name when no stock item GUID is supplied", Type: "string"},
					{Name: "item-type", Description: "Part | Tool | Chemical | Asset", Type: "string"},
					{Name: "unit-of-measure-guid", Description: "Unit directory GUID for an unlinked requirement; linked stock supplies its own unit", Type: "uuid"},
					{Name: "requested-quantity", Description: "Exact requested quantity", Required: true, Type: "float"},
					{Name: "audience", Description: "Wholesalers | Tenants | Both", Required: true, Type: "string"},
					{Name: "target-unit-price", Description: "Optional target unit price", Type: "float"},
					{Name: "currency", Description: "Three-letter currency code", Default: "USD", Type: "string"},
					{Name: "needed-by-date", Description: "Optional needed-by timestamp", Type: "string"},
					{Name: "expires-at", Description: "Optional draft expiry timestamp", Type: "string"},
					{Name: "notes", Description: "Optional private owner notes", Type: "string"},
					{Name: "show-in-public-catalog", Description: "Also list it, still anonymous, in the public Wanted catalog after publish", Default: false, Type: "bool"},
				},
			},
			{
				Name:         "requirement-get",
				Description:  "Read a company-owned requirement and its draft version before editing",
				ToolName:     "UteamupMarketplaceRequirementGet",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "{requirementGuid}",
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Company-owned requirement GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:         "requirement-draft-update",
				Description:  "Replace a private draft using its reviewed version; omitted optional fields are cleared",
				ToolName:     "UteamupMarketplaceRequirementUpdateDraft",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "{requirementGuid}/draft",
				HTTPMethod:   "PUT",
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Company-owned requirement GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "draft-version", Description: "Unchanged draftVersion from requirement-get", Required: true, Type: "string"},
					{Name: "stock-item-guid", Description: "Source stock GUID; preserve its current value to keep the link", Type: "uuid"},
					{Name: "item-name", Description: "Item name", Required: true, Type: "string"},
					{Name: "item-type", Description: "Part | Tool | Chemical | Asset", Required: true, Type: "string"},
					{Name: "unit-of-measure-guid", Description: "Unit directory GUID for an unlinked requirement; linked stock supplies its own unit", Type: "uuid"},
					{Name: "requested-quantity", Description: "Positive quantity in the selected unit", Required: true, Type: "float"},
					{Name: "audience", Description: "Wholesalers | Tenants | Both", Required: true, Type: "string"},
					{Name: "currency", Description: "Three-letter currency code", Required: true, Type: "string"},
					{Name: "target-unit-price", Description: "Optional target unit price", Type: "float"},
					{Name: "needed-by-date", Description: "Optional date goods are needed", Type: "string"},
					{Name: "expires-at", Description: "Optional offer deadline, on or before the goods-needed day", Type: "string"},
					{Name: "notes", Description: "Optional private owner notes", Type: "string"},
					{Name: "show-in-public-catalog", Description: "Also list it, still anonymous, in the public Wanted catalog after publish", Default: false, Type: "bool"},
				},
			},
			{
				Name:         "requirement-publish",
				Description:  "Publish one tenant-owned marketplace requirement",
				ToolName:     "UteamupMarketplaceRequirementPublish",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "{requirementGuid}/publish",
				HTTPMethod:   "POST",
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Marketplace requirement GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "draft-version", Description: "Revision from the draft that was reviewed before publishing", Required: true, Type: "string"},
				},
			},
			{
				Name:        "requirement-offers-compare",
				Description: "Compare current offers for one tenant-owned requirement",
				ToolName:    "UteamupMarketplaceRequirementOffersCompare",
				// The comparison is computed by the tool; no REST adapter exposes it.
				MCPOnly: true,
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Marketplace requirement GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:         "requirement-offer-quote",
				Description:  "Review current buyer charges before accepting an offer",
				ToolName:     "UteamupMarketplaceRequirementOfferQuote",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "{requirementGuid}/offers/{offerGuid}/quote",
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Marketplace requirement GUID", Required: true, Type: "uuid"},
					{Name: "offerGuid", Description: "Selected offer GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:         "requirement-offer-accept",
				Description:  "Accept one explicitly selected current offer",
				ToolName:     "UteamupMarketplaceRequirementOfferAccept",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "{requirementGuid}/offers/{offerGuid}/accept",
				HTTPMethod:   "POST",
				Flags: []FlagDef{
					{Name: "quote-token", Description: "Unchanged token from the reviewed requirement-offer-quote result", Required: true, Type: "string"},
				},
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Marketplace requirement GUID", Required: true, Type: "uuid"},
					{Name: "offerGuid", Description: "Selected offer GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:         "my-offers",
				Description:  "List your tenant's offers on requirements",
				ToolName:     "UteamupMarketplaceMyOffersList",
				RESTBasePath: mpRequirementsPath,
				RESTPath:     "my-offers",
				Flags: []FlagDef{
					{Name: "page", Description: "Page number", Type: "float", Default: 1.0},
					{Name: "page-size", Description: "Page size (1-100)", Type: "float", Default: 20.0},
					{Name: "status", Description: "Offer status", Type: "string"},
					{Name: "search", Description: "Search item name, code or type", Type: "string"},
				},
			},
			{
				Name:        "transactions",
				Description: "List marketplace transactions, including anonymous source RFQ references when available",
				ToolName:    "UteamupMarketplaceTransactionsList",
				RESTPath:    "transactions",
				Flags: []FlagDef{
					{Name: "page", Description: "Page number", Type: "float", Default: 1.0},
					{Name: "page-size", Description: "Page size", Type: "float", Default: 20.0},
				},
			},
			{
				Name:        "transaction-ship",
				Description: "Seller fulfilment: mark a paid order as shipped with carrier and tracking",
				ToolName:    "UteamupMarketplaceTransactionShip",
				RESTPath:    "transactions/{transactionGuid}/ship",
				HTTPMethod:  "POST",
				Args: []ArgDef{
					{Name: "transactionGuid", Description: "Marketplace transaction GUID (your tenant must be the seller)", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "carrier", Description: "Optional carrier the goods were handed to (max 100 characters)", Type: "string"},
					{Name: "tracking-number", Description: "Optional carrier tracking reference", Type: "string"},
				},
			},
			{
				Name:        "settings",
				Description: "Get your tenant's marketplace settings",
				ToolName:    "UteamupMarketplaceSettingsGet",
				RESTPath:    "settings",
			},
			{
				Name:         "saved-searches",
				Description:  "List your saved marketplace searches",
				ToolName:     "UteamupMarketplaceSavedSearchesList",
				RESTBasePath: mpSavedSearchesPath,
			},
			{
				Name:         "save-search",
				Description:  "Save a browse filter as a search, optionally notifying you on new matches",
				ToolName:     "UteamupMarketplaceSaveSearch",
				RESTBasePath: mpSavedSearchesPath,
				HTTPMethod:   "POST",
				Flags: []FlagDef{
					{Name: "name", Short: "n", Description: "A short name for the saved search", Required: true, Type: "string"},
					{Name: "filters-json", Description: `Browse filter as JSON, e.g. {"itemType":"Tool","maxPrice":200}`, Type: "string", Default: "{}"},
					{Name: "notify-on-new-match", Description: "Notify me when a new listing matches", Type: "bool", Default: true},
				},
			},
			{
				Name:         "delete-saved-search",
				Description:  "Delete one of your saved searches",
				ToolName:     "UteamupMarketplaceDeleteSavedSearch",
				RESTBasePath: mpSavedSearchesPath,
				RESTPath:     "{guid}",
				HTTPMethod:   "DELETE",
				Flags: []FlagDef{
					{Name: "guid", Short: "g", Description: "Saved search GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "seller-scorecard",
				Description: "Get a seller's trust scorecard (rating, fulfillment, response time)",
				ToolName:    "UteamupMarketplaceSellerScorecard",
				RESTPath:    "sellers/{sellerGuid}/scorecard",
				Flags: []FlagDef{
					{Name: "seller-guid", Short: "s", Description: "Seller tenant GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "facets",
				Description: "Get item-type / condition / price-band facet counts for the current browse filter",
				ToolName:    "UteamupMarketplaceFacets",
				RESTPath:    "facets",
				Flags: []FlagDef{
					{Name: "search", Description: "Optional free-text search to facet within", Type: "string"},
					{Name: "item-type", Description: "Item type filter: Part, Tool, Chemical, Asset, Labor", Type: "string"},
					{Name: "condition", Description: "Condition filter: New, LikeNew, Good, Fair, ForParts", Type: "string"},
					{Name: "source-kind", Description: "Source filter: TenantListing or WholesalerCatalog", Type: "string"},
					{Name: "seller-tenant-guid", Description: "Only this tenant seller's listings (GUID)", Type: "string"},
					{Name: "wholesaler-guid", Description: "Only this wholesaler's catalogue rows (GUID)", Type: "string"},
					{Name: "listing-type", Description: "Sale, Rental or Exchange", Type: "string"},
					{Name: "min-price", Description: "Minimum listed price", Type: "float"},
					{Name: "max-price", Description: "Maximum listed price", Type: "float"},
					{Name: "country", Description: "ISO country code", Type: "string"},
					{Name: "same-region", Description: "Default to the active company's country", Type: "bool", Default: true},
				},
			},
			{
				Name:        "buyer-reputation",
				Description: "Get a buyer's reputation (completed purchases, tenure, verified badge)",
				ToolName:    "UteamupMarketplaceBuyerReputation",
				RESTPath:    "buyers/{buyerGuid}/reputation",
				Flags: []FlagDef{
					{Name: "buyer-guid", Short: "b", Description: "Buyer tenant GUID", Required: true, Type: "string"},
				},
			},
		},
	})
}
