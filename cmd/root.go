package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/autobug"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
	"github.com/uteamup/cli/internal/security"
)

var (
	buildVersion = "dev"
	buildCommit  = "none"
	buildDate    = "unknown"

	outputFormat string
	profileName  string
	verbose      bool
	insecure     bool
)

// SetBuildInfo sets the build metadata from main.go ldflags.
func SetBuildInfo(version, commit, date string) {
	buildVersion = version
	buildCommit = commit
	buildDate = date
	configureAutoBug()
}

// commandsExemptFromAuth lists commands that don't require authentication.
var commandsExemptFromAuth = map[string]bool{
	"login":      true,
	"logout":     true,
	"version":    true,
	"auth":       true,
	"completion": true,
	"config":     true,
	"help":       true,
	"health":     true,
}

var rootCmd = &cobra.Command{
	Use:   "uteamup",
	Short: "UteamUP CLI — command-line interface for the UteamUP platform",
	Long: `UteamUP CLI provides direct terminal access to the UteamUP platform.

Manage assets, work orders, users, and more from any terminal.
Authenticate with email/password or API key, then run commands.

Aliases: uteamup, ut

Examples:
  uteamup login                           # Interactive login
  ut login --api-key-auth                 # Protected API key auth
  ut asset list                           # List assets
  ut workorder get 123 -o json            # Get work order as JSON`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		configureAutoBug()

		// Skip auth check for exempt commands
		if commandsExemptFromAuth[cmd.Name()] {
			return nil
		}
		// Check parent command too (e.g., "config init")
		if cmd.Parent() != nil && commandsExemptFromAuth[cmd.Parent().Name()] {
			return nil
		}

		token, err := auth.LoadToken()
		if err != nil {
			return fmt.Errorf("checking auth status: %w", err)
		}
		if token != nil && !token.IsValid() {
			token = renewSession(token)
		}
		if token == nil || !token.IsValid() {
			fmt.Fprintln(os.Stderr, "Not authenticated. Run \"uteamup login\" or \"ut login\" first.")
			os.Exit(1)
		}
		if err := ensureDedicatedRouteResolved(cmd.Context(), token); err != nil {
			return err
		}
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&outputFormat, "output", "o", "table", "Output format: table, json, yaml (ask also supports csv)")
	rootCmd.PersistentFlags().StringVarP(&profileName, "profile", "P", "", "Config profile to use (overrides activeProfile)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose/debug logging")
	rootCmd.PersistentFlags().BoolVar(&insecure, "insecure", false, "Skip TLS certificate verification (for dev)")

	// Register subcommands
	rootCmd.AddCommand(loginCmd)
	rootCmd.AddCommand(logoutCmd)
	rootCmd.AddCommand(versionCmd)
	rootCmd.AddCommand(authCmd)
	rootCmd.AddCommand(configCmd)
	rootCmd.AddCommand(completionCmd)
	rootCmd.AddCommand(imageCmd)
	rootCmd.AddCommand(videoCmd)
	rootCmd.AddCommand(tenantCmd)

	// Register domain commands
	registerDomainCommands()
}

func registerDomainCommands() {
	logger := logging.New(logging.LevelInfo)
	exportCfg := &registry.ExportConfig{}

	clientFactory := func() (*client.APIClient, error) {
		return newDomainAPIClient(logger, exportCfg)
	}
	rootCmd.AddCommand(newCheckCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newAskCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newInboxCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newSensorExportCmd(clientFactory))
	rootCmd.AddCommand(newExportCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newImportCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newCheckinCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newMeCommand(clientFactory, &outputFormat))
	rootCmd.AddCommand(newInterviewCommand(clientFactory, &outputFormat))
	for _, cmd := range registry.DefaultRegistry.BuildCommands(clientFactory, logger, &outputFormat, exportCfg) {
		if cmd.Name() == "asset" {
			cmd.AddCommand(newAssetAskCmd(clientFactory, &outputFormat))
		}
		if cmd.Name() == "journal" {
			cmd.AddCommand(newJournalAddImagesCmd(clientFactory))
		}
		if cmd.Name() == "itmanagement" { // also reachable as "it"
			cmd.AddCommand(newITFlowCommand(clientFactory, &outputFormat), newITRepairCommand(clientFactory),
				newITPlaybookCommand(clientFactory))
		}
		if cmd.Name() == "knowledgeai" {
			// Its released alias is "upmate", so the workday lives beside those actions.
			cmd.AddCommand(newWorkdayCommands(clientFactory, &outputFormat)...)
		}
		if cmd.Name() == "knowledge" {
			cmd.AddCommand(newKnowledgeBuildCmd(clientFactory, &outputFormat, requireKnowledgeReviewer))
			cmd.AddCommand(newKnowledgeProposalCmd(clientFactory, &outputFormat, requireKnowledgeReviewer))
		}
		if cmd.Name() == "checklist" {
			cmd.AddCommand(newChecklistFromVideoCmd(clientFactory, &outputFormat), newChecklistVideoDraftCmd(clientFactory, &outputFormat))
		}
		if cmd.Name() == "stock" {
			cmd.AddCommand(newStockDeskCmd(clientFactory, &outputFormat, personAtTerminal))
			cmd.AddCommand(newStockSleepingCmds(clientFactory, &outputFormat, personAtTerminal)...)
		}
		if source, ok := complianceDueSources[cmd.Name()]; ok {
			cmd.AddCommand(newComplianceDueCmd(source, clientFactory, &outputFormat))
		}
		if cmd.Name() == "invoice" {
			cmd.AddCommand(newInvoiceCheckCmd(clientFactory, &outputFormat))
		}
		if cmd.Name() == "workorder" {
			cmd.AddCommand(newWorkorderSheetCmd(clientFactory, &outputFormat))
		}
		if cmd.Name() == "project" {
			cmd.AddCommand(newProjectHandoverCommand(clientFactory, &outputFormat, stdinIsTerminal))
			for _, action := range cmd.Commands() {
				// The first name keeps working and shows the same view.
				if action.Name() == "handover-check" {
					action.Args = cobra.ExactArgs(1)
					action.RunE = handoverCheckRun(clientFactory, &outputFormat)
				}
			}
		}
		if cmd.Name() == "document" {
			addDocumentPlaceFolder(cmd, clientFactory, &outputFormat)
		}
		if cmd.Name() == "tenant" {
			for _, action := range cmd.Commands() {
				// Keep the existing membership list and interactive setup test.
				if action.Name() != "list" && action.Name() != "test-saml" {
					tenantCmd.AddCommand(action)
				}
			}
			continue
		}
		rootCmd.AddCommand(cmd)
	}
}

