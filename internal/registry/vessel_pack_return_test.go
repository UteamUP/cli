package registry

import (
	"encoding/json"
	"strings"
	"testing"
)

// answerWith changes a correct receipt before it is sent.
func answerWith(change func(receipt map[string]any, operations []any)) func(int, icelandRequest) (int, string) {
	return func(_ int, r icelandRequest) (int, string) {
		var receipt map[string]any
		_ = json.Unmarshal([]byte(receiptFor(r, func(string) string { return "Applied" })), &receipt)
		operations, _ := receipt["operations"].([]any)
		change(receipt, operations)
		data, _ := json.Marshal(receipt)
		return 200, string(data)
	}
}

func finalReturn(t *testing.T, count string, changes int) []string {
	return []string{"vessel", "pack", "return", testPackGUID, "--operations-file", changesFile(t, changes), "--final", "--declared-operation-count", count}
}

func TestVesselPackReturnNeverClosesOnAWrongReceipt(t *testing.T) {
	first := func(operations []any) map[string]any { return operations[0].(map[string]any) }
	for name, change := range map[string]func(map[string]any, []any){
		"same change twice":    func(_ map[string]any, o []any) { first(o)["operationGuid"] = changeGUID(2) },
		"change never sent":    func(_ map[string]any, o []any) { first(o)["operationGuid"] = testAlertGUID },
		"no identity":          func(_ map[string]any, o []any) { delete(first(o), "operationGuid") },
		"unknown state":        func(_ map[string]any, o []any) { first(o)["state"] = "Queued" },
		"no state":             func(_ map[string]any, o []any) { delete(first(o), "state") },
		"one missing":          func(r map[string]any, o []any) { r["operations"] = o[1:] },
		"one too many":         func(r map[string]any, o []any) { r["operations"] = append(o, o[0]) },
		"no changes":           func(r map[string]any, _ []any) { delete(r, "operations") },
		"another pack":         func(r map[string]any, _ []any) { r["packGuid"] = testAlertGUID },
		"pack is not named":    func(r map[string]any, _ []any) { delete(r, "packGuid") },
		"changes are not list": func(r map[string]any, _ []any) { r["operations"] = "all" },
	} {
		t.Run(name, func(t *testing.T) {
			out, requests, err := runIceland(t, "login", "json", answerWith(change), finalReturn(t, "3", 3)...)
			if err == nil || len(requests) != 1 || requests[0].Body["final"] == true {
				t.Fatalf("err = %v, requests = %d", err, len(requests))
			}
			wantIcelandText(t, err.Error(), "not confirmed", "not closed", "vessel pack receipt "+testPackGUID)
			if out != "" || strings.Contains(err.Error(), "same file") {
				t.Errorf("out = %q, err = %v", out, err)
			}
		})
	}
}

func TestVesselPackReturnAcceptsAReceiptInAnyOrder(t *testing.T) {
	out, requests, err := runIceland(t, "login", "json", answerWith(func(_ map[string]any, o []any) {
		if len(o) == 3 {
			o[0], o[2] = o[2], o[0]
		}
	}), finalReturn(t, "3", 3)...)
	if err != nil || len(requests) != 2 {
		t.Fatalf("err = %v, requests = %d", err, len(requests))
	}
	var receipt struct {
		State             string
		OperationCount    int
		Applied           int
		AcceptedUnapplied int
		NeedsReview       int
		Operations        []map[string]any
	}
	if err := json.Unmarshal([]byte(out), &receipt); err != nil || receipt.State != "Returned" ||
		receipt.OperationCount != 3 || receipt.Applied != 3 ||
		receipt.AcceptedUnapplied != 0 || receipt.NeedsReview != 0 || len(receipt.Operations) != 0 {
		t.Errorf("receipt = %+v, err = %v", receipt, err)
	}
}

