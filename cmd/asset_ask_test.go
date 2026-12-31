package cmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

const (
	askAsset  = "3f2a9c1e-5b7d-4e8f-9a0b-1c2d3e4f5a6b"
	askManual = "7c1d2e3f-5b7d-4e8f-9a0b-1c2d3e4f5a6b"
	askPNG    = "\x89PNG\r\n\x1a\nscreen"
)

const askFound = `{"assetGuid":"` + askAsset + `","answer":"E-21 Low pressure\nWARNING: isolate power\u001b[2J [S1]",
"citations":[{"sourceId":"S1","sourceType":"Document","sourceGuid":"` + askManual + `","title":"Pump manual","route":"/documents/x#page=14","excerpt":"E-21 Low pressure\nWARNING: isolate power\u001b[2J","pageNumber":14,"revisionNumber":3,"sourceUpdatedAtUtc":"2026-12-01T10:00:00Z","requiresVisualReview":true},
{"sourceId":"S2","sourceType":"Workorder","sourceGuid":"` + askManual + `","title":"Pump stop","route":"/workorders/x","excerpt":"Replaced seal","sourceUpdatedAtUtc":"2026-12-20T08:30:00.1234567"}],
"unreadManuals":[{"documentGuid":"` + askManual + `","title":"Drive","revisionNumber":2,"unreadPages":null,"estimatedCredits":null},{"documentGuid":"` + askManual + `","title":"Valve","revisionNumber":1,"unreadPages":12,"estimatedCredits":6}],
"detectedCode":"E-21","photoCredits":1,"summaryCredits":2,"creditsCharged":0}`

// runAssetAsk executes the command against a local server and returns every request body.
func runAssetAsk(t *testing.T, format string, status int, reply string, args ...string) (string, []map[string]any, error) {
	t.Helper()
	var bodies []map[string]any
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/asset/"+askAsset+"/ask/manual" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("body %q: %v", raw, err)
		}
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	})
	cmd := newAssetAskCmd(factory, &format)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), bodies, err
}

