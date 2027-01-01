package cmd

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
)

const peoplePath = "/api/people"

// Every command that touches the timer says this: the timer reminds colleagues, it never summons help.
const checkinLimits = "This only alerts the colleagues you choose, inside UteamUP. It does not promise rescue or call emergency services. No location is recorded."

// peopleSession opens the API for a signed-in person. API keys are refused before any request.
func peopleSession(factory func() (*client.APIClient, error)) (*client.APIClient, string, error) {
	api, err := factory()
	if err != nil {
		return nil, "", err
	}
	origin, err := api.UserSessionOrigin()
	if err != nil {
		return nil, "", err
	}
	return api, origin, nil
}

func peopleFormat(format string) (string, error) {
	switch s := strings.ToLower(format); s {
	case "table", "json", "yaml", "yml":
		return s, nil
	}
	return "", errors.New("choose table, json or yaml")
}

// peopleLink is the web page for a check-in or draft, or only its path when the web app is unknown.
func peopleLink(apiOrigin, key, guid string) string {
	path := "/people?" + key + "=" + guid
	web, err := auth.WebOrigin(apiOrigin, os.Getenv("UTEAMUP_WEB_BASE_URL"))
	if err != nil {
		return path
	}
	return web + path
}

func newPeopleGUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("creating check-in GUID: %w", err)
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

type checkin struct {
	CheckinGuid, OwnerGuid, OwnerName, State string
	DueAtUtc                                 time.Time
	IsOwner, CanAcknowledge                  bool
	ContactGuids                             []string
}

func (c checkin) valid() bool {
	return validPublicGUID(c.CheckinGuid) && validPublicGUID(c.OwnerGuid) && c.State != "" && !c.DueAtUtc.IsZero()
}

func (c checkin) actions() string {
	var actions []string
	if c.IsOwner && c.State != "ok" && c.State != "cancelled" {
		actions = append(actions, "ok", "cancel")
	}
	if c.CanAcknowledge {
		actions = append(actions, "acknowledge")
	}
	return strings.Join(actions, ", ")
}

func printCheckins(w io.Writer, items []checkin) error {
	table := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(table, "Check-in GUID\tPerson\tDue (UTC)\tState\tYou can")
	for _, c := range items {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", c.CheckinGuid, plainTableText(c.OwnerName),
			c.DueAtUtc.UTC().Format(time.RFC3339), plainTableText(c.State), c.actions())
	}
	return table.Flush()
}

func newCheckinCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use: "checkin", Short: "Ask colleagues to check on you after a set time", Args: cobra.NoArgs,
		Long: "Start a timer that runs on the server. When it is due you are asked if you are OK. After 5 minutes without an answer the primary contact is alerted, and after 5 more the backup contact. " + checkinLimits + " Sign in as yourself. API keys are refused.",
	}
	root.AddCommand(newCheckinStartCommand(factory, format), newCheckinContactsCommand(factory, format), newCheckinListCommand(factory, format))
	for _, op := range []struct{ name, state, short string }{
		{"ok", "ok", "Say you are OK and stop your check-in"},
		{"cancel", "cancelled", "Cancel your check-in"},
		{"acknowledge", "acknowledged", "Accept a check-in alert sent to you, so it is not passed on"},
	} {
		root.AddCommand(&cobra.Command{
			Use: op.name + " <checkin-guid>", Short: op.short, Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				style, err := peopleFormat(*format)
				if err != nil {
					return err
				}
				if !validPublicGUID(args[0]) {
					return errors.New("use the check-in GUID from ut checkin list")
				}
				api, _, err := peopleSession(factory)
				if err != nil {
					return err
				}
				_, err = writeCheckin(cmd, api, style, "/checkins/"+args[0]+"/"+op.name, nil, args[0], op.state)
				if err != nil {
					return fmt.Errorf("the change was not confirmed, run ut checkin list to see the current state: %w", err)
				}
				return nil
			},
		})
	}
	return root
}