func TestVesselPackReturnConfirmsTheClosedPack(t *testing.T) {
	// A valid zero-return closes cleanly.
	zeroOut, _, zeroErr := runIceland(t, "login", "json", func(n int, r icelandRequest) (int, string) {
		return answerWith(func(receipt map[string]any, _ []any) {
			if r.Body["final"] == true {
				receipt["operationCount"], receipt["applied"], receipt["acceptedUnapplied"], receipt["needsReview"] = 0, 0, 0, 0
				receipt["operations"] = []any{}
			}
		})(n, r)
	}, "vessel", "pack", "return", testPackGUID, "--final", "--declared-operation-count", "0")
	if zeroErr != nil || !strings.Contains(zeroOut, `"Returned"`) {
		t.Fatalf("zero-return failed: err = %v, out = %s", zeroErr, zeroOut)
	}

	// An empty final response with acceptedUnapplied=1 returns confirmed totals without stale NeedsReview rows.
	acceptedOut, acceptedReqs, acceptedErr := runIceland(t, "login", "json", func(n int, r icelandRequest) (int, string) {
		return answerWith(func(receipt map[string]any, o []any) {
			if r.Body["final"] == true {
				receipt["operationCount"], receipt["applied"], receipt["acceptedUnapplied"], receipt["needsReview"] = 3, 2, 1, 0
				receipt["operations"] = []any{}
			} else if len(o) == 3 {
				o[1].(map[string]any)["state"] = "NeedsReview"
			}
		})(n, r)
	}, append(finalReturn(t, "3", 3), "--accept-unapplied", changeGUID(2))...)
	if acceptedErr != nil || len(acceptedReqs) != 2 || !strings.Contains(acceptedOut, `"acceptedUnapplied": 1`) || strings.Contains(acceptedOut, `"NeedsReview"`) {
		t.Fatalf("empty final with acceptedUnapplied=1 failed: err = %v, reqs = %d, out = %s", acceptedErr, len(acceptedReqs), acceptedOut)
	}

	for name, change := range map[string]func(map[string]any){
		"still aboard":     func(r map[string]any) { r["state"] = "Aboard" },
		"released":         func(r map[string]any) { r["state"] = "Released" },
		"no state":         func(r map[string]any) { delete(r, "state") },
		"another pack":     func(r map[string]any) { r["packGuid"] = testAlertGUID },
		"wrong count":      func(r map[string]any) { r["operationCount"] = 2 },
		"no count":         func(r map[string]any) { delete(r, "operationCount") },
		"needs review":     func(r map[string]any) { r["needsReview"] = 1 },
		"negative applied": func(r map[string]any) { r["applied"] = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			for _, args := range [][]string{
				finalReturn(t, "3", 3),
				{"vessel", "pack", "return", testPackGUID, "--final", "--declared-operation-count", "0"},
			} {
				out, _, err := runIceland(t, "login", "json", func(n int, r icelandRequest) (int, string) {
					return answerWith(func(receipt map[string]any, _ []any) {
						if r.Body["final"] == true {
							change(receipt)
						}
					})(n, r)
				}, args...)
				if err == nil || strings.Contains(out, `"Returned"`) {
					t.Fatalf("err = %v, out = %s", err, out)
				}
				wantIcelandText(t, err.Error(), "not confirmed closed", "vessel pack receipt "+testPackGUID)
			}
		})
	}
}

