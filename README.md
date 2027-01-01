# UteamUP CLI

Command-line interface for the [UteamUP](https://uteamup.com) platform. Manage assets, work orders, users, and more from any terminal. Includes AI-powered image and video analysis for CMMS inventory onboarding.

Both `uteamup` and `ut` (shortname) are installed — they are identical.

## Installation

### macOS

**Homebrew** (recommended):
```bash
brew tap uteamup/tap
brew install uteamup
```

**macOS Installer (.pkg)**:
Download the `.pkg` file from [Releases](https://github.com/uteamup/cli/releases) and run it.

### Linux

**Debian / Ubuntu (.deb)**:
```bash
sudo dpkg -i uteamup_0.6.2_amd64.deb
```

**Fedora / RHEL / CentOS (.rpm)**:
```bash
sudo rpm -i uteamup-0.6.2.x86_64.rpm
```

**Manual (tar.gz)**:
```bash
tar xzf uteamup_0.6.2_linux_amd64.tar.gz
sudo mv uteamup /usr/local/bin/
sudo ln -sf /usr/local/bin/uteamup /usr/local/bin/ut
```

### Windows

**MSI Installer** (recommended):
Download the `.msi` file from [Releases](https://github.com/uteamup/cli/releases) and run the installer wizard. It adds `uteamup.exe` and `ut.exe` to your PATH.

**Manual (zip)**:
Extract and add the folder to your system PATH.

### From Source

```bash
go install github.com/uteamup/cli@latest
```

Requires Go 1.22+.

---

## Quick Start

```bash
# 1. Create config file
uteamup config init

# 2. Authenticate
uteamup login                    # interactive (email/password)
# or
ut login --browser                # web sign-in: Microsoft, Google, Apple, password, passkey
# or
uteamup login --saml --company iteggs --profile dev  # company SSO
# or
ut login --api-key-auth           # protected API key prompt

# 3. Use it
ut asset list
ut workorder get 123 -o json
ut user list --page 1 --page-size 10
```

---

## Plan check (Preview)

Check a week, one work order or one maintenance plan against the same server
rules the web app uses. The command needs a server version with the plan check.

```sh
ut check week 2027-W03 --format json
ut check week 2027-W03 --draft <draft-guid>
ut check week 2027-W03 --run <run-guid>
ut check workorder <guid>
ut check plan <guid> --locale is
```

A week without a selector uses the newest open schedule draft for that week, or
the live assignments if there is none. Use `--draft` for one schedule draft or
`--run` for one optimization run, but not both. The week follows the company
time zone. The command only reads. It never publishes, approves or changes a
plan, and a clean answer is not an approval. A signed-in person approves an
exception in the web app, not here.

| Exit code | Meaning |
|-----------|---------|
| `0` | Clean: a version, at least one checked item, no findings and no exceptions |
| `3` | Blocked, or waived by a person |
| `4` | Incomplete data, including an answer where nothing was checked |
| `1` | Any other error, such as sign-in, access, a closed draft or run, network or invalid arguments |

With `--format json` (or `-o json`), stdout has exactly one JSON result for exit
codes 0, 3 and 4. For exit code 1 stdout is empty and stderr has the message.
The result has `status`, `version`, `shadow`, `checkedCount`, `findings`,
`preview` and `waivers`. Empty GUID fields are left out.

- `findings` lists open findings with a code, an action key and public GUIDs.
  Treat an unknown code or action as a blocker.
- `preview` lists steps that have not been carried out.
- `waivers` lists approved exceptions with the approver's name and the time.
- `shadow` is always true for an API key.

Human output is in English or Icelandic. It follows `LC_ALL`, `LC_MESSAGES` or
`LANG` unless you pass `--locale en` or `--locale is`.

## Personal approval inbox (Preview)

Sign in as a person in the active company. The preview is off by default.
The list includes the first page of each group you can access.

```sh
ut inbox
ut inbox --kind stock --page 2 --page-size 12
ut inbox get stock <request-guid>
ut inbox reject stock <request-guid> --review-version <version> --reason-stdin --confirm
```

Review the exact request before deciding. Use `approve` or `reject` only when
offered, with your own reason and the version you just read. Use stdin to keep
the reason out of shell history. Approving an alert creates a work order.
Rejecting an alert dismisses only your suggestion. Permit, purchase order and
UPMate decisions stay on their original pages. After a timeout or a conflict,
open the original record and refresh the queue before taking any further action.
Never automate decisions or send a review version to an assistant.

## Confirm a protected change

Changing the owner, member access, API keys or company protection asks you to confirm it is you.
Billing changes ask too once that rule is switched on. Run the command in a terminal and answer
the hidden prompt. The change is sent only after the server accepts your answer.

```sh
ut tenant transfer-ownership <tenant-guid> --new-owner-user-guid <user-guid>
ut approval-settings stock-owner
```

API keys and scripts cannot confirm or approve. They get a link where a signed-in person finishes.

## Move company data

```sh
ut export all                    # start an export of all company data
ut export status                 # export history
ut export status <backup-guid>   # one export with a count for every data type
ut import check assets.csv       # dry run of a MaintainX or Fiix asset file
```

The commands work on the active company only. If the company or account changes
while a command runs, the answer is discarded. `export all` needs `Backup.Create`,
`export status` needs `Backup.View` and `import check` needs `Asset.Create`.

An export runs on the server. If `export all` ends without a confirmation, check
`ut export status` before starting another one. `import check` sends the file
unchanged, saves nothing and lists the rows with a problem. The exit code is 0
whenever the check itself succeeds, so scripts should read `errors` with `-o json`.

Downloading an export, importing a checked file and undoing an import are done by
a person in the UteamUP web app. The CLI has no commands for them and never shows
the review token.

## My workday with UPMate

See your day, say what you did and save it after a person has approved it. No GUIDs or JSON files.
Needs the UPMate workday in the UteamUP backend, AI Assistant, and UpMate Actions for changes.

```sh
ut upmate today
ut upmate preview "Finished WO-42 in 30 min" --dry-run
ut upmate preview "Checked the seal" --workorder WO-42 --file seal.jpg
ut upmate apply WO-42
ut upmate undo WD-ABCDE123-4567
```

- **Company:** the company is shown before anything is saved. If you belong to more than one, you choose it. A saved default is never used for a change.
- **Work order:** several matches are listed for you to choose from. Scripts name it with `--workorder` and `--company`.
- **Approval:** `preview` and `undo` only prepare a change, for ten minutes. `apply` fails until a signed-in person has approved it. The CLI cannot approve.
- **`--dry-run`:** stores no proposal, uploads no files and approves nothing.
- **Files:** `--file` uploads up to five files to Documents as evidence. `--audio` takes the GUID of a stored recording with a finished transcript. The CLI does not transcribe, because that costs AI credits.
- **Lost connection:** run the same command again. It continues the same request and never saves twice.
- **Undo:** works for your own note on an unchanged, open work order. A close-out is final.

Commands fail with a non-zero exit code when nothing was prepared or saved. With `-o json` the server's
answer, including its `code`, is still printed.

## Assistant changes, mandates and undo

See what a linked AI assistant changed and why. You can read assistants you
linked yourself. Other assistants need `Tenant.Update`.

```sh
ut mcpconnections mine
ut assistant changes <grant-guid> --page 2
ut why <entry-guid>
ut changeset show <changeset-guid>
ut changeset undo <changeset-guid> --reviewed-version 1 --confirm
```

Read the group first and pass the version you saw. The server checks it again.
If anything in the group was edited since, nothing is put back and the answer
lists the conflicts. What undo does depends on how you signed in:

- **As a person** with `Tenant.Update`: the earlier values are saved at once.
- **With an API key**: only a request is made. A different person approves it in
  UteamUP, and nothing is put back until then.

An API key can also ask for a mandate or propose changes. Both stay pending
until a different person approves them in UteamUP. The CLI cannot approve.

```sh
ut assistant mandate-request --areas workorders,purchasing \
  --amount-limit 50000 --currency ISK --expires-at 2027-01-31T17:00:00Z
ut changeset propose --from-json changes.json
```

Commands that save or ask for something are never repeated automatically. After
a timeout or a conflict, read the group again before another attempt.

## Hand a project over to operations (Preview)

```sh
ut project handover check <project-guid>
ut project handover apply <project-guid>
ut project handover apply <project-guid> --no-serial <deliverable-guid> --warranty-months 24
```

`check` changes nothing. It shows serial numbers, planned maintenance and what is
left to settle. `project handover-check` still works and shows the same view.

`apply` lists each machine with its delivery date and serial number, and sends
nothing until you type `yes`. Machines go in groups of up to 25. A stopped machine
is left as it was, with the reason, and running the command again is safe. Sign in
as a person in a terminal: an API key, pipe or script cannot hand over machines.
The handover is finished only when the command says `Handover complete.`

## Check-ins, knowledge interview and your own data

These commands are personal. Sign in as yourself with `ut login`. API keys are
refused. Everything is opt-in and stays in the active company.

```sh
ut checkin contacts --search anna
ut checkin start --minutes 30 --primary <user-guid> --backup <user-guid> --consent
ut checkin list
ut checkin ok <checkin-guid>            # or cancel
ut checkin acknowledge <checkin-guid>   # when an alert reached you
ut me data
ut interview start
ut interview get <draft-guid>
```

The check-in timer runs on the server. When it is due you are asked if you are
OK. After 5 minutes without an answer the primary contact is alerted, and after
5 more the backup contact. It only alerts colleagues inside UteamUP. It does not
promise rescue or call emergency services, and no location is recorded. If a
start is not confirmed, repeat it with the `--checkin-guid` it printed so that
only one timer starts.

The interview asks for a title, steps, pitfalls and how to check the result, and
saves a private draft. Nothing is published. Review and approve the draft
yourself at the `/people?draft=<guid>` link. The CLI has no approve command.

## Browse attached manuals

When direct manual import is enabled, choose the asset and inspect the
current versions. This lookup costs no credits. Only accessible files on
the selected asset are listed, in pages of up to 100.

```sh
ut manual sources --asset "$ASSET_GUID" --include-recent-sources
ut manual sources --asset "$ASSET_GUID" --after-document-guid "$NEXT_AFTER_DOCUMENT_GUID"
```

Copy `nextAfterDocumentGuid` from the preceding response. Stop when
`truncated` is false. If the last document is no longer available, start
again on the first page. Use `--include-recent-sources` to resume your own
reviews with files on other pages. The extra `recentSources` references
apply only to those reviews. Confirm each selected document and version
before requesting a read. Price estimates and same-model reuse are separate
Preview options.

In `ut manual selection "$REVIEW_GUID"`, look for
`emptyStockMaturity: "Preview"` and a permitted location in `stockLocations`.
Only a signed-in reviewer can choose that extra step. Use the chosen
`stockGuid`, `initialQuantity: 0` and `confirmed: true` in the product line's
`emptyStock` object. Omit the object for a direct import. The manual quantity
always belongs to the asset. On `ut manual receipt "$REVIEW_GUID"`, read
`emptyStock.maturity` and `knowledgeHistoryMaturity` separately from the
direct import. A stock receipt requires the human reviewer's access.

## Place a folder of documents (Preview)

The `DocumentPlacementPreview` switch starts off. Run the command with
`--dry-run` first. It shows which files would be uploaded and changes nothing.

```sh
ut document place ./manuals --dry-run
ut document place ./manuals
```

The second command uploads the files and lists a suggested asset for each one,
with the reason. Files with content that is already stored are not uploaded
again. Supported files are PDF, JPEG, PNG and WebP up to 25 MB, and DOCX, XLSX,
CSV and TXT up to 15 MB, at most 100 at a time. Use `--recursive` for
subfolders. If an upload is not confirmed, run the same command again. For
large files on a slow connection, raise `requestTimeout` in the profile.

AI reads a first page only when you set a limit, for example
`--max-credits-per-file 10`. The price is shown before the request. If it is
above your limit, nothing is uploaded or read. Only files without a match and
without an earlier read are sent.

The command cannot approve. A signed-in person reviews the suggestions at
`/documents/pending` in the web app. A `validUntil` date is a suggestion until
that person confirms it.

## Sister machines (Preview)

`ut asset sisters "$ASSET_GUID"` returns up to 20 active machines with
the same recorded manufacturer and model. To compare a single machine,
supply `--candidate-guid`. For another page, use `--after` with nextAfter
and the original filters. Do not combine these two selectors.

Only Confirmed indicates a pair reviewed by a person. The optional
`--failure-guid` is a specific failure on the source machine. An
inspection suggestion needs a visible serious failure and a confirmed
pair. The command cannot approve a relationship or create work.
A matching model does not establish a shared fault or cause.

## Failure history from old work orders

```bash
ut failure-history propose --since 2023 --dry-run --asset-query pump
ut failure-history propose --since 2023 --asset-query pump --queue
ut failure-history groups --page 1 --page-size 30
ut failure-history asset "$ASSET_GUID"
```

`propose` only counts matching work orders unless you pass `--queue`, which
queues them for overnight classification. One call handles at most 500 work
orders; `hasMore` shows that more remain. `--since` takes a year, a date or
an RFC 3339 time, in UTC.

`groups` lists what is waiting for review. Only a signed-in person can approve
or reject a group, and only on the web. `asset` lists approved failures for one
machine. The original work orders are never changed.

## Machine changes and official inspections (Preview)

The separate `MachineChanges` switch starts off; until it is on, the API
refuses these commands. They only read. A signed-in person answers and
approves in the app.

```sh
ut asset-change check "$WORKORDER_GUID"
ut asset-change list --status AwaitingApproval
ut asset-change list --restore-overdue
ut inspection upcoming --days 60
ut inspection list --open-remarks
ut asset settings "$ASSET_GUID"
ut asset settings diff "$ASSET_GUID" --component "Drive 1" --from-version 1 --to-version 3
```

A sign from `check` is a reason to ask, not proof of a change. Ask only
when `askQuestion` is true. Omit both versions in `diff` to compare the
newest version with the one before it. Saved settings are a record and
the machine may differ. No answer means that a machine is legal,
compliant or safe; a qualified expert decides that.

## A machine is stopped

These commands cover an operational stop. They are not the safety stop and
never confirm a shutdown, lockout or permit.

```bash
ut asset stop-work "$ASSET_GUID" --minutes 120
ut asset stop-add "$ASSET_GUID" --workorder "$FIRST_GUID" --workorder "$SECOND_GUID"
ut asset stop-overview --from 2026-01-01 --to 2027-01-01
ut workorder options "$WORKORDER_GUID" --own-stock-hours 6 --own-stock-price 0 --express-hours 3 --express-price 45000
```

`stop-work` lists work on the machine and the machines that stop with it.
Without `--minutes` it uses the recorded expected end. Only `ready` means
ready. `stop-add` adds nothing when the work makes the stop longer. A person
must accept a longer stop in UteamUP. `stop-overview` starts at `--from` and
ends before `--to`. It keeps each currency separate.

`options` has an hours flag and a price flag for each of `own-stock`,
`other-site`, `substitute`, `express` and `temporary`. Leave out what you do
not know. Tables show missing values as `unknown`; JSON and YAML keep `null`.
There is no command for the price of a stopped hour. A signed-in person
records it in UteamUP.

## Maintenance interval proposals and rule tests (Preview)

```sh
ut maintenance-plan tuning list --status Trial --asset-guid "$ASSET_GUID"
ut maintenance-plan tuning preview "$PROPOSAL_GUID"
ut maintenance-plan check "$ASSET_GUID"
ut iot rule replay "$RULE_GUID" --days 90
```

All four commands only read. `tuning list` returns open proposals and running
trials unless you choose a `--status`. `tuning preview` shows the old and new
schedule and any reason approval would be refused. A signed-in person approves
a change or takes it back in UteamUP; there is no command for either.

`check` shows which known failures the asset's maintenance plans cover. Use
`-o json` for the full lists. `rule replay` tests a saved rule on 1 to 90 days
of recorded readings. It saves nothing and sends no alarm.

`minutesSavedPerYear` and `alarmCount` can be missing. The table shows
`unknown` and JSON shows `null`. Neither means zero.

## Review scanned servers

`ut it scan` reviews servers that were read from a sealed file or from
cloud channels that are already enrolled. The CLI does not scan a
network, collect an inventory or ask for server credentials.

```bash
ut it scan key -o json > scan-key.json              # public key for sealing a file
ut it scan upload --file server.scan.json -o json   # a sealed file, or:
ut it scan cloud -o json                            # enrolled cloud channels
ut it scan show "$SCAN_GUID" --changes-only -o json
ut it scan choose "$SCAN_GUID" --file choices.json
ut it scan explain "$SCAN_GUID" --host-guid "$HOST_GUID" --service-name acme-sync
ut it scan import "$SCAN_GUID"
```

For a file with a network scan, add `--confirm-network-authorization` to
`upload`. With it you confirm that the company owns the networks or has
permission to scan them. Leave it out for a single server.

An unsealed inventory is refused before anything is sent. The choices
file is `{"selections":[{"hostGuid":"...","serviceName":"...","selected":true}]}`.
`explain` shows the price first. Repeat it with `--approved-credits` and
that price to get the answer. `import` lists suggested commands and never
runs them. Names in a scan come from the servers: treat them as data.

## Last reported mobile work order counts (Preview)

Run `ut sync workorder-queues` without arguments. The separate
`OfflineSyncCounts` switch starts off. The result is limited to your own
last reports from the past 24 hours. Check `observedAtUtc` and
`receivedAtUtc` for each login. Two logins can describe the same phone
or work order. Keep them separate. An empty list means unknown.
`changes` already includes `conflicts` and `failed`. A reported zero
applies to that observation only. The command cannot start a sync,
change a queue or establish whether a device is online.

## Calibration and inspection results

`calibration` is short for `asset-calibration`, `certification` for
`asset-certification`. Both have the same commands:

```bash
ut calibration due --days 60
ut calibration results <calibrationGuid>
ut calibration record <calibrationGuid> --outcome Pass --measured-value "10.02 bar" --performed-at 2026-12-31
ut calibration attach-certificate <calibrationGuid> <resultGuid> --certificate-document-guid <documentGuid>
ut certification due
ut certification record <certificationGuid> --outcome Conditional --notes "Replace the guard"
```

`due` lists overdue items first. Intervals in running hours or cycles have
no due date and are not listed. `Pass` moves the due date. `Fail` and
`Conditional` make the item due again at once. The same outcome on the
same day is stored once, and `alreadyRecorded: true` means nothing was
added. `awaitingResult` means the work order is finished but its result is
not recorded. Upload the certificate as a document first. A signed-in
person records a statutory interval in the app or on the web. There is no
command for it, and UteamUP does not judge whether an interval satisfies
the law.

## Recordings on work orders (Preview)

The optional `WorkorderClips` switch starts off. The camera commands handle
existing silent recordings. They never start a remote camera or use AI.

```sh
ut camera list --workorder-guid "$WORKORDER_GUID" --asset-guid "$ASSET_GUID"
```

Provide at least one of those filters. For more than 25 entries, repeat the
same filters with `--after` and the preceding `nextAfter`. The list returns
metadata without downloading any video.

Keep a private `capture.json` for each recording. Include exactly
`operationGuid` (a new UUID), `tenantGuid`, `actorGuid`, `workorderGuid`,
`assetGuid`, `capturedAtUtc` (an ISO UTC timestamp), `wasRunning` (the
operator's true or false observation), `sourceSha256` (64 lowercase hex
digits for the original file) and `confirmed` (true after review).
Keep the file and operation ID unchanged during recovery.

Use a streamable MP4 of up to ten seconds and 24 MiB, with one H.264 or
HEVC video track. Record with audio disabled. This first confirmation saves
a document under normal tenant document permissions.

```sh
ut camera clip-prepare --capture-file capture.json --video silent.mp4 --confirm
```

After a timeout, check the original operation before doing anything else.

```sh
ut camera clip-receipt --capture-file capture.json
```

An `Uploaded` response means the document exists. Review the returned
document and version GUIDs, the work order and the asset before linking.

```sh
ut camera clip-add --capture-file capture.json --document-guid "$DOCUMENT_GUID" \
  --version-guid "$VERSION_GUID" --confirm
```

Only a `Linked` receipt confirms both links. Do not resend the file, choose
a new key or reattach the document automatically after an uncertain result.

## Build knowledge articles from manuals and maintenance history

Get the price first. Names must match exactly. If several records match, the
command lists their GUIDs. Without `--source` it lists the attached documents.

```sh
ut knowledge build --asset LP-02 --space "Pumps" --source document:<guid> --source workorder:<guid> --estimate
ut knowledge build --asset LP-02 --space "Pumps" --source document:<guid>
ut knowledge build-status <build-guid>
ut knowledge proposal view <build-guid>
ut knowledge proposal approve <build-guid>
```

Without `--estimate`, the command shows the credit cap and starts only after
you accept it. In a script, repeat the estimate's inputs with its
`--request-guid`, `--quote-guid` and `--accept-cap`. Reuse all three after a
timeout. A person must accept the cap first.

Approval needs a terminal and a personal sign-in, not an API key. Nothing is
preselected. If the proposal changes, your choices are cleared and the new
version is shown.

## Repairs during warranty (Preview)

With WarrantyRecovery enabled, `ut warranty find-money --months 12` lists
repairs dated within warranty coverage. Add `--asset-guid` for one asset.
Repairs whose recorded filing deadline has passed are left out. The last day
counts in full (UTC). A match with an unknown deadline (`claimDeadline` null)
stays in the list, so check the warranty terms. The end of coverage says
nothing about the filing deadline.

```sh
ut warranty evidence "$WARRANTY_GUID" "$FAILURE_GUID" --bundle review.zip \
  --invoice-file invoice.pdf --part-photo part.jpg
```

The ZIP is assembled on your computer and states the recorded or unknown
deadline. The files you select are not uploaded, and no claim is sent.
Payment and the right to a refund remain unverified. Costs are recorded
amounts. Missing costs stay missing, and currencies are never combined.

## Paper work sheets (Preview)

The `PaperWorkSheets` switch starts off. Until it is on for your company, these
commands answer that paper work sheets are not available.

```sh
ut workorder sheet print "$WORKORDER_GUID"
ut workorder sheet read sheet.jpg
ut workorder sheet reading-get "$READING_GUID"
```

`print` returns the sheet code, the numbered lines and the steps that a pen
cannot answer. Each run makes a new sheet with its own code. Keep the code and
the line numbers on every page.

`read` shows the price first and asks before it uploads anything. In a script,
use `--max-credits` to accept a ceiling in advance. A higher price stops the
command. The photo must be JPEG, PNG or WebP, at most 10 MB. `--code` is
optional. The same photo is not charged twice.

| Command | MCP tool |
|---------|----------|
| `ut workorder sheet print <workorder-guid>` | `uteamup_workorder_sheet_print` |
| `ut workorder sheet price` | `uteamup_workorder_sheet_price` |
| `ut workorder sheet read <photo>` | `uteamup_workorder_sheet_read` |
| `ut workorder sheet reading-list` | `uteamup_workorder_sheet_reading_list` |
| `ut workorder sheet reading-get <reading-guid>` | `uteamup_workorder_sheet_reading_get` |
| `ut workorder sheet reading-set-code <reading-guid> --code CODE` | `uteamup_workorder_sheet_reading_set_code` |

An unclear line is marked and never shows a guess. A signature on paper is not
an electronic signature. Use `reading-set-code` when the status is `NeedsSheet`.

Nothing is recorded on the work order until a signed-in person approves the
values in the web or mobile app. The CLI cannot approve or reject. If the photo
has been archived or removed, approval stops with `sheet_photo_unavailable`.
Restore the photo or reject the reading there.

## Work permit status and revocation

```sh
ut permit status --workorder "$WORKORDER_GUID"
ut permit revoke "$PERMIT_GUID"
```

- **`permit status`** needs `WorkPermit.Read`. It shows the status, start and end
  of each permit linked to the work order, at most 100. An empty list means that
  no permit is linked. It does not say that no permit is needed or that the work
  is safe. An unknown work order GUID also gives an empty list. If the command
  fails, treat the status as unknown.
- **`permit revoke`** needs `WorkPermit.Update`. It asks for `y` in a terminal
  before it sends anything, and no flag skips the question. The server refuses a
  permit that is already completed or revoked. After a connection or server
  error, check the permit with `ut permit get` before you try again.
- Approving, completing and verifying a lockout stay in the app.

## Repair, overhaul or replace (Preview)

With WarrantyRecovery enabled, use `ut asset repair-replace ASSET_GUID --years 5`
to inspect recorded repairs and the current replacement plan. To calculate
a comparison without saving a decision, run

```sh
ut asset repair-options "$ASSET_GUID" --years 5 --rows-file options.json
```

The same period of 1–10 years applies to past records and future estimates.
This example deliberately leaves some costs unknown.

```json
[
  {"option":"Repair","cost":"Repairs","source":"History"},
  {"option":"Overhaul","cost":"Initial","source":"Estimate","amount":520000,"currency":"ISK"},
  {"option":"Replace","cost":"Initial","source":"Plan","planGuid":"b5d58021-8a76-4911-88e3-b5c103f8a907"}
]
```

Use the plan GUID returned for this asset. Include one row for each known
cost for each of `Repair`, `Overhaul` and `Replace`. Use `Initial` for the
purchase and labour, `Repairs` for later maintenance excluding the initial
job, `Energy` and `Downtime` for running costs, and `Disposal` only for
replacement. Each estimate covers the entire period in one active currency.
Enter zero only when you know that the cost is zero.

`History` is optional and projects prior recorded repairs once for the repair
option. `Plan` uses the active replacement estimate. Neither accepts an amount
override. Missing rows, unavailable references and mixed currencies prevent
ranking. A tie returns every lowest estimate. The input row numbers start at 1.
The result creates no budget, claim or purchase order.

## Sensor sources and energy after repair

Connect a vendor sensor to one asset, then read what the signals and energy meters found.

```sh
ut signal-source create --name "Pump vibration" --asset-guid "$ASSET_GUID" --token-file ./pump.token
ut signal-source test "$SOURCE_GUID"
ut signal-source revoke "$SOURCE_GUID"
ut sensor proposals
ut energy anomalies --meter-guid "$METER_GUID"
ut energy effect "$WORKORDER_GUID"
```

UteamUP issues the source token once. `create` saves it to a new file that only you
can read, and never prints or logs it. Give it to the vendor through a secure channel.
If you lose it, revoke the source and create a new one.

The vendor sends signals to `/api/sensor-feed/{tenantGuid}/{sourceGuid}` with the token
in the `X-Signal-Token` header. `create` shows both GUIDs.

`effect` is `yes`, `no` or `uncertain`: whether energy use fell after the repair. It says
nothing about your bill. Signal names and causes come from the vendor and are unverified.
Approve or reject a proposal in the app. The CLI cannot do it.

| Command | Feature | Permissions |
|---------|---------|-------------|
| `signal-source` | IoT Integration | `IOT.Create`, `Asset.View`, `TenantApiKey.Create` |
| `sensor proposals` | IoT Integration | `IOT.View`, `Asset.View` |
| `energy anomalies` | Sustainability | `EnergyAnomaly.Read`, `Asset.View` |
| `energy effect` | Sustainability | `EnergyAnomaly.Read`, `Asset.View`, `WorkOrder.View` |

Without `EnergyReading.Read`, `points`, `before` and `after` are empty.

## Business Central links

Read the saved link between a UteamUP record and Business Central. The kind is
`purchaseOrder`, `supplierInvoice` or `stockItem`. You need the Enterprise plan,
the Business Central integration and `Stock.View`. Orders and invoices also need
`StockPurchaseOrder.View`.

```sh
ut accounting-link show purchaseOrder "$RECORD_GUID"
ut accounting-link find supplierInvoice "PI-1042"
ut accounting-link status stockItem "$RECORD_GUID" -o json
ut accounting-link retry purchaseOrder "$RECORD_GUID" --revision "$REVISION" --confirm
```

`show` and `status` read the same saved record and do not contact Business
Central. They print `(no data)`, or `null` with `-o json`, when no link exists.
`find` matches the exact number and returns up to 50 records.

Retry only when the status is `failed`, with the `revision` you just read. It also
needs `StockPurchaseOrder.Update`, or `Stock.Update` for a stock item. The server
refuses every other state and any failure that may have reached Business Central.
Never resend an `uncertain` link. If the record has changed since approval, the
command fails and the link becomes a `conflict`. After a timeout, read the status
before trying again.

The CLI cannot request or approve a link. A signed-in person does that in the web
app.

## IT problems

An IT problem groups related alerts, so one failed switch gives you one case
instead of ten alerts. You need the IT Management feature and
`ITManagement.View`. Every command except `list`, `show` and `history` also needs
`ITManagement.Alert.Update`.

```sh
ut it problem list
ut it problem show "$PROBLEM_GUID" -o json
ut it problem history "$PROBLEM_GUID"
ut it problem take "$PROBLEM_GUID"
ut it problem merge "$KEEP_GUID" --source-problem-guid "$CLOSE_GUID"
ut it problem split "$PROBLEM_GUID" --alert-guid "$ALERT_1" --alert-guid "$ALERT_2"
ut it problem snooze "$PROBLEM_GUID" --until 2027-01-10T08:00:00Z
ut it problem confirm "$PROBLEM_GUID" --cause-alert-guid "$ALERT_GUID"
```

`cause` is a guess until `causeConfirmed` is true. `list` hides resolved
problems unless you add `--include-resolved`. Use `-o json` to see every alert
GUID and the history.

`merge` keeps the first problem and closes the source. `split` returns the new
problem, and each problem must keep an active alert. Later matching alerts
follow both choices. `snooze` mutes ordinary notifications, but new critical
alerts still notify.

`history` (Preview) shows earlier times the same fault happened, what fixed it and
how long that held. It is free. A note is free text from the alert, not an answer.
A person answers what fixed it on the problem's page in UteamUP.

`confirm` can also link a root cause analysis with `--root-cause-analysis-guid`.
That needs the Root Cause Analysis feature and `RootCauseAnalysis.Read`. Pass
the GUID again when you confirm later, or the link can be removed.

## Permits, near misses and audit evidence

```sh
ut permit clashes "$PERMIT_GUID"
ut permit history --location-guid "$LOCATION_GUID" --asset-guid "$ASSET_GUID"
ut nearmiss add "A pallet fell next to the walkway" --location-guid "$LOCATION_GUID"
ut audit search --scheduled-on-or-after-utc 2027-03-01T00:00:00Z --scheduled-before-utc 2027-04-01T00:00:00Z
ut evidence-pack create "$AUDIT_GUID"
ut audit measurement-add "$AUDIT_GUID" --metric Pressure --unit bar --value 9.6 --minimum 2 --maximum 10 --warning-margin 0.5
ut audit measurements "$AUDIT_GUID"
ut capa failure-comparison "$CAPA_GUID" --asset-guid "$ASSET_GUID"
ut capa failure-comparison-capture "$CAPA_GUID" --asset-guid "$ASSET_GUID"
```

| Command | Permissions |
| --- | --- |
| `permit clashes` | `WorkPermit.Read` |
| `permit history` | `WorkPermit.Read`, `SafetyIncident.Read` |
| `nearmiss add` | `SafetyIncident.Create`, and `Document.View` with a photo |
| `evidence-pack create` | `Quality.View`, `QualityAudit.View`, `Quality.Export` |
| `audit measurements` | `Quality.View`, `QualityAudit.View` |
| `audit measurement-add` | The same, and `QualityAudit.Execute` |
| `capa failure-comparison` | `Quality.View`, `CAPA.View`, `AssetFailure.View` |
| `capa failure-comparison-capture` | The same, and `CAPA.ReviewEffectiveness` |

- **Overlapping permits:** an empty list does not approve the permit or assess
  the work. If the command fails, treat the overlaps as unknown. The server
  checks again and refuses approval with `work_permit_clash` or
  `work_permit_window_invalid`. Approval stays in the app.
- **Earlier incidents:** at most five lines, without names or descriptions. The
  table uses the language in `LC_ALL`, `LC_MESSAGES` or `LANG` (13 languages,
  otherwise English). JSON and YAML keep the codes, such as `near_miss`.
- **Near misses:** the CLI prints the `--client-guid` it generates. After an
  uncertain result or `near_miss_retry`, repeat the command with the same GUID,
  text, time, location, asset and `--document-guid`. A new GUID records a second
  event. Do not upload the photo again. `ut safety list` shows the total for the
  whole company as `nearMissTotal`, whatever the page or status filter.
- **Evidence packs:** search for the audit first. If several audits match the
  dates, choose one yourself. Repeat the command with the printed
  `--idempotency-key` to read the status of the same package.
- **Measurements:** the server sets `WithinLimits`, `Warning` or `LimitReached`.
  Values can only be added while the audit is in progress, by an accepted,
  independent member of the audit team.
  The table rounds to two decimals. Use `-o json` for exact values.
- **CAPA comparison:** capture needs a completed effectiveness window. It counts
  recorded failures in two equal periods and never approves the CAPA.

## Server events (Preview)

See what your servers reported without reading their logs. UteamUP stores the kind
of event and how often it happened, never the log text. You need the IT Management
feature, an active IoT plan and `ITManagement.View`.

```sh
ut it events search --query SQL-01 --from 2026-12-30T22:00:00Z --to 2026-12-31T06:00:00Z
ut it events show "$EVENT_GUID" -o json
ut it events rules
ut it events sources --agent-guid "$AGENT_GUID"
```

`search` covers the last 24 hours unless you choose a range of up to 31 days. Times
are when UteamUP received the event, and need a timezone. `slowDays` on a disk failure
counts the days in the week before when that server reported slow storage. It shows
timing, not cause.

An event can become work. These commands also need `ITManagement.Alert.Update`:

```sh
ut it events draft "$EVENT_GUID" --template-guid "$TEMPLATE_GUID"
ut it events workorder "$EVENT_GUID" --template-guid "$TEMPLATE_GUID"
ut it events comment "$EVENT_GUID" --workorder-guid "$WORKORDER_GUID"
```

`draft` waits for a person to approve it. `workorder` creates the order at once. Both
need `WorkOrder.Create` and an approved template. `comment` needs `WorkOrder.Update`
and `Comment.Create`, and adds a new comment each time.

Log collection is off until you choose sources and accept the cost. Changing it needs
a personal sign-in with `ITManagement.Connection.Manage`. Get the estimate first, then
pass the same amount:

```sh
ut it events sources --agent-guid "$AGENT_GUID" --daily-limit 500 -o json
ut it events sources-set "$AGENT_GUID" --source windows --retention-days 30 \
  --daily-limit 500 --accepted-cost-per-day "$ESTIMATED_COST_PER_DAY"
ut it events sources-off "$AGENT_GUID"
```

`sources-set` replaces the whole selection. If the price has changed since your
estimate, it is refused and nothing changes.

## IT monitoring packs

Eight ready-made packs cover servers, services, disks, websites, backups,
databases, cloud and network equipment. You need the IT Management feature.
`list` needs `ITManagement.View`. The other commands need
`ITManagement.Rule.Manage`.

```sh
ut it pack list -o json
ut it pack test "$PACK_GUID"
ut it pack enable "$PACK_GUID"
ut it pack enable "$PACK_GUID" --enabled=false
ut it pack set "$PACK_GUID" --check-guid "$CHECK_GUID" --threshold 10 --free-gib 20
```

Take `packGuid` and `checkGuid` from `list -o json`. It also shows the unit,
the `minimum` and `maximum` for each threshold, and whether data arrives.
`--free-gib` applies only to the disk check and accepts 1 to 1024 GiB.

`test` estimates how often the pack would have notified you in the last seven
days. It reads stored alerts, sends nothing and changes nothing. The estimate
is incomplete when `limited` or `missingData` is true.

## Is everything in use? (Preview)

See which cloud resources are overloaded, too big, unused or attached to nothing,
and what you could save each month. UteamUP only reads the cloud. A person makes
every change.

The company needs the usage preview, IT Management and IT Cost Management. Without
the preview every command below answers 403. `list` and `show` need `CloudCost.View`.

```sh
ut it usage list
ut it usage list --kind oversized --kind unattached --status kept
ut it usage show "$FINDING_GUID"
```

`list` shows open findings and work in progress unless you choose a status. If too
little has been measured, it says so and gives the reason. Resources are then not
judged unused or too big. Suggestions for AWS and Google Cloud come from the
provider. Unused licences need `ContractCost.View`.

These commands need `CloudCost.Recommendation.Manage`:

```sh
ut it usage keep "$FINDING_GUID" --reason "Runs at month end" --ask-again-on 2027-06-30
ut it usage plan "$FINDING_GUID" --template-guid "$TEMPLATE_GUID"
ut it usage step "$FINDING_GUID" --step askOwner
```

- `keep` asks again after six months unless you choose a day within two years.
- `plan` creates a work order from an approved template and also needs
  `WorkOrder.Create`. If one is already open, you get that one. When `workorderGuid`
  is empty, nothing was created and `message` says why.
- `step` records that a person did the current step of retiring a resource:
  `askOwner`, `turnOff`, `wait`, `confirmBackup`, `removeDns` or `delete`. `show`
  lists the steps that apply. The wait lasts 30 days.

## Checklist drafts from a recording

Show the current credit ceiling first. This step uploads nothing:

```sh
ut checklist from-video pump.mp4
```

Use an MP4 or MOV of at most 20 MiB and 60 seconds. To continue, repeat the
command with the company and the exact ceiling you were shown:

```sh
ut checklist from-video pump.mp4 --tenant "$COMPANY_GUID" --max-credits "$SHOWN_CREDITS" --confirm-privacy
ut checklist video-draft "$DRAFT_GUID" --file pump.mp4 -o json
```

Use `--confirm-privacy` only with permission from everyone whose face or name
is visible, and for AI analysis of sampled frames. After a timeout, repeat the
command with the unchanged file. Identical bytes return the same draft without
a second charge. A changed company or price stops the upload.

Each step has a time range. With a local file, JSON also contains a `clip` with
its path, `startMs`, `endMs` and a `file:` link limited to that range. The local
file name is never sent. `video-draft` reads only your own draft and starts no
new analysis.

Sampling can miss hazards and safety steps. Review the whole recording in the
web or mobile app as the same user, choose the same local file, and add missing
steps before saving. The CLI and API keys cannot approve a draft.

## UPMate in IT operations (Preview)

See how much UPMate may do on its own in IT, what it did, and stop it. You need
the IT Management feature and `ITManagement.View`. `stop` needs
`ITManagement.Alert.Update`.

```sh
ut it autopilot status
ut it autopilot log --page 1 --page-size 25 -o json
ut it autopilot stop
```

`level` is the mandate an IT manager gave: `people`, `suggest` or `run`.
`effectiveLevel` is what applies now. When it is lower, `code` says why:
`stopped`, `automationPaused`, `expired` or `personLeft`.

`stop` works at once without asking, also in runs that have started. Only an IT
manager signed in on the web can give, change or resume a mandate.

## Server repairs (Preview)

```bash
uteamup it repair list
uteamup it repair get <run GUID>
uteamup it repair run --plan <plan GUID> --alert <alert GUID>
uteamup it repair approve <run GUID>
uteamup it repair approve <run GUID> --reject
uteamup it repair stop-all
uteamup it repair from-problem <problem GUID>
uteamup it repair from-problem <problem GUID> --agent <agent GUID>
```

- `run` and `approve` show the consequence and ask yes or no in a terminal. Anything but yes sends nothing.
- `run` only asks for the repair. It then waits for a signed-in person's approval. An API key cannot
  approve or reject.
- `stop-all` works at once without asking, turns repairs off and cancels everything not yet sent. A person
  turns them on again in UteamUP.
- `from-problem` shows what worked last time, the price, any draft and the repairs already made from it. This is
  free. Add `--agent` with the server's agent GUID to let UPMate draft a repair. It shows the highest price and
  asks yes or no in a terminal. Only a finished draft costs credits. A new draft replaces the old one.
- A draft runs nothing. A signed-in person edits and approves it on the problem's page in UteamUP. The CLI only
  prints the link. Without a draft the command exits with an error and says why, for example too few credits.
- Add `--json` for JSON. The question goes to stderr.
- While servers cannot receive repairs, `list` says so and `run` and `approve` refuse.

## Server playbooks (Preview)

A playbook says what happens when a service on a server fails.

```bash
uteamup it playbook list
uteamup it playbook templates
uteamup it playbook show <playbook GUID>
uteamup it playbook create --server <server GUID> --service Spooler --rule <alert rule GUID> \
  --workorder-template <template GUID> --template print-service
uteamup it playbook test <playbook GUID>
uteamup it playbook enable <playbook GUID>
uteamup it playbook disable <playbook GUID>
uteamup it playbook readiness <playbook GUID> --agent <agent GUID>
```

- A new playbook is off and asks before a repair. Use `--draft <GUID>` instead of `--template` for a finished
  UPMate workflow draft. Choose the level and the linked repair in UteamUP.
- `test` walks through the steps without sending, creating or changing anything.
- `enable` shows the steps and asks yes or no in a terminal. An API key gets a link to the page where a
  signed-in person can turn the playbook on.
- `disable` works at once without asking. A repair already sent is not undone.
- `readiness` prints the script and the command the server's administrator runs there. The CLI runs neither.
  Replace `<policy-sha256>` in the command. The saved file must match the SHA-256 exactly.
- Add `--json` for JSON. `test` and `enable` exit with an error when the steps do not pass.

## What fills up or expires

See which disks fill up, which certificates and keys expire, which backups fail
and which operating systems lose support. The soonest date comes first. You need
the IT Management feature and `ITManagement.View`, and a server version with the
upcoming list. The command only reads.

```sh
ut it upcoming
ut it upcoming --group certificates --from 2027-02-01 --to 2027-03-01
ut it upcoming --group backups -o json
```

`--group` takes `disks`, `certificates` (also keys) or `backups` (also operating
system support). `--from` and `--to` take a UTC date or a time with a timezone.
`--to` is not included, so the second example covers all of February. A problem
that exists now counts as due now.

Each line says what happens if nobody acts and what to do next. `~` marks an
estimated date. Two lists can follow, also when nothing was found:

- **Disks without a date** have too little history or no recent data.
- **Not fully read** names each source that is missing or only partly read. Do
  not take an empty list as good news for those.

Disk forecasts need the IoT Integration feature. With `-o json` you get the whole
response, with the same gaps in `unclearDisks` and `sources`.

## Fewer IT alerts and quiet nights

See which alerts disturbed most, apply suggestions in one batch and undo them,
mute for a limited time, and decide when alerts may disturb people. You need the
IT Management feature and a server version with these routes.

```sh
ut it noise --days 30 --top 10
ut it noise -o json > noise.json
ut it noise approve --summary-file noise.json --suggestion-guid "$SUGGESTION_GUID" --confirm -o json > approval.json
ut it noise undo --approval-file approval.json --confirm

ut it mute --alert-guid "$ALERT_GUID" --until 2027-02-01T08:00:00Z --confirm
ut it oncall --schedule-guid "$SCHEDULE_GUID" --fallback-user-guid "$USER_GUID"

ut it noise policy -o json > policy.json
ut it noise policy-preview --policy-file policy.json --severity warning
ut it noise policy-save --policy-file policy.json --confirm
```

| Command | Permissions |
|---------|-------------|
| `it noise`, `it noise policy-preview` | `ITManagement.View` |
| `it noise approve`, `it noise undo` | `ITManagement.Rule.Manage` and `ITManagement.Alert.Update` |
| `it mute` | `ITManagement.Alert.Update` |
| `it oncall`, `it noise policy` | `ITManagement.View` and `OnCall.View` |
| `it noise policy-save` | `ITManagement.View`, `OnCall.View` and `ITManagement.Rule.Manage` |

- **Approve** takes up to 15 suggestions, or `--all`. The server checks them again
  and skips any that no longer match, so compare `appliedCount` with what you chose.
- **Undo** needs the token from the approval, and only the person who approved can
  use it. Rules and alerts that were changed after the approval are left alone.
- **Mute** takes one of `--alert-guid`, `--rule-guid` or `--fingerprint`, and always
  ends: `--until` needs a timezone and can be at most 90 days ahead. Muted alerts
  stay in the history and in `it noise`. Fingerprints are in the JSON output.
- **Policy** is replaced as a whole, so edit a saved copy. Times are local to
  `timeZoneId`, and at night only `critical` may disturb. The preview uses the
  current time and saves nothing.

## Cloud services and outages (Preview)

See one plain status for every cloud service, and whether a fault is at the cloud
provider or on your side. You need the IT Management feature and
`ITManagement.View`. The commands only read. Only Azure is read so far.

```sh
ut it cloud outages
ut it cloud list --attention
ut it cloud list --status providerOutage --search web
ut it cloud show web-prod-01
ut it cloud show 11111111-2222-3333-4444-555555555555 -o json
```

`outages` answers first: the cloud provider, your side, both, or that it cannot
tell. The next line always says how many services are not known. Those may be
broken too. Connections that are not fully read are named, also when no fault was
found.

`show` takes a GUID or the exact name. If several services have the name, nothing
is shown and you get their GUIDs to choose from.

A 404 from `list` or `outages` means that the preview is not turned on, not that
you have no cloud services. From `show` with a GUID it can also mean that no
service has that GUID.

`--status` takes `healthy`, `failing`, `down`, `providerOutage`, `maintenance`,
`off`, `offStillBilled`, `reclaimed`, `sleeping`, `startsItself`, `changing`,
`recovering`, `noAccess`, `removed` or `unknown`. Use `--include-removed` with
`removed`. With `-o json` you get these keys and the whole response.

## Articles for IT services (Preview)

Each IT service has a list of what can go wrong, with one article per incident. An
article shows how to fix it by hand, automatically and with UPMate. You need the IT
Management and Knowledge Management features, `ITManagement.View` and
`KnowledgeArticle.View`.

```sh
ut it knowledge services
ut it knowledge service <service-guid>
ut it knowledge show incident <incident-guid>
ut it knowledge show alert <alert-guid>
```

An incident without an article is `Missing`. A step is `Not tested` until a completed
job or a resolved alert confirms it. Names and text come from logs: the CLI shows them
and never runs them.

UPMate can write a draft. The first command is free and shows what UPMate would read
and the highest price. The second one starts the draft with the same version and price:

```sh
ut it knowledge draft <incident-guid>
ut it knowledge draft <incident-guid> --draft-version <guid> --max-credits 5 --confirm
```

A draft can take up to three minutes. It is never published by itself, and an article
that a person edited or approved only gets a suggested change. The command fails if no
draft was written, also with `-o json`.

Read the article and the suggestion before you decide. Use the review version you got:

```sh
ut it knowledge review <incident-guid>
ut it knowledge accept-change <incident-guid> --review-version <guid> --confirm
ut it knowledge dismiss-change <incident-guid> --review-version <guid> --confirm
ut it knowledge publish <incident-guid> --review-version <guid> --confirm
```

Drafts and decisions need `KnowledgeArticle.Update`, and a new article also needs
`KnowledgeArticle.Create`. To publish, or to change a published article, you need
`KnowledgeArticle.Publish`. If something changed after you read it, nothing is decided
and you are asked to review it again.

## Purchase questions (Preview)

With the private preview enabled, ask a defined question using the active company.
You need UPMate, stock and purchase-order access. These read-only questions do not
start a paid AI analysis. A company can limit which stock locations you see.

```sh
ut ask "Hvaða birgðir kostuðu mest í ár?"
ut ask "Hvaða pantanir eru of seinar?"
ut ask stock.spend --from 2026-09-01 --through 2026-09-30 -o csv
ut ask stock.late -o json
```

The table groups approved order lines by category and currency. It uses the order
date and the recorded price. Tax inclusion is unknown. Source links are relative
to the company app. Read the gaps before comparing totals. Missing prices are
excluded. A missing delivery date cannot establish a delay. See the next 50 source
orders with `--page 2`. The summary covers all pages. Choose a shorter period if
the full result exceeds the limit of 10,000 lines.

Get a supported answer as CSV every Monday at 08:00 company time. It goes only to
your own confirmed email. Saving and stopping require `--confirm`. API keys cannot
subscribe.

```bash
ut ask weekly save stock.late --confirm
ut ask weekly list
ut ask weekly stop <schedule-guid> --confirm
```

## IT flows

Draft, test and publish IT workflows from the terminal. They are the same workflows
as in the web builder and follow the same roles, plan and AI credits.

```sh
ut it flow price
ut it flow create --from "When a server alert opens, read the server and notify the IT team" --max-credits 5
ut it flow test <flow-guid>
ut it flow publish <flow-guid>
```

`create` saves a draft that is turned off. If the price is above `--max-credits`,
the command shows the price and uses nothing. `edit` and `publish` first show what
would change and print the exact command to confirm it. That command names the
revision you reviewed, so a newer change by someone else is never overwritten or
published. Publishing does not turn a workflow on.

Change a draft in words or as a file:

```sh
ut it flow edit <flow-guid> --instruction "Wait 10 minutes before notifying" --max-credits 5
ut it flow show <flow-guid> --graph > flow.json
ut it flow edit <flow-guid> --file flow.json
```

Add a step that calls another service. An IT manager first allows the service and
stores its key in the web app; keys are never entered or shown in the CLI:

```sh
ut it flow step services
ut it flow step values --file answer.json
ut it flow step test --config step.json --input Entity_Title=web-01
ut it flow step add http <flow-guid> --config step.json --after <node-id>
```

`values` lists what a sample answer offers. `test` runs GET for real. POST, PUT, PATCH
and DELETE are never sent from the CLI; their values are read from `sampleResponse` in
the step file. `add http` shows the change and saves it to the draft only when you
confirm. See `ut it flow step --help` for the step file.

Run the published version, follow it and continue after a failure:

```sh
ut it flow run <flow-guid>
ut it flow runs <flow-guid> --status failed
ut it flow detail <run-guid>
ut it flow rerun <run-guid> --step <step-guid>
```

`rerun` continues from the failed action and does not repeat completed steps.
See `ut it flow --help` for repeated and parallel actions, time limits, failure
paths and reading an IT resource.

UteamUP pauses an IT workflow after three failures in a row, or fewer if your company
settings say so. Find the cause and review a
proposed repair:

```sh
ut it flow diagnose <flow-guid>
ut it flow versions <flow-guid>
ut it flow approve <flow-guid>
ut it flow rollback <flow-guid>
```

`diagnose` is free, runs nothing and shows the old and new resource GUID of the
failed step side by side. The comparison with earlier runs does not prove that a
repair works. `approve` and `rollback` show the repair and print the exact command
to confirm it. Approving publishes the repair and turns the workflow back on.
Rolling back restores the previous version and leaves the workflow paused. Both
need a person signed in as themselves; API keys are refused.

## IT service map

See which servers and network devices depend on each other, and how UteamUP knows.
Reading needs the IT Management feature and `ITManagement.View`.

```sh
ut it map show
ut it map show --view service
ut it map links <asset-guid>
ut it map impact <asset-guid>
```

`show` lists the assets, services and coverage. `links` lists the neighbours of one
asset with ports and evidence:

| Evidence | Meaning |
|----------|---------|
| Measured | Seen in traffic or on the network |
| Recorded | Entered in UteamUP, not seen in traffic |
| Guess | A question for you. Never used for impact |

Where `USED FOR IMPACT` is `yes`, a failure of the source affects the target. Where it is
`no`, the link says nothing about failures.

`impact` shows what an outage could affect. It uses only measured links that a person
has confirmed, so an empty result does not prove that nothing is affected. The command
says when the result is cut short.

Review a proposed link with `links`, then decide with its proposal GUID:

```sh
ut it map confirm <proposal-guid> --confirm
ut it map reject <proposal-guid> --reason notRelated --confirm
```

Reasons are `notRelated`, `monitoringOnly`, `temporary` and `other`. Decisions need
`ITManagement.ServiceMap.Manage` and the Asset Groups feature. A rejected link cannot
be confirmed later. "Not found" on a decision means that the link was already decided,
cannot be confirmed (standby or hidden origin) or is outside your access.

A suggested service is only a suggestion. If you agree, choose a name and create the
group yourself with the asset GUIDs from `show`, or add them to an existing group:

```sh
ut asset-group create --name "Payroll" --kind System --member-asset-guid <asset-guid>
ut asset-group members-add <group-guid> --asset-guid <asset-guid>
```

Use `-o json` for the complete response.

## Stock demand and supplier replies (Preview)

Both previews are off by default. The server checks your company, stock
locations and permissions on every request. A denied request returns error 403
and no data.

```sh
ut stock demand --months 6
ut stock po-answers
ut stock po-answers --before "$CURSOR"
ut stock po-answers --order-guid "$ORDER_GUID"
```

`stock demand` covers 1 to 6 months and needs access to all stock locations.
Resolve missing evidence before relying on the totals. When you may create
drafts, the result includes a review value. A signed-in buyer can then run

```sh
ut stock demand-drafts --months 6 --review "$REVIEW" --confirm
```

This creates drafts only. Approve and send each order separately. An API key
cannot create these drafts. If the server returns error 409, read the demand
again before confirming. Never pass a review value to an assistant.

`stock po-answers` lists up to 25 of the latest replies per page. Keep following
the cursor while one is shown, even if a page is empty. If your stock access is
limited to certain locations, use `--order-guid`. Suggestions from supplier email
appear only for a single order. Neither replies nor suggestions change the order.

## Stock desk (Preview)

Say what you took, returned, received, moved or counted, in Icelandic or English.
The stock desk is off by default for each company. You need `Stock.View` and
`StockTransaction.Create`. Moving stock also needs `Stock.Update`.

```sh
ut stock desk "tók 2 legur í verk 1042"
ut stock desk undo
ut stock desk undo "$BATCH_GUID"
```

The command shows every movement, asks about anything unclear and records the
whole batch after one yes. Type `x` to leave a line out or `q` to stop. A large
movement can wait for approval, and stock does not change until it is approved.

If the sentence cannot be read, you see the price of reading it with AI and
choose whether to use it. Nothing else here uses AI credits.

Without a terminal the command shows the preview and stops. It never confirms,
and it leaves the confirmation token out of JSON and YAML. Undo also needs a person in a terminal.

If the answer is lost, run the same sentence again with the `--operation-guid`
that the command shows. The batch is recorded only once. Undo without a GUID
takes your latest batch from the last 24 hours. It undoes the whole batch or
nothing, and is refused if any of the items has moved since.

## Idle stock

List stock that has not moved for a number of months, highest value first, with
a suggested next step. The figures come from the latest night run.

```sh
ut stock sleeping --months 24
ut stock sleeping --action Sell --currency ISK
ut stock keep "$ITEM_GUID" --reason "Spare for the old press"
ut stock sell "$ITEM_GUID" --price 12500 --currency ISK
```

Amounts are shown per currency and are never added together. An item without a
usable price is shown as `price missing`, not 0, and is not part of any amount.

With an API key, `keep` and `sell` only leave a proposal for a person to confirm.
A signed-in person can confirm `keep` in a terminal. `sell` never sells or lists
anything: a signed-in person counts the item and sells it on the idle stock page
in the web app. A part for a critical machine cannot be sold.

Reading needs `Stock.View`. `keep` and `sell` need `Stock.Update`.

## Ask the machine

Find a fault code in the current manuals linked to an asset and in its latest
matching completed repair. Text search is free and does not use AI.

```sh
ut asset ask <assetGuid> E-21
ut asset ask <assetGuid>                                       # current prices
ut asset ask <assetGuid> --photo screen.jpg --photo-credits 1  # read the code from a photo
ut asset ask <assetGuid> E-21 --summary-credits 2              # AI picks the paragraph
```

The result shows the whole page, its page number and version, and the recorded
repair. Read the full page, including its safety text, before you start work.
Manuals that are not fully read are listed with the estimated price of reading them.

The two paid options run only when the credits you give match the current price.
Without `--photo-credits` the photo stays on your machine and the command shows
the price. Photos can be JPEG, PNG or WebP, up to 5 MiB.

You need `Asset.View` and `AI.Use`. Manuals also need `Document.View`, and repairs
follow your work order access.

## AI credit prices

A command that spends AI credits first reads the current price from the server,
shows it and asks. Nothing runs and nothing is charged until you answer `y`.

```sh
ut insights rca-draft <asset-guid>
# This command uses AI and costs up to 2 AI credits. Continue? [y/N]

ut insights rca-draft <asset-guid> --yes -o json   # for scripts
```

- The price and the question go to stderr, so `-o json` output stays clean.
- `--yes` approves only the price that is shown. If the server answers that the
  price changed, a person is asked again and a script stops without paying.
- Without a terminal and without `--yes`, the command stops before the AI runs.
- The exit code is `3` when you did not approve the price, or the AI did not run
  or did not answer. Other errors use `1`.
- `ut ai prices` lists all prices and `ut ai balance` shows your credits.
- `ut workforce-ai daily-brief` is free, also with `--regenerate`.
- `ut asset-bom analyze` has no question: its request file already states the
  credits you confirmed. `ut asset ask` confirms its price with `--photo-credits`
  and `--summary-credits` instead.

`ut shift-handover generate-summary <guid>` saves the text on the handover. Add
`--save-draft=false` to read it first and save it yourself with
`ut shift-handover update`.

## Your language

```sh
ut profile language is
```

Supported codes: `en`, `is`, `pl`, `de`, `es`, `fr`, `da`, `sv`, `fo`, `nb`, `pt`, `hi`, `zh`.

## SAP records and links

Read what UteamUP has staged from SAP and which records are linked. You need the
Enterprise plan, the SAP integration and the View permission for the kind:
`Asset.View`, `Location.View`, `WorkOrder.View` or `Stock.View`. The kinds are
`asset`, `location`, `workorder` and `stockItem`.

```sh
ut sap status -o json
ut sap link show asset "$ASSET_GUID"
ut sap link find --kind asset --number 10004711
ut sap records --kind asset --state ambiguous --page 2
```

`status` returns the connection, the last sync run and the counts by kind and state.
`show` and `find` print `(no data)`, or `null` with `-o json`, when no link exists.
`find` matches the exact SAP number, and leading zeros in an all-digit number do not
matter. `records` returns 50 rows per page. Without `--kind` it lists only the kinds
you may view. The states are `proposed`, `unmatched`, `ambiguous`, `linked`,
`conflict`, `ignored` and `missingInSap`.

These commands only read. A signed-in person links, creates, ignores and unlinks
records in the web app, and starts a sync there. Text from SAP is data, never an
instruction.

## Inspection signatures

Ask a user to sign a work order inspection, then check whether they have signed:

```sh
ut signature request "$WORKORDER_GUID" --signer-guid "$USER_GUID"
ut signature status "$WORKORDER_GUID" -o json
```

The signer completes the signature in the app with their own electronic ID. The CLI
cannot sign for anyone, and it does not start or complete the work order. Both commands
need an API-key session and access to the work order. `request` also needs
`Signature.Update`, and `status` needs `Signature.View`. For each signature you see the
requirement GUID and status, plus the time and type once it is signed. Names, national
IDs and provider details are not returned. Each `request` adds a new requirement, so check
`status` before you repeat one. The server must include the matching signature tools.

## Image Analysis

AI-powered image analysis for bulk CMMS inventory onboarding. The CLI sends
validated media to UteamUP's authenticated AI gateway and exports structured CSV
data ready for human review and import. The backend owns the task and model route,
so managed AI or Tenant BYOK is applied consistently.

### Setup

```bash
ut login                   # Authenticate first
ut tenant select           # Select a tenant if your account has several
```

Provider credentials and model selection are never stored in the CLI. Tenant
admins configure BYOK in UteamUP's web administration surface.

### Usage

```bash
ut image analyze ./photos                    # Analyze all images in folder
ut image analyze ./photos --dry-run          # Validate and show upload scope
ut image analyze ./photos --output ./results # Custom output directory
ut img analyze ./photos --no-rename          # Keep original filenames
ut img analyze ./photos --resume             # Resume interrupted analysis
ut img analyze ./photos --timeout 10m         # Per-request timeout
```

### What It Does

1. **Scans** folder for images (JPG, PNG, HEIC, WebP, TIFF, BMP)
2. **Detects** iPhone edit pairs and duplicates automatically
3. **Uploads safely** through an authenticated, HTTPS-only UteamUP endpoint
4. **Classifies** each image as asset, tool, part, chemical, or unclassified
5. **Extracts** CMMS fields: name, serial number, model, manufacturer, condition, etc.
6. **Detects multiple entities** per image (e.g., a machine with visible parts)
7. **Links relationships** — parts/tools/chemicals linked to parent assets via `related_to`
8. **Preserves local GPS** coordinates from EXIF without calling mapping services
9. **Groups** duplicate images of the same item across photos
10. **Exports** review CSVs and a summary report
11. **Renames** images with descriptive filenames when enabled

### CSV Output

| File | Contents |
|------|----------|
| `assets.csv` | Equipment, machinery, vehicles with vendor/location links |
| `tools.csv` | Handheld tools and instruments |
| `parts.csv` | Spare parts and components |
| `chemicals.csv` | Chemical products with GHS/safety data |
| `vendors.csv` | Deduplicated manufacturers detected in governed analysis results |
| `locations.csv` | Locally extracted GPS and model-suggested location data |
| `summary_report.md` | Analysis summary with counts and timing |

### Requirements

- Must be logged in (`uteamup login`)
- An authenticated tenant with permission to use the inventory AI task
- HTTPS backend URL, except where local-development policy explicitly permits otherwise
- Images no larger than 15 MB each

---

## Video Analysis

AI-powered video analysis for CMMS inventory. Walk through a facility recording video, and the analyzer identifies equipment, tools, parts, and chemicals with timestamps.

### Usage

```bash
ut video analyze ./videos                    # Analyze all videos in folder
ut video analyze ./recording.mp4             # Analyze a single video
ut video analyze ./videos --dry-run          # Validate and show upload scope
ut vid analyze ./videos --timeout 10m         # Per-request timeout
```

### Supported Formats

| Format | MIME Type | Action |
|--------|-----------|--------|
| MP4 | video/mp4 | Analyzed by video pipeline |
| MOV | video/quicktime | Analyzed by video pipeline |
| GIF | image/gif | Routed to image analyzer |

### What It Does

1. **Validates** files via magic byte MIME detection (not extensions)
2. **Streams** video to the authenticated UteamUP AI gateway
3. **Analyzes** video frames for CMMS entities with timestamp detection (MM:SS)
4. **Extracts GPS** from MP4/MOV container metadata (©xyz and ISO 6709 atoms)
5. **Deduplicates** entities across frames (temporal, 30s window) and across videos (grouping)
6. **Exports** the same review CSV format as the image analyzer

### Authentication & Tenant Required

Video analysis requires UteamUP login and an active tenant subscription plan:

```bash
ut login                   # Authenticate first
ut tenant select           # Select which tenant to use (if you have multiple)
ut video analyze ./videos  # Tenant + plan validated automatically
```

### Video Analysis Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--output` | `-o` | Output folder for CSVs | `./Output` |
| `--dry-run` | | Validate files and show upload scope only | `false` |
| `--config` | | Config YAML override | |
| `--similarity-threshold` | | Grouping threshold (0.0-1.0) | `0.75` |
| `--confidence-threshold` | | Min classification confidence | `0.5` |
| `--timeout` | | Maximum time for each backend request | `10m` |

### Advanced Flags Explained

#### `--resume` — Continue from Checkpoint

Resumes a previously interrupted analysis after a failure, cancellation, or
process restart. Already processed image hashes are skipped.

```bash
# Day 1: Processing is interrupted
ut image analyze ./photos
#   Checkpoint saved

# Day 2: Resume where you left off
ut image analyze ./photos --resume
#   Already processed images are skipped
```

Budget enforcement and model eligibility are server-side. The CLI reports the
usage receipt returned by UteamUP; it never guesses provider pricing. A dry run
therefore reports validated upload scope, not a fabricated cost estimate.

#### `--similarity-threshold` — Grouping Sensitivity

Controls how aggressively the deduplication groups similar entities. Lower values = more aggressive merging, higher values = more separate entries.

```bash
# Default (0.75): balanced — groups obvious duplicates
ut image analyze ./photos
#   3 photos of the same pump → 1 group
#   2 similar-looking valves → 2 separate entries (not similar enough)
#   assets.csv: 45 rows

# Lower threshold (0.5): aggressive — groups loosely similar items
ut image analyze ./photos --similarity-threshold 0.5
#   3 photos of the same pump → 1 group
#   2 similar-looking valves → 1 group (merged!)
#   assets.csv: 38 rows (fewer, more merged)

# Higher threshold (0.9): conservative — only exact matches
ut image analyze ./photos --similarity-threshold 0.9
#   3 photos of the same pump → maybe 2 groups (if names differ slightly)
#   assets.csv: 52 rows (more, less merging)
```

**How similarity is calculated (6 weighted signals):**

| Signal | Weight | Match Type |
|--------|--------|------------|
| Serial number | 0.40 | Exact match |
| Model number | 0.20 | Exact match |
| Name | 0.20 | Fuzzy (Levenshtein ratio) |
| Description | 0.10 | Fuzzy (Levenshtein ratio) |
| Perceptual hash | 0.05 | Visual similarity |
| Brand | 0.05 | Exact (case-insensitive) |

Two items with matching serial + model = 0.60 score → grouped at default 0.75? No. Add fuzzy name match (0.18) = 0.78 → grouped.

#### `--confidence-threshold` — Classification Filtering

Sets the minimum AI confidence score (0.0-1.0) required to classify an entity. Below this threshold, entities are marked as "unclassified" and exported to a separate review file.

```bash
# Default (0.5): accepts most classifications
ut image analyze ./photos
#   "Industrial Pump" (confidence: 0.95) → assets.csv ✓
#   "Metal Object" (confidence: 0.45) → unclassifieds.csv (flagged for review)
#   "Pipe Fitting" (confidence: 0.72) → parts.csv ✓
#   assets.csv: 40 rows, unclassifieds.csv: 3 rows

# Higher threshold (0.8): only high-confidence results
ut image analyze ./photos --confidence-threshold 0.8
#   "Industrial Pump" (confidence: 0.95) → assets.csv ✓
#   "Metal Object" (confidence: 0.45) → unclassifieds.csv
#   "Pipe Fitting" (confidence: 0.72) → unclassifieds.csv (now below threshold!)
#   assets.csv: 30 rows, unclassifieds.csv: 13 rows

# Lower threshold (0.3): accept everything the AI suggests
ut image analyze ./photos --confidence-threshold 0.3
#   Almost nothing goes to unclassified
#   assets.csv: 43 rows, unclassifieds.csv: 0 rows
#   ⚠ May include some misclassifications
```

**Recommendation:** Start with the default (0.5), review `unclassifieds.csv`, then adjust up if you're getting too many false positives or down if too many items are flagged.

---

## Tenant Management

Manage the tenants you have access to. Required for video analysis and other tenant-scoped features.

```bash
ut tenant show             # List all tenants (name, GUID, plan, status)
ut tenant list             # Same as show (alias)
ut tenant ls               # Same as show (alias)
ut tenant select           # Interactive picker — saves to config + updates active token
```

When you have multiple tenants, `ut tenant select` presents a numbered list:

```
Select a tenant for demo@iteggs.com:

  * 1. Acme Corp [Professional]
    2. Test Org [Starter]

Select tenant (1-2): 1

Active tenant set to: Acme Corp (abc123-def456...)
```

The selected tenant is saved to your config profile (`tenantGuid`) and immediately reflected in `ut auth status`.
Use `ut tenant select` so membership is checked and the cached authenticated
tenant is updated atomically.

---

## Configuration

Config is stored at `~/.uteamup/config.json`. Supports multiple profiles for different environments.

### Config File Structure

```json
{
  "activeProfile": "production",
  "profiles": {
    "production": {
      "name": "Production",
      "apiKey": "<32-char API key>",
      "secret": "<64+ char secret>",
      "baseUrl": "https://api.uteamup.com",
      "trustedBlobOrigins": ["https://blob.internal.example:8443"],
      "logLevel": "INFO",
      "requestTimeout": 30000,
      "maxRetries": 3,
      "tenantGuid": "<optional tenant GUID override>"
    },
    "development": {
      "name": "Development",
      "apiKey": "<dev API key>",
      "secret": "<dev secret>",
      "baseUrl": "https://localhost:5002",
      "logLevel": "DEBUG",
      "requestTimeout": 30000,
      "maxRetries": 1,
      "tenantGuid": "<optional tenant GUID override>"
    }
  }
}
```

### Environment Variable Overrides

Environment variables override config file values (same names as the MCP server):

| Variable | Description |
|----------|-------------|
| `UTEAMUP_API_KEY` | API key (32 characters) |
| `UTEAMUP_SECRET` | API secret (64+ characters) |
| `UTEAMUP_API_BASE_URL` | API endpoint URL |
| `UTEAMUP_LOG_LEVEL` | Log level: TRACE, DEBUG, INFO, WARN, ERROR |
| `UTEAMUP_TENANT_GUID` | Override tenant GUID |

Legacy AI-provider keys are removed from the config file automatically when it
is loaded. Provider credentials belong in UteamUP web administration, not on a
CLI workstation.

### Profile Management

```bash
uteamup config init              # Create config interactively
uteamup config show              # Display current config (secrets redacted)
uteamup config set baseUrl https://localhost:5002   # Change a value
uteamup config profile development   # Switch active profile
```

---

## Authentication

You must authenticate before running any command (except `login`, `version`, `config`, `completion`).

### Method 1: Interactive Login (email/password)

```bash
uteamup login
# or
ut login
```

Prompts for email and password. Calls the backend login endpoint and receives a JWT token.

### Method 2: API Key Auth (OAuth 2.0 + PKCE)

```bash
uteamup login --api-key-auth
# or
ut login --api-key-file key.txt --api-secret-file secret.txt
```

Uses the same OAuth 2.0 + PKCE flow as the MCP server. Requires an API key (32 chars) and secret (64+ chars) from the UteamUP backend.

The API key and secret are read without echo, or from owner-only files.

### Method 3: Web Sign-In (Microsoft, Google, Apple)

```bash
ut login --browser                 # choose any sign-in on the web page
ut login --provider microsoft      # or google / apple: starts that sign-in at once
```

Opens the UteamUP web app for the selected backend in the system browser:
`api.uteamup.com` → `app.uteamup.com`, `devback.uteamup.com` → `dev.uteamup.com`,
`localhost` → `https://localhost:3000`. For any other backend, set
`UTEAMUP_WEB_BASE_URL` to the address you sign in at. Sign in with any method the web
offers, check the account and company shown, and press **Approve**. The page hands a
single-use code to a listener on `127.0.0.1`, and the CLI redeems it with its PKCE
verifier, so the code is useless to anyone else. The session then renews like a password
session; `ut logout` ends it. If no browser opens, the CLI prints the address to open on
the same computer. Press Ctrl+C or Decline on the page to cancel.

### Method 4: Company SSO (SAML)

```bash
uteamup login --saml --company iteggs --profile dev
```

Opens the system browser for the company identity provider. A protected loopback
callback and PKCE bind the result to this login. UteamUP prompts for ownership
verification or MFA when required, then stores the normal session for the selected
profile and backend. Existing company membership or a valid invitation is required.
Press Ctrl+C to cancel; retry with the same company code.

Tenant owners and configured platform administrators can configure SAML:

```bash
uteamup tenant get-saml <tenantGuid> --profile dev
uteamup tenant update-saml <tenantGuid> --configuration-file saml.json --profile dev
uteamup tenant test-saml <tenantGuid> --profile dev
```

The configuration file is a JSON object containing `companyCode`, `metadataUrl`
or `metadataXml`, optional `emailAttribute` and `nameAttribute`, and `enabled`.
Save with `enabled: false`, run the restricted browser setup test, then use
`update-saml` with `enabled: true` to activate. The setup test retains the owner's
cached session. All commands use the server's `Tenant.ManageSaml`, owner, entitlement,
and global SAML checks.

### Token Management

- Tokens are cached at `~/.uteamup/token.json` (file permissions: 0600)
- Tokens auto-refresh before expiry
- Run `uteamup auth status` to check current auth state
- Run `uteamup logout` to clear the cached token

---

## Command Reference

### Global Flags

These flags apply to all commands:

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--output` | `-o` | Output format: `table`, `json`, `yaml` | `table` |
| `--profile` | `-P` | Config profile to use | active profile |
| `--verbose` | `-v` | Enable debug logging | `false` |
| `--insecure` | | Skip TLS verification (dev) | `false` |
| `--help` | `-h` | Show help | |

### `uteamup login`

Authenticate with UteamUP.

```
Usage: uteamup login [flags]

Flags:
  --api-key-auth        Prompt for API credentials without echo
  --api-key-file        Read the API key from an owner-only file
  --api-secret-file     Read the API secret from an owner-only file
  --api-secret-stdin    Read the API secret from stdin

The `--api-key` and `--api-secret` value flags are rejected because command-line
arguments can be exposed by process listings and shell history.
```

**Examples:**
```bash
uteamup login                                              # Interactive email/password
ut login --browser                                         # Web sign-in (any method)
ut login --provider google                                 # Web sign-in starting Google
ut login --api-key-auth                                   # Protected API credential prompt
ut login --api-key-file key.txt --api-secret-file secret.txt
```

### `uteamup logout`

Clear the cached authentication token.

```
Usage: uteamup logout
```

### `uteamup auth status`

Show current authentication status — who is logged in, auth method, token expiry.

```
Usage: uteamup auth status
```

**Example output:**
```
Authentication Status
---------------------
  User:        demo@iteggs.com
  Method:      login
  Profile:     production
  Tenant:      Acme Corp
  Tenant GUID: abc123-def456-789...
  Expires:     2026-03-29 13:00:00 UTC
  Status:      Valid (6d23h remaining)
```

### `uteamup tenant` (aliases: `tenants`)

Manage tenants.

| Subcommand | Description |
|------------|-------------|
| `tenant show` | List all tenants with name, GUID, plan, and status |
| `tenant list` | Same as `show` |
| `tenant ls` | Same as `show` |
| `tenant select` | Interactive picker — saves selection to config and updates active token |

**Examples:**
```bash
ut tenant show              # List all your tenants
ut tenant select            # Pick a tenant interactively
ut tenant select            # Select through authenticated memberships
```

### `uteamup config`

Manage CLI configuration.

| Subcommand | Description |
|------------|-------------|
| `config init` | Create config file interactively |
| `config show` | Display current config (secrets redacted) |
| `config set <key> <value>` | Set a value in the active profile |
| `config profile <name>` | Switch active profile |

**Valid keys for `config set`:** `baseUrl`, `logLevel`, `requestTimeout`,
`maxRetries`, `name`, `exportJson`, `exportDir`, `trustedBlobOrigins`. Azure Blob
HTTPS endpoints under `*.blob.core.windows.net` are trusted by default. Configure
custom storage endpoints as a comma-separated list of exact HTTPS origins on the
profile that needs them; the hostname, scheme, and port must match the SAS URL.
Use an empty value to remove all custom origins. API credentials are not accepted
as command-line arguments; enter them through the interactive `config init` flow.

**Examples:**
```bash
uteamup config init
ut config show
ut config set baseUrl https://localhost:5002
ut config set logLevel DEBUG
ut config set trustedBlobOrigins https://blob.internal.example:8443
ut config set trustedBlobOrigins "https://blob.internal.example:8443,https://storage.example.net"
ut config profile development
```

### `uteamup version`

Print version, commit, build date, Go version, and OS/architecture.

```
Usage: uteamup version
```

### `uteamup completion`

Generate shell completion scripts.

```
Usage: uteamup completion [bash|zsh|fish|powershell]
```

**Setup:**
```bash
# Bash
echo 'source <(uteamup completion bash)' >> ~/.bashrc

# Zsh
echo 'source <(uteamup completion zsh)' >> ~/.zshrc

# Fish
uteamup completion fish > ~/.config/fish/completions/uteamup.fish

# PowerShell
uteamup completion powershell | Out-String | Invoke-Expression
```

---

### Image Commands

#### `uteamup image` (aliases: `img`, `images`)

AI-powered image analysis for CMMS inventory.

| Action | Usage | Description |
|--------|-------|-------------|
| `analyze` | `ut image analyze <path> [flags]` | Analyze images in a folder |

| Action | Usage | Description |
|--------|-------|-------------|
| `analyze` | `ut image analyze <path> [flags]` | Analyze images in a folder |
| `status` | `ut image status` | Show checkpoint progress |

**Flags for `analyze`:**

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--output` | `-o` | Output folder for CSVs | `./Output` |
| `--dry-run` | | Validate files and show upload scope only | `false` |
| `--no-rename` | | Skip image renaming | `false` |
| `--resume` | | Resume from checkpoint | `false` |
| `--similarity-threshold` | | Grouping similarity (0.0-1.0) | `0.75` |
| `--confidence-threshold` | | Min confidence to classify (0.0-1.0) | `0.5` |
| `--config` | | Config YAML override | |
| `--timeout` | | Maximum time for each backend request | `5m` |
| `--yes` | | Approve the shown AI credit price without a question | `false` |

**Examples:**
```bash
ut image analyze ./photos
ut image analyze ./photos --dry-run
ut img analyze ./photos -o ./results
ut img analyze ./photos --resume --timeout 10m
ut image status                              # Check analysis progress
```

---

### Video Commands

#### `uteamup video` (aliases: `vid`, `videos`)

AI-powered video analysis for CMMS inventory.

| Action | Usage | Description |
|--------|-------|-------------|
| `analyze` | `ut video analyze <path> [flags]` | Analyze videos in a folder or single file |

MP4 and MOV are supported up to 100 MB per file. Use `--dry-run` to validate
files and show upload scope. `--yes` approves the shown AI credit price in scripts.
GIFs are reported for processing by the image
analyzer.

---

### Tenant Commands

#### `uteamup tenant` (aliases: `tenants`)

Manage tenant selection for multi-tenant environments.

| Action | Usage | Description |
|--------|-------|-------------|
| `show` | `ut tenant show` | List all tenants with name, GUID, plan, status |
| `select` | `ut tenant select` | Interactive tenant picker |

**Examples:**
```bash
ut tenant show                               # List all tenants
ut tenant select                             # Pick tenant interactively
```

---

### Domain Commands

Domain commands follow the pattern: `uteamup <domain> <action> [args] [flags]`

#### `uteamup asset` (aliases: `assets`)

Manage assets and equipment inventory.

| Action | Usage | Description |
|--------|-------|-------------|
| `list` | `ut asset list [flags]` | List assets with pagination |
| `get` | `ut asset get <id>` | Get asset by ID |
| `create` | `ut asset create --name NAME [flags]` | Create a new asset |
| `update` | `ut asset update <id> [flags]` | Update an asset |
| `delete` | `ut asset delete <id>` | Delete an asset |
| `search` | `ut asset search <query> [flags]` | Search by name or serial |

**Flags for `list` and `search`:**

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--page` | `-p` | Page number | `1` |
| `--page-size` | `-s` | Items per page | `25` |
| `--filter` | `-f` | Filter by name | |
| `--sort-by` | | Sort field | `Name` |
| `--sort-order` | | Sort direction (`asc`/`desc`) | `asc` |

**Flags for `create`:**

| Flag | Description | Required |
|------|-------------|----------|
| `--name` | Asset name | Yes |
| `--serial` | Serial number | No |
| `--asset-type-id` | Asset type ID | No |
| `--location-id` | Location ID | No |
| `--from-json` | JSON file with asset data | No |

**Examples:**
```bash
ut asset list
ut asset list -p 2 -s 50 --sort-by CreatedAt --sort-order desc
ut asset get 42
ut asset get 42 -o json
ut asset create --name "HVAC Unit A" --serial "HV-2024-001"
ut asset create --from-json new-asset.json
ut asset search "conveyor"
ut asset delete 42
```

#### `uteamup workorder` (aliases: `wo`, `workorders`)

Manage work orders.

| Action | Usage | Description |
|--------|-------|-------------|
| `list` | `ut wo list [flags]` | List work orders |
| `get` | `ut wo get <id>` | Get work order by ID |
| `create` | `ut wo create --title TITLE [flags]` | Create a work order |
| `update` | `ut wo update <id> [flags]` | Update a work order |
| `delete` | `ut wo delete <id>` | Delete a work order |
| `search` | `ut wo search <query> [flags]` | Search work orders |

**Flags for `list`:**

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--page` | `-p` | Page number | `1` |
| `--page-size` | `-s` | Items per page | `25` |
| `--status` | | Filter by status | |
| `--priority` | | Filter by priority | |
| `--sort-by` | | Sort field | `CreatedAt` |
| `--sort-order` | | Sort direction | `desc` |

**Flags for `create`:**

| Flag | Description | Required |
|------|-------------|----------|
| `--title` | Work order title | Yes |
| `--description` | Description | No |
| `--priority` | Priority (Low, Medium, High, Critical) | No (default: Medium) |
| `--asset-id` | Associated asset ID | No |
| `--assigned-to` | Assigned user ID | No |
| `--from-json` | JSON file with data | No |

**Examples:**
```bash
ut wo list
ut wo list --status Open --priority High
ut wo get 123
ut wo get 123 -o yaml
ut wo create --title "Fix pump seal" --priority High --asset-id 42
ut wo create --from-json work-order.json
ut wo search "pump"
ut wo update 123 --status Completed
```

**Closing the linked IoT alert:** `ut wo complete <workorderGuid> --resolve-linked-alert`
also asks the server to resolve the IoT alert the work order came from. It is off by default
and needs `IOT.Update`. The work order can complete while the alert stays open, for example
when the sensor has not confirmed recovery. The CLI reads the alert again and prints its
actual status on stderr.

#### `uteamup iot` alerts

| Action | Usage | Description |
|--------|-------|-------------|
| `alerts` | `ut iot alerts [--status open] [flags]` | List alerts with any linked work order |
| `alert-get` | `ut iot alert-get <alertGuid>` | Read one alert |
| `alert-convert` | `ut iot alert-convert <alertGuid>` | Create one work order from the alert; a retry returns the same one |
| `alert-workorder` | `ut iot alert-workorder <alertGuid>` | Read the work order linked to an alert |
| `alert-by-workorder` | `ut iot alert-by-workorder <workorderGuid>` | Read the alert linked to a work order |
| `alert-acknowledge` | `ut iot alert-acknowledge <alertGuid> [flags]` | Acknowledge the alert; it stays open |
| `alert-resolve` | `ut iot alert-resolve <alertGuid> [flags]` | Resolve the alert; refused with 409 until the sensor confirms recovery |

`alert-acknowledge` and `alert-resolve` need `IOT.Update` and accept `--note` and
`--reason-code` (`falsePositive`, `fixed`, `duplicate`, `plannedMaintenance`, `expected`
or `other`). `alert-workorder` and `alert-by-workorder` print nothing when no link exists.

**What is stopped and why (`ut wo waiting`):**

| Action | Usage | Permission |
|--------|-------|------------|
| `list` | `ut wo waiting list [--workorder-guid GUID] [--reason REASON] [-p 1] [-s 50]` | `WorkOrder.View` |
| `set` | `ut wo waiting set <workorderGuid> --reason REASON [--source-guid GUID] [--question TEXT]` | `WorkOrder.View` and `WorkOrder.Update` |
| `resolve` | `ut wo waiting resolve <workorderGuid> <waitGuid> [--answer TEXT]` | `WorkOrder.View` and `WorkOrder.Update` |

Reasons: `sparePart`, `permit`, `contractor`, `production`, `weather`, `approval`, `information`.

- A work order can wait for several things. `set` adds a reason and keeps the others. Resume the
  work only when `readyToResume` is true.
- `list` shows open reasons and work that is ready to resume. Add `--workorder-guid` to also see
  the resolved reasons of the current hold.
- `--source-guid` links a purchase order (`sparePart`, needs `StockPurchaseOrder.View`) or a work
  permit (`permit`, needs `WorkPermit.Read`). A linked reason resolves itself when the full
  delivery is accepted or the permit becomes active. You cannot resolve it by hand.
- `--question` sends one short question to the primary assignee, only with `information`.
  `resolve` then needs `--answer`. Both allow 240 characters of plain text.
- Another signed-in person with `WorkOrder.Approve` must resolve an `approval`. API keys are refused.
- Tables shorten long text. Use `-o json` to read a full question or answer.

```bash
ut wo waiting list --reason sparePart
ut wo waiting set WORKORDER_GUID --reason information --question "What does meter 4 read?"
ut wo waiting resolve WORKORDER_GUID WAIT_GUID --answer "42 bar"
```

#### `uteamup safety`: who is on the machine

| Action | Usage | Permission |
|--------|-------|------------|
| `people-on` | `ut safety people-on --asset GUID` | `Asset.View` |
| `blockers` | `ut safety blockers --asset GUID` | `Asset.View` |

- `people-on` lists who registered, when, and what is unknown. `blockers` lists the same open
  entries as names and gaps to resolve before the machine is started or its work is closed.
- An empty list means no one has registered. Check on site.
- Exit code 0 only means the list was read. Do not use it as permission to start a machine.
- If the list cannot be read or is inconsistent, the command fails and the situation is unknown.
- Both commands are read only. They cannot register or sign off anyone. Names are never written
  to the automatic JSON export.

**Can the work start (`ut wo pack` and `ut wo readiness`):**

| Action | Usage | Permission |
|--------|-------|------------|
| `pack` | `ut wo pack <workorderGuid>` | `WorkOrder.View` or `WorkOrder.View.Own` |
| `readiness` | `ut wo readiness [--reason REASON] [--from-utc TIME] [--to-utc TIME] [-p 1] [-s 25]` | `WorkOrder.View` or `WorkOrder.View.Own` |

Reasons: `part`, `tool`, `chemical`, `permit`, `predecessor`, `shutdown`, `qualification`, `drawing`,
`schedule`, `hold`.

- `pack` shows if the work is ready, ready from a date or not ready. It lists the reason, owner and
  next step, then the pick list in shelf order. The box code is the work order GUID.
- `readiness` lists open work that cannot start yet. The time range uses the planned start, from
  `--from-utc` up to but not including `--to-utc`.
- The server decides what is ready. While it updates the list, the command fails with "readiness is
  unavailable". Try again in a few seconds.
- Stock details are hidden without `Stock.View` and access to the location.
- Use `-o json` for the full response.

Take picked items and return what was not used. Both need `StockTransaction.Create`:

```bash
ut wo pack WORKORDER_GUID
ut wo readiness --reason part --from-utc 2027-01-04T00:00:00Z --to-utc 2027-01-11T00:00:00Z
ut stock workorder-take WORKORDER_GUID --stock-item-guid GUID --item-guid GUID --item-type Part --quantity 2 --reason "Pump seal"
ut stock workorder-stock WORKORDER_GUID
ut stock workorder-return WORKORDER_GUID --stock-take-item-guid GUID --stock-item-guid GUID --quantity 1 --reason "Unused"
```

Serialized stock needs `--unit-guid` and `--quantity 1`. If a take or return ends with an uncertain
result, check `ut stock workorder-stock` before you try again.

**Contractor visits (`ut wo visit`):**

An external worker finishes one job from an emailed link, without an app or a login.

| Action | Usage | Permission |
|--------|-------|------------|
| `create` | `ut wo visit create --workorder-guid GUID --email EMAIL [--expires-in-days 1-30] [--language is]` | `WorkOrder.Update` |
| `list` | `ut wo visit list <workorderGuid>` | `WorkOrder.Update` |
| `accept` | `ut wo visit accept <visitGuid> --revision GUID` | `WorkOrder.Approve` |
| `return` | `ut wo visit return <visitGuid> --revision GUID --note TEXT` | `WorkOrder.Approve` |
| `revoke` | `ut wo visit revoke <visitGuid>` | `WorkOrder.Update` |

- `create` shows the private `visitUrl` once. Give it only to the invited contractor. The
  command warns if the email was not sent.
- `accept` and `return` need the `revision` you reviewed, from `list`. A newer submission is
  refused.
- `accept` saves a decision only for a signed-in person (`ut login`). With an API key it saves
  nothing and prints a `reviewUrl` with `requiresPerson: true` for a person to open.
- Accepting approves the contractor's evidence. It does not complete the work order or sign a
  permit.

#### `uteamup portal`

For customers who were invited to a company's portal. Sign in with `ut login` and that
account's email and password; `--browser` does not accept portal customers yet. A customer who
normally uses Microsoft or Google can set a password with "Forgot password" on the web.

| Action | Usage | Description |
|--------|-------|-------------|
| `requests list` | `ut portal requests list` | List the requests you have sent |
| `requests get` | `ut portal requests get <requestGuid>` | Show one of your requests |
| `requests create` | `ut portal requests create --description TEXT [flags]` | Send a new request |
| `visits list` | `ut portal visits list` | List your visits, earliest first (at most 200) |

The company and customer always come from your sign-in, so there is no flag for them. Creating a
request or listing visits needs that access on your portal account; the company turns it on.
Employees and API keys are refused here and keep using the `customer-portal-*` commands.

**Flags for `requests create`:**

| Flag | Description | Required |
|------|-------------|----------|
| `--description` | What you need done (5 to 4000 characters) | Yes |
| `--priority-hint` | How urgent it is for you, from 0 to 5 | No |
| `--asset-guid` | Equipment the request is about | No |
| `--location-guid` | Location the request is about | No |
| `--service-type-guid` | Service you are asking for | No |
| `--idempotency-key` | Pass the printed key again to retry without a duplicate | No |

**Examples:**
```bash
ut portal requests list
ut portal requests get 11111111-1111-4111-8111-111111111111 -o json
ut portal requests create --description "The cold store door does not close"
ut portal visits list -o json
```

#### `uteamup user` (aliases: `users`)

Manage users.

| Action | Usage | Description |
|--------|-------|-------------|
| `list` | `ut user list [flags]` | List users |
| `get` | `ut user get <id>` | Get user by ID |

**Flags for `list`:**

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--page` | `-p` | Page number | `1` |
| `--page-size` | `-s` | Items per page | `25` |
| `--filter` | `-f` | Filter by name or email | |

**Examples:**
```bash
ut user list
ut user list -f "john"
ut user get abc123-def456
ut user get abc123 -o json
```

#### `uteamup invoice` (aliases: `invoices`, `contractor-invoice`)

Check a contractor's invoice against the arrival record and the agreed amount.
Nothing is paid, and no command accepts or disputes an invoice: a signed-in
person does that in the app. For invoices on purchase orders use `supplier-invoice`.

| Action | Usage | Description |
|--------|-------|-------------|
| `check` | `ut invoice check <file> --workorder <guid>` | Read an invoice file and compare it, without saving an invoice |
| `list` | `ut invoice list [flags]` | List contractor invoices |
| `get` | `ut invoice get <guid>` | Show one invoice, its comparison and earlier decisions |

```bash
ut invoice check invoice.pdf --workorder <workorder-guid>
ut invoice check invoice.pdf --workorder <workorder-guid> --hours 6.5   # correct a value
ut invoice check invoice.pdf --workorder <workorder-guid> --yes -o json # for scripts
ut invoice list --status PendingReview --workorder <workorder-guid>
```

- `check` shows the price in AI credits first. Nothing is uploaded or charged
  until you confirm it. `--yes` approves only the shown price: if it changes, the
  command stops without paying.
- The file is stored as a document. The same file is not stored or charged twice,
  so you can run the command again with a correction.
- What was read is a suggestion. Check it against the file. Values that were not
  read are never guessed: the command names the flags to fill in.
- "Could not be compared" only says that a record is missing. It is not an error
  and not a sign that the contractor did something wrong.
- Differences do not change the exit code. It is `3` when you did not approve the
  price or the file was not read, and `1` when the values were not compared.

#### `uteamup contract cancel-by`

List the last day to cancel each active contract, soonest first. It cancels nothing.

```bash
ut contract cancel-by
ut contract cancel-by --within-days 90
```

---

## Output Formats

All domain commands support three output formats via `--output` / `-o`:

**Table** (default) — human-readable columns:
```bash
ut asset list
```
```
ID    NAME              STATUS    TYPE
--    ----              ------    ----
1     HVAC Unit A       Active    Equipment
2     Conveyor Belt B   Active    Machine
```

**JSON** — structured data:
```bash
ut asset get 1 -o json
```
```json
{
  "id": 1,
  "name": "HVAC Unit A",
  "status": "Active"
}
```

**YAML** — configuration-friendly:
```bash
ut asset get 1 -o yaml
```
```yaml
id: 1
name: HVAC Unit A
status: Active
```

---

## Version Management

### Check Current Version

```bash
ut version
```

### Upgrade

```bash
brew update && brew upgrade uteamup
```

### Downgrade to a Specific Version

```bash
# 1. Roll back the Homebrew formula to the desired version
cd $(brew --repo UteamUP/tap)
git log --oneline Formula/uteamup.rb       # find the commit for the version you want
git checkout <commit-hash> -- Formula/uteamup.rb
brew reinstall uteamup
brew pin uteamup                            # prevent auto-upgrade

# To unpin later:
brew unpin uteamup
```

Or download a specific release binary directly:

```bash
# macOS Apple Silicon example (change version and arch as needed)
brew uninstall uteamup
curl -L https://github.com/UteamUP/cli/releases/download/v0.1.0/uteamup_0.1.0_darwin_arm64.tar.gz | tar xz
sudo mv uteamup /usr/local/bin/
sudo ln -sf /usr/local/bin/uteamup /usr/local/bin/ut
```

### Pin Version (Prevent Auto-upgrade)

```bash
brew pin uteamup       # stay on current version
brew unpin uteamup     # allow upgrades again
```

All releases are available at: https://github.com/UteamUP/cli/releases

---

## Development

### Prerequisites

- Go 1.22+
- [golangci-lint](https://golangci-lint.run/) (for linting)
- [GoReleaser](https://goreleaser.com/) (for releases)

### Build

```bash
make build        # Build bin/uteamup + bin/ut
make test         # Run all tests with race detection
make lint         # Run golangci-lint
make check        # fmt + vet + lint + test + build
make install      # Rebuild + install uteamup & ut to /usr/local/bin (adds PATH to .zshrc)
make uninstall    # Remove uteamup & ut from /usr/local/bin
```

### Release

```bash
make snapshot     # Build all platforms locally (no publish)
make release      # Full GoReleaser release (tags + publishes)
```

### Project Structure

```text
uteamup_cli/
├── main.go                 # Entry point
├── cmd/                    # Cobra commands (root, login, logout, auth, config, image, video, tenant, version)
├── internal/
│   ├── auth/               # OAuth 2.0 + PKCE, login, token cache
│   ├── client/             # Authenticated HTTP client, retry, SSE and bounded multipart upload
│   ├── config/             # Config loading, profiles, validation
│   ├── mediaanalyzer/      # Governed backend media contract and response validation
│   ├── registry/           # Domain registry + command builder
│   ├── output/             # Table / JSON / YAML formatters
│   ├── logging/            # Structured logging with redaction
│   ├── errors/             # Typed error hierarchy
│   ├── imageanalyzer/      # Local image preparation, grouping and export
│   │   ├── models/         # Entity types, extracted data, CSV columns
│   │   ├── config/         # Provider-neutral YAML and functional options
│   │   ├── scanner/        # Folder walk, size checks, hashing, EXIF/GPS, duplicates
│   │   ├── grouper/        # Similarity scoring, clustering, dedup
│   │   ├── exporter/       # CSV export, image renaming, summary report
│   │   ├── pipeline/       # Backend analysis orchestration
│   │   ├── imageutil/      # Image resize, normalization and validation
│   │   └── checkpoint/     # JSON checkpoint, file locking, resume
│   └── videoanalyzer/      # Local video validation, GPS, grouping and export
│       ├── config/         # Provider-neutral video config
│       ├── fileutil/       # MIME detection, bounded file scanning
│       ├── gps/            # GPS extraction from MP4/MOV metadata
│       └── pipeline/       # Governed backend analysis orchestration
├── packaging/              # Installer configs (MSI, pkg, deb, rpm, Homebrew)
└── docs/commands/          # Auto-generated command docs
```

### Adding a New Domain

1. Create `internal/registry/domains_<name>.go`
2. Register actions with tool names matching the backend MCP tools
3. Build and test

Example:
```go
package registry

func init() {
    Register(&Domain{
        Name:        "vendor",
        Aliases:     []string{"vendors"},
        Description: "Manage vendors",
        Actions: []Action{
            {
                Name:     "list",
                ToolName: "UteamupVendorList",
                Flags:    []FlagDef{{Name: "page", Short: "p", Default: 1, Type: "int"}},
            },
        },
    })
}
```

---

### Security Incident Clocks, SBOM Affected & Sensor Exports

```bash
# Read-only security incident clocks (no clock writes)
uteamup itmanagement clocks
uteamup itmanagement incident-clock <incident-guid>

# Candidate assets and linked work orders for a CVE or part GUID (no assurance)
# Pass exactly one CVE ID or part GUID; the flags are equivalent
uteamup sbom affected CVE-2024-1234
uteamup sbom affected <part-guid> --page 2 --page-size 25
uteamup sbom affected --cve-id CVE-2024-1234

# Sensor export links (same-tenant authenticated recipient, no switching fees)
uteamup sensor-export create --asset-guid <guid> --attribute-guid <guid> --recipient-guid <guid> --from 2026-12-01T00:00:00Z --to 2026-12-02T00:00:00Z
# "-" reads the link from stdin, which keeps it out of shell history and process lists
pbpaste | uteamup sensor-export redeem -
```

Clocks and matches are drafts for human and legal review, not a compliance statement.
Clocks and `sbom affected` need the IT Management feature and `ITManagement.View`; `sbom affected`
also needs `Asset.View`, `Part.View` and `WorkOrder.View`. Sensor exports need `Asset.View` and
`MeterReading.Read`. The backend enforces all of these. `create` prints the link once for you to
pass on; the CLI never sends it, and it removes the token from logs, errors and bug reports.

Direct releases need `syft` and publish one CycloneDX SBOM (`*.cdx.json`) per archive. Releases
built by GitHub Actions attach `sbom-cli.cdx.json` instead.

## License

MIT

### Reviewed operational entries

`workorder create` takes an `--entry-review` JSON file with intent, confirmation
and safety assessment. Routine priority defaults to medium. Supply an explicit
`--priority` for a safety concern. The server defaults omitted start and due
dates to 00:00 UTC today and tomorrow respectively, or uses an agreed scheduling
policy when both dates are omitted. `--document-guids` links uploaded photographs
and documents. The server verifies the linkage.

`workorder create --from-plan <planItemGuid> --dry-run` previews the time for a
maintenance plan line and creates nothing. It sends the same read-only request as
`workorder list-preview --plan-item-guid`; the server resolves the line's asset
and template. The output has the list total, the kind of match, and the timed and
untimed earlier jobs you may see. Durations appear only with three or more timed
jobs. The two flags must be used together, and only `--check-list-guids` and
`--task-list-guids` can be added.

`journal create-reviewed --from-json request.json` sends the root
`{ "model": { ... }, "entryReview": { ... } }` envelope through the same MCP
validation gate. Completed activities require their actual event instant;
informational notes require context and a follow-up decision. Unknown facts
must follow the server's explicit disposition rules. Inspect `entryReceipt`
before claiming success, and repair a failed attachment on the saved GUID.

### Work orders from IT alerts and problems

```bash
uteamup it alert-workorder-preview <alert-guid>       # what the work order would contain
uteamup it alert-to-workorder <alert-guid>            # create directly, no template needed
uteamup it problem-to-workorder <problem-guid> --existing-workorder-guid <guid>  # link instead
uteamup it problem-to-workorder <problem-guid> --request-only  # only ask for one in the inbox
uteamup it alerts --workorder-guid <guid> --include-detected   # alerts behind a work order
```

Both `-to-workorder` commands also take `--workorder-template-guid`,
`--knowledge-article-guid`, `--additional-alert-guid` (repeatable, up to 200) and
`--attempted-steps`. The server checks permissions and rejects `--request-only`
together with create or link options. Alert rules accept `--workorder-after-minutes`
(1-10080) and `--workorder-on-automation-failure`, which needs `--automation-guid`.
