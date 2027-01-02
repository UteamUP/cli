package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
)

const (
	exportPath      = "/api/Backup/export"
	exportListPath  = "/api/Backup/history"
	exportItemPath  = "/api/Backup/"
	importCheckPath = "/api/import/assets/check"
)

// tenantExport is the part of the backend BackupResponse the CLI shows. Counts keep their zeros, so
// an empty data type is visible instead of missing.
type tenantExport struct {
	BackupGUID         string         `json:"backupGuid"`
	TenantGUID         string         `json:"tenantGuid"`
	CreatedByUserEmail string         `json:"createdByUserEmail"`
	FileName           string         `json:"fileName"`
	FileSizeBytes      int64          `json:"fileSizeBytes"`
	BackupStatus       string         `json:"backupStatus"`
	IsEncrypted        bool           `json:"isEncrypted"`
	TotalEntityCount   int            `json:"totalEntityCount"`
	EntityCounts       map[string]int `json:"entityCounts"`
	Description        *string        `json:"description"`
	CreatedAt          time.Time      `json:"createdAt"`
	CompletedAt        *time.Time     `json:"completedAt"`
	ErrorMessage       *string        `json:"errorMessage"`
}

// assetImportCheck deliberately has no review token. The server may return one, but it authorizes a
// person's import in the web app, so it is dropped while decoding and never reaches any output.
type assetImportCheck struct {
	Source        string           `json:"source"`
	ValidRows     *int             `json:"validRows"`
	DuplicateRows *int             `json:"duplicateRows"`
	Errors        []assetImportRow `json:"errors"`
}

type assetImportRow struct {
	RowNumber int    `json:"rowNumber"`
	Message   string `json:"message"`
}

// portabilityScope is the company and account a command started with.
type portabilityScope struct {
	tenantGUID, email, authMethod string
}

func currentPortabilityScope(api *client.APIClient) (portabilityScope, error) {
	tenant, err := api.SelectedTenantGUID()
	if err != nil {
		return portabilityScope{}, err
	}
	if !validPublicGUID(tenant) {
		return portabilityScope{}, errors.New("no active company, select one with ut login before moving data")
	}
	token, err := auth.LoadToken()
	if err != nil || token == nil {
		return portabilityScope{}, &clierrors.NotAuthenticatedError{}
	}
	return portabilityScope{strings.ToLower(tenant), strings.ToLower(token.Email), token.AuthMethod}, nil
}

// callInScope pins the request to the company selected at the start and rejects the answer when the
// company or account changed while it ran. The server still decides what the caller may do.
func callInScope(factory func() (*client.APIClient, error), call func(*client.APIClient) (json.RawMessage, error)) (json.RawMessage, string, error) {
	api, err := factory()
	if err != nil {
		return nil, "", err
	}
	before, err := currentPortabilityScope(api)
	if err != nil {
		return nil, "", err
	}
	data, err := call(api.WithTenant(before.tenantGUID))
	if err != nil {
		return nil, "", err
	}
	latest, err := factory()
	if err != nil {
		return nil, "", err
	}
	if after, err := currentPortabilityScope(latest); err != nil || after != before {
		return nil, "", errors.New("the active company or account changed while the command ran, so the answer was discarded")
	}
	return data, before.tenantGUID, nil
}

func portabilityFormat(format string) (string, error) {
	switch s := strings.ToLower(format); s {
	case "table", "json", "yaml", "yml":
		return s, nil
	}
	return "", errors.New("choose table, json or yaml")
}

func newExportCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use: "export", Short: "Export all data of the active company", Args: cobra.NoArgs,
		Long: "Start an export of all data in the active company and follow its progress.\nA person downloads the finished file in the UteamUP web app. The CLI never downloads it.",
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.AddCommand(&cobra.Command{
		Use: "all", Short: "Start an export of all company data (Backup.Create)", Args: cobra.NoArgs,
		Example: "  ut export all\n  ut export status <backup-guid>",
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := portabilityFormat(*format)
			if err != nil {
				return err
			}
			data, tenant, err := callInScope(factory, func(api *client.APIClient) (json.RawMessage, error) {
				return api.CallREST(cmd.Context(), http.MethodPost, exportPath, nil, nil, "export.all")
			})
			if err != nil {
				return exportStartError(err)
			}
			var item tenantExport
			if json.Unmarshal(data, &item) != nil || !item.belongsTo(tenant) {
				return exportStartError(errors.New("the server did not return a valid receipt"))
			}
			if err := printExports(cmd.OutOrStdout(), style, item, []tenantExport{item}, true); err != nil {
				return err
			}
			if item.BackupStatus == "Failed" {
				return errors.New("the export failed")
			}
			return nil
		},
	})
	root.AddCommand(&cobra.Command{
		Use: "status [backup-guid]", Short: "Show export history, or one export with its counts (Backup.View)", Args: cobra.MaximumNArgs(1),
		Example: "  ut export status\n  ut export status <backup-guid> -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := portabilityFormat(*format)
			if err != nil {
				return err
			}
			path, id := exportListPath, ""
			if len(args) == 1 {
				if id = strings.ToLower(args[0]); !validPublicGUID(id) {
					return errors.New("use the backup GUID from ut export status")
				}
				path = exportItemPath + id
			}
			data, tenant, err := callInScope(factory, func(api *client.APIClient) (json.RawMessage, error) {
				return api.CallREST(cmd.Context(), http.MethodGet, path, nil, nil, "export.status")
			})
			if err != nil {
				return portabilityError(err, "Backup.View", "that export was not found in the active company")
			}
			invalid := errors.New("the server returned an invalid export status, nothing is shown")
			if id != "" {
				var item tenantExport
				if json.Unmarshal(data, &item) != nil || !item.belongsTo(tenant) || !strings.EqualFold(item.BackupGUID, id) {
					return invalid
				}
				return printExports(cmd.OutOrStdout(), style, item, []tenantExport{item}, true)
			}
			var items []tenantExport
			if json.Unmarshal(data, &items) != nil || items == nil {
				return invalid
			}
			for _, item := range items {
				if !item.belongsTo(tenant) {
					return invalid
				}
			}
			return printExports(cmd.OutOrStdout(), style, items, items, false)
		},
	})
	return root
}

func newImportCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use: "import", Short: "Check asset files from another system before importing them", Args: cobra.NoArgs,
		Long: "Check an asset CSV file from MaintainX or Fiix. Nothing is saved.\nA person imports the file, or undoes an import, in the UteamUP web app. The CLI does neither.",
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.AddCommand(&cobra.Command{
		Use: "check <file>", Short: "Dry run of a MaintainX or Fiix asset CSV file (Asset.Create)", Args: cobra.ExactArgs(1),
		Long:    "Send the file unchanged to UteamUP and show what an import would do. The server reads the file.\nNothing is saved. Rows with a problem are listed and do not change the exit code.",
		Example: "  ut import check assets.csv\n  ut import check assets.csv -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := portabilityFormat(*format)
			if err != nil {
				return err
			}
			if err := checkImportFile(args[0]); err != nil {
				return err
			}
			data, _, err := callInScope(factory, func(api *client.APIClient) (json.RawMessage, error) {
				return api.CallRESTUpload(cmd.Context(), http.MethodPost, importCheckPath, "file", args[0], nil, nil, "import.check")
			})
			if err != nil {
				return portabilityError(err, "Asset.Create", "this server does not support asset import checks yet")
			}
			var result assetImportCheck
			if json.Unmarshal(data, &result) != nil || result.Source == "" || result.Errors == nil ||
				result.ValidRows == nil || result.DuplicateRows == nil || *result.ValidRows < 0 || *result.DuplicateRows < 0 {
				return errors.New("the server returned an invalid check result, nothing is shown")
			}
			return printImportCheck(cmd.OutOrStdout(), style, result)
		},
	})
	return root
}

func (item tenantExport) belongsTo(tenant string) bool {
	return validPublicGUID(item.BackupGUID) && strings.EqualFold(item.TenantGUID, tenant) && item.BackupStatus != ""
}

