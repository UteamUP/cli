package registry

import (
	"reflect"
	"testing"
)

func TestManualSourcePageUsesOnlyTheRequestedAssetAndAnchor(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "manual", "sources", "--asset", manualAsset,
		"--after-document-guid", manualDocument, "--include-recent-sources")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"afterDocumentGuid": {manualDocument}, "includeRecentSources": {"true"}}
	if len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/manuals/asset/"+manualAsset+"/sources" ||
		!reflect.DeepEqual(req[0].query, want) {
		t.Fatalf("expected one asset-scoped page, got %+v", req)
	}
}

func TestManualSourcePageRejectsBadAnchorsLocally(t *testing.T) {
	for _, anchor := range []string{emptyUUIDValue, "12", "first"} {
		req, err := runRegisteredDomainCommand(t, "manual", "sources", "--asset", manualAsset, "--after-document-guid", anchor)
		if err == nil || len(req) != 0 {
			t.Fatalf("accepted anchor %q or sent a request", anchor)
		}
	}
}
