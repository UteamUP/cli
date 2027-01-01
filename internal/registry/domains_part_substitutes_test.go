package registry

import (
	"net/url"
	"testing"
)

func TestPartSubstitutesDoesNotChangeCatalogOrStock(t *testing.T) {
	const part = "3501fb4b-7af6-4e97-ba34-df4d5b1d5092"
	const asset = "19f9e15e-06c1-4c62-b2d3-f15d2add007f"
	for _, withAsset := range []bool{false, true} {
		args := []string{"substitutes", part}
		want := ""
		if withAsset {
			args = append(args, "--asset-guid", asset)
			want = asset
		}
		req, err := runRegisteredDomainCommand(t, "part", args...)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/part/by-guid/"+part+"/substitutes" ||
			url.Values(req[0].query).Get("assetGuid") != want || len(req[0].body) != 0 {
			t.Fatal("expected a scoped part lookup", err)
		}
	}
	const review = "485fa1b2-23dd-4522-b484-4acb9fc471be"
	req, err := runRegisteredDomainCommand(t, "part", "substitutes", part, "--asset-guid", asset, "--manual-review-guid", review)
	if err != nil || len(req) != 1 || req[0].method != "GET" || len(req[0].body) != 0 ||
		url.Values(req[0].query).Get("reviewGuid") != review || url.Values(req[0].query).Get("assetGuid") != asset {
		t.Fatal("expected explicit review on one asset", err)
	}
	for _, args := range [][]string{{"12"}, {emptyUUIDValue}, {part, "--asset-guid", emptyUUIDValue}, {part, asset},
		{part, "--manual-review-guid", review}, {part, "--asset-guid", asset, "--manual-review-guid", emptyUUIDValue},
		{part, "--asset-guid", asset, "--approve"}, {part, "--asset-guid", asset, "--withdraw"}} {
		req, err := runRegisteredDomainCommand(t, "part", append([]string{"substitutes"}, args...)...)
		if err == nil || len(req) != 0 {
			t.Error("invalid selection reached the server")
		}
	}
}
