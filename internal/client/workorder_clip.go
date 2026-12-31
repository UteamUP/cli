package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/auth"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const clipRoot = "/api/v1/workorder-clips/"
const checkClipReceipt = "check camera clip-receipt using the original capture file before another attempt"

var clipGUID = regexp.MustCompile("(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func clipID(value any) bool {
	s, _ := value.(string)
	return clipGUID.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}

// CallWorkorderClipStep sends one request to the tenant's current endpoint. Do not
// follow redirects, retry with another route, log headers or echo a rejected body.
func (c *APIClient) CallWorkorderClipStep(ctx context.Context, path string, payload map[string]any, filePath string) (json.RawMessage, error) {
	capture := payload
	switch path {
	case clipRoot + "prepare":
		if filePath == "" {
			return nil, errors.New("missing silent MP4")
		}
	case clipRoot + "attach":
		capture, _ = payload["request"].(map[string]any)
		if payload["confirmed"] != true || !clipID(payload["documentGuid"]) || !clipID(payload["documentVersionGuid"]) {
			return nil, errors.New("confirm the exact document and version")
		}
	case clipRoot + "receipt":
	default:
		return nil, errors.New("unknown clip operation")
	}
	if capture["confirmed"] != true || (path != clipRoot+"prepare" && filePath != "") {
		return nil, errors.New("invalid clip operation")
	}
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil || token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}
	if err := ensureRESTTokenAllowed(token, path); err != nil {
		return nil, err
	}
	tenant, _ := capture["tenantGuid"].(string)
	if !clipID(tenant) || !strings.EqualFold(tenant, c.tenantGUID(token)) {
		return nil, errors.New("choose the original capture tenant")
	}
	body, err := json.Marshal(payload)
	if err != nil || len(body) > 1536 {
		return nil, errors.New("invalid capture record")
	}
	header := ""
	contentType := "application/json"
	if path == clipRoot+"prepare" {
		header = base64.StdEncoding.EncodeToString(body)
		contentType = "video/mp4"
		body, err = security.ReadFile(filePath, 24<<20)
		if err != nil {
			return nil, errors.New("expected a regular MP4 file of at most 24 MiB")
		}
		if err = checkSilentClip(body); err != nil {
			return nil, err
		}
		sum := sha256.Sum256(body)
		if hex.EncodeToString(sum[:]) != capture["sourceSha256"] {
			return nil, errors.New("sourceSha256 does not match the reviewed file")
		}
	}
	target, err := c.resolveRequestTarget(ctx, token, path)
	if err != nil {
		return nil, err
	}
	if target.tenantGUID != "" && !strings.EqualFold(tenant, target.tenantGUID) {
		return nil, errors.New("target tenant changed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, security.JoinAPIEndpoint(target.baseURL, path), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot prepare the clip request")
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("X-Tenant-Guid", tenant)
	req.Header.Set("Cache-Control", "no-store")
	if header != "" {
		req.Header.Set("X-UteamUP-Clip", header)
	}
	httpClient := c.httpClientForOrigin(target.origin)
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := httpClient.Do(req)
	if err != nil {
		return nil, errors.New(checkClipReceipt)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, clierrors.NewAPIError(response.StatusCode, http.StatusText(response.StatusCode), checkClipReceipt)
	}
	data, err := security.ReadLimit(response.Body, 4096)
	if err != nil {
		return nil, errors.New(checkClipReceipt)
	}
	return confirmedClipReceipt(path, capture, payload, data)
}

func confirmedClipReceipt(path string, capture, payload map[string]any, data []byte) (json.RawMessage, error) {
	var row map[string]any
	incomplete := errors.New(checkClipReceipt)
	if json.Unmarshal(data, &row) != nil || row["maturity"] != "Preview" {
		return nil, incomplete
	}
	matches := func(field string, source map[string]any) bool {
		actual, _ := row[field].(string)
		expected, _ := source[field].(string)
		return clipID(actual) && strings.EqualFold(expected, actual)
	}
	if !matches("operationGuid", capture) || !matches("workorderGuid", capture) || !matches("assetGuid", capture) ||
		!clipID(row["documentGuid"]) || !clipID(row["documentVersionGuid"]) {
		return nil, incomplete
	}
	when, _ := capture["capturedAtUtc"].(string)
	actual, _ := row["capturedAtUtc"].(string)
	expectedTime, aErr := time.Parse(time.RFC3339Nano, when)
	actualTime, bErr := time.Parse(time.RFC3339Nano, actual)
	ms, _ := row["durationMs"].(float64)
	running, ok := row["wasRunning"].(bool)
	if aErr != nil || bErr != nil || !expectedTime.Equal(actualTime) || ms < 1 || ms > 10000 || ms != float64(int(ms)) || !ok || running != capture["wasRunning"] {
		return nil, incomplete
	}
	if path == clipRoot+"attach" && (!matches("documentGuid", payload) || !matches("documentVersionGuid", payload) || row["state"] != "Linked") {
		return nil, incomplete
	}
	result := map[string]any{}
	for _, field := range []string{"maturity", "state", "operationGuid", "workorderGuid", "assetGuid", "capturedAtUtc", "wasRunning", "durationMs", "documentGuid", "documentVersionGuid"} {
		result[field] = row[field]
	}
	for _, field := range []string{"clipGuid", "workorderLinkGuid", "assetLinkGuid"} {
		switch row["state"] {
		case "Linked":
			if !clipID(row[field]) {
				return nil, incomplete
			}
			result[field] = row[field]
		case "Uploaded":
			if row[field] != nil {
				return nil, incomplete
			}
		default:
			return nil, incomplete
		}
	}
	return json.Marshal(result)
}
