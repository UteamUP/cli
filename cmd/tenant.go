package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/security"
)

var tenantCmd = &cobra.Command{
	Use:     "tenant",
	Aliases: []string{"tenants"},
	Short:   "Manage and view tenant information",
	Long: `View and manage the tenants you have access to.

Examples:
  uteamup tenant show          # List all tenants you have access to
  ut tenant show               # Same, using shortname`,
}

var tenantShowCmd = &cobra.Command{
	Use:     "show",
	Aliases: []string{"list", "ls"},
	Short:   "Show all tenants you have access to",
	Long: `Display a list of all tenants associated with your account,
including tenant name, GUID, plan, and active status.

The currently active tenant (from login) is marked with an asterisk (*).
If a tenantGuid is set in your config profile, it is marked with a caret (^).

Examples:
  uteamup tenant show
  ut tenant list
  ut tenant ls`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Load token for auth.
		token, err := auth.LoadToken()
		if err != nil || token == nil || !token.IsValid() {
			fmt.Fprintln(os.Stderr, "Not authenticated. Run \"uteamup login\" first.")
			os.Exit(1)
		}

		// Load config for base URL and tenantGuid override.
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		profile, selectedProfile, err := selectedProfileConfig(cfg, profileName)
		if err != nil {
			return fmt.Errorf("loading profile: %w", err)
		}

		if err := token.ValidateBinding(profile.BaseURL, selectedProfile); err != nil {
			return err
		}
		if token.AuthMethod == "apikey" {
			if token.TenantGUID == "" {
				return fmt.Errorf("API-key session has no cached tenant; sign in again with the updated CLI")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "API-key session is bound to tenant %s. Tenant membership lists require user sign-in.\n", token.TenantGUID)
			return nil
		}
		// Fetch all tenants.
		tenants, err := auth.FetchAllTenants(token.AccessToken, profile.BaseURL, insecure)
		if err != nil {
			return fmt.Errorf("fetching tenants: %w", err)
		}

		if len(tenants) == 0 {
			fmt.Println("No tenants found for your account.")
			return nil
		}

		// Print header.
		fmt.Printf("\nTenants for %s (%d total)\n", security.SafeText(token.Email), len(tenants))
		fmt.Println()

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "  \tNAME\tGUID\tPLAN\tSTATUS")
		fmt.Fprintln(w, "  \t----\t----\t----\t------")

		for _, t := range tenants {
			// Mark current tenant.
			marker := " "
			if t.GUID == token.TenantGUID {
				marker = "*"
			}
			if profile.TenantGUID != "" && t.GUID == profile.TenantGUID {
				marker = "^"
			}

			plan := "(no plan)"
			if t.HasPlan() {
				plan = security.SafeText(t.PlanName)
			}

			status := "inactive"
			if t.IsActive {
				status = "active"
			}

			fmt.Fprintf(w, "%s \t%s\t%s\t%s\t%s\n", marker, security.SafeText(t.Name), t.GUID, plan, status)
		}
		w.Flush()

		fmt.Println()
		fmt.Println("  * = currently logged-in tenant")
		if profile.TenantGUID != "" {
			fmt.Println("  ^ = tenant set in config profile")
		}
		fmt.Println()
		fmt.Println("To switch tenants through the authenticated membership flow:")
		fmt.Println("  ut tenant select")
		fmt.Println()

		return nil
	},
}

var tenantSelectCmd = &cobra.Command{
	Use:   "select",
	Short: "Interactively select and save a tenant to your config",
	Long: `Fetches all tenants you have access to, presents a numbered list,
and saves the selected tenant's GUID to your config profile.

This tenant will be used for all subsequent commands that require a tenant context.

Examples:
  uteamup tenant select
  ut tenant select`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Load token for auth.
		token, err := auth.LoadToken()
		if err != nil || token == nil || !token.IsValid() {
			fmt.Fprintln(os.Stderr, "Not authenticated. Run \"uteamup login\" first.")
			os.Exit(1)
		}

		// Load config.
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		profile, selectedProfile, err := selectedProfileConfig(cfg, profileName)
		if err != nil {
			return fmt.Errorf("loading profile: %w", err)
		}

		if err := token.ValidateBinding(profile.BaseURL, selectedProfile); err != nil {
			return err
		}
		if token.AuthMethod == "apikey" {
			return fmt.Errorf("API-key sessions are bound to one tenant (%s); use user sign-in to select memberships or sign in with a different API key", token.TenantGUID)
		}
		// Fetch all tenants.
		tenants, err := auth.FetchAllTenants(token.AccessToken, profile.BaseURL, insecure)
		if err != nil {
			return fmt.Errorf("fetching tenants: %w", err)
		}

		if len(tenants) == 0 {
			fmt.Println("No tenants found for your account.")
			return nil
		}

		// Display list.
		fmt.Printf("\nSelect a tenant for %s:\n\n", security.SafeText(token.Email))
		for i, t := range tenants {
			current := " "
			if t.GUID == token.TenantGUID {
				current = "*"
			}
			plan := "(no plan)"
			if t.HasPlan() {
				plan = security.SafeText(t.PlanName)
			}
			fmt.Printf("  %s %d. %s [%s]\n", current, i+1, security.SafeText(t.Name), plan)
		}

		// Prompt for selection.
		fmt.Printf("\nSelect tenant (1-%d): ", len(tenants))
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			return fmt.Errorf("no selection made")
		}
		choice, err := strconv.Atoi(strings.TrimSpace(scanner.Text()))
		if err != nil || choice < 1 || choice > len(tenants) {
			return fmt.Errorf("invalid selection: choose 1-%d", len(tenants))
		}

		selected := tenants[choice-1]

		// Clear any previous dedicated origin before applying the newly selected tenant.
		token.ClearDedicatedRoute()

		// Save tenant GUID to config profile.
		p := cfg.Profiles[selectedProfile]
		p.TenantGUID = selected.GUID
		cfg.Profiles[selectedProfile] = p

		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}

		// Update the cached token so `ut auth status` and subsequent commands reflect the active tenant.
		token.TenantID = selected.ID
		token.TenantGUID = selected.GUID
		token.TenantName = selected.Name
		routeErr := token.ApplyDedicatedRoute(selected.GUID, selected.IsDedicatedAPIEnabled, selected.DedicatedAPIURL)
		if err := auth.SaveToken(token); err != nil {
			return fmt.Errorf("updating token: %w", err)
		}

		fmt.Printf("\nActive tenant set to: %s (%s)\n", security.SafeText(selected.Name), selected.GUID)
		fmt.Printf("Saved to profile: %s\n", selectedProfile)
		if routeErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %v\n", routeErr)
		} else if token.DedicatedAPIEnabled && token.DedicatedAPIURL != "" {
			fmt.Printf("Dedicated API: %s\n", security.SafeText(token.DedicatedAPIURL))
		}

		return nil
	},
}

func init() {
	tenantCmd.AddCommand(tenantShowCmd)
	tenantCmd.AddCommand(tenantSelectCmd)
}