// writeCheckin sends one change and prints it only when the receipt names the same check-in
// and, when state is given, the state that was asked for.
func writeCheckin(cmd *cobra.Command, api *client.APIClient, style, path string, body map[string]any, guid, state string) (checkin, error) {
	var c checkin
	data, err := api.CallREST(cmd.Context(), "POST", peoplePath+path, body, nil, "checkin")
	if err != nil {
		return c, err
	}
	if json.Unmarshal(data, &c) != nil || !c.valid() || !strings.EqualFold(c.CheckinGuid, guid) || state != "" && c.State != state {
		return c, errors.New("unexpected check-in reply")
	}
	if style != "table" {
		return c, output.Print(output.ParseFormat(style), data)
	}
	return c, printCheckins(cmd.OutOrStdout(), []checkin{c})
}

func newCheckinStartCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var minutes int
	var primary, backup, guid string
	var consent bool
	cmd := &cobra.Command{
		Use: "start", Short: "Start one check-in timer for yourself", Args: cobra.NoArgs,
		Long:    "Start one check-in timer for yourself. " + checkinLimits,
		Example: "  ut checkin contacts --search anna\n  ut checkin start --minutes 30 --primary <user-guid> --backup <user-guid> --consent",
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := peopleFormat(*format)
			if err != nil {
				return err
			}
			if minutes < 1 || minutes > 1440 {
				return errors.New("use --minutes 1..1440")
			}
			if !validPublicGUID(primary) || !validPublicGUID(backup) || strings.EqualFold(primary, backup) {
				return errors.New("choose two different people from ut checkin contacts with --primary and --backup")
			}
			if !consent {
				return errors.New("add --consent to agree that these two people are alerted if you do not answer")
			}
			if guid == "" {
				if guid, err = newPeopleGUID(); err != nil {
					return err
				}
			} else if !validPublicGUID(guid) {
				return errors.New("use the --checkin-guid printed by the attempt you are repeating")
			}
			api, origin, err := peopleSession(factory)
			if err != nil {
				return err
			}
			c, err := writeCheckin(cmd, api, style, "/checkins", map[string]any{
				"checkinGuid": guid, "minutes": minutes, "contactGuids": []string{primary, backup}, "consent": true,
			}, guid, "")
			if err != nil {
				return fmt.Errorf("the timer was not confirmed, do not rely on it. Run ut checkin list, or repeat the same command with --checkin-guid %s so only one timer starts: %w", guid, err)
			}
			w := cmd.ErrOrStderr()
			fmt.Fprintln(w, checkinLimits)
			fmt.Fprintf(w, "Stop it with: ut checkin ok %s\nOr open: %s\n", c.CheckinGuid, peopleLink(origin, "checkin", c.CheckinGuid))
			return nil
		},
	}
	cmd.Flags().IntVar(&minutes, "minutes", 30, "Minutes until you are asked if you are OK (1 to 1440)")
	cmd.Flags().StringVar(&primary, "primary", "", "User GUID of the person alerted first")
	cmd.Flags().StringVar(&backup, "backup", "", "User GUID of the person alerted next")
	cmd.Flags().BoolVar(&consent, "consent", false, "Agree that both people are alerted if you do not answer")
	cmd.Flags().StringVar(&guid, "checkin-guid", "", "Repeat an unconfirmed start with the GUID it printed")
	return cmd
}

func newCheckinContactsCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var search string
	cmd := &cobra.Command{
		Use: "contacts", Short: "Find colleagues who can receive a check-in alert", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var params map[string]any
			if s := strings.TrimSpace(search); s != "" {
				params = map[string]any{"search": s}
			}
			var people []struct{ UserGuid, Name string }
			style, data, err := readPeople(cmd.Context(), factory, *format, "/contacts", params, &people)
			if err != nil {
				return err
			}
			for _, p := range people {
				if !validPublicGUID(p.UserGuid) {
					return errors.New("unexpected contact list")
				}
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			if len(people) == 0 {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "No colleagues found.")
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "User GUID\tName")
			for _, p := range people {
				fmt.Fprintf(w, "%s\t%s\n", p.UserGuid, plainTableText(p.Name))
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringVar(&search, "search", "", "Part of a name")
	return cmd
}

func newCheckinListCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List your check-ins and alerts sent to you", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var items []checkin
			style, data, err := readPeople(cmd.Context(), factory, *format, "/checkins", nil, &items)
			if err != nil {
				return err
			}
			for _, c := range items {
				if !c.valid() {
					return errors.New("unexpected check-in list")
				}
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			if len(items) == 0 {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "No check-ins.")
				return err
			}
			return printCheckins(cmd.OutOrStdout(), items)
		},
	}
}

