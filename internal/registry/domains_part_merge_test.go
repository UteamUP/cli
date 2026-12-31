package registry

import (
	"strings"
	"testing"
)

func TestPartMergeReviewCannotChangeDirectionOrConfirmSilently(t *testing.T) {
	const keep = "abc260d2-05e1-46dc-934c-154beb7d739d"
	const duplicate = "710aeeca-561f-415a-b2a5-58d7c26b83ee"
	req, err := runRegisteredDomainCommand(t, "part", "merge-preview", "--keep-guid", keep, "--duplicate-guid", duplicate)
	if err != nil || len(req) != 1 || req[0].path != "/api/part/merge/preview" || req[0].method != "POST" ||
		len(req[0].body) != 2 || req[0].body["keepGuid"] != keep || req[0].body["duplicateGuid"] != duplicate {
		t.Fatal("expected explicit direction", err)
	}
	for _, verb := range []string{"apply", "undo"} {
		req, err := runRegisteredDomainCommand(t, "part", "merge-"+verb, "--receipt-guid", duplicate, "--confirm")
		if err != nil || len(req) != 1 || req[0].path != "/api/part/merge/"+verb || req[0].method != "POST" ||
			len(req[0].body) != 2 || req[0].body["receiptGuid"] != duplicate || req[0].body["confirmed"] != true {
			t.Fatal("expected one confirmed receipt", err)
		}
	}
	for _, args := range [][]string{
		{"merge-preview", "--keep-guid", keep, "--duplicate-guid", strings.ToUpper(keep)},
		{"merge-preview", "--keep-guid", keep, "--duplicate-guid", emptyUUIDValue},
		{"merge-preview", "--keep-guid", keep},
		{"merge-apply", "--receipt-guid", keep},
		{"merge-apply", "--receipt-guid", keep, "--confirm", "--keep-guid", duplicate},
		{"merge-undo", "--receipt-guid", keep, "--confirm=false"},
		{"merge-undo", "--receipt-guid", keep, "--confirm", "unexpected"},
	} {
		req, err := runRegisteredDomainCommand(t, "part", args...)
		if err == nil || len(req) != 0 {
			t.Error("invalid merge reached the server")
		}
	}
}
