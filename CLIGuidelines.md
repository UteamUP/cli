# UteamUP CLI — Development & Release Guidelines

Read ../AGENTS.md first. Finish code and test updates, then ask for explicit local test
approval before any test command. GitHub Actions is off. Never enable, dispatch or rerun
workflows. Release automation below is reference only while paused.

## Overview

The UteamUP CLI (`uteamup` / `ut`) is a Go-based command-line tool that mirrors MCP server capabilities as terminal commands. It uses OAuth 2.0 + PKCE authentication and communicates with the UteamUP backend via JSON-RPC 2.0.

---

## Build & Development

### Prerequisites

- Go 1.22+
- golangci-lint (for linting)
- GoReleaser v2 (for releases)
- WiX Toolset v4+ (for Windows MSI, optional)

### Common Commands

```bash
make build          # Build bin/uteamup + bin/ut (current platform)
make test           # Run all tests with race detection
make lint           # Run golangci-lint
make check          # fmt → vet → lint → test → build (pre-commit)
make install        # Build + install to /usr/local/bin (adds PATH to .zshrc)
make uninstall      # Remove from /usr/local/bin
make snapshot       # GoReleaser snapshot (all platforms, no publish)
```

### Version Injection

Version is injected at build time via LDFLAGS:

```go
// main.go
var (
    version = "dev"
    commit  = "none"
    date    = "unknown"
)
```

`make build` uses `git describe --tags --always --dirty` for the version string.

### Windows (measured on Windows 11, not inferred)

The `Makefile` is Unix-only — `install` uses `sudo`, `/usr/local/bin`, and `.zshrc`, and `make` is typically absent on a Windows dev box. Build and install directly instead:

```bash
VERSION=$(git describe --tags --always --dirty)
COMMIT=$(git rev-parse --short HEAD)
DATE=$(date -u '+%Y-%m-%dT%H:%M:%SZ')
go build -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.date=$DATE" -o bin/uteamup.exe .
cp bin/uteamup.exe "$(go env GOPATH)/bin/uteamup.exe"
cp bin/uteamup.exe "$(go env GOPATH)/bin/ut.exe"   # symlinks need admin on Windows; copy instead
```

Four things that are not obvious and cost real time to discover:

- **`go build -o bin/uteamup` does NOT append `.exe`.** It writes a extension-less file Windows will not run as a command. Always pass `.exe` explicitly in `-o`.
- **`$(go env GOPATH)/bin` is usually already on the user PATH**, so no PATH edit is needed — verify with `Get-Command uteamup` before adding one.
- **A PowerShell spawned from Git Bash inherits Git Bash's PATH**, not the registry PATH. To test resolution as a real shell sees it: `powershell -NoProfile -Command "$env:Path=[Environment]::GetEnvironmentVariable('Path','Machine')+';'+[Environment]::GetEnvironmentVariable('Path','User'); Get-Command uteamup"`.
- **`go test -race` requires cgo**, which needs a C toolchain. Without gcc/clang installed, `-race` fails outright; drop it and note the gap rather than skipping the tests.

Git Bash also rewrites `/c` into `C:/` in arguments (MSYS path conversion), which silently breaks `cmd.exe /c ...`. Prefix with `MSYS_NO_PATHCONV=1` when invoking native Windows tools.

---

## Configuration

### Config File Location

`~/.uteamup/config.json` — multi-profile JSON config.

### Setup

```bash
uteamup config init                              # Interactive setup
ut config set baseUrl https://localhost:5002      # Set a value
ut config profile dev                             # Switch profile
ut config show                                    # Display config (redacted)
```

### AI Media Analysis

The CLI never stores provider credentials or selects provider models. Image and video
commands upload media to authenticated, server-owned UteamUP endpoints. The backend resolves
the registered task route, Global Admin policy, Tenant BYOK connection, budget, fallback,
usage ledger, and model disclosure for the authenticated tenant.

