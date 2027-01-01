package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	itGuideIncident = "11111111-2222-4333-8444-555555555555"
	itGuideVersion  = "66666666-7777-4888-9999-aaaaaaaaaaaa"
	itGuideArticle  = "bbbbbbbb-cccc-4ddd-8eee-ffffffffffff"
	itGuideRoute    = "/api/itmanagement/service-guides"
)

// runITGuide runs a real command against a test server and returns its output and each request with its body.
func runITGuide(t *testing.T, format string, status int, answer string, args ...string) (string, []string, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var requests []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "guide-test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
	}
	command := buildDomainCommand(findDomain("itmanagement"), factory, logger, &format, nil)
	command.SilenceUsage, command.SilenceErrors = true, true
	command.SetArgs(append([]string{"knowledge"}, args...))

	original := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	defer func() { os.Stdout = original }()
	runErr := command.Execute()
	_ = write.Close()
	printed, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	return string(printed), requests, runErr
}

func itGuideAnswer(status, extra string) string {
	return `{"serviceName":"Tomcat","incidentGuid":"` + itGuideIncident + `","kind":"Stopped","label":"Stopped","status":"` + status + `"` + extra + `}`
}

func assertITGuideText(t *testing.T, out string, wanted ...string) {
	t.Helper()
	for _, text := range wanted {
		if !strings.Contains(out, text) {
			t.Errorf("output lacks %q:\n%s", text, out)
		}
	}
}

func TestITKnowledgeMirrorsTheContract(t *testing.T) {
	want := map[string][3]string{
		"services":       {"uteamup_knowledge_guide_services", "GET", "service-guides"},
		"service":        {"uteamup_knowledge_guide_service", "GET", "service-guides/{serviceGuid}"},
		"show":           {"uteamup_knowledge_guide_incident", "GET", "service-guides/{kind}s/{targetGuid}"},
		"draft":          {"uteamup_knowledge_guide_draft", "POST", "service-guides/incidents/{incidentGuid}/draft"},
		"review":         {"uteamup_knowledge_guide_incident", "GET", "service-guides/incidents/{incidentGuid}"},
		"accept-change":  {"uteamup_knowledge_guide_decide", "POST", "service-guides/incidents/{incidentGuid}/decision"},
		"dismiss-change": {"uteamup_knowledge_guide_decide", "POST", "service-guides/incidents/{incidentGuid}/decision"},
		"publish":        {"uteamup_knowledge_guide_decide", "POST", "service-guides/incidents/{incidentGuid}/decision"},
	}
	for _, action := range findDomain("itmanagement").Actions {
		if action.Group != "knowledge" {
			continue
		}
		got := [3]string{mcpToolName(action.ToolName), action.HTTPMethod, action.RESTPath}
		if got != want[action.Name] {
			t.Errorf("knowledge %s = %v, want %v", action.Name, got, want[action.Name])
		}
		delete(want, action.Name)
	}
	if len(want) > 0 {
		t.Errorf("missing knowledge actions: %v", want)
	}
}

func TestITKnowledgeListsShowMissing(t *testing.T) {
	out, requests, err := runITGuide(t, "table", 200, `{"hasMore":true,"services":[{"serviceGuid":"`+itGuideArticle+`","name":"Tom\u001b[31mcat","incidents":4,"missing":3,"waiting":1,"approved":0,"lastSeenAtUtc":"2027-01-01T08:00:00"}]}`, "services")
	if err != nil || !reflect.DeepEqual(requests, []string{"GET " + itGuideRoute}) {
		t.Fatalf("requests = %v, err = %v", requests, err)
	}
	assertITGuideText(t, out, "MISSING", "2027-01-01 08:00", itGuideArticle, "older incidents may be missing")
	if strings.Contains(out, "\x1b") {
		t.Errorf("a name from a log must be escaped: %q", out)
	}

	out, requests, err = runITGuide(t, "table", 200, `{"name":"Tomcat","incidents":[
	 {"incidentGuid":"`+itGuideIncident+`","kind":"WontStart","label":"WontStart","status":"Missing","alerts":2},
	 {"incidentGuid":"`+itGuideVersion+`","kind":"Other","label":"Event 1234 text","status":"Approved","automatic":true}]}`, "service", itGuideArticle)
	if err != nil || !reflect.DeepEqual(requests, []string{"GET " + itGuideRoute + "/" + itGuideArticle}) {
		t.Fatalf("requests = %v, err = %v", requests, err)
	}
	_, line, _ := strings.Cut(out, "Will not start")
	line, _, _ = strings.Cut(line, "\n")
	if !strings.Contains(line, "Missing") {
		t.Errorf("an incident without an article must say Missing:\n%s", out)
	}
	assertITGuideText(t, out, "Event 1234 text", "Approved")
}

