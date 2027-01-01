package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/aiprice"
	"github.com/uteamup/cli/internal/autobug"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

// Peer Sync is device-only (Nearby on the phone). There is no CLI domain and no MCP tool.

// ExportConfig holds JSON export settings from the active profile.
type ExportConfig struct {
	Enabled bool
	Dir     string // defaults to ~/.uteamup/exports
}

// ArgDef defines a positional argument.
type ArgDef struct {
	Name        string
	Description string
	Required    bool
	Type        string // "string", "int", "uuid", "non-empty-uuid"
	// AllowedValues constrains a string positional argument to exact, stable
	// route-segment values. It prevents free-form values from changing the
	// intended REST path shape.
	AllowedValues []string
	// BodyName overrides the MCP/JSON argument name while preserving a
	// user-friendly positional name in CLI help and validation messages.
	BodyName string
	// QueryName routes a positional argument directly to the named query-string
	// field. This is useful when a GET endpoint's parameter name differs from
	// the CLI client's legacy search aliases.
	QueryName string
}

// FlagDef defines a named flag.
type FlagDef struct {
	Name        string
	Short       string
	Description string
	Default     any
	Type        string // "string", "int", "bool", "float", "decimal", "stringSlice", "uuid", "non-empty-uuid"
	Required    bool
	// Sensitive keeps the value available to the outgoing request while
	// replacing it with [REDACTED] in diagnostic argument/header logs.
	Sensitive bool
	// Hidden leaves the flag itself out of the help text. Use it with Sensitive,
	// where only the generated -file and -stdin inputs are ever accepted.
	Hidden bool
	// BodyName overrides the JSON body field name when the flag value is sent
	// in a POST/PUT/PATCH body. Default is camelCase(Name). Use this when the
	// CLI flag name and the backend DTO field name diverge — e.g. CLI flag
	// `--text` mapping to backend field `bodyHtml` on a comment-create request.
	BodyName string
	// HeaderName routes the flag value to an HTTP request header instead of
	// the JSON body or query string. Used for cross-cutting headers such as
	// `Idempotency-Key` that the backend reads via `[FromHeader]`. When set,
	// the flag is excluded from the body and applied as a header on the
	// outgoing request.
	HeaderName string
	// QueryName routes the flag to an explicit query-string field even for
	// POST/PUT/PATCH requests. Use it for concurrency tokens bound with
	// [FromQuery], while keeping the reviewed mutation model in the JSON body.
	QueryName string
	// MirrorHeaderInBody also writes the same header value into BodyName
	// (default camelCase(Name)). This is limited to compatibility contracts
	// where the backend requires an Idempotency-Key header and temporarily
	// accepts a legacy body key only when both values are equal.
	MirrorHeaderInBody bool
	// JSONFile marks a string flag whose value is a local path to a JSON file.
	// The file is read and parsed at execution time and the parsed value is
	// sent under BodyName (default camelCase(Name)) in the request body — the
	// only way to express array/object payloads that flat flags cannot carry
	// (e.g. bulk stock operations, purchase-order receive lines).
	JSONFile bool
	// RootJSONObjectFile marks a string flag whose local JSON object is merged
	// directly into the request-body root. It never creates a wrapper field,
	// rejects arrays/scalars/duplicate keys, and fails on field collisions.
	RootJSONObjectFile bool
	// UploadFile marks a string flag whose value is a local path to a file
	// sent as a multipart/form-data part named by BodyName (default
	// camelCase(Name)). Remaining flags travel on the query string because the
	// multipart payload owns the body. Used by endpoints binding IFormFile
	// (e.g. stock CSV import).
	UploadFile bool
	// MustBeTrue requires an explicitly enabled boolean safety confirmation.
	// It is stronger than Required, which only proves that the flag was passed.
	MustBeTrue bool
	// LocalOnly keeps a parsed flag entirely inside the CLI. It is used for
	// safety confirmations and evidence paths that must never become API request fields.
	LocalOnly bool
	// StrongETag accepts the opaque token returned by an API response and sends
	// it as one validated, quoted strong ETag header value.
	StrongETag bool
	// Timestamp requires an RFC 3339 value with a timezone, so the API cannot read a
	// local time as UTC.
	Timestamp bool
	// GenerateGUIDIfEmpty sends a fresh GUID in HeaderName when the flag is not given,
	// and prints it so the caller can pass the same value again to retry safely.
	GenerateGUIDIfEmpty bool
	// AllowedValues constrains a string flag to exact, stable values. It is
	// required for a flag that fills a `{name}` placeholder in RESTPath — the
	// expansion does not escape, so an unconstrained flag there would let a
	// caller reshape the route.
	AllowedValues []string
	// MaxItems, when positive, caps how many values a stringSlice flag may carry,
	// so an oversized list fails before any request is sent.
	MaxItems int
	// MinValue and MaxValue, when positive, bound an int flag before any request is
	// sent. Use them only for limits fixed by the API contract.
	MinValue int
	MaxValue int
}