// checkImportFile looks at the file's type and size only. The server owns every rule about its content.
func checkImportFile(path string) error {
	name := plainTableText(filepath.Base(path))
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		return fmt.Errorf("%s: choose a CSV file exported from MaintainX or Fiix", name)
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("%s: file not found", name)
	case err != nil:
		return fmt.Errorf("%s: the file could not be read", name)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s: not a regular file", name)
	case info.Size() == 0:
		return fmt.Errorf("%s: the file is empty", name)
	}
	return nil
}

func portabilityError(err error, permission, missing string) error {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusForbidden:
			return fmt.Errorf("permission denied, this needs %s in the active company: %w", permission, err)
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			return fmt.Errorf("%s: %w", missing, err)
		}
	}
	return err
}

// exportStartError warns against starting a second export when the first may have been accepted.
func exportStartError(err error) error {
	var apiErr *clierrors.APIError
	var authErr *clierrors.AuthError
	var signedOut *clierrors.NotAuthenticatedError
	if errors.As(err, &authErr) || errors.As(err, &signedOut) ||
		(errors.As(err, &apiErr) && apiErr.StatusCode < http.StatusInternalServerError) {
		return portabilityError(err, "Backup.Create", "this server does not support full exports yet")
	}
	return fmt.Errorf("the export was not confirmed, check ut export status before starting another: %w", err)
}

// printStructured writes JSON or YAML and reports whether the style was one of them.
func printStructured(w io.Writer, style string, value any) (bool, error) {
	if style == "table" {
		return false, nil
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return true, err
	}
	if style != "json" {
		var plain any
		if err := json.Unmarshal(data, &plain); err != nil {
			return true, err
		}
		if data, err = yaml.Marshal(plain); err != nil {
			return true, err
		}
	}
	_, err = fmt.Fprintln(w, strings.TrimRight(string(data), "\n"))
	return true, err
}

func printExports(out io.Writer, style string, value any, items []tenantExport, detail bool) error {
	if done, err := printStructured(out, style, value); done {
		return err
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(out, "No exports yet. Start one with ut export all.")
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "EXPORT\tSTATUS\tRECORDS\tENCRYPTED\tCREATED")
	for _, item := range items {
		encrypted := "no"
		if item.IsEncrypted {
			encrypted = "yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", item.BackupGUID, plainTableText(item.BackupStatus), item.TotalEntityCount, encrypted, item.CreatedAt.UTC().Format(time.RFC3339))
	}
	if !detail {
		return w.Flush()
	}
	item := items[0]
	if len(item.EntityCounts) > 0 {
		names := make([]string, 0, len(item.EntityCounts))
		for name := range item.EntityCounts {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Fprintln(w, "\nDATA\tRECORDS")
		for _, name := range names {
			fmt.Fprintf(w, "%s\t%d\n", plainTableText(name), item.EntityCounts[name])
		}
	}
	if item.ErrorMessage != nil && *item.ErrorMessage != "" {
		fmt.Fprintf(w, "\nError: %s\n", plainTableText(*item.ErrorMessage))
	}
	switch item.BackupStatus {
	case "InProgress":
		fmt.Fprintf(w, "\nFollow it with: ut export status %s\n", item.BackupGUID)
	case "Completed":
		fmt.Fprintln(w, "\nDownload the file in the UteamUP web app.")
	}
	return w.Flush()
}

func printImportCheck(out io.Writer, style string, result assetImportCheck) error {
	if done, err := printStructured(out, style, result); done {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "Source\t%s\nValid rows\t%d\nDuplicate rows\t%d\nRows with a problem\t%d\n",
		plainTableText(result.Source), *result.ValidRows, *result.DuplicateRows, len(result.Errors))
	if len(result.Errors) > 0 {
		fmt.Fprintln(w, "\nROW\tPROBLEM")
		for _, row := range result.Errors {
			fmt.Fprintf(w, "%d\t%s\n", row.RowNumber, plainTableText(row.Message))
		}
	}
	fmt.Fprintln(w, "\nNothing was saved. Review and import the file in the UteamUP web app.")
	return w.Flush()
}
