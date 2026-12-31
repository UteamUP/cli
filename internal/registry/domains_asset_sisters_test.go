package registry

import (
	"net/url"
	"strings"
	"testing"
)

func TestAssetSistersIsAnExplicitBoundedRead(t *testing.T) {
	source := "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"
	second := "741f09da-4ec4-442e-8673-c869b9710afe"
	failure := "31cee12b-12be-4562-9a0c-babaa4dc6b13"
	for _, filter := range []struct{ flag, param string }{{"--candidate-guid", "candidateGuid"}, {"--after", "after"}} {
		calls, err := runRegisteredDomainCommand(t, "asset", "sisters", source, filter.flag, second, "--failure-guid", failure)
		if err != nil || len(calls) != 1 || calls[0].method != "GET" || calls[0].path != "/api/v1/assets/"+source+"/sisters" || len(calls[0].body) != 0 {
			t.Fatal("expected one scoped comparison", err)
		}
		q := url.Values(calls[0].query)
		if len(q) != 2 || q.Get(filter.param) != second || q.Get("failureGuid") != failure {
			t.Fatal("unexpected selectors", q)
		}
	}
	for _, args := range [][]string{{}, {"1"}, {source, second}, {source, "--candidate-guid", strings.ToUpper(source)},
		{source, "--after", source}, {source, "--failure-guid", emptyUUIDValue}, {source, "--confirm"},
		{source, "--candidate-guid", second, "--after", failure}} {
		calls, err := runRegisteredDomainCommand(t, "asset", append([]string{"sisters"}, args...)...)
		if err == nil || len(calls) > 0 {
			t.Fatal("unexpected request", args)
		}
	}
}