Legacy `geminiApiKey`, `geminiModel`, and `googleMapsApiKey` fields are removed from
`~/.uteamup/config.json` the next time the CLI loads that profile. Legacy provider sections
in image/video YAML overrides are rejected instead of silently accepting unused secrets.

### Environment Variable Overrides

Env vars override config file values:

| Variable | Overrides |
|----------|-----------|
| `UTEAMUP_API_KEY` | `apiKey` |
| `UTEAMUP_SECRET` | `secret` |
| `UTEAMUP_API_BASE_URL` | `baseUrl` |
| `UTEAMUP_WEB_BASE_URL` | Web app opened by `login --browser` (otherwise paired with the API host) |
| `UTEAMUP_LOG_LEVEL` | `logLevel` |

---

## Image Analysis

### Usage

```bash
uteamup image analyze ./photos                              # Analyze images
uteamup image analyze ./photos --dry-run                     # Upload scope; no AI call
uteamup image analyze ./photos --output ./results            # Custom output dir
uteamup image analyze ./photos --timeout 5m                  # Finite backend timeout
ut img analyze ./photos --no-rename --verbose                # Skip renaming
```

### Requirements and boundary

- User must be logged in (`uteamup login`) to the tenant being analyzed.
- The active profile base URL must be an HTTPS origin without credentials, path, query, or
  fragment. Local self-signed TLS remains available through the existing `--insecure` flag.
- Photos are capped at 15 MB before decoding and normalized to JPEG before upload.
- The CLI sends no tenant integer ID, provider, model, task key, or provider credential.

---

## Video Analysis

### Usage

```bash
uteamup video analyze ./videos                               # Analyze all videos in folder
uteamup video analyze ./recording.mp4                         # Analyze a single video file
uteamup video analyze ./videos --dry-run                      # Upload scope; no AI call
ut vid analyze ./videos -o ./results --verbose                # Custom output, verbose
ut video analyze ./walkthrough.mov --timeout 10m              # Finite backend timeout
```

### Supported Formats

| Format | MIME Type | Action |
|--------|-----------|--------|
| MP4 | video/mp4 | Analyzed by video pipeline |
| MOV | video/quicktime | Analyzed by video pipeline |
| GIF | image/gif | Routed to image analyzer |
| Other | — | Skipped with warning |

File format detection uses magic bytes (file header), not file extensions.

### Requirements

- An authenticated UteamUP tenant session with the required AI and inventory permissions.
- No provider SDK, provider key, provider model, or external analyzer is required by the CLI.
- Videos are capped at 100 MB and must pass MP4/MOV magic-byte validation.

### How It Works

1. **Validate** — Scan input path, detect MIME types via magic bytes, route GIFs to image analyzer
2. **Upload + Analyze** — Stream each video to the authenticated UteamUP backend; the server executes the governed task route
3. **Deduplicate** — Merge duplicate entities within same video (temporal dedup) and across videos (grouping)
4. **Export** — Write CSVs: assets.csv, tools.csv, parts.csv, chemicals.csv, vendors.csv, locations.csv

### GPS and Location

Videos from mobile devices often contain GPS coordinates in container metadata. The video analyzer:
- Extracts GPS from MP4/MOV metadata atoms (©xyz, ISO 6709)
- Keeps detected coordinates local; the CLI does not fetch arbitrary or third-party URLs
- Assigns detected entities to their GPS-derived locations in the CSV output

### Vendor Enrichment

Vendor/manufacturer values returned by the governed backend analysis are deduplicated into
`vendors.csv`. The CLI performs no direct provider or web lookup.

### Cost Estimation

`--dry-run` reports deterministic file counts and bytes without making an AI call. Provider
cost cannot be inferred locally because routes and BYOK pricing vary; the backend response
returns the authoritative usage receipt and Tenant Admin budgets remain the hard ceiling.

---

## Release Process