var uuidValuePattern = regexp.MustCompile(
	`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
)

const emptyUUIDValue = "00000000-0000-0000-0000-000000000000"
const maximumRegistryJSONFileBytes int64 = 10 * 1024 * 1024

// HTTPMethod maps action names to HTTP methods for REST calls.
//
// Convention: any verb prefixed with `update-` (e.g. update-status, update-notes,
// update-priority) is treated as a sub-route PATCH targeting `{basePath}/{id}/{suffix}`.
// The lookup in runCommand falls back to that rule when the action name isn't
// explicitly listed below; buildRESTPath does the matching path construction.
var HTTPMethod = map[string]string{
	"list":          "GET",
	"get":           "GET",
	"create":        "POST",
	"update":        "PUT",
	"update-status": "PATCH",
	"update-notes":  "PATCH",
	"delete":        "DELETE",
	"search":        "GET",
}

// Action represents a single CLI action (list, get, create, etc.).
type Action struct {
	// Group optionally nests the action under a further command in its domain.
	Group string
	// SensitiveBodyFields redacts root JSON fields in diagnostics without changing request bytes.
	SensitiveBodyFields []string
	// FormatHuman renders the default output. JSON and YAML always keep the server response, and
	// an error falls back to the generic table.
	FormatHuman func(json.RawMessage) (string, error)
	Name        string
	Description string
	ToolName    string // MCP tool name, e.g. "UteamupAssetList"
	// MCPOnly routes the action through the authenticated JSON-RPC tools/call
	// transport. Use it only when the backend intentionally exposes no REST
	// adapter for the governed tool.
	MCPOnly bool
	// PersonDecision sends the REST decision only for a signed-in person. An API-key session
	// calls ToolName over MCP instead and may only receive a link for a person to follow.
	// Any other session is refused before a request.
	PersonDecision bool
	// APIKeyTool sends the action to ToolName over MCP for API-key sessions and to
	// its REST route for signed-in people. Use it when the REST route refuses keys
	// and both transports take the same argument names.
	APIKeyTool bool
	// TopLevel registers the action directly under the root command instead of
	// under its domain, for example "ut why".
	TopLevel bool
	// PrepareArgs checks the arguments and returns the shape the server expects.
	// It runs before anything is sent.
	PrepareArgs func(map[string]any) (map[string]any, error)
	// CheckResult rejects an answer that does not confirm what was asked. It gets
	// the arguments as they were before route values were removed.
	CheckResult func(args map[string]any, result json.RawMessage) error
	// FailureHint leads the error when the call fails or its answer is rejected.
	// Use it on writes whose outcome must be read again before another attempt.
	FailureHint string
	// RESTBasePath overrides the domain API path for a single action. Use it
	// when one domain action is intentionally served by a cross-domain adapter.
	RESTBasePath string
	// UseDomainBasePath routes this action to the exact domain API path without
	// the conventional action-derived suffix (for example, a collection search
	// served at the collection root). RESTBasePath may select another domain root;
	// RESTPath cannot add a suffix when the root itself is requested.
	UseDomainBasePath bool
	// RESTPath is the path suffix appended to the domain's basePath. It supports
	// `{argName}` placeholders that are substituted from the action's positional
	// args. Examples:
	//   "all"                                  → static suffix (legacy use, e.g. list/search)
	//   "{bugExternalGuid}/comments"           → sub-resource list / create
	//   "{bugExternalGuid}/comments/{commentExternalGuid}" → sub-sub-resource get/edit/delete
	// Args consumed by placeholder substitution are removed from the JSON body
	// before the request is sent.
	RESTPath string
	// HTTPMethod overrides the action-name-based HTTP method default. Use this
	// for sub-resource verbs whose name doesn't fit the list/get/create/update/
	// delete convention — e.g. `comments-add` (POST), `attachments-delete`
	// (DELETE). Empty = derived from Action.Name via the HTTPMethod map.
	HTTPMethod string
	// FormBody sends the request body as multipart/form-data fields instead of JSON, for
	// endpoints that bind a [FromForm] model; a JSON body there binds to nothing.
	// With an UploadFile flag the fields share the multipart body with the file
	// instead of travelling on the query string.
	FormBody bool
	// FormObjectFields opts named one-level objects into dotted [FromForm] binding.
	// Other nested objects remain errors rather than silently discarded fields.
	FormObjectFields []string
	// JSONBody sends the params as a JSON body even for DELETE, for endpoints that bind a
	// [FromBody] model on DELETE; by default DELETE params travel as a query string.
	JSONBody bool
	// FixedBody merges constant request fields into the body of a REST call. Use it for
	// verb-fixed values the user should not supply — e.g. `approvalStatus` on the approve/
	// deny/reset-approval actions, or an explicit JSON null (`nil`) to reset a field. Keys
	// must not collide with a positional-arg body name or a flag field name.
	FixedBody map[string]any
	Args      []ArgDef
	Flags     []FlagDef
	// CustomerPortal marks an action for a company's customer, signed in with their own portal
	// access. Employee and API-key sessions get a clear refusal before any request is sent.
	CustomerPortal bool
	// RejectExtraArgs opts an action into rejecting undeclared positional input
	// before creating a client. Existing actions retain their current behavior.
	RejectExtraArgs bool
	// OffsetPagingMaxPageSize, when positive, sends the action's --page and
	// --page-size flags as the skip/take query pair that offset-paged
	// controllers bind, and rejects a page below 1 or a page size outside
	// 1..OffsetPagingMaxPageSize before any client is created.
	OffsetPagingMaxPageSize int
	// DownloadURLField turns the REST response into a streamed local download.
	// DownloadOutputFlag names the local-only output flag, while
	// DownloadDefaultArg supplies the default filename stem.
	DownloadURLField   string
	DownloadOutputFlag string
	DownloadDefaultArg string
	// DownloadResponseBody writes the raw REST response body (a PDF, CSV or
	// XLSX) to the DownloadOutputFlag path instead of fetching a URL from it.
	// DownloadDefaultName is the file name used without that flag; its
	// `{argOrFlag}` placeholders expand like RESTPath, e.g. "reports.{format}".
	DownloadResponseBody bool
	DownloadDefaultName  string
	// EmptyResultAsNull prints an empty response (204 No Content) as null, for
	// reads where a missing record is a normal answer.
	EmptyResultAsNull bool
	// DisableResponseExport prevents the profile-level JSON export feature
	// from persisting secret-bearing responses such as transfer challenges.
	DisableResponseExport bool
	// SecretResponseField names a one-time secret in the response. It is saved to the new
	// owner-only file named by the required SecretOutputFlag and never printed.
	SecretResponseField string
	SecretOutputFlag    string
	// shapeResult rewrites a successful response before it is exported or printed.
	shapeResult func(json.RawMessage) (json.RawMessage, error)
	// renderTable replaces the generic table for responses whose nested lists or null
	// values it would cut short or leave blank. JSON and YAML output stay as received.
	renderTable func(io.Writer, json.RawMessage) error
	// explainError adds the meaning of a known refusal to a failed REST call.
	explainError func(error) error
	// checkOutcome fails the command after its output when a 200 answer says that the work was not done.
	checkOutcome func(json.RawMessage) error
	// minimumTimeout lets a slow request outlast a shorter configured timeout.
	minimumTimeout time.Duration
	// PollWaitFlag names a LocalOnly boolean flag that turns an action which queues
	// background work into a blocking one. After the action's own call returns, the CLI
	// re-reads the queued record until PollStatusField holds one of
	// PollTerminalStatuses. PollPath is a `{name}`-templated suffix under the domain
	// base path whose single placeholder is filled from PollIdentifierField on the
	// first response. Without the flag the action stays fire-and-forget.
	PollWaitFlag         string
	PollPath             string
	PollIdentifierField  string
	PollStatusField      string
	PollTerminalStatuses []string
	// TableView writes the default table output for a response that generic rows cannot
	// show, such as a graph. JSON and YAML still print the whole response. args holds the
	// request values by body name.
	TableView func(w io.Writer, response json.RawMessage, args map[string]any) error
}

// Domain represents an entity domain with its available actions.
type Domain struct {
	Name        string
	Aliases     []string
	Description string
	APIPath     string // REST base path, e.g. "/api/vendor". Auto-derived if empty.
	Actions     []Action
}

// Registry holds all registered domains.
type Registry struct {
	domains []*Domain
}

// APIClientFactory creates the API client when an action executes. Cobra parses
// persistent flags after commands are registered, so constructing the client
// during package initialization would ignore runtime flags such as --insecure
// and --profile.
type APIClientFactory func() (*client.APIClient, error)

// DefaultRegistry is the global domain registry.
var DefaultRegistry = &Registry{}

// Register adds a domain to the registry.
func (r *Registry) Register(d *Domain) {
	r.domains = append(r.domains, d)
}

// Register adds a domain to the default registry (package-level convenience).
func Register(d *Domain) {
	DefaultRegistry.Register(d)
}

// BuildCommands generates Cobra commands for all registered domains.
func (r *Registry) BuildCommands(apiClientFactory APIClientFactory, logger *logging.Logger, outputFormat *string, export *ExportConfig) []*cobra.Command {
	var commands []*cobra.Command
	for _, domain := range r.domains {
		commands = append(commands, buildDomainCommand(domain, apiClientFactory, logger, outputFormat, export))
		for _, action := range domain.Actions {
			if action.TopLevel {
				commands = append(commands, buildActionCommand(domain, action, apiClientFactory, logger, outputFormat, export))
			}
		}
	}
	return commands
}

func buildDomainCommand(domain *Domain, apiClientFactory APIClientFactory, logger *logging.Logger, outputFormat *string, export *ExportConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:     domain.Name,
		Aliases: domain.Aliases,
		Short:   domain.Description,
	}

	groups := map[string]*cobra.Command{}
	for _, action := range domain.Actions {
		if action.TopLevel {
			continue
		}
		parent := cmd
		if action.Group != "" {
			if groups[action.Group] == nil {
				groups[action.Group] = &cobra.Command{Use: action.Group, Short: "Manage " + action.Group + " operations"}
				cmd.AddCommand(groups[action.Group])
			}
			parent = groups[action.Group]
		}
		command := buildActionCommand(domain, action, apiClientFactory, logger, outputFormat, export)
		parent.AddCommand(command)
		if action.Group == "" {
			groups[action.Name] = command // A later action may nest under this one.
		}
	}

	return cmd
}

func buildActionCommand(domain *Domain, action Action, apiClientFactory APIClientFactory, logger *logging.Logger, outputFormat *string, export *ExportConfig) *cobra.Command {
	// Build usage string with positional args
	use := action.Name
	for _, arg := range action.Args {
		if arg.Required {
			use += fmt.Sprintf(" <%s>", arg.Name)
		} else {
			use += fmt.Sprintf(" [%s]", arg.Name)
		}
	}

	cmd := &cobra.Command{
		Use:   use,
		Short: action.Description,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := prepareSensitiveFlags(cmd, action); err != nil {
				return err
			}
			if err := validateActionInput(cmd, args, action); err != nil {
				return err
			}
			apiClient, err := apiClientFactory()
			if err != nil {
				return err
			}
			return executeAction(cmd, args, domain, action, apiClient, logger, outputFormat, export)
		},
	}

	if _, paid := aiPrices[domain.Name+"/"+action.Name]; paid {
		cmd.Long = action.Description + "\n\nThe current AI credit price is shown first and nothing runs until you approve it. " +
			"Use --yes in scripts. The exit code is 3 when the AI did not run or did not answer."
		cmd.Flags().Bool(aiprice.YesFlag, false, aiprice.YesFlagHelp)
	}

	// Register flags
	for _, flag := range action.Flags {
		switch flag.Type {
		case "int":
			def := 0
			if flag.Default != nil {
				def = flag.Default.(int)
			}
			if flag.Short != "" {
				cmd.Flags().IntP(flag.Name, flag.Short, def, flag.Description)
			} else {
				cmd.Flags().Int(flag.Name, def, flag.Description)
			}
		case "bool":
			def := false
			if flag.Default != nil {
				def = flag.Default.(bool)
			}
			if flag.Short != "" {
				cmd.Flags().BoolP(flag.Name, flag.Short, def, flag.Description)
			} else {
				cmd.Flags().Bool(flag.Name, def, flag.Description)
			}
		case "float":
			def := 0.0
			if flag.Default != nil {
				switch v := flag.Default.(type) {
				case float64:
					def = v
				case int:
					def = float64(v)
				}
			}
			cmd.Flags().Float64(flag.Name, def, flag.Description)
		case "stringSlice":
			var def []string
			if flag.Default != nil {
				if v, ok := flag.Default.([]string); ok {
					def = v
				}
			}
			if flag.Short != "" {
				cmd.Flags().StringSliceP(flag.Name, flag.Short, def, flag.Description)
			} else {
				cmd.Flags().StringSlice(flag.Name, def, flag.Description)
			}
		case "decimal":
			def := ""
			if flag.Default != nil {
				if value, ok := flag.Default.(string); ok {
					def = value
				}
			}
			cmd.Flags().String(flag.Name, def, flag.Description)
		default: // string
			def := ""
			if flag.Default != nil {
				def = flag.Default.(string)
			}
			if flag.Short != "" {
				cmd.Flags().StringP(flag.Name, flag.Short, def, flag.Description)
			} else {
				cmd.Flags().String(flag.Name, def, flag.Description)
			}
		}

		if flag.Sensitive {
			cmd.Flags().String(flag.Name+"-file", "", "Owner-only input file for "+flag.Name)
			cmd.Flags().Bool(flag.Name+"-stdin", false, "Read "+flag.Name+" from stdin")
		}
		if flag.Hidden {
			_ = cmd.Flags().MarkHidden(flag.Name)
		}
		if flag.Required && !flag.Sensitive {
			_ = cmd.MarkFlagRequired(flag.Name)
		}
	}

	if domain.Name == "workorder" && action.Name == "create" {
		addWorkorderPlanDryRun(cmd, domain, action, apiClientFactory, logger, outputFormat, export)
	}

	return cmd
}

func validateActionInput(cmd *cobra.Command, args []string, action Action) error {
	if err := validateActionDefinition(action); err != nil {
		return err
	}
	if action.RejectExtraArgs && len(args) > len(action.Args) {
		return fmt.Errorf("%s accepts at most %d positional arguments", action.Name, len(action.Args))
	}

	for index, argument := range action.Args {
		if index >= len(args) {
			continue
		}
		value := strings.TrimSpace(args[index])
		if (strings.Contains(action.RESTPath, "{"+argument.Name+"}") || argument.Name == "id" || argument.Name == "externalGuid") && (value == "." || value == ".." || strings.ContainsAny(value, "/\\?#%")) {
			return fmt.Errorf("invalid %s: route delimiters are not allowed", argument.Name)
		}
		if argument.Type == "uuid" || argument.Type == "non-empty-uuid" {
			if !uuidValuePattern.MatchString(value) {
				return fmt.Errorf("invalid %s: must be a GUID", argument.Name)
			}
			if argument.Type == "non-empty-uuid" && strings.EqualFold(value, emptyUUIDValue) {
				return fmt.Errorf("invalid %s: must be a non-empty GUID", argument.Name)
			}
		}
		if len(argument.AllowedValues) > 0 && !containsExact(argument.AllowedValues, value) {
			return fmt.Errorf(
				"invalid %s: must be one of %s",
				argument.Name,
				strings.Join(argument.AllowedValues, ", "),
			)
		}
	}

	if _, _, err := offsetPagingValues(cmd, action); err != nil {
		return err
	}
	if err := validateTeamDeleteMetadata(cmd, action); err != nil {
		return err
	}
	if err := validateContactLogicalParents(cmd, action); err != nil {
		return err
	}
	if err := validateBugsAndFeaturesStatusChange(cmd, args, action); err != nil {
		return err
	}
	if err := validateRadioWorkorderDraftInput(cmd, args, action); err != nil {
		return err
	}
	if _, err := exactDecimalFlags(cmd, action); err != nil {
		return err
	}
	for _, flag := range action.Flags {
		if !cmd.Flags().Changed(flag.Name) {
			continue
		}
		if flag.Type == "uuid" || flag.Type == "non-empty-uuid" {
			value, _ := cmd.Flags().GetString(flag.Name)
			value = strings.TrimSpace(value)
			if !uuidValuePattern.MatchString(value) {
				return fmt.Errorf("invalid --%s: must be a GUID", flag.Name)
			}
			if flag.Type == "non-empty-uuid" && strings.EqualFold(value, emptyUUIDValue) {
				return fmt.Errorf("invalid --%s: must be a non-empty GUID", flag.Name)
			}
		}
		if flag.Required && (flag.Type == "string" || flag.Type == "uuid" || flag.Type == "non-empty-uuid") {
			value, _ := cmd.Flags().GetString(flag.Name)
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("--%s cannot be empty", flag.Name)
			}
		}
		if flag.MaxItems > 0 && flag.Type == "stringSlice" {
			values, _ := cmd.Flags().GetStringSlice(flag.Name)
			if len(values) > flag.MaxItems {
				return fmt.Errorf("--%s accepts at most %d values", flag.Name, flag.MaxItems)
			}
		}
		if flag.Type == "int" && (flag.MinValue > 0 || flag.MaxValue > 0) {
			value, _ := cmd.Flags().GetInt(flag.Name)
			if flag.MinValue > 0 && value < flag.MinValue {
				return fmt.Errorf("--%s must be at least %d", flag.Name, flag.MinValue)
			}
			if flag.MaxValue > 0 && value > flag.MaxValue {
				return fmt.Errorf("--%s must be at most %d", flag.Name, flag.MaxValue)
			}
		}
		if flag.MustBeTrue {
			value, _ := cmd.Flags().GetBool(flag.Name)
			if !value {
				return fmt.Errorf("--%s must be explicitly enabled", flag.Name)
			}
		}
		if flag.StrongETag {
			value, _ := cmd.Flags().GetString(flag.Name)
			if _, err := formatStrongETag(value); err != nil {
				return fmt.Errorf("invalid --%s: %w", flag.Name, err)
			}
		}
		if flag.Timestamp {
			value, _ := cmd.Flags().GetString(flag.Name)
			if _, err := time.Parse(time.RFC3339, value); err != nil {
				return fmt.Errorf("invalid --%s: use a date, time and timezone, for example 2027-01-10T08:00:00Z", flag.Name)
			}
		}
		if len(flag.AllowedValues) > 0 {
			value, _ := cmd.Flags().GetString(flag.Name)
			if !containsExact(flag.AllowedValues, strings.TrimSpace(value)) {
				return fmt.Errorf(
					"invalid --%s: must be one of %s",
					flag.Name,
					strings.Join(flag.AllowedValues, ", "),
				)
			}
		}
	}

	return nil
}

func validateActionDefinition(action Action) error {
	if action.DownloadResponseBody {
		if action.DownloadURLField != "" {
			return fmt.Errorf(
				"invalid action %s: a response-body download cannot also read a download URL field",
				action.Name,
			)
		}
		if !declaresStringFlag(action.Flags, action.DownloadOutputFlag) {
			return fmt.Errorf(
				"invalid action %s: a response-body download needs DownloadOutputFlag to name a string flag",
				action.Name,
			)
		}
	}
	if action.SecretResponseField != "" || action.SecretOutputFlag != "" {
		if action.SecretResponseField == "" || !action.DisableResponseExport ||
			!declaresStringFlag(action.Flags, action.SecretOutputFlag) {
			return fmt.Errorf("invalid action %s: a response secret needs an output flag and no response export", action.Name)
		}
	}
	if action.UseDomainBasePath && action.RESTPath != "" {
		return fmt.Errorf(
			"invalid action %s: domain-base routing cannot use REST path overrides",
			action.Name,
		)
	}

	rootObjectFiles := 0
	for _, flag := range action.Flags {
		if flag.RootJSONObjectFile {
			rootObjectFiles++
			if flag.Type != "string" || flag.BodyName != "" || flag.HeaderName != "" ||
				flag.QueryName != "" || flag.JSONFile || flag.UploadFile || flag.LocalOnly ||
				flag.MirrorHeaderInBody || flag.MustBeTrue || flag.StrongETag {
				return fmt.Errorf(
					"invalid action %s: --%s must be an unwrapped root-object JSON file",
					action.Name,
					flag.Name,
				)
			}
		}
		if flag.LocalOnly && ((flag.Type != "bool" && flag.Name != planPreviewFlag && !isEvidencePath(action, flag)) || flag.BodyName != "" ||
			flag.HeaderName != "" || flag.QueryName != "" || flag.JSONFile ||
			flag.RootJSONObjectFile || flag.UploadFile || flag.MirrorHeaderInBody ||
			flag.StrongETag) {
			return fmt.Errorf(
				"invalid action %s: --%s must be a local-only boolean",
				action.Name,
				flag.Name,
			)
		}
	}
	if rootObjectFiles > 1 {
		return fmt.Errorf("invalid action %s: only one root-object JSON file is allowed", action.Name)
	}
	if action.OffsetPagingMaxPageSize > 0 {
		for _, name := range []string{"page", "page-size"} {
			if !declaresPlainIntFlag(action.Flags, name) {
				return fmt.Errorf("invalid action %s: offset paging needs a plain int --%s flag", action.Name, name)
			}
		}
	}

	for _, argument := range action.Args {
		if len(argument.AllowedValues) == 0 {
			continue
		}
		if argument.Type != "string" {
			return fmt.Errorf(
				"invalid action %s: %s allowed values require a string argument",
				action.Name,
				argument.Name,
			)
		}
		if err := validateAllowedValues(action.Name, argument.Name, argument.AllowedValues, true); err != nil {
			return err
		}
	}

	for _, flag := range action.Flags {
		if len(flag.AllowedValues) == 0 {
			continue
		}
		if flag.Type != "string" {
			return fmt.Errorf(
				"invalid action %s: --%s allowed values require a string flag",
				action.Name,
				flag.Name,
			)
		}
		fieldName := flag.BodyName
		if fieldName == "" {
			fieldName = toCamelCase(flag.Name)
		}
		isRouteValue := fieldName == "id" || fieldName == "externalGuid" ||
			strings.Contains(action.RESTPath, "{"+fieldName+"}") ||
			strings.Contains(action.RESTPath, "{"+flag.Name+"}")
		if err := validateAllowedValues(action.Name, "--"+flag.Name, flag.AllowedValues, isRouteValue); err != nil {
			return err
		}
	}

	return nil
}

// Body enums may contain separators, such as image/png. Route enums must remain
// safe path components; exact membership is still enforced for both kinds of input.
func validateAllowedValues(actionName, label string, values []string, routeValue bool) error {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value == "" || strings.TrimSpace(value) != value || routeValue && strings.ContainsAny(value, "/\\?#") {
			return fmt.Errorf(
				"invalid action %s: %s contains an unsafe allowed route value",
				actionName,
				label,
			)
		}
		if _, exists := seen[value]; exists {
			return fmt.Errorf(
				"invalid action %s: %s contains duplicate allowed values",
				actionName,
				label,
			)
		}
		seen[value] = struct{}{}
	}
	return nil
}

// declaresPlainIntFlag reports whether name is an int flag that travels in the
// default body/query position, so offset paging can replace it.
func declaresPlainIntFlag(flags []FlagDef, name string) bool {
	for _, flag := range flags {
		if flag.Name == name {
			return flag.Type == "int" && flag.BodyName == "" && flag.QueryName == "" &&
				flag.HeaderName == "" && !flag.LocalOnly
		}
	}
	return false
}

// offsetPagingValues converts --page/--page-size into the skip/take pair.
func offsetPagingValues(cmd *cobra.Command, action Action) (int, int, error) {
	if action.OffsetPagingMaxPageSize <= 0 {
		return 0, 0, nil
	}
	page, err := cmd.Flags().GetInt("page")
	if err != nil {
		return 0, 0, fmt.Errorf("reading --page: %w", err)
	}
	pageSize, err := cmd.Flags().GetInt("page-size")
	if err != nil {
		return 0, 0, fmt.Errorf("reading --page-size: %w", err)
	}
	if page < 1 {
		return 0, 0, fmt.Errorf("invalid --page: must be 1 or greater")
	}
	if pageSize < 1 || pageSize > action.OffsetPagingMaxPageSize {
		return 0, 0, fmt.Errorf("invalid --page-size: must be between 1 and %d", action.OffsetPagingMaxPageSize)
	}
	maxInt32 := 1<<31 - 1
	if page-1 > (maxInt32-pageSize)/pageSize {
		return 0, 0, fmt.Errorf("invalid --page: page %d is out of range", page)
	}
	return (page - 1) * pageSize, pageSize, nil
}

func declaresStringFlag(flags []FlagDef, name string) bool {
	if name == "" {
		return false
	}
	for _, flag := range flags {
		if flag.Name == name {
			return flag.Type == "" || flag.Type == "string"
		}
	}
	return false
}

func containsExact(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func executeAction(cmd *cobra.Command, args []string, domain *Domain, action Action, apiClient *client.APIClient, logger *logging.Logger, outputFormat *string, export *ExportConfig) error {
	return runAction(cmd, args, domain, action, apiClient, logger, outputFormat, export, nil)
}

// runAction sends one action. acceptedCredits is set only when a paid AI action is sent again after
// the person approved a changed price; nil makes a paid action ask first.
func runAction(cmd *cobra.Command, args []string, domain *Domain, action Action, apiClient *client.APIClient, logger *logging.Logger, outputFormat *string, export *ExportConfig, acceptedCredits *int) error {
	decimals, decimalErr := exactDecimalFlags(cmd, action)
	if decimalErr != nil {
		return decimalErr
	}
	toolArgs := make(map[string]any)
	queryParams := make(map[string]any)
	downloadOutputPath := ""
	downloadDefaultBase := ""

	// Positional args
	for i, argDef := range action.Args {
		if i >= len(args) {
			if argDef.Required {
				return fmt.Errorf("missing required argument: %s", argDef.Name)
			}
			continue
		}
		value := convertArg(args[i], argDef.Type)
		if argDef.Name == action.DownloadDefaultArg {
			downloadDefaultBase = fmt.Sprint(value)
		}
		if argDef.QueryName != "" {
			queryParams[argDef.QueryName] = value
			continue
		}
		bodyName := argDef.Name
		if argDef.BodyName != "" {
			bodyName = argDef.BodyName
		}
		toolArgs[bodyName] = value
	}

	// Flags. HeaderName routes a flag to an HTTP header instead of the body /
	// query — kept separate so it never leaks back into toolArgs (which would
	// re-introduce the `Idempotency-Key`-as-body-field bug fixed by adding
	// HeaderName in the first place).
	headers := make(map[string]string)
	var uploadField, uploadPath string
	for _, flag := range action.Flags {
		if flag.Name == action.DownloadOutputFlag {
			if cmd.Flags().Changed(flag.Name) {
				downloadOutputPath, _ = cmd.Flags().GetString(flag.Name)
			}
			continue
		}
		if flag.LocalOnly || flag.Name == action.SecretOutputFlag {
			continue
		}
		if flag.Type == "decimal" {
			if value, ok := decimals[flag.Name]; ok {
				if flag.QueryName != "" {
					queryParams[flag.QueryName] = value
				} else {
					name := flag.BodyName
					if name == "" {
						name = toCamelCase(flag.Name)
					}
					toolArgs[name] = value
				}
			}
			continue
		}
		if flag.QueryName != "" {
			if !cmd.Flags().Changed(flag.Name) {
				if flag.Default != nil {
					queryParams[flag.QueryName] = flag.Default
				}
				continue
			}
			switch flag.Type {
			case "int":
				v, _ := cmd.Flags().GetInt(flag.Name)
				queryParams[flag.QueryName] = v
			case "bool":
				v, _ := cmd.Flags().GetBool(flag.Name)
				queryParams[flag.QueryName] = v
			case "float":
				v, _ := cmd.Flags().GetFloat64(flag.Name)
				queryParams[flag.QueryName] = v
			case "stringSlice":
				v, _ := cmd.Flags().GetStringSlice(flag.Name)
				queryParams[flag.QueryName] = v
			default:
				v, _ := cmd.Flags().GetString(flag.Name)
				queryParams[flag.QueryName] = v
			}
			continue
		}
		if flag.HeaderName != "" {
			var headerValue string
			if cmd.Flags().Changed(flag.Name) {
				v, _ := cmd.Flags().GetString(flag.Name)
				if v != "" {
					if flag.StrongETag {
						formatted, formatErr := formatStrongETag(v)
						if formatErr != nil {
							return fmt.Errorf("invalid --%s: %w", flag.Name, formatErr)
						}
						v = formatted
					}
					headers[flag.HeaderName] = v
					headerValue = v
				}
			} else if flag.Default != nil {
				if dv, ok := flag.Default.(string); ok && dv != "" {
					if flag.StrongETag {
						formatted, formatErr := formatStrongETag(dv)
						if formatErr != nil {
							return fmt.Errorf("invalid default --%s: %w", flag.Name, formatErr)
						}
						dv = formatted
					}
					headers[flag.HeaderName] = dv
					headerValue = dv
				}
			}
			if headerValue == "" && flag.GenerateGUIDIfEmpty {
				generated, err := newRequestGUID()
				if err != nil {
					return fmt.Errorf("generate --%s: %w", flag.Name, err)
				}
				headers[flag.HeaderName] = generated
				headerValue = generated
				fmt.Fprintf(cmd.ErrOrStderr(), "Using generated --%s %s; pass it again to retry this request safely.\n", flag.Name, generated)
			}
			if flag.MirrorHeaderInBody && headerValue != "" {
				fieldName := flag.BodyName
				if fieldName == "" {
					fieldName = toCamelCase(flag.Name)
				}
				toolArgs[fieldName] = headerValue
			}
			continue
		}
		fieldName := flag.BodyName
		if fieldName == "" {
			fieldName = toCamelCase(flag.Name)
		}
		if flag.RootJSONObjectFile {
			if cmd.Flags().Changed(flag.Name) {
				path, _ := cmd.Flags().GetString(flag.Name)
				parsed, err := readRootJSONObjectFile(path)
				if err != nil {
					return fmt.Errorf("reading --%s: %w", flag.Name, err)
				}
				if err := mergeRootJSONObject(toolArgs, parsed); err != nil {
					return fmt.Errorf("reading --%s: %w", flag.Name, err)
				}
			}
			continue
		}
		if flag.JSONFile {
			if cmd.Flags().Changed(flag.Name) {
				v, _ := cmd.Flags().GetString(flag.Name)
				parsed, err := readJSONFileFlag(v)
				if err != nil {
					return fmt.Errorf("reading --%s: %w", flag.Name, err)
				}
				toolArgs[fieldName] = parsed
			}
			continue
		}
		if flag.UploadFile {
			if cmd.Flags().Changed(flag.Name) {
				uploadField = fieldName
				uploadPath, _ = cmd.Flags().GetString(flag.Name)
			}
			continue
		}
		if !cmd.Flags().Changed(flag.Name) {
			if flag.Default != nil {
				toolArgs[fieldName] = flag.Default
			}
			continue
		}
		switch flag.Type {
		case "int":
			v, _ := cmd.Flags().GetInt(flag.Name)
			toolArgs[fieldName] = v
		case "bool":
			v, _ := cmd.Flags().GetBool(flag.Name)
			toolArgs[fieldName] = v
		case "float":
			v, _ := cmd.Flags().GetFloat64(flag.Name)
			toolArgs[fieldName] = v
		case "stringSlice":
			v, _ := cmd.Flags().GetStringSlice(flag.Name)
			toolArgs[fieldName] = v
		default:
			v, _ := cmd.Flags().GetString(flag.Name)
			toolArgs[fieldName] = v
		}
	}

	// FixedBody constants are merged after flags so they win over any flag that would
	// otherwise shadow them; they are the verb's invariant part of the request body.
	for key, value := range action.FixedBody {
		toolArgs[key] = value
	}

	if action.OffsetPagingMaxPageSize > 0 {
		skip, take, err := offsetPagingValues(cmd, action)
		if err != nil {
			return err
		}
		delete(toolArgs, "page")
		delete(toolArgs, "pageSize")
		queryParams["skip"] = skip
		queryParams["take"] = take
	}

	prepareRadioWorkorderDraftAnswer(action, toolArgs)
	if err := prepareCalendarMove(action, toolArgs); err != nil {
		return err
	}
	if err := prepareFailureHistory(action, toolArgs, queryParams, cmd.Flags().Changed("dry-run"), time.Now()); err != nil {
		return err
	}
	if err := prepareWebhookCreate(domain, action, toolArgs); err != nil {
		return err
	}
	if err := prepareITUpcoming(action, toolArgs); err != nil {
		return err
	}
	if err := prepareITNoise(action, toolArgs); err != nil {
		return err
	}
	action, knowledgeErr := prepareITKnowledge(cmd, action, toolArgs)
	if knowledgeErr != nil {
		return knowledgeErr
	}
	if err := validateSisterQuery(action, toolArgs, queryParams); err != nil {
		return err
	}
	if err := prepareSafetyRequest(cmd, action, toolArgs, queryParams); err != nil {
		return err
	}
	if err := prepareAssetStop(action, toolArgs, queryParams); err != nil {
		return err
	}
	if err := validateMaintenanceTuningQuery(action, queryParams); err != nil {
		return err
	}
	if err := validateRepairReview(action, toolArgs); err != nil {
		return err
	}
	if err := validateComplianceResult(action, toolArgs); err != nil {
		return err
	}
	bundle, bundleErr := prepareWarrantyBundle(cmd, action, args, apiClient)
	if bundleErr != nil {
		return bundleErr
	}
	if err := validateCreditRequestAnswer(action, toolArgs); err != nil {
		return err
	}
	if action.ToolName == "UteamupPartSubstitutes" && queryParams["reviewGuid"] != nil && queryParams["assetGuid"] == nil {
		return fmt.Errorf("--manual-review-guid requires --asset-guid")
	}
	if action.ToolName == "UteamupPartMergePreview" && strings.EqualFold(fmt.Sprint(toolArgs["keepGuid"]), fmt.Sprint(toolArgs["duplicateGuid"])) {
		return fmt.Errorf("choose two different part GUIDs for --keep-guid and --duplicate-guid")
	}
	if err := validateWorkorderMoveAction(action, toolArgs); err != nil {
		return err
	}
	if err := prepareSBOMAffected(action, toolArgs); err != nil {
		return err
	}
	if err := validateWorkorderWaitingAction(action, toolArgs, queryParams); err != nil {
		return err
	}
	if err := validateWorkorderPackAction(action, toolArgs, queryParams); err != nil {
		return err
	}
	if err := validateWorkorderVisitAction(action, toolArgs); err != nil {
		return err
	}
	if err := validateStockLotAction(action, toolArgs, queryParams); err != nil {
		return err
	}
	if err := prepareITScan(action, toolArgs); err != nil {
		return err
	}
	if err := validateStockDemandRequest(action, toolArgs); err != nil {
		return err
	}
	if domain.Name == "camera" {
		payload, clipErr := cameraPayload(action, toolArgs, queryParams)
		if clipErr != nil {
			return clipErr
		}
		toolArgs = payload
	}
	if err := validateManualRequest(action, toolArgs); err != nil {
		return err
	}

	if err := validateLocationAccessReviewedOriginal(action, toolArgs); err != nil {
		return err
	}
	if err := validateLocationComplianceOriginal(action, toolArgs); err != nil {
		return err
	}
	if err := validateLocationKnowledgeOriginal(action, toolArgs); err != nil {
		return err
	}

	if err := validateLocationNodeOriginal(action, toolArgs); err != nil {
		return err
	}
	permitGUID := toolArgs["workPermitGuid"]
	if err := confirmPermitRevoke(cmd, action, toolArgs); err != nil {
		return err
	}

	if action.CustomerPortal {
		if err := apiClient.UsePortalCustomer(); err != nil {
			return err
		}
	}

	if action.PrepareArgs != nil {
		prepared, prepareErr := action.PrepareArgs(toolArgs)
		if prepareErr != nil {
			return prepareErr
		}
		toolArgs = prepared
	}
	sentArgs := maps.Clone(toolArgs)

	secretPath, err := responseSecretPath(cmd, action)
	if err != nil {
		return err
	}

	rosterAsset := fmt.Sprint(toolArgs["assetGuid"])

	price, paid := aiPrices[domain.Name+"/"+action.Name]
	paid = paid && (price.free == nil || !price.free(toolArgs))
	if paid && action.MCPOnly {
		// CallTool refuses a session without an API key and sends nothing, so no price is asked for either.
		_, apiKey, sessionErr := apiClient.SessionPrincipal()
		paid = sessionErr == nil && apiKey
	}
	if paid {
		if !action.MCPOnly {
			// Invalid input is refused before anyone is asked to approve a price.
			if err := validateRouteValues(action, toolArgs); err != nil {
				return err
			}
		}
		if acceptedCredits == nil {
			credits, err := approveAIPrice(cmd, price, apiClient, domain, action, toolArgs)
			if err != nil {
				return err
			}
			acceptedCredits = &credits
		}
		if price.accept != nil {
			price.accept(toolArgs, *acceptedCredits)
		}
		// Endpoints that do not read the approved price ignore the query field. MCP tools reject
		// unknown arguments, so it is never sent there.
		if !action.MCPOnly {
			queryParams["acceptedCredits"] = *acceptedCredits
		}
	}
	// reviewPaid explains a missing AI answer, or sends the action again at a newly approved price.
	reviewPaid := func(quote *aiprice.Quote, failure error) (resent bool, err error) {
		if quote == nil {
			return false, failure
		}
		if err := approveChangedPrice(cmd, *quote); err != nil {
			return false, err
		}
		return true, runAction(cmd, args, domain, action, apiClient, logger, outputFormat, export, &quote.Credits)
	}

	if action.minimumTimeout > 0 {
		apiClient = apiClient.WithMinimumTimeout(action.minimumTimeout)
	}
	ctx, cancel := context.WithTimeout(context.Background(), max(60*time.Second, action.minimumTimeout))
	defer cancel()
	if err := prepareITCloud(ctx, action, toolArgs, apiClient); err != nil {
		return err
	}

	var result json.RawMessage
	viewArgs := toolArgs // the REST path below consumes some of toolArgs
	if action.DownloadResponseBody {
		if downloadOutputPath == "" {
			downloadOutputPath, err = defaultResponseBodyPath(action, toolArgs, queryParams)
			if err != nil {
				return err
			}
		}
		if err := client.EnsureDownloadOutputIsFree(downloadOutputPath); err != nil {
			return err
		}
	}
	continueByPerson := false
	if action.PersonDecision {
		continueByPerson, err = needsPersonContinuation(apiClient)
		if err != nil {
			return err
		}
	}
	useTool := action.MCPOnly || continueByPerson
	if action.APIKeyTool {
		person, apiKey, sessionErr := apiClient.SessionPrincipal()
		if sessionErr != nil {
			return sessionErr
		}
		if !person && !apiKey {
			return fmt.Errorf("sign in again with ut login before using %s", action.Name)
		}
		useTool = apiKey
	}
	if useTool {
		if len(headers) > 0 || len(queryParams) > 0 || uploadPath != "" {
			return fmt.Errorf("MCP-only action %s cannot use REST headers, query flags, or uploads", action.Name)
		}
		toolName := mcpToolName(action.ToolName)
		logger.Debug("calling MCP tool %s with args %v", toolName, loggedArgsForAction(action, toolArgs))
		result, err = apiClient.CallTool(ctx, toolName, toolArgs)
		if err != nil {
			if paid {
				_, err = reviewPaid(aiprice.ReviewError(err))
			}
			return withFailureHint(action, err)
		}
		if continueByPerson {
			result, err = personContinuation(result, toolArgs["visitGuid"])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "Not accepted. A signed-in person must open reviewUrl and decide.")
		}
	} else {
		// Build REST endpoint path from domain and action. Path-template placeholders
		// consumed during substitution are stripped from the body so they don't double-
		// leak as JSON fields on POST/PUT/PATCH.
		if err := validateRouteValues(action, toolArgs); err != nil {
			return err
		}
		viewArgs = maps.Clone(toolArgs)
		restPath, consumed := buildRESTPath(domain, action, toolArgs)
		restPath = appendQueryParameters(restPath, queryParams)
		for _, name := range consumed {
			delete(toolArgs, name)
		}

		// Action.HTTPMethod wins over the action-name-based default. The static map
		// covers the standard CRUD verbs; the `update-<sub>` rule is the fallback.
		httpMethod := action.HTTPMethod
		if httpMethod == "" {
			httpMethod = HTTPMethod[action.Name]
		}
		if httpMethod == "" {
			if strings.HasPrefix(action.Name, "update-") {
				httpMethod = "PATCH"
			} else {
				httpMethod = "GET"
			}
		}

		loggedArgs, loggedHeaders := redactSensitiveActionValues(action, toolArgs, headers)
		logger.Debug("calling %s %s (tool: %s) with args %v headers %v", httpMethod, restPath, action.ToolName, loggedArgs, loggedHeaders)

		if action.DownloadResponseBody {
			written, downloadErr := apiClient.CallRESTDownload(ctx, httpMethod, restPath, downloadOutputPath, toolArgs, headers, action.Name)
			if downloadErr != nil {
				return downloadErr
			}
			summary, _ := json.Marshal(map[string]any{"path": downloadOutputPath, "bytes": written})
			return output.Print(output.ParseFormat(*outputFormat), summary)
		}
		if domain.Name == "camera" && httpMethod == "POST" {
			result, err = apiClient.CallWorkorderClipStep(ctx, restPath, toolArgs, uploadPath)
		} else if domain.Name == "vendor" && uploadPath != "" && uploadField == "logoFile" {
			fields, formErr := vendorLogoFields(toolArgs)
			if formErr != nil {
				return formErr
			}
			result, err = apiClient.CallRESTUploadForm(ctx, httpMethod, restPath, uploadField, uploadPath, fields, headers, action.Name)
		} else if uploadPath != "" && action.FormBody {
			result, err = apiClient.CallRESTUploadForm(ctx, httpMethod, restPath, uploadField, uploadPath, toolArgs, headers, action.Name)
		} else if uploadPath != "" {
			result, err = apiClient.CallRESTUpload(ctx, httpMethod, restPath, uploadField, uploadPath, toolArgs, headers, action.Name)
		} else if action.FormBody {
			result, err = apiClient.CallRESTForm(ctx, httpMethod, restPath, toolArgs, headers, action.FormObjectFields...)
		} else if action.JSONBody {
			result, err = apiClient.CallRESTJSON(ctx, httpMethod, restPath, toolArgs, headers)
		} else {
			result, err = apiClient.CallREST(ctx, httpMethod, restPath, toolArgs, headers, action.Name)
			err = explainPermitRevokeError(action, permitGUID, err)
		}
		if err != nil {
			if paid {
				_, err = reviewPaid(aiprice.ReviewError(err))
				return err
			}
			if isSafetyRoster(action) {
				return rosterUnavailable(err)
			}
			if action.explainError != nil {
				return action.explainError(err)
			}
			return withFailureHint(action, explainSafetyError(action, toolArgs, explainReadinessError(action, err)))
		}
	}
	if action.CheckResult != nil {
		if err := action.CheckResult(sentArgs, result); err != nil {
			return withFailureHint(action, err)
		}
	}

	if secretPath != "" {
		if result, err = saveResponseSecret(action, secretPath, result); err != nil {
			return err
		}
	}

	if isSafetyRoster(action) {
		return printMachineRoster(action, rosterAsset, output.ParseFormat(*outputFormat), result)
	}

	if domain.Name == "accounting-link" {
		if result, err = accountingLinkResult(action, result); err != nil {
			return err
		}
	}

	if bundle != nil {
		written, bundleErr := bundle.write(result)
		if bundleErr != nil {
			return bundleErr
		}
		var deadline any
		if bundle.deadline != "" {
			deadline = bundle.deadline
		}
		summary, _ := json.Marshal(map[string]any{"path": bundle.output, "bytes": written, "reviewRequired": true, "submitted": false, "maturity": "Preview",
			"claimDeadlineKnown": bundle.deadline != "", "claimDeadline": deadline})
		return output.Print(output.ParseFormat(*outputFormat), summary)
	}

	if action.PollWaitFlag != "" {
		wait, _ := cmd.Flags().GetBool(action.PollWaitFlag)
		if wait {
			polled, pollErr := pollUntilTerminal(apiClient, domain, action, result, logger)
			if pollErr != nil {
				return pollErr
			}
			result = polled
		}
	}

	if paid {
		resent, reviewErr := reviewPaid(aiprice.Review(result))
		if resent {
			return reviewErr
		}
		if reviewErr != nil {
			// Scripts still get the answer body, and people still get anything that works without AI.
			format := output.ParseFormat(*outputFormat)
			if format != output.FormatTable || hasAnswerContent(result) {
				if err := output.Print(format, result); err != nil {
					return err
				}
			}
			return reviewErr
		}
	}

	if action.DownloadURLField != "" {
		var payload map[string]any
		if err := json.Unmarshal(result, &payload); err != nil {
			autobug.ReportUnmarshalError(domain.Name+"/"+action.Name+"/download-url", err)
			return fmt.Errorf("reading download response: %w", err)
		}
		downloadURL, ok := payload[action.DownloadURLField].(string)
		if !ok || strings.TrimSpace(downloadURL) == "" {
			return fmt.Errorf("download response is missing %s", action.DownloadURLField)
		}
		if downloadOutputPath == "" {
			downloadOutputPath = defaultDownloadPath(downloadDefaultBase, downloadURL)
		}
		written, err := apiClient.DownloadFile(ctx, downloadURL, downloadOutputPath)
		if err != nil {
			return err
		}
		result, err = json.Marshal(map[string]any{"path": downloadOutputPath, "bytes": written})
		if err != nil {
			return fmt.Errorf("formatting download result: %w", err)
		}
	}

	if action.DownloadResponseBody {
		written, err := client.WriteDownloadFile(downloadOutputPath, bytes.NewReader(result))
		if err != nil {
			return err
		}
		summary, err := json.Marshal(map[string]any{"path": downloadOutputPath, "bytes": written})
		if err != nil {
			return fmt.Errorf("formatting download result: %w", err)
		}
		// The body is a file, not JSON, so the profile JSON export is skipped.
		return output.Print(output.ParseFormat(*outputFormat), summary)
	}

	if err := checkPermitResult(cmd, action, result); err != nil {
		return err
	}

	if action.ToolName == "UteamupWorkorderComplete" && toolArgs["resolveLinkedAlert"] == true {
		reportLinkedAlert(ctx, cmd.ErrOrStderr(), apiClient, args[0])
	}
	result = showUnknownValues(action, result, output.FormatJSON)
	// Deferred so an open question is the last thing shown, below the result.
	defer printRadioWorkorderDraftNotice(cmd.ErrOrStderr(), action, result)
	if action.shapeResult != nil {
		if result, err = action.shapeResult(result); err != nil {
			return err
		}
	}

	if action.EmptyResultAsNull && len(bytes.TrimSpace(result)) == 0 {
		result = json.RawMessage("null")
	}

	// Export JSON to file if enabled
	if export != nil && export.Enabled && result != nil && !action.DisableResponseExport {
		exportName := action.Name
		if action.CustomerPortal {
			// "requests list" and "visits list" must not overwrite each other's file.
			exportName = action.Group + "_" + action.Name
		}
		if exportErr := exportJSON(export, domain.Name, exportName, result, logger); exportErr != nil {
			logger.Warn("failed to export JSON: %v", exportErr)
		}
	}

	noteAlreadyRecorded(cmd.ErrOrStderr(), action, result)
	format := output.ParseFormat(*outputFormat)
	if format == output.FormatTable && action.FormatHuman != nil {
		if text, formatErr := action.FormatHuman(result); formatErr == nil {
			fmt.Print(text)
			return nil
		}
	}
	if action.TableView != nil && format == output.FormatTable {
		return action.TableView(cmd.OutOrStdout(), result, viewArgs)
	}
	if result, err = presentSafetyResult(cmd, action, format, result); err != nil {
		return err
	}
	if action.ToolName == visitCreateTool {
		result = presentVisitInvitation(cmd.ErrOrStderr(), format, result)
	}
	if action.renderTable != nil && format == output.FormatTable {
		err = action.renderTable(os.Stdout, result)
	} else {
		shown := showUnknownValues(action, result, format)
		err = printActionResult(action, format, presentWaitingRows(action, format, shown))
		if err == nil && format == output.FormatTable {
			err = printFilingDeadlines(os.Stdout, action, shown)
		}
	}
	if err == nil && action.checkOutcome != nil {
		return action.checkOutcome(result)
	}
	return err
}

func withFailureHint(action Action, err error) error {
	if action.FailureHint == "" {
		return err
	}
	return fmt.Errorf("%s: %w", action.FailureHint, err)
}

// pollWaitInterval and pollWaitTimeout bound a --wait run. The interval is long enough
// not to hammer the API and short enough that a job finishing in seconds still feels
// immediate; the timeout is the caller's guarantee that --wait always returns.
const (
	pollWaitInterval = 3 * time.Second
	pollWaitTimeout  = 10 * time.Minute
)

// pollUntilTerminal re-reads the record the action just queued until its status field
// reaches a terminal value, and returns that last read. A response that carries no
// identifier, or that is already terminal, is returned untouched — the caller is not
// made to wait for work that is already done.
func mcpToolName(name string) string {
	if name == "" || strings.Contains(name, "_") {
		return name
	}
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteByte(byte(r + ('a' - 'A')))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func pollUntilTerminal(
	apiClient *client.APIClient,
	domain *Domain,
	action Action,
	first json.RawMessage,
	logger *logging.Logger,
) (json.RawMessage, error) {
	var payload map[string]any
	if err := json.Unmarshal(first, &payload); err != nil {
		autobug.ReportUnmarshalError(domain.Name+"/"+action.Name+"/poll-initial", err)
		return nil, fmt.Errorf("reading queued response: %w", err)
	}
	identifier, ok := payload[action.PollIdentifierField].(string)
	if !ok || strings.TrimSpace(identifier) == "" {
		return first, nil
	}
	if isTerminalStatus(payload[action.PollStatusField], action.PollTerminalStatuses) {
		return first, nil
	}

	basePath := domain.APIPath
	if basePath == "" {
		basePath = "/api/" + strings.ReplaceAll(domain.Name, "-", "")
	}
	suffix, _ := expandPathTemplate(action.PollPath, map[string]any{action.PollIdentifierField: identifier})
	pollPath := basePath + "/" + suffix

	ctx, cancel := context.WithTimeout(context.Background(), pollWaitTimeout)
	defer cancel()

	latest := first
	for {
		select {
		case <-ctx.Done():
			return latest, fmt.Errorf("timed out after %s waiting for %s to finish", pollWaitTimeout, identifier)
		case <-time.After(pollWaitInterval):
		}

		next, err := apiClient.CallREST(ctx, "GET", pollPath, nil, nil, action.Name)
		if err != nil {
			return nil, err
		}
		latest = next

		var polled map[string]any
		if err := json.Unmarshal(next, &polled); err != nil {
			autobug.ReportUnmarshalError(domain.Name+"/"+action.Name+"/poll-status", err)
			return nil, fmt.Errorf("reading polled response: %w", err)
		}
		if isTerminalStatus(polled[action.PollStatusField], action.PollTerminalStatuses) {
			return next, nil
		}
		logger.Debug("waiting for %s: status %v", identifier, polled[action.PollStatusField])
	}
}

func isTerminalStatus(value any, terminal []string) bool {
	status, ok := value.(string)
	if !ok {
		return false
	}
	for _, candidate := range terminal {
		if strings.EqualFold(status, candidate) {
			return true
		}
	}
	return false
}

func formatStrongETag(value string) (string, error) {
	if value == "" || strings.TrimSpace(value) != value {
		return "", fmt.Errorf("must be one non-empty opaque token without surrounding whitespace")
	}
	if value == "*" || strings.HasPrefix(strings.ToUpper(value), "W/") ||
		strings.Contains(value, ",") {
		return "", fmt.Errorf("must not be weak, wildcard, or contain multiple ETags")
	}

	opaque := value
	if strings.HasPrefix(value, "\"") || strings.HasSuffix(value, "\"") {
		if len(value) < 3 || !strings.HasPrefix(value, "\"") ||
			!strings.HasSuffix(value, "\"") {
			return "", fmt.Errorf("has mismatched ETag quotes")
		}
		opaque = value[1 : len(value)-1]
	}
	if opaque == "" || len(opaque) > 128 || strings.ContainsAny(opaque, "\",") ||
		strings.IndexFunc(opaque, func(character rune) bool {
			return character < 0x20 || character == 0x7f
		}) >= 0 {
		return "", fmt.Errorf("contains an invalid opaque ETag token")
	}
	return "\"" + opaque + "\"", nil
}

// defaultResponseBodyPath expands DownloadDefaultName against the request
// values. The result must be a bare file name in the working directory.
func defaultResponseBodyPath(action Action, toolArgs, queryParams map[string]any) (string, error) {
	values := make(map[string]any, len(toolArgs)+len(queryParams))
	for key, value := range queryParams {
		values[key] = value
	}
	for key, value := range toolArgs {
		values[key] = value
	}
	name, _ := expandPathTemplate(action.DownloadDefaultName, values)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "{}") ||
		filepath.Base(name) != name {
		return "", fmt.Errorf("cannot name the download file; pass --%s", action.DownloadOutputFlag)
	}
	return name, nil
}

func defaultDownloadPath(base, rawURL string) string {
	extension := ".bin"
	if parsed, err := url.Parse(rawURL); err == nil {
		if candidate := filepath.Ext(parsed.Path); candidate != "" && len(candidate) <= 10 {
			extension = candidate
		}
	}
	if strings.TrimSpace(base) == "" {
		base = "uteamup-download"
	}
	return base + extension
}

func loggedArgsForAction(action Action, args map[string]any) map[string]any {
	logged, _ := redactSensitiveActionValues(action, args, nil)
	return logged
}

func appendQueryParameters(path string, params map[string]any) string {
	if len(params) == 0 {
		return path
	}
	values := url.Values{}
	for key, value := range params {
		switch typed := value.(type) {
		case []string:
			for _, item := range typed {
				values.Add(key, item)
			}
		default:
			values.Set(key, fmt.Sprint(value))
		}
	}
	encoded := values.Encode()
	if encoded == "" {
		return path
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + encoded
}

// redactSensitiveActionValues returns diagnostic-only copies with values from
// Sensitive flags removed. The original request maps are never mutated.
func redactSensitiveActionValues(action Action, args map[string]any, headers map[string]string) (map[string]any, map[string]string) {
	redactedArgs := make(map[string]any, len(args))
	for key, value := range args {
		redactedArgs[key] = value
	}
	redactedHeaders := make(map[string]string, len(headers))
	for key, value := range headers {
		redactedHeaders[key] = value
	}

	for _, field := range action.SensitiveBodyFields {
		if _, exists := redactedArgs[field]; exists {
			redactedArgs[field] = "[REDACTED]"
		}
	}

	for _, flag := range action.Flags {
		if !flag.Sensitive {
			continue
		}
		if flag.HeaderName != "" {
			if _, exists := redactedHeaders[flag.HeaderName]; exists {
				redactedHeaders[flag.HeaderName] = "[REDACTED]"
			}
			continue
		}

		fieldName := flag.BodyName
		if fieldName == "" {
			fieldName = toCamelCase(flag.Name)
		}
		if _, exists := redactedArgs[fieldName]; exists {
			redactedArgs[fieldName] = "[REDACTED]"
		}
	}

	return redactedArgs, redactedHeaders
}

// readJSONFileFlag loads a JSONFile-marked flag: the file at path is read and
// parsed as JSON; the parsed value (array or object) becomes the body field.
func readJSONFileFlag(path string) (any, error) {
	data, err := security.ReadFile(path, maximumRegistryJSONFileBytes)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	parsed, err := decodeStrictJSONValue(decoder)
	if err != nil {
		return nil, fmt.Errorf("parsing %s as JSON: %w", filepath.Base(path), err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("parsing %s as JSON: multiple root values", filepath.Base(path))
		}
		return nil, fmt.Errorf("parsing %s as JSON: %w", filepath.Base(path), err)
	}
	return parsed, nil
}

var rejectedRootObjectWrappers = map[string]struct{}{
	"args":      {},
	"arguments": {},
	"body":      {},
	"data":      {},
	"input":     {},
	"model":     {},
	"payload":   {},
	"request":   {},
}

// readRootJSONObjectFile loads one strict JSON object for direct request-root
// merging. It rejects wrapper-shaped payloads because the caller cannot know
// or choose an API binder wrapper for this primitive.
func readRootJSONObjectFile(path string) (map[string]any, error) {
	data, err := security.ReadFile(path, maximumRegistryJSONFileBytes)
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	// Preserve original numeric lexemes and precision in reviewed request files.
	decoder.UseNumber()
	parsed, err := decodeStrictJSONValue(decoder)
	if err != nil {
		return nil, fmt.Errorf("parsing %s as JSON: %w", filepath.Base(path), err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("parsing %s as JSON: multiple root values", filepath.Base(path))
		}
		return nil, fmt.Errorf("parsing %s as JSON: %w", filepath.Base(path), err)
	}

	object, ok := parsed.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must contain one JSON object at the root", filepath.Base(path))
	}
	if len(object) == 1 {
		for key := range object {
			if _, rejected := rejectedRootObjectWrappers[strings.ToLower(key)]; rejected {
				return nil, fmt.Errorf(
					"%s must contain request fields directly, without a %q wrapper",
					filepath.Base(path),
					key,
				)
			}
		}
	}
	return object, nil
}

func decodeStrictJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}

	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}

	switch delimiter {
	case '{':
		object := make(map[string]any)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("object field name is not a string")
			}
			if _, exists := object[key]; exists {
				return nil, fmt.Errorf("duplicate JSON object field %q", key)
			}
			value, err := decodeStrictJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		closing, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		if closing != json.Delim('}') {
			return nil, fmt.Errorf("JSON object is not closed")
		}
		return object, nil
	case '[':
		array := make([]any, 0)
		for decoder.More() {
			value, err := decodeStrictJSONValue(decoder)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		closing, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		if closing != json.Delim(']') {
			return nil, fmt.Errorf("JSON array is not closed")
		}
		return array, nil
	default:
		return nil, fmt.Errorf("unexpected JSON delimiter %q", delimiter)
	}
}

func mergeRootJSONObject(destination, source map[string]any) error {
	keys := make([]string, 0, len(source))
	for key := range source {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, exists := destination[key]; exists {
			return fmt.Errorf("request field %q is supplied more than once", key)
		}
	}
	for _, key := range keys {
		destination[key] = source[key]
	}
	return nil
}

// exportJSON writes the raw JSON response to a file in the export directory.
func exportJSON(export *ExportConfig, domainName, actionName string, data json.RawMessage, logger *logging.Logger) error {
	dir := export.Dir
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".uteamup", "exports")
	}
	// Expand ~ if present
	if strings.HasPrefix(dir, "~/") {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, dir[2:])
	}

	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("creating export dir: %w", err)
	}

	// Pretty-print the JSON
	var pretty json.RawMessage
	indented, err := json.MarshalIndent(json.RawMessage(data), "", "  ")
	if err != nil {
		pretty = data
	} else {
		pretty = indented
	}

	filename := fmt.Sprintf("%s_%s.json", domainName, actionName)
	path := filepath.Join(dir, filename)
	if err := security.WriteFile(path, pretty); err != nil {
		return fmt.Errorf("writing export: %w", err)
	}

	logger.Info("exported JSON to %s", path)
	return nil
}

// buildRESTPath constructs the REST API path from domain + action.
// Returns the path and the list of arg names consumed by path-template
// substitution (those must be removed from the JSON body before the request
// is sent so the same arg doesn't appear in both URL and body).
func buildRESTPath(domain *Domain, action Action, args map[string]any) (string, []string) {
	domainBasePath := domain.APIPath
	if domainBasePath == "" {
		domainBasePath = "/api/" + strings.ReplaceAll(domain.Name, "-", "")
	}
	if action.UseDomainBasePath {
		return domainBasePath, nil
	}

	basePath := action.RESTBasePath
	if basePath == "" {
		basePath = domainBasePath
	}

	// If the action declares an explicit RESTPath, expand `{argName}` placeholders
	// against the args map. A path with no placeholders is treated as a literal
	// suffix (preserves the legacy `RESTPath: "all"` / `"search"` usage).
	if action.RESTPath != "" {
		expanded, consumed := expandPathTemplate(action.RESTPath, args)
		return basePath + "/" + expanded, consumed
	}

	// Resolve the positional identifier to use in the URL path. Most legacy
	// domains pass an integer `id`; GUID-first domains (bugsandfeatures, etc.)
	// declare their required arg as `externalGuid` per the GUID-first rule.
	// Accept both so every domain routes correctly without needing RESTPath
	// overrides or API-key handlers that special-case each verb.
	idValue, hasID := args["id"]
	idArgName := "id"
	if !hasID {
		idValue, hasID = args["externalGuid"]
		idArgName = "externalGuid"
	}

	switch action.Name {
	case "get", "update", "delete":
		if hasID {
			return fmt.Sprintf("%s/%s", basePath, url.PathEscape(fmt.Sprint(idValue))), []string{idArgName}
		}
	case "update-status":
		// PATCH /api/<domain>/{id}/status is the convention established by
		// BugsAndFeaturesController.UpdateStatus — status-only transitions
		// get their own sub-route so they can't be conflated with a full
		// update (PUT /<id>). Domains that reuse this verb must match.
		if hasID {
			return fmt.Sprintf("%s/%s/status", basePath, url.PathEscape(fmt.Sprint(idValue))), []string{idArgName}
		}
	case "search":
		return basePath + "/search", nil
	case "list":
		return basePath, nil
	default:
		// Generic `update-<sub>` sub-route: e.g. `update-notes` →
		// PATCH `{basePath}/{id}/notes`. Mirrors the `update-status` pattern
		// so new sub-route PATCH endpoints route correctly without per-verb
		// case statements here.
		if hasID && strings.HasPrefix(action.Name, "update-") {
			suffix := strings.TrimPrefix(action.Name, "update-")
			if suffix != "" {
				return fmt.Sprintf("%s/%s/%s", basePath, url.PathEscape(fmt.Sprint(idValue)), suffix), []string{idArgName}
			}
		}
	}

	return basePath, nil
}

// expandPathTemplate replaces every `{argName}` token in tmpl with the matching
// value from args. Returns the expanded path and the list of arg names that
// were consumed. Unknown placeholders are left intact so callers can spot a
// malformed template at request time rather than via a silently-wrong URL.
func expandPathTemplate(tmpl string, args map[string]any) (string, []string) {
	var consumed []string
	out := tmpl
	for {
		start := strings.Index(out, "{")
		if start < 0 {
			break
		}
		end := strings.Index(out[start:], "}")
		if end < 0 {
			break
		}
		end += start
		name := out[start+1 : end]
		value, ok := args[name]
		if !ok {
			// Stop expanding at the first unknown placeholder so the caller
			// sees the raw token and can diagnose the registry typo.
			break
		}
		out = out[:start] + url.PathEscape(fmt.Sprint(value)) + out[end+1:]
		consumed = append(consumed, name)
	}
	return out, consumed
}

func convertArg(value, argType string) any {
	switch argType {
	case "int":
		if v, err := strconv.Atoi(value); err == nil {
			return v
		}
		return value
	default:
		return value
	}
}

// toCamelCase converts kebab-case to camelCase (page-size → pageSize).
func toCamelCase(s string) string {
	parts := strings.Split(s, "-")
	for i := 1; i < len(parts); i++ {
		if len(parts[i]) > 0 {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

// Domains returns all registered domains (for documentation generation).
func (r *Registry) Domains() []*Domain {
	return r.domains
}

func prepareSensitiveFlags(cmd *cobra.Command, action Action) error {
	stdinUsed := false
	for _, flag := range action.Flags {
		if !flag.Sensitive {
			continue
		}
		if cmd.Flags().Changed(flag.Name) {
			return fmt.Errorf("--%s cannot carry secrets in argv; use --%s-file or --%s-stdin", flag.Name, flag.Name, flag.Name)
		}
		path, _ := cmd.Flags().GetString(flag.Name + "-file")
		stdin, _ := cmd.Flags().GetBool(flag.Name + "-stdin")
		if path != "" && stdin {
			return fmt.Errorf("choose one input for %s", flag.Name)
		}
		if path == "" && !stdin {
			if flag.Required {
				return fmt.Errorf("protected input for %s is required", flag.Name)
			}
			continue
		}
		var value string
		var err error
		if stdin {
			if stdinUsed {
				return fmt.Errorf("stdin may supply only one secret")
			}
			stdinUsed = true
			value, err = security.SecretStdin(cmd.InOrStdin())
		} else {
			value, err = security.SecretFile(path)
		}
		if err != nil {
			return err
		}
		if err := cmd.Flags().Set(flag.Name, value); err != nil {
			return err
		}
	}
	return nil
}

func validateRouteValues(action Action, args map[string]any) error {
	for name, value := range args {
		if name != "id" && name != "externalGuid" && !strings.Contains(action.RESTPath, "{"+name+"}") {
			continue
		}
		segment := fmt.Sprint(value)
		if segment == "." || segment == ".." || strings.ContainsAny(segment, "/\\?#%") {
			return fmt.Errorf("invalid route component %s", name)
		}
	}
	return nil
}

// Exact decimals travel as bounded JSON number lexemes, never binary floating point.
// Server domain validation remains authoritative for sign, range and quantity precision.
var exactDecimalPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func parseExactDecimal(value string) (json.Number, error) {
	if len(value) == 0 || len(value) > 60 || !exactDecimalPattern.MatchString(value) {
		return "", fmt.Errorf("must be an invariant decimal number without exponent or whitespace")
	}
	unsigned := strings.TrimPrefix(value, "-")
	parts := strings.Split(unsigned, ".")
	digits := len(parts[0])
	if len(parts) == 2 {
		if len(parts[1]) > 28 {
			return "", fmt.Errorf("decimal scale exceeds 28")
		}
		digits += len(parts[1])
	}
	if digits > 29 {
		return "", fmt.Errorf("decimal precision exceeds 29 digits")
	}
	return json.Number(value), nil
}

func exactDecimalFlags(cmd *cobra.Command, action Action) (map[string]json.Number, error) {
	values := make(map[string]json.Number)
	for _, flag := range action.Flags {
		if flag.Type != "decimal" {
			continue
		}
		if flag.HeaderName != "" || flag.JSONFile || flag.RootJSONObjectFile || flag.UploadFile || flag.LocalOnly {
			return nil, fmt.Errorf("decimal flag --%s must emit a numeric body or query value", flag.Name)
		}
		if !cmd.Flags().Changed(flag.Name) && flag.Default == nil {
			if flag.Required {
				return nil, fmt.Errorf("--%s is required", flag.Name)
			}
			continue
		}
		value, err := cmd.Flags().GetString(flag.Name)
		if err != nil {
			return nil, fmt.Errorf("invalid decimal flag --%s: %w", flag.Name, err)
		}
		if !cmd.Flags().Changed(flag.Name) {
			var ok bool
			value, ok = flag.Default.(string)
			if !ok {
				return nil, fmt.Errorf("decimal default --%s must be a string literal", flag.Name)
			}
		}
		number, err := parseExactDecimal(value)
		if err != nil {
			return nil, fmt.Errorf("invalid --%s: %w", flag.Name, err)
		}
		values[flag.Name] = number
	}
	return values, nil
}
