package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/security"
)

const (
	clamAV   = "clamav"
	trivy    = "trivy"
	defender = "microsoft-defender"

	clean    = "clean"
	detected = "detected"

	scanMaxAge = 7 * 24 * time.Hour
)

// requiredEngines must all be clean for the exact signed bytes before a release is signed.
func requiredEngines(platform string) []string {
	if platform == "windows" {
		return []string{clamAV, trivy, defender}
	}
	return []string{clamAV, trivy}
}

// scanReport is published with the release. It names one program file and keeps every result,
// also the ones that found something.
type scanReport struct {
	Schema   int         `json:"schema"`
	Version  string      `json:"version"`
	Platform string      `json:"platform"`
	Arch     string      `json:"arch"`
	SHA256   string      `json:"sha256"`
	Checks   []scanCheck `json:"checks"`
	// A person fills this in after sending a false positive to the vendor.
	Reviews []vendorReview `json:"vendorReviews,omitempty"`
}

type scanCheck struct {
	Engine    string    `json:"engine"`
	Version   string    `json:"engineVersion"`
	ScannedAt time.Time `json:"scannedAtUtc"`
	Result    string    `json:"result"`
}

type vendorReview struct {
	Engine      string     `json:"engine"`
	Reference   string     `json:"reference"`
	SubmittedAt time.Time  `json:"submittedAtUtc"`
	Outcome     string     `json:"outcome"` // pending, falsePositive or malicious
	ClosedAt    *time.Time `json:"closedAtUtc,omitempty"`
}

func readReport(path string) (*scanReport, error) {
	data, err := security.ReadFile(path, 1<<20)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	r := &scanReport{}
	if err = decoder.Decode(r); err != nil || r.Schema != 1 {
		return nil, errors.New("the scan report is not valid")
	}
	return r, nil
}

// passed applies the release rule. A finding is never waved through: the vendor has to confirm
// a false positive, and the same engine then has to find the same file clean.
func (r *scanReport) passed(platform, arch, version, digest string, now time.Time) error {
	if r.Platform != platform || r.Arch != arch || r.Version != version || r.SHA256 != digest {
		return errors.New("the scan report is about another file")
	}
	latest := map[string]scanCheck{}
	found := map[string]time.Time{}
	for _, check := range r.Checks {
		if check.Version == "" || check.ScannedAt.IsZero() || check.ScannedAt.After(now) || check.Result != clean && check.Result != detected {
			return fmt.Errorf("the scan report has an incomplete result for %q", check.Engine)
		}
		if !check.ScannedAt.Before(latest[check.Engine].ScannedAt) {
			latest[check.Engine] = check
		}
		if check.Result == detected && check.ScannedAt.After(found[check.Engine]) {
			found[check.Engine] = check.ScannedAt
		}
	}
	for _, engine := range requiredEngines(platform) {
		check, ok := latest[engine]
		if !ok {
			return fmt.Errorf("the scan with %s is missing", engine)
		}
		if now.Sub(check.ScannedAt) > scanMaxAge {
			return fmt.Errorf("the scan with %s is older than 7 days", engine)
		}
	}
	for engine, check := range latest {
		if check.Result != clean {
			return fmt.Errorf("%s stopped this program. Send it to the vendor for review and scan again after the answer", engine)
		}
	}
	for _, review := range r.Reviews {
		if review.Outcome == "malicious" {
			return fmt.Errorf("the vendor of %s says the program is harmful", review.Engine)
		}
	}
	for engine, at := range found {
		if !slices.ContainsFunc(r.Reviews, func(v vendorReview) bool {
			return v.Engine == engine && v.Reference != "" && v.Outcome == "falsePositive" && !v.SubmittedAt.Before(at) &&
				v.ClosedAt != nil && !v.ClosedAt.Before(v.SubmittedAt) && !latest[engine].ScannedAt.Before(*v.ClosedAt)
		}) {
			return fmt.Errorf("%s stopped this program earlier, and the vendor has not confirmed a false positive", engine)
		}
	}
	return nil
}

