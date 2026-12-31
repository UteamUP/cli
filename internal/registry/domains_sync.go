package registry

func init() {
	Register(&Domain{
		Name: "sync", APIPath: "/api/v1/sync",
		Description: "Preview. Read your own last reported work order queue counts",
		Actions: []Action{
			{Name: "workorder-queues", ToolName: "UteamupWorkorderQueues",
				Description: "Preview. One sample per login, valid for one day. An empty list means unknown. Does not trigger a sync",
				HTTPMethod:  "GET", RESTPath: "workorder-queues", RejectExtraArgs: true, DisableResponseExport: true},
		},
	})
}
