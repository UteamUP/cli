package registry

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/client"
)

const (
	accountingRecord   = "8ec480af-590b-4415-9f6d-826c50233ffc"
	accountingRevision = "b5d58021-8a76-4911-88e3-b5c103f8a907"
)

func TestAccountingLinkReadsUseTheExactRoutes(t *testing.T) {
	for _, kind := range []string{"purchaseOrder", "supplierInvoice", "stockItem"} {
		for _, name := range []string{"show", "status"} {
			req, err := runRegisteredDomainCommand(t, "accounting-link", name, kind, accountingRecord)
			if err != nil || len(req) != 1 || req[0].method != "GET" || len(req[0].query) != 0 || len(req[0].body) != 0 ||
				req[0].path != "/api/accounting-links/"+kind+"/"+accountingRecord {
				t.Fatalf("%s %s: %+v, %v", name, kind, req, err)
			}
		}
		number := "PO/10 42#A&b=%"
		req, err := runRegisteredDomainCommand(t, "accounting-link", "find", kind, number)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/accounting-links/"+kind ||
			len(req[0].query) != 1 || strings.Join(req[0].query["externalNumber"], "|") != number {
			t.Fatalf("find %s: %+v, %v", kind, req, err)
		}
	}
}

func TestAccountingLinkRetrySendsOnlyTheRevisionOnce(t *testing.T) {
	var calls atomic.Int32
	status, reply := http.StatusOK, `{"status":"queued"}`
	api := projectTransportClient(t, "apikey", client.RetryOptions{MaxRetries: 3, BaseDelay: time.Millisecond}, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != "/api/accounting-links/purchaseOrder/"+accountingRecord+"/retry" ||
			r.URL.RawQuery != "" || string(body) != `{"revision":"`+accountingRevision+`"}` {
			t.Errorf("unexpected request: %s %s %s", r.Method, r.URL, body)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	})
	args := []string{"retry", "purchaseOrder", accountingRecord, "--revision", accountingRevision, "--confirm"}
	if err := executeProjectTransport(t, api, "accounting-link", args); err != nil || calls.Load() != 1 {
		t.Fatalf("retry: calls=%d err=%v", calls.Load(), err)
	}
	for _, test := range []struct {
		status      int
		reply, want string
	}{
		{200, `{"status":"conflict","errorCode":"source_changed"}`, "source_changed"},
		{200, ``, "read the status"},
		{409, `{"code":"accounting_review_required"}`, "409"},
		{503, `{}`, "503"},
	} {
		calls.Store(0)
		status, reply = test.status, test.reply
		err := executeProjectTransport(t, api, "accounting-link", args)
		if err == nil || !strings.Contains(err.Error(), test.want) || calls.Load() != 1 {
			t.Errorf("%d %s: calls=%d err=%v", test.status, test.reply, calls.Load(), err)
		}
	}
}

func TestAccountingLinkRefusesUnsafeInputBeforeTheNetwork(t *testing.T) {
	for _, args := range [][]string{
		{"show", "salesOrder", accountingRecord},
		{"show", "purchaseOrder", "42"},
		{"status", "purchaseOrder", emptyUUIDValue},
		{"show", "purchaseOrder", accountingRecord, "extra"},
		{"find", "../purchaseOrder", "1"},
		{"find", "purchaseOrder"},
		{"retry", "purchaseOrder", accountingRecord, "--confirm"},
		{"retry", "purchaseOrder", accountingRecord, "--revision", accountingRevision},
		{"retry", "purchaseOrder", accountingRecord, "--revision", accountingRevision, "--confirm=false"},
		{"retry", "purchaseOrder", accountingRecord, "--revision", emptyUUIDValue, "--confirm"},
	} {
		if req, err := runRegisteredDomainCommand(t, "accounting-link", args...); err == nil || len(req) != 0 {
			t.Errorf("%v: requests=%d err=%v", args, len(req), err)
		}
	}
}

func TestAccountingLinkNeverOffersRequestOrApprove(t *testing.T) {
	for _, action := range findDomain("accounting-link").Actions {
		if action.Name != "show" && action.Name != "status" && action.Name != "find" && action.Name != "retry" {
			t.Errorf("unexpected action %s", action.Name)
		}
		if action.Name != "retry" && action.HTTPMethod != "GET" {
			t.Errorf("%s must only read", action.Name)
		}
	}
}

func TestAccountingLinkReportsAMissingLinkAsNull(t *testing.T) {
	result, err := accountingLinkResult(Action{Name: "show"}, nil)
	if err != nil || string(result) != "null" {
		t.Fatalf("got %q, %v", result, err)
	}
}