func TestITKnowledgeShowMarksUntestedSteps(t *testing.T) {
	answer := itGuideAnswer("Draft", `,"articleGuid":"`+itGuideArticle+`","title":"Tomcat stops","articleRevision":2,"html":"<p>x</p>",
	 "guide":{"symptoms":["Site is down"],"minutes":10,"withUpmate":"UPMate can look at the log",
	  "steps":[{"text":"Start the service","os":"windows","tested":true,"sources":["W1"]},{"text":"Free some memory","os":"any","tested":false},{"text":"$(rm -rf /)\u001b[2J","os":"linux"}]},
	 "automatic":{"name":"Restart","enabled":true,"succeeded":3,"runs":4},
	 "sources":[{"reference":"W1","kind":"workorder","label":"WO-7","atUtc":"2027-01-01T08:00:00Z"}],"seenOn":["srv-1"]`)
	for kind, route := range map[string]string{"incident": "incidents", "alert": "alerts"} {
		out, requests, err := runITGuide(t, "table", 200, answer, "show", kind, itGuideIncident)
		if err != nil || !reflect.DeepEqual(requests, []string{"GET " + itGuideRoute + "/" + route + "/" + itGuideIncident}) {
			t.Fatalf("requests = %v, err = %v", requests, err)
		}
		assertITGuideText(t, out, "Tomcat: Stopped", "By hand (about 10 minutes)", "1. Start the service [Windows; Tested; W1]",
			"2. Free some memory [Not tested]", "3. $(rm -rf /)", "[Linux; Not tested]", "succeeded in 3 of 4 runs",
			"With UPMate: UPMate can look at the log", "W1 (workorder): WO-7, 2027-01-01 08:00 UTC", "Seen on: srv-1")
		if strings.Contains(out, "\x1b") {
			t.Errorf("text must be escaped: %q", out)
		}
	}
	out, _, err := runITGuide(t, "table", 200, itGuideAnswer("Missing", ""), "show", "incident", itGuideIncident)
	if err != nil {
		t.Fatal(err)
	}
	assertITGuideText(t, out, "Article: Missing", "no process is connected, or you may not see it")
}

func TestITKnowledgeDraftShowsThePriceFirst(t *testing.T) {
	offer := itGuideAnswer("Missing", `,"offer":{"alerts":3,"workorders":2,"manuals":1,"maximumCredits":5,"draftVersion":"`+itGuideVersion+`"}`)
	for _, extra := range [][]string{nil, {"--draft-version", itGuideVersion, "--max-credits", "5"}, {"--confirm=false"}} {
		out, requests, err := runITGuide(t, "table", 200, offer, append([]string{"draft", itGuideIncident, "--space-guid", itGuideArticle}, extra...)...)
		if err != nil || !reflect.DeepEqual(requests, []string{"GET " + itGuideRoute + "/incidents/" + itGuideIncident}) {
			t.Fatalf("without --confirm nothing may be written: %v, err = %v", requests, err)
		}
		assertITGuideText(t, out, "alerts 3, work orders 2, manuals 1", "Highest price: 5 AI credits", "Nothing has been drafted or charged",
			"ut it knowledge draft "+itGuideIncident+" --draft-version "+itGuideVersion+" --max-credits 5 --space-guid "+itGuideArticle+" --confirm")
	}
	out, _, err := runITGuide(t, "table", 200, itGuideAnswer("Missing", ""), "draft", itGuideIncident)
	if err != nil || !strings.Contains(out, "UPMate cannot draft here") {
		t.Errorf("no offer: %q, %v", out, err)
	}
}