> **IMPORTANT**: Releases are **fully automated** via Release-Please + GoReleaser GitHub Actions. The human action is **merging the Release-Please PR**, nothing more. Do NOT run `make release`, `goreleaser release`, or hand-create tags from your laptop. Doing so will collide with the automated tagger and produce duplicate releases.

### How a release happens

1. **Land conventional commits on `main`.** Prefixes drive the version bump:
   - `feat:` → minor bump
   - `fix:`, `chore:`, `refactor:`, `docs:`, `test:`, `perf:`, `ci:`, `build:`, `style:`, `remove:` → patch bump
   - `feat!:` / `fix!:` / `BREAKING CHANGE:` in body → major bump
2. **Release-Please opens (or updates) a "Release PR".** It bumps the version in `.release-please-manifest.json`, rewrites `CHANGELOG.md`, and titles the PR `chore(main): release X.Y.Z`.
3. **Merge the Release PR.** This is the only manual step.
4. **On merge, `.github/workflows/release-please.yml` does the rest:**
   - Creates the version tag (e.g. `1.2.0` — **no `v` prefix**, because `release-please-config.json` sets `"include-v-in-tag": false`).
   - Runs the `goreleaser` job: builds darwin/linux/windows × amd64/arm64, generates `checksums.txt`, creates `.deb` + `.rpm`, publishes the GitHub Release at `https://github.com/UteamUP/cli/releases/tag/<version>`.
   - As part of that same `goreleaser` run, GoReleaser's `brews:` block pushes the regenerated `Formula/uteamup.rb` (new version + SHA256s) straight to `UteamUP/homebrew-tap` using `HOMEBREW_TAP_GITHUB_TOKEN` (commits land as `goreleaserbot`). This is the **sole** tap-update mechanism — there is no `repository_dispatch` follow-up and the tap repo has no workflow listening for one.
5. **Verify the local Homebrew install (REQUIRED).** Always run this after a release:
   ```bash
   brew update
   brew upgrade uteamup
   ut version
   uteamup version           # must show the new X.Y.Z, NOT --version (that flag does not exist)
   ```
   If `uteamup version` still reports the old version, the tap may not have refreshed yet — run `brew update` once more, then `brew upgrade uteamup`. If the formula at `https://github.com/UteamUP/homebrew-tap/blob/main/Formula/uteamup.rb` already shows the new version but `brew upgrade` won't pick it up, run `brew untap uteamup/tap && brew tap uteamup/tap` to force a fresh fetch.

### What you do NOT do

- ❌ `make release` — owned by the GitHub Action, never run locally.
- ❌ `git tag -a vX.Y.Z` / `git push origin vX.Y.Z` — Release-Please creates the tag.
- ❌ `git push github main` — there is no `github` remote. `origin` is already `github.com:UteamUP/cli.git`.
- ❌ Hand-edit `Formula/uteamup.rb` in the tap — GoReleaser overwrites it.
- ❌ Add a `v` prefix when referencing post-1.0 tags (`1.2.0` not `v1.2.0`). Older `v0.x` tags kept the prefix; new tags do not.

### Snapshot Build (testing GoReleaser locally without publishing)

```bash
make snapshot
```
Builds all platform artifacts into `dist/` without touching GitHub or the tap. Use to test `.goreleaser.yml` changes before merging.

### Manual Formula Update (only if automation is broken)

If GoReleaser's `brews:` push to `UteamUP/homebrew-tap` fails (e.g. `HOMEBREW_TAP_GITHUB_TOKEN` expired) and the tap is stuck on an old version, fall back to hand-editing the formula. Get user permission first.

```bash
git clone git@github.com:UteamUP/homebrew-tap.git
cd homebrew-tap
# Pull the new SHA256s from the release
curl -sL https://github.com/UteamUP/cli/releases/download/X.Y.Z/checksums.txt
# Edit Formula/uteamup.rb — bump version, swap URLs, swap sha256 lines for darwin amd64/arm64 + linux amd64/arm64
git add Formula/uteamup.rb
git commit -m "Update uteamup to X.Y.Z"
git push
```

