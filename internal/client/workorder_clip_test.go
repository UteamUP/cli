package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/logging"
)

// Structural metadata only. No camera or actual recording is needed.
func clipFixture(duration uint32, extraTrack bool) []byte {
	box := func(name string, payload ...[]byte) []byte {
		v := make([]byte, 8)
		copy(v[4:], name)
		for _, b := range payload {
			v = append(v, b...)
		}
		binary.BigEndian.PutUint32(v, uint32(len(v)))
		return v
	}
	clock := make([]byte, 20)
	binary.BigEndian.PutUint32(clock[12:], 1000)
	binary.BigEndian.PutUint32(clock[16:], duration)
	video := append(make([]byte, 8), []byte("vide")...)
	table := box("stbl", box("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, box("avc1")))
	track := box("trak", box("mdia", box("mdhd", clock), box("hdlr", video), box("minf", table)))
	if extraTrack {
		track = append(track, bytes.Replace(track, []byte("vide"), []byte("soun"), 1)...)
	}
	file := box("ftyp", []byte("isom"))
	file = append(file, box("moov", box("mvhd", clock), track)...)
	return append(file, box("mdat", []byte{1, 2, 3})...)
}

func TestClipRejectsAudioOversizeAndTruncationBeforeTransfer(t *testing.T) {
	data := clipFixture(10000, false)
	if err := checkSilentClip(data); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, clipFixture(10001, false), clipFixture(100, true), data[:len(data)-1],
		bytes.Replace(data, []byte("vide"), []byte("soun"), 1),
		bytes.Replace(data, []byte("avc1"), []byte("mp4a"), 1),
		bytes.Replace(data, []byte("moov"), []byte("free"), 1)} {
		if checkSilentClip(bad) == nil {
			t.Fatal("unexpected media accepted")
		}
	}
}

func TestClipOneAttemptBindsTheReviewedFileAndWithholdsFailures(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	data := clipFixture(1200, false)
	path := filepath.Join(home, "local-only.mp4")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	tenant := "be900a10-3d32-4ab4-bd2d-6619f3438bb4"
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	payload := map[string]any{"tenantGuid": tenant, "confirmed": true, "sourceSha256": digest}
	var attempts atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := attempts.Add(1)
		actual, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(actual, data) || r.ContentLength != int64(len(data)) || r.Method != "POST" ||
			r.URL.RequestURI() != clipRoot+"prepare" || r.Header.Get("Content-Type") != "video/mp4" ||
			r.Header.Get("X-Tenant-Guid") != tenant || r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.Header.Get("Authorization") == "" {
			t.Error("wrong transport")
		}
		header, err := base64.StdEncoding.DecodeString(r.Header.Get("X-UteamUP-Clip"))
		var obj map[string]any
		if err != nil || json.Unmarshal(header, &obj) != nil || obj["sourceSha256"] != digest || bytes.Contains(header, []byte("local-only")) {
			t.Error("capture header mismatch")
		}
		if count == 1 {
			w.Header().Set("Location", "/must-not-replay")
			w.WriteHeader(307)
		} else {
			w.WriteHeader(503)
		}
		_, _ = io.WriteString(w, "private failure")
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: tenant}); err != nil {
		t.Fatal(err)
	}
	api := NewAPIClient(server.URL, time.Second, true, RetryOptions{MaxRetries: 2}, logging.New(logging.LevelError))
	send := func() error {
		_, err := api.CallWorkorderClipStep(context.Background(), clipRoot+"prepare", payload, path)
		return err
	}
	for i := int32(1); i <= 2; i++ {
		if err := send(); err == nil || strings.Contains(err.Error(), "private failure") || attempts.Load() != i {
			t.Fatal("failure leaked or retried", err)
		}
	}
	payload["sourceSha256"] = strings.Repeat("f", 64)
	if send() == nil {
		t.Fatal("wrong source digest accepted")
	}
	payload["sourceSha256"] = digest
	payload["tenantGuid"] = "1f013a85-f30f-4286-927b-e009ce94a723"
	if send() == nil || attempts.Load() != 2 {
		t.Fatal("wrong tenant or digest sent")
	}
}

func TestClipLinkedRequiresExactVersionObservationAndBothLinks(t *testing.T) {
	id := "be900a10-3d32-4ab4-bd2d-6619f3438bb4"
	when := "2026-02-01T00:00:00Z"
	capture := map[string]any{"capturedAtUtc": when, "wasRunning": false, "assetGuid": id, "workorderGuid": id, "operationGuid": id}
	payload := map[string]any{"request": capture, "documentGuid": id, "documentVersionGuid": id}
	row := map[string]any{"state": "Uploaded", "maturity": "Preview", "capturedAtUtc": when, "wasRunning": false, "assetGuid": id,
		"workorderGuid": id, "operationGuid": id, "documentGuid": id, "documentVersionGuid": id, "durationMs": 10000, "url": "forbidden"}
	read := func(step string) error {
		encoded, _ := json.Marshal(row)
		out, err := confirmedClipReceipt(clipRoot+step, capture, payload, encoded)
		if bytes.Contains(out, []byte("forbidden")) {
			t.Fatal("unknown fields escaped")
		}
		return err
	}
	if read("receipt") != nil || read("attach") == nil {
		t.Fatal("incorrect upload state")
	}
	row["state"] = "Linked"
	row["clipGuid"] = id
	row["assetLinkGuid"] = id
	if read("attach") == nil {
		t.Fatal("missing work order link")
	}
	row["workorderLinkGuid"] = id
	if err := read("attach"); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"assetGuid": nil, "wasRunning": true, "durationMs": 10001, "capturedAtUtc": "2026-02-01T00:00:01Z", "documentVersionGuid": "1f013a85-f30f-4286-927b-e009ce94a723"} {
		saved := row[k]
		row[k] = v
		if read("attach") == nil {
			t.Fatalf("accepted wrong %s", k)
		}
		row[k] = saved
	}
}
