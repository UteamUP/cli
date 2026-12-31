package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/security"
)

const (
	radioCallToWorkorderTool   = "UteamupRadioCallToWorkorder"
	radioWorkorderDraftsTool   = "UteamupRadioWorkorderDraftsList"
	radioWorkorderDraftSetTool = "UteamupRadioWorkorderDraftAssetSet"
	radioChannelTextMaxLength  = 256
	radioDraftApprovalNotice   = "A draft becomes a work order only when a person approves it in the UteamUP web or mobile app. The CLI cannot approve or reject drafts."
)

// radioWorkorderDraftActions prepare drafts and answer their one question. Approving and
// rejecting are deliberately absent: the API accepts those from signed-in people in the apps only.
func radioWorkorderDraftActions() []Action {
	return []Action{
		{Name: "call-to-workorder", Description: "Radio.History and WorkOrder.Create: prepare a work order draft from one shared radio call; name exactly one call or channel (a channel means its latest call). A person approves the draft in the web or mobile app",
			ToolName: radioCallToWorkorderTool, HTTPMethod: "POST", RESTPath: "workorder-drafts", RejectExtraArgs: true,
			Args: []ArgDef{{Name: "recordingGuid", Description: "Public recording GUID of the call", Type: "non-empty-uuid"}},
			Flags: []FlagDef{
				{Name: "transmission", BodyName: "transmissionGuid", Description: "Public transmission GUID of the call", Type: "non-empty-uuid"},
				{Name: "channel-guid", BodyName: "channelGuid", Description: "Public channel GUID; its latest call is used", Type: "non-empty-uuid"},
				{Name: "channel", BodyName: "channel", Description: "Channel as a person says it, such as \"channel 2\"; its latest call is used", Type: "string"},
			}},
		{Name: "workorder-drafts", Description: "Radio.History: list work order drafts made from radio calls; pending ones by default, or every status when --recording-guid or --workorder-guid is given",
			ToolName: radioWorkorderDraftsTool, HTTPMethod: "GET", RESTPath: "workorder-drafts", RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "status", QueryName: "status", Description: "Pending, Approved, Rejected or All", Type: "string", AllowedValues: []string{"Pending", "Approved", "Rejected", "All"}},
				{Name: "channel-guid", QueryName: "channelGuid", Description: "Only drafts from this shared channel", Type: "non-empty-uuid"},
				{Name: "recording-guid", QueryName: "recordingGuid", Description: "The draft this recording belongs to", Type: "non-empty-uuid"},
				{Name: "workorder-guid", QueryName: "workorderGuid", Description: "The draft behind this work order", Type: "non-empty-uuid"},
				{Name: "skip", QueryName: "skip", Description: "Number of drafts to skip (0–10000)", Type: "int", Default: 0},
				{Name: "take", QueryName: "take", Description: "Page size (1–100)", Type: "int", Default: 50},
			}},
		{Name: "workorder-draft-asset", Description: "Radio.History, WorkOrder.Create and Asset.View: answer which machine a draft is about, with exactly one of --asset-guid or --none. The answer must come from a person; never guess",
			ToolName: radioWorkorderDraftSetTool, HTTPMethod: "PUT", RESTPath: "workorder-drafts/{draftGuid}/asset", RejectExtraArgs: true,
			Args: []ArgDef{{Name: "draftGuid", Description: "Public draft GUID", Type: "non-empty-uuid", Required: true}},
			Flags: []FlagDef{
				{Name: "asset-guid", BodyName: "assetGuid", Description: "Public GUID of the machine", Type: "non-empty-uuid"},
				{Name: "none", Description: "It is none of the registered machines", Type: "bool", LocalOnly: true},
				{Name: "revision", BodyName: "revision", Description: "The draft's current revision, as last read", Type: "int", Required: true},
			}},
	}
}

func validateRadioWorkorderDraftInput(cmd *cobra.Command, args []string, action Action) error {
	switch action.ToolName {
	case radioCallToWorkorderTool:
		given := len(args)
		for _, name := range []string{"transmission", "channel-guid", "channel"} {
			if cmd.Flags().Changed(name) {
				given++
			}
		}
		if given != 1 {
			return fmt.Errorf("name exactly one call: a recording GUID, --transmission, --channel-guid or --channel")
		}
		if cmd.Flags().Changed("channel") {
			channel, _ := cmd.Flags().GetString("channel")
			if strings.TrimSpace(channel) == "" {
				return fmt.Errorf("--channel cannot be empty")
			}
			if utf8.RuneCountInString(channel) > radioChannelTextMaxLength {
				return fmt.Errorf("--channel accepts at most %d characters", radioChannelTextMaxLength)
			}
		}
	case radioWorkorderDraftSetTool:
		none, _ := cmd.Flags().GetBool("none")
		if none == cmd.Flags().Changed("asset-guid") {
			return fmt.Errorf("answer with exactly one of --asset-guid or --none")
		}
	}
	return nil
}

// prepareRadioWorkorderDraftAnswer sends "none of the registered machines" as an explicit null.
func prepareRadioWorkorderDraftAnswer(action Action, toolArgs map[string]any) {
	if action.ToolName != radioWorkorderDraftSetTool {
		return
	}
	if _, chosen := toolArgs["assetGuid"]; !chosen {
		toolArgs["assetGuid"] = nil
	}
}

type radioWorkorderDraft struct {
	DraftGuid     string `json:"draftGuid"`
	Title         string `json:"title"`
	AssetQuestion bool   `json:"assetQuestion"`
	AssetOptions  []struct {
		AssetGuid string `json:"assetGuid"`
		Name      string `json:"name"`
	} `json:"assetOptions"`
	Revision int64 `json:"revision"`
}

// printRadioWorkorderDraftNotice writes the open machine questions and the approval rule to
// stderr, so JSON and YAML on stdout stay parseable. Titles and names are spoken or typed by
// people, so they are printed as inert text.
func printRadioWorkorderDraftNotice(out io.Writer, action Action, result json.RawMessage) {
	switch action.ToolName {
	case radioCallToWorkorderTool, radioWorkorderDraftsTool, radioWorkorderDraftSetTool:
	default:
		return
	}
	var drafts []radioWorkorderDraft
	if json.Unmarshal(result, &drafts) != nil {
		var draft radioWorkorderDraft
		drafts = nil
		if json.Unmarshal(result, &draft) == nil {
			drafts = []radioWorkorderDraft{draft}
		}
	}
	for _, draft := range drafts {
		if !draft.AssetQuestion {
			continue
		}
		guid := security.SafeText(draft.DraftGuid)
		fmt.Fprintf(out, "\nWhich machine is it? Draft %s: %s\n", guid, security.SafeText(draft.Title))
		for _, option := range draft.AssetOptions {
			fmt.Fprintf(out, "  %s  %s\n", security.SafeText(option.AssetGuid), security.SafeText(option.Name))
		}
		fmt.Fprintf(out, "Answer: uteamup radio workorder-draft-asset %s --revision %d --asset-guid <guid>\n", guid, draft.Revision)
		fmt.Fprintln(out, "Use --none instead of --asset-guid if it is none of the registered machines.")
	}
	fmt.Fprintln(out, radioDraftApprovalNotice)
}