### Optional: MSI for Windows

The standard release does not produce an MSI. If a user explicitly needs one, build it on a Windows runner with WiX Toolset v4+ and upload manually:

```bash
wix build packaging/msi/uteamup.wxs -o dist/uteamup.msi -arch x64
gh release upload X.Y.Z dist/uteamup.msi --repo UteamUP/cli
```

### Homebrew Tap Details

- **Tap repository**: https://github.com/UteamUP/homebrew-tap
- **Formula**: `Formula/uteamup.rb`
- **GoReleaser config**: `.goreleaser.yml` → `brews` section
- **Template**: `packaging/homebrew/uteamup.rb.tmpl` (reference only — GoReleaser generates the actual formula)
- **Update mechanism**: the `goreleaser` job in `release-please.yml` runs `goreleaser release`, whose `brews:` block pushes the regenerated `Formula/uteamup.rb` directly to the tap (authenticated with `HOMEBREW_TAP_GITHUB_TOKEN`, committed by `goreleaserbot`). There is no `repository_dispatch` step and the tap has no workflow listening for one.

### Troubleshooting Releases

| Problem | Likely cause | Fix |
|---------|--------------|-----|
| Release PR missing | Paused automation or unrecognized prefix | Check the commit range and use conventional prefixes for new commits. Never amend. |
| Missing release assets or tap update | Failed or skipped automation | Inspect existing logs and report the blocker. Preserve all public tags and the tap. |
| `brew upgrade` says "already up-to-date" but `uteamup version` is stale | Tap cache not refreshed | `brew update`, then `brew upgrade uteamup`. If still stale: `brew untap uteamup/tap && brew tap uteamup/tap && brew install uteamup` |
| Tag already exists | Tried to re-release the same version | Land a new commit so Release-Please proposes the next version. Do NOT delete an existing public tag |

---

## Installation Methods

### macOS — Homebrew (Recommended)

```bash
brew tap uteamup/tap
brew install uteamup
```

**Upgrade:**
```bash
brew update && brew upgrade uteamup
```

**Downgrade to specific version:**
```bash
brew uninstall uteamup
brew install uteamup@0.2.0  # Or download specific release from GitHub
```

**Uninstall:**
```bash
brew uninstall uteamup
```

### macOS — .pkg Installer

