package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
)

// itUsageActions mirrors ITUsageController. The company must have the ITUsage preview; otherwise the
// API answers 403 and its message is shown unchanged. Nothing here touches the cloud itself.
func itUsageActions() []Action {
	finding := []ArgDef{{Name: "finding-guid", BodyName: "findingGuid", Description: "Finding GUID from usage list", Type: "non-empty-uuid", Required: true}}
	return []Action{
		{
			Group:           "usage",
			Name:            "list",
			Description:     "Preview: list cloud resources that are overloaded, too big, unused or attached to nothing, and what you could save",
			ToolName:        "UteamupITManagementUsageList",
			HTTPMethod:      "GET",
			RESTPath:        "usage",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				// QueryName repeats the parameter per value, which is how the API binds a list.
				{Name: "kind", QueryName: "kinds", Description: "overloaded, oversized, unattached, looksUnused or stoppedButBilled (repeatable; default all)", Type: "stringSlice"},
				{Name: "status", QueryName: "statuses", Description: "open, kept, inProgress, done or cleared (repeatable; default open and inProgress)", Type: "stringSlice"},
				{Name: "limit", QueryName: "take", Description: "Findings to return (1-200)", Type: "int", Default: 100, MinValue: 1, MaxValue: 200},
			},
			TableView: printITUsageList,
		},
		{
			Group:           "usage",
			Name:            "show",
			Description:     "Preview: explain one finding: why, over how many days, the saving, the owner and the steps",
			ToolName:        "UteamupITManagementUsageShow",
			HTTPMethod:      "GET",
			RESTPath:        "usage/{findingGuid}",
			Args:            finding,
			RejectExtraArgs: true,
			TableView:       printITUsageFinding,
		},
		{
			Group:           "usage",
			Name:            "keep",
			Description:     "Preview: keep a resource as it is, with a reason (needs CloudCost.Recommendation.Manage)",
			ToolName:        "UteamupITManagementUsageKeep",
			HTTPMethod:      "POST",
			RESTPath:        "usage/{findingGuid}/keep",
			Args:            finding,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "reason", Description: "Why it is kept (3-1000 characters)", Type: "string", Required: true},
				{Name: "ask-again-on", BodyName: "askAgainOn", Description: "Day to ask again, YYYY-MM-DD, within two years (default: six months from now)", Type: "string"},
			},
			TableView: printITUsageFinding,
		},
		{
			Group:           "usage",
			Name:            "plan",
			Description:     "Preview: create a work order for a person to resize or retire the resource (needs CloudCost.Recommendation.Manage and WorkOrder.Create)",
			ToolName:        "UteamupITManagementUsagePlan",
			HTTPMethod:      "POST",
			RESTPath:        "usage/{findingGuid}/plan",
			Args:            finding,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "template-guid", BodyName: "workorderTemplateGuid", Description: "Approved work order template GUID", Type: "non-empty-uuid", Required: true},
			},
			TableView: printITUsagePlan,
		},
		{
			Group:           "usage",
			Name:            "step",
			Description:     "Preview: record that a person did the current retirement step (needs CloudCost.Recommendation.Manage)",
			ToolName:        "UteamupITManagementUsageStepComplete",
			HTTPMethod:      "POST",
			RESTPath:        "usage/{findingGuid}/complete-step",
			Args:            finding,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "step", Description: "The step that was done; it must be the current one: askOwner, turnOff, wait, confirmBackup, removeDns or delete", Type: "string", Required: true,
					AllowedValues: []string{"askOwner", "turnOff", "wait", "confirmBackup", "removeDns", "delete"}},
			},
			TableView: printITUsageFinding,
		},
	}
}

type itUsageFinding struct {
	FindingGUID             string   `json:"findingGuid"`
	ResourceName            string   `json:"resourceName"`
	ResourceType            string   `json:"resourceType"`
	IsGroup                 bool     `json:"isGroup"`
	Kind                    string   `json:"kind"`
	IsFact                  bool     `json:"isFact"`
	Why                     string   `json:"why"`
	Advice                  string   `json:"advice"`
	ObservedDays            int      `json:"observedDays"`
	CPUAveragePercent       *float64 `json:"cpuAveragePercent"`
	CPUPeakPercent          *float64 `json:"cpuPeakPercent"`
	MemoryPeakPercent       *float64 `json:"memoryPeakPercent"`
	DiskPeakPercent         *float64 `json:"diskPeakPercent"`
	CurrentVCPUs            *int     `json:"currentVCpus"`
	SuggestedVCPUs          *int     `json:"suggestedVCpus"`
	Owner                   string   `json:"owner"`
	IsLocked                *bool    `json:"isLocked"`
	ManagedByCode           string   `json:"managedByCode"`
	CanOfferDeletion        bool     `json:"canOfferDeletion"`
	DNSName                 string   `json:"dnsName"`
	MonthlyCost             *float64 `json:"monthlyCost"`
	CommittedMonthlyCost    *float64 `json:"committedMonthlyCost"`
	EstimatedMonthlySavings *float64 `json:"estimatedMonthlySavings"`
	RealizedMonthlySavings  *float64 `json:"realizedMonthlySavings"`
	Currency                string   `json:"currency"`
	Status                  string   `json:"status"`
	KeepReason              string   `json:"keepReason"`
	KeepUntil               string   `json:"keepUntil"`
	WorkorderGUID           string   `json:"workorderGuid"`
	RetireStep              string   `json:"retireStep"`
	RetireSteps             []string `json:"retireSteps"`
	WaitUntilUTC            string   `json:"waitUntilUtc"`
}

