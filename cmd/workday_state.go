package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/registry"
	"github.com/uteamup/cli/internal/security"
)

const (
	workdayFileMaxBytes = 100 * 1024 * 1024
	// The server keeps a proposal for ten minutes, so an older request is never continued.
	workdayIntentLifetime = 10 * time.Minute
	workdayStateLifetime  = 24 * time.Hour
	workdayStateMaximum   = 50
)

// workdayIntent links a proposal to its request GUID, so nobody has to copy GUIDs between commands.
// It holds no sentence, file name or credential, and grants nothing: the server checks every step.
type workdayIntent struct {
	Actor, Company, Request, Fingerprint string
	Proposal, Order, Receipt             string
	CreatedAt                            time.Time
	ExpiresAt                            *time.Time
}

// workdayActor tells sessions apart without storing who they are.
func workdayActor(token *auth.TokenData) string {
	who := token.Email
	if who == "" || !token.IsUserSession() {
		who = token.AccessToken
	}
	return workdayHash(token.APIOrigin, token.AuthMethod, strings.ToLower(token.Profile), who)
}

func workdayHash(parts ...string) string {
	data, _ := json.Marshal(parts)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func workdayStatePath() (string, error) {
	dir, err := config.Dir()
	return filepath.Join(dir, "workday.json"), err
}

// loadIntents returns this session's recent requests. Another session's entries are never used.
func (r *workdayRun) loadIntents() ([]workdayIntent, error) {
	path, err := workdayStatePath()
	if err != nil {
		return nil, err
	}
	data, err := security.ReadPrivateFile(path, security.MaximumConfigFileBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var all, mine []workdayIntent
	if json.Unmarshal(data, &all) != nil {
		return nil, fmt.Errorf("%s is damaged. Remove it and prepare the change again", path)
	}
	for _, i := range all {
		if i.Actor == r.actor && time.Since(i.CreatedAt) < workdayStateLifetime {
			mine = append(mine, i)
		}
	}
	return mine, nil
}

// saveIntent replaces the entry for the same request, or removes it when keep is false.
func (r *workdayRun) saveIntent(intent workdayIntent, keep bool) error {
	path, err := workdayStatePath()
	if err != nil {
		return err
	}
	all, err := r.loadIntents()
	if err != nil {
		return err
	}
	next := []workdayIntent{}
	for _, i := range all {
		if i.Request != intent.Request {
			next = append(next, i)
		}
	}
	if keep {
		next = append(next, intent)
	}
	if len(next) > workdayStateMaximum {
		next = next[len(next)-workdayStateMaximum:]
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return security.WriteFile(path, data)
}

func (r *workdayRun) beginIntent(op string, body map[string]any, files []workdayFile, request string) (workdayIntent, error) {
	content, err := json.Marshal(body)
	if err != nil {
		return workdayIntent{}, err
	}
	parts := []string{op, r.company, string(content)}
	for _, f := range files {
		parts = append(parts, f.hash)
	}
	fingerprint := workdayHash(parts...)
	if request == "" {
		all, err := r.loadIntents()
		if err != nil {
			return workdayIntent{}, err
		}
		for _, i := range all {
			if i.Fingerprint == fingerprint && i.Receipt == "" && time.Since(i.CreatedAt) < workdayIntentLifetime && !workdayExpired(i.ExpiresAt) {
				return i, nil
			}
		}
		if request = r.carry; request == "" {
			if request, err = registry.NewRequestGUID(); err != nil {
				return workdayIntent{}, err
			}
		}
	}
	intent := workdayIntent{Actor: r.actor, Company: r.company, Request: strings.ToLower(request), Fingerprint: fingerprint, CreatedAt: time.Now().UTC()}
	if err := r.saveIntent(intent, true); err != nil {
		return intent, fmt.Errorf("nothing was sent, because the request could not be saved on this computer: %w", err)
	}
	return intent, nil
}

// recordIntent keeps what a later command needs and forgets a request that can no longer lead anywhere.
func (r *workdayRun) recordIntent(intent workdayIntent, result workdayResult) error {
	keep := true
	switch result.Code {
	case "pending", "approved":
		if result.reviewable() {
			intent.Proposal, intent.Order, intent.ExpiresAt = strings.ToLower(result.ProposalGuid), result.Order.Number, result.ExpiresAtUtc
		}
	case "applied":
		intent.Receipt, intent.Order = result.Receipt.ReceiptNumber, result.Receipt.Order.Number
	case "missing", "denied":
		// Uploads made for this request are reused once the person has fixed what is missing.
	default:
		keep = false
	}
	if intent.Actor == "" {
		intent.Actor, intent.CreatedAt = r.actor, time.Now().UTC()
	}
	if err := r.saveIntent(intent, keep); err != nil {
		// The server already answered. Do not turn that answer into a failure.
		fmt.Fprintln(r.cmd.ErrOrStderr(), "Warning: this computer could not remember the change:", security.SafeText(err.Error()))
	}
	return nil
}

// findIntent picks the change to apply by proposal, work order number, or because it is the only one waiting.
func (r *workdayRun) findIntent(target string) (workdayIntent, error) {
	all, err := r.loadIntents()
	if err != nil {
		return workdayIntent{}, err
	}
	var found []workdayIntent
	for _, i := range all {
		if i.Proposal == "" {
			continue
		}
		if strings.EqualFold(i.Proposal, target) {
			return i, nil // also after it was saved: the server returns the original receipt
		}
		if i.Receipt == "" && !workdayExpired(i.ExpiresAt) && (target == "" || strings.EqualFold(i.Order, target)) {
			found = append(found, i)
		}
	}
	if len(found) == 0 {
		return workdayIntent{}, errors.New("no change is waiting here. Prepare one with ut upmate preview")
	}
	index := 0
	if len(found) > 1 {
		labels := make([]string, len(found))
		for n, i := range found {
			labels[n] = fmt.Sprintf("%s  prepared %s  %s", plainTableText(i.Order), i.CreatedAt.Local().Format("15:04:05"), i.Proposal)
		}
		if index, err = r.pick("Which change?", labels, "name the proposal"); err != nil {
			return workdayIntent{}, err
		}
	}
	return found[index], nil
}

func (r *workdayRun) receiptCompany(number string) string {
	all, err := r.loadIntents()
	if err != nil {
		return ""
	}
	for _, i := range all {
		if i.Receipt == number {
			return i.Company
		}
	}
	return ""
}

func workdayExpired(at *time.Time) bool { return at != nil && !time.Now().Before(*at) }

type workdayFile struct{ path, hash string }

// readWorkdayFiles checks every file before the first request.
func readWorkdayFiles(paths []string) ([]workdayFile, error) {
	var files []workdayFile
	seen := map[string]bool{}
	for _, path := range paths {
		name := plainTableText(filepath.Base(path))
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		file, err := security.OpenRegular(absolute, workdayFileMaxBytes)
		if err != nil {
			return nil, fmt.Errorf("%s: cannot be read as a file of at most 100 MB: %w", name, err)
		}
		sum := sha256.New()
		size, err := io.Copy(sum, file)
		_ = file.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		hash := hex.EncodeToString(sum.Sum(nil))
		if size == 0 || seen[hash] {
			return nil, fmt.Errorf("%s: the file is empty or attached twice", name)
		}
		seen[hash] = true
		files = append(files, workdayFile{path: absolute, hash: hash})
	}
	return files, nil
}

// upload stores evidence in Documents. The key follows the request and the content, so a repeated command
// gets the same documents back.
func (r *workdayRun) upload(files []workdayFile, request string) ([]string, error) {
	var ids []string
	for _, f := range files {
		k := workdayHash("workday-upload", r.company, request, f.hash)
		key := fmt.Sprintf("%s-%s-4%s-8%s-%s", k[:8], k[8:12], k[13:16], k[17:20], k[20:32])
		data, err := r.api.CallRESTUploadForm(r.cmd.Context(), http.MethodPost, "/api/document/upload", "file", f.path,
			nil, map[string]string{"Idempotency-Key": key}, "upmate.upload")
		if err != nil {
			return nil, fmt.Errorf("%s was not uploaded and nothing was saved on the work order. Run the same command again to continue: %w",
				plainTableText(filepath.Base(f.path)), err)
		}
		var document struct{ GUID string }
		if json.Unmarshal(data, &document) != nil || !validPublicGUID(document.GUID) {
			return nil, errors.New("the upload returned no document. Nothing was saved on the work order")
		}
		ids = append(ids, strings.ToLower(document.GUID))
	}
	return ids, nil
}
