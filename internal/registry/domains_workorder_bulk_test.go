package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	moveJobA = "d8314451-4b87-420f-9e83-987e1fdb19e1"
	moveJobB = "1b72f829-0537-4c02-b7fd-3c84b6259277"
)

func TestWorkorderMovePreviewAcceptsSelectionOrFileAndCompanyDay(t *testing.T) {
	file := filepath.Join(t.TempDir(), "selection.json")
	if err := os.WriteFile(file, []byte(`["`+moveJobA+`","`+moveJobB+`"]`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--workorder-guid", moveJobA, "--workorder-guid", moveJobB},
		{"--selection-json", file},
	} {
		req, err := runRegisteredDomainCommand(t, "workorder", append([]string{"bulk", "preview", "--target-date", "2028-02-29"}, args...)...)
		if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/workorder/bulk/preview" ||
			len(req[0].body) != 2 || req[0].body["targetDate"] != "2028-02-29" {
			t.Fatal("expected only selection and date", err)
		}
		ids, _ := req[0].body["workorderGuids"].([]any)
		if len(ids) != 2 || ids[0] != moveJobA || ids[1] != moveJobB {
			t.Fatal("the preview must preserve explicit selection order")
		}
	}
}

func TestWorkorderMoveCannotReplaceReviewedSelectionOrSilentlyConfirm(t *testing.T) {
	for _, verb := range []string{"apply", "undo"} {
		req, err := runRegisteredDomainCommand(t, "workorder", "bulk", verb, "--receipt-guid", moveJobA, "--confirm")
		if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/workorder/bulk/"+verb ||
			len(req[0].body) != 2 || req[0].body["receiptGuid"] != moveJobA || req[0].body["confirmed"] != true {
			t.Fatal("expected one confirmed receipt", err)
		}
	}
	for _, args := range [][]string{
		{"apply", "--receipt-guid", moveJobA},
		{"undo", "--confirm=false", "--receipt-guid", moveJobA},
		{"undo", "--confirm", "--receipt-guid", emptyUUIDValue},
		{"apply", "--confirm", "--receipt-guid", moveJobA, "--workorder-guid", moveJobB},
		{"undo", "--confirm", "--receipt-guid", moveJobA, "unexpected"},
		{"preview", "--target-date", "2028-01-01"},
		{"preview", "--target-date", "2027-02-29", "--workorder-guid", moveJobA},
		{"preview", "--target-date", "2027-02-28", "--workorder-guid", strings.ToUpper(moveJobA) + "," + moveJobA},
		{"preview", "--target-date", "2027-02-28", "--workorder-guid", emptyUUIDValue},
		{"preview", "--target-date", "2027-02-28", "--workorder-guid", "99"},
		{"preview", "--target-date", "2027-02-28", "--workorder-guid", strings.Repeat(moveJobA+",", 250) + moveJobB},
	} {
		req, err := runRegisteredDomainCommand(t, "workorder", append([]string{"bulk"}, args...)...)
		if err == nil || len(req) != 0 {
			t.Errorf("invalid %s reached the API", args[0])
		}
	}
}

func TestWorkorderMoveFiltersScopeACompanyDay(t *testing.T) {
	args := []string{"bulk", "preview", "--target-date", "2027-01-18"}
	req, err := runRegisteredDomainCommand(t, "workorder", append(args, "--source-date", "2027-01-14", "--location-guid", moveJobA, "--tag-guid", moveJobB)...)
	if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/workorder/bulk/preview" ||
		len(req[0].body) != 4 || req[0].body["sourceDate"] != "2027-01-14" || req[0].body["targetDate"] != "2027-01-18" ||
		req[0].body["locationGuid"] != moveJobA || req[0].body["tagGuid"] != moveJobB {
		t.Fatal("expected the exact filter and target without an explicit list", err)
	}
	for _, invalid := range [][]string{
		{"--workorder-guid", moveJobA, "--source-date", "2027-01-14"},
		{"--workorder-guid", moveJobA, "--location-guid", moveJobB},
		{"--tag-guid", moveJobB}, {"--source-date", "2027-01-18"},
		{"--source-date", "2027-01-14", "--location-guid", emptyUUIDValue},
		{"--source-date", "2027-01-14", "--tag-guid", "15"},
		{"--source-date", "2027-02-29"}, {"--source-date", "2027-01-14T00:00:00Z"},
	} {
		req, err := runRegisteredDomainCommand(t, "workorder", append(args, invalid...)...)
		if err == nil || len(req) != 0 {
			t.Errorf("invalid date filter reached the API: %v", invalid)
		}
	}
}
