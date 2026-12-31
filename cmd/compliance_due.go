package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
)

// complianceDueSource names the two existing reads that together answer "what is due".
type complianceDueSource struct {
	noun, basePath, overdue, upcoming, dueField string
}

var complianceDueSources = map[string]complianceDueSource{
	"asset-calibration":   {"calibrations", "/api/assetcalibration/", "overdue", "due-soon", "nextCalibrationDueDate"},
	"asset-certification": {"inspections and certifications", "/api/assetcertification/", "expired", "expiring-soon", "nextCertificationDueDate"},
}

// newComplianceDueCmd builds `due`. It is hand-built because it joins two reads.
func newComplianceDueCmd(source complianceDueSource, clientFactory func() (*client.APIClient, error), format *string) *cobra.Command {
	var days int
	cmd := &cobra.Command{
		Use:   "due",
		Short: "List overdue " + source.noun + " and those due within a planning window",
		Long: "List overdue " + source.noun + " first, then those due within --days.\n\n" +
			"Intervals counted in running hours or cycles have no due date, so they are not listed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if days < 1 || days > 365 {
				return fmt.Errorf("invalid --days: must be between 1 and 365")
			}
			apiClient, err := clientFactory()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			// Upcoming is read first: a row that falls due between the two reads
			// is then in both lists instead of in neither.
			upcoming, err := readComplianceRows(ctx, apiClient, source, source.upcoming, map[string]any{"days": days})
			if err != nil {
				return err
			}
			overdue, err := readComplianceRows(ctx, apiClient, source, source.overdue, nil)
			if err != nil {
				return err
			}
			rows := mergeComplianceDue(overdue, upcoming)
			style := output.ParseFormat(*format)
			if style == output.FormatTable {
				if len(rows) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "No %s with a due date are overdue or due within %d days.\n", source.noun, days)
					return nil
				}
				rows = complianceTableRows(rows, source.dueField)
			}
			data, err := json.Marshal(rows)
			if err != nil {
				return fmt.Errorf("formatting due list: %w", err)
			}
			return output.Print(style, data)
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "Planning window in days (1-365)")
	return cmd
}

func readComplianceRows(ctx context.Context, apiClient *client.APIClient, source complianceDueSource, path string, params map[string]any) ([]map[string]any, error) {
	data, err := apiClient.CallREST(ctx, http.MethodGet, source.basePath+path, params, nil, "due")
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("reading %s %s: %w", source.noun, path, err)
	}
	return rows, nil
}

// mergeComplianceDue keeps the server's order, overdue first, and lists each row once.
func mergeComplianceDue(overdue, upcoming []map[string]any) []map[string]any {
	rows := make([]map[string]any, 0, len(overdue)+len(upcoming))
	seen := map[string]bool{}
	add := func(items []map[string]any, state string) {
		for _, item := range items {
			if guid, _ := item["guid"].(string); guid != "" {
				if key := strings.ToLower(guid); seen[key] {
					continue
				} else {
					seen[key] = true
				}
			}
			item["dueState"] = state
			rows = append(rows, item)
		}
	}
	add(overdue, "overdue")
	add(upcoming, "dueSoon")
	return rows
}

// complianceTableRows keeps the columns that fit a terminal; JSON and YAML keep every field.
func complianceTableRows(rows []map[string]any, dueField string) []map[string]any {
	short := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		equipment := row["assetName"]
		if equipment == nil {
			equipment = row["toolName"]
		}
		short = append(short, map[string]any{
			"guid": row["guid"], "name": row["name"], "status": row["status"],
			"dueState": row["dueState"], "dueDate": row[dueField], "equipment": equipment,
		})
	}
	return short
}
