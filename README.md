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

## Last reported mobile work order counts (Preview)

Run `ut sync workorder-queues` without arguments. The separate
`OfflineSyncCounts` switch starts off. The result is limited to your own
last reports from the past 24 hours. Check `observedAtUtc` and
`receivedAtUtc` for each login. Two logins can describe the same phone
or work order. Keep them separate. An empty list means unknown.
`changes` already includes `conflicts` and `failed`. A reported zero
applies to that observation only. The command cannot start a sync,
change a queue or establish whether a device is online.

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

## Outages, ship work packs and leaks (Preview)

These commands are off until the Iceland Preview is enabled for your company and your user.
A refusal without a reason usually means it is off or that you lack the permission.

```sh
ut outage report --year 2026 --month 11
ut outage report --year 2026 --month 11 --after-guid <nextAfterGuid>
```

The report lists candidate outages as a draft. It cannot be submitted, because no utility
template has been received. Figures the server does not have read `Missing`, never zero.
Minutes cover the whole event, also when it reaches into another month. Each page stands
alone and nothing is added up. Record outages with `ut asset-state set-operational` and see
them with `ut asset-state history`.

```sh
ut vessel pack candidates --connector-guid <guid> --return-at 2027-02-01T08:00:00Z
ut vessel pack create --connector-guid <guid> --planned-return-at 2027-02-01T08:00:00Z --workorder-guid <guid>,<guid>
ut vessel pack get <packGuid>
ut vessel pack verify <packGuid> --output-dir <folder>
ut vessel pack signed <packGuid> -o json
ut vessel pack content <packGuid> <workorderGuid>
ut vessel pack contact <packGuid> --crew-user-guid <guid>,<guid>
ut vessel pack return <packGuid> --operations-file changes.json --final --declared-operation-count 12
ut vessel pack receipt <packGuid>
ut vessel pack release <packGuid> --reason "Device lost" --confirm
```

`create` locks the work orders ashore and prints its `--operation-guid` first. The server waits
15 minutes before it signs, so the first run stops and says when to continue. Run it again after
that with the same GUID and the same values, until the pack is `Aboard`. It asks only once when
the server answers 503.

If someone ashore is saving the work, nothing is locked; try again shortly with the same GUID.
If the return date, scope, rights or work no longer allow the departure, the server cancels it
and unlocks the work. Correct the cause and start again with a new GUID. An unsigned departure is
also cancelled after 24 hours or when its planned return has passed. A signed pack never is.

`Aboard` alone is not clearance to leave port. Run `verify` before departure. It gets the public
keys from the API and checks the signature, company, vessel, signed-in person and expiry. It never
accepts a key from you or from a file. Then it fetches every work order and the exact version of
every drawing, manual and photo they name, and checks version, size and SHA-256. The files are saved in
`vessel-pack-<packGuid>` inside `--output-dir` only when all of them are right.

A verified signature and complete files are two different answers: `signatureVerified` and
`filesComplete`. The command fails if a document cannot be fetched or if the server left
information out, such as meters or documents, and it names what is missing. It needs contact with
the server, so it cannot check the pack again at sea. Returning work never depends on it.

An `UNKNOWN` crew never
means an empty ship; use `--nobody-aboard` to say so.

If the Preview is switched off, no new ship can depart, but packs already taken can still be
returned, read and released. Their work stays locked ashore, also after the pack expires.
Release a pack that is `Preparing` and cannot be finished, or let the server cancel it.

`changes.json` is a list of at most 5000 changes in the order they were made. Each one has
`operationGuid`, `workorderGuid`, `kind`, `capturedAt` and one part named after its kind
(`task`, `checklist` or `completion`):

```json
[{ "operationGuid": "<guid>", "workorderGuid": "<guid>", "kind": "task",
   "capturedAt": "2027-01-20T14:30:00Z",
   "task": { "taskListGuid": "<guid>", "taskGuid": "<guid>", "status": "Completed" } }]
```

Upload photos as documents first. `return` sends 50 changes at a time and is safe to repeat
with the same file. `--final` closes the pack only when every change is settled. A change
marked `NeedsReview` stays open until you correct the cause or name it with
`--accept-unapplied`. The command closes the pack only when the receipt matches every change
it sent.

Give every change its own new random `operationGuid`, never one from another queue, and keep it
on every retry. `idempotency.key-reused` means that the GUID already belongs to another request.
Nothing was entered, and sending it again does not help. Check `receipt` first: a new GUID for a
change that was already entered would enter it twice. The CLI never changes a GUID or accepts a
skipped change by itself.

Only a signed-in person can use the commands that change a pack.

```sh
ut association leak-propose <alertGuid> --place "Basement"
ut association leak-approve <reportGuid> --confirm
ut association leak-progress <reportGuid>
```

A caretaker turns a sensor alert into one proposal. A board member who did not make the
proposal approves it, which creates one work order. API keys cannot approve. Residents see
only what `leak-progress` returns.

