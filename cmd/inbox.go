package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
)

const inboxPath = "/api/approvals/inbox"
const inboxKinds = "alert, automation, stock, purchase, timesheet, permit or upmate"

var inboxVersion = regexp.MustCompile("^[0-9a-f]{64}$")

func inboxDecidable(kind string) bool {
	switch kind {
	case "alert", "automation", "stock", "timesheet":
		return true
	}
	return false
}

func inboxKind(kind string) bool {
	return inboxDecidable(kind) || kind == "purchase" || kind == "permit" || kind == "upmate"
}

func inboxFormat(format string) (string, error) {
	switch s := strings.ToLower(format); s {
	case "table", "json", "yaml", "yml":
		return s, nil
	}
	return "", errors.New("choose table, json or yaml for personal approvals")
}

type inboxChoice struct {
	version, reason string
	confirm, stdin  bool
}

func (choice inboxChoice) payload(cmd *cobra.Command, approve bool) (map[string]any, error) {
	if !choice.confirm || !inboxVersion.MatchString(choice.version) {
		return nil, errors.New("review with ut inbox get first, then supply the exact --review-version and --confirm")
	}
	if choice.stdin == cmd.Flags().Changed("reason") {
		return nil, errors.New("use exactly one of --reason or --reason-stdin")
	}
	reason := choice.reason
	if choice.stdin {
		data, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), 2001))
		if err != nil || len(data) > 2000 {
			return nil, errors.New("could not read a short decision reason")
		}
		reason = string(data)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || !utf8.ValidString(reason) || len(utf16.Encode([]rune(reason))) > 500 ||
		strings.IndexFunc(reason, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' }) >= 0 {
		return nil, errors.New("provide a plain-text reason of 1 to 500 characters")
	}
	return map[string]any{"approve": approve, "confirm": true, "reason": reason, "reviewVersion": choice.version}, nil
}

func newInboxCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var kind string
	var page, size int
	root := &cobra.Command{
		Use: "inbox", Short: "Preview requests waiting for you in this company", Args: cobra.NoArgs,
		Long: "Preview. Sign in as yourself. Review each request with ut inbox get. Use the original workflow for permits, orders and UPMate. Approving an alert creates a work order. Rejecting an alert only dismisses your suggestion.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := inboxFormat(*format)
			if err != nil {
				return err
			}
			if kind != "" && !inboxKind(kind) || page < 1 || page > 1000 || page > 1 && kind == "" || size < 1 || size > 25 {
				return errors.New("use --page 1..1000 and --page-size 1..25, and select --kind before paging")
			}
			params := map[string]any{"page": page, "pageSize": size}
			if kind != "" {
				params["kind"] = kind
			}
			api, err := factory()
			if err != nil {
				return err
			}
			data, err := api.CallREST(cmd.Context(), "GET", inboxPath, params, nil, "inbox.list")
			if err != nil {
				return err
			}
			return printInboxList(cmd, style, kind, page, size, data)
		},
	}
	root.Flags().StringVar(&kind, "kind", "", "Filter by "+inboxKinds)
	root.Flags().IntVar(&page, "page", 1, "Page of one group")
	root.Flags().IntVar(&size, "page-size", 12, "Requests per group (1 to 25)")
	for _, op := range []string{"get", "approve", "reject"} {
		var choice inboxChoice
		sub := &cobra.Command{
			Use: op + " <kind> <request-guid>", Args: cobra.ExactArgs(2),
			Short: map[string]string{"get": "Review one request and its current context", "approve": "Personally approve one version (creates a work order for an alert)", "reject": "Personally reject one version (dismisses an alert suggestion for you only)"}[op],
			RunE: func(cmd *cobra.Command, args []string) error {
				style, err := inboxFormat(*format)
				if err != nil {
					return err
				}
				kind, id := args[0], strings.ToLower(args[1])
				if !inboxKind(kind) || !validPublicGUID(id) {
					return errors.New("use the group and request GUID from ut inbox")
				}
				method, path := "GET", inboxPath+"/"+kind+"/"+id
				var body map[string]any
				if op != "get" {
					if !inboxDecidable(kind) {
						return errors.New("this group requires the original workflow, see ut inbox get")
					}
					body, err = choice.payload(cmd, op == "approve")
					if err != nil {
						return err
					}
					method, path = "POST", path+"/decide"
				}
				api, err := factory()
				if err != nil {
					return err
				}
				data, err := api.CallREST(cmd.Context(), method, path, body, nil, "inbox."+op)
				if err != nil {
					if op != "get" {
						return fmt.Errorf("decision was not confirmed, refresh ut inbox before any further action: %w", err)
					}
					return err
				}
				if op == "get" {
					return printInboxDetail(cmd, style, kind, id, data)
				}
				return printInboxReceipt(cmd, style, kind, id, map[string]string{"approve": "approved", "reject": "rejected"}[op], data)
			},
		}
		if op != "get" {
			sub.Flags().StringVar(&choice.version, "review-version", "", "Exact version from the request you reviewed")
			sub.Flags().StringVar(&choice.reason, "reason", "", "Your own reason for this decision")
			sub.Flags().BoolVar(&choice.stdin, "reason-stdin", false, "Read the reason from stdin instead of shell history")
			sub.Flags().BoolVar(&choice.confirm, "confirm", false, "Confirm this personal decision after reviewing the details")
		}
		root.AddCommand(sub)
	}
	return root
}

func printInboxReceipt(cmd *cobra.Command, style, kind, id, outcome string, data json.RawMessage) error {
	var r struct {
		Kind, RequestGuid, Outcome, ActorGuid, WorkorderGuid, Maturity string
		RecordedAtUtc                                                  time.Time
	}
	if json.Unmarshal(data, &r) != nil || r.Kind != kind || !strings.EqualFold(id, r.RequestGuid) || r.Maturity != "Preview" ||
		r.Outcome != outcome || !validPublicGUID(r.ActorGuid) || r.RecordedAtUtc.IsZero() ||
		(kind == "alert" && outcome == "approved") != validPublicGUID(r.WorkorderGuid) ||
		(r.WorkorderGuid != "" && !validPublicGUID(r.WorkorderGuid)) {
		return errors.New("unconfirmed decision receipt, refresh ut inbox and check the source before any further action")
	}
	if style != "table" {
		return output.Print(output.ParseFormat(style), data)
	}
	w := cmd.OutOrStdout()
	if _, err := fmt.Fprintf(w, "Preview · %s %s %s · %s · %s\n", kind, id, outcome, r.RecordedAtUtc.UTC().Format(time.RFC3339), r.ActorGuid); err != nil {
		return err
	}
	if r.WorkorderGuid != "" {
		_, err := fmt.Fprintln(w, "Work order:", r.WorkorderGuid)
		return err
	}
	return nil
}
