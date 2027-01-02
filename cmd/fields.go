package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/customfields"
	"github.com/uteamup/cli/internal/output"
)

const fieldTargetHelp = "Record types: WorkOrder, Asset, Part, Tool, Request, Inspection."

const fieldAccessHelp = "Internal feature. It must be on for the active company, and you need Global Admin and permission for the records."

// fieldPrinter checks the format before any request, then prints rows or the full data.
type fieldPrinter struct{ style string }

func newFieldPrinter(format string) (fieldPrinter, error) {
	switch style := strings.ToLower(format); style {
	case "table", "json", "yaml", "yml":
		return fieldPrinter{style}, nil
	}
	return fieldPrinter{}, errors.New("choose table, json or yaml")
}

func (p fieldPrinter) print(cmd *cobra.Command, data any, headers []string, rows [][]string) error {
	if p.style != "table" {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		return output.Print(output.ParseFormat(p.style), raw)
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "(no items)")
		return err
	}
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = plainTableText(cell)
		}
		fmt.Fprintln(w, strings.Join(safe, "\t"))
	}
	return w.Flush()
}

func optionalText(value *string) string {
	if value == nil {
		return "-"
	}
	return *value
}

func printFields(cmd *cobra.Command, p fieldPrinter, data any, fields []customfields.Definition) error {
	rows := make([][]string, len(fields))
	for i, f := range fields {
		state := "active"
		if f.IsArchived {
			state = "archived"
		} else if f.IsHidden {
			state = "hidden"
		}
		rows[i] = []string{f.Name, f.Key, f.FieldType, strconv.FormatBool(f.IsRequired), optionalText(f.DefaultValue), state, f.GUID}
	}
	return p.print(cmd, data, []string{"NAME", "KEY", "TYPE", "REQUIRED", "DEFAULT", "STATE", "GUID"}, rows)
}

func printFieldValues(cmd *cobra.Command, p fieldPrinter, values []customfields.Value, withRecord bool) error {
	headers := []string{"FIELD", "KEY", "TYPE", "VALUE"}
	if withRecord {
		headers = append([]string{"RECORD"}, headers...)
	}
	rows := make([][]string, len(values))
	for i, v := range values {
		row := []string{v.FieldName, v.FieldKey, v.FieldType, optionalText(v.Value)}
		if withRecord {
			row = append([]string{v.TargetEntityGUID}, row...)
		}
		rows[i] = row
	}
	return p.print(cmd, values, headers, rows)
}

func newFieldCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use: "field", Aliases: []string{"fields"}, Short: "Manage custom fields and their values on records",
		Long: "Manage the fields your company adds to its records, and read, write and search their values.\n\n" +
			fieldTargetHelp + "\nAddress a field by its name, key or GUID. If a name matches more than one field, use the GUID.\n\n" + fieldAccessHelp,
		Example: "  ut field list WorkOrder\n  ut field create WorkOrder \"Oil level\" --type float\n  ut field write WorkOrder <guid> --field \"Oil level=3.5\"\n  ut field search Asset --field Supplier --search marel",
	}
	root.AddCommand(newFieldListCommand(factory, format), newFieldCreateCommand(factory, format), newFieldReadCommand(factory, format),
		newFieldWriteCommand(factory, format), newFieldSearchCommand(factory, format), newFieldArchiveCommand(factory, format))
	return root
}

func newFieldListCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var hidden, archived bool
	cmd := &cobra.Command{
		Use: "list <record-type>", Short: "List the custom fields of a record type", Args: cobra.ExactArgs(1),
		Long: "List the custom fields of a record type. Hidden and archived fields are left out unless you ask for them, and their default values are never shown.\n\n" + fieldTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := customfields.Target(args[0])
			if err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			var fields []customfields.Definition
			if hidden || archived {
				all, listErr := service.AdminDefinitions(cmd.Context(), target, archived)
				fields, err = []customfields.Definition{}, listErr
				for _, field := range all {
					if hidden || !field.IsHidden {
						fields = append(fields, field)
					}
				}
			} else {
				fields, err = service.Definitions(cmd.Context(), target)
			}
			if err != nil {
				return err
			}
			return printFields(cmd, p, fields, fields)
		},
	}
	cmd.Flags().BoolVar(&hidden, "include-hidden", false, "Also list hidden fields, for managing them")
	cmd.Flags().BoolVar(&archived, "include-archived", false, "Also list archived fields, for managing them")
	return cmd
}

func newFieldCreateCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var field customfields.NewDefinition
	var initial string
	cmd := &cobra.Command{
		Use: "create <record-type> <name>", Short: "Create a custom field", Args: cobra.ExactArgs(2),
		Long: "Create a custom field. The record type, key and type cannot be changed later. To change the type, archive the field and create a new one.\n\n" + fieldTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			var err error
			if field.TargetEntity, err = customfields.Target(args[0]); err != nil {
				return err
			}
			if field.FieldType, err = customfields.FieldType(field.FieldType); err != nil {
				return err
			}
			field.Name = args[1]
			if cmd.Flags().Changed("default") {
				field.DefaultValue = &initial
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			created, err := service.Create(cmd.Context(), field)
			if err != nil {
				return err
			}
			return printFields(cmd, p, created, []customfields.Definition{created})
		},
	}
	cmd.Flags().StringVar(&field.FieldType, "type", "string", "Field type: string, integer, float or dateTime")
	cmd.Flags().StringVar(&field.Key, "key", "", "Stable key; made from the name when left out")
	cmd.Flags().BoolVar(&field.IsRequired, "required", false, "Require a value whenever custom fields are saved on a record")
	cmd.Flags().BoolVar(&field.IsHidden, "hidden", false, "Hide the field and its values from reading, search and export")
	cmd.Flags().IntVar(&field.SortOrder, "sort-order", 0, "Position in lists, lowest first")
	cmd.Flags().StringVar(&initial, "default", "", "Suggested value shown in forms; the CLI never fills it in for you")
	return cmd
}

func newFieldReadCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	return &cobra.Command{
		Use: "read <record-type> <record-guid>", Aliases: []string{"get"}, Short: "Read the custom field values of one record", Args: cobra.ExactArgs(2),
		Long: "Read the saved values of one record. Hidden and archived fields are left out.\n\n" + fieldTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, record, err := fieldRecord(args, customfields.Target)
			if err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			values, err := service.Read(cmd.Context(), target, record)
			if err != nil {
				return err
			}
			return printFieldValues(cmd, p, values, false)
		},
	}
}

func newFieldWriteCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	cmd := &cobra.Command{
		Use: "write <record-type> <record-guid>", Aliases: []string{"set"}, Short: "Set or clear custom field values on one record", Args: cobra.ExactArgs(2),
		Long: "Set or clear custom field values on one record. Only the fields you name change. Every required field needs a saved or a new value.\n\n" +
			"Write numbers with a decimal point and dates as 2027-01-31 or 2027-01-31T08:00:00Z.\n\n" + fieldTargetHelp,
		Example: "  ut field write WorkOrder <guid> --field \"Oil level=3.5\" --field \"Checked at=2027-01-31\" --clear-field Remarks",
		RunE: func(cmd *cobra.Command, args []string) error {
			target, record, err := fieldRecord(args, customfields.Target)
			if err != nil {
				return err
			}
			assignments, err := requiredAssignments(cmd)
			if err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			answers, err := service.Answers(cmd.Context(), target, assignments)
			if err != nil {
				return err
			}
			values, err := service.Write(cmd.Context(), target, record, answers)
			if err != nil {
				return err
			}
			return printFieldValues(cmd, p, values, false)
		},
	}
	customfields.AddFlags(cmd)
	return cmd
}

func newFieldSearchCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var query customfields.Query
	cmd := &cobra.Command{
		Use: "search <record-type>", Short: "Find records by their custom field values", Args: cobra.ExactArgs(1),
		Long: "Find records by their custom field values. Hidden and archived fields are never searched or shown.\n\n" + fieldTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := customfields.Target(args[0])
			if err != nil {
				return err
			}
			if err := query.Validate(); err != nil {
				return err
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			values, err := service.Search(cmd.Context(), target, query)
			if err != nil {
				return err
			}
			return printFieldValues(cmd, p, values, true)
		},
	}
	cmd.Flags().StringVar(&query.Field, "field", "", "Only this field (name, key or GUID)")
	cmd.Flags().StringVar(&query.Text, "search", "", "Text in the field name, key or value")
	cmd.Flags().StringVar(&query.Exact, "exact", "", "Exact value, case sensitive")
	cmd.Flags().IntVar(&query.Offset, "offset", 0, "Values to skip")
	cmd.Flags().IntVar(&query.Limit, "limit", 100, "Values to return (1 to 200)")
	return cmd
}

func newFieldArchiveCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var confirm bool
	cmd := &cobra.Command{
		Use: "archive <record-type> <field>", Short: "Archive a custom field and keep its saved values", Args: cobra.ExactArgs(2),
		Long: "Archive a custom field. It disappears from records, forms and search. Saved values are kept but no longer shown. The CLI cannot bring an archived field back.\n\n" + fieldTargetHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := customfields.Target(args[0])
			if err != nil {
				return err
			}
			if !confirm {
				return errors.New("archiving cannot be undone in the CLI; add --confirm to continue")
			}
			p, service, err := startFields(factory, format)
			if err != nil {
				return err
			}
			archived, err := service.Archive(cmd.Context(), target, args[1])
			if err != nil {
				return err
			}
			return printFields(cmd, p, archived, []customfields.Definition{archived})
		},
	}
	cmd.Flags().BoolVar(&confirm, "confirm", false, "Confirm that the field should be archived")
	return cmd
}

func startFields(factory func() (*client.APIClient, error), format *string) (fieldPrinter, *customfields.Service, error) {
	p, err := newFieldPrinter(*format)
	if err != nil {
		return p, nil, err
	}
	api, err := factory()
	if err != nil {
		return p, nil, err
	}
	return p, customfields.New(api), nil
}

func fieldRecord(args []string, parse func(string) (string, error)) (string, string, error) {
	target, err := parse(args[0])
	if err != nil {
		return "", "", err
	}
	record, err := customfields.GUID("record GUID", args[1])
	return target, record, err
}

func requiredAssignments(cmd *cobra.Command) ([]customfields.Assignment, error) {
	assignments, err := customfields.FromFlags(cmd)
	if err == nil && len(assignments) == 0 {
		err = errors.New("supply at least one --field or --clear-field")
	}
	return assignments, err
}
