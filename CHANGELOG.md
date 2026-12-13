# Changelog

All notable changes to the UteamUP CLI will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [6.22.0](https://github.com/UteamUP/cli/compare/6.21.0...6.22.0) (2026-12-13)


### Features

* **cli:** add borehole-profile commands ([6accfc6](https://github.com/UteamUP/cli/commit/6accfc6f58fc08088e4c821360f15931730cfe7b))
* **cli:** add environment3d commands ([002c655](https://github.com/UteamUP/cli/commit/002c65579d07ba944f57756c86f06315ab63847f))
* **cli:** add grid verdicts and code-tree fault exception commands ([128852e](https://github.com/UteamUP/cli/commit/128852e25d61d6cce2440c97087977dc6ca8f3e6))
* **cli:** add grid-coordination commands ([adbf98a](https://github.com/UteamUP/cli/commit/adbf98ac1b5dee4f4f67f4ebc2b0f132e923ea54))
* **cli:** add grid-state commands ([b697cad](https://github.com/UteamUP/cli/commit/b697cadeb382b55c25c6d2403522fe4ec951f63c))
* **cli:** add incident-timeline and code-lesson commands ([312d344](https://github.com/UteamUP/cli/commit/312d344c1012e1450a5ce7f9278a841fc8039ec3))
* **cli:** add industry coding phase 3 commands ([58bb9cb](https://github.com/UteamUP/cli/commit/58bb9cb2aeb14ceeac19bf69a0aff49a5821d048))
* **cli:** add manual reference flags to maintenance plan items ([a3547a7](https://github.com/UteamUP/cli/commit/a3547a7b4f8768fba80f215a5437fdc4021d8bd0))
* **cli:** add partner-coordination commands ([fd2e5fe](https://github.com/UteamUP/cli/commit/fd2e5fe111887b48a2a5b99b6442589eefb8aef1))
* **cli:** add scada-log commands ([75b17c8](https://github.com/UteamUP/cli/commit/75b17c85b2c489227190e30e8e5c3b64b49480b2))
* **cli:** add stakeholder-notice and notification-rule commands ([15ed4cc](https://github.com/UteamUP/cli/commit/15ed4ccd6e2244bf2e98c089ae0a97bd2f055287))
* **cli:** add stock parts-list review and 3D scenes by code commands ([90fdea1](https://github.com/UteamUP/cli/commit/90fdea15ee76a4bd50dcd362f6b3fe9408ec401e))
* **cli:** add weather on industry codes and incident weather snapshots ([6256667](https://github.com/UteamUP/cli/commit/625666722af6c714b2c9e874dfc2d20a1ff812fb))
* support project and customer quotes in the CLI ([b58bf27](https://github.com/UteamUP/cli/commit/b58bf27044c6cc2b7cf44f172f5b858c84eaad30))


### Bug Fixes

* **cli:** send borehole import files as the summary and intervals form parts ([daf8499](https://github.com/UteamUP/cli/commit/daf8499455baaa40beb2ba2302eb55cb9542b129))

## [6.18.4](https://github.com/UteamUP/cli/compare/6.18.3...6.18.4) (2026-12-06)


### Bug Fixes

* **cli:** route Bugs & Features queue to shared API (UTE-3384) ([#241](https://github.com/UteamUP/cli/issues/241)) ([bfa73fc](https://github.com/UteamUP/cli/commit/bfa73fc5238080a65ac3724d1a64bfad0786af1d))

## [6.18.3](https://github.com/UteamUP/cli/compare/6.18.2...6.18.3) (2026-12-03)


### Documentation

* **changelog:** record 6.18.2 release notes ([53403ce](https://github.com/UteamUP/cli/commit/53403cee320fe5653ccfd151db0862bc54cec7e7))

## [6.18.2](https://github.com/UteamUP/cli/compare/6.18.1...6.18.2) (2026-12-03)


### Bug Fixes

* **auth:** keep platform API keys on the shared origin ([#238](https://github.com/UteamUP/cli/issues/238)) ([792d859](https://github.com/UteamUP/cli/commit/792d8598a72703a5f1697c722c5b9bb9e17c57f4))

## [6.18.1](https://github.com/UteamUP/cli/compare/6.18.0...6.18.1) (2026-12-03)


### Bug Fixes

* defer missing workorder inputs to MCP defaults ([0ed5339](https://github.com/UteamUP/cli/commit/0ed53396f90b5e1ff91af39da80df88e1dba5d9c))


### Documentation

* **workorder:** document server default for start-utc ([95304e5](https://github.com/UteamUP/cli/commit/95304e5d9aebbd8c7979f77dfc993dedcb88ba61))


### Tests

* **workorder:** expect optional priority on create ([c32a2ff](https://github.com/UteamUP/cli/commit/c32a2ff8f1ea7429bdfd00059df55349ceb9b406))

## [6.18.0](https://github.com/UteamUP/cli/compare/6.17.0...6.18.0) (2026-12-02)


### Features

* **client:** report unsaved records that need operational input ([84c5083](https://github.com/UteamUP/cli/commit/84c5083ea952fd095087967e65c0e0c7c393a818))

## [6.17.0](https://github.com/UteamUP/cli/compare/6.16.0...6.17.0) (2026-12-02)


### Features

* **auth:** enforce per-origin MCP audiences and TokenUse isolation (UTE-2965) ([#234](https://github.com/UteamUP/cli/issues/234)) ([4a3c713](https://github.com/UteamUP/cli/commit/4a3c713a10729714f6ae9ad96aa6c52b4d4e2b75))

## [6.16.0](https://github.com/UteamUP/cli/compare/6.15.0...6.16.0) (2026-12-02)


### Features

* **auth:** integrate UTE-2973 API-key directory contract (UTE-2965) ([#232](https://github.com/UteamUP/cli/issues/232)) ([8eb0d99](https://github.com/UteamUP/cli/commit/8eb0d99e4113af4da4da62af0d0a2c13d2fde9de))

## [6.15.0](https://github.com/UteamUP/cli/compare/6.14.0...6.15.0) (2026-12-02)


### Features

* **client:** route selected dedicated tenants to DedicatedApiUrl (UTE-2965) ([#230](https://github.com/UteamUP/cli/issues/230)) ([75ce966](https://github.com/UteamUP/cli/commit/75ce966d3e56d68d8ec3855d05671906a79c2a2c))

## [6.14.0](https://github.com/UteamUP/cli/compare/6.13.0...6.14.0) (2026-12-01)


### Features

* **registry:** add createdAt sort options to admin users list ([8692cb0](https://github.com/UteamUP/cli/commit/8692cb07044a2a194ed3d6d491c5dd8051ba78d0))

## [6.13.0](https://github.com/UteamUP/cli/compare/6.12.0...6.13.0) (2026-11-29)


### Features

* **cli:** bugsandfeatures approve/deny/reset-approval/approval-history + --approval filter (UTE-2693) ([#228](https://github.com/UteamUP/cli/issues/228)) ([26292c4](https://github.com/UteamUP/cli/commit/26292c4c10f75cd4d5460f6b87f1de47fc788192))

## [6.11.0](https://github.com/UteamUP/cli/compare/6.10.0...6.11.0) (2026-11-28)


### Features

* **registry:** add billing-catalog domain for maker-checker price approvals (UTE-1606) ([8637284](https://github.com/UteamUP/cli/commit/86372848f80ba09db87db418365c77631cc548a3))

## [6.9.1](https://github.com/UteamUP/cli/compare/6.9.0...6.9.1) (2026-11-26)


### Bug Fixes

* **security:** redact MCP upload-ticket and download-link path tokens in CLI diagnostics ([7cfabaa](https://github.com/UteamUP/cli/commit/7cfabaa33d7f856faa8c61afd0cad761525515ea))

## [6.9.0](https://github.com/UteamUP/cli/compare/6.8.0...6.9.0) (2026-11-25)


### Features

* **document-upload:** add download-link for single-use document downloads ([0f5fd43](https://github.com/UteamUP/cli/commit/0f5fd43b176346781922e7ed2005146031267d32))
* **integrations:** expose saved integration status reads (UTE-1637) ([#215](https://github.com/UteamUP/cli/issues/215)) ([ec9cbc5](https://github.com/UteamUP/cli/commit/ec9cbc598c8ae5ccd4ad7ef6fd9a513a5d02b2af))
* **registry:** add agent-skill domain for UteamUP workflow skills ([e171c30](https://github.com/UteamUP/cli/commit/e171c303b4785f02fbb9d39d25a9d664f06f4903))
* **registry:** add document-upload domain for upload tickets ([83f3cf0](https://github.com/UteamUP/cli/commit/83f3cf0e8296a9e90f10709b2db1d2b10611fc32))
* **registry:** add the inventory type domain to the CLI (UTE-1221) ([#214](https://github.com/UteamUP/cli/issues/214)) ([78b00bf](https://github.com/UteamUP/cli/commit/78b00bf4074eb01a0be44d4fe2f398c19d25f07d))
* **registry:** add work permit, sustainability, workforce time and operations domains ([36ff884](https://github.com/UteamUP/cli/commit/36ff8849c3e9a55517aa0316ef1b1c3c0d4a6bbe))
* **registry:** add workorder add-documents and remove-document actions ([400e7d5](https://github.com/UteamUP/cli/commit/400e7d523cea0fd22a4af3c33c93f8a84eb642a2))


### Miscellaneous

* **paperclip:** ignore .paperclip-inbound attachment staging ([5bd106e](https://github.com/UteamUP/cli/commit/5bd106e2f21b51e24649de758bb4cd5db1c16561))

## [6.5.0](https://github.com/UteamUP/cli/compare/6.4.1...6.5.0) (2026-11-17)


### Features

* **registry:** add part-request list/get/create/update commands ([#207](https://github.com/UteamUP/cli/issues/207)) ([522933f](https://github.com/UteamUP/cli/commit/522933f09d2cc56094b539f7542e79ee566cddef))


### Tests

* **registry:** cover markdown journal content in reviewed multipart writes ([45472e9](https://github.com/UteamUP/cli/commit/45472e98311bf9a3925667fc45898b201d64c0dd))

## [6.4.1](https://github.com/UteamUP/cli/compare/6.4.0...6.4.1) (2026-11-16)


### Bug Fixes

* **cli:** align report action metadata with served MCP tool names ([d622022](https://github.com/UteamUP/cli/commit/d62202257aa631fd6f70c3f953a5519478a5839d))

## [6.4.0](https://github.com/UteamUP/cli/compare/6.3.3...6.4.0) (2026-11-15)


### Features

* **registry:** certificates and skills use public GUID routes and tenant tag GUIDs ([3fc00dc](https://github.com/UteamUP/cli/commit/3fc00dcd5947724b58217ffa36f707e04983ce34))

## [6.3.3](https://github.com/UteamUP/cli/compare/6.3.2...6.3.3) (2026-11-15)


### Bug Fixes

* support reviewed journal writes through native multipart API ([d78b317](https://github.com/UteamUP/cli/commit/d78b31752455a4e35bb2f50360d43ccdd3a5ac2d))

## [6.3.2](https://github.com/UteamUP/cli/compare/6.3.1...6.3.2) (2026-11-14)


### Documentation

* **registry:** describe lifecycle rule delete as an archive that keeps history ([a9bff77](https://github.com/UteamUP/cli/commit/a9bff775366992c59552b0348601f082b4165313))

## [6.3.1](https://github.com/UteamUP/cli/compare/6.3.0...6.3.1) (2026-11-14)


### Code Refactoring

* **registry:** the IoT device type delete command is replaced by archive and restore ([397b1cc](https://github.com/UteamUP/cli/commit/397b1cc70c4693f9993a9c3d5bd2c1ce253fe37e))

## [6.3.0](https://github.com/UteamUP/cli/compare/6.2.0...6.3.0) (2026-11-14)


### Features

* **registry:** the CLI archives and restores IoT sensors and device types ([6413681](https://github.com/UteamUP/cli/commit/64136812b4db2f5c94f1fac9a6d6b5ef0d9a55b7))


### Tests

* **iot:** pin the sensor and device type archive routes in the guard tables ([bb52445](https://github.com/UteamUP/cli/commit/bb52445472c69275301fe26a47ccc6c6e4f81504))

## [6.2.0](https://github.com/UteamUP/cli/compare/6.1.0...6.2.0) (2026-11-14)


### Features

* **registry:** the CLI archives and restores root cause analyses ([72c2e47](https://github.com/UteamUP/cli/commit/72c2e47cf644606ada0b635a8454cae01dc4b16d))

## [6.1.0](https://github.com/UteamUP/cli/compare/6.0.0...6.1.0) (2026-11-14)


### Features

* **assetgroup:** the CLI archives and restores an asset group ([f3e19f9](https://github.com/UteamUP/cli/commit/f3e19f9ba33114b26f849e4c86537d38e2093fde))
* **quality:** add view filter to quality list commands ([5fc047d](https://github.com/UteamUP/cli/commit/5fc047d9c04ccf37398a82a3a8a2384306d88367))
* **registry:** add filter-preset commands for personal saved hub filters ([fa2e5b5](https://github.com/UteamUP/cli/commit/fa2e5b5b5e70b7d4c30e48ace9790931690be959))
* **route:** the CLI archives and restores an operational route ([0789844](https://github.com/UteamUP/cli/commit/07898448779297aa9384e0a0c8dec870efea446e))


### Bug Fixes

* **assetgroup:** put the archive route cases in the route expansion test ([6dfe9ac](https://github.com/UteamUP/cli/commit/6dfe9ac60810deb80c0c3ef99b98424a91bd61f9))
* **cli:** convert PascalCase MCP tool names to snake_case ([ee15d97](https://github.com/UteamUP/cli/commit/ee15d970392e9adcdc8d7d84032a3713c7646ad7))
* **knowledge:** list and search articles through POST search ([dabb5e0](https://github.com/UteamUP/cli/commit/dabb5e0be338fdf5f863e21cfe4ce8de57a1f6ff))
* **route:** the CLI route archive actions name the real MCP tools ([51bd85a](https://github.com/UteamUP/cli/commit/51bd85a96830bad615752f2215fa196591a15785))
* **workorder:** list --search-term actually filters ([91604e3](https://github.com/UteamUP/cli/commit/91604e30b26285057587223afc99f1ca25318fb7))


### Tests

* **registry:** align route action table and project MCP tool names with shipped registry ([8bb7429](https://github.com/UteamUP/cli/commit/8bb742945e2bf10def573e0661a7d1a958690361))

## [6.0.0](https://github.com/UteamUP/cli/compare/5.26.0...6.0.0) (2026-11-14)


### ⚠ BREAKING CHANGES

* **registry:** ut customer delete and ut vendor delete are removed.

### Features

* **archive:** plan, catalog and portal invitation commands follow archive-only ([deb6f39](https://github.com/UteamUP/cli/commit/deb6f39a7170547ef6e2eac1ec0299c16be1206d))
* **compliance:** certify and calibrate tools from the CLI ([88608bd](https://github.com/UteamUP/cli/commit/88608bd7368a0676929a1a2122adc45b9e3de04b))
* **iot:** add alerts and alert-get commands ([44d2212](https://github.com/UteamUP/cli/commit/44d2212a109ba4ada62ca301b9511e02ee5ea715))
* **knowledge:** add knowledge publish and submit-review commands ([314b459](https://github.com/UteamUP/cli/commit/314b4597afe77fe367838a79ccae9a8a8da4b9dd))
* **registry:** vendors and customers are archive-only ([6fe4c59](https://github.com/UteamUP/cli/commit/6fe4c59170d34cf5e81b4acef5a9f2cbdad5f1f6))
* **search:** change-date, page and scope for ut search ([793ffec](https://github.com/UteamUP/cli/commit/793ffecf2c3da7c3d6fe1a92e0cefeca6b16e8d5))
* **weather:** add coordinates command for current weather at a point ([dc015ed](https://github.com/UteamUP/cli/commit/dc015ed4c2e1bc5af5bd45e90839453d1493c96e))
* **workorder:** parent work order, site pin flags and a children command ([66f752b](https://github.com/UteamUP/cli/commit/66f752b92ffa6cf31d2f577a2ab10c7a11314a50))
* **workorder:** similar command lists past jobs and what fixed them ([f63a01b](https://github.com/UteamUP/cli/commit/f63a01b1749c346ba644cd88f6347ab50db77b0f))


### Bug Fixes

* **cli:** call employee certificates qualifications in help text ([78a230d](https://github.com/UteamUP/cli/commit/78a230dc3c826a132d78ec5e81d1b9ec56cf6456))


### Tests

* **customer:** drop delete expectations after archive-only change ([88f8cb3](https://github.com/UteamUP/cli/commit/88f8cb3bf32b8280eb32ca84b1da5d208d4270ed))

## [5.26.0](https://github.com/UteamUP/cli/compare/5.25.0...5.26.0) (2026-11-13)


### Features

* **archive:** list and read archived records from Tenant Management ([33d3db8](https://github.com/UteamUP/cli/commit/33d3db80b00d3dc5304124114995b11a1dc1275d))
* **registry:** add archive and restore to agents, reports, automations and spaces ([25fae05](https://github.com/UteamUP/cli/commit/25fae055408b31ff0689527b790bcef41f3ac8d9))


### Bug Fixes

* **registry:** type the archive kind argument and extend the knowledge space guard ([7defcba](https://github.com/UteamUP/cli/commit/7defcbae75e94510248f65845b843d2fdef5a454))

## [5.25.0](https://github.com/UteamUP/cli/compare/5.24.0...5.25.0) (2026-11-13)


### Features

* **registry:** add archive and restore actions for record-based domains ([f917dd3](https://github.com/UteamUP/cli/commit/f917dd3912586d23b38473474fd48db26e37a07b))


### Tests

* **registry:** assert tag archive and restore registration ([93f8bd2](https://github.com/UteamUP/cli/commit/93f8bd2824fd4c4d9716ccb7849116621120f969))

## [5.24.0](https://github.com/UteamUP/cli/compare/5.23.0...5.24.0) (2026-11-12)


### Features

* expose document library history reads in CLI ([a914482](https://github.com/UteamUP/cli/commit/a91448230635e62dc375fb803a9e79a48fec6909))
* expose work permit project link options ([1bde2f6](https://github.com/UteamUP/cli/commit/1bde2f6413afd47d53b8c1a7aaaab3d3aa53affa))

## [5.23.0](https://github.com/UteamUP/cli/compare/5.22.0...5.23.0) (2026-11-12)


### Features

* **search:** expose global search across readable records ([4134c91](https://github.com/UteamUP/cli/commit/4134c914a632bed9f771a69ae2ac01f127149980))

## [5.22.0](https://github.com/UteamUP/cli/compare/5.21.0...5.22.0) (2026-11-10)


### Features

* **workforce:** expose preview payroll preparation actions ([9279004](https://github.com/UteamUP/cli/commit/92790044a969d988919b7c9f8d26a5c0866caca7))

## [5.21.0](https://github.com/UteamUP/cli/compare/5.20.0...5.21.0) (2026-11-10)


### Features

* **analytics:** add value-overview read to maintenance-analytics ([7c90bcc](https://github.com/UteamUP/cli/commit/7c90bcc2f512a1777e0e224470ed289ad25ac242))
* expose tenant member access controls ([b6df9d3](https://github.com/UteamUP/cli/commit/b6df9d3f8436a48607c904f3ab831ef144c0a556))
* **inventory:** expose context search and handling reminders ([5762b0a](https://github.com/UteamUP/cli/commit/5762b0ac1eef57e3da227f3bc23981ed80ee6b40))
* **workforce:** expose preview time review, absence and presence actions ([a703fcd](https://github.com/UteamUP/cli/commit/a703fcd66d8ca4aa1178230442088b1bc2f11d2b))


### Tests

* **inventory:** cover context and handling route contracts ([1699ee2](https://github.com/UteamUP/cli/commit/1699ee297f68b7514b41958de12ea141f1d92b16))

## [5.20.0](https://github.com/UteamUP/cli/compare/5.19.0...5.20.0) (2026-11-09)


### Features

* add paged tenant sensor discovery to the CLI [skip ci] ([c4d224d](https://github.com/UteamUP/cli/commit/c4d224d0ce36e71c1618894fee5b237129ef9e8d))
* expose guarded Azure hosting refresh ([c935a91](https://github.com/UteamUP/cli/commit/c935a91cfeaebcf98298583dcba13f6fff1ff4b9))
* expose protected Hosting email budget settings ([47e8f5a](https://github.com/UteamUP/cli/commit/47e8f5a759b5dc3af9a15065b5d8e14e423c3b9a))
* expose reviewed safety acknowledgement batches [skip ci] ([d369fb2](https://github.com/UteamUP/cli/commit/d369fb27efaf8a55af62d8e69b8685e63359779a))
* expose saved hosting cost overview to platform admins ([77abe6b](https://github.com/UteamUP/cli/commit/77abe6bc1821c94fbd5694ae6167b4d7299bb394))
* **tenant-lifecycle:** add always-free-demo command ([430817b](https://github.com/UteamUP/cli/commit/430817bcb42ac75362eec708388b6d52997c613d))


### Bug Fixes

* complete hosting and sensor route contracts ([5e84b62](https://github.com/UteamUP/cli/commit/5e84b626267052463f0e7e0438c871da5afb521b))
* expose guarded Hosting permission recovery ([1ae3ee3](https://github.com/UteamUP/cli/commit/1ae3ee38a8f260a15f5a6a7a1fa5bbcf606e4cf7))

## [5.19.0](https://github.com/UteamUP/cli/compare/5.18.0...5.19.0) (2026-11-06)


### Features

* add tenant-lifecycle settings-get and settings-update ([75adc4d](https://github.com/UteamUP/cli/commit/75adc4d5fc21ccfe08e22c08eeb9666f6d5168fa))
* **asset:** add --confirm-iot-meter-removal to asset update and patch ([116cac7](https://github.com/UteamUP/cli/commit/116cac763995ea8ec062ae97c4849367c6235aeb))
* **inventory:** archive and restore inventory items from the CLI ([15f431b](https://github.com/UteamUP/cli/commit/15f431b1bb7a7b8e87a90788fcd5751d188c3ae9))
* **registry:** archive and restore commands for every archivable record ([9ba2e61](https://github.com/UteamUP/cli/commit/9ba2e61d15f7d0a6bdba57109e73c90fa9c63568))


### Bug Fixes

* **security:** never save UTEAMUP_* environment overrides to the config file ([bc66662](https://github.com/UteamUP/cli/commit/bc6666231fd69043179eea36e80151807b70c0a3))
* **security:** use os.Root for download file creation and omit env secrets when saving config ([3ef1b4a](https://github.com/UteamUP/cli/commit/3ef1b4afdc23af411779c0009eb383fd8e1def23))


### Documentation

* **registry:** mention isOptionalForCompletion in the list template model help ([6958738](https://github.com/UteamUP/cli/commit/695873839008368b60acb79234c2bd27d1516e35))


### Tests

* **registry:** pin the inventory and IoT archive routes ([356efbb](https://github.com/UteamUP/cli/commit/356efbbc414ee3adf6e6fb4e0f24cb8b6323bb4b))

## [5.18.0](https://github.com/UteamUP/cli/compare/5.17.0...5.18.0) (2026-11-05)


### Features

* add the tenant-lifecycle domain ([d510edc](https://github.com/UteamUP/cli/commit/d510edc5c7568f6bbb422a26aa24c16a9a6bd71a))
* **comment:** implement tenant-scoped comment management actions and tests ([d1cec51](https://github.com/UteamUP/cli/commit/d1cec51b8c0ce84a3623615c41a10f346b377c43))


### Tests

* set public secret fixture modes independently of umask ([3a03b16](https://github.com/UteamUP/cli/commit/3a03b16be2672e7ff7fd148d1cdb2f6b758bd58e))

## [5.17.0](https://github.com/UteamUP/cli/compare/5.16.0...5.17.0) (2026-11-04)


### Features

* **analytics:** expose measured maintenance reads and emergency classification ([1b86c0b](https://github.com/UteamUP/cli/commit/1b86c0bb13e1a14b384792238f31e4657bd762cd))
* **asset-bom:** mirror reviewed PDF workflow in the CLI ([add3754](https://github.com/UteamUP/cli/commit/add37545c40b34f643bad18f6f2a6c8aa7fe6241))
* expose complete asset patch fields and durable request identity ([1aac5df](https://github.com/UteamUP/cli/commit/1aac5df3ad8a9d5a6715e4653e500069589b8304))
* **marketplace:** expose personal worker acceptance and timesheets in CLI ([cbae6b4](https://github.com/UteamUP/cli/commit/cbae6b44e5b9b040c93169c9b53c7fecfe7cea03))
* mirror reviewed stock publication terms in the CLI ([13d2960](https://github.com/UteamUP/cli/commit/13d296018c60c4cdf8487f2f935abc0cd3e624f9))

## [5.16.0](https://github.com/UteamUP/cli/compare/5.15.0...5.16.0) (2026-11-04)


### Features

* add exact physical identity filters to IoT history ([ccd5e80](https://github.com/UteamUP/cli/commit/ccd5e804fd46ab36cabda6bc7483fdeb21272979))


### Bug Fixes

* accept reviewed initial IoT source revisions ([9b91c11](https://github.com/UteamUP/cli/commit/9b91c11e6613c4b3f205e55fefaf2d99424df242))

## [5.15.0](https://github.com/UteamUP/cli/compare/5.14.0...5.15.0) (2026-11-03)


### Features

* expose reviewed component lifecycle commands ([d1c1cf6](https://github.com/UteamUP/cli/commit/d1c1cf613d426c0df6f3b46a75c4dc8207b49295))
* expose reviewed IoT component identity commands ([82e44d3](https://github.com/UteamUP/cli/commit/82e44d3ca1c9e2f028ee80cde6400810fdb05e79))


### Bug Fixes

* align component commands with served MCP names ([33aa59f](https://github.com/UteamUP/cli/commit/33aa59f2b525244aa36d6725f2c6f6c01af95a46))


### Tests

* pin the new IoT component identity routes ([1152a03](https://github.com/UteamUP/cli/commit/1152a032ab41cf67d5989d65db7e63068c10e06f))
* use a valid declared hardware identity namespace ([95ed8b4](https://github.com/UteamUP/cli/commit/95ed8b4e0d57b8cf786e84a34dba2ebfa925c0ed))

## [5.14.0](https://github.com/UteamUP/cli/compare/5.13.0...5.14.0) (2026-11-03)


### Features

* add reviewed asset archive commands ([47c5ccf](https://github.com/UteamUP/cli/commit/47c5ccf03802a23935240993b7d190db21ba7503))
* expose actual workorder completion and correction flags ([6c700b7](https://github.com/UteamUP/cli/commit/6c700b727601608062970e7023fea5c57d2c804b))
* expose inventory network associations and meter history ([a860193](https://github.com/UteamUP/cli/commit/a8601934f207cbd16c9d466b0409575057c77c6b))

## [5.13.0](https://github.com/UteamUP/cli/compare/5.12.0...5.13.0) (2026-11-02)


### Features

* **iot:** expose metadata identifier correction in CLI ([7568e03](https://github.com/UteamUP/cli/commit/7568e0317e900827f362daa0dc337ac8a4f67c67))


### Bug Fixes

* route part stock reads through authenticated REST ([753bb7e](https://github.com/UteamUP/cli/commit/753bb7e041d3745c82954596722c19b7f8306af6))

## [5.12.0](https://github.com/UteamUP/cli/compare/5.11.0...5.12.0) (2026-11-02)


### Features

* **asset:** expose equipment identity update and patch flags ([cbba507](https://github.com/UteamUP/cli/commit/cbba50713605914ab69423f3c0f9dec40fdff6d1))
* link stock removals to assets through CLI ([78c2238](https://github.com/UteamUP/cli/commit/78c223853f85f09e77cf451858b6f90840397095))
* mirror purchase receipts and protected document readback ([9f22450](https://github.com/UteamUP/cli/commit/9f2245055ce399d03513e2717d34ae967eb38ce0))


### Miscellaneous

* merge CLI release metadata ([ed0525e](https://github.com/UteamUP/cli/commit/ed0525e19a24ac71834273cada3668c87206f5ea))

## [5.11.0](https://github.com/UteamUP/cli/compare/5.10.0...5.11.0) (2026-11-02)


### Features

* **asset:** add lifecycle stage request command ([8f77322](https://github.com/UteamUP/cli/commit/8f773229114222f89997831cbf88143fe051c528))
* **cli:** add GUID inventory reads and partial updates ([319f84b](https://github.com/UteamUP/cli/commit/319f84b8ab2236e4aa2fa52ffddf86f632284b09))
* **cli:** expose catalog part value currency selection ([c253cf7](https://github.com/UteamUP/cli/commit/c253cf7cb11292216248dd39d95ef70d09929a2d))
* **cli:** expose per-key IoT command opt-in ([e5ba802](https://github.com/UteamUP/cli/commit/e5ba802503a7140e809a168cd21564383b472c6a))
* **cli:** expose single stock item creation with exact quantities ([b813878](https://github.com/UteamUP/cli/commit/b813878d0899db2ed8187ecc77a3198342a9ce88))
* **cli:** mirror GUID catalog images and reporter replies ([082b372](https://github.com/UteamUP/cli/commit/082b3727652ba2c8c6c22011020c391c5d37ee7b))
* **cli:** optionally set web imports as profile images ([47774b1](https://github.com/UteamUP/cli/commit/47774b184b5f6c7b17e8deb5bc250ed126fccc16))
* **iot:** add device type management commands ([a2982b8](https://github.com/UteamUP/cli/commit/a2982b8e07c98f8b3c63dc388b3f69cfd4c857ed))
* support IP client links and IoT source markers ([36f756c](https://github.com/UteamUP/cli/commit/36f756ca80816d2997a9cf7ea5c2e20833f10c1e))


### Bug Fixes

* **cli:** validate body MIME choices independently of route segments ([6b619e9](https://github.com/UteamUP/cli/commit/6b619e969df4a0b1d12cf097da7d57935aff1c56))
* **mcp:** send required streamable HTTP accept header ([f7e41ae](https://github.com/UteamUP/cli/commit/f7e41aecda939d2d83a5127d08736ff2a39d6c32))


### Tests

* **cli:** distinguish inventory MCP operations from REST routes ([54506f1](https://github.com/UteamUP/cli/commit/54506f1d4f60a5a909dc3171e1cf4781c2140cf6))

## [5.10.0](https://github.com/UteamUP/cli/compare/5.9.0...5.10.0) (2026-11-01)


### Features

* add alert workorder actions for IoT alerts ([91b121f](https://github.com/UteamUP/cli/commit/91b121f74f70a2eeffebc6ccf68f2ff0dbcc89dc))
* expose meter chart and visibility preferences ([7d148b0](https://github.com/UteamUP/cli/commit/7d148b072343258a6da67126b5833fae2ad1adf2))


### Bug Fixes

* expose floorplan reads through public GUIDs ([816c426](https://github.com/UteamUP/cli/commit/816c426bab5b6a84774c8da96bd27e99379b65b4))


### Tests

* pin IoT alert workorder CLI routes ([cb56d1c](https://github.com/UteamUP/cli/commit/cb56d1cf15cb81355adb9e2d6809d67975ef053b))

## [5.9.0](https://github.com/UteamUP/cli/compare/5.8.0...5.9.0) (2026-10-29)


### Features

* add network client actions for IoT device management ([0794795](https://github.com/UteamUP/cli/commit/07947950970000f65ec464ae78ef4e19bef7975e))
* add transaction-ship action and related flags for seller fulfillment ([bf402e0](https://github.com/UteamUP/cli/commit/bf402e0cb2cbba033a6a699b56611c45b4b703f6))
* complete marketplace shipment and discovery workflows ([b255cfc](https://github.com/UteamUP/cli/commit/b255cfc77f13fe9bf96ba4e306088cbedcfccd40))
* expose asset activity comments through GUID routes ([505a903](https://github.com/UteamUP/cli/commit/505a903b19f0798afa173b05712416a292d84235))
* expose quantity stock installation in MCP and CLI ([986483b](https://github.com/UteamUP/cli/commit/986483be8dd43f9453f7ec4da22ac47f8f247a17))
* include optional project-stage-guid and needed-date in project BOM actions ([bf402e0](https://github.com/UteamUP/cli/commit/bf402e0cb2cbba033a6a699b56611c45b4b703f6))
* **iot:** add --location-floor-guid to device-create and device-update ([6c89a46](https://github.com/UteamUP/cli/commit/6c89a464ce55dc822651af73ff9437792b8f5ec3))
* review asset group draft matches before approval ([98892c8](https://github.com/UteamUP/cli/commit/98892c875b235c8bca2534b3f58a75a5e8fe0eec))


### Bug Fixes

* preserve IoT room assignment and linked asset location ([7c15e8d](https://github.com/UteamUP/cli/commit/7c15e8d3faa12510268e32283c6e989863c3f140))

## [5.8.0](https://github.com/UteamUP/cli/compare/5.7.0...5.8.0) (2026-10-28)


### Features

* expose company and team recorded activity summaries ([d1a93c2](https://github.com/UteamUP/cli/commit/d1a93c2a74944dba751ecd2d8da84392454a4991))
* expose complete tenant asset health summary ([edeca83](https://github.com/UteamUP/cli/commit/edeca837e5628792047b93e43940f89b9a920980))
* expose explicit equipment safety review commands ([12c1c70](https://github.com/UteamUP/cli/commit/12c1c702c23ae56218f0841384a7dcc8e91bcaee))
* expose personal push pause for interactive users ([71e9581](https://github.com/UteamUP/cli/commit/71e9581f3f04610f74f0187d730475d233f90b95))


### Bug Fixes

* **cli:** reject empty GUIDs on the asset-safety review actions ([bf64815](https://github.com/UteamUP/cli/commit/bf64815825ea8ff71e9f13753ec3523f6ff9eb65))


### Documentation

* describe RFQ origin references on marketplace transactions ([043c96e](https://github.com/UteamUP/cli/commit/043c96e423aa6fbebb998a244042fba9bbf65ed2))

## [5.7.0](https://github.com/UteamUP/cli/compare/5.6.0...5.7.0) (2026-10-28)


### Features

* add paged saved plan discovery to operations brain ([566ec30](https://github.com/UteamUP/cli/commit/566ec300783044662b242f032109ef96a7463604))
* detach an asset document using public GUIDs ([e259659](https://github.com/UteamUP/cli/commit/e2596599076016ab3886eab1dcb1eaaeb8cf4473))
* document contract payer updates and preserve explicit clears ([9e25be4](https://github.com/UteamUP/cli/commit/9e25be48805e649e63760aa7b504608710c699ed))
* expose assigned assets for a stock item ([0545df9](https://github.com/UteamUP/cli/commit/0545df9ce54709a52ee1821ee7d65e78b71d93f4))
* expose measurement display settings in CLI ([dc8e2ff](https://github.com/UteamUP/cli/commit/dc8e2ff847004b7282d99818d1e684de70ddc830))
* expose planned stock arrival commands ([31df53d](https://github.com/UteamUP/cli/commit/31df53ddb3d79eee30d326fef0cccbb2a8a1246a))
* let requesters withdraw or request closure of their work ([3e3bace](https://github.com/UteamUP/cli/commit/3e3bace7d6c60f56332ed41661159149215834e9))


### Bug Fixes

* **cli:** reject the empty GUID on requester workorder actions ([e8f63fe](https://github.com/UteamUP/cli/commit/e8f63fe52bbe79480442a352ca6a4a852669defe))


### Miscellaneous

* sync CLI 5.6.0 release metadata ([d46bf56](https://github.com/UteamUP/cli/commit/d46bf56c67d475c7a279e1aad6eff093234f1d22))

## [5.6.0](https://github.com/UteamUP/cli/compare/5.5.0...5.6.0) (2026-10-28)


### Features

* add AI request user model and status filters ([0ec77ae](https://github.com/UteamUP/cli/commit/0ec77ae0a9705b5843c89b06e71720d658dbc7dd))


### Bug Fixes

* **asset:** use public GUIDs and expose document link patches ([8cb3b19](https://github.com/UteamUP/cli/commit/8cb3b1907e96e284d405ae183619403fffdd4290))
* **auth:** retain the API key tenant for CLI requests ([945bcba](https://github.com/UteamUP/cli/commit/945bcbac84544ae53490c0ba5bf5249181ff5f3b))
* **cli:** align asset route keys and usage-filter validation ([33ff4f4](https://github.com/UteamUP/cli/commit/33ff4f4d0fbae5fbf227a725d5e39d8b7386f477))
* **parts:** expose GUID stock levels in the CLI ([a19d12a](https://github.com/UteamUP/cli/commit/a19d12a4e0d843b288f9419f17225cdfcfcd6c5c))

## [5.5.0](https://github.com/UteamUP/cli/compare/5.4.0...5.5.0) (2026-10-28)


### Features

* add tenant AI usage request history command ([ff0c824](https://github.com/UteamUP/cli/commit/ff0c82492b6e0f2168ecd1d1ede32b6f52965b91))
* **association:** add housing association meeting, vote and notice commands ([680f70c](https://github.com/UteamUP/cli/commit/680f70ce7079b1e6f9128bf81dc00cdab08e4d30))
* **iot:** add overview telemetry command and update tests ([7e70d05](https://github.com/UteamUP/cli/commit/7e70d05688209224f090d53193a4f75fcd3afa34))
* **security:** implement media scan budget and directory traversal limits ([f9a5afe](https://github.com/UteamUP/cli/commit/f9a5afe879677cee97b94ed88e110ebd172335fb))


### Bug Fixes

* **ai-usage:** drop task-key filter from requests history ([3aa75df](https://github.com/UteamUP/cli/commit/3aa75dfefe7f4dd2c7bec9d900f8b13de6b8a144))

## [5.4.0](https://github.com/UteamUP/cli/compare/5.3.0...5.4.0) (2026-10-23)


### Features

* **tenant:** UteamUP Home children commands ([0db3046](https://github.com/UteamUP/cli/commit/0db30468a8666d364e771d5c5f31e8534a10f0a9))

## [5.3.0](https://github.com/UteamUP/cli/compare/5.2.0...5.3.0) (2026-10-23)


### Features

* **marketplace:** show-in-public-catalog flag on requirement drafts ([67f3127](https://github.com/UteamUP/cli/commit/67f3127e3945ba89db4cdc21e3b4ba8af663f8a6))

## [5.2.0](https://github.com/UteamUP/cli/compare/5.1.0...5.2.0) (2026-10-23)


### Features

* **asset:** delete an asset by GUID ([d5adb6b](https://github.com/UteamUP/cli/commit/d5adb6b14046eaa5fcdd8ac89d2c87c2d7f44374))
* **asset:** ut asset patch --asset-type-guids and --primary-asset-type-guid ([bb9b6b9](https://github.com/UteamUP/cli/commit/bb9b6b90ecf1d325bea02b457e5ea49446a61d68))
* **identity:** ut identity status shows the signed-in user's electronic ID verification ([176414a](https://github.com/UteamUP/cli/commit/176414a5525829534e0f4d3d15aad741d29be6e7))
* **iot:** ut iot device and device-key commands ([cc0a419](https://github.com/UteamUP/cli/commit/cc0a4191227a174383bb84e6ecd4de3953f98859))
* **model3d:** add ut model3d spec-lookup ([3e30793](https://github.com/UteamUP/cli/commit/3e30793f6ec3c9ec6cabcec11cec1ce47fafd2e5))
* **model3d:** view-photos action finds a product's photos by side ([e021158](https://github.com/UteamUP/cli/commit/e021158c500a8f652633715403d43dd9e0972582))
* **subscription-lifecycle:** extend-period action ([ec1b6f1](https://github.com/UteamUP/cli/commit/ec1b6f1d32efdc4ebf949facb2a08cd772a0d3a4))
* **tenant:** transfer-ownership and home-membership-set commands ([2566728](https://github.com/UteamUP/cli/commit/2566728478187af93ac7a0d3f4ec7f965a705ae3))


### Bug Fixes

* **model3d:** spec-lookup refuses the empty item GUID ([7ae7abb](https://github.com/UteamUP/cli/commit/7ae7abbe821915767ed991a3e5c240e05995b818))
* **release:** restore published 5.1.0 metadata ([62c59f7](https://github.com/UteamUP/cli/commit/62c59f7b280d79fa266fd5017c4dfee1a655c11c))


### Documentation

* **iot:** state the telemetry range defaults and the 90-day limit on the flags ([38f4485](https://github.com/UteamUP/cli/commit/38f4485bf265dd635571f4fa3389b2790e7abfb3))
* **iot:** ut iot devices explains connectionState ([c5a3072](https://github.com/UteamUP/cli/commit/c5a3072caeb69e930fe72c0c17a0077dc8a26cac))
* **registry:** product-web-files search defaults to manufacturer and model ([9220787](https://github.com/UteamUP/cli/commit/9220787ff515f7ad53e24e2c390f7dc2aa4f93de))

## [5.1.0](https://github.com/UteamUP/cli/compare/5.0.1...5.1.0) (2026-10-22)


### Features

* **auth:** ut login --browser and --provider for web sign-in ([d652541](https://github.com/UteamUP/cli/commit/d652541cf00041f64621b9fe7958e929760994da))
* **model3d:** add ut model3d duplicate ([0f57ce5](https://github.com/UteamUP/cli/commit/0f57ce5d9220495df3272b3ade236b49eafda5a6))
* **registry:** product-web-files search and import commands ([1b71f1a](https://github.com/UteamUP/cli/commit/1b71f1afe38767ba2683d6a53157f9f33263d102))


### Bug Fixes

* **auth:** send only the loopback port to the web approval page ([584c289](https://github.com/UteamUP/cli/commit/584c289dbfda447e2b1c3ca46a329b90b1340189))


### Documentation

* **release:** document rebuilding a tagged release without assets ([5c8701c](https://github.com/UteamUP/cli/commit/5c8701c5100701e4842a9262de537b317a7b2a5c))


### CI/CD

* **release:** allow rebuilding an existing release tag with GoReleaser ([030a073](https://github.com/UteamUP/cli/commit/030a073806c144e2e7f0b8ed9ef4ff7be6561846))

## [5.0.1](https://github.com/UteamUP/cli/compare/5.0.0...5.0.1) (2026-10-21)


### Bug Fixes

* **auth:** request the REST resource in the API-key token exchange ([71c829e](https://github.com/UteamUP/cli/commit/71c829e1714e947380dbb317d8869f1b83df3679))

## [5.0.0](https://github.com/UteamUP/cli/compare/4.9.0...5.0.0) (2026-10-20)


### ⚠ BREAKING CHANGES

* **security:** `login --api-key=KEY --api-secret=SECRET` is refused; use --api-key-auth, --api-key-file / --api-secret-file or --api-secret-stdin.

### Features

* **floorplan-scene:** add scan draft read commands ([ed7a151](https://github.com/UteamUP/cli/commit/ed7a15136032f1ba63b9a8ec55fa52564e39a0a5))
* **model3d:** add the 3D model library and scene items commands ([98f2825](https://github.com/UteamUP/cli/commit/98f2825b6ae9beda5f9d2feee7225271f15f0b8e))
* **model3d:** model3d-catalogue domain for the cross-tenant 3D model catalogue ([8b1ead1](https://github.com/UteamUP/cli/commit/8b1ead1123b41d0ec624d39815186d4d0708d75a))


### Bug Fixes

* **security:** keep API credentials off the command line and private files owner-only ([95a7269](https://github.com/UteamUP/cli/commit/95a7269ec3053ea10c07b2099496a5a7621c53e0))


### Code Refactoring

* **floorplan-scene:** take scan draft GUIDs as positional args ([303b725](https://github.com/UteamUP/cli/commit/303b725e84bd2c1396038690e652824e95fc1b70))


### Tests

* **cli:** expect the setup-guidance config error when the config file is missing ([2157998](https://github.com/UteamUP/cli/commit/2157998f1a1628aaf9b16cbd4a519987ca25967b))

## [4.9.0](https://github.com/UteamUP/cli/compare/4.8.0...4.9.0) (2026-10-19)


### Features

* add canonical personal qualification CLI actions ([b138776](https://github.com/UteamUP/cli/commit/b1387763ed7cf648a18644cdf6bd179cf758d797))
* add reviewed location access schedule contracts ([c724233](https://github.com/UteamUP/cli/commit/c7242332aa06b9bc7aea9117a7a0b71f967a885c))
* add reviewed Location compliance commands ([5baf934](https://github.com/UteamUP/cli/commit/5baf9342e1ba3e21819e52b6e611f5f8235ac765))
* **asset:** add --manufacturer-vendor-guid to asset patch ([43b3d83](https://github.com/UteamUP/cli/commit/43b3d836f5aca061f9dc5c879934222d698fa912))
* **asset:** patch text and lifecycle dates and manage purchase price ([c923fbd](https://github.com/UteamUP/cli/commit/c923fbdc6cd28550c8d64a582f06d3248fac4b81))
* **cli:** floorplan-scene domain ([1fd5ebc](https://github.com/UteamUP/cli/commit/1fd5ebc0c145efd543c48060f21c6dd42f505d75))
* **cli:** project-prerequisite domain ([9a73e9c](https://github.com/UteamUP/cli/commit/9a73e9c6eca86d2fbca9032059f5ffc65d83b799))
* **cli:** workorder-dependency and template prerequisite domains ([dbb638e](https://github.com/UteamUP/cli/commit/dbb638eb82387365c914c01292a1415fc8cc48d8))
* **contract:** address contracts by public GUID ([0acdda6](https://github.com/UteamUP/cli/commit/0acdda6645cbb747b39f776b8e296ed4957ff1e0))
* expose scoped classification workorders in CLI ([3853f9a](https://github.com/UteamUP/cli/commit/3853f9ac48ae7ab2d994aec4990b5200835e83d2))
* **location:** name search, GUID get tool name and node-tree read ([624825b](https://github.com/UteamUP/cli/commit/624825b67db608c7f4d27150f5d007c5dbdc7fb7))
* preserve customer mutation identity in CLI requests ([779a3aa](https://github.com/UteamUP/cli/commit/779a3aa929dfa4cf9c4bb75877040775ff446c2e))
* **registry:** mcpconnections domain for AI assistant links ([8015533](https://github.com/UteamUP/cli/commit/80155339b1f7297ddd627dcfd0d7b47489bd1da5))
* **registry:** workorder list-preview command ([4000620](https://github.com/UteamUP/cli/commit/40006206a2916d4d73766b62cfd5be3b19ce6ed8))
* route location mutations with original receipt metadata ([de325d9](https://github.com/UteamUP/cli/commit/de325d9f0d0f9dddfcfdc0d7cbfb3d2e6f59a903))
* **stock:** create, update and delete stock locations ([70845e7](https://github.com/UteamUP/cli/commit/70845e726f2a7f71587e98bdc3bfee5a570bbae5))
* support reviewed location knowledge links and receipts ([bbe67ec](https://github.com/UteamUP/cli/commit/bbe67ec1b595f54c370c3f1eb401c1bf79eea1c0))
* support scoped location hierarchy mutation contracts ([104e153](https://github.com/UteamUP/cli/commit/104e153b9b528e29a47f873ae08e07c93c59349e))
* use reviewed GUID classification writes in CLI ([2d48c35](https://github.com/UteamUP/cli/commit/2d48c35f0689917570f1783662b159ecbd0f7162))
* **workorder-template:** list and create template schedules ([a240e37](https://github.com/UteamUP/cli/commit/a240e3723fbded05a470bd0318b95cf4447d2a28))


### Bug Fixes

* **asset:** route get-by-guid, assigned stock and aggregated documents ([ab266d3](https://github.com/UteamUP/cli/commit/ab266d3ec2b5dd69445331bc2f844403c584a2dc))
* **contract:** send contract create and update as form data ([b2e12cb](https://github.com/UteamUP/cli/commit/b2e12cbed03d4440389d73938cda41b7a1f81116))
* forward original retry keys for handover section commands ([a09aff6](https://github.com/UteamUP/cli/commit/a09aff63e24f9729d9d7a56c5b4559a7655cd153))
* **registry:** give every non-standard action a real route ([a64a718](https://github.com/UteamUP/cli/commit/a64a718639f5435275eda38f6f5207cda43bb81d))
* route customer CLI actions through GUID endpoints ([3dda3b0](https://github.com/UteamUP/cli/commit/3dda3b00921bf5df47496ebb0abfebb9b89064e1))
* use public GUIDs and bounded asset energy reads ([a9f38a4](https://github.com/UteamUP/cli/commit/a9f38a4bdc8b2c73ea58b70d3f2d40d913cdf68c))
* use public team GUIDs and support original mutation metadata ([484d54f](https://github.com/UteamUP/cli/commit/484d54fb182021d600f7f29c37bba117d39d644f))


### Miscellaneous

* **bugs:** point create, mine and conversation at the new MCP tool names ([90cf92a](https://github.com/UteamUP/cli/commit/90cf92af265e2ed4dd554c67362edca892d9b361))


### Code Refactoring

* **stock:** follow the renamed stock location MCP tools ([940ead6](https://github.com/UteamUP/cli/commit/940ead68119b08e85fa333284105f54d78d90144))


### Documentation

* **lists:** mention several checklist paths in the template file help ([318b98d](https://github.com/UteamUP/cli/commit/318b98d9630e80ef1b6c0bdc11f5b322bc7f151e))


### Tests

* pass an action value to energy route assertions ([26b65fe](https://github.com/UteamUP/cli/commit/26b65fe082e50aafc81de537cde7bb440a13ba12))
* **registry:** cover reviewed Location actions in knowledge and RBAC tests ([72d13d8](https://github.com/UteamUP/cli/commit/72d13d864497ae988b9320b7b587f49467fd45dc))

## [4.8.0](https://github.com/UteamUP/cli/compare/4.7.0...4.8.0) (2026-10-15)


### Features

* add confirmed vendor compliance device delivery commands ([896676e](https://github.com/UteamUP/cli/commit/896676e1a434dd20ae839e1d3a00484656731c21))
* add reviewed vendor message device commands ([832b0b7](https://github.com/UteamUP/cli/commit/832b0b7337b671968810d70fe43970252fe8d6c6))
* **stock:** add stock takes action for tenant-wide counts ([bb9cc81](https://github.com/UteamUP/cli/commit/bb9cc816fb3e0963b87ede8449c3204f662cda09))

## [4.7.0](https://github.com/UteamUP/cli/compare/4.6.0...4.7.0) (2026-10-15)


### Features

* Add confirmed GUID-based Knowledge relative move command ([678a0a4](https://github.com/UteamUP/cli/commit/678a0a47ba334c5fade2315390fd3f9fe18e0232))
* add confirmed rating device delivery commands ([7369b02](https://github.com/UteamUP/cli/commit/7369b0282df17ebd9d6bc8bd096c1c7a7dd3ef1a))
* add confirmed Vendor device protocol commands ([f8a1334](https://github.com/UteamUP/cli/commit/f8a1334e091522b346d7a544a9122a9f08c77819))


### Bug Fixes

* constrain cleanup and media checkpoint trust boundaries ([fa94c39](https://github.com/UteamUP/cli/commit/fa94c39e6abc4e82d63fb39fcfe9ea2885b4e485))
* send the MCP-enabled API key field expected by the backend ([074be1e](https://github.com/UteamUP/cli/commit/074be1e765abac94a3e3d1ff09eb4b21e0153074))


### Tests

* require explicit retry of reviewed project mutations ([a92bd37](https://github.com/UteamUP/cli/commit/a92bd37ccdf62f3f69a7aaa9988ecad12f6633e5))

## [4.6.0](https://github.com/UteamUP/cli/compare/4.5.0...4.6.0) (2026-10-11)


### Features

* **billing:** add subscription-lifecycle grant-without-payment ([b21cd52](https://github.com/UteamUP/cli/commit/b21cd526dc4204c2a1b0a0210dcc076c6250bc36))
* **journal:** add customer, contact and vendor mention lookups ([ab7a2d3](https://github.com/UteamUP/cli/commit/ab7a2d320468ed0cc607e8d36386003e5a684f43))
* **journal:** add search-locations mention lookup ([b712531](https://github.com/UteamUP/cli/commit/b712531bd15979f87c87308b3f7015abb752e94e))
* **radio:** add history filters, always-transcribe and transcription retry commands ([a2c37e7](https://github.com/UteamUP/cli/commit/a2c37e7a44d89b1d6045ea3c09197f5a2bbee7d9))


### Bug Fixes

* preserve CLI credential and filesystem boundaries ([2a1f73a](https://github.com/UteamUP/cli/commit/2a1f73a146ba5db2fd808299207f3fcae44fa469))


### Tests

* exercise FIFO reads through the anchored source opener ([e4880c6](https://github.com/UteamUP/cli/commit/e4880c6391c8264ea86898ead2db3acab6c3a9de))

## [4.5.0](https://github.com/UteamUP/cli/compare/4.4.0...4.5.0) (2026-10-09)


### Features

* add explicit Contact logical type dependency contract ([82688d3](https://github.com/UteamUP/cli/commit/82688d306c1b1314afcc064711d328ccd49811bf))
* add reviewed ICE commands and preserve original JSON numbers ([46790d8](https://github.com/UteamUP/cli/commit/46790d86a9700668c5750b84454ac712c240e9d6))
* discover optional company SSO and manage verified domains in CLI ([7dd83d9](https://github.com/UteamUP/cli/commit/7dd83d9625f1d39ab7110b4b23f4d9b389cbd9e1))


### Bug Fixes

* allow asset group draft generation without documents ([500c6bc](https://github.com/UteamUP/cli/commit/500c6bcba7d79584c599a90291ce53c9be3d8dd4))
* hide unsupported helpdesk intake commands ([394cb59](https://github.com/UteamUP/cli/commit/394cb59c8df8b3a522a217c31fc9582a4eb1e958))


### Miscellaneous

* synchronize CLI 4.4.0 release metadata ([7ff998c](https://github.com/UteamUP/cli/commit/7ff998c5d52864b482822405bf2bb03bdaf74758))


### Tests

* **client:** run the tenant header test as an API-key session ([bd3eced](https://github.com/UteamUP/cli/commit/bd3eced4d4a8639001752928503fc95f2aea76a2))
* compare list template request JSON across numeric representations ([696ce25](https://github.com/UteamUP/cli/commit/696ce25fc1fdf3a21061b8b4fc20a4bef39beec0))
* exercise persisted api-key and saml CLI session methods ([cece5dd](https://github.com/UteamUP/cli/commit/cece5dda5d3ef8a2a4e8e81fe6b572827d8afc80))
* observe SAML cancellation after reading the request body ([b7c08da](https://github.com/UteamUP/cli/commit/b7c08da2db35a1de55ca73f2ca492ba4fc0eef5e))

## [4.4.0](https://github.com/UteamUP/cli/compare/4.3.0...4.4.0) (2026-10-08)


### Features

* add fill-existing-assets action and enhance meter reading attributes ([4511b6b](https://github.com/UteamUP/cli/commit/4511b6bfdcd0ca66d88391d128d625a4582d1746))
* asset-ai-builder commands ([92778dd](https://github.com/UteamUP/cli/commit/92778dd695e35d4227f7d5935d09a88a0eab2072))
* **code:** add code target-generate for printable barcodes ([ef2baab](https://github.com/UteamUP/cli/commit/ef2baabb45288905840f45335e0c3b75ad6a3071))
* **meter-reading:** add my-view-log to see who viewed your restricted reading data ([a8fa138](https://github.com/UteamUP/cli/commit/a8fa138a7f03d4bef1d660046e9089b1e2cce7a9))
* **meter-reading:** link a photo or voice clip document when recording ([83a61e0](https://github.com/UteamUP/cli/commit/83a61e0ef5c79712ac3ba35e2750b27a613da1b3))
* **meter-reading:** scanned-nfc-value flag on record ([3232bc1](https://github.com/UteamUP/cli/commit/3232bc12aaa5f38bc415c63d26be0674f416d1d1))
* **meter-reading:** send location and web link when recording ([b25d49c](https://github.com/UteamUP/cli/commit/b25d49c6559efc3f784a4eaba4fbc4b8fdae9ed3))
* **meter-readings:** list and get tenant-wide meter readings ([c7d14ad](https://github.com/UteamUP/cli/commit/c7d14adf9863a2087b3b28dc8d6c0b8b1568b6b9))
* preserve reviewed Contact mutation intent in CLI ([5bedc66](https://github.com/UteamUP/cli/commit/5bedc6668a0b200db29898caa28a89fe08ad1a23))
* preserve reviewed ContactType mutation intents ([3f771af](https://github.com/UteamUP/cli/commit/3f771af2c28e3e9cecbb80c93cf7c1d6370d3a4b))
* preserve reviewed transfer intent in CLI commands ([49a3b59](https://github.com/UteamUP/cli/commit/49a3b596c2eafc4910dbef1ba860387171675d59))
* **registry:** add the shutdown-rule domain ([8510d77](https://github.com/UteamUP/cli/commit/8510d777e5482cb19888fe3b6534d861e448eddf))
* **stock:** add coverage-gap and consumable CLI commands ([d170add](https://github.com/UteamUP/cli/commit/d170add6a42149756287f142d1b97eaa621d88a6))
* support conditional list policies in CLI ([a50da85](https://github.com/UteamUP/cli/commit/a50da857a5b5300c179a6b1f80c7eb6a93224ec7))


### Bug Fixes

* **auth:** renew an expired login session with its refresh token ([943571c](https://github.com/UteamUP/cli/commit/943571c6ccfeef3c789d7388a06b1594f501d307))
* **client:** send the configured tenant, not only the login's ([25b2bb2](https://github.com/UteamUP/cli/commit/25b2bb236c00a815d01aaca5fcdfaf4f7b687a25))
* **registry:** fill camelCase path placeholders from dashed positional args ([0d116de](https://github.com/UteamUP/cli/commit/0d116deef23186b776dbed871603f56464946bde))
* route tenant roles and asset types through authenticated REST ([b608a1c](https://github.com/UteamUP/cli/commit/b608a1c6948ec540790be6736f48ce8a65bfbc63))


### Tests

* align compatible parts with GUID REST transport ([4884f50](https://github.com/UteamUP/cli/commit/4884f501c90724034cdcd60fa46bda54b0d5505c))
* cover RBAC CLI authentication and permission denials ([f806237](https://github.com/UteamUP/cli/commit/f80623728d049eafccec98545f9b5f58e358c4f9))
* **stock:** include the consumable read capabilities in UPMate parity ([a179254](https://github.com/UteamUP/cli/commit/a179254f5a73e04762a71c107c10da1fb04e09f1))

## [4.3.0](https://github.com/UteamUP/cli/compare/4.2.0...4.3.0) (2026-10-05)


### Features

* **codes:** list, register and remove scan codes on parts, tools, chemicals, stock and permits ([2cdb01d](https://github.com/UteamUP/cli/commit/2cdb01daaf6c6cd21f95a74597f2c2831d205d6d))
* **workpermit:** manage named approvers and share permits from the CLI ([039367c](https://github.com/UteamUP/cli/commit/039367cc9bceed5eb36a4ede8892b495ab117cbf))
* **workpermit:** manage work permit links and prerequisites ([ce43520](https://github.com/UteamUP/cli/commit/ce435207f22e1e675647ac190a1a4eb8f4904b4d))
* **workpermit:** show and change the automatic expiry setting ([1d4e92c](https://github.com/UteamUP/cli/commit/1d4e92c851ab0aeb932909c0af9e2c93da742c7c))


### Bug Fixes

* **workorder:** merge the --from-json file into the update body ([c1d3a6d](https://github.com/UteamUP/cli/commit/c1d3a6d533c15c1566d39aa33100d4f0f8bb8fe7))
* **workorder:** send --title as the workorder name on update ([1c0c932](https://github.com/UteamUP/cli/commit/1c0c932ca842e13c99dbffb1b3bdb6dcc4df1bd7))

## [4.2.0](https://github.com/UteamUP/cli/compare/4.1.0...4.2.0) (2026-10-04)


### Features

* add confirmed client device commands ([a7644a4](https://github.com/UteamUP/cli/commit/a7644a4a1c92453ab0c5e4ecb6ce504074680e6a))
* add confirmed tenant client security CLI commands ([c9e92b6](https://github.com/UteamUP/cli/commit/c9e92b6b45352a5f815d573a34afc737bda5c5f6))
* add scoped client policy history command ([fc8e547](https://github.com/UteamUP/cli/commit/fc8e54769077c3a155e896c9f8e38764ac4cc59e))
* **asset:** expose tool, chemical, and part assignment flags on asset patch ([a5b90bb](https://github.com/UteamUP/cli/commit/a5b90bb432fd923aa51d7ae34708f0410dc36b86))
* expose field checks through CLI ([fcdd07f](https://github.com/UteamUP/cli/commit/fcdd07f2bd10da2cd8181b25d9963f70278d02ca))
* expose saved Radio team eligibility ([e632c15](https://github.com/UteamUP/cli/commit/e632c15d57bd36ef5168e675db8f3daeede22aea))
* **itcost:** cloud cost commands and asset TCO ([bc98eb1](https://github.com/UteamUP/cli/commit/bc98eb18c738c1117b5acf297c1fa523606d8252))
* **itcost:** cloud cost commands and asset TCO ([bd106df](https://github.com/UteamUP/cli/commit/bd106dfdf74e39cb6e09d0d2ec03628c8824a20e))
* **location-privacy:** CLI domain mirroring the location privacy MCP tools ([1f4d203](https://github.com/UteamUP/cli/commit/1f4d203d7f1d775c3431043c492bd60772ba5b44))
* **tenant:** clear the mobile app limit with --mobile-same-as-web ([480c7e8](https://github.com/UteamUP/cli/commit/480c7e8a3be39b9ac8b5149731cdd7e77c103fc6))
* **tenant:** set web and mobile feature levels, and the mobile opt-in ([caaeb04](https://github.com/UteamUP/cli/commit/caaeb043ec2b6fd46a2c02f1727a3f2aa64c0fcb))


### Bug Fixes

* **asset:** route search and list filter to the real asset list query ([30f1954](https://github.com/UteamUP/cli/commit/30f1954f0aeb83daca4dec0a3c7e4859a90bde33))
* bind CLI sessions to HTTPS origins and bound responses ([5752ec6](https://github.com/UteamUP/cli/commit/5752ec6ebd28fde8b6d2dd608da684cdb03de15e))
* **cli:** explain MCP-only actions to email logins and drop phantom inventory verbs ([38b4650](https://github.com/UteamUP/cli/commit/38b46505675a8fc63a8a9ddd8ff4927bc1c0e808))
* open media descriptors without blocking on swapped FIFOs ([b6d2095](https://github.com/UteamUP/cli/commit/b6d20953eb66e044ba51b978b67c2aed4d9d5be9))
* preserve secure CLI export and media compatibility ([f616245](https://github.com/UteamUP/cli/commit/f6162457484dd19c91109e572f31c1eeee6f3d75))
* protect CLI inputs routes exports and release tooling ([ffa5f28](https://github.com/UteamUP/cli/commit/ffa5f2883ec4a06c1fea04e66de78f599be4deb5))
* validate media identity and bound parsing and grouping ([2cb3a5f](https://github.com/UteamUP/cli/commit/2cb3a5fdc1cc06604edd8931f79d0a721939aae6))
* validate project update identity as UUID ([605dfb1](https://github.com/UteamUP/cli/commit/605dfb1b6050a7816e3e4451a9d46bd7c50281b2))

## [4.1.0](https://github.com/UteamUP/cli/compare/4.0.0...4.1.0) (2026-09-28)


### Features

* add radio-license domain (list/assign/remove) ([5d7da75](https://github.com/UteamUP/cli/commit/5d7da75bd6f4452d0b0c58d394c10999dff107a6))

## [4.0.0](https://github.com/UteamUP/cli/compare/3.0.0...4.0.0) (2026-09-27)


### ⚠ BREAKING CHANGES

* **report:** report list and get read /api/report/worker (GUID-only items)

### Features

* add radio pilot administration and customer shutdown commands ([ff4591c](https://github.com/UteamUP/cli/commit/ff4591ce38f132668cea61daa461c8fa38a5c41a))
* **cli:** add report-schedule domain ([09fde32](https://github.com/UteamUP/cli/commit/09fde325972a448519e9a778237b1a6029f8c506))
* **cli:** add report-template domain ([c4a7660](https://github.com/UteamUP/cli/commit/c4a7660d2a7563ff43875af1ec875517b79367bf))
* expose authorized radio transmission transcripts ([a73c926](https://github.com/UteamUP/cli/commit/a73c926285aed8d109198242f14fcf021badc143))
* expose read-only connector radio status ([97099ba](https://github.com/UteamUP/cli/commit/97099baeb9e45924ed838c68d6903aaf7cc69d1f))
* expose tenant Radio service validation commands ([7984b45](https://github.com/UteamUP/cli/commit/7984b45142de4e5eec64ecac171916c23b66f386))
* expose tenant Radio SharePoint availability ([3f15482](https://github.com/UteamUP/cli/commit/3f1548283e738ee08d19ba81e3bb95cf51632db8))
* **registry:** save raw response bodies through the download feature ([c42ccca](https://github.com/UteamUP/cli/commit/c42cccaf8e10caf2725cba631a4b860881068cf3))
* **report:** align report commands with work report tools and add update ([d5e5ab6](https://github.com/UteamUP/cli/commit/d5e5ab63781500e059129448543c5d0bbc3d3b7a))
* **report:** cli pdf, export, send and finalize; share summary; completion failure ([b3a543b](https://github.com/UteamUP/cli/commit/b3a543be6a0099ec886efffa92778ea0b21b9f82))

## [3.0.0](https://github.com/UteamUP/cli/compare/2.35.0...3.0.0) (2026-09-25)


### ⚠ BREAKING CHANGES

* **report:** report create no longer accepts --primary-reporter-id or --additional-worker-ids.

### Features

* add radio administration and history commands ([7aa4689](https://github.com/UteamUP/cli/commit/7aa46897673f12ad93e79af70660ad0d6451c8da))
* expose retained radio transmission history ([2ddcb24](https://github.com/UteamUP/cli/commit/2ddcb2428ac02ec6c443f4fdba28c7893b6f933f))
* **report:** GUID people flags and completion report input ([d4dbd29](https://github.com/UteamUP/cli/commit/d4dbd29a19cc8019bd35d911bed4c26450f12d31))

## [2.35.0](https://github.com/UteamUP/cli/compare/2.34.0...2.35.0) (2026-09-24)


### Features

* **asset-failure:** read the incident evidence pack from the CLI ([591fa19](https://github.com/UteamUP/cli/commit/591fa190fa4632124b88c8c0966d1259ed1a8081))
* **asset:** patch action that sends only the passed flags ([5b06b71](https://github.com/UteamUP/cli/commit/5b06b71445d0d082db88929271a8dbf1408454b7))
* **criticality:** accept a consequence breakdown on criticality assess ([15a00ca](https://github.com/UteamUP/cli/commit/15a00cadfb8a0f9810973eff5c8d4feeed7fcbf3))
* **stock:** add stock level, sort and sheet flags to stock search ([56208d1](https://github.com/UteamUP/cli/commit/56208d179d32632b6eb4f84e17ea581537efe03e))
* **workpermit:** add biosecurity-status and biosecurity-entry commands ([6841d95](https://github.com/UteamUP/cli/commit/6841d95a8f693a28ae51f8ecaf68b33746fb1d97))


### Bug Fixes

* **weather:** point the weather commands at real routes and add weather windows ([dda0082](https://github.com/UteamUP/cli/commit/dda0082f06851fd53e12a3c201a9190ec7fffe1d))

## [2.34.0](https://github.com/UteamUP/cli/compare/2.33.0...2.34.0) (2026-09-23)


### Features

* **farm:** expose read-only farm units in CLI ([7f21b78](https://github.com/UteamUP/cli/commit/7f21b78256afc3d3a32632c5a267a4f018078d64))
* **safety:** add injured person action for saved incidents ([dd212d6](https://github.com/UteamUP/cli/commit/dd212d6418f0287ae48f4f64950d89f4510e1851))
* **safety:** add multi-person incident CLI actions ([f3897fe](https://github.com/UteamUP/cli/commit/f3897fe62ad4d2b07389811267bbb0f80665cc9e))
* **system-status:** add system-status get command ([cd112a0](https://github.com/UteamUP/cli/commit/cd112a05119702f0a1f8414083e247b5547a7b4c))

## [2.33.0](https://github.com/UteamUP/cli/compare/2.32.0...2.33.0) (2026-09-22)


### Features

* **industry-coding:** propose custom profiles from tenant documents ([ffff840](https://github.com/UteamUP/cli/commit/ffff84092f87a382e54c7524575d8fbd8b333637))
* **property-damage:** add property damage domain actions ([a2cb4fc](https://github.com/UteamUP/cli/commit/a2cb4fc4e5093c952eb652b00ff8773c9294970d))

## [2.32.0](https://github.com/UteamUP/cli/compare/2.31.1...2.32.0) (2026-09-22)


### Features

* add lifecycle workspace CLI actions ([16d2a91](https://github.com/UteamUP/cli/commit/16d2a914f6f3d7549f79781045a45e517a89c663))
* **codingsystem:** add profile-validate and profile-apply actions ([f7a4b2c](https://github.com/UteamUP/cli/commit/f7a4b2c9184557d7dcecd24af4d327c431c3ef57))


### Bug Fixes

* **partner:** route partner get, tenants and earnings to their own endpoints ([b8d3d12](https://github.com/UteamUP/cli/commit/b8d3d1255a3d7ad50d71b33b0d45faaa0cfa7451))

## [2.31.1](https://github.com/UteamUP/cli/compare/2.31.0...2.31.1) (2026-09-22)


### Bug Fixes

* **project-share:** list baselines among the default-withheld sections ([62e14ca](https://github.com/UteamUP/cli/commit/62e14caad773794208decac6f83228409133d96d))
* **user:** call the tenant user routes ([b9b48b3](https://github.com/UteamUP/cli/commit/b9b48b3478f66029d912f7b1258c8ac9fb07bb7d))

## [2.31.0](https://github.com/UteamUP/cli/compare/2.30.0...2.31.0) (2026-09-21)


### Features

* **asset-group:** expose document draft commands ([da2c756](https://github.com/UteamUP/cli/commit/da2c75629074adabd09d049302362bd6627054f9))
* **contacts,tenant:** add contact-type domain, ICE assignments, and tenant configuration actions ([eec97ba](https://github.com/UteamUP/cli/commit/eec97ba2e0732304dbce0b386b560db8126317c1))


### Bug Fixes

* **cli:** read shared from-json flags as root objects ([759c469](https://github.com/UteamUP/cli/commit/759c469fbeabd531e7750a26a7dee9c59fc63f7b))
* expose complete dossier options in CLI ([67d7532](https://github.com/UteamUP/cli/commit/67d7532f36eae744dcd3732fb666f8c9c008d049))
* **iot:** route the IoT read commands to their real backend endpoints ([d617167](https://github.com/UteamUP/cli/commit/d6171677079acfb39a0f42b50cb6ab9798dfd66a))

## [2.30.0](https://github.com/UteamUP/cli/compare/2.29.0...2.30.0) (2026-09-21)


### Features

* **cli:** safety contacts, legal reports and emergency-contact actions ([5255bbc](https://github.com/UteamUP/cli/commit/5255bbc77274f75d2bdcb7b3eed85afbbc19e7af))

## [2.29.0](https://github.com/UteamUP/cli/compare/2.28.0...2.29.0) (2026-09-17)


### Features

* **dossier:** document any subject from the CLI ([3c256aa](https://github.com/UteamUP/cli/commit/3c256aaaf7f44bdea320754e837077e44c1a4663))
* **itmanagement:** add connections-quota action for Entra directory connection limits ([f7e5502](https://github.com/UteamUP/cli/commit/f7e550285f4b6dc5af2a8334b0a736c2b9ebeb1a))
* **itmanagement:** add servicemap scope flags ([c7f5ac7](https://github.com/UteamUP/cli/commit/c7f5ac748be2d922b6a6c2c56ec8770ffd1d5abd))
* **registry:** mirror the IT resource-children and asset-proposal tools ([93f2780](https://github.com/UteamUP/cli/commit/93f27808d422b8d0b77afaffb6767a5208241529))


### Bug Fixes

* **dossier:** the subject route spends two path args, not one ([10e58ca](https://github.com/UteamUP/cli/commit/10e58ca1a4684ed0f2a0344ea43acccb900aad2f))

## [2.28.0](https://github.com/UteamUP/cli/compare/2.27.0...2.28.0) (2026-09-15)


### Features

* **codingsystem:** set-designation-format action for tenant designation formats ([49835d2](https://github.com/UteamUP/cli/commit/49835d266d38f5ee1133881eddcc2b8d3da8431b))
* **itmanagement:** activity command for the Azure activity log ([319f8d3](https://github.com/UteamUP/cli/commit/319f8d35b8f0dbf3da24a960aa7f0d93fee1d048))
* **itmanagement:** filter IT resources by asset with --asset-guid ([0f6e25d](https://github.com/UteamUP/cli/commit/0f6e25da05c2a2d8d45f2850612311a8d5beabac))

## [2.27.0](https://github.com/UteamUP/cli/compare/2.26.1...2.27.0) (2026-09-14)


### Features

* **project:** add project template commands ([5440e95](https://github.com/UteamUP/cli/commit/5440e95f652a08c02f46cd1fad9c881aa910bb12))

## [2.26.1](https://github.com/UteamUP/cli/compare/2.26.0...2.26.1) (2026-09-14)


### Bug Fixes

* **itmanagement:** route CLI actions to the real IT Management controller paths ([a6d0e14](https://github.com/UteamUP/cli/commit/a6d0e140d8ad8d29ebbac14c2ee6d156fb811a63))

## [2.26.0](https://github.com/UteamUP/cli/compare/2.25.0...2.26.0) (2026-09-14)


### Features

* **itmanagement:** CLI domain mirroring the IT Management MCP tools ([dd31b38](https://github.com/UteamUP/cli/commit/dd31b38ccb71969ba151398bca434fc6c1b07c7a))


### Tests

* **itmanagement:** assert aliases on the domain declaration ([9a3ade4](https://github.com/UteamUP/cli/commit/9a3ade4360eb7acd449633055251271311d69907))

## [2.25.0](https://github.com/UteamUP/cli/compare/2.24.0...2.25.0) (2026-09-13)


### Features

* connect project intake and requirement commands ([d031ff9](https://github.com/UteamUP/cli/commit/d031ff901f9220a0b8314206e9e5be031477a2cb))
* expose direct deliverable cost plan reads ([7267eb8](https://github.com/UteamUP/cli/commit/7267eb8f6cb7970ef0304be49eb250b020c8c89f))
* expose enterprise Business Central stock lookup ([981adf2](https://github.com/UteamUP/cli/commit/981adf20051ae541ff58162496e5d363d691820f))
* expose exact document review and retained receipts ([ccd48cc](https://github.com/UteamUP/cli/commit/ccd48cccd0b20723278fd14418061211e105a1c9))
* expose project baseline scope snapshots in CLI ([7f20f83](https://github.com/UteamUP/cli/commit/7f20f835657bd6b3b96871ee12a95bffde1ddd44))
* expose project portfolio server filters ([f17bb9f](https://github.com/UteamUP/cli/commit/f17bb9f1328127ed253598495e2aa4333efc53e3))
* expose project reservation windows in the CLI ([1719f62](https://github.com/UteamUP/cli/commit/1719f62a3455fa0a99d87d7805552aca13f2cd4f))
* expose responsible project scope in work-order commands ([e1d69ca](https://github.com/UteamUP/cli/commit/e1d69cadaaf379df8b5be12fd1c03662678414bb))
* expose retryable manual project cost creation ([074a52c](https://github.com/UteamUP/cli/commit/074a52cfa5d1ac9262d2c75518305a2ff55722e3))
* expose reviewed project cost operations in CLI ([a9dcd81](https://github.com/UteamUP/cli/commit/a9dcd815ce9a68277a4b69aff6e5be5f143dde57))
* expose reviewed project gate operations in CLI ([96a84ee](https://github.com/UteamUP/cli/commit/96a84eea211f903ad912c31d54e2ab984b20a9a6))
* expose reviewed project process adoption commands ([705968c](https://github.com/UteamUP/cli/commit/705968c57dc0ea02966904477759957acd25fdf6))
* expose reviewed project schedule operations in cli ([d9e9e5c](https://github.com/UteamUP/cli/commit/d9e9e5c0c5cc88cc8a1e69697dc7867b86e879c1))
* expose reviewed project scope changes and exact references ([04abb7e](https://github.com/UteamUP/cli/commit/04abb7ebc9e6c9a96852c5d87bdcfc8ae8aed361))
* expose reviewed work-order project scope commands ([19f28b8](https://github.com/UteamUP/cli/commit/19f28b847076e11fe33a0f66dced53dfff5a34f4))
* require reviewed project reservation requests in CLI ([c65dc69](https://github.com/UteamUP/cli/commit/c65dc69940be07ac0062290ee6b2a226667a9398))


### Bug Fixes

* preserve reviewed project request bodies through CLI transport ([32a4262](https://github.com/UteamUP/cli/commit/32a426205333f9d7ce3e807c1e4aceefd2b17015))


### Tests

* assert both GUID args on the document review receipt action ([4c64ef9](https://github.com/UteamUP/cli/commit/4c64ef95022bf6ca141735bd10a21ff63ab9441e))

## [2.24.0](https://github.com/UteamUP/cli/compare/2.23.0...2.24.0) (2026-09-10)


### Features

* **asset-state:** add the asset-state domain ([34efb50](https://github.com/UteamUP/cli/commit/34efb5046581e3b23748f3febb6b0cf8013e0e31))
* **project-stage:** mirror the gate criteria tools into the CLI registry ([2ac156d](https://github.com/UteamUP/cli/commit/2ac156d8efb962794497e43175353ea33fc0a81a))

## [2.23.0](https://github.com/UteamUP/cli/compare/2.22.0...2.23.0) (2026-09-09)


### Features

* add project timeline CLI commands ([72ed42f](https://github.com/UteamUP/cli/commit/72ed42fb33201b67b24bc46587131a4c429efd86))

## [2.22.0](https://github.com/UteamUP/cli/compare/2.21.0...2.22.0) (2026-09-09)


### Features

* **cli:** asset group, dependency, dossier and share domains ([732bdb6](https://github.com/UteamUP/cli/commit/732bdb6bc759caf2207cba6946473880be5830a2))
* expose asset maintenance conditions ([d018bf8](https://github.com/UteamUP/cli/commit/d018bf8edb8006e5e8a1ad87262ea45c9fc74379))
* filter stock search by source catalog identity ([91fead9](https://github.com/UteamUP/cli/commit/91fead9f1082f1a632957e20242dc1342ae16a18))


### Bug Fixes

* expose stock reservation retry keys ([17b9974](https://github.com/UteamUP/cli/commit/17b9974e11e53bffe79f8838c9de8651a4b5e50a))
* scope asset dependency creation to groups ([8f014a4](https://github.com/UteamUP/cli/commit/8f014a4a63097422c26d346b7d113cdd5186ae7e))
* **stock:** route tenant alerts and expose history filter ([25a6f5d](https://github.com/UteamUP/cli/commit/25a6f5d66dd09a012672c18e4e1a21552982b2a2))


### Documentation

* clarify project material plan update and deletion rules ([57a94ec](https://github.com/UteamUP/cli/commit/57a94ec2ee4a0c5dd33c9a360489c9400577af5d))

## [2.21.0](https://github.com/UteamUP/cli/compare/2.20.0...2.21.0) (2026-09-08)


### Features

* **agreements:** add list-for-entity CLI actions ([9a2cc2e](https://github.com/UteamUP/cli/commit/9a2cc2e86a27d43ad25b149bcff461a33a6e8304))
* **journal:** add tool, part, and chemical mention-search actions ([54e05b1](https://github.com/UteamUP/cli/commit/54e05b1202c113a0d16210b329e458afecbd8475))
* **teamsintegration:** add read-only Teams integration domain ([d56d369](https://github.com/UteamUP/cli/commit/d56d369b6b43fc9a12e7aeb2b15375750ffd39c1))

## [2.20.0](https://github.com/UteamUP/cli/compare/2.19.0...2.20.0) (2026-09-07)


### Features

* expose readiness, rental lifecycle, and quality evidence CLI actions ([f177c5a](https://github.com/UteamUP/cli/commit/f177c5a830354c0f6ee216625fd7bc8ae6ddbfe8))
* expose transport planning and dispatch CLI actions ([a5a4d0e](https://github.com/UteamUP/cli/commit/a5a4d0ea382f75e7dac3ce6b797fb2e36ecdb04f))

## [2.19.0](https://github.com/UteamUP/cli/compare/2.18.0...2.19.0) (2026-09-07)


### Features

* expose stock count start and reviewed receipt units ([639b992](https://github.com/UteamUP/cli/commit/639b992b71a41720e4ee8be4840aba29c0980464))
* expose workforce self service through actor-scoped CLI commands ([b74ec6b](https://github.com/UteamUP/cli/commit/b74ec6bfcf45732ffd2a0431277295df00bff2b9))

## [2.18.0](https://github.com/UteamUP/cli/compare/2.17.0...2.18.0) (2026-09-06)


### Features

* accept measured quantities and unit GUIDs in inventory and marketplace commands ([0a2c4c5](https://github.com/UteamUP/cli/commit/0a2c4c534e24a1f0ddc4e4ce2093c4720bf916cc))
* expose booking service type lookup in CLI ([aae60c5](https://github.com/UteamUP/cli/commit/aae60c5aa4af64bfa8d28dd92bbf0b8eed2fb859))
* support atomic pool definitions in resource commands ([9043045](https://github.com/UteamUP/cli/commit/90430451f63d4c07a0bdf6888eaf64020d746a42))
* support resource update retry keys in CLI ([d553d5c](https://github.com/UteamUP/cli/commit/d553d5cb010ff20b1b46123e6b817b3116e70366))

## [2.17.0](https://github.com/UteamUP/cli/compare/2.16.0...2.17.0) (2026-09-06)


### Features

* add request-scoped on-call worker search ([4d84fed](https://github.com/UteamUP/cli/commit/4d84fed761fb74ecafe3ead0cd3f78e6665df285))
* expose bookable resource source lookup in CLI ([a18b4ef](https://github.com/UteamUP/cli/commit/a18b4ef3f76649c438b626606526e7bab7d45fe6))
* expose marketplace request search and paging flags ([3d928de](https://github.com/UteamUP/cli/commit/3d928deafc04498340ed642a6d45b832f46ced21))
* expose paged handover creation choices in CLI ([4b44e51](https://github.com/UteamUP/cli/commit/4b44e519860d017528d88b28369c8541e9ee0489))
* filter CLI handovers by public worker GUID ([2cf3e38](https://github.com/UteamUP/cli/commit/2cf3e3807b5d8253c9bfd55de41939e3ba05f3f8))


### Bug Fixes

* use integer defaults for marketplace paging flags ([f5aa1f8](https://github.com/UteamUP/cli/commit/f5aa1f8e501d42d855b651727742111113e36860))

## [2.16.0](https://github.com/UteamUP/cli/compare/2.15.0...2.16.0) (2026-09-05)


### Features

* align marketplace offer contracts ([9ba06fa](https://github.com/UteamUP/cli/commit/9ba06fabbf6597bab2baacddc92698632fd86846))
* expose resource creation retry keys ([e4dd155](https://github.com/UteamUP/cli/commit/e4dd1550f47790fd3cf352f39655dce2f7c38737))


### Tests

* cover public resource source filters in CLI ([d698c9a](https://github.com/UteamUP/cli/commit/d698c9a8550018d1359306d228394c9a2c9dfd91))

## [2.15.0](https://github.com/UteamUP/cli/compare/2.14.0...2.15.0) (2026-09-05)


### Features

* expose crew search for bookable resource selection ([240044e](https://github.com/UteamUP/cli/commit/240044e564a16b6dfd89e57cc7f082cac8cf4ee1))
* expose inventory insights and marketplace flows ([a6a875b](https://github.com/UteamUP/cli/commit/a6a875bea0d91dea5aa59eec388c78df88caf0a4))
* expose pool member type filtering in resource search ([50ab2db](https://github.com/UteamUP/cli/commit/50ab2dbaa67b1301bcb33a3877889dd636ef42f2))


### Bug Fixes

* align handover CLI commands with the canonical workforce API ([df2c48b](https://github.com/UteamUP/cli/commit/df2c48bb21ec394e2dd6626c17196924cf83afde))
* require reviewed versions for pool member updates ([f83b695](https://github.com/UteamUP/cli/commit/f83b6952357f66ca8a727ebbc8e3d254fa08f96b))


### Documentation

* explain immutable resource identity in CLI updates ([5d80758](https://github.com/UteamUP/cli/commit/5d807589def446f56cb70ad8f6ff2e7ec1049327))

## [2.14.0](https://github.com/UteamUP/cli/compare/2.13.0...2.14.0) (2026-09-05)


### Features

* add audited draft handover archiving to CLI ([20ca2e7](https://github.com/UteamUP/cli/commit/20ca2e771e6446d445026943f43e21b7e08f3b4f))
* expose inventory quarantine and marketplace quote flows ([d45a009](https://github.com/UteamUP/cli/commit/d45a009097d92572bbd8bdd2bccc277639713206))
* expose paged on-call coverage history ([f0a6138](https://github.com/UteamUP/cli/commit/f0a6138fc0dec5c096a43d5796b1e483e0a43d32))
* expose paginated timesheet approval filters in the CLI ([ca966ab](https://github.com/UteamUP/cli/commit/ca966abbe6a499ae00494fd357a38fb8b8d85294))
* expose timesheet approval history in the CLI ([c0bcd5d](https://github.com/UteamUP/cli/commit/c0bcd5db79ea5ae71ddca6dc993a9f4e785192ca))
* expose versioned handover rejection in CLI ([989fec0](https://github.com/UteamUP/cli/commit/989fec050ca691eadbe7ae6bd219ec866d9ce13b))
* **registry:** add the project-share domain ([ff18dd3](https://github.com/UteamUP/cli/commit/ff18dd3bf0f78472e1a15d1455d98b7cde44a511))
* **registry:** automation approvals and a upmate-agent domain ([569faa3](https://github.com/UteamUP/cli/commit/569faa3c6ab1c0174456fe98924519edb2bbb766))
* **registry:** automation domain with workflow, run and settings actions ([a5805bb](https://github.com/UteamUP/cli/commit/a5805bbda53c14bad090e81806588ae088564ed1))
* **registry:** workorder-share domain mirroring the share endpoints ([c70df46](https://github.com/UteamUP/cli/commit/c70df46e9fee8342596099d94cc539a384d8976a))


### Bug Fixes

* **registry:** upmate-agent runs pages with the query name the route binds ([22b424e](https://github.com/UteamUP/cli/commit/22b424e5102e9360251bf2b84674a4687d398504))
* use versioned GUID contracts for handover draft updates ([8902693](https://github.com/UteamUP/cli/commit/8902693fa8d4d37622b9b34c5d446dac03cdb000))


### Tests

* **registry:** flag any int argument ending in Id on the upmate-agent domain ([e413b99](https://github.com/UteamUP/cli/commit/e413b99556026ce56292bc083f31a2e77fd73ef3))

## [2.13.0](https://github.com/UteamUP/cli/compare/2.12.0...2.13.0) (2026-09-02)


### Features

* **quality:** itp, itp-execution and scar domains (T2.13) ([151b5a5](https://github.com/UteamUP/cli/commit/151b5a5340c8e372f9179ebb35c6cb96b3221c65))

## [2.12.0](https://github.com/UteamUP/cli/compare/2.11.1...2.12.0) (2026-09-02)


### Features

* distance-tax domain and statutory meter-ledger actions ([9474fb9](https://github.com/UteamUP/cli/commit/9474fb9c8ffaf1fe3b66ec7584e12e6640377a1f))
* **registry:** add quality-policy domain for workflow-policy administration ([983d83d](https://github.com/UteamUP/cli/commit/983d83d117952aabc18e2e5e71f9be37749611e6))
* **registry:** vindecode domain mirroring the new fleet VIN decode MCP tool ([4c70795](https://github.com/UteamUP/cli/commit/4c707955a4ffc28c8bcb7eaf46cf1e084758b595))


### Bug Fixes

* never skip TLS verification for remote hosts in the health probe ([c9ee182](https://github.com/UteamUP/cli/commit/c9ee182b97691fdfa4d748605c652c9c672f4436))


### Tests

* expand placeholder vocabulary for readingGuid ([f2bcdc2](https://github.com/UteamUP/cli/commit/f2bcdc25d7941223adcca85043c0d3f7c009c4c3))

## [2.11.1](https://github.com/UteamUP/cli/compare/2.11.0...2.11.1) (2026-09-01)


### Bug Fixes

* align quality audit CLI tool names with MCP ([96873fc](https://github.com/UteamUP/cli/commit/96873fc01e2c002ab0d448f53b72e1b4d41191b4))
* **registry:** route ifta at the real fleet controller, drop the duplicate meter-reading domain, add dashboard map action ([adf96ee](https://github.com/UteamUP/cli/commit/adf96ee1bd7d4a53ced6bfeaa722561be054967c))

## [2.11.0](https://github.com/UteamUP/cli/compare/2.10.0...2.11.0) (2026-08-31)


### Features

* **quality:** add audit CLI parity ([9f6cc2b](https://github.com/UteamUP/cli/commit/9f6cc2b05209c251636b65236b0e69ff9465a1b7))
* **quality:** add governed CAPA CLI parity ([1aab086](https://github.com/UteamUP/cli/commit/1aab0863f1e5f24f13d231b0ef333009e0a1d963))

## [2.10.0](https://github.com/UteamUP/cli/compare/2.9.0...2.10.0) (2026-08-31)


### Features

* **bugs:** expose the report platform on list and create ([948ee51](https://github.com/UteamUP/cli/commit/948ee5141cfae77f25f5e0d5b959c3477933a046))
* **bugs:** filter reports by deployment ([e240445](https://github.com/UteamUP/cli/commit/e240445cf24db375ad016071a475e712c0ebb661))

## [2.9.0](https://github.com/UteamUP/cli/compare/2.8.0...2.9.0) (2026-08-31)


### Features

* add governed NCR CLI domain ([664eea6](https://github.com/UteamUP/cli/commit/664eea6a93825112da726c1beb5aed044fe19714))

## [2.8.0](https://github.com/UteamUP/cli/compare/2.7.2...2.8.0) (2026-08-30)


### Features

* **codecatalog:** add create-by-path, so a whole designation registers in one command ([eceb392](https://github.com/UteamUP/cli/commit/eceb392ebcf4c6508e888b08f4d2bacadd12c610))
* **conversation:** react action - toggle an emoji on a message ([67d0461](https://github.com/UteamUP/cli/commit/67d046184a0efce50efa8a2c5091db86dda8f0db))
* **document:** add find-by-hash to resolve stored documents by content ([30851fc](https://github.com/UteamUP/cli/commit/30851fcdfa45dfa4488759b8e94ccc4ec79ada8f))

## [2.7.2](https://github.com/UteamUP/cli/compare/2.7.1...2.7.2) (2026-08-29)


### Miscellaneous

* **security:** add gomod dependabot ecosystem ([e35ef95](https://github.com/UteamUP/cli/commit/e35ef95f7a7dff7c47b12657fb601e13a51e4bad))

## [2.7.1](https://github.com/UteamUP/cli/compare/2.7.0...2.7.1) (2026-08-29)


### Bug Fixes

* simplify CLI registry action literals ([c5ac9ee](https://github.com/UteamUP/cli/commit/c5ac9eead75a6225c6a44391742dbddfba9d692a))

## [2.7.0](https://github.com/UteamUP/cli/compare/2.6.0...2.7.0) (2026-08-28)


### Features

* add quality cleanup dead-letter commands ([3f9f8c9](https://github.com/UteamUP/cli/commit/3f9f8c9ca5a8304fe5a8ac5f4cff5d338085ed56))


### Bug Fixes

* format cleanup concurrency as strong etag ([8baa160](https://github.com/UteamUP/cli/commit/8baa1601175ac066e8921ce07ef0ff1bb4c4964b))

## [2.6.0](https://github.com/UteamUP/cli/compare/2.5.0...2.6.0) (2026-08-28)


### Features

* add quality governance CLI reads ([37d33b9](https://github.com/UteamUP/cli/commit/37d33b9d20a65ea6484cac12546103df5ed00585))


### Tests

* accept GUID quality identifiers ([8f89037](https://github.com/UteamUP/cli/commit/8f89037459b6e7ffec61c5559e4e70ce7c012e91))

## [2.5.0](https://github.com/UteamUP/cli/compare/2.4.0...2.5.0) (2026-08-27)


### Features

* **auth:** answer an MFA challenge during CLI login ([bcee4b4](https://github.com/UteamUP/cli/commit/bcee4b4915c61999aee807020c843577c2326e15))
* **digitaltwin:** add digitaltwin CLI domain ([0ea853e](https://github.com/UteamUP/cli/commit/0ea853e9b9ecf39645942378c61b1b66ec8c676c))
* expose concurrent timer options ([57e676f](https://github.com/UteamUP/cli/commit/57e676ff092e6fb45a759fc8ec63b96070862c42))
* **registry:** add the conversation domain ([c13252a](https://github.com/UteamUP/cli/commit/c13252aa99c5af5acbc2180db3c16251b0974fff))
* **registry:** construction domains — issues, rfi, submittal, dailylog, sheets ([29d5acd](https://github.com/UteamUP/cli/commit/29d5acde30929971bb3e5d44475fd66b71e07c46))


### Bug Fixes

* **cli:** honour the insecure flag instead of always skipping tls verification ([1ccfe61](https://github.com/UteamUP/cli/commit/1ccfe612d38efdc6ba0f93659ce9419beb192c3d))
* **registry:** point contract and warranty at their plural controller paths ([814cfc4](https://github.com/UteamUP/cli/commit/814cfc4f6c4260e8004e137d7026d0e62036b12b))
* upgrade x/image for VP8L memory safety ([801e788](https://github.com/UteamUP/cli/commit/801e788100779073300b3faf16c561deaaf3e7bd))


### Miscellaneous

* **bugsandfeatures:** drop the max-4000 hint from the description flag ([6b8e8fb](https://github.com/UteamUP/cli/commit/6b8e8fb3db86c18620253bee09f3579cd66959fc))


### Tests

* **auth:** cover the CLI second-factor challenge path ([bab3287](https://github.com/UteamUP/cli/commit/bab3287b1639bfa3ac11ed5bf9da49c8b462478c))

## [2.4.0](https://github.com/UteamUP/cli/compare/2.3.0...2.4.0) (2026-08-18)


### Features

* **registry:** add teammood aggregates-only CLI domain ([2c08d0e](https://github.com/UteamUP/cli/commit/2c08d0e57fdcf26b78f60534d51ceb06d483a10b))
* **registry:** asset-certification GUID routes, heat status/get, ita-export cases ([ebb719f](https://github.com/UteamUP/cli/commit/ebb719f58f6a41a5c3054116ed1323ea3a410f7e))

## [2.3.0](https://github.com/UteamUP/cli/compare/2.2.0...2.3.0) (2026-08-18)


### Features

* **registry:** add daily briefing domain ([b1fa7a0](https://github.com/UteamUP/cli/commit/b1fa7a0757df9e2c553b4777c785b355571a4877))


### CI/CD

* **cra:** attach a CycloneDX SBOM to CLI CI and releases ([791a566](https://github.com/UteamUP/cli/commit/791a566b6cc1ce616bdb90cdadde5b49abc8fc93))

## [2.2.0](https://github.com/UteamUP/cli/compare/2.1.0...2.2.0) (2026-08-17)


### Features

* **maintenance:** add CLI flags and item-nest for nested PM ([2450cca](https://github.com/UteamUP/cli/commit/2450cca8d600cc52f0b4ff891856ad6bc449f06f))
* **registry:** add heat domain for Heat NEP readings ([50332b3](https://github.com/UteamUP/cli/commit/50332b369395e3109c362a58550fdad2e0f9522e))
* **registry:** add marketplace list-from-stock action ([dc2845f](https://github.com/UteamUP/cli/commit/dc2845f80d96869dd30c565739e4cda129978e44))
* **registry:** add menu-visibility domain ([8548ec6](https://github.com/UteamUP/cli/commit/8548ec62f4e8ea073488e3738cd8af2662d74069))
* **registry:** add report-link domain for CLI and MCP ([5ce00bf](https://github.com/UteamUP/cli/commit/5ce00bfd5f0abcc06fe7abae5bfa8c0e32086de4))
* **registry:** add safety incident domain ([f3725f1](https://github.com/UteamUP/cli/commit/f3725f101288c3851f88efa6e997620499b8e8a2))
* **registry:** add stock po-calendar delivery .ics download ([c99dbbd](https://github.com/UteamUP/cli/commit/c99dbbd7fa9b4dcef8623f03396a9ea911dd600f))
* **reliability:** add CLI forecast list, get, and schedule actions ([41d30da](https://github.com/UteamUP/cli/commit/41d30dab9281686b4cb69defc210553abd786bac))

## [2.1.0](https://github.com/UteamUP/cli/compare/2.0.0...2.1.0) (2026-08-14)


### Features

* add billing commerce reads ([ab39ea0](https://github.com/UteamUP/cli/commit/ab39ea051e5ce93b36ad0b068e20fc3127890c4a))
* **registry:** add codingsystem materialize-register-code ([d247e2a](https://github.com/UteamUP/cli/commit/d247e2abc46325d9518674e9e7200c5f2d2713b8))


### Bug Fixes

* remove payment provider selection from CLI ([9932066](https://github.com/UteamUP/cli/commit/99320668ed19082947ce8995cacd8e87071a6698))
* remove unsafe subscription cancellation command ([e56c41d](https://github.com/UteamUP/cli/commit/e56c41d17f87a22a175d06a8f18d611e182b7607))
* retire custom AI fulfillment command ([a751574](https://github.com/UteamUP/cli/commit/a7515748d5a25572586d4fef20ced9ff90deee0b))
* retire immediate bank transfer refund command ([66fb2aa](https://github.com/UteamUP/cli/commit/66fb2aa40e19065aeb1d665d804091f8d9476c48))
* retire legacy billing CLI mutations ([dca787d](https://github.com/UteamUP/cli/commit/dca787dde34775c356143a66fa87d2fc4ecfeec6))


### Tests

* pin bank transfer GUID responses ([acc301c](https://github.com/UteamUP/cli/commit/acc301c4d24fb0d0823f3767b34139452da6fba6))
* retire legacy bank transfer status expectation ([dab987d](https://github.com/UteamUP/cli/commit/dab987d39a50e000db47157f8a232ef5f381c9d4))

## [2.0.0](https://github.com/UteamUP/cli/compare/1.92.1...2.0.0) (2026-08-12)


### ⚠ BREAKING CHANGES

* **billing:** bank-transfer get-invoice, mark-paid, and activate now take external GUIDs instead of integer ids, and mark-paid requires --payment-date.

### Features

* **billing:** bank-transfer domain goes GUID-first with real routes and a refund verb ([f5d15c3](https://github.com/UteamUP/cli/commit/f5d15c324f371a47e457c892585bd768c936c7f5))
* **billing:** bank-transfer status verb reads the tenant billing overview ([0247f52](https://github.com/UteamUP/cli/commit/0247f5252d7f0698554746c967480daccb58e9a5))
* **billing:** payment-providers CLI domain (list, health-check, set-active) ([2ad08c6](https://github.com/UteamUP/cli/commit/2ad08c666066194842c87d3f3081fa1fb6df492b))
* **registry:** add subscription-lifecycle activate-without-payment ([73fb9ab](https://github.com/UteamUP/cli/commit/73fb9ab325096230a699fb06fabce3e0a0f5b0f2))


### Bug Fixes

* **billing:** route admin-billing-gateway at the real globaladmin endpoints ([1cb5266](https://github.com/UteamUP/cli/commit/1cb526647ae2d461140b2d7ca4fd6c6e222fa401))
* **cli:** route eight domains at their real controllers instead of phantom URLs ([6acd7c8](https://github.com/UteamUP/cli/commit/6acd7c8ae876d888b266c006cc7511b63d4f8414))


### Documentation

* **billing:** record the sound way to verify a CLI route against a live backend ([ce54a8f](https://github.com/UteamUP/cli/commit/ce54a8f20bc1f6ef6005bc64864383b15380b091))


### Tests

* **billing:** registry coverage for seven untested billing/plan domains ([d76a85a](https://github.com/UteamUP/cli/commit/d76a85a6c9e5bbabd49046ead2ea8e811d9b393a))

## [1.92.1](https://github.com/UteamUP/cli/compare/1.92.0...1.92.1) (2026-08-07)


### Bug Fixes

* add GUID-only workorder completion ([eca68c0](https://github.com/UteamUP/cli/commit/eca68c064b58c5ad5fc0da57d1b9bdf8cfedd0f1))
* address cost overviews by workorder GUID ([920ad66](https://github.com/UteamUP/cli/commit/920ad66471a90095509cba26bd64da7fdcd42f04))
* align coding and document CLI GUID contracts ([0744091](https://github.com/UteamUP/cli/commit/074409153ba70a5fc293d0ede6b55a964baaaddc))
* expose asset reports by GUID ([2866699](https://github.com/UteamUP/cli/commit/28666995ba043c41c25c1f01a58b9373080165fc))
* expose canonical GUID workorder create ([afd8b12](https://github.com/UteamUP/cli/commit/afd8b1296c5b8da025fe89767610c7268ad4264a))
* expose contractor and vendor GUID commands ([dfb9fc1](https://github.com/UteamUP/cli/commit/dfb9fc1b7fd500ff62282d899f771f9019470059))
* expose document review GUID routes ([e5c3903](https://github.com/UteamUP/cli/commit/e5c3903ba647163939b3c2ba2acb99b14cdd81ac))
* expose IoT definition lifecycle controls ([0df23fa](https://github.com/UteamUP/cli/commit/0df23fa8d4525a1c1f5ac4f062bfcfd696c41711))
* **marketplace:** route every marketplace action instead of collapsing onto /api/marketplace ([fe84652](https://github.com/UteamUP/cli/commit/fe8465262fcce44dfb722b8e129c75788a024fff))
* register signature commands with GUID-only arguments ([1de951a](https://github.com/UteamUP/cli/commit/1de951a344ddd16ff94f4ad53af498a1bdf35a1e))
* repair CLI startup panic from string defaults on int flags ([314fa44](https://github.com/UteamUP/cli/commit/314fa44b6b5b2b3071fd3426a23874f3c1816962))
* repair journal command transports ([7b4769d](https://github.com/UteamUP/cli/commit/7b4769d39225556dbd619deb080f5788ddb043ee))
* route logbook imports by GUID ([a4b987f](https://github.com/UteamUP/cli/commit/a4b987f408f9ae35cff3caa7db2d79e40da33c06))
* route stock CLI actions by GUID ([2fae0a9](https://github.com/UteamUP/cli/commit/2fae0a935be22b6856e48959de7ec402193d3ec2))
* sync asset calibration cli registry ([cb031db](https://github.com/UteamUP/cli/commit/cb031dbede57ca82d16d88731e4a8d93837f1730))
* sync quick report CLI contract ([881784a](https://github.com/UteamUP/cli/commit/881784ac1d05ef70c49b1d3f9b93a53e0584f6ff))
* synchronize template workorder CLI contract ([6c350f3](https://github.com/UteamUP/cli/commit/6c350f3d1011bd1e436c6861826a46ee6f696a1a))
* use GUID asset type contracts in CLI ([95e20bf](https://github.com/UteamUP/cli/commit/95e20bf0e57e2f99e0b3f77e33b48fad6989e98b))
* **workorder:** route CLI actions by GUID ([18d56f3](https://github.com/UteamUP/cli/commit/18d56f383a2e8b1d5c78202dc276a1f3cfc076f6))

## [1.92.0](https://github.com/UteamUP/cli/compare/1.91.0...1.92.0) (2026-07-24)


### Features

* **marketplace:** add the seller browse filters to the CLI registry ([cd2f89c](https://github.com/UteamUP/cli/commit/cd2f89c8abfe5620b24a831f90cd11a765c7101c))
* **registry:** add workforce capacity readiness + scenario CLI domains ([fc8769e](https://github.com/UteamUP/cli/commit/fc8769e9391e630bd536ae26680d3526faf0ebc0))
* **registry:** expose SLA milestone search and overlap acknowledgement ([0a9d626](https://github.com/UteamUP/cli/commit/0a9d6266d925c8fdbb66ecf52143050ac334ded8))
* **schedule:** add policy restore and the archive listing flag ([5ab1165](https://github.com/UteamUP/cli/commit/5ab11656c25f877fb797325297f7eecb9ac4f2c0))
* **service-price-list:** expose the lifecycle and rule preview from the CLI ([2ca3df4](https://github.com/UteamUP/cli/commit/2ca3df4704c7394dcd32fda95b4ea372b3eef6be))
* **service-price-list:** expose the replacement route as a CLI action ([e99274f](https://github.com/UteamUP/cli/commit/e99274f7e95a27bd9eb004d5303fa7f02624bcf9))


### Bug Fixes

* **schedule:** send the optimization policy frequency as a string ([a5079bd](https://github.com/UteamUP/cli/commit/a5079bd3afa0bd65f6913226e44f235794cb650b))


### Documentation

* **operations-brain:** mark site-guids as not yet supported ([5de05a8](https://github.com/UteamUP/cli/commit/5de05a8a39dc794021bb29ce6bf02f5c00e6db79))

## [1.91.0](https://github.com/UteamUP/cli/compare/1.90.0...1.91.0) (2026-07-23)


### Features

* **cli:** expose run recollection and the new invoice evidence flags ([ec4c5a2](https://github.com/UteamUP/cli/commit/ec4c5a24a83206d9a1d08479f965eca1113d0bc1))
* **inventory:** expose the scope-enforced bulk delete on the CLI ([d410622](https://github.com/UteamUP/cli/commit/d41062260372576ad7d49c1da50729cc11021493))
* **upmate:** portal-request-classify-cost action for authoritative cost disclosure ([4b6c48e](https://github.com/UteamUP/cli/commit/4b6c48ee621a431b2d6e2ddfb38d75a8819b8a43))


### Bug Fixes

* avoid attachment output flag collision ([e8a2b40](https://github.com/UteamUP/cli/commit/e8a2b40426c177b454c47366468e1cddde8b51e1))
* compose REST query strings safely ([d1cdfc4](https://github.com/UteamUP/cli/commit/d1cdfc430ee7a11aa88f9e79c6216d6443572324))
* honor runtime connection flags on Windows ([d57045d](https://github.com/UteamUP/cli/commit/d57045dddd56bfb92f9a7d0b2bb7e4b9e4c56c56))
* **registry:** correct supplier-invoice match-status docs ([b5b7f90](https://github.com/UteamUP/cli/commit/b5b7f9074af8674732d3be418e1396934203a896))
* route workorder commands through GUID endpoints ([f523a03](https://github.com/UteamUP/cli/commit/f523a03f805972032ce10546756f6cdef0232260))
* send attachment upload media types ([03fd848](https://github.com/UteamUP/cli/commit/03fd848f42011c9c271aa4a3ed8dea52b37c9858))
* send workorder searches as query parameters ([de1f9b2](https://github.com/UteamUP/cli/commit/de1f9b2d5d9acd445845214e84030b838048d001))
* stream bug attachments to Windows files ([daf9c12](https://github.com/UteamUP/cli/commit/daf9c12687b5e47a01ed98574f25270ea346eb9d))


### Tests

* **billing:** cover the run recollect action and invoice evidence flags ([c5f35cc](https://github.com/UteamUP/cli/commit/c5f35cc3406f489264938428ccfc097e706680be))

## [1.90.0](https://github.com/UteamUP/cli/compare/1.89.0...1.90.0) (2026-07-20)


### Features

* **cli:** add governed IoT command workflows ([cd9b758](https://github.com/UteamUP/cli/commit/cd9b7585afe1892dfd71388ab0398b79b8eff145))
* **cli:** add UPMate field service tools ([574ab97](https://github.com/UteamUP/cli/commit/574ab975ccc80594bd6df0454b887ee423365514))

## [1.89.0](https://github.com/UteamUP/cli/compare/1.88.0...1.89.0) (2026-07-19)


### Features

* add retry-safe field service CLI actions ([559f4c3](https://github.com/UteamUP/cli/commit/559f4c3d0518952ddc9d1db2023d70fc317fc548))
* **cli:** add approved active template read ([93bbb1f](https://github.com/UteamUP/cli/commit/93bbb1f1e487933c6b7c61befc8807774b7bcad5))
* **cli:** add return case lifecycle commands ([ef10684](https://github.com/UteamUP/cli/commit/ef10684e106a2b5affd66a065ffa26230b160ac5))
* **cli:** manage bookable scheduling resources ([e0fea4c](https://github.com/UteamUP/cli/commit/e0fea4c18339b81b2210d1508e541baa37f89b91))
* **cli:** mirror approved stock reads ([f68f307](https://github.com/UteamUP/cli/commit/f68f3079b6281f2307cb7a84c79dfce8549f7373))
* **codecatalog:** update code-catalog registry domain ([e55ef82](https://github.com/UteamUP/cli/commit/e55ef826da9c7d4d476fcf3afe31f1da589b51c3))
* **fleet:** add intelligence CLI domain ([636d42e](https://github.com/UteamUP/cli/commit/636d42e998e2172d8eca8b4667a948cd8fc11b90))
* **operations:** add governed planning commands ([a5b593a](https://github.com/UteamUP/cli/commit/a5b593a80e0f50d3d2f5b0b68acdcef39036e2d7))
* **procurement:** add supplier invoice and report CLI domains ([2df96a8](https://github.com/UteamUP/cli/commit/2df96a8d82bd5ac295e98d9c0bb7784662e6c6d8))
* **registry:** add duration-kind and currency flags to promotion actions ([7935a9f](https://github.com/UteamUP/cli/commit/7935a9fc22e3fcef8271685c0d8cc4d128b55d39))
* **registry:** attendance-station domain, timesheet actions, planning + oncall parity ([9ee2b40](https://github.com/UteamUP/cli/commit/9ee2b4048b9f3cb65882c5ea41219e69627de184))
* **reliability:** add evidence CLI commands ([d83db37](https://github.com/UteamUP/cli/commit/d83db37ee2c1ed637e48cc1ec9739de951ea379f))
* **schedule:** add publication and capacity commands ([27fb314](https://github.com/UteamUP/cli/commit/27fb3143f917a72dd484bf23f660f0adc09b1c47))
* **schedule:** add supporting resource commands ([9a3697e](https://github.com/UteamUP/cli/commit/9a3697e3400a9c0cd68d129a300e20ecd6adc197))


### Bug Fixes

* **auth:** fall back to visible input when stdin is not a console ([db993aa](https://github.com/UteamUP/cli/commit/db993aad2f46df9389999f2b52ea137a8ce194c5))
* **checkpoint:** correct process liveness check on Windows ([0e57dd7](https://github.com/UteamUP/cli/commit/0e57dd7f0bd29a87cc28a0162cca6c49941c78b2))
* **cli:** route approved report analytics ([8f6e9fa](https://github.com/UteamUP/cli/commit/8f6e9fa12d2142eef04c68037c001677b9ba9375))


### Documentation

* **cli:** record the Windows build and install path ([ea68869](https://github.com/UteamUP/cli/commit/ea68869505059b8f7766068b1c0e432a1b50d293))


### Tests

* **cli:** isolate Windows filesystem contracts ([1693c58](https://github.com/UteamUP/cli/commit/1693c58e372123befc842045a2c78262cb1b00c3))

## [1.88.0](https://github.com/UteamUP/cli/compare/1.87.0...1.88.0) (2026-07-17)


### Features

* **cli:** expose procurement intelligence evidence ([54137d2](https://github.com/UteamUP/cli/commit/54137d28cc5b3d93cf9e9ea498ae88d93ac0350e))
* **cli:** read project field context ([223e986](https://github.com/UteamUP/cli/commit/223e986caf0fc6799002922fe00ecb93ee2394cb))

## [1.87.0](https://github.com/UteamUP/cli/compare/1.86.0...1.87.0) (2026-07-17)


### Features

* **cli:** manage accounting exports ([b2ea77b](https://github.com/UteamUP/cli/commit/b2ea77b70c2237571e43c3edba4ef89ab5945892))
* **stock:** add optimization run preparation command ([d77720b](https://github.com/UteamUP/cli/commit/d77720bb01384dee471b192e09a88eb905a44022))


### Miscellaneous

* **cli:** migrate lint config and clear quality debt ([e06a9a4](https://github.com/UteamUP/cli/commit/e06a9a49a48cf3e6c866ab97b8c87eeb5f852a91))

## [1.86.0](https://github.com/UteamUP/cli/compare/1.85.1...1.86.0) (2026-07-17)


### Features

* **cli:** manage location access schedules ([30beec9](https://github.com/UteamUP/cli/commit/30beec97f966e80fda438297ea26df9560c2cdde))


### Bug Fixes

* **cli:** validate schedule team GUID ([7c63ef2](https://github.com/UteamUP/cli/commit/7c63ef2c043d9cc658e77ad2afb5162ec53518bc))

## [1.85.1](https://github.com/UteamUP/cli/compare/1.85.0...1.85.1) (2026-07-17)


### Bug Fixes

* **cli:** align kaizen and suggestion GUID routes ([580322d](https://github.com/UteamUP/cli/commit/580322ddb25e0ebd562b8bb50db1a732756d4142))
* **cli:** expose RCA GUID workflows ([a36b043](https://github.com/UteamUP/cli/commit/a36b043020c4902d651912b798a6ad25e36da2ec))
* **meters:** expose GUID asset filter on compliance summary ([118ca98](https://github.com/UteamUP/cli/commit/118ca98a8b9ce769a7ae51c25c34db8a42592d68))


### Documentation

* **meters:** clarify GUID-only schedule routes ([b048467](https://github.com/UteamUP/cli/commit/b0484672dac40cb8b345975096561e418a0898a4))

## [1.85.0](https://github.com/UteamUP/cli/compare/1.84.0...1.85.0) (2026-07-17)


### Features

* **asset-rental:** expose active rental reads ([61b90db](https://github.com/UteamUP/cli/commit/61b90db61aede6f081ed35071e72dfba469e7501))
* **asset-rental:** expose revenue reads ([8070851](https://github.com/UteamUP/cli/commit/8070851c0226fde2641feed7e44742ed7dd36934))
* **fleet:** add dashboard read parity ([b02a6da](https://github.com/UteamUP/cli/commit/b02a6daed5e130281caff4613ea8745e37c19e0d))
* **fleet:** expose corrective inspection confirmation ([11e7507](https://github.com/UteamUP/cli/commit/11e75071f8daaebd54cfb8f5fcfcaf85856263ed))
* **fleet:** expose guid driver assignment commands ([efc5518](https://github.com/UteamUP/cli/commit/efc5518f5d4e9c6592060b8ac91beff14f412b8d))
* **fleet:** expose guid driver commands ([f021913](https://github.com/UteamUP/cli/commit/f021913c7fc2dcacb8fcfe08df071ef0080be970))
* **fleet:** expose guid inspection commands ([5deb267](https://github.com/UteamUP/cli/commit/5deb2678f185b362e23a98ff2b3d746033915974))
* **fleet:** expose route optimization evidence ([8e5399e](https://github.com/UteamUP/cli/commit/8e5399ecedc41ec4406acae7739bbb5256cb873a))
* **fleet:** make fuel commands guid-first ([8848123](https://github.com/UteamUP/cli/commit/88481230204add0e7f583580272d68118a1dcd6c))
* **reliability:** expose risk intelligence in cli ([e7cab13](https://github.com/UteamUP/cli/commit/e7cab13d3c070a6433d3e59ced5d51014e25c946))
* **reliability:** expose strategy proposals in cli ([80b986c](https://github.com/UteamUP/cli/commit/80b986ce232dcb3e7f143de59423955b34753558))
* **service-billing:** expose operational billing commands ([c093185](https://github.com/UteamUP/cli/commit/c0931851b5094655843fef47c1743902afd7b680))
* **vendors:** add guid-first performance commands ([8d35f70](https://github.com/UteamUP/cli/commit/8d35f70313318fc2958bbd92914d47afdd7af102))


### Bug Fixes

* **cli:** expose condition assessment GUID flags ([5bda29c](https://github.com/UteamUP/cli/commit/5bda29cfae0995c0594a31ec5bd42cf4f6992f73))
* **cli:** expose criticality GUID flags ([9e230f0](https://github.com/UteamUP/cli/commit/9e230f0baafbe75df19bc8beaf141c39547e9a3a))
* **cli:** identify vendor performance actions ([17c77f0](https://github.com/UteamUP/cli/commit/17c77f07909eebb312235ff45f71c7eab4ae836a))
* **cli:** make improvement workflows GUID-first ([c9de6e6](https://github.com/UteamUP/cli/commit/c9de6e634eec7abbb902ddba62782e8c2978d9ab))
* **failures:** make CLI actions GUID-first ([b9a9a0a](https://github.com/UteamUP/cli/commit/b9a9a0a8f2c391b9df0f3d5714e4b76c01cd4257))
* **fleet:** repair registry contract tests ([0595797](https://github.com/UteamUP/cli/commit/0595797af63ab047e36b019d259928dd84bd0787))
* **meters:** use GUID workorder reading flags ([c82ed41](https://github.com/UteamUP/cli/commit/c82ed4174bb423ca21926339813f88056c5255c5))
* **route:** expose guid operational actions ([c111d99](https://github.com/UteamUP/cli/commit/c111d99eb68d9e173d29568a5f7da7062d89862c))

## [1.84.0](https://github.com/UteamUP/cli/compare/1.83.0...1.84.0) (2026-07-17)


### Features

* **asset-rental:** expose available reads ([11de7dc](https://github.com/UteamUP/cli/commit/11de7dc3f5f8bedc3a9237f0e65eaa0558ab5d2a))

## [1.83.0](https://github.com/UteamUP/cli/compare/1.82.0...1.83.0) (2026-07-17)


### Features

* **asset-failure:** expose filtered reads by severity ([b4a870e](https://github.com/UteamUP/cli/commit/b4a870e3c0ffdb08537d990c9c739fa7ab6d91c3))

## [1.82.0](https://github.com/UteamUP/cli/compare/1.81.0...1.82.0) (2026-07-17)


### Features

* **asset-calibration:** expose due-soon reads ([c1b06e8](https://github.com/UteamUP/cli/commit/c1b06e868fd6f4195b6fd13f5b5746ecaeadecb6))
* **asset-calibration:** expose overdue reads ([b18c93a](https://github.com/UteamUP/cli/commit/b18c93aade7b7f8407214372afbe293f8b59756e))
* **asset-certification:** expose status reads ([49f723a](https://github.com/UteamUP/cli/commit/49f723a0965f1316e3a0a5b6a75ec74247458317))
* **asset-failure:** expose open failure reads ([01fd21c](https://github.com/UteamUP/cli/commit/01fd21cfba9382a9c6b3a5d42c7e74db3b785547))
* **asset-lifecycle:** expose filtered reads ([4e8cc7c](https://github.com/UteamUP/cli/commit/4e8cc7c3473b0e09c657268c2012fac4c5c2dd97))

## [1.81.0](https://github.com/UteamUP/cli/compare/1.80.1...1.81.0) (2026-07-17)


### Features

* add service SLA milestone commands ([6c48f75](https://github.com/UteamUP/cli/commit/6c48f75a0ac6038dcfc40a88d95a8393f1fae0c5))
* **fleet:** expose overdue inspection reads ([33c8642](https://github.com/UteamUP/cli/commit/33c86429d62188c0d2543f4be96b2cbad8d15221))
* **schedule:** expose personal schedule reads ([220fa69](https://github.com/UteamUP/cli/commit/220fa69714f0a72cd6c4c026de61a18a99074edf))

## [1.80.1](https://github.com/UteamUP/cli/compare/1.80.0...1.80.1) (2026-07-16)


### Bug Fixes

* require emergency insertion idempotency ([938fec6](https://github.com/UteamUP/cli/commit/938fec6dab3ef4126d7b98e4113834f02d74e8a6))

## [1.80.0](https://github.com/UteamUP/cli/compare/1.79.0...1.80.0) (2026-07-16)


### Features

* **agreements:** add service price list CLI domain ([3da7413](https://github.com/UteamUP/cli/commit/3da74138e893f05f95bc104a59cd115d8a40af98))


### Bug Fixes

* **fleet:** mirror GUID-first contact tools in CLI ([78d5080](https://github.com/UteamUP/cli/commit/78d5080666c5e31e591a0a9a3a1f4f17118b3d97))

## [1.79.0](https://github.com/UteamUP/cli/compare/1.78.0...1.79.0) (2026-07-16)


### Features

* **agreements:** add entitlement CLI domain ([187cf74](https://github.com/UteamUP/cli/commit/187cf749e3a0503bd480e72f7036495d3c7d43b1))
* **agreements:** add service agreement CLI domain ([5b9962a](https://github.com/UteamUP/cli/commit/5b9962a3dc279d29b47d7681d1f4e0f6e38b89c4))
* **ai:** expose measured outcomes in CLI ([c49e9e0](https://github.com/UteamUP/cli/commit/c49e9e08b448052d0ddc57d281c893d74a6e2f9c))
* **stock:** expose replenishment proposal command ([225f11e](https://github.com/UteamUP/cli/commit/225f11ec2c04af4afadbb31ce367713a266fb529))


### Bug Fixes

* **fleet:** mirror GUID calendar tools in CLI ([a5a173e](https://github.com/UteamUP/cli/commit/a5a173e4c3e22e450a9303b287594b14156c7958))
* keep AI provider routing server-owned ([c936d49](https://github.com/UteamUP/cli/commit/c936d495fd5ad6ce804b77e5d979abd3759ea142))
* **security:** harden CLI transport and retry jitter ([c89fa1e](https://github.com/UteamUP/cli/commit/c89fa1efbeec5bd50adb30cce4d5ec02b1121af1))


### CI/CD

* **security:** add dependency release cooldown ([568a25b](https://github.com/UteamUP/cli/commit/568a25b1a55182c5d67bb598eaf00824924e179a))

## [1.78.0](https://github.com/UteamUP/cli/compare/1.77.0...1.78.0) (2026-07-16)


### Features

* **ai:** expose data readiness in CLI ([614f1b3](https://github.com/UteamUP/cli/commit/614f1b3b53269ada0ac647472f984d8c6479067b))
* **ai:** expose governance snapshot in CLI ([16e8f35](https://github.com/UteamUP/cli/commit/16e8f359ea1ae9cb1a49df8b37480e3d0e8840f1))
* **ai:** expose Knowledge tutorial trust in CLI ([6858270](https://github.com/UteamUP/cli/commit/68582707f5f3fff3abcd5c1d1116dd79a84b3772))
* route CLI media analysis through tenant AI governance ([0fdaffc](https://github.com/UteamUP/cli/commit/0fdaffcb05e381e17b9586cc5f65a9eeb4e2c478))

## [1.77.0](https://github.com/UteamUP/cli/compare/1.76.0...1.77.0) (2026-07-16)


### Features

* **registry:** add maintenance plan templates and due-projection domain ([bd65c30](https://github.com/UteamUP/cli/commit/bd65c30fe70a84ddbad749b171dda82c1cae2bbd))

## [1.76.0](https://github.com/UteamUP/cli/compare/1.75.0...1.76.0) (2026-07-16)


### Features

* **journals:** expose CLI field note context ([fefd688](https://github.com/UteamUP/cli/commit/fefd68808444c1dd869957a27283c281c8004302))

## [1.75.0](https://github.com/UteamUP/cli/compare/1.74.0...1.75.0) (2026-07-16)


### Features

* add fleet maintenance proposal CLI command ([ca555e5](https://github.com/UteamUP/cli/commit/ca555e55b88c1cf9cd4b68d5a48ef80b0e3aaa15))
* **schedule:** add guid booking CLI actions ([eb99659](https://github.com/UteamUP/cli/commit/eb99659d47ef794f379d21562c2db253fe4be498))
* **schedule:** add optimization policy commands ([970b6d1](https://github.com/UteamUP/cli/commit/970b6d1009626e2dc37db2b8b5267a4bfbcd8938))
* **schedule:** list optimization run history ([acb7f5b](https://github.com/UteamUP/cli/commit/acb7f5b283405f486abab62e2b5d819f299fbef6))
* **schedule:** preview emergency insertions ([4885287](https://github.com/UteamUP/cli/commit/4885287201c9b045528b25f0b5edfb94f016565f))


### Bug Fixes

* route fleet maintenance proposals safely ([016c936](https://github.com/UteamUP/cli/commit/016c9362b3a10af089ac1cf61c28889460952b70))


### Documentation

* **fleet:** clarify maintenance package GUID ([ee2ad63](https://github.com/UteamUP/cli/commit/ee2ad63c003405329e260614a444f6e369e542ae))


### Tests

* **schedule:** restore shift GUID route coverage ([88114f9](https://github.com/UteamUP/cli/commit/88114f9822ecb33b6d6ccae8d67d080591286736))

## [1.74.0](https://github.com/UteamUP/cli/compare/1.73.0...1.74.0) (2026-07-15)


### Features

* **schedule:** add optimization apply and revert commands ([f75c199](https://github.com/UteamUP/cli/commit/f75c199b18aacc8eff55142a4bd765ea9ef97238))

## [1.73.0](https://github.com/UteamUP/cli/compare/1.72.0...1.73.0) (2026-07-15)


### Features

* **schedule:** add optimization run CLI domain ([1e7ac63](https://github.com/UteamUP/cli/commit/1e7ac63bafbf739da5034893b713e1fd008f70ec))

## [1.72.0](https://github.com/UteamUP/cli/compare/1.71.0...1.72.0) (2026-07-15)


### Features

* **registry:** add customer portal message and rating domains ([b3eb26d](https://github.com/UteamUP/cli/commit/b3eb26d4aaa01b0e348cbc4b8466db83cde1c26d))


### Bug Fixes

* **registry:** rename UteamupProjectGetBudget to UteamupProjectBudgetGet ([70ffbb1](https://github.com/UteamUP/cli/commit/70ffbb182d60896d2241648656f4716328ca6a1b))

## [1.71.0](https://github.com/UteamUP/cli/compare/1.70.0...1.71.0) (2026-07-15)


### Features

* add GUID portal work request commands ([44ac55a](https://github.com/UteamUP/cli/commit/44ac55a02cc4bcadfc6a6eb3ab501031b74e2d73))


### Tests

* **registry:** keep UteamupProjectGetHealth in UPMate parity list ([aca77bf](https://github.com/UteamUP/cli/commit/aca77bf3f1f0c92d234c9390a6c7bb813cc8fa1f))

## [1.70.0](https://github.com/UteamUP/cli/compare/1.69.0...1.70.0) (2026-07-15)


### Features

* **registry:** add customer-portal-user domain, drop legacy customer-portal ([414081b](https://github.com/UteamUP/cli/commit/414081b3946e48624a6c2d6f9f347f90c195f31b))


### Tests

* mirror UPMate IoT rules read ([a10e112](https://github.com/UteamUP/cli/commit/a10e1120a83e76566d16947b63983932214c50c5))
* **registry:** keep UteamupWorkorderTemplateAnalyzePreview in UPMate parity list ([78bf0ba](https://github.com/UteamUP/cli/commit/78bf0ba139ef34c1d7ab43e9b5a6c1646abebe18))

## [1.69.0](https://github.com/UteamUP/cli/compare/1.68.0...1.69.0) (2026-07-15)


### Features

* mirror enabled UPMate tools in CLI registry ([9bafbbb](https://github.com/UteamUP/cli/commit/9bafbbbcbace6398a9f2a7851b719b5de71dff6a))


### Bug Fixes

* use GUID maintenance plan routes ([da5cf47](https://github.com/UteamUP/cli/commit/da5cf478cf31b595204cc105629213c5d28b4fc4))


### Miscellaneous

* rename IoT domain label from Beta to Preview ([255ba69](https://github.com/UteamUP/cli/commit/255ba69e98e4f9ff3edc0b7f0c0ca6be3cd1a05e))


### Documentation

* update stale API guideline references ([bb6266e](https://github.com/UteamUP/cli/commit/bb6266e903413e3cdf17c38fd140818d37ecb81d))


### Tests

* expand UPMate stock CLI parity ([1cdf4f3](https://github.com/UteamUP/cli/commit/1cdf4f3fbf74dbe354504a74a9f2bec0f2c79472))
* mirror UPMate asset detail in CLI ([ad3def6](https://github.com/UteamUP/cli/commit/ad3def63644bea8b86b90bfe5ad3812d91f30455))
* mirror UPMate document and vendor reads ([07326dd](https://github.com/UteamUP/cli/commit/07326dd2d39d09cf3e6cf6630df863a9808ff118))
* mirror UPMate fleet dashboard reads ([4b9ef2d](https://github.com/UteamUP/cli/commit/4b9ef2d3c75c85c36e6bac6f8480d8f078e15aad))
* mirror UPMate project and shift details ([b7ec249](https://github.com/UteamUP/cli/commit/b7ec24978e8c7a485609be13957d6f29b678a995))

## [1.68.0](https://github.com/UteamUP/cli/compare/1.67.1...1.68.0) (2026-07-15)


### Features

* add on-call calendar cli action ([a17aba4](https://github.com/UteamUP/cli/commit/a17aba46f36e4552ec0b081c22f89b87dee2ce74))
* add on-call subscription cli actions ([3fd7f1a](https://github.com/UteamUP/cli/commit/3fd7f1abb926ffadfc155ca14139812b92aacb3b))
* add on-call summary cli action ([5f2eb11](https://github.com/UteamUP/cli/commit/5f2eb11821be23960ef6de391627bf5b83c2257f))

## [1.67.1](https://github.com/UteamUP/cli/compare/1.67.0...1.67.1) (2026-07-14)


### Code Refactoring

* retire shift-template CLI domain ([9998bf1](https://github.com/UteamUP/cli/commit/9998bf1534107748dba042859d022fc9d288ae67))

## [1.67.0](https://github.com/UteamUP/cli/compare/1.66.1...1.67.0) (2026-07-14)


### Features

* add GUID previous handover CLI route ([24eb697](https://github.com/UteamUP/cli/commit/24eb6978bbd7d221ad56dfbbc10b18cc9cf417b4))
* **handover:** add secure numeric redemption command ([0540498](https://github.com/UteamUP/cli/commit/0540498436a44dd620aca4a77a3cd78866e35d16))
* use GUID routes for shift CLI ([a96760a](https://github.com/UteamUP/cli/commit/a96760aee005770a0808e23f295f0dc4e90c25d3))
* use GUID routes for shift instance CLI ([00bc101](https://github.com/UteamUP/cli/commit/00bc101bc513d56008f9183c98d5812a08e62294))
* use GUID routes for shift request CLI ([d07949a](https://github.com/UteamUP/cli/commit/d07949a60873fde2e48f6075b38281d7d6b82061))
* use GUID routes for tenant holiday CLI ([e57579b](https://github.com/UteamUP/cli/commit/e57579b7519c48560775710044f4db1dd64dfbef))
* use GUID routes for workforce group CLI ([a2005b3](https://github.com/UteamUP/cli/commit/a2005b35ede9c9f7384ac51bb7f70386910ec92f))
* use GUID routes for workforce training CLI ([40c94e3](https://github.com/UteamUP/cli/commit/40c94e347ed9d09c349cc4738e194078c27fe5c9))


### Bug Fixes

* **cli:** use GUIDs for geofence zones ([28807dd](https://github.com/UteamUP/cli/commit/28807dd9715cb4e5bad5f258c96335e4306e6cd9))


### Miscellaneous

* format CLI sources ([05ea4b0](https://github.com/UteamUP/cli/commit/05ea4b066642e0fa67551a99d9958ea279b86cb7))

## [1.66.1](https://github.com/UteamUP/cli/compare/1.66.0...1.66.1) (2026-07-13)


### Bug Fixes

* **shift-handover:** make CLI challenge redemption explicit ([b4f28cb](https://github.com/UteamUP/cli/commit/b4f28cb3b292c601d7a628c0955e81974d80c8e4))

## [1.66.0](https://github.com/UteamUP/cli/compare/1.65.0...1.66.0) (2026-07-13)


### Features

* **shift-handover:** expose operational metrics in CLI ([e1c7e7a](https://github.com/UteamUP/cli/commit/e1c7e7a78ab032e1f40e4bbc9d487b7b2ac8d678))
* **upmate:** generalize tutorial discovery ([9454c7d](https://github.com/UteamUP/cli/commit/9454c7da25a37c88199b2fff9f7a92b3aa670a6c))

## [1.65.0](https://github.com/UteamUP/cli/compare/1.64.0...1.65.0) (2026-07-13)


### Features

* **cli:** acknowledge critical handover items ([3c58781](https://github.com/UteamUP/cli/commit/3c5878118559373fd66ffa99168dcf705184dc8e))
* **cli:** add authoritative offer sharing ([3adaf86](https://github.com/UteamUP/cli/commit/3adaf86a173cd8cc2e3e00d9f6da3d6adb46cae4))
* **cli:** add contractor application AI drafts ([0757980](https://github.com/UteamUP/cli/commit/0757980215b4009f0f8d52bf6db1cc3138eeff51))
* **cli:** add marketplace contact sharing ([5fe9956](https://github.com/UteamUP/cli/commit/5fe99569e86d8277528efacaa0321c9c0341497a))
* **cli:** add marketplace meeting commands ([bacc62c](https://github.com/UteamUP/cli/commit/bacc62c7e1d11887fb2321d5fc4a6a7b95ba851b))
* **cli:** add marketplace messages with mentions ([3d4491b](https://github.com/UteamUP/cli/commit/3d4491b2f46905c3faa9bf92ff8b57f9dc7cad41))
* **cli:** add shift handover operational link actions ([99e7066](https://github.com/UteamUP/cli/commit/99e706637d7bf774bc6b67641579f0d2c79b468f))
* describe IoT operational monitoring ([1073122](https://github.com/UteamUP/cli/commit/1073122c921aae4ed2c43b71ae28291ff76d975a))
* expose shift handover audit commands ([3787348](https://github.com/UteamUP/cli/commit/378734894bbf056436470e061b6ca4a358e23fdb))
* expose shift handover operational baton ([c86d029](https://github.com/UteamUP/cli/commit/c86d02997a7eb6d104f3f4b6bcd55a9abd0e7973))


### Bug Fixes

* **cli:** make labour rate commands GUID-first ([6acfeb8](https://github.com/UteamUP/cli/commit/6acfeb8b7e5d2ca200a0240c6bbdc1396c32d072))

## [1.64.0](https://github.com/UteamUP/cli/compare/1.63.0...1.64.0) (2026-07-12)


### Features

* **marketplace:** add CLI conversation domain ([e7803bb](https://github.com/UteamUP/cli/commit/e7803bb6e5b28b8bd879257cc23bea8611fb1c9e))
* **scheduling:** add GUID-first handover carry-over actions ([76cdf1d](https://github.com/UteamUP/cli/commit/76cdf1d4510508964224ac07caa8c5d60cec1c30))

## [1.63.0](https://github.com/UteamUP/cli/compare/1.62.0...1.63.0) (2026-07-12)


### Features

* **iot:** add CLI monitoring domain ([d0323d1](https://github.com/UteamUP/cli/commit/d0323d182760ec0414dd5fe6a5b6c3b5ef6f0ec6))
* **scheduling:** add shift-handover section actions ([6732c4f](https://github.com/UteamUP/cli/commit/6732c4fa71d831be428d55efa697517359bd8956))

## [1.62.0](https://github.com/UteamUP/cli/compare/1.61.0...1.62.0) (2026-07-12)


### Features

* **marketplace:** add labour worker replacement command ([c3f66d1](https://github.com/UteamUP/cli/commit/c3f66d1e48b6a857ca4e4c826f5837b072b37ebe))
* **marketplace:** add labour workspace commands ([1e09f9a](https://github.com/UteamUP/cli/commit/1e09f9a10cda043d7ea75e8dfc4e118f4615fcfd))
* **marketplace:** list labour agreement timesheets ([b803481](https://github.com/UteamUP/cli/commit/b80348127af3ec60dbd9e9d0d37394061e313c77))
* **scheduling:** add shift-handover submit and mutation guard flags ([d648572](https://github.com/UteamUP/cli/commit/d64857263860df479ebf6aa24b0c4605b1b9de29))

## [1.61.0](https://github.com/UteamUP/cli/compare/1.60.0...1.61.0) (2026-07-12)


### Features

* **marketplace:** add contractor analytics commands ([65a9506](https://github.com/UteamUP/cli/commit/65a9506720e53e6f78c89cb3037a5fd00c21edfc))

## [1.60.0](https://github.com/UteamUP/cli/compare/1.59.0...1.60.0) (2026-07-11)


### Features

* **marketplace:** add participant-scoped conversation AI summary domain ([633af60](https://github.com/UteamUP/cli/commit/633af60419f085df666f9ff4f5ee47a5b835d55b))

## [1.59.0](https://github.com/UteamUP/cli/compare/1.58.0...1.59.0) (2026-07-11)


### Features

* add shift handover acceptance commands ([eac5797](https://github.com/UteamUP/cli/commit/eac5797f47d2efddbc05fb80f8b797dbc64e5df3))
* add shift handover start-review and complete commands ([8beeb07](https://github.com/UteamUP/cli/commit/8beeb07c0394a15e818df108383ae7c3e19471e5))
* **marketplace:** add labour AI CLI commands ([34c7fea](https://github.com/UteamUP/cli/commit/34c7feae758ec8c79c538da91014c6fe61077b70))
* **marketplace:** add labour AI offer-comparison commands ([af7713b](https://github.com/UteamUP/cli/commit/af7713bfa85db2fdfd7073a932b7f4ac3ec78995))

## [1.58.0](https://github.com/UteamUP/cli/compare/1.57.0...1.58.0) (2026-07-11)


### Features

* **registry:** add handoverattestation domain ([ef0522a](https://github.com/UteamUP/cli/commit/ef0522a275d385e8d12a5d0622c4ca7eb7a993bf))

## [1.57.0](https://github.com/UteamUP/cli/compare/1.56.0...1.57.0) (2026-07-11)


### Features

* **registry:** add rotationtemplate domain, oncall classify-standby, and workingtime holidays ([4c502d5](https://github.com/UteamUP/cli/commit/4c502d5d31ca5de113c4a7797fcf2ac943bd5b26))

## [1.56.0](https://github.com/UteamUP/cli/compare/1.55.0...1.56.0) (2026-07-11)


### Features

* **registry:** add workingtime domain and oncall override-add action ([b969395](https://github.com/UteamUP/cli/commit/b96939572d7248aa8d0e5648f27b309a0b68a25a))

## [1.55.0](https://github.com/UteamUP/cli/compare/1.54.0...1.55.0) (2026-07-11)


### Features

* **oncall:** add schedule-list, schedule-create, and layer-add actions ([aa9bf98](https://github.com/UteamUP/cli/commit/aa9bf981f3e403264d8695eb86af0954d2e0d5bd))

## [1.54.0](https://github.com/UteamUP/cli/compare/1.53.0...1.54.0) (2026-07-11)


### Features

* **registry:** add oncall domain with 'who' action ([b237083](https://github.com/UteamUP/cli/commit/b23708382967ab830d4be3f628c37b00b00f0f87))


### Miscellaneous

* ignore MSBuild binary logs ([4d6f92a](https://github.com/UteamUP/cli/commit/4d6f92a91382f0377dcf07fdc9041aad9d1b53ec))

## [1.53.0](https://github.com/UteamUP/cli/compare/1.52.0...1.53.0) (2026-07-10)


### Features

* **registry:** add tutorial domain for published UPMate tutorials ([2cbe30c](https://github.com/UteamUP/cli/commit/2cbe30cdcfe7295446bfc8987d17dd57bcf45c99))

## [1.52.0](https://github.com/UteamUP/cli/compare/1.51.0...1.52.0) (2026-07-10)


### Features

* **registry:** add condition grade filter to stock search ([940c1b8](https://github.com/UteamUP/cli/commit/940c1b86a493355adbf143df50a5606844e96594))

## [1.51.0](https://github.com/UteamUP/cli/compare/1.50.0...1.51.0) (2026-07-10)


### Features

* **registry:** add stock-reseller-catalog CLI bindings ([ae1fc8f](https://github.com/UteamUP/cli/commit/ae1fc8f071eff1e259b1d09e111d8d7a91368552))

## [1.50.0](https://github.com/UteamUP/cli/compare/1.49.0...1.50.0) (2026-07-10)


### Features

* **registry:** add stock ai-count-session review actions ([dc19891](https://github.com/UteamUP/cli/commit/dc198912be6bd14d5104ed70c21afdd99400a15c))

## [1.49.0](https://github.com/UteamUP/cli/compare/1.48.1...1.49.0) (2026-07-10)


### Features

* **registry:** add stock seasonal intelligence (8 actions) ([fa3562c](https://github.com/UteamUP/cli/commit/fa3562ceb06460fa718ececcfb71a7a0c2ef032b))

## [1.48.1](https://github.com/UteamUP/cli/compare/1.48.0...1.48.1) (2026-07-10)


### Code Refactoring

* **registry:** rename project-governance ToolNames to PascalCase ([e441887](https://github.com/UteamUP/cli/commit/e4418872ffa7a6a64df18506b8cd5aebe831b4f2))

## [1.48.0](https://github.com/UteamUP/cli/compare/1.47.0...1.48.0) (2026-07-10)


### Features

* **registry:** add project governance + stock activity feeds and make set-owner GUID-first ([d83662d](https://github.com/UteamUP/cli/commit/d83662d5f66bacb4d764d651fe1e0245f0c201ca))

## [1.47.0](https://github.com/UteamUP/cli/compare/1.46.0...1.47.0) (2026-07-09)


### Features

* **registry:** add asset ask + shift-handover generate-summary ([e16112e](https://github.com/UteamUP/cli/commit/e16112e554db93eed8ec13b9ba2c7395753bf65d))

## [1.46.0](https://github.com/UteamUP/cli/compare/1.45.0...1.46.0) (2026-07-09)


### Features

* **registry:** make chemical domain GUID-first (get/update/delete take externalGuid) ([2449a07](https://github.com/UteamUP/cli/commit/2449a07d873fc89c60cc76c490d7748c91bd89b6))

## [1.45.0](https://github.com/UteamUP/cli/compare/1.44.0...1.45.0) (2026-07-09)


### Features

* **registry:** add currentLatitude/currentLongitude flags to workforce-ai daily-brief ([47ec17d](https://github.com/UteamUP/cli/commit/47ec17ded21355ad5db44c208b6cbefca80917cd))

## [1.44.0](https://github.com/UteamUP/cli/compare/1.43.1...1.44.0) (2026-07-09)


### Features

* **registry:** restore AI tier CLI parity with workforce-ai and work-permit-ai domains ([1ecaf87](https://github.com/UteamUP/cli/commit/1ecaf872825848a54440ed996e3207617ea01a4d))

## [1.43.1](https://github.com/UteamUP/cli/compare/1.43.0...1.43.1) (2026-07-08)


### Bug Fixes

* **deps:** pin cloud.google.com/go/ai v0.8.0 for generative-ai-go compat ([407d0bb](https://github.com/UteamUP/cli/commit/407d0bbb17ef12fa58f732c9ba3fb42ddaa55ac9))


### Build System

* **deps:** update go dependencies ([71889eb](https://github.com/UteamUP/cli/commit/71889eb4a446c1f62e95e2bd3b143f03ab473463))

## [1.43.0](https://github.com/UteamUP/cli/compare/1.42.0...1.43.0) (2026-07-08)


### Features

* **bug-and-feature:** update attachments-* CLI descriptions to reflect documents and videos ([360f1fa](https://github.com/UteamUP/cli/commit/360f1faffee17fa751f172d97e1b68885b15ec59))
* **cli:** add health command to report auth env and backend status ([871e271](https://github.com/UteamUP/cli/commit/871e27154bb870330b41d45a8de31480e4a770d7))
* **marketplace:** buyer-reputation CLI action (H13) ([450997a](https://github.com/UteamUP/cli/commit/450997ac2640f637490363af0b3a70d7eec1f732))
* **registry:** add aicreditrequest CLI domain ([c0e63cf](https://github.com/UteamUP/cli/commit/c0e63cf718d0bb0c3a63bd0bc8083f2332f1edf9))
* **registry:** make project CRUD GUID-first (get/update/delete take externalGuid) ([b0c7515](https://github.com/UteamUP/cli/commit/b0c751500f3cb9cbb453c524973c05aa92c6bcc6))


### Documentation

* **guidelines:** update reference to ApiGuidelines in GUID-first domains section ([d22a6be](https://github.com/UteamUP/cli/commit/d22a6bee9592a28ed9e6c57660ceba78f00cf5bf))

## [1.42.0](https://github.com/UteamUP/cli/compare/1.41.0...1.42.0) (2026-07-05)


### Features

* **marketplace:** add facets CLI action ([3d5a6e1](https://github.com/UteamUP/cli/commit/3d5a6e176685157e6d469e39668d5b95904e4519))

## [1.41.0](https://github.com/UteamUP/cli/compare/1.40.0...1.41.0) (2026-07-05)


### Features

* **marketplace:** add seller-scorecard CLI action ([35e1fe5](https://github.com/UteamUP/cli/commit/35e1fe5ff20c9ede9b59e32af2780cce726d953d))

## [1.40.0](https://github.com/UteamUP/cli/compare/1.39.0...1.40.0) (2026-07-05)


### Features

* **marketplace:** add saved-search CLI actions ([6b431bc](https://github.com/UteamUP/cli/commit/6b431bc68e5b23d1b86776b0b4aa55e1e4d3871a))


### Miscellaneous

* **partner:** update wholesaler comment to reference partner program ([b00995b](https://github.com/UteamUP/cli/commit/b00995b4517d8c94c2e3451bd2eb9875f97107a5))

## [1.39.0](https://github.com/UteamUP/cli/compare/1.38.0...1.39.0) (2026-07-04)


### Features

* **registry:** add duplicate actions for code catalog subtrees and stock items ([d62304d](https://github.com/UteamUP/cli/commit/d62304d36baeaba21cd31d65a92ac772afeb9b09))
* **registry:** add reseller CLI surface with actions and tests ([a25a51f](https://github.com/UteamUP/cli/commit/a25a51f1aaa14944b89e5d27dd1d2c41a48bad74))
* **registry:** update partner CLI surface and add new actions for listing and messaging ([5da676d](https://github.com/UteamUP/cli/commit/5da676d4eb6d4aed231560629d7de608708dccb1))

## [1.38.0](https://github.com/UteamUP/cli/compare/1.37.0...1.38.0) (2026-07-03)


### Features

* **projectplanning:** add work-order link commands for stages and risks ([e1232c0](https://github.com/UteamUP/cli/commit/e1232c037dbbb16282d5c5571d123b58837c5de3))

## [1.37.0](https://github.com/UteamUP/cli/compare/1.36.0...1.37.0) (2026-07-03)


### Features

* **cli:** add UPMate estimate + estimate-apply project-copilot actions ([b5f16b0](https://github.com/UteamUP/cli/commit/b5f16b0ed9f7dccaf6b900ae9803de5beded093e))
* **marketplace:** add near-me lat/long flags to browse ([4b9f6a6](https://github.com/UteamUP/cli/commit/4b9f6a6e059e7ad5130afdd75b2bf4d84d0ee64b))
* **plan:** add ai-credit-packages CLI action ([b63ac49](https://github.com/UteamUP/cli/commit/b63ac4960e156bacd0c9d27e62413a5df9894e09))

## [1.36.0](https://github.com/UteamUP/cli/compare/1.35.0...1.36.0) (2026-07-03)


### Features

* **registry:** Part 2 plan-management domains ([99f41e8](https://github.com/UteamUP/cli/commit/99f41e8a69037526dccc673e1236dab5f2e24ea8))


### Bug Fixes

* **registry:** key knowledge article CRUD by GUID ([b2b2036](https://github.com/UteamUP/cli/commit/b2b203682bc42f1b9b74121bde081c90cd83f7f5))

## [1.35.0](https://github.com/UteamUP/cli/compare/1.34.0...1.35.0) (2026-07-02)


### Features

* **cli:** add plan-audit domain for plan change-history and export ([013ee1f](https://github.com/UteamUP/cli/commit/013ee1f534e0454aa2d0febdbf1dcd67c4799f5b))

## [1.34.0](https://github.com/UteamUP/cli/compare/1.33.0...1.34.0) (2026-07-02)


### Features

* **cli:** add promotion bulk grants and tenant extend-trial action ([8f3e5cb](https://github.com/UteamUP/cli/commit/8f3e5cb22f5f7481012fe347e805ac6aea00cf90))

## [1.33.0](https://github.com/UteamUP/cli/compare/1.32.0...1.33.0) (2026-07-02)


### Features

* **cli:** add marketplace and wholesaler read domains ([8deae80](https://github.com/UteamUP/cli/commit/8deae80eda485f70d579140f876586cc4551649a))
* **cli:** add project PM domains (risk register, insights, cost budget thresholds) and AI planning suite ([4a5a80a](https://github.com/UteamUP/cli/commit/4a5a80a81823a299dbdf72fead42bd92c6362e52))

## [1.32.0](https://github.com/UteamUP/cli/compare/1.31.0...1.32.0) (2026-07-02)


### Features

* **cli:** add knowledge entity-link actions (linked/link/unlink) and fix APIPath ([660db3d](https://github.com/UteamUP/cli/commit/660db3d7e7ac0759c713f392613f39f934b8e737))
* **cli:** add project-planning domains (stage/output/budget) and project setters ([ddabc21](https://github.com/UteamUP/cli/commit/ddabc21727f53e539fe0868d05fd76e9da237dbd))

## [1.31.0](https://github.com/UteamUP/cli/compare/1.30.0...1.31.0) (2026-07-01)


### Features

* **cli:** add aicreditgrant domain (issue/mine/claim/revoke, GUID-first) ([2b62bb6](https://github.com/UteamUP/cli/commit/2b62bb637e0f2b2643c181451e0334758fe581b9))

## [1.30.0](https://github.com/UteamUP/cli/compare/1.29.0...1.30.0) (2026-06-30)


### Features

* **cli:** add knowledgespace and knowledgeai (UPMate) domains ([e4ad6fa](https://github.com/UteamUP/cli/commit/e4ad6fa543e2fa18bb468f8d7163c1b75faec02c))

## [1.29.0](https://github.com/UteamUP/cli/compare/1.28.0...1.29.0) (2026-06-30)


### Features

* **cli:** add promotion domain, project-copilot image-report, GUID-keyed plan get ([15bb3f7](https://github.com/UteamUP/cli/commit/15bb3f77d670944c650a4092bd9e8741282a39f6))

## [1.28.0](https://github.com/UteamUP/cli/compare/1.27.0...1.28.0) (2026-06-30)


### Features

* **cli:** add 'cleanup' command to detect unused code via the Usage Verifier ([0f5fb19](https://github.com/UteamUP/cli/commit/0f5fb19d569fe9a0b1f1a8a0787d4d2272c98e7e))
* **workorder-template:** add AI analyze actions and language translate domain ([fa12731](https://github.com/UteamUP/cli/commit/fa12731983e2d4b05f42c40a77ece21ba6ec5bed))


### Miscellaneous

* **gitignore:** add rules to ignore temporary files while keeping .tmpl templates ([996f4d8](https://github.com/UteamUP/cli/commit/996f4d8946c5ecabafc63f07a5db34f146bbb3c1))

## [1.27.0](https://github.com/UteamUP/cli/compare/1.26.0...1.27.0) (2026-06-25)


### Features

* **apikey:** add `ut apikey` domain to mint + manage tenant API keys from the terminal ([d2712f1](https://github.com/UteamUP/cli/commit/d2712f12554c496cb087e05207b2c9cfd1135f1a))
* **cli:** add notification-preference domain (get/set) ([37c4fe8](https://github.com/UteamUP/cli/commit/37c4fe897076abafe3f1dc7c89ccd1c956bbe421))
* **reseller:** add the application meetings CLI action ([4c75ffc](https://github.com/UteamUP/cli/commit/4c75ffc664b058776966ce4587f79827d1386886))


### Bug Fixes

* **bugs:** wire up attachments-upload to POST multipart to {bugExternalGuid}/attachments ([13d0463](https://github.com/UteamUP/cli/commit/13d0463c412cc2f70e4c61c8f2557105b1d6a954))

## [1.26.0](https://github.com/UteamUP/cli/compare/1.25.0...1.26.0) (2026-06-19)


### Features

* **reseller:** add self-serve application, checklist, referral-codes, and tenant-manager CLI actions ([2be0e8e](https://github.com/UteamUP/cli/commit/2be0e8e1c7c9dd01359e0b0910f501e4cefbe3d8))

## [1.25.0](https://github.com/UteamUP/cli/compare/1.24.0...1.25.0) (2026-06-18)


### Features

* **reseller:** CLI program-defaults command mirrors the new MCP tool ([a1c4f13](https://github.com/UteamUP/cli/commit/a1c4f13ae3f37a828466b491951d53969e04cdc4))

## [1.24.0](https://github.com/UteamUP/cli/compare/1.23.0...1.24.0) (2026-06-17)


### Features

* add reseller domain to the CLI registry ([a7f6290](https://github.com/UteamUP/cli/commit/a7f62909b6214d2fc0650286996ba0fca120b2ff))

## [1.23.0](https://github.com/UteamUP/cli/compare/1.22.0...1.23.0) (2026-06-17)


### Features

* **stock:** add count-from-photo action to inventory CLI domain ([2a9f7c2](https://github.com/UteamUP/cli/commit/2a9f7c2ed4d4db823efecfd736536884e86d20fd))

## [1.22.0](https://github.com/UteamUP/cli/compare/1.21.0...1.22.0) (2026-06-14)


### Features

* **workorder:** add --asset-guid filter to list action ([f978a4b](https://github.com/UteamUP/cli/commit/f978a4b2bd91d65a8bf65de09051416b216ee09d))

## [1.21.0](https://github.com/UteamUP/cli/compare/1.20.0...1.21.0) (2026-06-11)


### Features

* **stock:** forecast actions and a project-copilot domain (batch 5) ([4874813](https://github.com/UteamUP/cli/commit/4874813b3641cffdd1855142f06ee9fe581cfb41))
* **stock:** marketplace, warranty, rental and intelligence actions (batch 7) ([13cc37e](https://github.com/UteamUP/cli/commit/13cc37e1e9149a92623bb7d16236f41e0b8ee644))
* **stock:** quality, approvals, reports and settings actions (batch 4) ([6f4fa0a](https://github.com/UteamUP/cli/commit/6f4fa0a0b13c03cec0b8ef78d86fd7db269bf8a1))
* **stock:** scan resolve, offline ops batch and device-token actions (batch 6) ([c3825f1](https://github.com/UteamUP/cli/commit/c3825f151806ab587d52f328a5f99c2bc0192476))
* **stock:** units, reservations and ATP actions (phase 3) ([6e8530d](https://github.com/UteamUP/cli/commit/6e8530d8970807efdbe209b5090b671f54910647))

## [1.20.0](https://github.com/UteamUP/cli/compare/1.19.0...1.20.0) (2026-06-10)


### Features

* add inventory domain with full test coverage ([cef413b](https://github.com/UteamUP/cli/commit/cef413b9e8a7060f3daf590908f14411e95ef408))
* **inventory:** alerts, ack, item search, PO lifecycle, reorder-policy commands ([2c5cd8e](https://github.com/UteamUP/cli/commit/2c5cd8e56283b36d72c9ac1c0f69b3eeef2ae0a3))

## [1.19.0](https://github.com/UteamUP/cli/compare/1.18.0...1.19.0) (2026-06-10)


### Features

* **asset:** add edit-code-assignment action to edit a coded asset by GUID ([d4a28fb](https://github.com/UteamUP/cli/commit/d4a28fb25f12b1e9113caffc91a0d9557275ce0f))

## [1.18.0](https://github.com/UteamUP/cli/compare/1.17.0...1.18.0) (2026-06-09)


### Features

* **asset:** add duplicate action to deep-copy a coded asset by GUID ([c471596](https://github.com/UteamUP/cli/commit/c471596f827af8aeb498d9167fa44c67325d51a2))

## [1.17.0](https://github.com/UteamUP/cli/compare/1.16.1...1.17.0) (2026-06-07)


### Features

* **codecatalog:** add move action to reparent a code catalog entry by GUID ([acbb5cd](https://github.com/UteamUP/cli/commit/acbb5cdc4f5fc03253f097c9bb107f6203d44d75))

## [1.16.1](https://github.com/UteamUP/cli/compare/1.16.0...1.16.1) (2026-06-04)


### Bug Fixes

* **bugsandfeatures:** list WaitList status in list filter and update-status ([768da1e](https://github.com/UteamUP/cli/commit/768da1e2441771be95960377440b3b684bc3dedf))

## [1.16.0](https://github.com/UteamUP/cli/compare/1.15.0...1.16.0) (2026-06-03)


### Features

* **bugsandfeatures:** add `mine` action listing the caller's own reports ([69dc88b](https://github.com/UteamUP/cli/commit/69dc88bd4af5aa4b626aeee8817f2b559189b300))

## [1.15.0](https://github.com/UteamUP/cli/compare/1.14.1...1.15.0) (2026-06-03)


### Features

* **bugsandfeatures:** add reporter conversation read action + share-with-reporter comment flag ([51161b2](https://github.com/UteamUP/cli/commit/51161b26fa71407b192cd99baa4d8198d07071f5))

## [1.14.1](https://github.com/UteamUP/cli/compare/1.14.0...1.14.1) (2026-06-02)


### Bug Fixes

* **codingsystem:** list RDS-PP and RDS-PS in coding-system description ([99f8eb1](https://github.com/UteamUP/cli/commit/99f8eb15d15e50475f8e153ecb4116bf4ee09164))

## [1.14.0](https://github.com/UteamUP/cli/compare/1.13.0...1.14.0) (2026-06-02)


### Features

* **meter-schedule:** add open-workorders action listing all open meter-reading workorders by asset GUID ([8eef372](https://github.com/UteamUP/cli/commit/8eef37263b0ce1fde5a9373d84c3a5a8aca86e45))
* **registry:** add GUID-first responsible-owners, meter record-workorder, and document lifecycle CLI actions ([d118907](https://github.com/UteamUP/cli/commit/d11890729121c4009b68282807243b38ab42fea2))

## [1.13.0](https://github.com/UteamUP/cli/compare/1.12.0...1.13.0) (2026-06-01)


### Features

* **asset:** add get-documents-aggregated CLI action ([64d55d9](https://github.com/UteamUP/cli/commit/64d55d9def4ac6f1374b98736f0d18658754f9ca))


### CI/CD

* remove dead Homebrew tap repository_dispatch step from release workflow ([5bfbbcb](https://github.com/UteamUP/cli/commit/5bfbbcb8c946135b8c5f745c6c8730b22696da6b))

## [1.12.0](https://github.com/UteamUP/cli/compare/1.11.0...1.12.0) (2026-05-31)


### Features

* **meter-schedule:** add calendar-recurrence flags to create and update ([7e1a68c](https://github.com/UteamUP/cli/commit/7e1a68cec64333d507d2c2649005514ed4875bfa))

## [1.11.0](https://github.com/UteamUP/cli/compare/1.10.0...1.11.0) (2026-05-29)


### Features

* **meter-schedule:** add create-workorder action with template flags ([360b573](https://github.com/UteamUP/cli/commit/360b57358f74c484e37dcef3198b0dd2f9d5807e))

## [1.10.0](https://github.com/UteamUP/cli/compare/1.9.0...1.10.0) (2026-05-27)


### Features

* **codecatalog:** add --aspect flag to update-by-guid and assign-asset ([a387b5f](https://github.com/UteamUP/cli/commit/a387b5fd6f2afd72ae2932571543cfec887b75d1))

## [1.9.0](https://github.com/UteamUP/cli/compare/1.8.0...1.9.0) (2026-05-27)


### Features

* **cli:** migrate meter-schedule domain to Guid-first ([65c6e16](https://github.com/UteamUP/cli/commit/65c6e16b354504002eab140864d5d045e70b5cca))
* **codecatalog:** add designation and identification-letters actions ([3803da8](https://github.com/UteamUP/cli/commit/3803da8e950e064f4b1348310635a301b150fe64))
* **workorder-template:** add run-schedule-now verb to wot domain ([74dfb78](https://github.com/UteamUP/cli/commit/74dfb7835787830ac1168aa5a70a4a2f3f665452))

## [1.8.0](https://github.com/UteamUP/cli/compare/1.7.1...1.8.0) (2026-05-26)


### Features

* **admin-users:** add global-admin user management domain ([8b9930e](https://github.com/UteamUP/cli/commit/8b9930ef5b2329203257f7809e01313c963775ba))

## [1.7.1](https://github.com/UteamUP/cli/compare/1.7.0...1.7.1) (2026-05-23)


### Code Refactoring

* **asset-type:** migrate get/update/delete to externalGuid arg ([be59ee4](https://github.com/UteamUP/cli/commit/be59ee4b59cc18e3400edfe817147859108d9fd0))

## [1.7.0](https://github.com/UteamUP/cli/compare/1.6.0...1.7.0) (2026-05-21)


### Features

* **bugsandfeatures:** add increment-hit verb for manual occurrence recording ([ed565c2](https://github.com/UteamUP/cli/commit/ed565c29a87280711d44d7f8d1ae87bbbde1cb1d))

## [1.6.0](https://github.com/UteamUP/cli/compare/1.5.0...1.6.0) (2026-05-20)


### Features

* **asset:** add get-assigned-stock action to asset domain registry ([fa412a3](https://github.com/UteamUP/cli/commit/fa412a301c11a6277b79fee3fdd82d8f0455c7d1))

## [1.5.0](https://github.com/UteamUP/cli/compare/1.4.1...1.5.0) (2026-05-19)


### Features

* **workorder-template:** add create-workorder action ([90ecc68](https://github.com/UteamUP/cli/commit/90ecc6809a1dd63f2b1345498e41b92a14a3619d))


### Miscellaneous

* commit pending changes ([9508b79](https://github.com/UteamUP/cli/commit/9508b796dabab20c7e8cb7f4318b89defcdaa10c))

## [1.4.1](https://github.com/UteamUP/cli/compare/1.4.0...1.4.1) (2026-05-14)


### CI/CD

* **release:** pass HOMEBREW_TAP_GITHUB_TOKEN through to GoReleaser ([a13a6ac](https://github.com/UteamUP/cli/commit/a13a6ac572b2eba73a18c7df62f028213041244a))

## [1.4.0](https://github.com/UteamUP/cli/compare/1.3.2...1.4.0) (2026-05-14)


### Features

* **document:** add get-metadata and get-timeline actions to document domain ([8bc8dc7](https://github.com/UteamUP/cli/commit/8bc8dc708e435e77e5c5f87f8a2361a2e7f7e210))


### Bug Fixes

* **auth:** enforce minimum TLS version 1.2 in HTTP clients ([579ba21](https://github.com/UteamUP/cli/commit/579ba2140fa1a9f372e0b9f5d9879b1be6efa387))


### Miscellaneous

* **deps:** bump google.golang.org/api v0.278.0 -&gt; v0.279.0 ([96ece81](https://github.com/UteamUP/cli/commit/96ece8161182415f9f2c5ed4f1be1c2012eb8adf))

## [1.3.2](https://github.com/UteamUP/cli/compare/1.3.1...1.3.2) (2026-05-10)


### Bug Fixes

* **config:** improve export JSON prompt handling in config init command ([c0b6bbd](https://github.com/UteamUP/cli/commit/c0b6bbdba00eec2752a5a9ee8f157f95857d6fc2))

## [1.3.1](https://github.com/UteamUP/cli/compare/1.3.0...1.3.1) (2026-05-09)


### Bug Fixes

* **cli:** keep GUIDs at the boundary on bug create + login output ([53fc231](https://github.com/UteamUP/cli/commit/53fc231f6abf365c68283242c068a29f7613ce76))


### Miscellaneous

* **deps:** bump 3 direct go module minors ([476c378](https://github.com/UteamUP/cli/commit/476c378251a045eae7adeb07895f29db7c3f176e))


### Documentation

* **cli:** comments-list now returns top-level comments newest-first ([ea9f7ec](https://github.com/UteamUP/cli/commit/ea9f7ec611c5595379795684d2ee92f8a4ea1f64))

## [1.3.0](https://github.com/UteamUP/cli/compare/1.2.0...1.3.0) (2026-05-06)


### Features

* **attachments:** add commands for managing bug attachments (list, upload, download, delete) ([8a518fe](https://github.com/UteamUP/cli/commit/8a518fed9d3b6b68692ae7f9e28358468a75a1d8))
* **comments:** add commands for listing and adding comments on bugs ([ff7878b](https://github.com/UteamUP/cli/commit/ff7878bc00de9e2dcce6650ca3bb1cd6f6d4bda3))


### Bug Fixes

* **registry:** route sub-resource verbs through path templates and rename body fields ([73777af](https://github.com/UteamUP/cli/commit/73777aff0492720766dccf37595a939d7caabb24))


### Documentation

* update release process guidelines for automation and remove manual steps ([cefd11a](https://github.com/UteamUP/cli/commit/cefd11a3d2ac57ef5da8818d959fddc8e3e98ef4))

## [1.2.0](https://github.com/UteamUP/cli/compare/1.1.0...1.2.0) (2026-04-27)


### Features

* **bugs:** add performance auto-monitoring to validated --source flag values ([57d6b9b](https://github.com/UteamUP/cli/commit/57d6b9b18d493e461e60f4e095dfe3babc80ea25))
* **industry-coding:** CLI domain for hotspot CRUD (Task 7.2) ([3d9959d](https://github.com/UteamUP/cli/commit/3d9959d01f88a8fcb3b887efdaa71e2f888e6e49))
* **registry:** add assign-asset command for code-catalog entry assignment with audit log preservation ([198e8fb](https://github.com/UteamUP/cli/commit/198e8fb75359e3c6c5a70ea476257500129aeedb))
* **registry:** add search parameter for free-text search in bugs and features ([e2a8a4f](https://github.com/UteamUP/cli/commit/e2a8a4fd53897ac5d51c19ee15249948f69108b0))
* **registry:** add source filter for bug and feature queries ([862e9b3](https://github.com/UteamUP/cli/commit/862e9b335e87c484c888d0111b02b8966fa97164))
* **registry:** add update-notes command for admin notes management and enhance REST path handling for update sub-routes ([6f61c0c](https://github.com/UteamUP/cli/commit/6f61c0c16e9ff3fcf76bc5c6d8d3a7c566fb1700))
* **registry:** add update-type command for converting submissions between Bug and Feature with audit history ([274050f](https://github.com/UteamUP/cli/commit/274050fe47dd6a4ecf3a7c854659e37667e7c0f5))


### Code Refactoring

* **registry:** remove unused helper functions ([f75a71b](https://github.com/UteamUP/cli/commit/f75a71b0241e20ba2132846fb4ee682d6784433a))

## [1.1.0](https://github.com/UteamUP/cli/compare/1.0.0...1.1.0) (2026-04-24)


### Features

* Add all MCP domains, install to /usr/local/bin, .zshrc PATH setup ([1f4958c](https://github.com/UteamUP/cli/commit/1f4958ca81f5f930703a4b03fc5bedb72ca9fdcc))
* add asset-type-meter domain with actions for managing meter definitions ([6d832c5](https://github.com/UteamUP/cli/commit/6d832c5297627e4de76fbd6918b20b78edf7b008))
* add auth, plan validation, and tenant override to video analyzer ([52e58d4](https://github.com/UteamUP/cli/commit/52e58d499df0acc51b0d6eeaa6fbc88c737d4460))
* add domain for managing subscription plans with list and get actions ([43c7e52](https://github.com/UteamUP/cli/commit/43c7e521eeace57d0d8a820ab5d85999eb116de2))
* add dual progress bars to image and video analyzers ([6788145](https://github.com/UteamUP/cli/commit/678814576e5cee335fa0f27b7d7c4de9671c613b))
* Add JSON export config option for CLI responses ([1e59cf0](https://github.com/UteamUP/cli/commit/1e59cf04ac656600884ca4950d3d5ab9ed8faeff))
* add multi-tenant selector, plan validation, and auth status tenant info ([736f562](https://github.com/UteamUP/cli/commit/736f562c3488388b199d1b6a79b0fc2d4aaf8d74))
* add new domains for condition, criticality, geofence, improvement, meter schedule, and sales booking management ([3277fa0](https://github.com/UteamUP/cli/commit/3277fa0ac873f4a03d4acd5808b5aa160a8865c4))
* add report-analytics and asset-reports domains ([1adb97f](https://github.com/UteamUP/cli/commit/1adb97f6cbf637d6c0a07beb7345e54edd859dd7))
* Add REST API support for email/password login auth ([1203c37](https://github.com/UteamUP/cli/commit/1203c3768ae94dcd3f7063e134ff2a4edac765df))
* add tenant show and tenant select commands ([876ef8f](https://github.com/UteamUP/cli/commit/876ef8f0831e4006d18d3c5f94e7b60ff6c9d82f))
* add video analyzer command for CMMS inventory extraction from MP4/MOV videos ([26b6eed](https://github.com/UteamUP/cli/commit/26b6eedf523a0ad3a7fed885c538eb4047f0dea0))
* **ai:** Add BYOK AI provider CLI domain registry ([d15e90c](https://github.com/UteamUP/cli/commit/d15e90cacea79730aec5177d151a5c52c63c0351))
* **asset:** add `ut asset get-by-guid <guid>` subcommand ([6a8426d](https://github.com/UteamUP/cli/commit/6a8426d40b2b13c1fd00cca2b4e7fedec00e4035))
* **asset:** Multi-type flags and get-specs subcommand for ut asset ([544cc79](https://github.com/UteamUP/cli/commit/544cc79fb422d86a897f36969325eb790d1a4967))
* **bank-transfer:** add CLI domain registry for bank transfer billing ([f669649](https://github.com/UteamUP/cli/commit/f66964928e44b67aaf52c5e4c8d325630a0fdcce))
* **bugs-and-features:** add delete action for global-admin to permanently remove submissions ([2333f73](https://github.com/UteamUP/cli/commit/2333f73a00d82350e50fbbf85a50f64256627b34))
* **bugsandfeatures:** add bugsandfeatures CLI domain ([fd4727a](https://github.com/UteamUP/cli/commit/fd4727ad29165fe62b7d53bc03e412c7d08b98cf))
* **cli:** add codecatalog update-by-guid / deactivate-by-guid / remove-asset-assignment ([b3d18ed](https://github.com/UteamUP/cli/commit/b3d18ed19bd041d5cda2bfecd61c4474bbee608d))
* **cli:** add config apikey and config model shortcut commands ([6fc6cb2](https://github.com/UteamUP/cli/commit/6fc6cb27c78a12481a9e589a79a8ce595cce85dc))
* **cli:** add document-import, logbook-import, document-review, ai-usage domains ([b5aa10d](https://github.com/UteamUP/cli/commit/b5aa10d129d616ba343b02dfd58f6a48498b2218))
* **cli:** add image analyze command with Gemini config integration ([3337106](https://github.com/UteamUP/cli/commit/33371066014fe9a881b1b1d06fbe3ec64cf915d1))
* **cli:** add user-ui-state domain registry ([74119d2](https://github.com/UteamUP/cli/commit/74119d23cd8afa430db69e49c71e6c11d699a8c6))
* **dedicated-instance:** Add dedicated instance integration with domain registry and client URL resolution ([b6fb5ef](https://github.com/UteamUP/cli/commit/b6fb5ef03c8b6c73ba46e596de87b6e182b78910))
* **document:** Add version and archive actions to document domain ([a6f7237](https://github.com/UteamUP/cli/commit/a6f7237b60c4ef7a82d71f1e0e6306b9c5fff07f))
* Initial UteamUP CLI project — Go CLI mirroring MCP server ([8f280cb](https://github.com/UteamUP/cli/commit/8f280cbdf560ad3fa37be6d6ce9533cd8da4fb53))
* **journal-code-linking:** Add journal and codecatalog CLI domains ([79e607b](https://github.com/UteamUP/cli/commit/79e607bf81cb8c3ed38e8d4c8531dfa88b46fa33))
* **journal:** add import, create-from-image, and mention search domains ([4e39d05](https://github.com/UteamUP/cli/commit/4e39d057d4bae556469053288946ff3f7a1e955f))
* **meter-reading:** add CLI domain for GUID-based meter-reading commands ([c0ac999](https://github.com/UteamUP/cli/commit/c0ac999453794bbfdc87f9cecc08a29260624a60))
* native Go image analyzer — remove Python dependency entirely ([0d539bd](https://github.com/UteamUP/cli/commit/0d539bdcfc2c80c98120f7f6e3b4100e82029d2a))
* **output:** enhance `bugs get` command to display full status history in a dedicated block ([981c52f](https://github.com/UteamUP/cli/commit/981c52fb0f6e7b925e6ecddb8508066ab2d8b6af))
* **project:** add my-projects subcommand ([ed79e47](https://github.com/UteamUP/cli/commit/ed79e47d176c019470f8709d6edb33b0080d9a02))
* **registry:** add support for update-status action and GUID-based identifier handling ([fb83a56](https://github.com/UteamUP/cli/commit/fb83a560b2517d9a321a4c95b99376523250bd6f))
* **registry:** implement admin-billing-gateway commands for tenant billing management ([1a60625](https://github.com/UteamUP/cli/commit/1a606252f5f3f4c270a2713df478b7c7e87ad207))
* **tenant:** add invite-defaults get/set commands ([2d1d0e8](https://github.com/UteamUP/cli/commit/2d1d0e829ab76542e96b5b1ace5971f7fbf2032c))
* **ux-simplification:** Add quick-report CLI domain ([69a5407](https://github.com/UteamUP/cli/commit/69a5407f35fb5b380f10a6d2baf4d1ab2f99bfc3))
* v0.3.0 — add CLIGuidelines.md and update changelog ([0decf59](https://github.com/UteamUP/cli/commit/0decf591f35e54bbf94545be7d3448c34d78502f))
* vendor/location enrichment with GPS geocoding and online lookup ([0714680](https://github.com/UteamUP/cli/commit/0714680b5668e03e0e16af871d0c4d1c128981e3))
* **workorder:** add `ut workorder quick-close` action with required and optional flags ([3ca51ab](https://github.com/UteamUP/cli/commit/3ca51abdeb85d9477623b3e40ee616a922a09a67))
* **workorder:** add quick-close action with required and optional flags ([490633e](https://github.com/UteamUP/cli/commit/490633ee815d92c6b893547a0af716cafe301e35))


### Bug Fixes

* Add tenant headers (X-Tenant-ID, X-Tenant-Guid) to all API requests ([3256adc](https://github.com/UteamUP/cli/commit/3256adc0799cd4f145571931eb8f119132f48b95))
* **ci:** correct release-please-action SHA to v4.4.0 ([520ff24](https://github.com/UteamUP/cli/commit/520ff24a684607706e746f803b2a1c83c1fed0d0))
* **cli:** honor UTEAMUP_API_BASE_URL when no config file exists ([86a9f3e](https://github.com/UteamUP/cli/commit/86a9f3ec47b6486bfd84342ad97c6a82d9830f14))
* **cli:** print image analyzer status banner to stdout for clean display ([d7b332b](https://github.com/UteamUP/cli/commit/d7b332b502a9e46a9b4d8ab3399e89b0d1b68fe1))
* **cli:** show errors instead of silent exit, expand analyzer search paths ([67ef32d](https://github.com/UteamUP/cli/commit/67ef32dd74f0feb2a669adf1b1b59aa4eae577e2))
* correct Gemini MIME type — ImageData() prepends 'image/' automatically ([fd24466](https://github.com/UteamUP/cli/commit/fd244664845d4e9764917c18c2e19b4d35a2d6a3))
* move checkpoint to ~/.uteamup/, add superpowers to .gitignore ([c52f4b9](https://github.com/UteamUP/cli/commit/c52f4b90511062a7291d2c04278f4065eca880dc))
* resolve panic on float flag with int default in domain registry ([10405e1](https://github.com/UteamUP/cli/commit/10405e1bbb80933c1ba7dc1221bc7ea1d2bac92d))


### Miscellaneous

* add firebase-debug.log to gitignore ([71d78fd](https://github.com/UteamUP/cli/commit/71d78fd9a2f0ad3eb02ea8ed5d5462e3efe969c1))
* Add MIT LICENSE file ([1f52848](https://github.com/UteamUP/cli/commit/1f5284866163c26098fc178a87add4becdcc0615))
* update go.mod/go.sum, ignore Images/ directory ([5f92665](https://github.com/UteamUP/cli/commit/5f9266547f33d68ea002de9286be98a490386453))
* Update GoReleaser GitHub owner to UteamUP ([cc9f490](https://github.com/UteamUP/cli/commit/cc9f4907ddd24dd8c1cebcb45f831a36aabea14d))


### Documentation

* add detailed flag documentation with before/after examples ([6bda188](https://github.com/UteamUP/cli/commit/6bda1886de865efff662e50645e370ff50cbb6d6))
* Add version management section (upgrade, downgrade, pin) ([204fb08](https://github.com/UteamUP/cli/commit/204fb083912cd6aac40de627f954920b4bfbc8dd))
* comprehensive release process documentation in CLIGuidelines.md ([f23c0f7](https://github.com/UteamUP/cli/commit/f23c0f78aa498973585bf21f4ef8aaad42ef00f4))
* **guidelines:** document REST-routing and CSRF/auth rules for domain commands ([8902781](https://github.com/UteamUP/cli/commit/8902781304c3e19c78d0302b0160c4eaf207860d))
* update changelog for v0.10.0 ([2d2d251](https://github.com/UteamUP/cli/commit/2d2d251e47cdeb7fd30d0cfa9e8786d35cebb61f))
* update changelog version to v0.6.0 ([808438a](https://github.com/UteamUP/cli/commit/808438a162140c89637df65b5d95a743c707c557))
* update changelog with image analyzer CLI features ([0a33c31](https://github.com/UteamUP/cli/commit/0a33c3160d888a75e015dadacdf882e35c930795))
* update README with image analysis, Gemini config, and v0.3.0 references ([bc2adc6](https://github.com/UteamUP/cli/commit/bc2adc6a7428d1b3c4e7761db437f17543b8e264))
* update README with video analysis, tenant management, vendor/location enrichment ([bb19e8f](https://github.com/UteamUP/cli/commit/bb19e8f724e66eab045c5e670436276061a3aad6))
* **workorder:** document canonical priority tiers on CLI flags ([8479de5](https://github.com/UteamUP/cli/commit/8479de535c8bb861e5ff092ba1e429c2de754a8e))


### Tests

* **project:** add domains_project_test.go and verify CLI pipeline ([2b1695c](https://github.com/UteamUP/cli/commit/2b1695c584bd1812097569779674a672cdb03cfa))


### CI/CD

* add CI ([db51ec9](https://github.com/UteamUP/cli/commit/db51ec95244359ab714641f1fc8e075195acfc75))
* add CODEOWNERS ([76d395d](https://github.com/UteamUP/cli/commit/76d395d73f5e268dad50befedf73cb7b51eb7ac7))
* add Dependabot ([0c8dbaa](https://github.com/UteamUP/cli/commit/0c8dbaaa5b20e9f932e4fe6a5a8d4a1b59b5f88c))
* add release ([90772f2](https://github.com/UteamUP/cli/commit/90772f277673fdbff4b6994b60bb43f5c9370de8))
* add Release Please automated versioning ([06f7362](https://github.com/UteamUP/cli/commit/06f736281a7103163b6ecd8c6be04d88eefe30ac))

## [Unreleased]

- fix(asset): read assets by public GUID and expose document/vendor sets on partial updates.
- fix(stock): route tenant-alerts to /api/stock/alerts and support an explicit optional --acknowledged filter for active alerts or history.

### Added
- **`uteamup model3d-catalogue` domain.** New `domains_model3d_catalogue.go` with `search`, `get`, `copy`, `share`, `withdraw` and `mine` over `/api/model3d/catalogue` (GUID-only, no tenant/user flags, `share` needs `--rights-confirmed`); Global Admin review stays out of the CLI. Contract tests in `domains_model3d_catalogue_test.go`.
- **`uteamup workorder list --asset-guid <guid>` filter.** Added an optional `asset-guid` string flag to the `workorder list` action in `domains_workorder.go` (kebab → camelCase `assetGuid`) so the list can be scoped to a single asset's work orders — the watch NFC → asset → its workorders flow. New contract test `TestWorkorderListHasAssetGuidFlag` in `domains_workorder_test.go` asserts the flag is present, typed `string`, and optional.
- **Performance Auto-Monitoring (CLI).** Added `performance-auto` to the validated `--source` flag values for the `uteamup bugs list` command in `domains_bugs.go`. Added corresponding test coverage.

### Changed
- **`uteamup bugs get <externalGuid>` default human output now surfaces the full `statusHistory[]` as a `History:` block.** `-o json` and `-o yaml` were already pass-through and already carried the array; the gap was the default table renderer, which flattened the nested array into a 60-char-truncated JSON blob. `internal/output/table.go::printObjectTable` now skips the `statusHistory` key from the key/value section and, after the main object, prints a chronological `History:` block — one line per entry with ISO-8601 timestamp, `from -> to` transition, author (`changedByUserEmail` falling back to `changedByUserId` so the `system:auto-ingest` sentinel remains visible), and the note truncated to fit the terminal width (`$COLUMNS` with a 160-col fallback). `bugs list` output is intentionally unchanged — per-row history would turn a one-screen list into screens of noise. Six new tests in `internal/output/table_test.go` cover: multi-entry chronological ordering, `system:auto-ingest` author visibility, long `[auto-reopen]` note truncation with `...`, empty history renders `History: (none)` rather than crashing, list output does NOT expand history per row, `fromStatus -> toStatus` arrow marker. `go vet ./... && go test ./... -race && make build` all clean.

## [0.10.0] — 2026-04-22

### Fixed
- **`cmd/root.go` + `cmd/login.go` — honor `UTEAMUP_API_BASE_URL` when no `~/.uteamup/config.json` exists.** Both entry points previously applied the env var override only *inside* `config.Load()` (which returns an error when there is no config file), then silently fell back to the hardcoded production URL `https://api.uteamup.com`. The uteamup-debug Claude skill, CI, and anyone else following the README's "set `UTEAMUP_API_BASE_URL`" instructions were unknowingly hitting prod. `runLogin` and `registerDomainCommands` now consult the env var before the hardcoded fallback. An active profile's `BaseURL` still wins when a config file is present, so existing workflows are unchanged.
- **`internal/client/client.go::CallREST` — unconditionally set `X-Requested-With: XMLHttpRequest`.** Mutating endpoints (POST/PUT/PATCH/DELETE) on routes like `/api/bugsandfeatures` reject requests without the marker with HTTP 400 `"Missing required X-Requested-With header."`. The frontend `apiCall()` has always sent it; the CLI did not, which made `uteamup bugs update-status … Fixed` fail on its PATCH step.
- **`internal/registry/registry.go::buildRESTPath` — route `update-status` and GUID-keyed actions correctly.** The `HTTPMethod` map gained `"update-status": "PATCH"`, and `buildRESTPath` now accepts `args["externalGuid"]` as the positional identifier in addition to `args["id"]`, so GUID-first domains get `PATCH /api/<domain>/{guid}/status` and `GET /api/<domain>/{guid}` instead of the list endpoint as a fallback. Unblocks `uteamup bugs update-status <externalGuid> Fixed --resolution-reference <sha>`.

### Docs
- **`CLIGuidelines.md`** — added three subsections under "Architecture Quick Reference" documenting the above changes: (1) REST routing table (action → HTTP method → URL pattern), (2) CSRF header requirement on mutating calls, and (3) the `LocalOrAzureAdPolicy` pattern that new CLI-facing backend controllers should prefer over the legacy stacked `[Authorize(Policy="AzureAdPolicy"), Authorize(Policy="LocalPolicy")]` (a third scheme like Google listed in a policy triggers a Google JWT Bearer challenge that short-circuits to 401 even when Local validates).

### Added
- **`tenant` domain.** New `internal/registry/domains_tenant.go` registers two actions mirroring the new backend MCP tools: `invite-defaults-get <tenantGuid>` and `invite-defaults-set <tenantGuid>` with flags `--auto-license`, `--license-type 0|1` (0=Regular, 1=Helpdesk), `--auto-role`, `--role-id <guid>`. These let operators configure a tenant so every new invite automatically assigns a license + role. `go vet` clean, registry tests pass under `-race`, `make build` produces `bin/uteamup` and `bin/ut`.

- **`ut workorder quick-close`** — new action on the existing `workorder` domain that mirrors the backend `UteamupWorkorderQuickClose` MCP tool (atomic create + close from a pre-approved template). Required flags: `--template <guid>`, `--asset <guid>`, `--note <text>`. Optional flags: `--idempotency-key <guid>` (CLI generates one per invocation when omitted), `--industry-code <guid>` (informational), `--performed-at <ISO-8601>` (clamped to ±0/−30 days server-side). Falls under the stricter automation rate-limit tier (5/min, 50/day). Test file `internal/registry/domains_workorder_test.go` verifies the action is registered with `ToolName: UteamupWorkorderQuickClose`, that the three required flags are marked `Required: true`, that the three optional flags stay optional, and that the action takes zero positional args (all identifiers are GUIDs that would be painful to position-order). 3/3 passing under `go test -race`.
- **`bugsandfeatures` domain.** New `internal/registry/domains_bugsandfeatures.go` registers four actions that mirror the new MCP tools: `list` (global-admin; filters by type/status/severity/tenant/submitter, pagination, default hides Rejected/Confirmed), `get <externalGuid>` (global-admin), `create` (any authenticated user; requires `--title`, `--description`, `--idempotency-key`), and `update-status <externalGuid> <toStatus>` (global-admin; `--note` required on reject/reopen, `--resolution-reference` required on Fixed — enforced server-side). Aliases: `bugs`, `features`, `baf`.

### Changed
- `ut workorder list` / `create` / `update` priority flag descriptions now enumerate the canonical tiers `1=Low, 2=Medium, 3=High, 4=Urgent, 5=Critical` to match the backend `WorkorderPriority` enum and the new Critical dropdown option in the frontend. Registry metadata only — no behavioral change; `go vet` clean.

### Added
- `ut asset get-by-guid <guid>` (also `uteamup asset get-by-guid ...`) — new subcommand mirroring the backend `uteamup_asset_get_by_guid` MCP tool / `GET /api/asset/by-guid/{guid}`. Fetches an asset using its stable `ExternalGuid` (survives migrations and reseeds) rather than the integer id, making CLI invocations safe to copy between environments. Registered in `internal/registry/domains_asset.go` with ToolName `UteamupAssetGetByGuid`, and `domains_asset` test expects the new `get-by-guid` action (alongside `list`, `get`, `create`, `update`, `delete`, `search`).
- Four new domain registries mirroring the new image/document import MCP tools: `domains_document_import.go` (`document-import get`), `domains_logbook_import.go` (`logbook-import get`), `domains_document_review.go` (`document-review queue`, `document-review acknowledge`), `domains_ai_usage.go` (`ai-usage summary`). Read-only + acknowledge surface only; multipart upload and batch commit stay HTTP-only by design.
- `ut project my-projects` (also `uteamup project my-projects`) — new subcommand mirroring the backend `GET /api/project/my-projects` endpoint. Lists projects that contain workorders assigned to the current user (primary or secondary). Registered in `internal/registry/domains_project.go` with ToolName `UteamupProjectMyProjects`; the backend MediatR handler was added in the same PR (MCP `UteamupProjectMyProjects` tool).
- `internal/registry/domains_project_test.go` — unit tests covering the project domain registration, `projects` alias, `search` / `my-projects` action/ToolName mapping, and a regression guard asserting `my-projects` takes zero args and zero flags (user identity must come from the API key). Follows the existing `domains_journal_test.go` pattern.

### Tests
- Verified `go fmt`, `go vet`, `go test ./... -race`, and `make build` all pass. Note: `make lint` (golangci-lint) continues to fail on pre-existing issues in `internal/imageanalyzer/analyzer/json_fix.go` and `internal/videoanalyzer/gps/mp4meta.go` (commits `0d539bd` / `26b6eed`, March 2026) — unrelated to this change.

## [0.7.1] — 2026-03-28

### Fixed
- Fixed panic when running geofence commands: `interface conversion: interface {} is int, not float64`
- Made float flag default handling in domain registry defensive against int/float64 type mismatch

## [0.7.0] — 2026-03-27

### Added
- `report-analytics` domain (alias: `report-stats`) — view aggregated report analytics with cost trends, top assets by maintenance cost, and completion metrics
- `asset-reports` domain — view paginated reports for a specific asset with summary statistics
- Enriched `report` domain description with cost breakdown, checklists, meter readings, labour, and tool usage details

## [0.6.3] — 2026-03-23

### Added
- Dual progress bars for image and video analysis: per-item steps (load/upload/analyze/save) + overall 0%-100% progress
- File size display in video analysis per-video headers
- Per-item entity count summary after each image/video is analyzed

## [0.6.2] — 2026-03-23

### Added
- `ut tenant show` command (aliases: `list`, `ls`) — lists all tenants with name, GUID, plan, and status
- `ut tenant select` command — interactive tenant picker that saves selection to config and updates active token
- Tenant selection updates both config profile (`tenantGuid`) and cached token so `ut auth status` reflects the change immediately

## [0.6.1] — 2026-03-23

### Added
- Video analyzer requires UteamUP authentication (login) and active tenant subscription plan
- Interactive multi-tenant selector when user has access to multiple tenants and no `tenantGuid` is configured
- `tenantGuid` field in CLI profile config (`~/.uteamup/config.json`) for tenant override
- `UTEAMUP_TENANT_GUID` environment variable override
- Tenant mismatch detection: re-authentication required when config tenant differs from logged-in tenant
- Plan name and tenant name displayed in video analyzer banner

## [0.6.0] — 2026-03-23

### Added
- `uteamup video analyze <path>` command for AI-powered CMMS video analysis
- Video file validation via magic byte MIME detection (MP4, MOV supported; GIF routed to image analyzer)
- Gemini File API integration with async upload, processing poll with terminal spinner, and automatic cleanup
- Video-specific CMMS entity extraction prompt with timestamp detection (MM:SS format)
- GPS coordinate extraction from MP4/MOV container metadata (©xyz and ISO 6709 atoms)
- Vendor enrichment via follow-up Gemini lookup (website, full name, business category)
- Temporal deduplication to merge same-entity detections across video frames
- Cross-video deduplication using existing grouping algorithm
- Consistent CSV output (assets, tools, parts, chemicals, vendors, locations) matching image analyzer format
- Dry-run mode for video cost estimation
- Video Analysis section in CLIGuidelines.md

## [0.3.0] — 2026-03-22

### Added
- `uteamup image analyze <path>` command for AI-powered CMMS image analysis
- Gemini AI configuration in CLI profiles (`geminiApiKey`, `geminiModel`)
- `ut config apikey [key]` shortcut to get/set Gemini API key
- `ut config model [name]` shortcut to get/set default Gemini model
- `ut config model list` to display all available Gemini models
- Pre-processing status banner showing image count, model, and output path
- Config init prompts for Gemini settings with model selection
- Support for `=` syntax in config commands (`ut config apikey=xyz`)
- Image analyze requires authentication (login required)
- CLIGuidelines.md with full release, packaging, and Homebrew documentation

## [0.1.0] — 2026-03-22

### Added
- Initial project scaffold with Cobra CLI framework
- Dual authentication: interactive login (email/password) and API key auth (OAuth 2.0 + PKCE)
- `ut` shortname alias for `uteamup` binary
- JSON config file with multi-profile support (~/.uteamup/config.json)
- Domain registry pattern for declarative command definitions
- Starter domains: Asset, WorkOrder, User
- HTTP client with exponential backoff retry and SSE parsing
- Output formatters: table (default), JSON, YAML
- Auth gate requiring login before any command
- Cross-platform installers: MSI (Windows), .pkg + Homebrew (macOS), .deb + .rpm (Linux)
- Shell completions for bash, zsh, fish, powershell
- Structured logging with sensitive data redaction
