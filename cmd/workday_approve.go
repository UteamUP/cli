package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/uteamup/cli/internal/client"
)

func (r *workdayRun) applyBody(intent workdayIntent, dryRun bool) map[string]any {
	body := map[string]any{"companyGuid": r.company, "requestGuid": intent.Request, "proposalGuid": intent.Proposal}
	if dryRun {
		body["dryRun"] = true
	}
	return body
}

// canApprove reports whether this person, here and now, may be asked about this exact change.
func (r *workdayRun) canApprove(review workdayResult) bool {
	if !workdayApprover(r.cmd) {
		return false
	}
	person, _, err := r.api.SessionPrincipal()
	if err != nil || !person {
		return false
	}
	switch review.Change.Action {
	case "note", "close", "reverse_note":
	default:
		return false // this version cannot explain the change
	}
	return strings.EqualFold(review.CompanyGuid, r.company) && review.CompanyName != "" &&
		validPublicGUID(review.Order.WorkorderGuid) && review.Order.Number+review.Order.Name != "" &&
		!workdayExpired(review.ExpiresAtUtc)
}

// approve asks the person, proves who they are and records the approval. It saves nothing. The result is
// approved only when the server approved the change that was shown.
func (r *workdayRun) approve(intent workdayIntent, shown workdayResult) (workdayResult, error) {
	w := r.cmd.ErrOrStderr()
	r.printReview(w, shown)
	fmt.Fprint(w, "Approve and save this change? [y/N]: ")
	line, err := r.in.ReadString('\n')
	if answer := strings.ToLower(strings.TrimSpace(line)); err != nil || answer != "y" && answer != "yes" {
		return workdayResult{}, errors.New("not approved. Nothing was saved")
	}
	expired := errors.New("the time to approve ran out. Nothing was saved. Prepare the change again")
	if workdayExpired(shown.ExpiresAtUtc) {
		return workdayResult{}, expired
	}
	grant, err := r.api.ProveWorkdayApproval(r.cmd.Context(), workdayPrompt(), shown.ProposalGuid)
	if err != nil {
		return workdayResult{}, err
	}
	if workdayExpired(shown.ExpiresAtUtc) {
		return workdayResult{}, expired
	}
	result, err := r.callWith(http.MethodPost, "approve", r.applyBody(intent, false), map[string]string{client.StepUpHeader: grant})
	if err != nil && workdayUncertain(err) {
		// The proof is spent. Read what the server recorded instead of sending it again.
		result, err = r.call(http.MethodPost, "apply", r.applyBody(intent, true))
	}
	if err != nil {
		return workdayResult{}, fmt.Errorf("the approval was not confirmed and nothing was saved. Run the same command again: %w", err)
	}
	switch {
	case result.Code == "pending":
		return workdayResult{}, errors.New("the server did not accept the approval. Nothing was saved")
	case result.Code == "approved" && !result.sameReview(shown):
		return workdayResult{}, errors.New("the change is not the one you were shown. Nothing was saved")
	}
	return result, nil
}

func (result workdayResult) sameReview(shown workdayResult) bool {
	return result.reviewable() && strings.EqualFold(result.ProposalGuid, shown.ProposalGuid) &&
		strings.EqualFold(result.CompanyGuid, shown.CompanyGuid) && result.CompanyName == shown.CompanyName &&
		result.ExpiresAtUtc.Equal(*shown.ExpiresAtUtc) &&
		reflect.DeepEqual(result.Order, shown.Order) && reflect.DeepEqual(result.Change, shown.Change)
}
