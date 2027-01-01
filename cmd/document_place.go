package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/registry"
	"github.com/uteamup/cli/internal/security"
)

const (
	placeSuggestionsPath = "/api/documentplacement/asset-suggestions"
	placeReadPath        = "/api/documentplacement/asset-read"
	placeReviewPath      = "/documents/pending"
	placePageSize        = 40
	placeMaxPages        = 25
	placeMaxCredits      = 10_000
	placeMaxBytes        = 25 * 1024 * 1024
	placeMaxOfficeBytes  = 15 * 1024 * 1024
)

// placeFileLimits holds the file types and sizes the placement list can show. Anything
// else would be stored without ever appearing for review, so it is not uploaded.
var placeFileLimits = map[string]int64{
	".pdf": placeMaxBytes, ".jpg": placeMaxBytes, ".jpeg": placeMaxBytes, ".png": placeMaxBytes, ".webp": placeMaxBytes,
	".docx": placeMaxOfficeBytes, ".xlsx": placeMaxOfficeBytes, ".csv": placeMaxOfficeBytes, ".txt": placeMaxOfficeBytes,
}

const (
	placePending       = "" // not decided yet; never printed
	placeWouldUpload   = "WouldUpload"
	placeUploaded      = "Uploaded"
	placeAlreadyStored = "AlreadyStored"
	placeSkipped       = "Skipped"
	placeFailed        = "Failed"
	placeUnknown       = "Unknown"
	placeNotSent       = "NotSent"
)

type placeFile struct {
	File         string           `json:"file"`
	Status       string           `json:"status"`
	Reason       string           `json:"reason,omitempty"`
	DocumentGUID string           `json:"documentGuid,omitempty"`
	Suggestion   *placeSuggestion `json:"suggestion,omitempty"`

	path, hash string
}

type placeSuggestion struct {
	DocumentGUID  string  `json:"documentGuid"`
	Version       int     `json:"version"`
	Outcome       string  `json:"outcome"`
	UsedFirstPage bool    `json:"usedFirstPage"`
	DuplicateOf   *string `json:"duplicateOf"`
	AssetGUID     *string `json:"assetGuid"`
	AssetName     *string `json:"assetName"`
	Evidence      []struct {
		Field  string `json:"field"`
		Origin string `json:"origin"`
		Page   *int   `json:"page"`
	} `json:"evidence"`
	DocumentType *string `json:"documentType"`
	ValidUntil   *string `json:"validUntil"`
	ReadState    string  `json:"readState"`
	ReadProblem  *string `json:"readProblem"`
	Candidates   []struct {
		AssetGUID string `json:"assetGuid"`
		AssetName string `json:"assetName"`
	} `json:"candidates"`
}

type placeList struct {
	HasMore        bool `json:"hasMore"`
	CanRead        bool `json:"canRead"`
	CreditsPerRead int  `json:"creditsPerRead"`
	Items          []struct {
		Suggestion placeSuggestion `json:"suggestion"`
	} `json:"items"`
}

type placeReadResult struct {
	Queued         int `json:"queued"`
	AlreadyQueued  int `json:"alreadyQueued"`
	AlreadyRead    int `json:"alreadyRead"`
	MaximumCredits int `json:"maximumCredits"`
}

type placeResult struct {
	Maturity       string           `json:"maturity"`
	DryRun         bool             `json:"dryRun"`
	Files          []*placeFile     `json:"files"`
	CanRead        bool             `json:"canRead"`
	CreditsPerRead int              `json:"creditsPerRead"`
	Read           *placeReadResult `json:"read,omitempty"`
	ReviewPath     string           `json:"reviewPath"`
}

type placeOptions struct {
	recursive, dryRun, read bool
	maxCredits              int
}

