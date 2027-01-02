package registry

import (
	"context"
	"encoding/json"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/customfields"
)

// writeCustomFields saves the --field and --clear-field values of an update action. Every
// name and value is checked before the first write. It returns nil when none were given.
// Values go first because a record that this same update closes no longer accepts them.
func writeCustomFields(ctx context.Context, cmd *cobra.Command, args []string, action Action, api *client.APIClient) (json.RawMessage, error) {
	assignments, err := customfields.FromFlags(cmd)
	if err != nil || len(assignments) == 0 {
		return nil, err
	}
	record, err := customfields.GUID("record GUID", args[0])
	if err != nil {
		return nil, err
	}
	service := customfields.New(api)
	answers, err := service.Answers(ctx, action.CustomFieldTarget, assignments)
	if err != nil {
		return nil, err
	}
	values, err := service.Write(ctx, action.CustomFieldTarget, record, answers)
	if err != nil {
		return nil, err
	}
	return json.Marshal(values)
}
