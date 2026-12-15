# Plan: Azure Native support and provider strategies

> **Status:** done (#141, #140; merged in #183). Click-ops import now
> targets pulumi-azure first: see [clickops-import.md](clickops-import.md).

Tracks #141, parent #128, with #140 covering the Azure Native patch rules.
The evidence is in #128 and #140.

## Goal

pulumi-tool-import handles the destination provider explicitly. Bridged AWS
keeps its current behaviour, Azure Native gets its own, and any other
provider gets a clear "not supported for this step" message instead of AWS
logic.

## The two axes

- **Source:** where the cloud resources come from, and how each one is
  matched to a Pulumi resource. The sources are Terraform state, CloudFormation,
  and an import file or resource list.
- **Provider strategy:** what the destination provider needs. It covers
  import IDs, whether a type can be imported, which state fields to add,
  drop or report, and how the state is written.

A source produces `Match` records. A strategy consumes them. Neither knows
the other's internals.

## The interface

```go
package providers

// Registry maps a package prefix ("aws", "azure-native") to its strategy.
// Lookup uses providerPackage(type) (moved from state_patcher.go) and
// returns the Unsupported strategy for unknown packages.
type Registry interface {
    Lookup(resourceType string) Strategy
}

// Strategy is created once per package. Open binds it to a provider
// version, because catalogs, schemas, metadata and field data are all
// versioned. The version comes from lookupProviderVersion or the
// import-file entry.
type Strategy interface {
    Package() string
    Open(ctx context.Context, version string) (Provider, error)
}

// Provider exposes optional capabilities. A nil capability means the step
// is not supported for this provider, which is how the Unsupported
// fallback and partial support work without special cases.
type Provider interface {
    ImportIDs() ImportIDResolver      // nil: the user supplies IDs
    Importability() ImportabilityChecker
    Patcher() StatePatcher            // nil: patch-state skips with a note
}
```

### Match: what every source produces

```go
type Match struct {
    URN     string
    Type    string         // Pulumi type token
    Parent  *Match         // for child IDs (subnet in VNet, slot in site)
    Source  SourceRecord   // opaque to the engine; strategies type-assert
}

// SourceRecord is the source's view of the cloud resource.
//   tf:          *ModuleResource (attributes, TF address)
//   cfn:         CloudFormation physical ID and properties
//   import file: name, resource group or scope, and an optional cloud ID
type SourceRecord interface{ Kind() string }
```

A strategy states which `SourceRecord` kinds it understands. The bridged
strategy accepts `tf` and `cfn`. Azure Native accepts `import-file`, and
`tf` later for azurerm migrations. A pairing that is not supported gets a
per-resource message.

### ImportIDResolver

```go
type ImportIDResolver interface {
    ImportID(ctx context.Context, m Match) (ImportID, error)
}
type ImportID struct {
    ID       string
    Evidence string   // "catalog:aws_vpc", "arm-path:2024-05-01", "custom:..."
    Warning  string   // e.g. importid.VersionWarning
}
```

- **Bridged:** this is today's `importid.ForAWSVersion` plus `Expand` over
  the TF attributes. The `hashicorp/aws` check in `LoadFormats` becomes a
  check that the catalog belongs to this strategy's package.
- **Azure Native:** fill in the metadata `path` for the type, such as
  `/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Network/virtualNetworks/{virtualNetworkName}/subnets/{subnetName}`.
  Values come from the import-file entry, provider config, and the parent's
  resolved ID.

### ImportabilityChecker

```go
type ImportabilityChecker interface {
    Importable(ctx context.Context, resourceType string) (importsupport.Support, string /*reason*/)
}
```

- **Bridged:** today's tofu probe and `importsupport.Classify`.
- **Azure Native:** read from metadata. Singletons and `defaultBody`
  resources are importable, with a note that delete only resets them.
  Types with no GET are unsupported.

### StatePatcher: Compare, then WriteState

```go
type StatePatcher interface {
    Compare(ctx context.Context, req CompareRequest) (Corrections, error)
    WriteState(res *StateResource, c Corrections) error
}

type CompareRequest struct {
    Match   Match
    Inputs  resource.PropertyMap  // imported state inputs
    Outputs resource.PropertyMap  // imported state outputs
    Program resource.PropertyMap  // checked inputs from preview; nil if unavailable
    Fields  FieldData             // this provider's data file, for this version
}

type Corrections struct {
    Adds        []FieldChange  // set in state; the import lacked it
    Drops       []FieldChange  // remove from state inputs; verified harmless
    Differences []Difference   // left for preview to show; would change the cloud
    Notes       []string
}

type FieldChange struct {
    Path     resource.PropertyPath  // nested: subnet.privateEndpointNetworkPolicies
    Value    resource.PropertyValue
    Reason   string  // "schema-default", "matches-output", "not_read", "omit_safe"
    Evidence string  // "metadata", "spec", "write-test", "check_tf_code", ...
}

type Difference struct {
    Path            resource.PropertyPath
    Imported, Program resource.PropertyValue
    Why             string  // "map replaced as whole", "unverified", ...
}
```

`Compare` has no side effects. `WriteState` is the only call that writes.

Splitting them gives us:

- the per-resource report from #140, which is just the `Corrections`;
- a dry-run mode;
- unit tests on property maps with no state files;
- reruns that diff the new `Corrections` against the previous one, so earlier
  corrections are kept and changes are reported.

`Path` is nested because Azure Native's fixes sit inside objects. The
current `FieldInfo` handles top-level fields only.

#### Bridged

- **Compare:** today's `patchResourceFields`. It covers `not_read` fields from
  the fields file, the TF digest value, asset sentinels, config secrets,
  `FalsyDefaultSuppression` and version gating with `semverAtLeast`.
  `configDir` and `configSecrets` become options on the bridged strategy, not
  engine arguments. `Program` is optional, and patching still works from the
  TF digest without it.
- **WriteState:** write inputs, outputs and the `__meta` raw-state delta
  (`raw_state_delta.go`, `buildArrayDelta`, `injectAssetDeltas`). The Lambda
  code download stays inside this strategy.

#### Azure Native

- **Compare:**
  - **Add:** a field is added when the program sets it, it is absent
    from `Inputs`, and its value equals the schema default or `Outputs` at the
    same path. In the test these were the five group-1 fields, including
    the replacement-forcing `subnet.*NetworkPolicies`.
  - **Drop:** a field is dropped when it is in `Inputs` but not in `Program`,
    and either it or an ancestor is `maintainSubResourceIfUnset`, or `Fields`
    marks it `omit_safe`.
  - **Difference:** everything else in `Inputs` but not in `Program`. Map-valued
    fields such as `tags` are always reported.
  - `Program` is required. With no program, the corrections are all notes.
- **WriteState:** write inputs only. Outputs and `__meta` are left alone.

### FieldData

The AWS file keeps its format. Its loader converts the existing
`not_read` categories into the generic form:

```json
{
  "provider": "azure-native",
  "apiVersions": { "azure-native:web:WebApp": "2025-05-01" },
  "fields": {
    "azure-native:web:WebApp": {
      "siteConfig.http20Enabled": { "category": "omit_safe", "evidence": "write-test" },
      "tags":                     { "category": "omit_changes", "evidence": "write-test" }
    }
  }
}
```

Files are found at `data/<package>-import-diff-fields.json`.

### Unsupported strategy

- `Open` succeeds and returns a `Provider` whose capabilities are all nil.
- `import` and the import skeleton still work, because neither needs a
  strategy.
- `resolve` and `patch-state` print one line per resource, such as "gcp: import
  IDs not supported; supply them in the import file". They change nothing and
  exit 0, unless `--strict` is set.

### Engine, after the refactor

`PatchState` keeps the state file handling (parsing the deployment and
indexing resources) and the reporting. For each `Match` it runs:

```
registry.Lookup → Open(version) → Patcher → Compare → WriteState
```

Sources turn their input into `[]Match`: the TF digest name map
(`BuildDigestNameMap`), the cfn matcher, or the import file.

## azurerm → `azure` (bridged) as the first second provider

Pulumi's `azure` package bridges `hashicorp/azurerm` and is still released.
The latest are v6.40.2 (2026-10-27) and v7.0.0-alpha.0, with azurerm at
v5.15.0 on 2026-11-24. A Terraform migration from azurerm to `azure` keeps
the same schema and Read code on both sides. That makes it the cleanest
Azure path, and the bridged strategy should be generic over the Terraform
provider:

- `pkg/providermap` already maps `hashicorp/azurerm` → `azure`.
- Import IDs:
  - Most azurerm resources import by their ARM ID, which is the TF state `id`.
  - The catalog is mostly `{id}`, plus a list of exceptions for
    composite or association IDs.
  - It's generated with the same evidence-driven process as the AWS catalog
    (`importids/<provider>/v<major>`).
- Importability: the tofu probe is already provider-agnostic.
- Field data: `data/azure-import-diff-fields.json`, built from azurerm code
  with the AWS method (`not_read`, `read_filtered`, and so on).
- AWS-only code stays behind an `aws` check inside the bridged strategy:
  - the Lambda code download;
  - `default_tags` migration;
  - the `aws6`/`aws7` catalog imports in `importid/catalogs.go`.

Why it should migrate cleanly:

- The bridged provider runs azurerm's own schema and Read code.
- The source and destination therefore agree on field names, defaults and
  what import reads back.
- It mostly avoids the Azure Native problems seen in the import test (#140):
  full GET responses copied into inputs, and spec `readOnly` fields leaking
  into inputs.

Verify before relying on it:

- **Non-`id` import IDs:** count how many azurerm resources need an import ID
  other than the state `id`, using an end-to-end run from a real azurerm
  workspace.
- **azurerm version:** find which azurerm major `azure` v6 and v7 are built
  on. This decides which workspaces migrate without version drift. The
  catalog is keyed by Pulumi major, as for AWS.

Order: azurerm → `azure` is the first new provider after the Phase 1 seam.
It proves the seam with a second bridged provider, using machinery that
already exists, before Azure Native adds a new kind of strategy.

## Phases

0. **Lock in today's behaviour.** Done. Golden snapshots cover
   `patch-state` (tf and cfn), import-ID translation and `resolve cfn`.
1. **Add the seam, AWS only, with no behaviour change.** Done, on branch
   `feature/provider-strategies` (PRs #144–#150).
   - `pkg/providers` holds the interfaces, the registry and the
     Unsupported strategy.
   - Import IDs go through the bridged strategy, and `resolve cfn` goes
     through the `aws` and `aws-native` strategies.
   - `patch-state` goes through the shared engine and the bridged
     `Compare` and `WriteState`.

   Decisions made during implementation:
   - `FieldChange.Path` is a dotted string. This keeps `pkg/providers` free
     of SDK imports.
   - `Importability` is declared but not wired up. Bridged importability is
     decided while digesting Terraform state, from the Terraform type,
     before any Pulumi type exists. It moves when Azure Native needs it.
   - For import IDs, unsupported packages stay silent: the state ID is
     kept. The "not supported" message comes with Phase 1b.
   - `patch-state` falls back to the bridged patcher for packages without
     their own strategy, because a custom fields file can name types from
     any bridged package. Packages with no field data still count in
     `NoFields`. Azure Native will need its own strategy registered ahead
     of this fallback.
   - CloudFormation's global `--provider classic|native` flag keeps its
     meaning. Choosing the destination per entry is follow-up work.
   - The `FieldData` loader is not generalised yet. The bridged strategy
     reads the existing fields file. A generic loader lands with the first
     second fields file (Phase 1b).
   - Root-level digest matching in `BuildDigestNameMap` depended on map
     order when two state resources shared a type. Fixed in #151.
1b. **Add azurerm → `azure` (bridged).**
   - Parameterise the bridged strategy by Terraform provider.
   - Add the azurerm ID catalog and `data/azure-import-diff-fields.json`.
   - Run an end-to-end test from an azurerm workspace. Success means
     `resolve` fills every ID, `patch-state` runs cleanly and preview shows
     no changes. Record any resources that need a non-`id` import ID, and
     the azurerm/`azure` version pairing used.
2. **Build the Azure Native data.** Partly done, in `pkg/azurenative`.
   - Done: a metadata loader, versioned and cached. It extracts
     `metadata-compact.json` from the installed plugin binary for the exact
     version and keeps a gzipped copy in the user cache. The upstream repo
     ignores the generated file and releases do not publish it, so the
     binary is the only source that matches a pinned version.
   - Done: `data/azure-native-import-diff-fields.json`, with only the
     fields the #140 write test and #128 import test settled. A test checks
     each entry is an input in the 3.27.0 metadata.
   - Done: the spec classifier, built in Go because `specwalk.py` is not in
     the repo. It is `internal/tools/azurenativespec`, run with
     `make update-azure-native-spec-fields`, and writes
     `data/azure-native-spec-fields.json`. For each type it finds the PUT
     at the metadata's API version and path, then classifies `readOnly`
     fields as `read_only` and `x-ms-mutability` without `update` as
     `create_only`. Compare drops `read_only` fields with evidence `spec`
     and notes `create_only` ones. Both apply only when the API version
     matches, and write-test entries win. See `docs/azure-native-spec-fields.md`.
   - Designed, not built: the write-test harness. `pti-omit` is not in the
     repo. The design is `docs/azure-native-write-test.md`, its decision
     step is `azurenative.ClassifyOmissions`, and a gated test skeleton is
     in `test/e2e/azure_native_write_test.go`.
3. **Build the Azure Native strategy.** Done.
   - `ImportIDs` fills the metadata path from the program's inputs, then an
     ARM ancestor's ID, then the subscription. Names with autoname `copy`
     fall back to the Pulumi name, with a warning.
   - `Importability`: HEAD-read types are unsupported, POST-read types
     unknown, singletons and `defaultBody` types importable with a note.
   - `Compare` and `WriteState` follow the rules above. Field data adds a
     third category, `absent_means`, for values GET leaves out (the slot's
     `identity.type: None`, which has no metadata default).
   - Object arrays both sides set are compared element by element. Elements
     pair by `name`, else `id`, when every element has a distinct one, and
     by position otherwise. Paths name the element by key, for example
     `subnets[name=a].privateEndpointNetworkPolicies`, or by position,
     `serviceEndpoints[0].provisioningState`. A key survives reordering,
     which an index does not. Field data can match every element with
     `subnets[].privateEndpointNetworkPolicies`. An element only one side
     has is reported, never added or dropped.
   - `Program` comes from preview JSON (`newState.inputs`).
4. **Add the import-file source.** Done: `resolve import-file` and
   `patch-state import-file`.
   - Entries are matched to preview steps by type and name. Parents are
     resolved first, so children can use their IDs.
   - Component and explicit provider resources get the program inputs their
     state lacks. `pulumi import` records both with no inputs. The provider
     is filled first, because the patch engine reads the azure-native
     version from it.
   - An input that is unknown in the preview, such as a component subnet's
     `virtualNetworkName`, takes its value from the ID of the entry it
     depends on (`propertyDependencies`), when that entry's ARM template is
     a prefix of this one. Provider entries carry inputs, not IDs, and are
     skipped.
   - One registry serves every command: `aws`, `azure`, `aws-native`,
     `azure-native`, and `Unsupported` for other packages. Each strategy
     declares the sources it accepts (`providers.SourceAware`). A pairing
     it doesn't accept is never opened, so a Terraform run never loads
     azure-native metadata. Each such resource gets an `UNSUPPORTED:` line,
     and `--strict` on `resolve` and `patch-state` turns those lines into an
     error before anything is written.
   - `patch-state tf` and `cfn` keep the bridged fallback for packages with
     no strategy, because their other destinations are bridged packages a
     fields file may name. `resolve tf` stays silent for those packages: they
     keep the Terraform state ID. Both choices keep the AWS golden snapshots
     unchanged.
   - When the provider resource has no `inputs.version`, the version is read
     from its `default_3_27_0`-style name.
5. **Validate and update the docs.**
   - Validation: done on 2026-12-08, against the read-only validation
     fixture (fixture 1 in the #128 report: a portal-built App Service
     and network slice), with a new stack on a local file
     backend.
     - `resolve import-file` filled all 9 IDs. They match the hand-filled
       ones, except that the resource group's ID has lowercase
       `resourcegroups`, which import accepts.
     - 10 of 10 resources imported.
     - Preview went from 11 updates and 2 replacements to **8 updates and
       0 replacements**. All 133 remaining diffs delete import-only fields,
       and each is reported. The only real one is the portal `hidden-link`
       tag on the app and slot.
     - The run found 4 bugs, all fixed:
       - unknown sibling inputs;
       - provider entries flagged UNSUPPORTED;
       - explicit providers with no version in state;
       - a misleading note for resources that `preview --json` leaves out
         without `--show-sames`.
   - Docs: done. `docs/support-matrix.md` lists each package and step, and
     the README, `importids/README` and the skills cover `azure` and
     `azure-native`.

6. **Clean preview.** The success bar moves from "0 replacements, the rest
   reported" to a clean preview: no updates, no replacements, no deletes.
   Patching must stay accurate. State gets only values Azure has or would
   have, and loses only fields whose absence would not change Azure.
   Nothing is added or dropped just to match the program. Whatever can't
   be cleared that way is a change the user makes to the program, and the
   tool says so.

   The Phase 5 leftovers fall into these groups (counts are for the
   validation fixture):

   | Group | Count | Examples | How it clears |
   |---|---|---|---|
   | A. Read-only inside arrays | 2 | `delegations[].actions/type`, `serviceEndpoints[].provisioningState`, `privateLinkServiceConnections[].privateLinkServiceConnectionState` | Spec classifier (6a) |
   | B. Values Azure derives | 8 | subnet and zone group `name`, `type`, element `id` | Derived-value rule (6b) |
   | C. Create-only | 6 | `hyperV`, `isXenon`, `reserved`, `siteConfig.vnetName` | Kept in state, cleared by a program change (6c, 6e) |
   | D. Writable, import-only | ~114 | web and plan defaults, VNet `encryption`, `privateEndpointVNetPolicies` | Write-test evidence (6d) |
   | E. Really different | 2 | `tags["hidden-link: …"]` | Program change, reported as one (6e) |

   - **6a. Classifier enters arrays.** Done. The generator walks `items` of
     object arrays and writes paths as `delegations[].actions`, and the
     spec lookup matches element paths to that form. Maps and arrays of
     primitives stay whole. The regenerated file adds 147 entries and
     removes none. On the validation fixture it drops
     `delegations[].actions` and `serviceEndpoints[].provisioningState`,
     taking preview from 133 to 131 diffs. The other array fields left
     there (`delegations[].id/type`, `privateLinkServiceConnections[].id`,
     `...privateLinkServiceConnectionState`) are writable in the spec, so
     they fall to 6b or 6d.
   - **6b. Values Azure derives.** Done. An import-only field is dropped
     (reason `derived`, evidence `arm-id`) when it holds exactly what Azure
     derives from the ARM ID at its level:
     - at the top, the resource's `name` (the ID's last name, read through
       the metadata path) and `type` (the path's literal segments after the
       last `providers`);
     - in an array element whose imported `id` is
       `<parent id>/<collection>/<name>`, that `id`, its `name` and
       `<parent type>/<collection>`.
     
     Inside plain objects nothing is derived, because they reference
     other resources. A `name` that is the resource's path parameter
     input, such as a web app's, is never dropped, because dropping it
     would autoname the resource. Field data still wins over this rule. A
     value that differs from the derived one is reported. On the validation fixture
     both subnets and the DNS zone group come out clean, taking the preview
     from 8 updates and 131 diffs to **5 updates and 123 diffs**, with 0
     replacements. The private endpoint keeps one:
     `privateLinkServiceConnections[].privateLinkServiceConnectionState`,
     which is writable in the spec and goes to 6d.
   - **6c. Create-only fields stay in state (decided 2026-12-08).** Azure
     ignores them after creation, but azure-native marks most of them
     `forceNew` (`hyperV`, `isXenon` and `reserved` on AppServicePlan and
     WebApp). If one were dropped from state, a program that later declares
     the true value would trigger a replacement. Phase 5's private endpoint
     showed exactly that with `subnet.*NetworkPolicies`. So they stay in
     state, and 6e reports each as a program change ("set `reserved: false`
     to match Azure"). The note says the field forces replacement if
     changed, and must match Azure. `siteConfig.vnetName` is not `forceNew`
     but follows the same rule.
   - **6d. Value-scoped write-test evidence.** The ~114 writable fields
     need empirical evidence, because nothing on disk says what Azure does
     when an update leaves out a field it holds. I checked:
     - the azure-native 3.27.0 metadata has no default for any of the 123
       fields left on the validation fixture;
     - the pinned web spec declares defaults on 4 of 73 `SiteConfig`
       properties and none on `AppServicePlanProperties`, and a spec
       default describes creation, not an update that omits the field;
     - the provider sends the program's inputs as the PUT body, so its
       code says what is sent, not what Azure keeps.
     
     Fixture 2 showed that Azure services differ: the slot ignored 61
     omissions, while `tags` was replaced as a whole.

     Accuracy needs less than the original design. The design asked for
     `omit_safe` for any value, which needs a non-default fixture value for
     every field, because a reset to the default looks unchanged. Here the
     question is narrower: for an imported value X, does omitting the field
     leave X? Evidence for one value is conclusive for that value, and
     portal-built resources mostly hold defaults. So:
     - **New category `omit_keeps`**, with `values: [...]`. "Omitting
       `siteConfig.phpVersion` left `5.6` unchanged." Compare drops the
       field only when the imported value is in `values`. Any other value
       is still reported. `omit_safe` stays for fields shown safe for any
       value. `omit_changes` records a value that omission changed, with
       the values before and after.
     - **One fixture per type**, created the way the portal creates it
       (defaults, as on the validation fixture), in team-ce and never
       against the read-only fixture. The types
       are WebApp, WebAppSlot, AppServicePlan, VirtualNetwork and
       PrivateEndpoint. The harness flow in
       `docs/azure-native-write-test.md` stays the same: import, snapshot
       outputs, `up` with the fields omitted, refresh, snapshot again,
       classify. Step 1 no longer needs non-default values.
       `ClassifyOmissions` returns `omit_keeps` with the before value where
       it now returns "inconclusive: equals default".
     - **Bisection** happens only when something changes, as before. One
       run per type covers every field that stays unchanged.
     - **Scope and versions: scope evidence by type and API version, not
       provider version.** Done: the file has `apiVersions` (type → API
       version) instead of `versions`, which is now rejected. Lookup
       matches only at the type's API version in the provider's metadata.
       A mismatch adds a note and leaves the field reported.
       `ClassifyOmissions` returns the API version for the merge. What omission does is the Azure service's
       behaviour at an API version. It is not azure-native's. Measured
       between azure-native 3.27.0 and 3.32.0: 22,964 of the 22,969 types
       in both kept their API version, and so did all 9 #128 types. (Most
       of those tokens name an explicit API version, so they never change.
       The 9 default tokens are the ones that matter here.) Today the field
       data file is scoped by `versions: ">=3.27.0 <4.0.0"`. Move entries
       to `apiVersion`, as the spec fields file already is, so that a
       provider upgrade invalidates only the types whose API version
       changed. A retest is then needed when a type's API version changes,
       not on every upgrade.
     - **Coverage on demand, not for every type.** A field without
       evidence is reported, never dropped, so missing evidence costs a
       diff, not accuracy. Runs are triggered by the leftovers in real
       migrations: the types, fields and values that appear in reports.
       The catalogue grows from use, and nobody deploys every azure-native
       type. A value-scoped entry generalises across
       resources only for the same value. Resources whose values differ
       get more runs, driven by what stays reported.
     - **Fixture 2:** its results would qualify, since it used defaults,
       but its GET snapshots were not kept (its resource group is deleted),
       so it needs a rerun.

     Order inside 6d:
     1. `omit_keeps` in the field data format and Compare (unit tests,
        no Azure). Done: `values` is required, a match drops the field
        (reason `omit_keeps`), and any other value is reported as
        "untested value; omitting kept …";
     2. the classifier change. Done: unchanged becomes `omit_keeps` with the
        value, or `omit_safe` only when the metadata has a default that
        differs from it. A changed value is `omit_changes` even when it
        started at the default (it used to be called inconclusive).
        `OmissionResult.APIVersion` names the version to file it under;
     3. the harness. Built: `test/e2e/azure_native_write_test.go` with
        `web` and `network` fixtures. Candidates are the differences
        patch-state reports without a fix (`--report-json`). Both fixtures
        preview cleanly in team-ce. Stack B ups the explicit provider
        before importing, as a real migration does;
     4. the team-ce runs. Done (run `local-46de8fdd`): 128 fields tested
        across 7 types. All but one kept their value when left out; 2 of
        those (`clientAffinityEnabled` on the app and slot) are
        `omit_safe`. Leaving out the storage account's `networkRuleSet`
        reset `bypass` from `None` to `AzureServices` (`omit_changes`);
     5. merging the entries. Done, under evidence `write-test-harness`.
        `customDomainVerificationId` and `hostNameSslStates` were left
        out: Azure generates them per site, so value-scoped evidence never
        matches another resource. On the validation fixture's state,
        diffs drop from 123 to 34, with 26 still without a fix.

     Follow-ups, done:
     - per-site generated values (`customDomainVerificationId`,
       `hostNameSslStates`) are `omit_safe`: Azure generates them, so
       there is no default for omission to reset to;
     - `privateLinkServiceConnectionState` is compared on `status`
       (`match`), since Azure writes free text into its description;
     - the classifier writes `[]` keys and combines elements. Its first
       output used the tested element's selector (`[name=blob]`, `[0]`),
       which no other resource could match; the loader now rejects such
       keys.
     
     On the validation fixture's state, diffs are now 29, with 21 still
     without a fix.

     Second web fixture, done (run `local-4c290b71`, `web-vnet`): 19
     fields. Omitting VNet `encryption` removed it (`omit_changes`, so it
     is now a program fix); the app's `managedServiceIdentityId` is
     `omit_safe` (assigned with the identity); the rest are `omit_keeps`
     at the validation app's values. On the validation fixture's state,
     diffs are now 15: 9 with a program fix, 6 without.

     Rerun (`local-61d3471a`), with the main program setting
     `applicationTraffic` as the validation program does: the other 4
     `outboundVnetRouting` subfields kept their values when left out of
     the object. Every other field was already covered, so none was a
     candidate. Validation fixture: 11 diffs, 9 with a program fix.

     Still open in 6d:
     - the slot's `siteConfig.publishingUsername`, which Azure generates
       per site; it was not a candidate in either fixture.
   - **6e. Program changes.** Done. A `Difference` carries a `Fix` when one
     program change clears it by matching what Azure holds:
     - each tag key the program would drop or change (whole-map
       replacement);
     - create-only fields, which are now reported rather than noted;
     - `omit_changes` fields.
     
     The report prints each fix under its `report` line and lists them
     all at the end. Unverified fields and imported array elements get no
     fix. An implicit "Deny all" rule is an example of an element Azure
     keeps when the program leaves it out, so adding it would be wrong.
     Instead, patch-state drops Azure's catch-all access rule from state
     (reason `azure-implicit`, evidence `omission-test`) when an element
     of `ipSecurityRestrictions` or `scmIpSecurityRestrictions` matches it
     exactly. On the validation fixture that leaves 10 diffs: 9 with a
     program fix, and the slot's `publishingUsername`.
     The tool never edits the program. On the validation fixture,
     applying the tag, `hyperV` and `isXenon` fixes to a copy of the
     program took the preview from 123 to 119 diffs, with 0 replacements.
     `reserved` and `siteConfig.vnetName` could not be tested there,
     because the components don't expose them. `vnetName` is a value Azure
     generates, so declaring it is accurate but awkward.
   - **6f. Gate.** Rerun the Phase 5 flow on the validation fixture. Done means a
     clean preview after the program changes from 6e, with every add and
     drop carrying evidence. `--strict` could also fail when unverified
     differences remain.

   Order: 6a and 6b (no Azure writes), then 6d (the bulk, and the only
   step that writes to Azure), then 6e and 6f. Phase 7a can run alongside
   6d step 1, and its results choose which fields 6d tests first.

7. **azurerm as a source of field knowledge, and a repeatable data
   workflow.** azurerm manages the same Azure resources through the same
   REST APIs. Its authors had to settle, field by field, the question 6d
   asks: what Azure does with a value the user leaves out. They encode the
   answer in schema markings and in hand-written expand/flatten code. The
   spec and azure-native's generated schema carry none of this. Phase 7
   measures how much of it carries over, then makes field data generation
   a maintenance workflow that runs on every azure-native version bump.

   - **7a. Investigation, with no Azure writes.** Work against the azurerm
     v4.81.0 checkout pinned in `importids/azure/v6/source.json`, for the
     #128 types. Answer:
     1. **Boundaries.** Which azurerm resources and blocks correspond to
        each azure-native type? Known differences:
        - `azurerm_linux_web_app` and `azurerm_windows_web_app` (and their
          slot resources) split WebApp and WebAppSlot by OS;
        - `site_config` is a block in azurerm, an object in azure-native;
        - `azurerm_service_plan` corresponds to AppServicePlan;
        - VNet subnets are both inline and `azurerm_subnet`;
        - `azurerm_private_endpoint` contains the DNS zone group as a
          block, where azure-native has a separate resource;
        - app settings and connection strings are separate API calls in
          azure-native and attributes in azurerm.
        
        Record the mapping as data: azure-native path → azurerm resource,
        attribute path, and the OS or variant condition.
     2. **Markings.** For each mapped field, record what azurerm says:
        - `Optional + Computed` (Azure fills it in; azurerm keeps it
          because it read-modify-writes, so this says nothing about leaving
          the field out);
        - `Default` (azurerm sends this value when it is unset);
        - `ForceNew`;
        - `DiffSuppressFunc`;
        - deprecations.
     3. **Code.** Read the expand functions that build the PUT body. Note
        where azurerm always sends a field, sends a default, re-reads the
        existing resource and merges, or carries a comment about API
        behaviour, such as "the API resets this if omitted" or "must be
        sent on every update". Those comments are the strongest hints
        available.
     4. **Agreement.** Compare the hints with what is already measured:
        - fixture 2's results (slot fields unchanged, `tags` replaced as a
          whole);
        - Phase 5's leftovers;
        - and, once it exists, 6d's first run.
        
        How often does `Optional + Computed` predict "omitting keeps the
        value"? How often does an azurerm `Default` equal what Azure falls
        back to?
     
     **Finding (2026-12-08), before the investigation proper:** azurerm
     mostly avoids the question 6d asks. In v4.81.0:
     - `WindowsWebAppResource.Update` GETs the site (`client.Get`) and its
       config (`client.GetConfiguration`), overlays only the attributes
       that changed, and PUTs the merged model;
     - `resourceSubnetUpdate` does the same (`existing.Model.Properties`,
       then `d.HasChange` per attribute).
     
     So azurerm never sends an update without a field Azure holds, and its
     code cannot tell us what Azure does when one is left out. azure-native
     sends only the program's inputs, so for it the question is real.

     Other differences:
     - **API versions:** azurerm uses web `2023-12-01` and network
       `2025-01-01`. azure-native 3.27.0 uses web `2025-05-01` and network
       `2024-05-01`.
     - **Calls:** for web apps, azurerm splits app settings, connection
       strings, auth, storage mounts, backup, logs, and FTP/SCM publishing
       into separate calls (`UpdateApplicationSettings`, `UpdateAuthSettings`,
       ...). azure-native's WebApp sends one PUT.
     
     What azurerm can still give us:
     - the **boundary mapping**;
     - **`Optional + Computed`**, as a sign that Azure fills a field in;
     - **create-path `Default`s**, as a sign of what Azure would get on
       creation;
     - **code comments about API quirks**, for example the
       `publicNetworkAccess` note citing azure-rest-api-specs#24681.
     
     None of these is evidence about leaving a field out. Expect outcome
     (a), test ordering only, unless 7a finds resources that don't
     read-modify-write.

     **Outcome:** a short report on the coverage of the 123 validation-fixture leftovers,
     the agreement rate, and the failure modes. Then a decision: whether
     azurerm hints become (a) only test-ordering input for 6d, (b) evidence
     for some classes of field, such as a re-read-and-merge in code, or
     (c) nothing. My expectation is (a), plus some of (b) where code
     comments are explicit. Hints never stand in for evidence until the
     agreement rate earns that.
   - **7b. Workflow, if 7a supports it.** One documented command per
     azure-native version, in three stages:
     1. **Scripts (deterministic).**
        - Extract azure-native metadata (existing loader).
        - Classify spec fields (`azurenativespec`).
        - Extract the azurerm schema and walk its code. This extends
          `internal/tools/azurermfields`, which already walks azurerm Read
          paths. It emits markings, `Default`s, and the expand/flatten
          functions for each attribute.
        - Join everything into one candidate file per type, with the
          sources pinned.
     2. **LLM pass (judgement), with a checked-in prompt** such as
        `docs/prompts/azure-native-field-mapping.md`.
        - **Input:** the candidate file and the relevant azurerm source.
        - **Work:** map fields across resource boundaries, read the
          expand/flatten code and comments, and propose each field's class.
          Each proposal cites a file and line and states a confidence.
        - **Output:** schema-validated JSON. The LLM proposes; it never
          writes field data.
     3. **Review and evidence.**
        - A person reviews the proposals.
        - Fields marked as evidence-class in 7a go into field data with
          evidence `azurerm-code` and the citation.
        - The rest go into the 6d run list, ordered by the proposals.
        - Write-test results stay the only `omit_keeps`/`omit_safe`
          evidence for anything else.
        - A `--check` mode reruns the scripts, and CI fails if pinned
          inputs drift.
     
     Done means a version bump reproduces the data files from pins, the
     prompt and recorded review decisions, with write tests only for
     fields whose evidence is missing or changed.

## Open questions

- Which azurerm major does each `azure` major bridge, and do we support
  migrations that cross azurerm majors?

- Does the program's checked input come from preview JSON, or from a
  Check RPC call to the provider? Preview is simpler and already uses the
  user's program, but it means running preview before patching.
- Should Azure Native metadata come from the published provider
  repo or from extraction from the binary? It must match the pinned version
  exactly.
- How should a resource be matched when the program changes its name
  between runs? This matters for the rerun criterion in #140.