// addDocumentPlaceFolder lets the registry's `document place` also take a local folder.
// The --sources-file preview keeps its registry implementation.
func addDocumentPlaceFolder(document *cobra.Command, factory func() (*client.APIClient, error), format *string) {
	for _, place := range document.Commands() {
		if place.Name() != "place" {
			continue
		}
		preview := place.RunE
		var options placeOptions
		place.Use = "place [folder]"
		place.Args = cobra.MaximumNArgs(1)
		place.Short = "Preview: upload a folder and list which asset each file seems to belong to"
		place.Long = `Upload the files in a folder and list a suggested asset for each one.

--dry-run shows which files would be uploaded and changes nothing. Files whose
content is already stored are not uploaded again. Supported: PDF, JPEG, PNG and
WebP up to 25 MB, DOCX, XLSX, CSV and TXT up to 15 MB, at most 100 files.
Hidden files are ignored, and subfolders need --recursive.

AI reads a first page only when you set --max-credits-per-file, and only for
files without a match that have not been read before. The price is shown first.

Nothing is attached to an asset here. A signed-in person approves the
suggestions at ` + placeReviewPath + ` in the web app.

With --sources-file and --dry-run, previews documents that are already stored.`
		place.Example = `  ut document place ./manuals --dry-run
  ut document place ./manuals
  ut document place ./manuals --max-credits-per-file 10`
		for name, usage := range map[string]string{
			"dry-run":      "Show which files would be uploaded. Changes nothing",
			"sources-file": "Instead of a folder: local JSON array of one to forty documentGuid and version pairs. Needs --dry-run",
		} {
			flag := place.Flags().Lookup(name)
			delete(flag.Annotations, cobra.BashCompOneRequiredFlag)
			flag.Usage = usage
		}
		place.Flags().BoolVar(&options.recursive, "recursive", false, "Include subfolders")
		place.Flags().IntVar(&options.maxCredits, "max-credits-per-file", 0, "Let AI read first pages, for at most this many credits per file. Without it AI reads nothing")
		place.RunE = func(cmd *cobra.Command, args []string) error {
			options.dryRun, _ = cmd.Flags().GetBool("dry-run")
			options.read = cmd.Flags().Changed("max-credits-per-file")
			if cmd.Flags().Changed("sources-file") {
				if len(args) > 0 || options.recursive || options.read || !options.dryRun {
					return errors.New("--sources-file needs --dry-run and cannot be combined with a folder, --recursive or --max-credits-per-file")
				}
				return preview(cmd, args)
			}
			if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
				return errors.New("choose a folder, for example: ut document place ./manuals --dry-run")
			}
			if options.read && (options.maxCredits < 0 || options.maxCredits > placeMaxCredits) {
				return fmt.Errorf("--max-credits-per-file must be from 0 to %d", placeMaxCredits)
			}
			return runDocumentPlaceFolder(cmd, factory, output.ParseFormat(*format), args[0], options)
		}
	}
}

func runDocumentPlaceFolder(cmd *cobra.Command, factory func() (*client.APIClient, error), format output.Format, folder string, options placeOptions) error {
	files, err := scanPlaceFolder(folder, options.recursive)
	if err != nil {
		return err
	}
	result := &placeResult{Maturity: "Preview", DryRun: options.dryRun, Files: files, ReviewPath: placeReviewPath}
	if !hasPlaceStatus(files, placePending) {
		if err := printPlaceResult(cmd.OutOrStdout(), format, result); err != nil {
			return err
		}
		return errors.New("the folder has no files that can be placed")
	}
	api, err := factory()
	if err != nil {
		return err
	}
	ctx := cmd.Context()

	// Access, the feature switch and the price are settled before anything is stored.
	list, err := placeListPage(ctx, api, 1)
	if err != nil {
		return err
	}
	if err := acceptPlacePrice(list, options); err != nil {
		return err
	}
	result.CanRead, result.CreditsPerRead = list.CanRead, list.CreditsPerRead
	if err := findStoredPlaceFiles(ctx, api, files); err != nil {
		return err
	}
	if options.dryRun {
		for _, file := range files {
			if file.Status == placePending {
				file.Status = placeWouldUpload
			}
		}
		return printPlaceResult(cmd.OutOrStdout(), format, result)
	}

	problem := uploadPlaceFiles(ctx, cmd.ErrOrStderr(), api, files)
	// The files are stored by now, so later problems are reported together with the result.
	if list, err = suggestPlaces(ctx, api, files); err != nil {
		problem = errors.Join(problem, fmt.Errorf("the suggestions could not be listed, see %s: %w", placeReviewPath, err))
	} else {
		result.CanRead, result.CreditsPerRead = list.CanRead, list.CreditsPerRead
		if options.read {
			result.Read, err = readPlaceFiles(ctx, cmd.ErrOrStderr(), api, list, files, options)
			problem = errors.Join(problem, err)
		}
	}
	return errors.Join(printPlaceResult(cmd.OutOrStdout(), format, result), problem)
}

