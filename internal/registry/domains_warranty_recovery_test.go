package registry

import "testing"

const recoveryAssetGUID = "55e3c64e-0ea6-420f-ad3e-a5a2d8cfe620"

func TestRepairReviewUsesReadOnlyScopeAndPeriods(t *testing.T) {
	for _, tc := range []struct {
		domain            string
		args              []string
		path, unit, value string
	}{
		{"warranty", []string{"find-money"}, "/api/warranties/find-money", "months", "12"},
		{"warranty", []string{"find-money", "--months", "60", "--asset-guid", recoveryAssetGUID}, "/api/warranties/find-money", "months", "60"},
		{"asset", []string{"repair-replace", recoveryAssetGUID}, "/api/asset/" + recoveryAssetGUID + "/repair-replace", "years", "5"},
		{"asset", []string{"repair-replace", recoveryAssetGUID, "--years", "10"}, "/api/asset/" + recoveryAssetGUID + "/repair-replace", "years", "10"},
		{"asset", []string{"replacement-budget", "--years", "1"}, "/api/asset/replacement-budget", "years", "1"},
	} {
		req, err := runRegisteredDomainCommand(t, tc.domain, tc.args...)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != tc.path || len(req[0].query[tc.unit]) != 1 || req[0].query[tc.unit][0] != tc.value {
			t.Errorf("incorrect route or time range for %s: %v", tc.args[0], err)
			continue
		}
		if tc.domain == "warranty" && len(tc.args) > 1 && (len(req[0].query["assetGuid"]) != 1 || req[0].query["assetGuid"][0] != recoveryAssetGUID) {
			t.Error("lost asset filter")
		}
	}
}

func TestRepairReviewRefusesInvalidIdentifiersAndWriteFlags(t *testing.T) {
	for _, args := range [][]string{
		{"warranty", "find-money", "--months", "0"}, {"warranty", "find-money", "--months", "61"},
		{"warranty", "find-money", "--asset-guid", emptyUUIDValue}, {"warranty", "find-money", "--send"},
		{"asset", "repair-replace", "12"}, {"asset", "repair-replace", recoveryAssetGUID, "--years", "11"},
		{"asset", "replacement-budget", "--years", "6"}, {"asset", "replacement-budget", "unexpected"},
	} {
		if req, err := runRegisteredDomainCommand(t, args[0], args[1:]...); err == nil || len(req) != 0 {
			t.Errorf("invalid %s request reached server", args[1])
		}
	}
}
