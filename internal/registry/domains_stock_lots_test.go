package registry

import (
	"strings"
	"testing"
)

const lotItemID = "11111111-1111-4111-8111-111111111111"
const reviewedLotID = "22222222-2222-4222-8222-222222222222"
const lotIssueID = "33333333-3333-4333-8333-333333333333"
const lotStoreID = "44444444-4444-4444-8444-444444444444"

func TestStockLotReviewPathsAndExactLabels(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "stock", "lot-pick", lotItemID)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/stock/items/"+lotItemID+"/lot-pick" {
		t.Fatal("lot-pick must review one stock item", err)
	}
	const number = "B-2/+ 21"
	req, err = runRegisteredDomainCommand(t, "stock", "lot-trace", "--lot-number", number, "--stock-item-guid", lotItemID)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/stock/lot-trace" ||
		len(req[0].query["lotNumber"]) != 1 || req[0].query["lotNumber"][0] != number ||
		len(req[0].query["itemGuid"]) != 1 || req[0].query["itemGuid"][0] != lotItemID {
		t.Fatal("trace must preserve exact number and scope", err)
	}
	for _, args := range [][]string{{"lot-pick", "42"}, {"lot-trace", "--lot-number", "  "}, {"lot-trace", "--lot-number", number, "--stock-item-guid", emptyUUIDValue}} {
		if req, err := runRegisteredDomainCommand(t, "stock", args...); err == nil || len(req) != 0 {
			t.Errorf("unsafe query for %s reached server", args[0])
		}
	}
}

func TestStockLotIssueConfirmsOnlyOneReviewedLot(t *testing.T) {
	base := []string{"issue-lot", "--stock-guid", lotStoreID, "--stock-item-guid", lotItemID,
		"--expected-updated-at", "2027-01-02T10:00:00Z", "--reason", "reviewed job", "--idempotency-key", lotIssueID}
	run := func(extra ...string) ([]recordedDomainRequest, error) {
		return runRegisteredDomainCommand(t, "stock", append(append([]string{}, base...), extra...)...)
	}
	const jobID = "55555555-5555-4555-8555-555555555555"
	req, err := run("--lot-guid", reviewedLotID, "--quantity", "1.125", "--workorder-guid", jobID, "--confirm")
	if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/stock/transactions/remove-lot" ||
		req[0].body["confirmed"] != true || req[0].body["lotGuid"] != reviewedLotID ||
		req[0].header.Get("Idempotency-Key") != lotIssueID || req[0].body["idempotencyKey"] != lotIssueID ||
		req[0].body["quantity"] != 1.125 || req[0].body["workorderGuid"] != jobID {
		t.Fatal("confirmed lot and retry identity were not retained", err)
	}
	for _, extra := range [][]string{
		{"--lot-guid", reviewedLotID, "--quantity", "1"}, {"--lot-guid", emptyUUIDValue, "--quantity", "1", "--confirm"},
		{"--lot-guid", reviewedLotID, "--quantity", "0.00", "--confirm"}, {"--lot-guid", reviewedLotID, "--quantity", "-1", "--confirm"},
		{"--lot-guid", reviewedLotID, "--quantity", "1.125", "--workorder-guid", emptyUUIDValue, "--confirm"},
		{"--quantity", "2", "--confirm"}} {
		if req, err := run(extra...); err == nil || len(req) != 0 {
			t.Error("unsafe lot issue reached server")
		}
	}
}

func TestLotTransferRequiresACompleteReviewAndRetainsWireValues(t *testing.T) {
	const revision = "2026-12-30T10:00:00.1234567Z"
	const lotRevision = "2026-12-30T10:00:01.7654321Z"
	const existingItem = "77777777-7777-4777-8777-777777777777"
	hash := strings.Repeat("AB", 32)
	base := []string{"transfer-lot", "--stock-item-guid", lotItemID, "--destination-stock-guid", lotStoreID,
		"--lot-guid", reviewedLotID, "--expected-updated-at", revision, "--expected-lot-updated-at", lotRevision,
		"--expected-source-catalog-sha256", hash, "--expected-destination-stock-updated-at", revision,
		"--idempotency-key", lotIssueID, "--reason", "replenish", "--quantity", "2.125", "--confirm"}
	for _, mode := range []string{"absent", "existing"} {
		args := append(append([]string{}, base...), "--destination-expectation", mode)
		if mode == "existing" {
			args = append(args, "--destination-item-guid", existingItem, "--expected-destination-item-updated-at", revision)
		}
		req, err := runRegisteredDomainCommand(t, "stock", args...)
		if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/stock/transfers/lot" {
			t.Fatalf("reviewed lot transfer did not reach its dedicated route: %v", err)
		}
		body := req[0].body
		if body["stockItemGuid"] != lotItemID || body["destinationStockGuid"] != lotStoreID ||
			body["lotGuid"] != reviewedLotID || body["expectedLotUpdatedAt"] != lotRevision ||
			body["expectedUpdatedAt"] != revision || body["expectedDestinationStockUpdatedAt"] != revision ||
			body["quantity"] != 2.125 || body["expectedSourceCatalogSha256"] != hash ||
			body["idempotencyKey"] != lotIssueID || body["confirmed"] != true || body["destinationExpectation"] != mode ||
			(body["destinationItemGuid"] == existingItem) != (mode == "existing") ||
			(body["expectedDestinationItemUpdatedAt"] == revision) != (mode == "existing") {
			t.Errorf("reviewed transfer fields changed for %s", mode)
		}
	}
	for _, variant := range [][]string{
		{"--destination-expectation", "existing"},
		{"--destination-expectation", "absent", "--destination-item-guid", existingItem},
		{"--destination-expectation", "existing", "--destination-item-guid", existingItem},
		{"--destination-expectation", "existing", "--destination-item-guid", lotItemID, "--expected-destination-item-updated-at", revision},
		{"--destination-expectation", "absent", "--expected-destination-item-updated-at", revision},
		{"--destination-expectation", "absent", "--unit-guids-file", "unexpected.json"},
		{"--destination-expectation", "absent", "--destination-bin-guid", emptyUUIDValue},
	} {
		args := append(append([]string{}, base...), variant...)
		if req, err := runRegisteredDomainCommand(t, "stock", args...); err == nil || len(req) > 0 {
			t.Error("ambiguous lot transfer reached a server")
		}
	}
	for _, change := range [][2]string{
		{"--lot-guid", emptyUUIDValue}, {"--expected-lot-updated-at", "2026-12-30T10:00:00.12345678Z"},
		{"--expected-updated-at", "today"}, {"--expected-source-catalog-sha256", strings.Repeat("G", 64)},
		{"--expected-destination-stock-updated-at", "2026-12-30T10:00:00+01:00"},
		{"--quantity", "0.0000001"}, {"--quantity", "0.00"}, {"--quantity", "-1"}, {"--quantity", "2147483647.1"},
		{"--reason", "   "}, {"--idempotency-key", emptyUUIDValue}, {"--confirm", ""},
	} {
		args := append([]string{}, base...)
		for i, flag := range args {
			if flag == change[0] {
				if flag == "--confirm" {
					args = args[:i]
				} else {
					args[i+1] = change[1]
				}
				break
			}
		}
		args = append(args, "--destination-expectation", "absent")
		if req, err := runRegisteredDomainCommand(t, "stock", args...); err == nil || len(req) > 0 {
			t.Errorf("invalid %s reached a server", change[0])
		}
	}
}