type itUsageOverview struct {
	EverythingInUse  bool   `json:"everythingInUse"`
	LastCheckedAtUTC string `json:"lastCheckedAtUtc"`
	History          struct {
		State                       string `json:"state"`
		MachinesWithoutMemoryOrDisk int    `json:"machinesWithoutMemoryOrDisk"`
		Message                     string `json:"message"`
	} `json:"history"`
	OpenCount       int `json:"openCount"`
	KeptCount       int `json:"keptCount"`
	InProgressCount int `json:"inProgressCount"`
	Savings         []struct {
		Currency         string  `json:"currency"`
		EstimatedMonthly float64 `json:"estimatedMonthly"`
		RealizedMonthly  float64 `json:"realizedMonthly"`
	} `json:"savings"`
	Items               []itUsageFinding `json:"items"`
	ProviderSuggestions []struct {
		RecommendationGUID      string   `json:"recommendationGuid"`
		Provider                string   `json:"provider"`
		Title                   string   `json:"title"`
		ResourceName            string   `json:"resourceName"`
		EstimatedMonthlySavings *float64 `json:"estimatedMonthlySavings"`
		Currency                string   `json:"currency"`
	} `json:"providerSuggestions"`
	// Null means the caller may not see contract costs, which is not the same as none.
	UnusedLicences *[]struct {
		Title          string   `json:"title"`
		LicensedSeats  *int     `json:"licensedSeats"`
		AssignedSeats  *int     `json:"assignedSeats"`
		UnusedSeatCost *float64 `json:"unusedSeatCost"`
		Currency       string   `json:"currency"`
	} `json:"unusedLicences"`
}

// itUsageMoney keeps an unknown amount apart from zero.
func itUsageMoney(amount *float64, currency string) string {
	if amount == nil {
		return "unknown"
	}
	return strings.TrimSpace(fmt.Sprintf("%.2f %s", *amount, itMapText(currency)))
}

func itUsageCount(value *int) string {
	if value == nil {
		return "unknown"
	}
	return strconv.Itoa(*value)
}

func printITUsageList(w io.Writer, response json.RawMessage, _ map[string]any) error {
	var overview itUsageOverview
	if json.Unmarshal(response, &overview) != nil || overview.Items == nil {
		return errors.New("unexpected usage response from UteamUP")
	}
	checked := itMapText(overview.LastCheckedAtUTC)
	if checked == "" {
		checked = "never"
	}
	fmt.Fprintf(w, "Open: %d  In progress: %d  Kept: %d  Last checked: %s\n", overview.OpenCount, overview.InProgressCount, overview.KeptCount, checked)
	for _, saving := range overview.Savings {
		fmt.Fprintf(w, "Monthly savings: %s estimated, %s measured\n", itUsageMoney(&saving.EstimatedMonthly, saving.Currency), itUsageMoney(&saving.RealizedMonthly, saving.Currency))
	}
	// Too little history changes what an empty list means, so it comes before the list.
	if overview.History.State != "ready" && overview.History.Message != "" {
		fmt.Fprintln(w, itMapText(overview.History.Message))
	}
	if overview.History.MachinesWithoutMemoryOrDisk > 0 {
		fmt.Fprintf(w, "Machines with unknown memory or disk load: %d. They are never suggested smaller.\n", overview.History.MachinesWithoutMemoryOrDisk)
	}
	if overview.EverythingInUse {
		fmt.Fprintln(w, "Everything is in use.")
	} else if len(overview.Items) == 0 {
		fmt.Fprintln(w, "No findings to show.")
	}

	var findings, suggestions, licences []string
	for _, item := range overview.Items {
		findings = append(findings, strings.Join([]string{
			itMapText(item.ResourceName), itMapText(item.Kind), itMapText(item.Status), strconv.Itoa(item.ObservedDays),
			itUsageMoney(item.EstimatedMonthlySavings, item.Currency), itMapText(item.FindingGUID),
		}, "\t"))
	}
	for _, item := range overview.ProviderSuggestions {
		suggestions = append(suggestions, strings.Join([]string{
			itMapText(item.Provider), itMapText(item.ResourceName), itMapText(item.Title),
			itUsageMoney(item.EstimatedMonthlySavings, item.Currency), itMapText(item.RecommendationGUID),
		}, "\t"))
	}
	if overview.UnusedLicences != nil {
		for _, item := range *overview.UnusedLicences {
			licences = append(licences, strings.Join([]string{
				itMapText(item.Title), itUsageCount(item.AssignedSeats), itUsageCount(item.LicensedSeats), itUsageMoney(item.UnusedSeatCost, item.Currency),
			}, "\t"))
		}
	}
	if err := errors.Join(
		itMapTable(w, "Findings", "RESOURCE\tKIND\tSTATUS\tDAYS\tSAVING/MONTH\tFINDING GUID", findings),
		itMapTable(w, "Suggestions from the cloud provider", "PROVIDER\tRESOURCE\tSUGGESTION\tSAVING/MONTH\tRECOMMENDATION GUID", suggestions),
		itMapTable(w, "Licences with unused seats", "LICENCE\tUSED\tBOUGHT\tUNUSED COST", licences),
	); err != nil {
		return err
	}
	if overview.UnusedLicences == nil {
		fmt.Fprintln(w, "\nUnused licences are not shown: you need ContractCost.View.")
	}
	return nil
}

