package cmd

import (
	"os"
	"strings"
)

// terminalIsIcelandic reads the first locale variable that is set, as the shell does.
func terminalIsIcelandic() bool {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.ToLower(strings.TrimSpace(os.Getenv(name))); value != "" {
			return value == "is" || strings.HasPrefix(value, "is_") || strings.HasPrefix(value, "is-") || strings.HasPrefix(value, "is.")
		}
	}
	return false
}
