package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/auth"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	videoChecklistRoot = "/api/listgeneration/video/"
	// The server analyses for up to 90 seconds after receiving and scanning the file.
	videoChecklistTimeout  = 5 * time.Minute
	videoChecklistMaxReply = 256 << 10
)

// VideoChecklistSession pins one login, company and API origin, so a tenant or user
// switch in another process cannot come between the price and the upload.
type VideoChecklistSession struct {
	api    *APIClient
	token  *auth.TokenData
	target requestTarget
	tenant string
}

// StartVideoChecklist resolves the selected company once without sending any media.
func (c *APIClient) StartVideoChecklist(ctx context.Context) (*VideoChecklistSession, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil || token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}
	if err := ensureRESTTokenAllowed(token, videoChecklistRoot); err != nil {
		return nil, err
	}
	target, err := c.resolveRequestTarget(ctx, token, videoChecklistRoot)
	if err != nil {
		return nil, err
	}
	tenant := c.tenantGUID(token)
	if tenant == "" {
		tenant = target.tenantGUID
	}
	if !clipID(tenant) || (target.tenantGUID != "" && !strings.EqualFold(tenant, target.tenantGUID)) {
		return nil, errors.New("choose a company before using video checklists")
	}
	return &VideoChecklistSession{api: c, token: token, target: target, tenant: tenant}, nil
}

// Tenant is the company that every request in this session belongs to.
func (s *VideoChecklistSession) Tenant() string { return s.tenant }

// Price reads the current credit ceiling and limits.
func (s *VideoChecklistSession) Price(ctx context.Context) (json.RawMessage, error) {
	return s.send(ctx, http.MethodGet, "price", "", nil)
}

// Read returns the caller's own draft. It never starts an analysis.
func (s *VideoChecklistSession) Read(ctx context.Context, draftGUID string) (json.RawMessage, error) {
	if !clipID(draftGUID) {
		return nil, errors.New("invalid draft GUID")
	}
	return s.send(ctx, http.MethodGet, draftGUID, "", nil)
}

// Draft uploads the exact bytes once. The caller must already hold explicit consent.
// The local file name is private and is replaced by a neutral one.
func (s *VideoChecklistSession) Draft(ctx context.Context, video []byte, contentType string, maximumCredits int) (json.RawMessage, error) {
	name := map[string]string{"video/mp4": "recording.mp4", "video/quicktime": "recording.mov"}[contentType]
	if name == "" || len(video) == 0 || maximumCredits < 0 {
		return nil, errors.New("invalid video upload")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
	header.Set("Content-Type", contentType)
	part, err := form.CreatePart(header)
	if err == nil {
		_, err = part.Write(video)
	}
	if err == nil {
		err = form.WriteField("maximumCredits", strconv.Itoa(maximumCredits))
	}
	if err == nil {
		err = form.WriteField("privacyConfirmed", "true")
	}
	if err == nil {
		err = form.Close()
	}
	if err != nil {
		return nil, errors.New("cannot prepare the video upload")
	}
	return s.send(ctx, http.MethodPost, "draft", form.FormDataContentType(), body.Bytes())
}

// send makes one attempt. It does not follow redirects, retry, log or echo a rejected body,
// and it does not file automatic error reports, because the exchange is private.
func (s *VideoChecklistSession) send(ctx context.Context, method, path, contentType string, body []byte) (json.RawMessage, error) {
	upload := method == http.MethodPost
	request, err := http.NewRequestWithContext(ctx, method, security.JoinAPIEndpoint(s.target.baseURL, videoChecklistRoot+path), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot prepare the video checklist request")
	}
	request.GetBody = nil
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	request.Header.Set("Authorization", "Bearer "+s.token.AccessToken)
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	request.Header.Set("X-Tenant-Guid", s.tenant)
	request.Header.Set("Cache-Control", "no-store")
	httpClient := s.api.httpClientForOrigin(s.target.origin)
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if upload {
		httpClient.Timeout = videoChecklistTimeout
	}
	uncertain := errors.New("no confirmed reply from UteamUP")
	if upload {
		uncertain = errors.New("no confirmed reply, so the draft may exist. Run the same command with the unchanged file to recover it without a second charge")
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return nil, uncertain
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		hint := "request not completed"
		switch response.StatusCode {
		case http.StatusBadRequest:
			hint = "the request was rejected as invalid"
		case http.StatusUnauthorized:
			hint = "sign in again"
		case http.StatusForbidden:
			hint = "you need AI.Use and either Checklist.Create or TaskList.Create, with AI Assistant and Task Lists enabled for this company"
		case http.StatusNotFound:
			hint = "no such draft for this user in this company, or the feature is not available yet"
		case http.StatusConflict:
			hint = "the price is not available right now"
		case http.StatusRequestEntityTooLarge:
			hint = "the recording is too large"
		default:
			if upload && response.StatusCode >= http.StatusInternalServerError {
				hint = uncertain.Error()
			}
		}
		return nil, clierrors.NewAPIError(response.StatusCode, http.StatusText(response.StatusCode), hint)
	}
	data, err := security.ReadLimit(response.Body, videoChecklistMaxReply)
	if err != nil {
		return nil, uncertain
	}
	return data, nil
}