func TestITKnowledgeDraftSendsTheAgreedPrice(t *testing.T) {
	agreed := []string{"draft", itGuideIncident, "--draft-version", itGuideVersion, "--max-credits", "5", "--confirm"}
	out, requests, err := runITGuide(t, "table", 200, `{"outcome":"Drafted","creditsCharged":5,"refundUncertain":false,"articleGuid":"`+itGuideArticle+`"}`, agreed...)
	want := "POST " + itGuideRoute + "/incidents/" + itGuideIncident + `/draft {"confirmed":true,"draftVersion":"` + itGuideVersion + `","maximumCredits":5}`
	if err != nil || len(requests) != 1 || requests[0] != want {
		t.Fatalf("requests = %v, err = %v, want %s", requests, err, want)
	}
	assertITGuideText(t, out, "It is not published", "Charged: 5 AI credits", itGuideArticle)

	for response, problem := range map[string]string{
		`{"outcome":"NotEnoughCredits","creditsCharged":0}`:              "not enough AI credits",
		`{"outcome":"Failed","creditsCharged":0}`:                        "nothing was charged",
		`{"outcome":"Failed","creditsCharged":2}`:                        "2 AI credits were not refunded",
		`{"outcome":"Failed","creditsCharged":5,"refundUncertain":true}`: "not confirmed that the credits were refunded",
		`{"outcome":"SomethingNew","creditsCharged":0}`:                  "not known whether a draft was written",
	} {
		for _, format := range []string{"table", "json"} {
			out, _, err := runITGuide(t, format, 200, response, agreed...)
			if err == nil || !strings.Contains(err.Error(), problem) {
				t.Errorf("%s in %s: err = %v, want %q", response, format, err, problem)
			}
			if format == "json" && !json.Valid([]byte(out)) {
				t.Errorf("JSON output must stay whole: %q", out)
			}
		}
	}
}

func TestITKnowledgeDraftOutlastsTheDefaultTimeout(t *testing.T) {
	for _, action := range findDomain("itmanagement").Actions {
		if action.Group == "knowledge" && (action.minimumTimeout > 2*time.Minute) != (action.Name == "draft") {
			t.Errorf("%s has minimum timeout %s", action.Name, action.minimumTimeout)
		}
	}
}

func TestITKnowledgeRejectsBadInputBeforeARequest(t *testing.T) {
	for name, args := range map[string][]string{
		"confirm without version": {"draft", itGuideIncident, "--max-credits", "5", "--confirm"},
		"confirm without price":   {"draft", itGuideIncident, "--draft-version", itGuideVersion, "--confirm"},
		"negative price":          {"draft", itGuideIncident, "--draft-version", itGuideVersion, "--max-credits", "-1", "--confirm"},
		"publish unconfirmed":     {"publish", itGuideIncident, "--review-version", itGuideVersion},
		"publish not true":        {"publish", itGuideIncident, "--review-version", itGuideVersion, "--confirm=false"},
		"publish without version": {"publish", itGuideIncident, "--confirm"},
		"accept unconfirmed":      {"accept-change", itGuideIncident, "--review-version", itGuideVersion},
		"dismiss empty version":   {"dismiss-change", itGuideIncident, "--review-version", emptyUUIDValue, "--confirm"},
		"unknown kind":            {"show", "resource", itGuideIncident},
		"not a GUID":              {"review", "tomcat"},
		"extra argument":          {"services", "tomcat"},
	} {
		t.Run(name, func(t *testing.T) {
			_, requests, err := runITGuide(t, "table", 200, `{}`, args...)
			if err == nil || len(requests) != 0 {
				t.Fatalf("error = %v, requests = %v; want an error and no request", err, requests)
			}
		})
	}
}