// scanPlaceFolder lists the folder without opening a network connection. Files that can be
// uploaded have no status yet; the others say why they are left out.
func scanPlaceFolder(folder string, recursive bool) ([]*placeFile, error) {
	var files []*placeFile
	budget := security.NewMediaScanBudget()
	err := security.WalkMediaTree(folder, recursive, budget, func(path string, entry fs.DirEntry) error {
		name, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		if strings.HasPrefix(name, ".") || strings.Contains(name, "/.") || strings.HasPrefix(entry.Name(), "~$") {
			return nil
		}
		file := &placeFile{File: name, path: path}
		files = append(files, file)
		skip := func(reason string) error {
			file.Status, file.Reason = placeSkipped, reason
			return nil
		}
		limit, supported := placeFileLimits[strings.ToLower(filepath.Ext(path))]
		if !supported {
			return skip("file type is not supported")
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return skip("not a regular file")
		}
		if info.Size() == 0 {
			return skip("file is empty")
		}
		if info.Size() > limit {
			return skip(fmt.Sprintf("larger than %d MB", limit/(1024*1024)))
		}
		if err := budget.AddMediaFile(info.Size()); err != nil {
			return err
		}
		// A file that changes between this scan and its upload is refused instead of sent.
		security.BindSource(path, info)
		if file.hash, err = placeFileHash(path, limit); err != nil {
			return skip("could not be read")
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the folder (at most %d files and %d GB at a time): %w",
			security.MaximumMediaScanFiles, security.MaximumMediaScanBytes>>30, err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].File < files[j].File })
	first := map[string]string{}
	for _, file := range files {
		if file.Status != placePending {
			continue
		}
		if original, seen := first[file.hash]; seen {
			file.Status, file.Reason = placeSkipped, "same content as "+original
			continue
		}
		first[file.hash] = file.File
	}
	return files, nil
}

func placeFileHash(path string, limit int64) (string, error) {
	source, err := security.OpenRegular(path, limit)
	if err != nil {
		return "", err
	}
	defer source.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, source); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func hasPlaceStatus(files []*placeFile, status string) bool {
	for _, file := range files {
		if file.Status == status {
			return true
		}
	}
	return false
}

func placeListPage(ctx context.Context, api *client.APIClient, page int) (*placeList, error) {
	data, err := api.CallREST(ctx, http.MethodGet, placeSuggestionsPath, map[string]any{"page": page}, nil, "document.place")
	if err != nil {
		switch placeStatusCode(err) {
		case http.StatusForbidden:
			return nil, fmt.Errorf("placement suggestions are not available: the DocumentPlacementPreview switch is off, or you lack Document.View or Asset.View: %w", err)
		case http.StatusNotFound:
			return nil, fmt.Errorf("this server does not offer placement suggestions yet: %w", err)
		case http.StatusConflict:
			return nil, fmt.Errorf("the waiting documents changed while they were listed; run the command again: %w", err)
		}
		return nil, err
	}
	var list placeList
	if json.Unmarshal(data, &list) != nil || list.Items == nil || list.CreditsPerRead < 0 {
		return nil, errors.New("unexpected placement suggestions from the server")
	}
	return &list, nil
}

func placeStatusCode(err error) int {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode
	}
	return 0
}

// acceptPlacePrice stops when the person asked for AI but may not use it, or the price is above their limit.
func acceptPlacePrice(list *placeList, options placeOptions) error {
	switch {
	case !options.read:
		return nil
	case !list.CanRead:
		return errors.New("reading with AI needs AI.Use; run again without --max-credits-per-file")
	case list.CreditsPerRead > options.maxCredits:
		return fmt.Errorf("one AI read costs up to %d credits, above your limit of %d credits per file", list.CreditsPerRead, options.maxCredits)
	}
	return nil
}

// findStoredPlaceFiles marks files whose exact bytes the company already has.
func findStoredPlaceFiles(ctx context.Context, api *client.APIClient, files []*placeFile) error {
	for _, file := range files {
		if file.Status != placePending {
			continue
		}
		data, err := api.CallREST(ctx, http.MethodGet, "/api/document/by-hash/"+file.hash, nil, nil, "document.find-by-hash")
		if err != nil {
			return fmt.Errorf("checking whether %s is already stored: %w", plainTableText(file.File), err)
		}
		if len(strings.TrimSpace(string(data))) == 0 { // 204: new content
			continue
		}
		if file.DocumentGUID, err = placeDocumentGUID(data); err != nil {
			return err
		}
		file.Status = placeAlreadyStored
	}
	return nil
}

func placeDocumentGUID(data json.RawMessage) (string, error) {
	var document struct {
		GUID string `json:"guid"`
	}
	if json.Unmarshal(data, &document) != nil || !validPublicGUID(document.GUID) {
		return "", errors.New("unexpected document from the server")
	}
	return strings.ToLower(document.GUID), nil
}

