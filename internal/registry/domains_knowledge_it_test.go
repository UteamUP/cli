package registry

import "testing"

func TestKnowledgeITLinkScopeAndExplicitConfirmation(t *testing.T) {
	const article = "164b8aeb-d34b-4ad7-a276-6c492a59d2ff"
	const target = "595faacf-ed55-445b-9cd4-0dc10642dc29"
	const version = "1a7f201c-605e-45e6-928e-060fa7c0ea12"
	const base = "/api/itmanagement/knowledge/articles/" + article + "/links"
	read, err := runRegisteredDomainCommand(t, "knowledge", "it-links", article)
	if err != nil || len(read) != 1 || read[0].method != "GET" || read[0].path != base || len(read[0].body) != 0 {
		t.Fatal("expected user-managed links for one article", err)
	}
	for _, s := range []string{"group", "resource", "account", "named-service", "alert-rule", "service"} {
		req, err := runRegisteredDomainCommand(t, "knowledge", "it-link-preview", article, s, target)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != base+"/preview/"+s+"/"+target || len(req[0].body) != 0 {
			t.Fatal("expected a read-only selection preview", err)
		}
	}
	for _, remove := range []bool{false, true} {
		args, path := []string{"it-link", article, "group", target}, base+"/group/"+target
		if remove {
			args, path = []string{"it-unlink", article, target}, base+"/remove/"+target
		}
		req, err := runRegisteredDomainCommand(t, "knowledge", append(args, "--confirm", "--review-version", version)...)
		if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != path || len(req[0].body) != 2 ||
			req[0].body["reviewVersion"] != version || req[0].body["confirmed"] != true {
			t.Fatal("expected confirmed link change for the reviewed version", err)
		}
	}
	for _, args := range [][]string{
		{"it-link-preview", article, "group", "office"}, {"it-link-preview", article, "remove", target},
		{"it-link", article, "remove", target, "--review-version", version, "--confirm"},
		{"it-link", article, "service", target, "--review-version", version},
		{"it-link", article, "service", target, "--review-version", emptyUUIDValue, "--confirm"},
		{"it-unlink", article, target, "--review-version", version, "--confirm=false"},
		{"it-unlink", article, target, "--confirm"}, {"it-links", article, "surplus"},
	} {
		req, err := runRegisteredDomainCommand(t, "knowledge", args...)
		if err == nil || len(req) != 0 {
			t.Fatalf("unexpected request for %v", args)
		}
	}
}
