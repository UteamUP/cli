package registry

import (
	"reflect"
	"strings"
	"testing"
)

func TestStockDemandUsesCurrentPeriodAndReadOnlyRoute(t *testing.T) {
	for _, months := range []string{"1", "6"} {
		args := []string{"demand"}
		if months == "1" {
			args = append(args, "--months", months)
		}
		req, err := runRegisteredDomainCommand(t, "stock", args...)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/stock/demand" ||
			!reflect.DeepEqual(req[0].query["months"], []string{months}) {
			t.Fatal("incorrect stock demand query", err)
		}
	}
}

func TestStockDemandRefusesUnreviewedDraftAndInvalidPeriod(t *testing.T) {
	review := strings.Repeat("A", 64)
	for _, args := range [][]string{
		{"demand", "--months", "0"}, {"demand", "--months", "7"}, {"demand", "extra"},
		{"demand-drafts", "--confirm"}, {"demand-drafts", "--review", review},
		{"demand-drafts", "--review", review, "--confirm=false"},
		{"demand-drafts", "--review", strings.Repeat("Z", 64), "--confirm"},
		{"demand-drafts", "--review", review, "--months", "-1", "--confirm"},
	} {
		if req, err := runRegisteredDomainCommand(t, "stock", args...); err == nil || len(req) != 0 {
			t.Fatal("unsafe request reached the server")
		}
	}
}

func TestStockDemandCreatesOnlyReviewedDrafts(t *testing.T) {
	review := strings.Repeat("A", 64)
	req, err := runRegisteredDomainCommand(t, "stock", "demand-drafts", "--review", review, "--months", "3", "--confirm")
	if err != nil || len(req) != 1 || req[0].path != "/api/stock/demand/drafts" || req[0].method != "POST" ||
		len(req[0].query) > 0 || !reflect.DeepEqual(req[0].body, map[string]any{"months": float64(3), "confirmed": true, "review": review}) {
		t.Fatal("wrong stock demand confirmation", err)
	}
}

func TestStockDeliveryAnswerPageFilterAndCursor(t *testing.T) {
	const order = "11111111-1111-4111-8111-111111111111"
	const cursor = "22222222-2222-4222-8222-222222222222"
	req, err := runRegisteredDomainCommand(t, "stock", "po-answers", "--order-guid", order, "--before", cursor)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/stock/po-answers" ||
		!reflect.DeepEqual(req[0].query["orderGuid"], []string{order}) || !reflect.DeepEqual(req[0].query["before"], []string{cursor}) {
		t.Fatal("incorrect stock delivery page", err)
	}
}

func TestStockDeliveryAnswersReadOnly(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "stock", "po-answers")
	if err != nil || len(req) != 1 || req[0].method != "GET" || len(req[0].query) != 0 {
		t.Fatal("incorrect unfiltered stock answers query", err)
	}
	for _, args := range [][]string{{"--order-guid", emptyUUIDValue}, {"--before", "oops"}, {"--confirm"}, {"vendor"}} {
		if req, err := runRegisteredDomainCommand(t, "stock", append([]string{"po-answers"}, args...)...); err == nil || len(req) != 0 {
			t.Fatal("invalid delivery request reached the server")
		}
	}
}