// uploadPlaceFiles sends each new file once. It goes on after the server refuses one file, and
// stops when access is refused or an answer is missing.
func uploadPlaceFiles(ctx context.Context, progress io.Writer, api *client.APIClient, files []*placeFile) error {
	var problem error
	for _, file := range files {
		if file.Status != placePending {
			continue
		}
		if problem != nil && !errors.Is(problem, errPlaceRefused) {
			file.Status, file.Reason = placeNotSent, "stopped after an earlier problem"
			continue
		}
		fmt.Fprintf(progress, "Uploading %s\n", plainTableText(file.File))
		key, err := registry.NewRequestGUID()
		if err != nil {
			return err
		}
		data, err := api.CallRESTUploadFiles(ctx, http.MethodPost, "/api/document/upload", "file", []string{file.path}, nil,
			map[string]string{"Idempotency-Key": key}, "document.place")
		if err == nil {
			file.DocumentGUID, err = placeDocumentGUID(data)
		}
		code := placeStatusCode(err)
		switch {
		case err == nil:
			file.Status = placeUploaded
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			file.Status, file.Reason = placeFailed, "access refused"
			problem = fmt.Errorf("uploading needs Document.Create or Document.Upload: %w", err)
		case code >= 400 && code < 500 && code != http.StatusConflict && code != http.StatusTooManyRequests:
			file.Status, file.Reason = placeFailed, fmt.Sprintf("refused by the server (%d)", code)
			if problem == nil {
				problem = errPlaceRefused
			}
		default:
			file.Status, file.Reason = placeUnknown, "no confirmed answer"
			problem = fmt.Errorf("the upload of %s was not confirmed; run the command again, stored content is not sent twice: %w", plainTableText(file.File), err)
		}
	}
	return problem
}

var errPlaceRefused = errors.New("some files were not uploaded")

// suggestPlaces adds the saved suggestion to each file of this folder. New uploads come first in the
// list. A stored file that is missing from it belongs to someone else or is already in use.
func suggestPlaces(ctx context.Context, api *client.APIClient, files []*placeFile) (*placeList, error) {
	waiting := map[string]*placeFile{}
	for _, file := range files {
		if file.DocumentGUID != "" {
			waiting[file.DocumentGUID] = file
		}
	}
	var latest *placeList
	for page := 1; page <= placeMaxPages; page++ {
		list, err := placeListPage(ctx, api, page)
		if err != nil {
			return nil, err
		}
		latest = list
		for i := range list.Items {
			suggestion := &list.Items[i].Suggestion
			guid := strings.ToLower(suggestion.DocumentGUID)
			if file := waiting[guid]; file != nil {
				file.Suggestion = suggestion
				delete(waiting, guid)
			}
		}
		if len(waiting) == 0 || !list.HasMore {
			break
		}
	}
	for _, file := range waiting {
		if file.Status == placeUploaded {
			file.Reason = "stored, but not offered for placement"
		} else if latest.HasMore {
			file.Reason = fmt.Sprintf("not among your first %d waiting documents", placeMaxPages*placePageSize)
		} else {
			file.Reason = "not waiting for you: already in use, or uploaded by someone else"
		}
	}
	return latest, nil
}

// readable is true when AI may add something and no earlier read exists. A failed read is left to
// the person in the web app, because it may already have cost credits.
func (s *placeSuggestion) readable() bool {
	return s != nil && s.ReadState == "None" && (s.Outcome == "NoExactMatch" || s.Outcome == "ReviewLimit")
}

func readPlaceFiles(ctx context.Context, progress io.Writer, api *client.APIClient, list *placeList, files []*placeFile, options placeOptions) (*placeReadResult, error) {
	var sources []map[string]any
	for _, file := range files {
		if file.Suggestion.readable() {
			sources = append(sources, map[string]any{"documentGuid": file.DocumentGUID, "version": file.Suggestion.Version})
		}
	}
	total := &placeReadResult{}
	if len(sources) == 0 {
		return total, nil
	}
	if err := acceptPlacePrice(list, options); err != nil {
		return nil, err
	}
	fmt.Fprintf(progress, "AI reads the first page of %d files for up to %d credits each, %d in all. Your limit is %d per file.\n",
		len(sources), list.CreditsPerRead, len(sources)*list.CreditsPerRead, options.maxCredits)
	for start := 0; start < len(sources); start += placePageSize {
		batch := sources[start:min(start+placePageSize, len(sources))]
		data, err := api.CallREST(ctx, http.MethodPost, placeReadPath,
			map[string]any{"sources": batch, "maximumCreditsPerFile": options.maxCredits}, nil, "document.place")
		if err != nil {
			return total, placeReadError(err)
		}
		var queued placeReadResult
		if json.Unmarshal(data, &queued) != nil {
			return total, fmt.Errorf("unexpected answer about the AI read; check %s", placeReviewPath)
		}
		total.Queued += queued.Queued
		total.AlreadyQueued += queued.AlreadyQueued
		total.AlreadyRead += queued.AlreadyRead
		total.MaximumCredits += queued.MaximumCredits
	}
	return total, nil
}

