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
		{"merge-apply", "--receipt-guid", keep, "--include-stock"},
		{"merge-undo", "--receipt-guid", keep, "--include-stock", "--confirm=false"},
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

func TestPartMergeStockReviewExplicitForEachStep(t *testing.T) {
	const keep = "abdb307c-5244-41c6-b603-f7c8d001cc8c"
	const other = "9dad3695-6e90-44a9-96ea-c5a307a61bf5"
	for _, verb := range []string{"preview", "apply", "undo"} {
		args := []string{"merge-" + verb, "--include-stock"}
		if verb == "preview" {
			args = append(args, "--keep-guid", keep, "--duplicate-guid", other)
		} else {
			args = append(args, "--receipt-guid", other, "--confirm")
		}
		req, err := runRegisteredDomainCommand(t, "part", args...)
		if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/part/merge/"+verb ||
			len(req[0].body) != 3 || req[0].body["includeStock"] != true {
			t.Fatalf("missing stock opt-in for %s: %v", verb, err)
		}
		if verb != "preview" && (req[0].body["confirmed"] != true || req[0].body["receiptGuid"] != other) {
			t.Fatalf("missing confirmation for %s", verb)
		}
	}
}