func selectedProfileConfig(cfg *config.Config, requested string) (*config.Profile, string, error) {
	name := requested
	if name == "" {
		name = cfg.ActiveProfile
	}

	profile, ok := cfg.Profiles[name]
	if !ok {
		return nil, "", fmt.Errorf("config profile %q not found", name)
	}

	// Environment values override whichever profile was selected, including a
	// non-active profile chosen with --profile.
	if value := os.Getenv("UTEAMUP_API_BASE_URL"); value != "" {
		profile.BaseURL = value
	}
	if value := os.Getenv("UTEAMUP_LOG_LEVEL"); value != "" {
		profile.LogLevel = value
	}
	if value := os.Getenv("UTEAMUP_TENANT_GUID"); value != "" {
		profile.TenantGUID = value
	}

	return &profile, name, nil
}

// ensureDedicatedRouteResolved populates dedicated API routing on legacy or
// not-yet-resolved sessions by querying the authoritative shared API directory.
func ensureDedicatedRouteResolved(ctx context.Context, token *auth.TokenData) error {
	if token == nil || token.DedicatedResolved || (!auth.IsAPIKeyPrincipal(token) && strings.TrimSpace(token.TenantGUID) == "") {
		return nil
	}
	baseURL := "https://api.uteamup.com"
	selectedProfile := ""
	if cfg, err := config.Load(); err == nil {
		profile, name, profErr := selectedProfileConfig(cfg, profileName)
		if profErr != nil {
			return profErr
		}
		selectedProfile = name
		if profile.BaseURL != "" {
			baseURL = profile.BaseURL
		}
	} else if profileName != "" {
		return fmt.Errorf("loading config profile %q: %w", profileName, err)
	} else if envBaseURL := os.Getenv("UTEAMUP_API_BASE_URL"); envBaseURL != "" {
		baseURL = envBaseURL
	}
	if err := token.ValidateBinding(baseURL, selectedProfile); err != nil {
		// Do not send a token bound to another profile or origin; let command fail closed.
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	route, err := auth.ResolveTenantDedicatedRoute(ctx, token, baseURL, token.TenantGUID, insecure)
	if err != nil {
		var urlErr *auth.DedicatedAPIURLError
		if errors.As(err, &urlErr) && route != nil {
			if token.TenantGUID == "" && route.TenantGUID != "" {
				token.TenantGUID = route.TenantGUID
			}
			_ = token.ApplyDedicatedRoute(route.TenantGUID, route.Enabled, "")
			_ = auth.SaveToken(token)
		}
		return err
	}
	if token.TenantGUID == "" && route.TenantGUID != "" {
		token.TenantGUID = route.TenantGUID
	}
	if applyErr := token.ApplyDedicatedRoute(route.TenantGUID, route.Enabled, route.BaseURL); applyErr != nil {
		_ = auth.SaveToken(token)
		return applyErr
	}
	if saveErr := auth.SaveToken(token); saveErr != nil {
		fmt.Fprintf(os.Stderr, "warning: dedicated API route was resolved but could not be saved: %v\n", saveErr)
	}
	return nil
}

func newDomainAPIClient(logger *logging.Logger, exportCfg *registry.ExportConfig) (*client.APIClient, error) {
	cfg, err := config.Load()
	if err != nil {
		if profileName != "" {
			return nil, fmt.Errorf("loading config profile %q: %w", profileName, err)
		}

		baseURL := os.Getenv("UTEAMUP_API_BASE_URL")
		if baseURL == "" {
			baseURL = "https://api.uteamup.com"
		}
		level := logging.LevelInfo
		if verbose {
			level = logging.LevelDebug
		}
		logger.SetLevel(level)
		exportCfg.Enabled = false
		exportCfg.Dir = ""
		return client.NewAPIClient(
			baseURL,
			30*time.Second,
			insecure,
			client.DefaultRetryOptions(),
			logger,
		).WithTenant(os.Getenv("UTEAMUP_TENANT_GUID")).WithStepUpPrompt(terminalStepUpPrompt()), nil
	}

	profile, selectedName, err := selectedProfileConfig(cfg, profileName)
	if err != nil {
		return nil, err
	}

	level := logging.ParseLevel(profile.LogLevel)
	if verbose {
		level = logging.LevelDebug
	}
	logger.SetLevel(level)
	exportCfg.Enabled = profile.ExportJSON
	exportCfg.Dir = profile.ExportDir

	timeout := time.Duration(profile.RequestTimeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	retryOpts := client.RetryOptions{
		MaxRetries: profile.MaxRetries,
		BaseDelay:  time.Second,
		MaxDelay:   10 * time.Second,
	}
	return client.NewAPIClient(profile.BaseURL, timeout, insecure, retryOpts, logger).
		WithProfile(selectedName).
		WithTrustedBlobOrigins(profile.TrustedBlobOrigins).
		WithTenant(profile.TenantGUID).
		WithStepUpPrompt(terminalStepUpPrompt()), nil
}

func configureAutoBug() {
	baseURL := "https://api.uteamup.com"
	selectedProfile := ""
	tenantHint := strings.TrimSpace(os.Getenv("UTEAMUP_TENANT_GUID"))
	hasConfigProfile := false

	if cfg, err := config.Load(); err == nil {
		if profile, name, profErr := selectedProfileConfig(cfg, profileName); profErr == nil {
			hasConfigProfile = true
			selectedProfile = name
			if strings.TrimSpace(profile.BaseURL) != "" {
				baseURL = profile.BaseURL
			}
			if strings.TrimSpace(profile.TenantGUID) != "" {
				tenantHint = strings.TrimSpace(profile.TenantGUID)
			}
		}
	}
	if !hasConfigProfile {
		if envBaseURL := strings.TrimSpace(os.Getenv("UTEAMUP_API_BASE_URL")); envBaseURL != "" {
			baseURL = envBaseURL
		}
	}

	targetBaseURL := baseURL
	targetProfile := selectedProfile
	useProfileBinding := hasConfigProfile
	configuredTenant := tenantHint
	insecureFlag := insecure

	loadBoundToken := func() *auth.TokenData {
		var (
			token *auth.TokenData
			err   error
		)
		if useProfileBinding {
			token, err = auth.LoadTokenForOrigin(targetBaseURL, targetProfile)
		} else {
			token, err = auth.LoadToken()
			if err == nil && token != nil {
				origin, origErr := security.Origin(targetBaseURL)
				if origErr != nil || token.APIOrigin != origin {
					return nil
				}
			}
		}
		if err != nil || token == nil {
			return nil
		}
		return token
	}

	autobug.Configure(autobug.Options{
		BaseURL:  targetBaseURL,
		Version:  buildVersion,
		Insecure: insecureFlag,
		TokenProvider: func() string {
			token := loadBoundToken()
			if token == nil || !token.IsValid() {
				return ""
			}
			// Never replay an MCP-only token into REST /api/bugsandfeatures.
			if auth.IsMCPOnlyToken(token.AccessToken) {
				return ""
			}
			return token.AccessToken
		},
		TenantGUIDProvider: func() string {
			if configuredTenant != "" {
				return configuredTenant
			}
			token := loadBoundToken()
			if token == nil {
				return ""
			}
			return strings.TrimSpace(token.TenantGUID)
		},
	})
}

// renewSession trades an expired login session's refresh token for a new access token and
// saves it. It returns the session to use: the renewed one, one another CLI process renewed
// in the meantime (refresh tokens rotate, so only one renewal wins), or the expired one when
// renewal is impossible, in which case the caller asks the user to sign in.
func renewSession(token *auth.TokenData) *auth.TokenData {
	if !token.IsUserSession() || token.RefreshToken == "" || token.APIOrigin == "" {
		return token
	}
	authClient := auth.NewClient(token.APIOrigin, insecure, logging.New(logging.LevelInfo))
	if err := authClient.RefreshSession(token); err != nil {
		if latest, loadErr := auth.LoadToken(); loadErr == nil && latest != nil && latest.IsValid() {
			return latest
		}
		return token
	}
	if err := auth.SaveToken(token); err != nil {
		fmt.Fprintf(os.Stderr, "warning: the session was renewed but could not be saved: %v\n", err)
	}
	return token
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}