func TestITKnowledgeReviewShowsEverythingToDecideOn(t *testing.T) {
	article := `,"articleGuid":"` + itGuideArticle + `","title":"Tomcat stops","reviewVersion":"` + itGuideVersion + `",
	 "html":"<h2>By hand</h2><ol><li>Open &lt;services&gt;</li><li>See <a class=\"x\" href=\"https://example.com/a\">the guide</a></li></ol>",
	 "guide":{"steps":[{"text":"Open services","os":"any","tested":true},{"text":"See the guide","os":"any","tested":false}]}`
	decide := itGuideIncident + " --review-version " + itGuideVersion + " --confirm"

	out, requests, err := runITGuide(t, "table", 200, itGuideAnswer("Draft", article), "review", itGuideIncident)
	if err != nil || !reflect.DeepEqual(requests, []string{"GET " + itGuideRoute + "/incidents/" + itGuideIncident}) {
		t.Fatalf("requests = %v, err = %v", requests, err)
	}
	assertITGuideText(t, out, "1. Open <services>", "2. See the guide (https://example.com/a)", "Not tested, 1 of 2 steps",
		"- See the guide [Not tested]", "Review version: "+itGuideVersion, "ut it knowledge publish "+decide)
	if strings.Contains(out, "accept-change") {
		t.Errorf("there is no change to accept:\n%s", out)
	}

	out, _, err = runITGuide(t, "table", 200, itGuideAnswer("ChangeSuggested", article+`,"editedByPerson":true,
	 "proposal":{"reason":"NewSources","title":"New title","html":"<p>New way</p>","guide":{"steps":[{"text":"New way","os":"linux"}]}}`), "review", itGuideIncident)
	if err != nil {
		t.Fatal(err)
	}
	assertITGuideText(t, out, "A person edited this text", "New title: New title", "New way [Linux; Not tested]",
		"ut it knowledge accept-change "+decide, "ut it knowledge dismiss-change "+decide)
	if strings.Contains(out, "knowledge publish") {
		t.Errorf("the change must be decided before the article is published:\n%s", out)
	}

	for status, want := range map[string]string{"Missing": "No article is written", "Unavailable": "You may not open this article"} {
		out, _, err = runITGuide(t, "table", 200, itGuideAnswer(status, ""), "review", itGuideIncident)
		if err != nil || !strings.Contains(out, want) || strings.Contains(out, "--confirm") {
			t.Errorf("%s: %q, %v", status, out, err)
		}
	}
}

func TestITKnowledgeDecisionsSendTheReviewedVersion(t *testing.T) {
	for name, decision := range map[string]string{"publish": "approve", "accept-change": "accept-change", "dismiss-change": "dismiss-change"} {
		_, requests, err := runITGuide(t, "table", 200, itGuideAnswer("Approved", ""), name, itGuideIncident, "--review-version", itGuideVersion, "--confirm")
		want := "POST " + itGuideRoute + "/incidents/" + itGuideIncident + `/decision {"confirmed":true,"decision":"` + decision + `","reviewVersion":"` + itGuideVersion + `"}`
		if err != nil || len(requests) != 1 || requests[0] != want {
			t.Errorf("%s: requests = %v, err = %v, want %s", name, requests, err, want)
		}
	}
}

func TestITKnowledgeExplainsRefusals(t *testing.T) {
	draft := []string{"draft", itGuideIncident, "--draft-version", itGuideVersion, "--max-credits", "5", "--confirm"}
	publish := []string{"publish", itGuideIncident, "--review-version", itGuideVersion, "--confirm"}
	for name, test := range map[string]struct {
		status int
		body   string
		args   []string
		want   string
	}{
		"not turned on":    {403, `{}`, []string{"services"}, "preview that may not be turned on"},
		"old server":       {404, `{}`, []string{"services"}, "does not have articles for IT services yet"},
		"unknown incident": {404, `{}`, []string{"show", "alert", itGuideIncident}, "nothing was found for this GUID"},
		"changed offer":    {409, `{"code":"it_service_guide_review_required"}`, draft, "nothing was drafted or charged"},
		"archived":         {409, `{"code":"it_service_guide_unavailable"}`, draft, "nothing was charged"},
		"changed article":  {409, `{"code":"it_service_guide_review_required"}`, publish, "nothing was decided"},
		"published before": {409, `{"code":"it_service_guide_unavailable"}`, publish, "already published"},
		"draft unknown":    {502, `{}`, draft, "not known whether the draft was written or charged"},
		"decision unknown": {500, `{}`, publish, "not known whether the decision was saved"},
	} {
		t.Run(name, func(t *testing.T) {
			out, requests, err := runITGuide(t, "table", test.status, test.body, test.args...)
			if err == nil || !strings.Contains(err.Error(), test.want) || out != "" || len(requests) != 1 {
				t.Fatalf("err = %v, want %q; output = %q, requests = %v", err, test.want, out, requests)
			}
		})
	}
}

func TestITGuidePlainHidesNothing(t *testing.T) {
	got := strings.Join(itGuidePlain(`<p>a  b<br>c &amp; d</p><ul><li>one<ol><li>two</li></ol></li></ul><pre>x
  y</pre><a data-href="https://safe.example" href='https://other.example'>link</a><img alt="a > b" src="data:image/png;base64,AAAA"><video src=clip.mp4></video><span style="display:none">hidden</span>`), "\n")
	assertITGuideText(t, got, "a b\nc & d", "- one", "  1. two", "x\n  y", "link (https://other.example)", "[img stored in the text]", "[video clip.mp4]", "hidden")
}
