package registry

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
)

// responseSecretPath returns the new file for a secret the API issues once. It is checked before the
// request, because a secret that cannot be saved afterwards is lost.
func responseSecretPath(cmd *cobra.Command, action Action) (string, error) {
	if action.SecretOutputFlag == "" {
		return "", nil
	}
	path, err := cmd.Flags().GetString(action.SecretOutputFlag)
	if err != nil {
		return "", err
	}
	if err := client.EnsureDownloadOutputIsFree(path); err != nil {
		return "", fmt.Errorf("--%s needs a new file in an existing directory: %w", action.SecretOutputFlag, err)
	}
	return path, nil
}

// saveResponseSecret moves the secret out of the response into an owner-only file and returns the
// rest for display. Errors never quote the response.
func saveResponseSecret(action Action, path string, raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return nil, fmt.Errorf("%s may have succeeded, but the reply was unreadable and nothing was saved", action.Name)
	}
	secret, _ := fields[action.SecretResponseField].(string)
	delete(fields, action.SecretResponseField)
	rest, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	if secret == "" {
		return nil, fmt.Errorf("the reply has no %s, so nothing was saved: %s", action.SecretResponseField, rest)
	}
	if _, err := client.WriteDownloadFile(path, strings.NewReader(secret)); err != nil {
		return nil, fmt.Errorf("the %s could not be saved and cannot be shown again; revoke this record and create a new one: %s: %w",
			action.SecretResponseField, rest, err)
	}
	fields[toCamelCase(action.SecretOutputFlag)] = path
	return json.Marshal(fields)
}
