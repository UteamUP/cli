package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/config"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage CLI configuration",
}

var configInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new config file interactively",
	Long: `Create ~/.uteamup/config.json with your connection settings.

You will be prompted for:
  - Profile name (default: production)
  - API base URL (default: https://api.uteamup.com)
  - API key and secret (optional, can be set later)`,
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := config.Path()
		if err != nil {
			return err
		}

		// Check if config already exists
		if _, err := os.Stat(path); err == nil {
			fmt.Printf("Config file already exists at %s\n", path)
			fmt.Print("Overwrite? (y/N): ")
			reader := bufio.NewReader(os.Stdin)
			answer, _ := reader.ReadString('\n')
			if strings.TrimSpace(strings.ToLower(answer)) != "y" {
				fmt.Println("Aborted.")
				return nil
			}
		}

		reader := bufio.NewReader(os.Stdin)
		cfg := config.DefaultConfig()

		fmt.Print("Profile name [production]: ")
		name, _ := reader.ReadString('\n')
		name = strings.TrimSpace(name)
		if name == "" {
			name = "production"
		}

		fmt.Print("API base URL [https://api.uteamup.com]: ")
		baseURL, _ := reader.ReadString('\n')
		baseURL = strings.TrimSpace(baseURL)
		if baseURL == "" {
			baseURL = "https://api.uteamup.com"
		}

		apiKey, readErr := auth.PromptSecret(reader, "API key (32 chars, press Enter to skip): ")
		if readErr != nil {
			return readErr
		}
		apiKey = strings.TrimSpace(apiKey)

		secret, readErr := auth.PromptSecret(reader, "API secret (64+ chars, press Enter to skip): ")
		if readErr != nil {
			return readErr
		}
		secret = strings.TrimSpace(secret)

		// Export JSON defaults: enabled for development profiles, disabled for production
		isDev := strings.Contains(strings.ToLower(name), "dev") ||
			strings.Contains(baseURL, "localhost")
		exportDefault := "N"
		if isDev {
			exportDefault = "Y"
		}
		fmt.Printf("Export JSON responses to file? [%s] (y/n): ", exportDefault)
		exportAnswer, _ := reader.ReadString('\n')
		exportAnswer = strings.TrimSpace(strings.ToLower(exportAnswer))
		exportJSON := isDev // default based on profile type
		switch exportAnswer {
		case "y", "yes":
			exportJSON = true
		case "n", "no":
			exportJSON = false
		}

		exportDir := ""
		if exportJSON {
			fmt.Print("Export directory [~/.uteamup/exports]: ")
			exportDir, _ = reader.ReadString('\n')
			exportDir = strings.TrimSpace(exportDir)
		}

		profile := config.Profile{
			Name:           name,
			APIKey:         apiKey,
			Secret:         secret,
			BaseURL:        baseURL,
			LogLevel:       "INFO",
			RequestTimeout: 30000,
			MaxRetries:     3,
			ExportJSON:     exportJSON,
			ExportDir:      exportDir,
		}

		profileKey := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
		cfg.ActiveProfile = profileKey
		cfg.Profiles = map[string]config.Profile{profileKey: profile}

		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}

		fmt.Printf("\nConfig saved to %s\n", path)
		fmt.Printf("Active profile: %s\n", profileKey)
		return nil
	},
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Display current configuration (secrets redacted)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		fmt.Println(cfg.RedactedSummary())
		fmt.Printf("\nProfiles: %s\n", strings.Join(cfg.ListProfiles(), ", "))
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a configuration value",
	Long: `Set a value in the active profile's configuration.

Valid keys: baseUrl, trustedBlobOrigins, logLevel, requestTimeout, maxRetries, exportJson, exportDir

Examples:
  uteamup config set baseUrl https://localhost:5002
  ut config set trustedBlobOrigins https://blob.internal.example:8443
  ut config set logLevel DEBUG
  ut config set exportJson true
  ut config set exportDir ~/my-exports`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}

		profile, err := cfg.ActiveProfileConfig()
		if err != nil {
			return err
		}

		key, value := args[0], args[1]
		switch key {
		case "baseUrl", "baseurl":
			profile.BaseURL = value
		case "apiKey", "apikey":
			return fmt.Errorf("API credentials cannot be supplied in argv; use config init")
		case "secret":
			return fmt.Errorf("API credentials cannot be supplied in argv; use config init")
		case "logLevel", "loglevel":
			profile.LogLevel = strings.ToUpper(value)
		case "requestTimeout":
			if _, err := fmt.Sscanf(value, "%d", &profile.RequestTimeout); err != nil {
				return fmt.Errorf("requestTimeout must be an integer: %w", err)
			}
		case "maxRetries":
			if _, err := fmt.Sscanf(value, "%d", &profile.MaxRetries); err != nil {
				return fmt.Errorf("maxRetries must be an integer: %w", err)
			}
		case "name":
			profile.Name = value
		case "exportJson", "exportjson":
			profile.ExportJSON = strings.ToLower(value) == "true" || value == "1" || strings.ToLower(value) == "yes"
		case "exportDir", "exportdir":
			profile.ExportDir = value
		case "trustedBlobOrigins", "trustedbloborigins":
			var values []string
			if strings.TrimSpace(value) != "" {
				values = strings.Split(value, ",")
			}
			profile.TrustedBlobOrigins, err = config.NormalizeTrustedBlobOrigins(values)
			if err != nil {
				return fmt.Errorf("invalid trustedBlobOrigins: %w", err)
			}
		default:
			return fmt.Errorf("unknown config key %q — valid keys: baseUrl, trustedBlobOrigins, logLevel, requestTimeout, maxRetries, exportJson, exportDir", key)
		}

		cfg.Profiles[cfg.ActiveProfile] = *profile
		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}
		if key == "baseUrl" || key == "baseurl" {
			_ = auth.ClearCachedDedicatedRouteIfMismatched(profile.BaseURL, cfg.ActiveProfile)
		}

		displayValue := value
		if key == "trustedBlobOrigins" || key == "trustedbloborigins" {
			displayValue = strings.Join(profile.TrustedBlobOrigins, ",")
		}
		fmt.Printf("Set %s = %s (profile: %s)\n", key, safeConfigDisplayValue(key, displayValue), cfg.ActiveProfile)
		return nil
	},
}

func safeConfigDisplayValue(key string, value string) string {
	switch strings.ToLower(key) {
	case "apikey", "secret":
		return "***"
	default:
		return value
	}
}

var configProfileCmd = &cobra.Command{
	Use:   "profile <name>",
	Short: "Switch the active profile",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}

		if err := cfg.SetActiveProfile(args[0]); err != nil {
			return err
		}

		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}
		if nextProfile, ok := cfg.Profiles[args[0]]; ok {
			_ = auth.ClearCachedDedicatedRouteIfMismatched(nextProfile.BaseURL, args[0])
		}

		fmt.Printf("Switched to profile: %s\n", args[0])
		return nil
	},
}

func init() {
	configCmd.AddCommand(configInitCmd)
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configProfileCmd)
}
