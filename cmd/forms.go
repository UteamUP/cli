package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/customfields"
	"github.com/uteamup/cli/internal/registry"
)

const formTargetHelp = "Record types with forms: WorkOrder, Inspection."

func newFormCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use: "form", Aliases: []string{"forms"}, Short: "List, draft and submit forms made of custom fields",
		Long: "List, draft and submit forms made of custom fields.\n\nA new form is a draft. A person must review and approve it in the web app before anyone can submit it, so there is no approve command here.\n\n" +
			formTargetHelp + "\n\n" + fieldAccessHelp,
		Example: "  ut form list --target WorkOrder\n  ut form draft WorkOrder \"Pump check\" --field \"Oil level\" --field Remarks --require \"Oil level\"\n  ut form submit \"Pump check\" <workorder-guid> --field \"Oil level=3.5\"",
	}
	root.AddCommand(newFormListCommand(factory, format), newFormDraftCommand(factory, format),
		newFormSubmitCommand(factory, format), newFormSubmissionsCommand(factory, format))
	return root
}

func printForms(cmd *cobra.Command, p fieldPrinter, data any, forms []customfields.Form) error {
	rows := make([][]string, len(forms))
	for i, form := range forms {
		state := "approved"
		if form.IsDraft {
			state = "draft"
		}
		fields := make([]string, len(form.Fields))
		for j, field := range form.Fields {
			fields[j] = field.FieldName
			if fields[j] == "" {
				fields[j] = "(unavailable field)"
			}
			if field.IsRequired {
				fields[j] += "*"
			}
		}
		rows[i] = []string{form.Name, form.TargetEntity, state, strings.Join(fields, ", "), form.GUID}
	}
	return p.print(cmd, data, []string{"NAME", "RECORD TYPE", "STATE", "FIELDS (* REQUIRED)", "GUID"}, rows)
}

func printSubmissions(cmd *cobra.Command, p fieldPrinter, data any, submissions []customfields.Submission) error {
	rows := make([][]string, len(submissions))
	for i, submission := range submissions {
		values := make([]string, len(submission.Values))
		for j, value := range submission.Values {
			values[j] = value.FieldName + ": " + optionalText(value.Value)
		}
		rows[i] = []string{submission.SubmittedAt, submission.FormName, strings.Join(values, "; "), submission.SubmissionGUID}
	}
	return p.print(cmd, data, []string{"SUBMITTED", "FORM", "VALUES", "SUBMISSION"}, rows)
}

func newFormListCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var target string
	cmd := &cobra.Command{
		Use: "list", Short: "List active forms and their fields", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if target != "" {
				var err error
				if target, err = customfields.FormTarget(target); err != nil {
					return err
				}
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			forms, err := service.Forms(cmd.Context(), target)
			if err != nil {
				return err
			}
			return printForms(cmd, p, forms, forms)
		},
	}
	cmd.Flags().StringVar(&target, "target", "", "Only forms for this record type: WorkOrder or Inspection")
	return cmd
}

func newFormDraftCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var description string
	var fields, required []string
	cmd := &cobra.Command{
		Use: "draft <record-type> <name>", Aliases: []string{"create"}, Short: "Create a form as a draft for a person to approve", Args: cobra.ExactArgs(2),
		Long: "Create a form as a draft. A person must approve it in the web app before it can be submitted.\n\nFields keep the order you give them in. " + formTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := customfields.FormTarget(args[0])
			if err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			form, err := service.Draft(cmd.Context(), target, args[1], description, fields, required)
			if err != nil {
				return err
			}
			if form.IsDraft {
				fmt.Fprintln(cmd.ErrOrStderr(), "Draft saved. A person must approve it in the web app before it can be submitted.")
			}
			return printForms(cmd, p, form, []customfields.Form{form})
		},
	}
	cmd.Flags().StringVar(&description, "description", "", "What the form is for")
	cmd.Flags().StringArrayVar(&fields, "field", nil, "Field on the form, repeatable (name, key or GUID)")
	cmd.Flags().StringArrayVar(&required, "require", nil, "Make one of the --field fields required on this form, repeatable")
	_ = cmd.MarkFlagRequired("field")
	return cmd
}

func newFormSubmitCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var submission, revision, target string
	cmd := &cobra.Command{
		Use: "submit <form> <record-guid>", Short: "Submit a completed form on one record", Args: cobra.ExactArgs(2),
		Long: "Submit a completed form on one work order or inspection. Name the form by its name or GUID. The answers are also saved as the record's custom field values.\n\n" +
			"The CLI prints the submission GUID and form revision before sending. If the result is unclear, run the same command again with both values: the form is then saved only once.",
		RunE: func(cmd *cobra.Command, args []string) error {
			record, err := customfields.GUID("record GUID", args[1])
			if err != nil {
				return err
			}
			if target != "" {
				if target, err = customfields.FormTarget(target); err != nil {
					return err
				}
			}
			if submission == "" {
				submission, err = registry.NewRequestGUID()
			} else {
				submission, err = customfields.GUID("--submission-guid", submission)
			}
			if err != nil {
				return err
			}
			if revision != "" {
				if revision, err = customfields.GUID("--form-revision", revision); err != nil {
					return err
				}
			}
			assignments, err := requiredAssignments(cmd)
			if err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			form, err := service.ResolveForm(cmd.Context(), target, args[0])
			if err != nil {
				return err
			}
			if revision == "" {
				if form.IsDraft {
					return fmt.Errorf("form %q is a draft; a person must approve it in the web app first", plainTableText(form.Name))
				}
				revision = form.Revision
			}
			answers, err := service.FormAnswers(cmd.Context(), form, assignments)
			if err != nil {
				return err
			}
			retry := "--submission-guid " + submission + " --form-revision " + plainTableText(revision)
			fmt.Fprintln(cmd.ErrOrStderr(), "To retry this submission safely, add "+retry)
			result, err := service.Submit(cmd.Context(), submission, revision, record, form, answers)
			if err != nil {
				return fmt.Errorf("the submission was not confirmed; to retry add %s: %w", retry, err)
			}
			return printSubmissions(cmd, p, result, []customfields.Submission{result})
		},
	}
	customfields.AddFlags(cmd)
	cmd.Flags().StringVar(&target, "target", "", "Record type when several forms share a name: WorkOrder or Inspection")
	cmd.Flags().StringVar(&submission, "submission-guid", "", "GUID of an earlier attempt, to retry it safely")
	cmd.Flags().StringVar(&revision, "form-revision", "", "Form revision of an earlier attempt, to retry it safely")
	return cmd
}

func newFormSubmissionsCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	return &cobra.Command{
		Use: "submissions <record-type> <record-guid>", Short: "List the completed forms on one record", Args: cobra.ExactArgs(2),
		Long: "List the completed forms on one record. Answers to hidden and archived fields are left out.\n\n" + formTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, record, err := fieldRecord(args, customfields.FormTarget)
			if err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			submissions, err := service.Submissions(cmd.Context(), target, record)
			if err != nil {
				return err
			}
			return printSubmissions(cmd, p, submissions, submissions)
		},
	}
}
