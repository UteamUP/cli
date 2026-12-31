package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

func newSensorExportCmd(clientFactory func() (*client.APIClient, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "sensor-export",
		Aliases: []string{"sensor-exports"},
		Short:   "Create and redeem authenticated sensor export links",
		Long:    `Create and redeem time-bounded, same-tenant sensor export links without switching fees or credential logging.`,
	}
	cmd.AddCommand(newSensorExportCreateCmd(clientFactory))
	cmd.AddCommand(newSensorExportRedeemCmd(clientFactory))
	return cmd
}

func newSensorExportCreateCmd(clientFactory func() (*client.APIClient, error)) *cobra.Command {
	var assetGUID, attributeGUID, recipientGUID, fromUTC, toUTC string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a sensor export link for an authenticated same-tenant recipient",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, guid := range []struct{ flag, value string }{
				{"asset-guid", assetGUID},
				{"attribute-guid", attributeGUID},
				{"recipient-guid", recipientGUID},
			} {
				value := strings.TrimSpace(guid.value)
				if !journalGUIDPattern.MatchString(value) || value == "00000000-0000-0000-0000-000000000000" {
					return fmt.Errorf("invalid --%s: must be a non-empty GUID", guid.flag)
				}
			}
			from, err := parseSensorExportTime("from", fromUTC)
			if err != nil {
				return err
			}
			to, err := parseSensorExportTime("to", toUTC)
			if err != nil {
				return err
			}
			if !from.Before(to) {
				return fmt.Errorf("--from must be before --to")
			}

			apiClient, err := clientFactory()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			body := map[string]any{
				"assetGuid":     strings.TrimSpace(assetGUID),
				"attributeGuid": strings.TrimSpace(attributeGUID),
				"recipientGuid": strings.TrimSpace(recipientGUID),
				"fromUtc":       from.Format(time.RFC3339Nano),
				"toUtc":         to.Format(time.RFC3339Nano),
			}
			result, err := apiClient.CallREST(ctx, http.MethodPost, "/api/sensor-exports", body, nil, "sensor-export-create")
			if err != nil {
				return fmt.Errorf("creating sensor export link: %w", err)
			}
			return output.Print(output.ParseFormat(outputFormat), result)
		},
	}
	cmd.Flags().StringVar(&assetGUID, "asset-guid", "", "Asset public GUID (required)")
	cmd.Flags().StringVar(&attributeGUID, "attribute-guid", "", "Attribute public GUID (required)")
	cmd.Flags().StringVar(&recipientGUID, "recipient-guid", "", "Recipient user public GUID (required)")
	cmd.Flags().StringVar(&fromUTC, "from", "", "Range start in ISO-8601 UTC (required)")
	cmd.Flags().StringVar(&toUTC, "to", "", "Range end in ISO-8601 UTC (required)")
	_ = cmd.MarkFlagRequired("asset-guid")
	_ = cmd.MarkFlagRequired("attribute-guid")
	_ = cmd.MarkFlagRequired("recipient-guid")
	_ = cmd.MarkFlagRequired("from")
	_ = cmd.MarkFlagRequired("to")
	return cmd
}

func newSensorExportRedeemCmd(clientFactory func() (*client.APIClient, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "redeem <token-or-path | ->",
		Short: "Redeem a sensor export link as the authenticated named recipient",
		Long: `Redeem a sensor export link as its authenticated, named, same-tenant recipient.
Pass "-" to read the link from stdin and keep it out of shell history and process lists.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw := args[0]
			if raw == "-" {
				var err error
				if raw, err = security.SecretStdin(cmd.InOrStdin()); err != nil {
					return err
				}
			}
			token, err := sanitizeSensorExportToken(raw)
			if err != nil {
				return err
			}
			apiClient, err := clientFactory()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			result, err := apiClient.CallREST(ctx, http.MethodGet, "/api/sensor-exports/"+url.PathEscape(token), nil, nil, "sensor-export-redeem")
			if err != nil {
				// The client has already removed the token from err.
				return fmt.Errorf("redeeming sensor export link: %w", err)
			}
			return output.Print(output.ParseFormat(outputFormat), result)
		},
	}
}

// sensorExportTokenPattern allows only characters that need no URL escaping, so the token
// always travels as the single path segment the client redacts.
var sensorExportTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_~-][A-Za-z0-9._~-]*$`)

func parseSensorExportTime(flag, raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --%s: use a UTC timestamp such as 2026-12-01T00:00:00Z", flag)
	}
	if _, offset := parsed.Zone(); offset != 0 {
		return time.Time{}, fmt.Errorf("invalid --%s: the timestamp must be in UTC (Z)", flag)
	}
	return parsed.UTC(), nil
}

func sanitizeSensorExportToken(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "/api/sensor-exports/")
	trimmed = strings.TrimPrefix(trimmed, "api/sensor-exports/")
	if !sensorExportTokenPattern.MatchString(trimmed) || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("invalid sensor export token")
	}
	return trimmed, nil
}