func placeReadError(err error) error {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode >= 500 {
		return fmt.Errorf("the AI read was not confirmed; check %s before asking again: %w", placeReviewPath, err)
	}
	switch {
	case apiErr.StatusCode == http.StatusConflict && strings.Contains(apiErr.Body, "document_read_price_changed"):
		return fmt.Errorf("the price went above your limit, so these files were not read: %w", err)
	case apiErr.StatusCode == http.StatusConflict:
		return fmt.Errorf("the documents changed, so these files were not read; run the command again: %w", err)
	}
	return fmt.Errorf("these files were not read with AI: %w", err)
}

func printPlaceResult(dst io.Writer, format output.Format, result *placeResult) error {
	if format != output.FormatTable {
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return output.Print(format, data)
	}
	w := tabwriter.NewWriter(dst, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "File\tStatus\tSuggested asset\tDetails")
	counts := map[string]int{}
	readable := 0
	for _, file := range result.Files {
		counts[file.Status]++
		if file.Suggestion.readable() {
			readable++
		}
		asset, details := placeSuggestionText(file)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", plainTableText(file.File), file.Status, plainTableText(asset), plainTableText(details))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if result.DryRun {
		_, err := fmt.Fprintf(dst, "\nPreview. %d files would be uploaded, %d are already stored. Nothing was changed.\n",
			counts[placeWouldUpload], counts[placeAlreadyStored])
		if err == nil && result.CanRead {
			_, err = fmt.Fprintf(dst, "AI can read first pages for up to %d credits per file, only with --max-credits-per-file.\n", result.CreditsPerRead)
		}
		return err
	}
	fmt.Fprintf(dst, "\nPreview. %d files uploaded, %d already stored. Nothing is attached yet.\n", counts[placeUploaded], counts[placeAlreadyStored])
	switch {
	case result.Read != nil:
		fmt.Fprintf(dst, "AI read: %d queued for at most %d credits in all, %d already queued, %d already read. The answers appear at %s.\n",
			result.Read.Queued, result.Read.MaximumCredits, result.Read.AlreadyQueued, result.Read.AlreadyRead, placeReviewPath)
	case readable > 0 && result.CanRead:
		fmt.Fprintf(dst, "AI can read %d files without a match for up to %d credits each: add --max-credits-per-file %d.\n",
			readable, result.CreditsPerRead, result.CreditsPerRead)
	}
	_, err := fmt.Fprintf(dst, "Review and approve at %s in the web app.\n", placeReviewPath)
	return err
}

func placeSuggestionText(file *placeFile) (asset, details string) {
	s := file.Suggestion
	if s == nil {
		return "", file.Reason
	}
	if s.AssetName != nil {
		asset = *s.AssetName
	}
	var parts []string
	switch s.Outcome {
	case "Suggested":
		for _, evidence := range s.Evidence {
			origin := map[string]string{"FileName": "file name", "CachedPage": "page", "AiFirstPage": "first page, AI"}[evidence.Origin]
			if evidence.Origin == "CachedPage" && evidence.Page != nil {
				origin = fmt.Sprintf("page %d", *evidence.Page)
			}
			if origin == "" {
				origin = evidence.Origin
			}
			parts = append(parts, fmt.Sprintf("%s (%s)", evidence.Field, origin))
		}
	case "Ambiguous":
		names := make([]string, 0, len(s.Candidates))
		for _, candidate := range s.Candidates {
			names = append(names, candidate.AssetName)
		}
		parts = append(parts, strings.TrimSuffix("several assets match: "+strings.Join(names, ", "), ": "))
	case "NoExactMatch":
		parts = append(parts, "no exact match")
	case "DuplicateDocument":
		parts = append(parts, "same content as another waiting document")
	case "ReviewLimit":
		parts = append(parts, "too many codes to compare")
	default:
		parts = append(parts, s.Outcome)
	}
	if s.DocumentType != nil {
		parts = append(parts, *s.DocumentType)
	}
	if s.ValidUntil != nil {
		parts = append(parts, "valid until "+*s.ValidUntil+"? (confirm)")
	}
	switch s.ReadState {
	case "Queued":
		parts = append(parts, "AI read queued")
	case "Failed":
		problem := "AI read failed"
		if s.ReadProblem != nil {
			problem += ": " + *s.ReadProblem
		}
		parts = append(parts, problem)
	}
	return asset, strings.Join(parts, "; ")
}