`ut asset-import check --file assets.csv` checks a MaintainX or Fiix asset file without saving
anything. This one is not part of the Preview. Import the reviewed file in the app.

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
files and show upload scope. GIFs are reported for processing by the image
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
| `closeout-draft` | `ut wo closeout-draft <workorderGuid> --note "1 hour 10 minutes"` | Preview. Extract fields for review without closing the order. |
| `handovers` | `ut wo handovers <workorderGuid> --page 1` | Preview. Read pending and previous handovers, newest first. |
| `handover-send` | `ut wo handover-send <workorderGuid> --operation-guid <guid> --recipient-guid <guid> --machine-state "Stopped" --minutes 70` | Preview. Offer responsibility to a colleague. |
| `handover-accept` | `ut wo handover-accept <workorderGuid> <handoverGuid> --confirm` | Preview. Acknowledge the summary and take responsibility. |

WorkorderCloseout Preview is off by default. Use `--note` or `--transcript` to draft from existing text at no charge.
To submit a photo, pass `--photo`, `--credit-tenant-guid` for the current company and a positive `--maximum-credits`.
Check extracted time and meter readings against their sources. The draft saves no values.

Only the assigned person can offer a handover. Use a fresh operation GUID for each offer and reuse it when
retrying that same offer. Repeat `--open-step`, `--lock` and `--photo-guid` as needed. The sender stays responsible
until the named recipient reads the summary and accepts. A handover does not operate any lock.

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

#### Duplicate part cards (Preview)

Use `ut part merge-preview --keep-guid GUID --duplicate-guid GUID` to check the direction and read blockers.
Add `--include-stock` only to review links to untouched items in different stores. This needs
`StockItem.Update` in addition to the catalog permissions. No balance, store, bin or ledger entry moves.
Only a signed-in person can confirm with `ut part merge-apply --receipt-guid GUID --confirm` within
15 minutes. To reverse an unchanged merge, use `ut part merge-undo --receipt-guid GUID --confirm`
with the undo receipt. Repeat `--include-stock` on both commands if the review included those links.

#### `uteamup safety` machines, stops, alerts and entry watches (Preview)

| Action | Usage | Permission |
|--------|-------|------------|
| `people-on` | `ut safety people-on --asset GUID` | `Asset.View` |
| `blockers` | `ut safety blockers --asset GUID` | `Asset.View` |
| `stops` | `ut safety stops [--location GUID]` | `SafetyStop.View` |
| `stop-show` | `ut safety stop-show --stop GUID` | `SafetyStop.View` |
| `stop-here` | `ut safety stop-here --location GUID --confirm [--idempotency-key GUID]` | `SafetyStop.Create` (`Location.View` to show the name) |
| `supervisor` | `ut safety supervisor --location GUID` | `Location.View` |
| `my-alert` | `ut safety my-alert` | Signed-in member |
| `entry-watch` | `ut safety entry-watch --permit GUID` | `WorkPermit.Read` or `WorkPermit.Attend` |
| `entry-watches` | `ut safety entry-watches [--page N]` | `WorkPermit.Read` or `WorkPermit.Attend` |
| `entry-limits-set` | `ut safety entry-limits-set --permit GUID --check-minutes N --air-minutes N [--revision GUID]` | `WorkPermit.Update` |

- `people-on` lists who registered, when, and what is unknown. `blockers` lists the same open
  entries as names and gaps to resolve before the machine is started or its work is closed.
- An empty list means no one has registered. Check on site.
- `stops` lists open stops. `stop-show` also shows a stop for 24 hours after it was lifted.
- `stop-here` shows the place first. Without `--confirm` it records and sends nothing and exits with
  an error. With it the stop is raised although the name of the place cannot be read, because the
  server checks the place. An answer about another place raises nothing.
- The stop is sent with an `Idempotency-Key`, which is made and shown if you leave it out. A place has
  one open stop at a time. Repeat with the same key if the answer is lost: you get the stop that this
  request raised. If it was lifted in the meantime, the command says so and exits with an error. If
  another stop was already open, a repeat after that one is lifted can raise a new stop. A new stop
  needs a new key.
- A stop holds work back. It does not stop machines and does not call for help. In an emergency call 112.
- If `stop-here` says that it is not known whether the stop was recorded, tell the people there
  yourself and look with `ut safety stops --location GUID`.
- `supervisor` shows who may allow work again at a place after a stop. If nobody is chosen, that is
  the company owner.
- `my-alert` shows only your own open call for help or check-in deadline. "Handed on" means that a
  message left UteamUP. It never means that it arrived.
- `entry-watch` and `entry-watches` give the last recorded number inside with the time of the last
  event. It is not a count from now, and no answer is a permission to go in.
- `entry-limits-set` saves the longest time between contacts and the greatest age of an air reading,
  both 1–1440 minutes. Take them from the site's own procedure. Pass the revision that `entry-watch`
  shows when the permit already has limits. A watch that is open keeps the limits it started with.
- These are done by the person in the app or on the web and have no command: lifting or answering a
  stop, answering or ending an alert, adding or removing a name, counting in or out, taking over a
  watch, choosing a supervisor and confirming a phone number.
- Exit code 0 only means that the answer was read, or that the stop or the limits were saved. Do not
  use it as permission to start a machine or to go in.
- An empty list never means that nobody is there. If an answer cannot be read or is inconsistent, the
  command fails and the situation is unknown. Check on site.
- Names are never written to the automatic JSON export.
- The roster commands only read records. They cannot register or sign off anyone.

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