func printITUsageFinding(w io.Writer, response json.RawMessage, _ map[string]any) error {
	var finding itUsageFinding
	if json.Unmarshal(response, &finding) != nil || finding.FindingGUID == "" {
		return errors.New("unexpected usage response from UteamUP")
	}
	return finding.print(w)
}

func printITUsagePlan(w io.Writer, response json.RawMessage, _ map[string]any) error {
	var plan struct {
		WorkorderGUID  string         `json:"workorderGuid"`
		AlreadyExisted bool           `json:"alreadyExisted"`
		Message        string         `json:"message"`
		Finding        itUsageFinding `json:"finding"`
	}
	if json.Unmarshal(response, &plan) != nil || plan.Finding.FindingGUID == "" {
		return errors.New("unexpected usage response from UteamUP")
	}
	switch {
	case plan.WorkorderGUID == "":
		fmt.Fprintln(w, "No work order was created.")
	case plan.AlreadyExisted:
		fmt.Fprintf(w, "Existing work order: %s\n", itMapText(plan.WorkorderGUID))
	default:
		fmt.Fprintf(w, "Work order created: %s\n", itMapText(plan.WorkorderGUID))
	}
	if plan.Message != "" {
		fmt.Fprintln(w, itMapText(plan.Message))
	}
	fmt.Fprintln(w)
	return plan.Finding.print(w)
}

// print writes every known value in full: the generic table would cut the reason and advice short.
func (f itUsageFinding) print(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	row := func(label, value string) {
		if value != "" {
			fmt.Fprintf(tw, "%s:\t%s\n", label, itMapText(value))
		}
	}
	percent := func(label string, value *float64) {
		if value != nil {
			row(label, strconv.FormatFloat(*value, 'f', -1, 64)+"%")
		}
	}
	money := func(label string, value *float64) {
		if value != nil {
			row(label, itUsageMoney(value, f.Currency))
		}
	}
	resource := f.ResourceName
	if f.IsGroup {
		resource += " (group of short-lived machines)"
	}
	basis := "judged from measurements"
	if f.IsFact {
		basis = "recorded by the cloud provider"
	}
	row("Finding", f.FindingGUID)
	row("Resource", resource)
	row("Type", f.ResourceType)
	row("Kind", f.Kind+" ("+basis+")")
	row("Status", f.Status)
	row("Why", f.Why)
	row("Advice", f.Advice)
	row("Days looked at", strconv.Itoa(f.ObservedDays))
	percent("Processor average", f.CPUAveragePercent)
	percent("Processor peak", f.CPUPeakPercent)
	percent("Memory peak", f.MemoryPeakPercent)
	percent("Disk peak", f.DiskPeakPercent)
	if f.CurrentVCPUs != nil {
		row("vCPUs now", strconv.Itoa(*f.CurrentVCPUs))
	}
	if f.SuggestedVCPUs != nil {
		row("vCPUs suggested", strconv.Itoa(*f.SuggestedVCPUs))
	}
	money("Cost per month", f.MonthlyCost)
	money("Committed per month", f.CommittedMonthlyCost)
	row("Estimated saving per month", itUsageMoney(f.EstimatedMonthlySavings, f.Currency))
	money("Measured saving per month", f.RealizedMonthlySavings)
	row("Owner", f.Owner)
	switch {
	case f.IsLocked == nil:
		row("Locked", "unknown")
	case *f.IsLocked:
		row("Locked", "yes")
	default:
		row("Locked", "no")
	}
	row("Managed by code", f.ManagedByCode)
	row("DNS name", f.DNSName)
	row("Kept because", f.KeepReason)
	row("Ask again on", f.KeepUntil)
	row("Work order", f.WorkorderGUID)
	if len(f.RetireSteps) > 0 {
		row("Steps", strings.Join(f.RetireSteps, " > "))
		if !f.CanOfferDeletion {
			row("Deletion", "not offered; the owner removes it at the source")
		}
	}
	if f.RetireStep != "none" {
		row("Current step", f.RetireStep)
	}
	row("Wait until", f.WaitUntilUTC)
	return tw.Flush()
}
