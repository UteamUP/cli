package aiprice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestConfirmRefusesAPipeWithoutYes(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	_, _ = io.WriteString(writer, "y\n")
	_ = writer.Close()
	if err := Confirm(reader, io.Discard, false, Quote{Credits: 5}); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("Confirm() = %v", err)
	}
	if err := Confirm(reader, io.Discard, true, Quote{Credits: 5}); err != nil {
		t.Fatalf("Confirm(yes) = %v", err)
	}
}

func TestReviewAcceptsNormalAnswers(t *testing.T) {
	for _, body := range []string{`{}`, `[]`, `"text"`, `{"isSuccess":true,"error":"","quotaBlockedReason":null}`, `{"status":"queued"}`, `{"success":true,"errorMessage":"one photo was skipped"}`} {
		if quote, err := Review(json.RawMessage(body)); quote != nil || err != nil {
			t.Errorf("Review(%s) = %v, %v", body, quote, err)
		}
	}
}

func TestTimeoutSaysCreditsMayHaveBeenUsed(t *testing.T) {
	_, err := ReviewError(context.DeadlineExceeded)
	var failure *Error
	if !errors.As(err, &failure) || !strings.Contains(err.Error(), "ut ai balance") {
		t.Fatalf("ReviewError() = %v", err)
	}
}

func TestAnnotateKeepsTheExitCode(t *testing.T) {
	var failure *Error
	if err := Annotate("photo", notRun("blocked")); !errors.As(err, &failure) || err.Error() != "photo: blocked" {
		t.Fatalf("Annotate() = %v", err)
	}
	if err := Annotate("photo", errors.New("disk")); errors.As(err, &failure) {
		t.Fatal("a local error must not use the AI exit code")
	}
}
