package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/uteamup/cli/internal/security"
)

func itMapFlags() []FlagDef {
	return []FlagDef{
		{Name: "view", Description: "all, service or network", Type: "string", Default: "all", AllowedValues: []string{"all", "service", "network"}},
		{Name: "window-hours", BodyName: "windowHours", Description: "Traffic window in hours (1-168)", Type: "int", Default: 24},
		{Name: "max-nodes", BodyName: "maxNodes", Description: "Most assets to return (10-2000)", Type: "int", Default: 300},
	}
}

func itMapAssetArg() []ArgDef {
	return []ArgDef{{Name: "asset-guid", BodyName: "assetGuid", Description: "Asset GUID", Type: "non-empty-uuid", Required: true}}
}

func itMapProposalArg() []ArgDef {
	return []ArgDef{{Name: "proposal-guid", BodyName: "proposalGuid", Description: "Proposal GUID from map links", Type: "non-empty-uuid", Required: true}}
}

func itMapConfirmFlag() FlagDef {
	return FlagDef{Name: "confirm", Description: "Confirm that you reviewed this link", Type: "bool", Required: true, MustBeTrue: true, LocalOnly: true}
}

func itMapShowAction() Action {
	return Action{
		Group: "map", Name: "show",
		Description: "List mapped assets, services and coverage",
		ToolName:    "UteamupITManagementServiceMapShow",
		HTTPMethod:  "GET", RESTPath: "servicemap", RejectExtraArgs: true,
		Flags: append(itMapFlags(),
			FlagDef{Name: "asset-guid", BodyName: "assetGuid", Description: "Only this asset GUID and its neighbours", Type: "non-empty-uuid"}),
		TableView: printITMap,
	}
}

func itMapLinksAction() Action {
	return Action{
		Group: "map", Name: "links",
		Description: "List one asset's neighbours with ports, evidence and links waiting for review",
		ToolName:    "UteamupITManagementServiceMapShow",
		HTTPMethod:  "GET", RESTPath: "servicemap", RejectExtraArgs: true,
		Args: itMapAssetArg(), Flags: itMapFlags(),
		TableView: printITMapLinks,
	}
}

func itMapImpactAction() Action {
	return Action{
		Group: "map", Name: "impact",
		Description: "Show what an outage of one asset could affect, using confirmed measured links only",
		ToolName:    "UteamupITManagementServiceMapImpact",
		HTTPMethod:  "GET", RESTPath: "servicemap/impact/{assetGuid}", RejectExtraArgs: true,
		Args:      itMapAssetArg(),
		TableView: printITMapImpact,
	}
}

func itMapConfirmAction() Action {
	return Action{
		Group: "map", Name: "confirm",
		Description: "Confirm a proposed link after reviewing it with map links",
		ToolName:    "UteamupITManagementServiceMapConfirm",
		HTTPMethod:  "POST", RESTPath: "servicemap/proposals/{proposalGuid}/accept", RejectExtraArgs: true,
		Args: itMapProposalArg(), Flags: []FlagDef{itMapConfirmFlag()},
		TableView: printITMapDecision,
	}
}

func itMapRejectAction() Action {
	return Action{
		Group: "map", Name: "reject",
		Description: "Reject a proposed link; it cannot be confirmed later",
		ToolName:    "UteamupITManagementServiceMapReject",
		HTTPMethod:  "POST", RESTPath: "servicemap/proposals/{proposalGuid}/reject", RejectExtraArgs: true,
		Args: itMapProposalArg(),
		Flags: []FlagDef{
			{Name: "reason", BodyName: "reasonCode", Description: "notRelated, monitoringOnly, temporary or other", Type: "string", Default: "other", AllowedValues: []string{"notRelated", "monitoringOnly", "temporary", "other"}},
			itMapConfirmFlag(),
		},
		TableView: printITMapDecision,
	}
}

type itMapEvidence struct {
	Kind           string     `json:"kind"`
	Source         string     `json:"source"`
	LastSeenAtUTC  *time.Time `json:"lastSeenAtUtc"`
	DaysSeen       *int       `json:"daysSeen"`
	Dormant        bool       `json:"dormant"`
	ImpactEligible bool       `json:"impactEligible"`
	Standby        bool       `json:"standby"`
	HiddenOrigin   bool       `json:"hiddenOrigin"`
}

