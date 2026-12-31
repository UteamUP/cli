package registry

import (
	"fmt"
	"strings"
	"testing"
)

func TestDocumentPlaceOnlySendsDistinctCurrentReferencesInDryRun(t *testing.T) {
	refs := make([]string, 41)
	for i := range refs {
		refs[i] = fmt.Sprintf(`{"documentGuid":"405c920e-6215-4beb-8ca6-%012d","version":3}`, i+1)
	}
	input := manualRefs(t, "["+strings.Join(refs[:40], ",")+"]")
	request, err := runRegisteredDomainCommand(t, "document", "place", "--dry-run", "--sources-file", input)
	if err != nil || len(request) != 1 || request[0].method != "POST" || request[0].path != "/api/documentplacement/asset-preview" ||
		len(request[0].query) != 0 || len(request[0].body) != 1 {
		t.Fatal("expected a single preview request containing only sources", err)
	}
	items, ok := request[0].body["sources"].([]any)
	if !ok || len(items) != 40 {
		t.Fatal("the complete selection is required")
	}
	for _, raw := range []string{"[]", "[" + strings.Join(refs, ",") + "]", "[" + refs[0] + "," + refs[0] + "]",
		"[" + strings.Replace(refs[0], ":3", ":0", 1) + "]", "[" + strings.Replace(refs[0], ":3", ":1.5", 1) + "]",
		"[" + strings.Replace(refs[0], "}", `,"text":"secret"}`, 1) + "]"} {
		request, err := runRegisteredDomainCommand(t, "document", "place", "--dry-run", "--sources-file", manualRefs(t, raw))
		if err == nil || len(request) != 0 {
			t.Error("an invalid placement scope reached the network")
		}
	}
	for _, extra := range [][]string{nil, {"--dry-run=false"}, {"--dry-run", "--confirm"}, {"--dry-run", "other"}} {
		args := append([]string{"place", "--sources-file", input}, extra...)
		request, err := runRegisteredDomainCommand(t, "document", args...)
		if err == nil || len(request) != 0 {
			t.Error("an implicit write or unreviewed selection was accepted")
		}
	}
}
