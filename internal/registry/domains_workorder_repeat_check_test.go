package registry

import (
	"net/url"
	"testing"
)

func TestWorkorderRepeatCheckReadsOnlyByExactPublicKeys(t *testing.T) {
	const asset = "ce8e8f91-561f-4910-af8b-6283315d5eaa"
	const code = "091c5eda-a70a-44ca-993b-cfc5a11356f2"
	const part = "0c67bdc8-85fd-4add-b270-6bb072690da0"
	const order = "ca9cc908-c97f-4cdc-99e5-46c1be759e8d"
	base := []string{"repeat-check", "--asset-guid", asset, "--failure-code-guid", code}
	for _, extra := range [][]string{nil, {"--part-guid", part, "--exclude-workorder-guid", order}} {
		req, err := runRegisteredDomainCommand(t, "workorder", append(base, extra...)...)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/workorder/repeat-check" || len(req[0].body) != 0 {
			t.Fatal("expected a single read", err)
		}
		q := url.Values(req[0].query)
		if len(q) != 2+len(extra)/2 || q.Get("assetGuid") != asset || q.Get("failureCodeGuid") != code ||
			len(extra) > 0 && (q.Get("partGuid") != part || q.Get("excludeWorkorderGuid") != order) {
			t.Fatal("unexpected repeat check parameters", q)
		}
	}
	for _, args := range [][]string{base[:1], base[:3], {"repeat-check", "--asset-guid", "32", "--failure-code-guid", code},
		{"repeat-check", "--asset-guid", asset, "--failure-code-guid", emptyUUIDValue},
		append(base, "--part-guid", "8"), append(base, "--exclude-workorder-guid", emptyUUIDValue),
		append(base, "--apply"), append(base, order)} {
		req, err := runRegisteredDomainCommand(t, "workorder", args...)
		if err == nil || len(req) != 0 {
			t.Fatalf("must reject before request: %v", args)
		}
	}
}
