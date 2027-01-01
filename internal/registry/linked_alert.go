package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/uteamup/cli/internal/client"
)

// reportLinkedAlert prints the stored state of the alert behind a completed workorder.
// The completion receipt does not carry it, and a completion succeeds even when the alert
// stays open, so a failed read is only a note and never fails the completed command.
func reportLinkedAlert(ctx context.Context, stderr io.Writer, apiClient *client.APIClient, workorderGUID string) {
	path := iotDeviceAPIPath + "/alerts/by-workorder/" + workorderGUID
	result, err := apiClient.CallREST(ctx, http.MethodGet, path, nil, nil, "alert-by-workorder")
	if err == nil && len(result) == 0 {
		fmt.Fprintln(stderr, "Workorder completed. It has no linked IoT alert.")
		return
	}
	var alert struct {
		AlertGUID  string  `json:"alertGuid"`
		ResolvedAt *string `json:"resolvedAt"`
	}
	if err == nil {
		err = json.Unmarshal(result, &alert)
	}
	switch {
	case err != nil || !uuidValuePattern.MatchString(alert.AlertGUID):
		fmt.Fprintf(stderr, "Workorder completed, but the linked IoT alert could not be checked. Run: ut iot alert-by-workorder %s\n", workorderGUID)
	case alert.ResolvedAt != nil:
		fmt.Fprintf(stderr, "Workorder completed. Linked IoT alert %s is resolved.\n", alert.AlertGUID)
	default:
		fmt.Fprintf(stderr, "Workorder completed, but linked IoT alert %s is still open. Resolve it after recovery is confirmed: ut iot alert-resolve %s\n",
			alert.AlertGUID, alert.AlertGUID)
	}
}
