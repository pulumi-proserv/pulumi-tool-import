# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- **`patch-state program`** no longer saves a value the preview redacted or
  did not know yet. It had saved a pulumi-azure provider's `subscriptionId`
  as the text `[secret]`, which broke the next import, and an ID of a
  not-yet-imported resource as the unknown placeholder. Such inputs are now
  left unset and listed as notes. A component's saved input that differs from
  the program is now replaced, so a component stops previewing as changed.
  Placeholders an earlier version saved on a provider or component are
  removed and listed as drops.

### Added

- **`audit unmanaged`** (#180). Lists, per imported resource of a
  Terraform-bridged package, the Optional+Computed settings that hold a live
  value the program doesn't declare, which preview never shows changing.
  It reads the schema from the provider version each resource uses, needs
  no Terraform digest, and changes nothing.
- **`resolve program` fills import IDs for diagnostic settings and management
  locks** in pulumi-azure (`monitoring.DiagnosticSetting`, `management.Lock`).
  Their IDs hold the whole ID of the resource they attach to, so they have no
  generated template. A note marks each ID whose target had to be assumed.

### Changed

- **`patch-state program` no longer writes unchecked program values** (#128).
  For pulumi-azure and aws fields the cloud never returns, it used to copy the
  program's value into state. Nothing checks that value against the cloud, so
  a wrong one would leave state and the cloud disagreeing with a clean
  preview. Now only the schema default is written (where the program leaves
  the field out or sets the default); every other program value, and every
  secret, is reported as `the cloud never returns this field` and left
  unset, so the preview shows an update and `up` sends the program's value.

### Added

- **`resolve import-file` fills pulumi-azure import IDs** (#128). For
  resources built by hand, each `azure:` entry's ARM ID is composed from the
  program's inputs, the ARM IDs the resource refers to (parent, dependency,
  ancestor) and the subscription. The templates for 1,009 pulumi-azure types
  are generated from the azurerm release pulumi-azure bridges
  (`make update-azure-arm-ids`). `--azure-native-version` is needed only for
  azure-native entries.

### Changed

- **Breaking: `resolve tf` and `patch-state tf` pair resources only through the
  mappings file** (#83). Both used to fall back to matching by name and then to
  the one remaining resource of a type, which could import or patch the wrong
  resource without an error. Each Terraform resource now needs a line under
  `resources:`; unmapped entries keep their placeholder and are listed.
  - `modules:` sections are ignored with a warning, and `--map` is removed from
    `resolve tf`.
  - A value can be `component/child` when several resources share a name. An
    ambiguous value, or two addresses mapped to one resource, is an error.

- **`resolve program` and `patch-state program`** replace `resolve
  import-file` and `patch-state import-file`. The source is the program,
  read from its preview; the import file is only what gets filled. The old
  names still run, hidden, and print the new one. Messages say "from the
  program". The README and skills lead with pulumi-azure for resources
  built by hand.
- **Field data is built in** (#167). The aws, azure and azure-native field
  data, the azure-native REST API spec classes and the azurerm import data are
  compiled into the binary, so `patch-state tf`, `patch-state cfn`,
  `patch-state import-file` and `resolve import-file` need no data files and
  no `data/` checkout. `--fields` is optional everywhere and replaces the
  built-in field data with a JSON file. `--spec-fields` and `--azurerm-fields`
  are removed. The generators write the Go files, and
  `make merge-azure-native-write-results` folds write-test results in.

### Fixed

- `resolve tf` keeps an import entry's `logicalName`. Entries Pulumi had renamed
  to keep names unique were imported under the new name.
- `patch-state tf` no longer confuses resources that share a name.

## [0.4.0] - 2026-12-07

### Added

- Add Gobra verification and mutation checks for archive replacement and field-local patch decisions
- Make single-workspace loader tests create and clean up isolated workspaces in a configurable Pulumi organization

- `resolve tf`: generated import-ID catalogs replace the hand-written switch
  (#70). Separate Go modules for **Pulumi AWS v6 and v7** embed their own JSON
  and custom composers, generated against Pulumi v6.83.4 / Terraform v5.100.0
  and Pulumi v7.51.1 / Terraform v6.69.1 respectively. The import entry's version
  takes precedence over the digest pin. Missing or unsupported pins leave IDs
  untouched with a diagnostic; newer same-major releases warn. Overrides must
  declare a compatible `pulumiVersion` and upstream `version`.
- `make update-import-id-formats` regenerates both catalogs from their
  `source.json` pins. `make test` and `make check` cover the nested modules;
  CI verifies both generated tables byte-for-byte.

### Changed

- **Archive reconciliation preserves file-archive semantics.** Terraform ZIPs
  declared as `FileArchive` are no longer expanded into text-based embedded
  archives. Stack-mode `patch-state tf` uses the program's archive path from its
  baseline preview; file mode can supply `--preview-json` and `--project-dir`.
  Selected embedded/non-file program archives are diagnosed rather than silently
  converted. A local Lambda ZIP that disagrees with the imported `codeSha256`
  now fails explicitly; missing hashes are reported as unverified reconstruction.

- **The Terraform workspace migration skill now imports with the tool's
  batched `import` command at every stack size.** The command was previously
  documented only in `references/import-mechanics.md`, for stacks over ~100
  resources; agents rarely read that far and ran bare `pulumi import`
  instead. `SKILL.md` Phase 4 now gives the command directly.
- The README, CLI examples, and CDK migration skill use the same batched-import
  default and fully qualified stack selection. Terraform patching examples now
  prefer direct-stack mode; CFN examples retain the required export/patch/import
  sequence. Document optional file mode and the distinction between successful
  patch verification and a clean final preview.
- **`digest tf` remote-backend errors changed shape.** HTTP failures now
  name the request, status, and server message
  (`GET https://… → 401 Unauthorized: …`) instead of one identical
  `unexpected response from …` for a 401, a 404, and an unimplemented route.
  A state-download failure names only the host, since that URL is
  server-issued and may carry a credential. A lookup on `tf.pulumi.com` with
  a `project/stack` or `project-stack` name explains the `project_stack` form
  the backend requires. Anything matching the old text needs updating.
- **`digest tf` on Scalr now includes environment-scoped variables**, which
  outrank local `*.tfvars` in evaluation, so a digest of the same workspace
  can evaluate differently than before. The client previously asked Scalr's
  native API for variables filtered by workspace, which returns only
  workspace-scoped ones despite the code's claim otherwise; it now filters by
  environment and keeps the variables scoped to the target workspace or to
  the environment, workspace-scoped winning a key clash. `--organization`
  must be the Scalr environment ID (`env-…`), and a failure of the native
  variables call is reported rather than silently retried through the
  TFE-compatible route, which cannot see environment scope. The
  `Fetched N workspace variables` line now breaks the count down by scope
  and lists each variable with the scope it came from.
- **`digest tf` refuses a service-discovery document that points to another
  host.** Every request after discovery carries the API token, so an absolute
  prefix on a host other than `--hostname` is an error rather than a redirect
  of the token.

### Fixed

- **`patch-state tf` could patch one resource's Terraform values onto
  another, differently on each run.** Root-level matching compared the
  Terraform name with the Pulumi name, and the type fallback picked
  whichever same-typed resource Go map iteration reached first. Name matches,
  including the digest's translated Pulumi name, now come first in name order.
  The fallback applies only when exactly one resource and one candidate
  remain, and digest entries matched through `--resource-mapping` can't be
  reused (#151).
- **Concurrent runs sharing `PULUMI_HOME` could misclassify non-importable
  resources.** The Terraform provider cache's install lock held only within
  one process, so a second process could start the AWS provider while the
  first was still extracting it ("text file busy"). The import-support check
  then fell back to its curated list. The cache is now locked across
  processes (#152).
- **ZIP/state repair could retain stale or corrupt artifacts.** Correct, verified
  ZIP bytes can now repair a populated archive and inconsistent inputs/outputs.
  Binary ZIP entries and metadata remain opaque bytes, explicit ZIPs take priority
  over same-stem directories, and absolute artifact paths are no longer rebased.
  Failed asset conversion no longer writes a raw path string into an archive field.
  Output-only repairs are counted and validated with bridge Recover; patching one
  field no longer enables overwriting an unrelated unchanged output.
- **Recovered Lambda ZIPs now survive command exit.** Downloads use durable,
  content-addressed file archives, validate HTTP status, ZIP structure and AWS's
  returned checksum, and preserve an existing destination on download failure.

- Audited five AWS v7 import-identity contracts against Pulumi AWS 7.51.1 and
  historical Terraform AWS 3.74.3, with source evidence and executable regression
  vectors. Reject malformed/conflicting CloudTrail, IAM attachment, and EventTarget
  identities rather than composing a different resource's ID. Regenerated the v7
  catalog from the destination's exact Terraform AWS 6.69.1 pin.
- `resolve tf` converts historical CloudTrail name IDs to the state's ARN,
  preserves already-ARN IDs, and reports missing ARN attributes. Regression
  coverage includes IAM user/group policy attachments and EventTarget bus variants.
  The summary now distinguishes matched IDs (`Filled`) from IDs retained without
  successful catalog composition (`Unverified`).
- Import-ID generation recognizes `CrossRegionAttrsImportStateIdFunc` and the
  pinned provider's `flex.ResourceIdSeparator` constant. Conflicting templates
  retain their evidence as manual alternatives instead of choosing the first;
  both AWS-major catalogs now compose EventBridge target IDs explicitly for
  default, named, ARN, and partner event buses.
- **The import-support prober restarts a crashed provider instead of
  abandoning it for the rest of a digest** (#84, evidence for #68). Live
  digests reliably crash the AWS provider on `aws_kinesis_stream`'s import
  probe ("Plugin did not respond"); previously the prober fell back to the
  curated non-importable list for every type probed afterward, so an
  uncovered type like `aws_iot_policy_attachment` came back `Unknown` — read
  as importable — and landed in the import file instead of the injection
  sidecar. The prober now discards and reloads the provider after a crash,
  retrying up to 3 times before giving up on it for good. `module_map.go`
  also now warns once per resource when import support is `Unknown`, since an
  unresolved verdict silently stays in the import file.
- **`resolve cfn`: the Application Auto Scaling policy import ID is now
  `namespace/resource/dimension/name`**, the order the provider imports; it
  was previously name-first and failed to import.
- **`resolve tf` printed a "compose by hand" note for `aws_vpc`,
  `aws_vpc_peering_connection_accepter`, and `aws_appfabric_app_bundle`**
  even though all three are plain passthrough IDs. A local test helper's
  `fmt.Sprintf("%s@%s", id, region)` — Terraform's own `<id>@<region>`
  region-override syntax, applied locally instead of via the provider's
  `acctest.CrossRegionImportStateIdFunc` — made the scraper's classifier
  treat the type as manual. The scraper now recognizes that exact shape and
  drops the `@region` suffix, the same way it already handles the acctest
  helper.
- **Every dynamic-bridge mapping lookup left a Terraform provider process
  running forever.** The `terraform-provider` plugin starts the real
  Terraform provider as a child and is stopped with SIGKILL when closed, so
  its own cleanup never runs and the child is orphaned
  (pulumi-terraform-bridge#3349, unfixed through plugin v1.4.0). `digest tf`
  hits this for every provider it maps through the dynamic bridge, and the
  test suite leaked one `terraform-provider-time` per run. After closing the
  plugin the tool now terminates any Terraform provider under the plugin
  cache whose parent has died, leaving providers with a live parent alone,
  and the integration test asserts none remain.
- **`digest tf` could not pull state from Pulumi Cloud's Terraform backend.**
  `tf.pulumi.com` publishes absolute URLs in its service-discovery document;
  the client joined them onto the hostname, producing a mangled path whose
  redirect surfaced as `workspace not found` while `terraform state pull`
  succeeded with the same token. Discovery now accepts absolute or relative
  prefixes. Pulumi Cloud, Terraform Cloud, and Scalr are now verified live,
  and fake servers matching each host's observed response shapes cover the
  exchange in tests (#65).
- **`patch-state` silently ignored the digest for most fields.** The
  Pulumi→Terraform field-name mapping came only from a small hand-curated
  table; any fields-file entry outside it skipped the digest lookup and fell
  back to the hardcoded default — on one real migration, exactly one field
  ever resolved from the digest. Names now convert mechanically
  (camelCase↔snake_case), with the table kept for true renames like
  `code`→`filename` (#66).
- **`patch-state` matched resource types by trailing segment**, so
  `aws:autoscaling/group:Group` fields could be written onto an
  `aws:iam/group:Group`. Full-token keys now match exactly; authoring the
  short `name:Name` form in a fields file remains the explicit opt-in to
  suffix matching (#67).

### Security

- Drop `github.com/go-jose/go-jose/v3`, which has no patched release for
  its JWK-parsing DoS and JSON/CBC-HMAC panics, by moving
  `github.com/openbao/openbao/api/v2` to v2.7.1 (go-jose v4). Bump the
  OpenTelemetry modules to v1.47.0 for the `AttributeValueLengthLimit`
  bypass (#143).

## [0.3.0] - 2026-08-25

### Added

- Stack mode's `--out`: `patch-state tf --project-dir/--stack` can also write
  the state to a file, after verification passes — the file is always the
  verified artifact (#39). It carries decrypted secrets like the backup;
  writability is checked before the stack is touched. An explicitly empty
  `--state` is an error rather than a silent switch into stack mode.
- **A refresh report after injection** (#41). Stack mode runs
  `pulumi refresh --preview-only --json` after verification and reports, per
  injected resource: **GONE**, a property live disagrees on (with both
  values), or "no diff" — never presented as confirmation. A report, not a
  gate, and it never writes; `--skip-refresh-report` opts out.

- `version` command, printing the version stamped into the binary at release
  time. Previously `pkg/version.Version` was set via ldflags but no command
  surfaced it, so an installed plugin could not identify itself.
- Install instructions in the README and in the skills that use the tool. The
  plugin installs from GitHub releases with
  `pulumi plugin install tool import --server github://api.github.com/pulumi-proserv/pulumi-tool-import`
  (omit the version for the latest release). The `github://` server form is
  required; a plain `https://github.com/...` server 404s because Pulumi then
  looks for the archive at the repo root rather than under
  `/releases/download/<tag>/`.
- `patch-state tf --non-importable <sidecar>` writes resources that cannot be
  imported into the stack's state, closing the loop opened in v0.2.0 when
  `resolve tf` began detecting them (#22).
- `patch-state tf` gains a stack mode: given `--project-dir` and `--stack` with
  no `--state`/`--out`, it exports the deployment, writes a timestamped backup,
  patches and injects, imports the result, and verifies it with
  `pulumi preview`, restoring the backup if any injected resource does not
  preview as unchanged.
- `digest tf` now records the Pulumi outputs, raw state delta, and Terraform
  schema version for resources it flags as non-importable, computed while the
  provider it already starts for the import-support probe is open. `patch-state`
  consumes them, so it needs no provider of its own. Where any of them cannot be
  computed — five distinct causes, most seriously the import-support probe and
  the Pulumi bridge resolving different providers — the reason is recorded and
  warned at digest time and carried into the sidecar, so `patch-state` says
  which resources fell back to raw attribute renaming and why (#26).

### Fixed

- **Injected outputs rounded integers above 2^53.** The bridge conversion
  passes numbers through float64; the exact digits are now restored from the
  source attributes by value correlation, so the digest, sidecar, and injected
  state file carry them exactly, and the raw state delta (computed from the
  exact cty value) remains the authoritative carrier into the provider —
  values re-read through `resource.PropertyValue` still round, which is the
  bridge-side ceiling #29 documents. A value that cannot be restored
  unambiguously (distinct sources rounding to the same float64) stays
  rounded in the outputs with a warning — never guessed — while the delta
  still carries it exactly (#29).
- **The CFN digest now carries a `digestFormatVersion`**, stamped on write and
  refused when newer than the build, matching the TF digest — the gate takes
  effect for builds from this release onward, so a future version 2 must wait
  until gated builds are the installed floor. CFN digest *production* (the
  template decode and CloudControl live properties) also decodes with
  `UseNumber` now, so large integers reach the digest exact (#53).
- **`set-secrets` corrupted large-integer secrets.** A plain decode wrote
  integer secrets above 2^53 into stack config in scientific notation. The
  decode now preserves precision, rejects trailing data, and refuses
  composite values. Closes the #27 audit; the remaining plain decodes were
  traced and are read-only or opaque by construction.
- **A provider named `registry.terraform.io/...` in one place and
  `registry.opentofu.org/...` in another was treated as two providers**,
  silently splitting the digest's provider-loader pair on mixed terraform/tofu
  histories. The host equivalence now lives in `pkg/provideraddr` and is
  applied at every correlation point, and the pair resolver names which half
  is missing — a provider with no bridge reads differently from a bridged
  provider lacking one resource type (#26).

- **Injection re-resolved provider schemas with no version.** The digest
  recorded only provider names, so `patch-state` loaded whatever version this
  build recommends — property names could silently come from a different
  schema than the digest's (#38). The digest now records the resolved
  provider (`name@version`, or `dynamic[@tfVersion]` with the Terraform
  version from the lock file), `patch-state` pins to it (erroring on mapping
  drift, warning on older digests), and the file carries a
  `digestFormatVersion` so older consumers refuse newer files.
- **A nested sensitive attribute was redacted but never recoverable.**
  Recovery was top-level-only in discovery, the sidecar's key map, and
  injection's resolvers, so a nested secret Terraform marked correctly was
  redacted to a placeholder nothing could resolve, and injection hard-errored
  on it (#28). A nested redaction now writes a placeholder carrying the
  Terraform path itself — `(sensitive:user[0].password)` — and all three
  correlate by that path. Top-level redaction keeps the bare `(sensitive)`,
  so existing digests are unchanged; a non-scalar sensitive value is skipped
  with a warning rather than stringified into config.

- **Secrets could reach state in plaintext, two ways.** State in
  `tofu show -json` format got no redaction at all — the format is selected
  automatically on the presence of a `format_version` key, with no flag to
  indicate it — because `AttrSensitivePaths` was never populated for it.
  Sensitive attributes nested below the top level were never redacted at any
  depth.
- **A sensitive attribute the Terraform state did not mark was written to disk
  in plaintext.** Redaction and the stack-config discovery that recovers the
  values are both driven by the state's own `AttrSensitivePaths`, so one
  missing mark defeats both at once, silently — which is exactly what the
  `tofu show -json` path did. The provider schema's `Sensitive` flags are now
  consulted as an independent second source: a top-level attribute the schema
  marks and the state does not is redacted from the digest *and* written to
  stack config, so it is recoverable at injection time exactly as a marked one
  would be. The stack config key is derived from the resource address and
  attribute name, never from the marks, which is what makes recovery possible
  at all.

  A **nested** attribute in the same position — schema-marked but not
  state-marked — fails the digest instead, naming the paths but never the
  values: with no state mark there is no concrete path to tag, so redacting it
  would strand an unrecoverable placeholder. (A nested attribute the state
  DOES mark is redacted and recovered — see the entry above.)

  Both paths are backed by a check that runs for every resource, so a
  redaction that runs and does nothing can no longer report success.
- **Colliding stack config keys wrote one resource's secret into another.**
  Two sensitive attributes that flatten to the same config key were deduped
  with a `_2` suffix, but nothing could read a suffixed key back, so the second
  resource resolved to the first one's secret — nondeterministically, since the
  discovery walk was unsorted. `digest tf` now **fails** and names both
  addresses, and the walk is sorted. This is a behaviour change: a digest that
  previously warned now errors.
- **A large sensitive integer was corrupted in stack config.**
  `DiscoverSensitiveSecrets` decoded with a plain `json.Unmarshal` and
  stringified with `%v`, turning `1234567890123456789` into
  `"1.2345678901234568e+18"`, which is then what any consumer of the stack
  config gets as the secret's value.
- **A secret exported without `--show-secrets` reverted every patch.** The
  `{sig, ciphertext}` shape produced by the documented file-mode workflow
  (`pulumi stack export > state.json`) recovered as a plain object, so the
  bridge's `Recover` failed and the run discarded its own patches while
  reporting success. Stack mode is unaffected, since `auto.Stack.Export` passes
  `--show-secrets`.
- **A hung or crashed provider was classified as importable** (#31).
  `"Plugin did not respond"` — what OpenTofu emits when a plugin stops
  answering — was missing from the transport-failure list, and the fallthrough
  is "importable". Since every probe after a crash fails identically, one
  downed plugin could mark a whole run's resources importable.
- **`tofu show -json` state silently rounded every integer above 2^53.**
  `tfjson.State` has a custom unmarshaller running its own decoder, so setting
  `UseNumber` at the call site had no effect; `State.UseJSONNumber(true)` is the
  only hook that reaches it. The value became a different integer that is still
  valid JSON, so nothing downstream could detect it (#27).
- **`patch-state cfn` and `resolve cfn` rounded integers above 2^53 too**, from
  a plain `json.Unmarshal` of the digest. CFN resources map to aws-classic and
  share the state-writing path with the tf side, so the rounded value reached
  Pulumi state the same way (#27).

### Changed

- **A dynamic-bridge failure on a pinned provider now aborts `patch-state`**
  instead of warning and silently skipping every one of that provider's
  resources (#54). The digest pins every provider it bridged, so a transient
  registry failure that previously produced a degraded run now stops it — the
  abort fires while loading provider schemas, before any state is patched,
  written, or imported, so a non-zero exit still means the stack and files
  are untouched. Unpinned providers (pre-pin digests) keep the warn-and-skip
  behavior.
- `patch-state` now names every resource the fields file covers that matched
  no digest entry, instead of counting them into an aggregate nothing printed
  (#37). The deliberate asymmetry between patching's name-guessing and
  injection's exact-or-fail matching is documented at the matchers.
- File mode's output now states plainly that it is **not verified**, naming
  the manual check and the stack-mode alternative; `--help` describes the
  safety split between the modes (#39).

- `patch-state` now reports `Deltas validated (imported)` and
  `Deltas attached (injected): X of Y` rather than an unqualified
  `Delta validated`. The two count different populations with different
  producers — the bridge writes deltas during `pulumi import`, while injected
  resources never reach the provider — and the previous labels made them look
  like one number.
- `make vet` and `make lint` now also check the `e2e`-tagged build, which no
  target or CI job previously compiled.

### Removed

- The tests-only patching machinery `PatchStateFromSchema` and
  `conformToDelta` (#52). The former read as a supported schema-driven
  alternative to the curated fields file, but its default path cannot work
  against a real provider — the bridge mapping mock carries no `Default`.
- The unused schema-driven sensitivity subsystem (`BuildSensitivityMap` and
  everything behind it). It had no callers at all, tests included, and was
  repeatedly cited as the mechanism that would fix the nested-path and
  `tofu show -json` redaction gaps — both of which are now closed in the
  redaction path that actually runs. Keeping it meant 249 lines that read as a
  working alternative and were not one. The schema's `Sensitive` flags are
  still consulted, but at one boundary and with a caller: the cross-check
  above.

## [0.2.0] - 2026-08-12

### Added
- **Detection of resource types that cannot be imported.** Terraform types that
  declare no importer fail `pulumi import` with a misleading "resource '<id>'
  does not exist", and dropping them from the import file silently turns them
  into creates against existing infrastructure. `digest tf` now asks the
  provider itself (via `ImportResourceState`, unconfigured and credential-free)
  and flags them `nonImportable`; `resolve tf` leaves them out of the import
  file, records them in a `*.non-importable.json` sidecar for state injection,
  and warns. Opt out with `digest tf --skip-import-check`. See
  [docs/non-importable-resources.md](docs/non-importable-resources.md).

### Fixed
- `aws_route` import IDs are now translated. Terraform state carries an opaque
  `r-rtb-…` hash, which `pulumi import` rejects; the ID is now composed as
  `ROUTETABLEID_DESTINATION` from `route_table_id` plus whichever of
  `destination_cidr_block`, `destination_ipv6_cidr_block`, or
  `destination_prefix_list_id` is set.

### Changed
- The test workflow caches provider downloads (`~/.pulumi/plugins`,
  `~/.pulumi/dynamic_tf_plugins`, `~/.pulumi/mapping-cache`) and enables the
  Terraform plugin cache, so runs no longer re-download every Pulumi plugin,
  bridge mapping, and Terraform provider. These downloads are the job's least
  reliable step — transient registry 503s and GitHub release timeouts have
  failed runs with nothing wrong in them.

## [0.1.0] - 2026-08-12

First release under the new repository.

### Added
- Production-readiness scaffolding: `golangci-lint` config, `Makefile`, Dependabot
  config, CI lint / `go vet` / gofmt / `govulncheck` jobs, and community/governance
  files (`CONTRIBUTING`, `SECURITY`, `CODE_OF_CONDUCT`, issue/PR templates,
  `CODEOWNERS`).

### Changed
- **Repository moved to `pulumi-proserv/pulumi-tool-import`** (a fresh, non-fork,
  public repo). The Go module path is now
  `github.com/pulumi-proserv/pulumi-tool-import`, and the plugin is invoked as
  `pulumi plugin run import` (previously `pulumi plugin run terraform-migrate`).
- Test workflow simplified to a secret-free run (local Pulumi backend; the tests
  need neither Pulumi Cloud nor AWS credentials).
- `aws-import-diff-fields.json` moved to `data/`.
- CI now runs on pushes to the default branch (previously `pull_request` only).

### Fixed
- Release workflow now derives the Go toolchain from `go.mod` instead of a pinned
  (and stale) version, and uses `actions/checkout@v4`.

### Removed
- The upstream `stack` state-translation command and all code reachable only from
  it (~5,300 LOC). The tool now focuses solely on the `pulumi import` workflow.
- Committed `.envrc` containing a developer-specific AWS profile (replaced with
  `.envrc.example`).

[Unreleased]: https://github.com/pulumi-proserv/pulumi-tool-import/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/pulumi-proserv/pulumi-tool-import/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/pulumi-proserv/pulumi-tool-import/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/pulumi-proserv/pulumi-tool-import/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/pulumi-proserv/pulumi-tool-import/releases/tag/v0.1.0