// scan runs the engines this computer has and adds their results to the report. Microsoft
// Defender only exists on Windows, so a Windows program is scanned on two computers.
func scan(ctx context.Context, t tools, program, version, reportPath string, now time.Time) error {
	data, err := security.ReadFile(program, maxProgram)
	if err != nil {
		return err
	}
	platform, arch, err := target(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if reportPath == "" || version == "" {
		return errors.New("scan needs --version and --report")
	}
	report := &scanReport{Schema: 1, Version: version, Platform: platform, Arch: arch, SHA256: digestOf(data)}
	if _, err = os.Stat(reportPath); err == nil {
		old, err := readReport(reportPath)
		if err != nil {
			return err
		}
		if old.SHA256 != report.SHA256 || old.Version != version {
			return errors.New("the report is about another file. Start a new one")
		}
		report = old
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	program, err = filepath.Abs(program)
	if err != nil {
		return err
	}
	engines := []func(context.Context, tools, string) (*scanCheck, error){scanClamAV, scanTrivy}
	if runtime.GOOS == "windows" {
		engines = []func(context.Context, tools, string) (*scanCheck, error){scanDefender}
	}
	var stopped []string
	for _, engine := range engines {
		check, err := engine(ctx, t, program)
		if err != nil {
			return err
		}
		check.ScannedAt = now
		report.Checks = append(report.Checks, *check)
		if check.Result == detected {
			stopped = append(stopped, check.Engine)
		}
	}
	after, err := security.ReadFile(program, maxProgram)
	if err != nil || digestOf(after) != report.SHA256 {
		return errors.New("the program changed or disappeared while it was scanned")
	}
	out, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(reportPath, append(out, '\n'), 0o644); err != nil {
		return err
	}
	if len(stopped) > 0 {
		return fmt.Errorf("%s stopped the program. The result is in %s. Do not release it", strings.Join(stopped, ", "), reportPath)
	}
	fmt.Printf("Clean. Added to %s\n", reportPath)
	return nil
}

func result(engine, version string, code, foundCode int, output string) (*scanCheck, error) {
	check := &scanCheck{Engine: engine, Version: strings.TrimSpace(version)}
	switch code {
	case 0:
		check.Result = clean
	case foundCode:
		check.Result = detected
	default:
		return nil, fmt.Errorf("%s failed (%d): %s", engine, code, strings.TrimSpace(output))
	}
	return check, nil
}

func scanClamAV(ctx context.Context, t tools, program string) (*scanCheck, error) {
	version, code, err := t.run(ctx, "clamscan", "--version")
	if err != nil || code != 0 {
		return nil, fmt.Errorf("ClamAV is needed: %w", errors.Join(err, errors.New("install clamscan and update its database")))
	}
	// Limits off: a skipped large file must not look clean.
	out, code, err := t.run(ctx, "clamscan", "--no-summary", "--stdout", "--max-filesize=0", "--max-scansize=0", program)
	if err != nil {
		return nil, err
	}
	return result(clamAV, version, code, 1, out)
}

func scanTrivy(ctx context.Context, t tools, program string) (*scanCheck, error) {
	version, code, err := t.run(ctx, "trivy", "--version")
	if err != nil || code != 0 {
		return nil, fmt.Errorf("trivy is needed: %w", errors.Join(err, errors.New("install trivy")))
	}
	first, _, _ := strings.Cut(version, "\n")
	out, code, err := t.run(ctx, "trivy", "rootfs", "--quiet", "--scanners", "vuln,secret", "--severity", "HIGH,CRITICAL", "--exit-code", "10", program)
	if err != nil {
		return nil, err
	}
	return result(trivy, first, code, 10, out)
}

func scanDefender(ctx context.Context, t tools, program string) (*scanCheck, error) {
	found, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows Defender", "Platform", "*", "MpCmdRun.exe"))
	if len(found) == 0 {
		return nil, errors.New("Microsoft Defender was not found on this computer")
	}
	slices.Sort(found)
	engine := found[len(found)-1]
	// DisableRemediation keeps the file in place and makes the scan ignore exclusions.
	out, code, err := t.run(ctx, engine, "-Scan", "-ScanType", "3", "-File", program, "-DisableRemediation")
	if err != nil {
		return nil, err
	}
	return result(defender, filepath.Base(filepath.Dir(engine)), code, 2, out)
}