func TestAssetAskTextIsFreeAndShowsFullSources(t *testing.T) {
	for _, args := range [][]string{{askAsset, " E-21 "}, {askAsset, "-q", "E-21"}} {
		out, bodies, err := runAssetAsk(t, "table", 200, askFound, args...)
		if err != nil {
			t.Fatal(err)
		}
		if len(bodies) != 1 || len(bodies[0]) != 1 || bodies[0]["question"] != "E-21" {
			t.Fatalf("a free question must send only the question: %v", bodies)
		}
		for _, want := range []string{
			"[S1] Manual: Pump manual, page 14, version 3, 2026-12-01 10:00 UTC", "Check the original page",
			"  | E-21 Low pressure\n  | WARNING: isolate power\\u001b[2J\n", "[S2] Latest repair: Pump stop, 2026-12-20 08:30 UTC",
			"  | Replaced seal", "Drive, version 2: page count unknown, price needs measuring first",
			"Valve, version 1: 12 unread pages, about 6 AI credits to read", "Charged: 0 AI credits", "--summary-credits 2",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
		if strings.Contains(out, "\x1b") || strings.Contains(out, "Answer, quoted") {
			t.Errorf("unsafe or repeated text:\n%s", out)
		}
	}
}

func TestAssetAskShowsPrices(t *testing.T) {
	out, bodies, err := runAssetAsk(t, "table", 200, `{"assetGuid":"`+askAsset+`","citations":[],"photoCredits":1,"summaryCredits":2,"creditsCharged":0}`, askAsset)
	if err != nil || len(bodies) != 1 || bodies[0]["question"] != "" || len(bodies[0]) != 1 {
		t.Fatalf("err = %v, bodies = %v", err, bodies)
	}
	if !strings.Contains(out, "Text search: free") || !strings.Contains(out, "photo: 1 AI credit (") || !strings.Contains(out, "answer: 2 AI credits (") {
		t.Fatalf("prices:\n%s", out)
	}
}

func TestAssetAskPhotoNeedsConfirmedPrice(t *testing.T) {
	photo := writeTestImage(t, t.TempDir(), "screen.png", []byte(askPNG))
	_, bodies, err := runAssetAsk(t, "table", 200, `{"assetGuid":"`+askAsset+`","citations":[],"photoCredits":1,"summaryCredits":2,"creditsCharged":0}`, askAsset, "--photo", photo)
	if err == nil || !strings.Contains(err.Error(), "--photo-credits 1") {
		t.Fatalf("err = %v", err)
	}
	if len(bodies) != 1 || bodies[0]["photoBase64"] != nil || bodies[0]["expectedPhotoCredits"] != nil {
		t.Fatalf("photo left the machine without a confirmed price: %v", bodies)
	}

	out, bodies, err := runAssetAsk(t, "table", 200, strings.Replace(askFound, `"creditsCharged":0`, `"creditsCharged":1`, 1), askAsset, "--photo", photo, "--photo-credits", "1")
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 || bodies[0]["photoBase64"] != base64.StdEncoding.EncodeToString([]byte(askPNG)) || bodies[0]["expectedPhotoCredits"] != float64(1) || bodies[0]["expectedSummaryCredits"] != nil {
		t.Fatalf("bodies = %v", bodies)
	}
	if !strings.Contains(out, "Charged: 1 AI credit\n") || !strings.Contains(out, "ut asset ask "+askAsset+" E-21 --summary-credits 2") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestAssetAskDoesNotSuggestAnUnsafeCode(t *testing.T) {
	photo := writeTestImage(t, t.TempDir(), "screen.png", []byte(askPNG))
	reply := strings.Replace(askFound, `"detectedCode":"E-21"`, `"detectedCode":"E-21; rm -rf ~"`, 1)
	out, _, err := runAssetAsk(t, "table", 200, reply, askAsset, "--photo", photo, "--photo-credits", "1")
	if err != nil || strings.Contains(out, "Run: ut") {
		t.Fatalf("err = %v, output:\n%s", err, out)
	}
}

func TestAssetAskSummaryAndFailures(t *testing.T) {
	selected := strings.Replace(askFound, `"answer":"E-21 Low pressure\nWARNING: isolate power\u001b[2J [S1]"`, `"answer":"Check the inlet. [S1]"`, 1)
	out, bodies, err := runAssetAsk(t, "table", 200, selected, askAsset, "E-21", "--summary-credits", "2")
	if err != nil || bodies[0]["expectedSummaryCredits"] != float64(2) || bodies[0]["photoBase64"] != nil {
		t.Fatalf("err = %v, bodies = %v", err, bodies)
	}
	if !strings.Contains(out, "Answer, quoted from the source:\n  | Check the inlet. [S1]") || !strings.Contains(out, "WARNING: isolate power") {
		t.Fatalf("output:\n%s", out)
	}

	for field, want := range map[string]string{
		`"error":"summary_price_changed"`: "--summary-credits 2", `"error":"no_extract"`: "Read the sources",
		`"error":"refund_pending"`: "refund is not confirmed", `"quotaBlockedReason":"Exhausted"`: "not available (Exhausted)",
	} {
		reply := strings.Replace(askFound, `"detectedCode"`, field+`,"detectedCode"`, 1)
		out, _, err := runAssetAsk(t, "table", 200, reply, askAsset, "E-21", "--summary-credits", "9")
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(out, "page 14") {
			t.Errorf("%s: err = %v, output:\n%s", field, err, out)
		}
	}
}

func TestAssetAskRefusesUnsourcedOrForeignAnswers(t *testing.T) {
	for name, reply := range map[string]string{
		"no source":      `{"assetGuid":"` + askAsset + `","answer":"Open the valve","citations":[],"photoCredits":1,"summaryCredits":2}`,
		"other asset":    strings.Replace(askFound, askAsset, askManual, 1),
		"no prices":      `{"assetGuid":"` + askAsset + `","citations":[]}`,
		"no page":        strings.Replace(askFound, `"pageNumber":14,`, "", 1),
		"unknown source": strings.Replace(askFound, `"Workorder"`, `"Chat"`, 1),
		"not json":       `oops`,
	} {
		for _, format := range []string{"table", "json"} {
			out, _, err := runAssetAsk(t, format, 200, reply, askAsset, "E-21")
			if err == nil || !strings.Contains(err.Error(), "invalid answer") || out != "" {
				t.Errorf("%s/%s: err = %v, output = %q", name, format, err, out)
			}
		}
	}
	out, _, err := runAssetAsk(t, "table", 200, `{"assetGuid":"`+askAsset+`","citations":[],"photoCredits":1,"summaryCredits":2}`, askAsset, "E-99")
	if err != nil || !strings.Contains(out, "No match") {
		t.Fatalf("err = %v, output:\n%s", err, out)
	}
}

func TestAssetAskServerErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		args   []string
		want   string
	}{
		{404, []string{askAsset, "E-21"}, "asset not found"},
		{403, []string{askAsset, "E-21"}, "Asset.View and AI.Use"},
		{502, []string{askAsset, "E-21", "--summary-credits", "2"}, "may have been charged"},
	} {
		_, bodies, err := runAssetAsk(t, "table", tc.status, `{}`, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || len(bodies) != 1 {
			t.Errorf("%d: err = %v, requests = %d", tc.status, err, len(bodies))
		}
	}
}

func TestAssetAskRejectsBadInputWithoutARequest(t *testing.T) {
	dir := t.TempDir()
	png := writeTestImage(t, dir, "screen.png", []byte(askPNG))
	pdf := writeTestImage(t, dir, "screen.jpg", []byte("%PDF-1.7"))
	large := writeTestImage(t, dir, "large.png", append([]byte(askPNG), make([]byte, assetAskMaxPhotoBytes)...))
	for _, tc := range []struct {
		want string
		args []string
	}{
		{"non-empty GUID", []string{"42", "E-21"}},
		{"question is empty", []string{askAsset, " "}},
		{"at most 2000", []string{askAsset, strings.Repeat("a", 2001)}},
		{"question once", []string{askAsset, "E-21", "-q", "E-22"}},
		{"not both", []string{askAsset, "E-21", "--photo", png}},
		{"--photo needs a file", []string{askAsset, "--photo", ""}},
		{"needs --photo", []string{askAsset, "E-21", "--photo-credits", "1"}},
		{"needs a question", []string{askAsset, "--summary-credits", "2"}},
		{"read the photo first", []string{askAsset, "--photo", png, "--photo-credits", "1", "--summary-credits", "2"}},
		{"cannot be negative", []string{askAsset, "E-21", "--summary-credits=-1"}},
		{"not a JPEG", []string{askAsset, "--photo", pdf, "--photo-credits", "1"}},
		{"cannot read photo", []string{askAsset, "--photo", large, "--photo-credits", "1"}},
		{"cannot read photo", []string{askAsset, "--photo", filepath.Join(dir, "none.png")}},
	} {
		_, bodies, err := runAssetAsk(t, "table", 200, askFound, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || len(bodies) != 0 {
			t.Errorf("%q: err = %v, requests = %d", tc.want, err, len(bodies))
		}
	}
}

func TestAssetAskIsRegisteredOnce(t *testing.T) {
	count := 0
	for _, domain := range rootCmd.Commands() {
		if domain.Name() == "asset" {
			for _, action := range domain.Commands() {
				if action.Name() == "ask" {
					count++
				}
			}
		}
	}
	if count != 1 {
		t.Fatalf("asset ask registered %d times", count)
	}
}
