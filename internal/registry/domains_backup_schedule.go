package registry

// Backup schedules and their hot/cold storage lifecycle, on the same tenant REST boundary as the web app
// (BackupScheduleController, Backup.* permissions). Mirrors the UteamupBackupSchedule* MCP tools.
func init() {
	schedule := ArgDef{Name: "backupScheduleGuid", Description: "Public backup schedule GUID", Type: "non-empty-uuid", Required: true}
	settings := FlagDef{
		Name:               "file",
		Short:              "f",
		Description:        "JSON file with the complete schedule: scheduleType, cronExpression, timezone, retentionDays, retentionTierPolicy {hotDays, coldDays, coldAccessTier: Cool|Cold|Archive}, externalStorageDestinationGuid, notifications",
		Type:               "string",
		Required:           true,
		RootJSONObjectFile: true,
	}
	Register(&Domain{
		Name: "backup-schedule", Aliases: []string{"backup-schedules"}, Description: "Automated backup schedules with hot/cold storage on your own Azure Blob destination", APIPath: "/api/backup/schedule",
		Actions: []Action{
			{Name: "list", Description: "Backup.View: list schedules with retention, hot/cold policy and external destination", ToolName: "UteamupBackupScheduleList", HTTPMethod: "GET", UseDomainBasePath: true},
			{Name: "get", Description: "Backup.View: read one schedule", ToolName: "UteamupBackupScheduleGet", HTTPMethod: "GET", RESTPath: "{backupScheduleGuid}", Args: []ArgDef{schedule}, RejectExtraArgs: true},
			{Name: "lifecycle-estimate", Description: "Backup.View: estimated steady-state hot/cold GB and monthly Azure Blob storage cost (storage only; transactions, early deletion and rehydration are extra)", ToolName: "UteamupBackupScheduleLifecycleEstimate", HTTPMethod: "GET", RESTPath: "{backupScheduleGuid}/lifecycle-estimate", Args: []ArgDef{schedule}, RejectExtraArgs: true},
			{Name: "create", Description: "Backup.Create and the backup.schedule plan feature (Cron also needs backup.schedule.cron): create a schedule from a JSON file", ToolName: "UteamupBackupScheduleCreate", HTTPMethod: "POST", UseDomainBasePath: true, Flags: []FlagDef{settings}},
			{Name: "update", Description: "Backup.Update and the backup.schedule plan feature: replace a schedule's settings from a JSON file; omitted fields take their defaults", ToolName: "UteamupBackupScheduleUpdate", HTTPMethod: "PUT", RESTPath: "{backupScheduleGuid}", Args: []ArgDef{schedule}, RejectExtraArgs: true, Flags: []FlagDef{settings}},
		},
	})
}
