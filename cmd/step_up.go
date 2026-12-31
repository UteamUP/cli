package cmd

import (
	"fmt"
	"os"

	"github.com/uteamup/cli/internal/client"
	"golang.org/x/term"
)

// terminalStepUpPrompt reads hidden answers from a real terminal. A pipe, script or CI run gets no
// prompt, so nothing but a person at the keyboard can confirm a protected change.
func terminalStepUpPrompt() client.StepUpPrompt {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil
	}
	return func(label string) (string, error) {
		fmt.Fprint(os.Stderr, label) // stdout may be captured as JSON
		value, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return string(value), err
	}
}
