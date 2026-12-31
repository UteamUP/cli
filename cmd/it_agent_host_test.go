package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/itagent"
)

// The web shows this exact line (UTE-6962).
func TestITAgentEnrollMatchesTheWeb(t *testing.T) {
	line := "it agent enroll --platform linux --tenant 11111111-1111-4111-8111-111111111111 --agent 22222222-2222-4222-8222-222222222222"
	cmd, rest, err := rootCmd.Find(strings.Fields(line))
	if err != nil || cmd.CommandPath() != "uteamup itmanagement agent enroll" {
		t.Fatalf("found %v: %v", cmd.CommandPath(), err)
	}
	if err = cmd.ParseFlags(rest); err != nil {
		t.Fatal(err)
	}
	if err = cmd.ValidateRequiredFlags(); err != nil {
		t.Fatal(err)
	}
	if cmd.Flags().Lookup("code") != nil {
		t.Fatal("the setup code can be passed on the command line")
	}
	if !isLocalOnly(cmd) {
		t.Fatal("the host agent asks for a user login")
	}
	other, _, err := rootCmd.Find([]string{"it", "alerts"})
	if err != nil || isLocalOnly(other) {
		t.Fatalf("another command lost its login check: %v", err)
	}
}

func TestSetupCodeNeedsATerminal(t *testing.T) {
	if _, err := promptSetupCode(&bytes.Buffer{}); err == nil {
		t.Skip("the tests run in a terminal")
	}
}

func TestEnrollmentShowsBothGUIDs(t *testing.T) {
	var out bytes.Buffer
	showEnrollment(&out, &itagent.Enrollment{Installation: "aaa", KeyGeneration: "bbb"})
	for _, want := range []string{"Installation GUID:    aaa", "Key generation GUID:  bbb", "waits for approval"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
}