type itMapLink struct {
	SourceAssetGUID string        `json:"sourceAssetGuid"`
	TargetAssetGUID string        `json:"targetAssetGuid"`
	Ports           []string      `json:"ports"`
	Evidence        itMapEvidence `json:"evidence"`
}

type itMapProposal struct {
	itMapLink
	ProposalGUID    string `json:"proposalGuid"`
	Protocol        string `json:"protocol"`
	DestinationPort int    `json:"destinationPort"`
	Status          string `json:"status"`
}

type itMapExternal struct {
	Key       string        `json:"key"`
	AssetGUID string        `json:"assetGuid"`
	Direction string        `json:"direction"`
	Ports     []string      `json:"ports"`
	Evidence  itMapEvidence `json:"evidence"`
}

type itMapResponse struct {
	Nodes []struct {
		AssetGUID  string   `json:"assetGuid"`
		Name       string   `json:"name"`
		IsNetwork  bool     `json:"isNetwork"`
		LiveStatus string   `json:"liveStatus"`
		Badges     []string `json:"badges"`
	} `json:"nodes"`
	Edges         []itMapLink     `json:"edges"`
	ObservedLinks []itMapLink     `json:"observedLinks"`
	Proposals     []itMapProposal `json:"proposals"`
	Externals     []itMapExternal `json:"externals"`
	Services      []struct {
		GroupGUID  string   `json:"groupGuid"`
		Name       string   `json:"name"`
		AssetGUIDs []string `json:"assetGuids"`
		Suggested  bool     `json:"suggested"`
	} `json:"services"`
	ClientCount       int  `json:"clientCount"`
	MissingAgentCount int  `json:"missingAgentCount"`
	Truncated         bool `json:"truncated"`
	TotalNodes        int  `json:"totalNodes"`
}

// itMapText keeps names from the network from driving the terminal.
func itMapText(value string) string {
	return security.SafeText(strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, value))
}

func readITMap(response json.RawMessage) (*itMapResponse, error) {
	var m itMapResponse
	if len(response) == 0 || json.Unmarshal(response, &m) != nil || m.Nodes == nil {
		return nil, errors.New("unexpected service map response from UteamUP")
	}
	return &m, nil
}

func (m *itMapResponse) names() map[string]string {
	names := make(map[string]string, len(m.Nodes))
	for _, n := range m.Nodes {
		names[strings.ToLower(n.AssetGUID)] = itMapText(n.Name)
	}
	return names
}

func itMapName(names map[string]string, guid string) string {
	if name := names[strings.ToLower(guid)]; name != "" {
		return name
	}
	return itMapText(guid)
}

var itMapBadgeLabels = map[string]string{
	"dns": "DNS", "time": "time", "backup": "backup", "monitoring": "monitoring",
	"noAgent": "no agent", "hiddenOrigin": "hidden origin", "standby": "standby",
}

func itMapList(values []string, labels map[string]string) string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if label, ok := labels[value]; ok {
			value = label
		}
		out = append(out, itMapText(value))
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, ", ")
}

func (e itMapEvidence) String() string {
	label, known := map[string]string{"measured": "Measured", "recorded": "Recorded", "guess": "Guess"}[e.Kind]
	if !known {
		return "Unknown"
	}
	parts := []string{label}
	if e.Source != "" {
		parts[0] += " (" + itMapText(e.Source) + ")"
	}
	if e.DaysSeen != nil {
		unit := "days"
		if *e.DaysSeen == 1 {
			unit = "day"
		}
		parts = append(parts, fmt.Sprintf("seen on %d %s", *e.DaysSeen, unit))
	}
	if e.LastSeenAtUTC != nil {
		parts = append(parts, "last "+e.LastSeenAtUTC.UTC().Format("2006-01-02 15:04")+" UTC")
	}
	for _, flag := range []struct {
		set  bool
		text string
	}{{e.Dormant, "dormant"}, {e.Standby, "standby"}, {e.HiddenOrigin, "hidden origin"}} {
		if flag.set {
			parts = append(parts, flag.text)
		}
	}
	return strings.Join(parts, ", ")
}

// itMapTable prints a titled section, or nothing when it has no rows.
func itMapTable(w io.Writer, title, header string, rows []string) error {
	if len(rows) == 0 {
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "\n%s\n%s\n%s\n", title, header, strings.Join(rows, "\n"))
	return tw.Flush()
}