func TestVesselPackReturnExplainsAReusedIdentity(t *testing.T) {
	// The whole request is refused: nothing in it was kept.
	out, requests, err := runIceland(t, "login", "json", always(409, `{"code":"idempotency.key-reused"}`), finalReturn(t, "3", 3)...)
	if err == nil || len(requests) != 1 || out != "" {
		t.Fatalf("err = %v, requests = %d, out = %q", err, len(requests), out)
	}
	wantIcelandText(t, err.Error(), "none of them was entered", "does not help", "vessel pack receipt "+testPackGUID, "never entered", "not closed")
	if strings.Contains(err.Error(), "run the same command again") {
		t.Errorf("the advice would repeat the collision: %v", err)
	}

	// One change was kept for a person. It is not entered, not repeated and not accepted.
	reuse := answerWith(func(_ map[string]any, o []any) {
		if len(o) == 3 {
			o[1].(map[string]any)["state"], o[1].(map[string]any)["code"] = "NeedsReview", "idempotency.key-reused"
			o[2].(map[string]any)["state"], o[2].(map[string]any)["code"] = "NeedsReview", "vessel-pack.step-inactive"
		}
	})
	args := finalReturn(t, "3", 3)
	out, requests, err = runIceland(t, "login", "table", reuse, args...)
	if err == nil || len(requests) != 1 || requests[0].Body["acceptUnappliedOperationGuids"] != nil {
		t.Fatalf("err = %v, requests = %d", err, len(requests))
	}
	wantIcelandText(t, err.Error(), "1 changes were kept but not entered", "does not help", "--accept-unapplied", "1 other changes", "not closed")
	wantIcelandText(t, out, changeGUID(2), "idempotency.key-reused")
	if strings.Contains(err.Error(), "same file") {
		t.Errorf("the advice would repeat the collision: %v", err)
	}

	// Only the person's own choice lets the pack close, and the identities stay the same.
	_, requests, err = runIceland(t, "login", "json", reuse, append(args, "--accept-unapplied", changeGUID(2)+","+changeGUID(3))...)
	if err != nil || len(requests) != 2 {
		t.Fatalf("err = %v, requests = %d", err, len(requests))
	}
	for i, operation := range requests[0].Body["operations"].([]any) {
		if got := operation.(map[string]any)["operationGuid"]; got != changeGUID(i+1) {
			t.Errorf("change %d was sent as %v", i+1, got)
		}
	}
}

func TestVesselPackCreateExplainsAReusedIdentity(t *testing.T) {
	args := append(append([]string{}, createArgs...), "--operation-guid", testDepartureGUID)
	_, requests, err := runIceland(t, "login", "json", always(409, `{"code":"idempotency.key-reused"}`), args...)
	if err == nil || len(requests) != 1 || requests[0].Body["operationGuid"] != testDepartureGUID {
		t.Fatalf("err = %v, requests = %d", err, len(requests))
	}
	wantIcelandText(t, err.Error(), testDepartureGUID, "confirms nothing", "vessel pack list")
}

func TestVesselPackReturnClosedConflictDoesNotRepeat(t *testing.T) {
	out, requests, err := runIceland(t, "login", "json", always(409, `{"code":"vessel-pack.closed"}`), finalReturn(t, "3", 3)...)
	if err == nil || len(requests) != 1 || out != "" {
		t.Fatalf("err = %v, requests = %d, out = %q", err, len(requests), out)
	}
	wantIcelandText(t, err.Error(), "already closed", "unlocking may have occurred", "vessel pack get "+testPackGUID, "vessel pack receipt "+testPackGUID)
	if strings.Contains(err.Error(), "run the same command again") {
		t.Errorf("409 closed should not advise repeating: %v", err)
	}

	for _, packState := range []string{"Returned", "Released"} {
		late := answerWith(func(receipt map[string]any, o []any) {
			receipt["state"] = packState
			if len(o) == 3 {
				o[1].(map[string]any)["state"], o[1].(map[string]any)["code"] = "NeedsReview", "vessel-pack.closed"
			}
		})
		for _, extra := range [][]string{nil, {"--accept-unapplied", changeGUID(2)}} {
			args := append(finalReturn(t, "3", 3), extra...)
			_, reqs, lateErr := runIceland(t, "login", "json", late, args...)
			if lateErr == nil || len(reqs) != 1 {
				t.Fatalf("%s (%v): err = %v, reqs = %d", packState, extra, lateErr, len(reqs))
			}
			wantIcelandText(t, lateErr.Error(), "already closed", "unlocking may have occurred", "vessel pack get "+testPackGUID, "vessel pack receipt "+testPackGUID)
			if strings.Contains(lateErr.Error(), "same file again") || strings.Contains(lateErr.Error(), "not closed") {
				t.Errorf("%s should not advise resending or say not closed: %v", packState, lateErr)
			}
		}
	}
}