Download the `.pkg` from the [GitHub releases page](https://github.com/UteamUP/cli/releases).

**Build .pkg locally:**
```bash
make build
./packaging/macos/build-pkg.sh
```

Installs to `/usr/local/bin/uteamup` with `ut` symlink. Includes welcome screen and license.

### Linux — apt (Debian/Ubuntu)

```bash
# Download .deb from GitHub releases
sudo dpkg -i uteamup_0.3.0_linux_amd64.deb
```

**Upgrade:**
```bash
sudo dpkg -i uteamup_0.3.0_linux_amd64.deb  # Install newer .deb
```

### Linux — rpm (RHEL/Fedora)

```bash
sudo rpm -i uteamup_0.3.0_linux_amd64.rpm
```

**Upgrade:**
```bash
sudo rpm -U uteamup_0.3.0_linux_amd64.rpm
```

### Linux — Manual (tar.gz)

```bash
tar -xzf uteamup_0.3.0_linux_amd64.tar.gz
sudo mv uteamup /usr/local/bin/
sudo ln -sf /usr/local/bin/uteamup /usr/local/bin/ut
```

### Windows — MSI Installer

Download the `.msi` from [GitHub releases](https://github.com/UteamUP/cli/releases).

- Installs to `Program Files/UteamUP CLI/`
- Automatically adds to PATH
- Installs both `uteamup.exe` and `ut.exe`
- Creates Start Menu shortcuts

**Upgrade:** Run the newer MSI — it auto-detects and upgrades the previous version.

**Uninstall:** Control Panel → Programs → UteamUP CLI → Uninstall

### All Platforms — From Source

```bash
git clone https://github.com/UteamUP/cli.git
cd cli
make install
```

---

## Homebrew Tap Management

The Homebrew formula is at `uteamup/homebrew-tap` on GitHub.

### How It Works

1. GoReleaser uses the template at `packaging/homebrew/uteamup.rb.tmpl`
2. On release, GoReleaser:
   - Fills in version, download URLs, SHA256 checksums
   - Pushes the rendered formula to `uteamup/homebrew-tap`
3. Users get updates via `brew update && brew upgrade uteamup`

### Required Token

GoReleaser needs `HOMEBREW_TAP_GITHUB_TOKEN` set to push to the tap repo. This is a GitHub PAT with `repo` scope for the `UteamUP/homebrew-tap` repository.

### Manual Formula Update

If GoReleaser doesn't update the tap automatically:

1. Clone the tap: `git clone git@github.com:UteamUP/homebrew-tap.git`
2. Edit `Formula/uteamup.rb`:
   - Update `version`
   - Update download URLs to point to new release
   - Update SHA256 checksums (from `checksums.txt` in the release)
3. Commit and push

### Testing the Formula

```bash
brew install --build-from-source ./Formula/uteamup.rb
brew test uteamup
```

---

## Architecture Quick Reference

### Adding a New Command

**MCP-backed commands** (via backend): Add a domain registry file:
```
internal/registry/domains_<name>.go
```

Register the domain in `init()` with `Register()`. Match MCP tools, reuse the shared client,
and use float literals for float defaults (e.g. `200.0`). Keep GUIDs at public boundaries.

**Local commands** (no backend): Add a Cobra command file:
```
cmd/<name>.go
```
Register in `cmd/root.go` `init()` function.

### REST routing for domain actions

Although domain actions declare an MCP `ToolName`, the runtime path in
`internal/registry/registry.go::runCommand` calls `apiClient.CallREST(...)` —
so the HTTP method and URL are built from the action's `Name`, the domain's
`APIPath` (or auto-derived from `Name`), and the positional args via
`buildRESTPath` + the `HTTPMethod` map.

| Action name     | HTTP method | URL pattern                                       |
|-----------------|-------------|---------------------------------------------------|
| `list`          | `GET`       | `{basePath}[?query...]` (or `{basePath}/{RESTPath}`) |
| `get`           | `GET`       | `{basePath}/{id|externalGuid}`                   |
| `create`        | `POST`      | `{basePath}` (body = args)                        |
| `update`        | `PUT`       | `{basePath}/{id|externalGuid}`                   |
| `update-status` | `PATCH`     | `{basePath}/{id|externalGuid}/status`            |
| `delete`        | `DELETE`    | `{basePath}/{id|externalGuid}`                   |
| `search`        | `GET`       | `{basePath}/search` (or `{basePath}/{RESTPath}`)  |

Any other action name (`get-by-guid`, `assign-asset`, `overdue`, …) has no default route:
it MUST set `RESTPath` (and usually `HTTPMethod`), `RESTBasePath`, `UseDomainBasePath: true`
when the domain path itself is the endpoint, or `MCPOnly: true` when no REST endpoint exists.
Without one, the request silently goes to `{basePath}` and returns the domain's list or hits its
create endpoint. `TestEveryNonStandardRESTActionDeclaresItsRoute` fails the build for such an action.

GUID-first domains (every new domain, per `Guidelines/ApiGuidelines.md`)
should declare their positional arg as `externalGuid`; legacy integer-id domains
can keep `id`. `buildRESTPath` accepts either.

Request bodies are JSON. When the backend action binds a `[FromForm]` model (contract
create and update, for example), set `FormBody: true` on the action: the CLI then sends
multipart/form-data with PascalCase keys and repeated keys for lists, as the web app does.
A JSON body sent to a `[FromForm]` endpoint binds nothing, so the API answers with
validation errors such as "Title is required".

### Secrets the API issues once

Set `SecretResponseField`, `SecretOutputFlag` and `DisableResponseExport` on the action, as
`signal-source create` does. The registry checks that the file is new before the request, saves the
secret there with owner-only access and removes it from the output. Do not print such a secret:
table output cuts values at 60 characters, and terminal logs keep the rest.

### Radio calls as work order drafts

- `uteamup radio call-to-workorder <recordingGuid>`, or exactly one of `--transmission <guid>`,
  `--channel-guid <guid>` or `--channel "channel 2"` (the channel's latest call).
- `uteamup radio workorder-drafts [--status Pending|Approved|Rejected|All]` lists drafts.
- `uteamup radio workorder-draft-asset <draftGuid> --revision <n> (--asset-guid <guid> | --none)`
  answers which machine it is. Never guess; ask a person.

No command approves or rejects a draft: a person does that in the web or mobile app. The open
question and this rule are printed on stderr, so stdout stays parseable. The company switch is
`workorderDraftsEnabled` in the `radio policy --file` JSON and needs `transcriptionEnabled`.

### Stock desk

`cmd/stock_desk.go` holds `stock desk` and `stock desk undo`. Keep these boundaries:

- Never add a flag that confirms or undoes without a person in a terminal, and never output `confirmationToken`.
- Create one `operationGuid` per batch and keep it for every question, new preview and resend.
- Never resend `undo` without a GUID, because it could undo an earlier batch. Never resend `prepare/read`, because it costs credits.
- Translate `questions[].code` in `deskQuestions`. The server's English text is only shown as a detail.
- Show `PendingApproval` as waiting, never as recorded.

### Idle stock

`cmd/stock_sleeping.go` holds `stock sleeping`, `stock keep` and `stock sell`. Keep these boundaries:

- Show amounts per currency, never a sum across currencies. Show a missing price as missing, never 0.
- `sell` only uses `/decision` with an API key. Never call `/sell` from the CLI, and never say an item was sold.
- The server confirms a signed-in `keep`, so never add a flag that skips the person in a terminal.
- Report `proposal` or `decision` from the server's answer, not what the user asked for.

### Cancelling a Bugs & Features report

`uteamup bugsandfeatures update-status <guid> Cancelled --expected-from-status <current status> [--note "..."]`

The backend refuses a cancellation that does not name the status it expects to leave
(`expectedFromStatus`), so a stale client cannot cancel a report that has moved on. The CLI
checks that the flag is present before sending. Read the current status with
`bugsandfeatures get <guid>`; a `409 stale_status` response means it changed in the meantime.
Other target statuses do not need the flag, and the backend ignores it for them.

### Fresh confirmation and refused approvals

The backend decides both. The CLI never blocks or allows a change on its own.

- `401 STEP_UP_REQUIRED`: `internal/client/step_up.go` asks the signed-in person in the terminal
  for their sign-in proof or an emailed code, gets one single-use grant from
  `POST /api/auth/credential-step-up`, and sends the same request once more with
  `X-Credential-Step-Up`. The grant is bound to the CLI session, so one from the web app does not
  work. It tries once, because wrong answers lock the account.
- API keys, pipes and scripts are never asked. They get a link to the web app.
- A new purpose must be added to `stepUpReasons`; an unknown one is refused.
- `approval_requires_person`, `approval_requires_second_person` and
  `self_approval_choice_required` print the server's finish link on its own stderr line.
- `ut approval-settings stock-owner` is read only. The owner adds or revokes the exception in the app.

### Bugs & Features approval commands

The `bugsandfeatures` domain exposes an approval workflow (UTE-2689) against
`PATCH /api/bugsandfeatures/{guid}/approval` and `GET /api/bugsandfeatures/{guid}/approval-history`.
The body is `{ "approvalStatus": "approved"|"denied"|"autoApproved"|null, "reason": "...", "isAutomatic": bool }`;
`null` resets approval to pending. All four commands are global-admin only:

- `uteamup bugsandfeatures approve <guid> [--reason]` — sends `approvalStatus: "approved"`, manual.
- `uteamup bugsandfeatures deny <guid> --reason "..." [--auto]` — sends `approvalStatus: "denied"`;
  `--auto` maps to body field `isAutomatic` (AI/system deny). `--reason` is required and shown to the reporter.
- `uteamup bugsandfeatures reset-approval <guid>` — sends `approvalStatus: null` (back to pending).
- `uteamup bugsandfeatures approval-history <guid>` — reads the full approval history.
- `uteamup bugsandfeatures list --approval pending|approved|autoApproved|denied` — filters by
  approval status via the `approvalStatus` query parameter (`pending` selects `null`).

The `approve`/`deny`/`reset-approval` actions declare `FixedBody` constants for the
verb-fixed `approvalStatus` (and `isAutomatic` where the verb has no `--auto` flag) so the
user never supplies them; `FixedBody` values are merged into the request body after flags.

### Data portability commands

`cmd/portability.go` holds `export all`, `export status` and `import check`. Keep these boundaries:

- Never add a command that downloads an export, applies an import or rolls one back. A person does that in the web app.
- Never output `reviewToken`. `assetImportCheck` omits the field, so decoding drops it.
- Never parse the CSV here. The backend reads the file and owns every content rule.
- Send each request through `callInScope`, which pins the company and discards the answer when the company or account changed.

### CSRF header on mutating calls

`CallREST` sets `X-Requested-With: XMLHttpRequest` on every outgoing request.
Backend `[Authorize(Policy = "BugsAndFeaturesCreate")]`-style policies (and the
bug-create CSRF guard) reject POST/PUT/PATCH/DELETE without it. Do NOT strip
the header in a new adapter or middleware.

### Backend auth policy for debug-user access

The email/password login on `POST /api/auth/login` issues a JWT validated only
by the `"Local"` auth scheme. Controllers that historically stacked
`[Authorize(Policy="AzureAdPolicy"), Authorize(Policy="LocalPolicy")]` work
fine for admin-UI Entra users but fail for the debug service account when a
third scheme (e.g. Google) is listed on the same policy — Google's JWT Bearer
challenge short-circuits the chain with 401. If you add a new CLI-facing
controller, prefer `[Authorize(Policy = "LocalOrAzureAdPolicy")]` (single
policy, both schemes declared on it) over stacked attributes.

### Auth Exemption

Commands that don't require login are listed in `cmd/root.go`:
```go
var commandsExemptFromAuth = map[string]bool{
    "login":      true,
    "logout":     true,
    "version":    true,
    "completion": true,
    "config":     true,
    "help":       true,
}
```

### Pre-commit Checklist

Do not run `go test` from hooks or after turns, tasks, phases, sections, todos, commits,
or subagents. Only the primary agent, after the entire user goal and all subagents are
complete, may run one appropriately scoped Go test invocation with
`UTEAMUP_FINAL_GOAL_GATE=1`. `go vet` and builds remain available during implementation.

```bash
go vet ./...            # No vet errors
UTEAMUP_FINAL_GOAL_GATE=1 go test ./... -race # Final whole-goal test gate
make build              # Build succeeds
```

---

## Git Remotes

| Remote | URL | Purpose |
|--------|-----|---------|
| `origin` | `https://github.com/UteamUP/cli.git` | Sole remote — public releases, Homebrew tap, CI |

There is **no separate `github` remote** anymore. Push normally:
```bash
git push origin main
```

Tags are created by the Release-Please GitHub Action — do not push tags from your laptop.