// readPeople checks the format and the session, then reads one resource into result.
func readPeople(ctx context.Context, factory func() (*client.APIClient, error), format, path string, params map[string]any, result any) (string, json.RawMessage, error) {
	style, err := peopleFormat(format)
	if err != nil {
		return "", nil, err
	}
	api, _, err := peopleSession(factory)
	if err != nil {
		return "", nil, err
	}
	data, err := api.CallREST(ctx, "GET", peoplePath+path, params, nil, "people")
	if err != nil {
		return "", nil, err
	}
	if trimmed := strings.TrimSpace(string(data)); trimmed == "" || trimmed == "null" || json.Unmarshal(data, result) != nil {
		return "", nil, errors.New("unexpected reply from UteamUP")
	}
	return style, data, nil
}

func newMeCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{Use: "me", Short: "See what UteamUP knows about you", Args: cobra.NoArgs}
	root.AddCommand(&cobra.Command{
		Use: "data", Short: "List your own data in this company and who can see it", Args: cobra.NoArgs,
		Long: "List your own data in the active company and who can see it. Sign in as yourself. You cannot look up anyone else.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			var me struct {
				UserGuid string
				Items    []struct {
					Category, Audience string
					Values             []string
				}
			}
			style, data, err := readPeople(cmd.Context(), factory, *format, "/me/data", nil, &me)
			if err != nil {
				return err
			}
			if !validPublicGUID(me.UserGuid) || me.Items == nil {
				return errors.New("unexpected personal data summary")
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "What\tValue\tWho can see it")
			for _, item := range me.Items {
				category, audience := plainTableText(item.Category), plainTableText(item.Audience)
				if len(item.Values) == 0 {
					fmt.Fprintf(w, "%s\t—\t%s\n", category, audience)
				}
				for _, value := range item.Values {
					fmt.Fprintf(w, "%s\t%s\t%s\n", category, plainTableText(value), audience)
					category, audience = "", ""
				}
			}
			return w.Flush()
		},
	})
	return root
}

type interviewDraft struct {
	DraftGuid, Title, Content string
	ExpiresAtUtc              time.Time
}

func (d interviewDraft) valid() bool {
	return validPublicGUID(d.DraftGuid) && d.Title != "" && d.Content != "" && !d.ExpiresAtUtc.IsZero()
}

func (d interviewDraft) print(cmd *cobra.Command, style, origin string, data json.RawMessage) error {
	if style != "table" {
		if err := output.Print(output.ParseFormat(style), data); err != nil {
			return err
		}
	} else {
		w := cmd.OutOrStdout()
		fmt.Fprintf(w, "%s\n\n", plainTableText(d.Title))
		for _, line := range strings.Split(strings.ReplaceAll(d.Content, "\r\n", "\n"), "\n") {
			fmt.Fprintln(w, plainTableText(line))
		}
		fmt.Fprintf(w, "\nPrivate draft %s, kept until %s\n", d.DraftGuid, d.ExpiresAtUtc.UTC().Format(time.RFC3339))
	}
	_, err := fmt.Fprintf(cmd.ErrOrStderr(), "Review and approve it yourself, signed in to the same company: %s\n", peopleLink(origin, "draft", d.DraftGuid))
	return err
}

var interviewQuestions = []struct {
	field, question string
	limit           int
	lines           bool
}{
	{"title", "What do you know that others should learn? Give it a short title.", 180, false},
	{"steps", "How do you do it, step by step?", 4000, true},
	{"pitfalls", "What usually goes wrong, and what should people avoid?", 2000, true},
	{"verification", "How do you check that it worked?", 2000, true},
}

func newInterviewCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{
		Use: "interview", Short: "Turn what you know into a private knowledge draft", Args: cobra.NoArgs,
		Long: "Answer four questions and get a private draft. Nothing is published. You review and approve the draft yourself in the web app. The CLI cannot approve it.",
	}
	root.AddCommand(&cobra.Command{
		Use: "start", Short: "Answer four questions and create a private draft", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := peopleFormat(*format)
			if err != nil {
				return err
			}
			// Check the session first, so nobody writes long answers that cannot be sent.
			api, origin, err := peopleSession(factory)
			if err != nil {
				return err
			}
			body, err := askInterview(cmd.InOrStdin(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			data, err := api.CallREST(cmd.Context(), "POST", peoplePath+"/interview", body, nil, "interview.start")
			if err != nil {
				return fmt.Errorf("the draft was not confirmed, copy your answers from this terminal before you try again: %w", err)
			}
			var draft interviewDraft
			if json.Unmarshal(data, &draft) != nil || !draft.valid() {
				return errors.New("unexpected draft reply, copy your answers from this terminal before you try again")
			}
			return draft.print(cmd, style, origin, data)
		},
	}, &cobra.Command{
		Use: "get <draft-guid>", Short: "Read your private draft and its review link", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := peopleFormat(*format)
			if err != nil {
				return err
			}
			if !validPublicGUID(args[0]) {
				return errors.New("use the draft GUID printed by ut interview start")
			}
			api, origin, err := peopleSession(factory)
			if err != nil {
				return err
			}
			data, err := api.CallREST(cmd.Context(), "GET", peoplePath+"/interview/"+args[0], nil, nil, "interview.get")
			if err != nil {
				return err
			}
			var draft interviewDraft
			if json.Unmarshal(data, &draft) != nil || !draft.valid() || !strings.EqualFold(draft.DraftGuid, args[0]) {
				return errors.New("unexpected draft reply")
			}
			return draft.print(cmd, style, origin, data)
		},
	})
	return root
}

// askInterview asks each question until the answer fits, then asks for consent. Prompts go to
// stderr so that -o json stays clean.
func askInterview(in io.Reader, prompts io.Writer) (map[string]any, error) {
	stopped := errors.New("the interview was stopped, nothing was saved")
	reader := bufio.NewReader(in)
	body := map[string]any{"consent": true}
	for _, q := range interviewQuestions {
		for {
			hint := "one line"
			if q.lines {
				hint = "finish with a line that has only a full stop"
			}
			fmt.Fprintf(prompts, "\n%s (up to %d characters, %s)\n", q.question, q.limit, hint)
			answer, err := readAnswer(reader, q.lines)
			if err != nil {
				return nil, stopped
			}
			if problem := answerProblem(answer, q.limit); problem != "" {
				fmt.Fprintln(prompts, problem)
				continue
			}
			body[q.field] = answer
			break
		}
	}
	fmt.Fprintln(prompts, "\nSave these answers as a draft only you can see? Type yes to save.")
	if answer, err := readAnswer(reader, false); err != nil || !strings.EqualFold(answer, "yes") {
		return nil, stopped
	}
	return body, nil
}

// readAnswer reads one line, or lines up to one that holds only a full stop. Input that ends
// before the answer does is an error, except for a last line without a newline.
func readAnswer(reader *bufio.Reader, lines bool) (string, error) {
	var answer strings.Builder
	for {
		line, err := reader.ReadString('\n')
		text := strings.TrimRight(line, "\r\n")
		if lines && strings.TrimSpace(text) == "." {
			return strings.TrimSpace(answer.String()), nil
		}
		if err != nil && (lines || text == "") {
			return "", err
		}
		if !lines {
			return strings.TrimSpace(text), nil
		}
		answer.WriteString(text + "\n")
	}
}

func answerProblem(answer string, limit int) string {
	switch {
	case answer == "":
		return "Please write an answer."
	case !utf8.ValidString(answer) || strings.IndexFunc(answer, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0:
		return "Please use plain text."
	}
	// The server counts UTF-16 units, as .NET strings do.
	if n := len(utf16.Encode([]rune(answer))); n > limit {
		return fmt.Sprintf("That is %d characters. Please shorten it to %d.", n, limit)
	}
	return ""
}
