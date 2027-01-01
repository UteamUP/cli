package registry

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	clierrors "github.com/uteamup/cli/internal/errors"
)

const (
	permitStatusTool = "UteamupWorkPermitStatus"
	permitRevokeTool = "UteamupWorkPermitRevoke"
	// permitStatusLimit is the most linked permits the server returns.
	permitStatusLimit = 100
)

func permitStatusAction() Action {
	return Action{
		Name: "status", Description: "Show the status and validity of the permits linked to a work order. An empty list means no permit is linked, not that none is needed",
		ToolName: permitStatusTool, HTTPMethod: "GET", RESTBasePath: "/api/workpermit", RESTPath: "linked/workorder/{workorderGuid}", RejectExtraArgs: true,
		Flags: []FlagDef{{Name: "workorder", BodyName: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"}},
	}
}

func permitRevokeAction() Action {
	return Action{
		Name: "revoke", Description: "Revoke a work permit after you answer yes in a terminal. A completed or revoked permit is refused",
		ToolName: permitRevokeTool, HTTPMethod: "POST", RESTBasePath: "/api/workpermit", RESTPath: "by-guid/{workPermitGuid}/revoke", RejectExtraArgs: true,
		Args: []ArgDef{permitGuidArg()},
	}
}

// confirmPermitRevoke asks before anything is sent. There is deliberately no flag
// that answers for the person. The question goes to stderr so stdout stays valid JSON.
func confirmPermitRevoke(cmd *cobra.Command, action Action, args map[string]any) error {
	if action.ToolName != permitRevokeTool {
		return nil
	}
	in := cmd.InOrStdin()
	if file, ok := in.(*os.File); ok && !term.IsTerminal(int(file.Fd())) {
		return errors.New("nothing was sent. Run this in a terminal: a person has to confirm the revocation")
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Revoke work permit %v? Work under it must stop, and this command cannot undo it. [y/N] ", args["workPermitGuid"])
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("nothing was sent. The answer could not be read: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return errors.New("nothing was sent. The permit was not revoked")
}

// explainPermitRevokeError separates a refusal from an unknown outcome.
func explainPermitRevokeError(action Action, permitGUID any, err error) error {
	if err == nil || action.ToolName != permitRevokeTool {
		return err
	}
	var auth *clierrors.AuthError
	var signedOut *clierrors.NotAuthenticatedError
	var api *clierrors.APIError
	if errors.As(err, &auth) || errors.As(err, &signedOut) || (errors.As(err, &api) && api.StatusCode < 500) {
		return err
	}
	return fmt.Errorf("%w\nThe permit may or may not be revoked. Check it with: ut permit get %v", err, permitGUID)
}

// checkPermitResult refuses answers that could be mistaken for a known permit state
// and adds the limits of a status answer on stderr.
func checkPermitResult(cmd *cobra.Command, action Action, result json.RawMessage) error {
	switch action.ToolName {
	case permitStatusTool:
		var permits []struct {
			GUID   string `json:"guid"`
			Status string `json:"status"`
		}
		err := json.Unmarshal(result, &permits)
		if err == nil && permits == nil {
			err = errors.New("the response has no list")
		}
		for _, permit := range permits {
			if err == nil && (permit.GUID == "" || permit.Status == "") {
				err = errors.New("a permit has no GUID or status")
			}
		}
		if err != nil {
			return fmt.Errorf("linked permits could not be read, so their status is unknown: %w", err)
		}
		switch {
		case len(permits) == 0:
			fmt.Fprintln(cmd.ErrOrStderr(), "No permit is linked to this work order GUID. This does not say whether a permit is needed or whether the work is safe.")
		case len(permits) >= permitStatusLimit:
			fmt.Fprintf(cmd.ErrOrStderr(), "Showing %d linked permits; the list may be incomplete.\n", len(permits))
		}
	case permitRevokeTool:
		var permit struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(result, &permit); err != nil || !strings.EqualFold(permit.Status, "Revoked") {
			return errors.New("the server did not confirm that the permit is revoked. Check it with: ut permit get")
		}
	}
	return nil
}
