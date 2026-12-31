package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/itagent"
	"github.com/uteamup/cli/internal/security"
)

const agentTrustPath = "/api/itmanagement/agents/trust"

type agentTrustRelease struct {
	Publisher string    `json:"publisher"`
	SHA256    string    `json:"sha256"`
	Signing   string    `json:"signing"`
	SBOM      string    `json:"sbomUrl"`
	Changes   string    `json:"changesUrl"`
	Scan      string    `json:"scanUrl"`
	SignedAt  time.Time `json:"signedAtUtc"`
}

type agentTrust struct {
	Agent    string             `json:"agentGuid"`
	Name     string             `json:"name,omitempty"`
	Platform string             `json:"platform"`
	Version  string             `json:"version,omitempty"`
	LastSeen *time.Time         `json:"lastSeenAtUtc,omitempty"`
	State    string             `json:"state"`
	Reason   string             `json:"reason"`
	Arch     string             `json:"arch,omitempty"`
	SHA256   string             `json:"sha256,omitempty"`
	Release  *agentTrustRelease `json:"release,omitempty"`
}

type agentTrustList struct {
	Items      []agentTrust `json:"items"`
	TotalCount *int         `json:"totalCount"`
}

const askSecurity = "Keep the protection on. Give your security staff the fingerprint and the scan report, and ask the vendor to review it."

// What each reason means and the next step. None of them suggests an exception for a program
// that does not match a signed release.
var agentTrustReasons = map[string][2]string{
	"matched":             {"OK: the program matches the signed release", ""},
	"setup":               {"Being set up", "Finish the enrollment and approve the server on the web."},
	"silent":              {"Stopped answering, cause not known", "Check the network and the service on the server, then its protection history. A protection may have stopped it."},
	"antivirus":           {"Stopped by virus protection", askSecurity},
	"appLocker":           {"Stopped by AppLocker or a software policy", askSecurity},
	"wdac":                {"Stopped by Windows App Control", askSecurity},
	"selinux":             {"Stopped by SELinux", askSecurity},
	"fingerprintMismatch": {"DANGER: the program is not the one UteamUP signed", "Do not allow it anywhere. Take the server to your security staff and enroll it again from a signed package."},
	"releaseUnavailable":  {"No valid signed release for this version", "Do not allow it. Install the current signed version."},
	"missingProof":        {"The program was not identified", "Install the current signed version and enroll again."},
	"identityConflict":    {"Another server used the same identity", "Remove the agent on the copy and enroll again."},
	"revoked":             {"Access was removed", "Enroll again if the server should be connected."},
	"expired":             {"The enrollment expired", "Enroll the server again with a new setup code."},
}

// newITAgentTrustCommand reads UteamUP with the user's own login. The backend decides who may
// see which servers. Unlike the rest of "it agent", it does not work on the local server.
func newITAgentTrustCommand(factory func() (*client.APIClient, error)) *cobra.Command {
	var page, size int
	cmd := &cobra.Command{
		Use:   "trust",
		Short: "Show which servers run the signed program and which were stopped",
		Long: `Show which servers run the program UteamUP signed, and which were stopped and why.

This needs a UteamUP login and permission to view IT Management. It only reads. A match compares
what the server reported with the signed release. It does not prove that the server is safe.`,
		Example: `  ut it agent trust
  ut it agent trust --page 2 -o json`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{localOnly: "false"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if page < 1 || size < 1 || size > 100 {
				return errors.New("--page starts at 1 and --page-size is 1 to 100")
			}
			api, err := factory()
			if err != nil {
				return err
			}
			data, err := api.CallREST(cmd.Context(), http.MethodGet, agentTrustPath, map[string]any{"page": page, "pageSize": size}, nil, "itmanagement.agents.trust")
			var failure *clierrors.APIError
			if errors.As(err, &failure) && failure.StatusCode == http.StatusNotFound {
				return errors.New("server agents are not switched on for this company")
			}
			if err != nil {
				return err
			}
			var list agentTrustList
			if json.Unmarshal(data, &list) != nil || list.Items == nil || list.TotalCount == nil {
				return errors.New("UteamUP did not answer in the expected form, so nothing is known about the servers")
			}
			return writeAgentOutput(cmd.OutOrStdout(), list, func(w io.Writer) { showAgentTrust(w, list, page, size) })
		},
	}
	cmd.Flags().IntVar(&page, "page", 1, "Page")
	cmd.Flags().IntVar(&size, "page-size", 50, "Servers per page (1 to 100)")
	return cmd
}