func (m *itMapResponse) printTruncated(w io.Writer) {
	if m.Truncated {
		fmt.Fprintf(w, "\nThe map is cut short (%d of %d assets shown). Raise --max-nodes or narrow it to one asset.\n", len(m.Nodes), m.TotalNodes)
	}
}

func printITMap(w io.Writer, response json.RawMessage, _ map[string]any) error {
	m, err := readITMap(response)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Assets: %d  Links: %d  Waiting for review: %d  Without agent: %d  Clients not shown: %d\n",
		len(m.Nodes), len(m.Edges), len(m.Proposals), m.MissingAgentCount, m.ClientCount)
	names := m.names()
	var assets, services, suggested []string
	for _, n := range m.Nodes {
		kind := "service"
		if n.IsNetwork {
			kind = "network"
		}
		assets = append(assets, strings.Join([]string{itMapText(n.Name), kind, itMapText(n.LiveStatus), itMapList(n.Badges, itMapBadgeLabels), itMapText(n.AssetGUID)}, "\t"))
	}
	for _, s := range m.Services {
		if s.Suggested {
			for _, guid := range s.AssetGUIDs {
				suggested = append(suggested, itMapText(s.Name)+"\t"+itMapName(names, guid)+"\t"+itMapText(guid))
			}
			continue
		}
		services = append(services, fmt.Sprintf("%s\t%d\t%s", itMapText(s.Name), len(s.AssetGUIDs), itMapText(s.GroupGUID)))
	}
	if err = errors.Join(
		itMapTable(w, "Assets", "NAME\tKIND\tSTATUS\tNOTES\tASSET GUID", assets),
		itMapTable(w, "Services", "NAME\tASSETS\tGROUP GUID", services),
		itMapTable(w, "Suggested services (nothing is saved until you create the group)", "SUGGESTION\tASSET\tASSET GUID", suggested),
	); err != nil {
		return err
	}
	if len(suggested) > 0 {
		fmt.Fprintln(w, "\nIf you agree: ut asset-group create --name <name> --kind System --member-asset-guid <asset-guid>")
	}
	m.printTruncated(w)
	return nil
}

func printITMapLinks(w io.Writer, response json.RawMessage, args map[string]any) error {
	m, err := readITMap(response)
	if err != nil {
		return err
	}
	focus := strings.ToLower(strings.TrimSpace(fmt.Sprint(args["assetGuid"])))
	names := m.names()
	if _, ok := names[focus]; !ok {
		return errors.New("this asset is not on the map you can see; check the GUID, the view and your access")
	}
	touches := func(l itMapLink) bool {
		return strings.EqualFold(l.SourceAssetGUID, focus) || strings.EqualFold(l.TargetAssetGUID, focus)
	}
	row := func(l itMapLink, extra ...string) string {
		cells := []string{itMapName(names, l.SourceAssetGUID), itMapName(names, l.TargetAssetGUID), itMapList(l.Ports, nil), l.Evidence.String()}
		return strings.Join(append(cells, extra...), "\t")
	}
	var links, traffic, review, guesses, outside []string
	neighbours := map[string]bool{}
	near := func(l itMapLink) {
		for _, guid := range []string{l.SourceAssetGUID, l.TargetAssetGUID} {
			if !strings.EqualFold(guid, focus) {
				neighbours[strings.ToLower(guid)] = true
			}
		}
	}
	for _, e := range m.Edges {
		switch {
		case !touches(e):
			continue
		case e.Evidence.Kind == "guess":
			guesses = append(guesses, row(e))
		default:
			impact := "no"
			if e.Evidence.ImpactEligible {
				impact = "yes"
			}
			links = append(links, row(e, impact))
		}
		near(e)
	}
	for _, l := range m.ObservedLinks {
		if touches(l) {
			traffic = append(traffic, row(l))
			near(l)
		}
	}
	for _, p := range m.Proposals {
		if touches(p.itMapLink) {
			p.Ports = []string{fmt.Sprintf("%s/%d", p.Protocol, p.DestinationPort)}
			review = append(review, row(p.itMapLink, itMapText(p.ProposalGUID)))
			near(p.itMapLink)
		}
	}
	for _, x := range m.Externals {
		if !strings.EqualFold(x.AssetGUID, focus) {
			continue
		}
		direction := "to"
		if x.Direction == "I" {
			direction = "from"
		}
		// An unmapped address is qualified with its network's resource ID, which says nothing here.
		peer, _, _ := strings.Cut(x.Key, "@")
		outside = append(outside, strings.Join([]string{direction, itMapText(peer), itMapList(x.Ports, nil), x.Evidence.String()}, "\t"))
	}
	fmt.Fprintf(w, "Neighbours of %s on the map: %d\n", itMapName(names, focus), len(neighbours))
	neighbourRows := make([]string, 0, len(neighbours))
	for guid := range neighbours {
		neighbourRows = append(neighbourRows, itMapName(names, guid)+"\t"+itMapText(guid))
	}
	slices.Sort(neighbourRows)
	if err = errors.Join(
		itMapTable(w, "Neighbours", "NAME\tASSET GUID", neighbourRows),
		itMapTable(w, "Links (if the first fails, the second is affected)", "FAILS\tAFFECTED\tPORTS\tEVIDENCE\tUSED FOR IMPACT", links),
		itMapTable(w, "Seen traffic without a link", "FROM\tTO\tPORTS\tEVIDENCE", traffic),
		itMapTable(w, "Waiting for your review", "FROM\tTO\tPORTS\tEVIDENCE\tPROPOSAL GUID", review),
		itMapTable(w, "Possible links? (guesses, never used for impact)", "FROM\tTO\tPORTS\tEVIDENCE", guesses),
		itMapTable(w, "Outside the map", "DIRECTION\tPEER\tPORTS\tEVIDENCE", outside),
	); err != nil {
		return err
	}
	if len(review) > 0 {
		fmt.Fprintln(w, "\nDecide with: ut it map confirm <proposal-guid> --confirm  or  ut it map reject <proposal-guid> --confirm")
	}
	m.printTruncated(w)
	return nil
}

