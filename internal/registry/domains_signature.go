package registry

// The CLI can only ask a person to sign a work order inspection and read the
// decision. Signing itself happens in the app with the signer's own electronic
// ID. Both actions use the MCP tools because those return the minimal status;
// the REST summary also carries names, addresses and device details.
func init() {
	workorderGuid := ArgDef{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"}
	Register(&Domain{
		Name:        "signature",
		Description: "Ask a person to sign a work order inspection and read the signature status",
		Actions: []Action{
			{Name: "request", Description: "Ask a user to sign a work order inspection in the app (requires Signature.Update)",
				ToolName: "UteamupSignatureRequest", MCPOnly: true, RejectExtraArgs: true,
				Args: []ArgDef{workorderGuid},
				Flags: []FlagDef{
					{Name: "signer-guid", BodyName: "signerUserGuid", Description: "GUID of the user who must sign", Required: true, Type: "non-empty-uuid"},
				}},
			{Name: "status", Description: "Show the status of each signature on a work order inspection (requires Signature.View)",
				ToolName: "UteamupSignatureStatus", MCPOnly: true, RejectExtraArgs: true,
				Args: []ArgDef{workorderGuid}},
		},
	})
}
