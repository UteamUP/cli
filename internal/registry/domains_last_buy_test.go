package registry

import (
	"net/url"
	"testing"
)

func TestLastBuyKeepsReviewedNoticesSeparateFromPersonalScenario(t *testing.T) {
	const part = "78d8a9fd-e3df-46bc-bf25-dea191d1a48e"
	for _, a := range [][]string{{}, {"--part-guid", part}, {"--part-guid", part, "--scenario-last-order-by", "2028-02-29"}} {
		req, err := runRegisteredDomainCommand(t, "stock", append([]string{"last-buy"}, a...)...)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/stock/last-buy" || len(req[0].body) != 0 {
			t.Fatal("expected read only", err)
		}
		q := url.Values(req[0].query)
		if q.Get("months") != "6" || len(q) != len(a)/2+1 || len(a) > 0 && q.Get("partGuid") != part || len(a) > 2 && q.Get("scenarioLastOrderBy") != "2028-02-29" {
			t.Fatal("unexpected arguments", q)
		}
	}
	for _, a := range [][]string{{"--part-guid", part, "--scenario-last-order-by", "2027-02-29"}, {"--part-guid", part, "--scenario-last-order-by", ""}, {"--part-guid", emptyUUIDValue}, {"--scenario-last-order-by", "2028-02-29"}, {"--months", "0"}, {"--months", "7"}, {"--confirm"}, {"12"}} {
		req, err := runRegisteredDomainCommand(t, "stock", append([]string{"last-buy"}, a...)...)
		if err == nil || len(req) > 0 {
			t.Error("invalid last-buy arguments reached server")
		}
	}
}