func showAgentTrust(w io.Writer, list agentTrustList, page, size int) {
	attention := 0
	for _, agent := range list.Items {
		if agent.Reason != "matched" {
			attention++
		}
	}
	fmt.Fprintf(w, "%d servers. %d on this page need a look.\n", *list.TotalCount, attention)
	for _, agent := range list.Items {
		line := func(name, value string) {
			if value != "" {
				fmt.Fprintf(w, "  %-13s%s\n", name+":", security.SafeText(value))
			}
		}
		name := agent.Name
		if name == "" {
			name = "(no name yet)"
		}
		text, known := agentTrustReasons[agent.Reason]
		if !known {
			text = [2]string{"Unknown answer: " + agent.Reason, "Update the uteamup CLI. Do not treat this server as OK."}
		}
		fmt.Fprintf(w, "\n%s\n", security.SafeText(name))
		line("Status", text[0])
		line("Next step", text[1])
		line("State", agent.State)
		line("System", strings.TrimSpace(agent.Platform+" "+agent.Arch))
		line("Version", agent.Version)
		if agent.LastSeen != nil {
			line("Last seen", agent.LastSeen.Local().Format("2006-01-02 15:04:05"))
		}
		line("Fingerprint", agent.SHA256)
		if release := agent.Release; release != nil {
			line("Signed", release.SHA256)
			// Only a matching file may be recognized by its publisher.
			if release.SHA256 == agent.SHA256 && agent.SHA256 != "" {
				line("Publisher", release.Publisher)
				line("Scan report", release.Scan)
			}
		}
		line("Agent GUID", agent.Agent)
	}
	if page*size < *list.TotalCount {
		fmt.Fprintf(w, "\nMore: --page %d\n", page+1)
	}
}

func newITAgentVerifyCommand() *cobra.Command {
	var program, manifest, signature string
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Check on this server that the program is the one UteamUP signed",
		Long: `Check a program file on this server against the signed release description and the signature
the operating system knows. It changes nothing, sends nothing and needs no UteamUP login.

The command only succeeds when everything matches. If a protection stops a program that matches,
ask your security staff to review the publisher. Never turn the protection off, never exclude a
whole folder, and never allow a program that does not match.`,
		Example: `  sudo uteamup it agent verify --release ./agent-release.json
  # Before installing
  uteamup it agent verify --program ./uteamup --release ./agent-release.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if signature == "" {
				signature = manifest + ".sig"
			}
			check, err := itagent.VerifyProgram(cmd.Context(), program, manifest, signature)
			if err != nil {
				return err
			}
			if err = writeAgentOutput(cmd.OutOrStdout(), check, func(w io.Writer) { showVerify(w, check) }); err != nil {
				return err
			}
			if check.Result != itagent.TrustMatched {
				return errors.New("this program is not verified")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&program, "program", "", "Program file to check (default: the installed agent)")
	cmd.Flags().StringVar(&manifest, "release", "", "The signed release description (JSON)")
	cmd.Flags().StringVar(&signature, "signature", "", "The signature file (default: the release file name with .sig)")
	return cmd
}

func showVerify(w io.Writer, c *itagent.TrustCheck) {
	text := map[string][2]string{
		itagent.TrustMatched:   {"OK: this is the program UteamUP signed", "If a protection stops it, ask your security staff to review the publisher below. Never exclude a whole folder."},
		itagent.TrustMismatch:  {"DANGER: this is not the program UteamUP signed", "Do not run or allow it. Contact your security staff."},
		itagent.TrustRevoked:   {"DANGER: this program or its certificate was withdrawn", "Do not run or allow it. Install the current signed version."},
		itagent.TrustSignature: {"DANGER: the system signature is missing or not valid", "Do not run or allow it. Contact your security staff."},
		itagent.TrustBlocked:   {"A protection on this server stopped the program", askSecurity},
		itagent.TrustUnknown:   {"Not verified", "Use --release with the signed release description, and connect to the internet if the signature is not confirmed."},
	}[c.Result]
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(w, "%-14s%s\n", name+":", security.SafeText(value))
		}
	}
	line("Result", text[0])
	line("Next step", text[1])
	line("Program", c.Program)
	line("System", c.Platform+" "+c.Arch)
	line("Fingerprint", c.SHA256)
	line("Stopped by", c.Block)
	line("Signature", c.Signature)
	line("Release", c.Version)
	line("Publisher", c.Publisher)
	if c.SignedAt != nil {
		line("Signed at", c.SignedAt.Local().Format("2006-01-02 15:04:05"))
	}
	line("Contents", c.SBOM)
	line("Changes", c.Changes)
	line("Scan report", c.Scan)
}