func printITMapImpact(w io.Writer, response json.RawMessage, _ map[string]any) error {
	var r struct {
		RootGUID       string `json:"rootGuid"`
		RootName       string `json:"rootName"`
		AffectedAssets []struct {
			AssetGUID    string `json:"assetGuid"`
			Name         string `json:"name"`
			Impact       string `json:"impact"`
			Depth        int    `json:"depth"`
			DelayMinutes int    `json:"delayMinutes"`
		} `json:"affectedAssets"`
		Summary struct {
			Truncated bool `json:"truncated"`
		} `json:"summary"`
	}
	if json.Unmarshal(response, &r) != nil || r.RootGUID == "" {
		return errors.New("unexpected impact response from UteamUP")
	}
	if r.Summary.Truncated {
		fmt.Fprintln(w, "WARNING: the result is cut short. More assets could be affected than shown.")
	}
	fmt.Fprintf(w, "Assets that could be affected if %s fails: %d\n", itMapText(r.RootName), len(r.AffectedAssets))
	labels := map[string]string{"degraded": "Degraded", "stopped": "Stopped", "safetyRisk": "Safety risk"}
	rows := make([]string, 0, len(r.AffectedAssets))
	for _, a := range r.AffectedAssets {
		rows = append(rows, fmt.Sprintf("%s\t%s\t%d\t%d min\t%s", itMapText(a.Name), itMapList([]string{a.Impact}, labels), a.Depth, a.DelayMinutes, itMapText(a.AssetGUID)))
	}
	if err := itMapTable(w, "Affected assets", "NAME\tIMPACT\tSTEPS AWAY\tDELAY\tASSET GUID", rows); err != nil {
		return err
	}
	fmt.Fprintln(w, "\nOnly confirmed, measured links are used. Links that nobody has confirmed are not included.")
	return nil
}

func printITMapDecision(w io.Writer, response json.RawMessage, args map[string]any) error {
	var p itMapProposal
	want := fmt.Sprint(args["proposalGuid"])
	if json.Unmarshal(response, &p) != nil || !strings.EqualFold(p.ProposalGUID, strings.TrimSpace(want)) {
		return errors.New("the decision was not confirmed by UteamUP; check it with ut it map links before trying again")
	}
	switch p.Status {
	case "accepted":
		fmt.Fprintf(w, "Confirmed link %s.\n", itMapText(p.ProposalGUID))
	case "rejected":
		fmt.Fprintf(w, "Rejected link %s.\n", itMapText(p.ProposalGUID))
	default:
		return fmt.Errorf("the link is still %q; check it with ut it map links", itMapText(p.Status))
	}
	return nil
}
