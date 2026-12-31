package cmd

import (
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/plancheck"
)

const checkHelp = `Runs the shared read-only plan check on the server. It never publishes, approves
or changes a plan, and a clean answer is not an approval.

Exit codes:
  0  clean
  3  blocked, or waived by a person
  4  incomplete data
  1  any other error, such as sign-in, access, network or invalid arguments`

func newCheckCommand(factory func() (*client.APIClient, error), output *string) *cobra.Command {
	var format, locale, run, draft string
	root := &cobra.Command{
		Use:   "check",
		Short: "Check a week, work order or maintenance plan before it is used",
		Long:  checkHelp,
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.PersistentFlags().StringVar(&format, "format", "", "Output format: human or json (default human, or json with -o json)")
	root.PersistentFlags().StringVar(&locale, "locale", "", "Language of human output: en or is (default from LC_ALL, LC_MESSAGES or LANG)")

	add := func(use, short, example string, query func(string) plancheck.Query) *cobra.Command {
		sub := &cobra.Command{
			Use: use, Short: short, Long: short + ".\n\n" + checkHelp, Example: example,
			Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return runCheck(cmd, factory, query(args[0]), checkFormat(format, *output), locale)
			},
		}
		root.AddCommand(sub)
		return sub
	}
	week := add("week <YYYY-Www>", "Check an ISO week in the company time zone, or one draft or optimization run for it",
		"  ut check week 2027-W03 --format json\n  ut check week 2027-W03 --draft <draft-guid>\n  ut check week 2027-W03 --run <run-guid>",
		func(value string) plancheck.Query {
			return plancheck.Query{Week: value, RunGUID: run, DraftGUID: draft}
		})
	week.Flags().StringVar(&run, "run", "", "Check this optimization run (public GUID)")
	week.Flags().StringVar(&draft, "draft", "", "Check this schedule draft (public GUID) instead of the newest open one")
	add("workorder <guid>", "Check one work order", "  ut check workorder <guid>",
		func(value string) plancheck.Query { return plancheck.Query{WorkorderGUID: value} })
	add("plan <guid>", "Check one maintenance plan", "  ut check plan <guid>",
		func(value string) plancheck.Query { return plancheck.Query{PlanGUID: value} })
	return root
}

// checkFormat lets --format win over the global -o flag, whose default is table.
func checkFormat(format, output string) string {
	if format == "" {
		format = output
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" || format == "table" {
		return "human"
	}
	return format
}

func runCheck(cmd *cobra.Command, factory func() (*client.APIClient, error), query plancheck.Query, format, locale string) error {
	if format != "human" && format != "json" {
		return clierrors.NewValidationError("format", "use human or json")
	}
	language, err := plancheck.ResolveLocale(locale)
	if err != nil {
		return err
	}
	// An empty selector must not silently check something else.
	for name, value := range map[string]string{"run": query.RunGUID, "draft": query.DraftGUID} {
		if cmd.Flags().Changed(name) && value == "" {
			return clierrors.NewValidationError(name, "use the public GUID")
		}
	}
	if query.Week == "" && query.WorkorderGUID == "" && query.PlanGUID == "" {
		return clierrors.NewValidationError("target", "the value cannot be empty")
	}
	if err := query.Validate(); err != nil {
		return err
	}
	api, err := factory()
	if err != nil {
		return err
	}
	data, err := api.CallREST(cmd.Context(), "GET", plancheck.Path, query.Params(), nil, "check")
	if err != nil {
		return plancheck.RequestError(err)
	}
	result, err := plancheck.Decode(data)
	if err != nil {
		return err
	}
	if format == "json" {
		err = json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	} else {
		err = result.Write(cmd.OutOrStdout(), language)
	}
	if err != nil {
		return err
	}
	if code := result.ExitCode(); code != plancheck.ExitClean {
		return &clierrors.ExitCodeError{Code: code}
	}
	return nil
}
