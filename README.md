# pulumi-tool-import

> **Pre-v1 software.** Interfaces, flags, and file formats may change between
> releases without a deprecation cycle. Pin the version you install, and read
> the [CHANGELOG](CHANGELOG.md) before upgrading.

`pulumi-tool-import` helps migrate existing infrastructure into Pulumi using the
native [`pulumi import`](https://www.pulumi.com/docs/iac/adopting-pulumi/import/)
workflow — analyzing the source, computing the import IDs Pulumi needs, and
patching imported state so `pulumi preview` comes back clean.

It works from three sources. Each resource is handled by a strategy for its
destination Pulumi package: the bridged `aws` and `azure` (azurerm)
providers, `aws-native` import IDs for CloudFormation stacks, and
`azure-native` from the program. Other packages get a one-line
"not supported" message instead of another provider's rules. The
[support matrix](docs/support-matrix.md) lists what each step does per
package and source.

- **Terraform / OpenTofu** — reads state + HCL configuration
- **AWS CDK / CloudFormation** — reads a deployed CloudFormation stack
- **The program** — for resources built by hand (portal, CLI, scripts) with
  no Terraform state or CloudFormation stack: a `pulumi preview
  --import-file` skeleton plus `pulumi preview --json` of the program that
  will own them. Azure only: pulumi-azure (`azure`), the recommended
  target, and `azure-native`

The commands form a pipeline:

```
digest (tf|cfn)  →  resolve (tf|cfn)  →  import  →  patch-state  →  zero-diff preview
                    resolve program                        patch-state program
```

The program source skips `digest`: the program and its preview supply
what the other sources take from a digest. `resolve import-file` and
`patch-state import-file`, the old names, still run and print the new one.

- **`digest`** — analyze the source (Terraform state/HCL, or a deployed
  CloudFormation stack) into an agent-safe JSON sidecar; auto-discovers secrets,
  and flags resource types that cannot be imported at all.
- **`resolve`** — fill a `pulumi preview --import-file` skeleton with the real
  import IDs, matching source resources to the Pulumi program; resources that
  cannot be imported are held back for state injection rather than emitted as
  entries that are guaranteed to fail.
- **`import`** — run the import in batches, isolating per-resource failures so one
  run reports every bad import ID.
- **`patch-state`** — patch imported state with field values the cloud API doesn't
  return (write-only fields, IaC-only defaults, asset sentinels) to eliminate
  post-import diffs.
- **`set-secrets`** — extract secret values from the source and set them as
  encrypted Pulumi config secrets.

## Intended use: with the migration skills

The tool is designed to be driven by the skills in [`skills/`](skills/): an AI
agent (e.g. Claude Code) loads the one matching the source —
[`pulumi-terraform-workspace-migration`](skills/pulumi-terraform-workspace-migration/SKILL.md)
for Terraform/OpenTofu,
[`cdk-to-pulumi-classic`](skills/cdk-to-pulumi-classic/SKILL.md) for
CDK/CloudFormation,
[`pulumi-clickops-import`](skills/pulumi-clickops-import/SKILL.md) for
resources built by hand (Azure portal, CLI) — and the skill orchestrates the pipeline while writing the
Pulumi program the migration lands on. Every command also runs standalone, and
the reference below documents each one for manual use.

For general migration guidance, see the
[official Pulumi migration docs](https://www.pulumi.com/docs/iac/guides/migration/migrating-to-pulumi/from-terraform/).

## Installation and invocation

Install the plugin from this repository's GitHub releases:

```bash
# latest release
pulumi plugin install tool import \
  --server github://api.github.com/pulumi-proserv/pulumi-tool-import

# a specific version
pulumi plugin install tool import v0.2.0 \
  --server github://api.github.com/pulumi-proserv/pulumi-tool-import
```

The `github://api.github.com/<owner>/<repo>` form matters: it tells Pulumi to
resolve the release asset through the GitHub API. A plain
`https://github.com/<owner>/<repo>` server is treated as a raw file host, and
the download 404s because release assets live under `/releases/download/<tag>/`.

Check what is installed with `pulumi plugin ls`, or:

```bash
pulumi plugin run import -- version
```

Every command runs through the Pulumi plugin runner:

```bash
pulumi plugin run import -- <command> [flags]

# e.g.
pulumi plugin run import -- digest tf --help
```

To build from source instead: `go build -o bin/pulumi-tool-import .` and call
the binary directly.

The plugin reads cloud credentials from the environment (for the AWS lookups in
`digest cfn` and `patch-state`). Wrap the command with `pulumi env run <esc-env> --`
if you source credentials from ESC.

> **Compatibility aliases.** The earlier flat commands `tf-digest` and
> `import-id-match` remain as hidden aliases of `digest tf` and `resolve tf` so
> existing scripts keep working. New usage should prefer the subcommand names.

## The migration pipeline

A typical Terraform/OpenTofu migration, run from the destination Pulumi project
directory. Initialize the project and stack first, configure the destination
providers, and supply cloud credentials. Set the paths below for your workspace.

```bash
STACK="my-org/myproject/dev"

# 1. Digest the source into an agent-safe sidecar (+ auto-set secrets)
pulumi plugin run import -- digest tf \
  --from ./terraform --state-file terraform.tfstate \
  --pulumi-project myproject --pulumi-stack dev \
  --project-dir . \
  --out /tmp/digest.json

# 2. Hand-author the Pulumi program from the digest, then generate its import skeleton
pulumi preview --stack "$STACK" --import-file import.json

# 3. Write mappings.yaml for the program, then fill the skeleton's import IDs
pulumi plugin run import -- resolve tf \
  --digest /tmp/digest.json --import-file import.json \
  --mapping-file mappings.yaml --out imports-ready.json

# 4. Inspect, check that every resource can be read, and run the batched import
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack "$STACK" --dry-run
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack "$STACK" --check
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack "$STACK"

# 5. Patch the stack directly; the tool backs up, imports, and verifies the result
pulumi plugin run import -- patch-state tf \
  --project-dir . --stack "$STACK" \
  --digest /tmp/digest.json \
  --mapping-file mappings.yaml --config-dir ./terraform \
  --backup-dir .import/backups

# 6. Inspect remaining differences; completion requires a clean full preview
pulumi preview --stack "$STACK" --diff

# 7. Once preview is clean: list live settings the program leaves unmanaged.
#    Declare the ones that matter, then re-run steps 6 and 7.
pulumi stack export --stack "$STACK" > state.json
pulumi preview --stack "$STACK" --json --show-sames > preview.json
pulumi plugin run import -- audit unmanaged --state state.json --preview-json preview.json
```

Step 7 is read-only and needs only the program and the stack, so rerun it
after changing the program; `patch-state` doesn't need to run again.

`--stack` selects a backend stack; use its fully qualified `org/project/stack`
name. The digest's `--pulumi-project` and `--pulumi-stack` construct URNs and take
the project and short stack name separately. Automatic secret setup also uses
that short stack name, so ensure it resolves to the intended organization; use
`--skip-secrets` and explicit secret setup if necessary.

If `resolve tf` emits `imports-ready.non-importable.json`, add
`--non-importable imports-ready.non-importable.json` to step 5. Stack mode obtains
the preview needed for injection itself. Successful patch verification means no
new preview operations and unchanged injected resources, not necessarily zero
remaining differences; inspect the final preview. Backups contain decrypted
secrets and should not be committed.

For CloudFormation, use `digest cfn` / `resolve cfn` in steps 1 and 3 and the same
batched import command. **`patch-state cfn` still requires explicit state export,
file patching, state import, and preview**; see the examples below. Terraform's
direct-stack mode does not apply to CFN.

---

## `digest tf`

Digests Terraform configuration and state into a `tf-digest.json` sidecar that
describes Terraform module instances, their interfaces (inputs/outputs), and the
Pulumi URNs of the resources belonging to each module instance. This is the
agent-safe artifact the rest of the pipeline reads instead of raw state.

State can come from a local file (`--state-file`) or a TFC-compatible remote
backend (`--hostname`, `--organization`, `--workspace`, `--token-env`) —
Pulumi Cloud's Terraform backend, Terraform Cloud/Enterprise, or Scalr.

```bash
# From a local state file
pulumi plugin run import -- digest tf \
  --from ./terraform \
  --state-file terraform.tfstate \
  --out /tmp/tf-digest.json \
  --pulumi-project myproject --pulumi-stack dev

# From Terraform Cloud (or any TFC-compatible remote). The token can be the
# one `terraform login` stores; workspace variables are fetched too.
pulumi plugin run import -- digest tf \
  --from ./terraform \
  --hostname app.terraform.io --organization my-org \
  --workspace my-workspace-dev --token-env TFC_TOKEN \
  --out /tmp/tf-digest.json \
  --pulumi-project myproject --pulumi-stack dev

# From Pulumi Cloud's Terraform backend (tf.pulumi.com). The organization is
# the Pulumi organization and the workspace is the `<project>_<stack>` name
# from the `cloud { workspaces { name } }` block; a Pulumi access token works
# as the API token.
pulumi plugin run import -- digest tf \
  --from ./terraform \
  --hostname tf.pulumi.com --organization my-pulumi-org \
  --workspace myproject_dev --token-env PULUMI_ACCESS_TOKEN \
  --out /tmp/tf-digest.json \
  --pulumi-project myproject --pulumi-stack dev
```

Pulumi Cloud's backend does not serve workspace variables, so the digest
warns and continues with local `*.tfvars` only.

On Scalr, `--organization` is the environment ID (`env-…`), and the digest
fetches environment-scoped variables as well as the workspace's own through
Scalr's native API.

Key flags: `--from` (Terraform root), `--state-file` or the `--hostname/--organization/--workspace/--token-env`
remote set, `--out`, `--pulumi-project`/`--pulumi-stack` (for URN generation),
`--project-dir` and `--skip-secrets` (secret handling, below),
`--skip-import-check` (import support, below).

**Import support.** Some Terraform resource types declare no importer, so no ID
can ever import them — `pulumi import` fails on them with a misleading
`resource '<id>' does not exist`. The digest detects these by asking the
provider directly and marks them `"nonImportable": true`, so `resolve tf` can
leave them out of the import file. This loads the Terraform provider named in
`.terraform.lock.hcl`; pass `--skip-import-check` to skip it (no provider
download, and non-importable types go undetected). See
[docs/non-importable-resources.md](docs/non-importable-resources.md).

**Secrets.** Sensitive attributes are discovered and set as encrypted Pulumi
stack-config secrets in `--project-dir`; pass `--skip-secrets` to leave them out.
Because a digest can still embed sensitive values in non-sensitive string fields,
treat the digest as sensitive and `.gitignore` it.

## `digest cfn`

Digests a deployed CloudFormation stack into an agent-safe digest JSON. The
**deployed stack is the source of truth** — the digest reads the live template
(`GetTemplate`) plus stack resources, resolving intrinsics (`Ref`, `Fn::GetAtt`,
`Fn::ImportValue`, `Fn::Join`) against the account, and pre-resolves import IDs
for the resource types that require a live AWS lookup.

```bash
pulumi plugin run import -- digest cfn \
  --stack-name my-service-dev \
  --region us-east-1 \
  --out /tmp/cfn-digest.json \
  --pulumi-project myproject --pulumi-stack dev
```

Key flags: `--stack-name`, `--region`, `--out`, `--pulumi-project`/`--pulumi-stack`
+ `--project-dir` (secret extraction), `--skip-secrets`.

**Secrets.** By default, sensitive inline property values (e.g. SecretsManager
`SecretString`, RDS `MasterUserPassword`) are discovered, redacted from the
digest, and set as encrypted stack-config secrets — this requires `--pulumi-stack`
and `--pulumi-project`. With `--skip-secrets` the values stay in the digest as
plaintext, so `.gitignore` it.

## `resolve tf`

Matches Terraform resources from a `tf-digest.json` to the entries in a Pulumi
import file (from `pulumi preview --import-file`) and fills in the placeholder
import IDs.

```bash
pulumi plugin run import -- resolve tf \
  --digest /tmp/tf-digest.json \
  --import-file import.json \
  --mapping-file mappings.yaml \
  --out imports-ready.json
```

**Matching.** An entry is filled only when the mappings file pairs it with a
Terraform resource. Nothing is matched by type or by similar names, because a
wrong pairing imports the wrong resource without an error. Entries no mapping
names keep their placeholder and are listed.

Composite/derived import IDs (e.g. Lambda Permission `FunctionName/StatementId`,
Route53 records, security-group rules) are composed from the digest's attributes
via a shared resolver core.

**Import-ID catalogs.** `resolve tf` selects a catalog per bridged package:
`aws` (below) and `azure`, whose `importids/azure/v6` catalog imports every
azurerm type by its state `id`. For `aws`, it selects by the **Pulumi AWS
provider major**, preferring an import entry's `version` and otherwise using
the digest's resolved `aws@version` pin. The separate Go modules
`importids/aws/v6` and `importids/aws/v7` each embed their generated table and
own their custom composers. They currently target Pulumi AWS **v6.83.4**
(Terraform AWS v5.100.0) and **v7.51.1** (Terraform AWS v6.69.1).

Missing, dynamic, conflicting, or unsupported destination pins produce a
diagnostic and leave the affected AWS IDs untouched; there is no cross-major
fallback. Test-derived manual entries without a composer report the documented
import form. `--import-id-formats <file>` overrides the table for its declared
`pulumiVersion` major, retaining that module's composers; tables from a different
major are rejected for the affected entries. The file must declare `provider`,
`pulumiVersion`, and upstream `version`.

The scraper handles the provider's verified cross-region attribute-join helpers
and literal separator constants. Distinct proven templates are preserved as
manual alternatives with source evidence; an explicit composer chooses the
format. EventBridge targets use the default-bus or bus-qualified form accordingly.

Each major retains its latest generated snapshot, not every historical minor.
A newer destination release produces a staleness warning. Same-major selection
does not prove all historical minor versions share identical import semantics.
See [catalog maintenance](importids/README.md) for generation, compatibility tests,
and independent module releases.

**Mappings** are passed with `--mapping-file`, one line per resource, and
`patch-state tf` reads the same file:

```yaml
resources:
  # Terraform address: Pulumi resource name
  "aws_s3_bucket.my_bucket": "my_bucket"
  # component/child, when several resources share a name
  "module.certs[\"a\"].aws_iot_certificate.cert": "certs-a/cert"
```

The value is the name the program gives the resource. Pulumi renames entries in
the import file that share a name; map the program's name, so that the same line
works for `patch-state tf`. Resources of different types can share a name
without the component prefix. A value that still names several resources is an
error, and so are two addresses mapped to the same resource.

**Non-importable resources.** Resources the digest marked `nonImportable` are
left out of the import file — an entry for them is guaranteed to fail — and
written instead to a sidecar beside `--out` (`imports-ready.non-importable.json`)
with the import ID and Terraform attributes needed to put them into state
directly. Do **not** simply let them be created: they already exist, and for
association and toggle resources a create against a pre-existing object fails
partway through the stack. See
[docs/non-importable-resources.md](docs/non-importable-resources.md).

## `resolve cfn`

Fills a Pulumi import skeleton from a `cfn-digest.json`, matching each entry to a
CFN resource by logical ID and composing the import ID via the same shared
resolver core `resolve tf` uses.

```bash
pulumi plugin run import -- resolve cfn \
  --digest /tmp/cfn-digest.json \
  --import-file import.json \
  --provider classic \
  --out imports-ready.json
```

Key flags: `--digest`, `--import-file`, `--out`, `--mapping-file` (optional YAML
map of import-entry name → CFN logical ID), and `--provider`:

- **`classic`** (default) — emit `aws` (aws-classic) import IDs everywhere.
- **`native`** — emit `aws-native` (Cloud Control) import IDs, scoped to the API
  Gateway resource family where classic explodes and the Cloud Control
  identifier-order quirks matter.

Some CFN resource types have no import path at all in the provider (pure
association/toggle resources). Those are surfaced rather than emitted as
guaranteed-to-fail entries.

## `resolve program` (Azure)

Fills missing Azure import IDs in a Pulumi import file from the program that
will own the resources, for resources built by hand with no Terraform state
or CloudFormation stack. An Azure import ID is the resource's ARM ID, which
the program's inputs determine. Each ID fills the type's ARM ID template
from:

1. the program's inputs (taken from a preview of the same program);
2. the ARM IDs the resource refers to: an input that is an ARM ID (a slot's
   `appServiceId`, a database's `serverId`), the resolved ID of an entry an
   input depends on (a component's subnet and its sibling VNet, whose name
   is still unknown), or a Pulumi ancestor's ID;
3. the subscription.

| Package | Templates |
|---|---|
| `azure` (pulumi-azure) | Built in, from the azurerm release pulumi-azure bridges (`pkg/zz_azure_arm_ids.go`, `make update-azure-arm-ids`) |
| `azure-native` | The provider's ARM path templates, extracted from the installed plugin for the exact version and cached; nothing is downloaded |

Provider entries carry inputs, not IDs, and are left alone. Entries for
other packages are reported as unsupported and left without an ID, as are
types without a template; an entry whose template can't be filled is
reported with the segment and input that has no value.

Create the program's explicit providers before generating the import file,
as with any migration. The import then refers to them through `nameTable`
instead of creating them without their inputs:

```bash
pulumi preview --json > preview.json
pulumi up --target "<provider URN>" --yes   # one --target per explicit provider
pulumi preview --import-file import.json
pulumi plugin run import -- resolve program \
  --import-file import.json --preview-json preview.json \
  --subscription "$ARM_SUBSCRIPTION_ID" -o imports-ready.json
```

`--subscription` defaults to `$ARM_SUBSCRIPTION_ID`. For azure-native
entries, pass `--azure-native-version`; an entry's own `version` wins.

## Unsupported resources and `--strict`

Every `resolve` and `patch-state` subcommand prints an `UNSUPPORTED:` line
for each resource whose package doesn't support that step for its source,
leaves the resource as it is, and exits 0. With `--strict` it exits
non-zero instead, before writing anything. See the
[support matrix](docs/support-matrix.md).

## `import`

Imports the resources in a prepared import file in **batches**, and reports every
resource that failed — instead of aborting the whole run on the first bad ID.
Use this command for Terraform and CloudFormation migrations at every stack size.

```bash
# Inspect the plan without importing
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack my-org/myproject/dev --dry-run

# Check that every resource can be read, without importing
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack my-org/myproject/dev --check

# Import, 50 resources per batch
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack my-org/myproject/dev --batch-size 50
```

`--check` runs `pulumi import --preview-only` in batches: the provider reads
each resource as the real import would, and nothing is written. It lists the
resources whose read fails, with the missing permission when the cloud's
error names one (Azure `AuthorizationFailed`, AWS `not authorized to
perform`), so a read-only identity's gaps show up before import. For
example, pulumi-azure reads a web app through
`Microsoft.Web/sites/config/list/action`, which Azure's built-in Reader role
doesn't include. An error that names no resource, such as invalid
credentials, is reported once for its batch.

A single malformed import ID fails a whole `pulumi import` deployment, but
already-succeeded steps are committed to state and not rolled back. When a batch
doesn't fully land, this command re-imports the batch's missing resources one at a
time to identify exactly which failed, records them, and carries on — so one run
surfaces every bad import ID. Success is determined by reading stack state
afterward, not the importer's exit status; resources already in state are skipped,
so a run can be repeated after fixing IDs (`--no-resume` disables this). Resources
are always imported unprotected and without code generation.

Use a fully qualified `--stack org/project/stack` to avoid resolving a bare stack
name against the wrong default organization. Batch size controls how the import
is grouped; it does not determine whether to use this command.

Key flags: `--file`, `--project-dir`, `--stack`, `--batch-size` (default 100),
`--dry-run`, `--check`, `--no-resume`.

## `patch-state tf` / `patch-state cfn`

Patches imported Pulumi state with field values that the cloud API doesn't return
on import — write-only fields, IaC-only defaults, and asset sentinels — to reduce
post-import diffs. The two variants have different execution modes:

| Command | Mode | State handling and verification |
|---|---|---|
| `patch-state tf` without `--state` | Direct stack (recommended for a runnable program) | Requires `--project-dir` and `--stack`; exports and backs up state, patches/imports it, compares previews, and attempts to restore the backup if verification fails. |
| `patch-state tf --state ... --out ...` | File | Writes a patched file; manually import it and run a preview. |
| `patch-state cfn --state ... --out ...` | File only | Requires export, patch, import, and manual preview. `--project-dir`/`--stack` only enable reading config secrets. |

**Manual state export/import is unnecessary for Terraform stack mode.** It needs
a runnable program and credentials for the verification previews. It does not run
`pulumi up` to apply infrastructure changes. Verification can succeed while
pre-existing diffs remain; a clean final preview is a separate completion gate.

Both variants use the **built-in field data**
([`pkg/aws_fields_data.go`](./pkg/aws_fields_data.go), and
[`pkg/zz_azure_fields.go`](./pkg/zz_azure_fields.go) for azurerm migrations)
that lists, per resource type, which fields are not returned by the cloud API
and how to fill them. For each matching resource with a nil input, the value
comes from (1) the digest's per-resource attribute, else (2) the field data's
default.
Falsy-default suppression (keyed on provider version) avoids re-introducing
phantom diffs on newer providers.

```bash
# Terraform: operate directly on the destination stack
pulumi plugin run import -- patch-state tf \
  --project-dir . --stack my-org/myproject/dev \
  --digest /tmp/tf-digest.json \
  --mapping-file mappings.yaml --config-dir ./terraform \
  --backup-dir .import/backups

# CloudFormation: file mode is required
pulumi stack export --stack my-org/myproject/dev --show-secrets > state.json
pulumi plugin run import -- patch-state cfn \
  --state state.json --digest /tmp/cfn-digest.json \
  --project-dir . --stack my-org/myproject/dev \
  --region us-east-1 --artifacts-dir ./artifacts \
  --out patched-state.json
pulumi stack import --stack my-org/myproject/dev --file patched-state.json
pulumi preview --stack my-org/myproject/dev --diff
```

For Terraform file mode, export with `--show-secrets`, then add
`--state state.json --out patched-state.json` to the Terraform command above and
omit `--backup-dir`. Import and preview the resulting file manually, as in the CFN
example. Keep `--project-dir`/`--stack` when config secrets are needed. Plaintext
exports, patched files, and stack-mode backups contain secrets.

In Terraform stack mode, optional `--out patched-state.json` saves a copy **after
verification**; it does not switch to file mode or require a second state import.

`patch-state cfn` additionally downloads deployed **Lambda code** zips for
functions present in the migrated state into `--artifacts-dir`, referencing them
as local `FileArchive`s so preview is clean without embedding CDK build artifacts.

Both can read secret config values from a stack (`--project-dir` + `--stack`) to
resolve sensitive values redacted from the digest.

`--fields` replaces the built-in data with a JSON fields file, or with every
`<package>-import-diff-fields.json` in a directory. Use it to try new field
data without rebuilding; `go run ./internal/tools/fielddata export --kind aws`
prints the built-in data as a starting point.

## `patch-state program` (pulumi-azure and azure-native)

Compares each imported resource with the program's checked inputs from
`pulumi preview --json` and corrects its stored state, so preview shows only
differences that would change the cloud.

### pulumi-azure and other bridged packages

For Terraform-bridged resources (pulumi-azure, aws), the built-in field
data lists the fields the provider's Read never returns, such as a SQL
server's `administratorLoginPassword` and
`administratorLoginPasswordWoVersion`. Nothing can check a program value
for these fields against the cloud, so:

- where the program leaves the field out, or sets the schema default, the
  schema default is written;
- any other program value, and every secret, is **reported and left
  unset**. The preview then shows an update for the field, and `up` sends
  the program's value. Supply the current value, and the update re-sets it
  in the cloud, or rotate it on purpose. Writing the program's value into
  state would hide a wrong value: state and the cloud would disagree, and
  nothing would show it.

Values preview could not resolve are skipped. Every field Read does return
keeps the cloud's value.

pulumi-azure web apps and slots get the access-restriction default action
Azure enforces when it returns none. Read stores that null as `""`, and the
schema default is `Allow`. Azure enforces `Allow` while the site has no
access rules and `Deny` once it has one: it appends a catch-all rule that
azurerm drops from state. A write test confirmed this from outside, with 200
vs 403. patch-state writes the enforced action into state. A `Deny` is
reported, because pulumi-azure's default would open the site; declare `Deny`
in the program to keep it closed. When scm uses the main site's rules, its
default action is left as imported and reported.

### azure-native

Azure Native import copies the whole GET response into inputs, so the
imported inputs differ from what the program sets. This command compares each
imported resource with the program's checked inputs from
`pulumi preview --json` and corrects its stored inputs:

- **add**: a program value the import lacks that equals the schema
  default, the live output, or what field data says Azure's absence means;
- **drop**: an import-only field the provider re-reads
  (`maintainSubResourceIfUnset`), that field data marks `omit_safe`, that
  the REST API spec marks read-only, or that holds exactly
  what Azure derives from the resource's ARM ID: its `name`, its `type`, or
  an array element's `id`, `name` and `type` when the element's ID is a
  child of the resource's. A `name` that is the resource's own path input is
  never dropped. Also dropped: a web app's catch-all access rule that Azure
  appends to `ipSecurityRestrictions` or `scmIpSecurityRestrictions`
  ("Deny all" or "Allow all", `Any`, priority 2147483647) when it matches
  Azure's rule exactly, since an update that leaves it out keeps it;
- **report**: every other import-only field, every map (`tags`) the
  program would replace, and fields the spec marks create-only. These stay
  in state for preview to show. When one program change would clear a
  difference by matching Azure, the report prints it as `fix:` and lists
  it again under "Program changes" at the end. That covers missing tag
  keys, create-only values, and fields that field data says Azure changes
  when omitted. Unverified fields and imported array elements get no fix,
  because nothing shows they need one. An unverified field that a
  pulumi-azure import would not record is labelled so in its reason (see
  [docs/azure-native-azurerm-fields.md](./docs/azure-native-azurerm-fields.md)),
  which makes it a good write-test candidate; it is not dropped. A map such as `tags` is sent whole,
  so an `up` deletes any key the program leaves out, for example the
  `hidden-link` tags the Azure portal adds. Declare those keys in the
  program. Keep `ignoreChanges` as a last resort for values the program
  can't declare, with a comment saying why: it hides what the program
  manages.

Object arrays are compared element by element. Elements pair by `name`, else
`id`, else position, and the report names them that way:
`subnets[name=app].privateEndpointNetworkPolicies`,
`serviceEndpoints[0].provisioningState`. Outputs are never changed.
Components get the program inputs that import doesn't record. So does an
explicit provider that `pulumi import` created rather than one upped
beforehand (see `resolve program`). The
provider version comes from the state's provider resource, from
`inputs.version` or a `default_3_27_0`-style name.

```bash
pulumi stack export > state.json
pulumi preview --json --show-sames > preview.json
pulumi plugin run import -- patch-state program \
  --state state.json --preview-json preview.json \
  -o patched-state.json
pulumi stack import --file patched-state.json
pulumi preview --diff

# Once preview is clean, list the live settings the program leaves unmanaged
pulumi stack export > state.json
pulumi preview --json --show-sames > preview.json
pulumi plugin run import -- audit unmanaged --state state.json --preview-json preview.json
```

Pass `--show-sames` to the preview: without it, `pulumi preview --json` leaves
out unchanged resources, and they are not compared.

`--dry-run` prints the report without writing state.

### Lambda archive reconciliation

`FileArchive` and `AssetArchive` are both Pulumi representations; Terraform's
`filename` is a path, not an `AssetArchive`. For a ZIP selected as a `FileArchive`,
patching preserves its bytes instead of unpacking entries into text assets.

In Terraform stack mode, a matching preview goal can select the program's archive
path over the digest's old build path. File mode can supply `--preview-json` and
`--project-dir` for the same selection. The selected ZIP is checked against the
imported Lambda `codeSha256` when available; a readable but mismatching ZIP is
rejected. A verified archive can repair already-populated stale inputs/outputs,
not just missing values. Missing hash evidence is reported as unverified and does
not authorize overwriting a conflicting archive.

Unavailable local archives can be recovered from Lambda into durable storage
under `<config-dir>/.pulumi-import-artifacts/`; CFN uses `--artifacts-dir`.
Downloads are checked against `GetFunction`'s checksum before replacing a file.
The tool prints recovered paths, but does not edit the program to reference them
or deploy application code. Local-file checks use the imported snapshot's hash,
so keep that snapshot current.

See the [step-by-step archive walkthrough](docs/archive-reconciliation.md#walkthrough-what-the-patcher-does)
for artifact selection, verification, repair, output/delta handling, and rollback
limits, and [worked examples drawn from the tests](docs/archive-reconciliation-examples.md)
for each scenario's code/state inputs and expected result. Directory and embedded-archive equivalence remain separate feasibility
investigations; a successful non-regression check is not a guarantee of a clean
final preview.

### Non-importable state injection

`patch-state tf` additionally takes `--non-importable <sidecar>`, the
`*.non-importable.json` `resolve tf` writes, and injects those resources
directly into state. Injection needs a preview to source each resource's URN,
parent, provider and dependencies from: pass one with `--preview-json` (file
mode), or omit `--state` and pass `--project-dir`/`--stack` instead, in
which case the command operates on the stack directly — exporting, backing up,
patching, injecting, importing and verifying with its own previews
(`--preview-json` is rejected in this mode). The stack-mode backup contains
decrypted secrets; `--backup-dir` controls where it's written. See
[docs/non-importable-resources.md](docs/non-importable-resources.md) for both
modes' full command lines and the verification rules.

## `set-secrets`

Extracts specific secret values from Terraform state and sets them as encrypted
Pulumi config secrets — so an agent can orchestrate secret migration without ever
seeing the values. The stack is initialized automatically if it doesn't exist.

```bash
pulumi plugin run import -- set-secrets \
  --state-file terraform.tfstate \
  --project-dir ./pulumi --stack my-org/myproject/prod \
  --map 'dbPassword=aws_ssm_parameter.db_password:value' \
  --map 'apiKey=aws_secretsmanager_secret_version.api_key:secret_string'
```

`--map configKey=terraform.address:attribute` is repeatable.

## `audit unmanaged`

The last step of the pipeline, for any source (Terraform, CloudFormation or
the program): run it once preview is clean, and again after changing the
program.

Lists the settings on imported resources that have a value in the cloud
but not in the program. In Terraform-bridged providers (supported:
pulumi-azure and aws), the program can leave out an Optional+Computed
field, and preview then shows no difference for it, whatever its value. Nothing manages such a setting: a change made outside
Pulumi never shows. Declare the ones that matter with their current value.

```bash
pulumi stack export > state.json
pulumi preview --json --show-sames > preview.json
pulumi plugin run import -- audit unmanaged --state state.json --preview-json preview.json
```

```
urn:pulumi:dev::app::azure:appservice/linuxWebApp:LinuxWebApp::web
  unmanaged  keyVaultReferenceIdentityId = "/subscriptions/…/userAssignedIdentities/id"
  unmanaged  siteConfig.workerCount = 3
  (4 more left out at the schema default)
```

Fields left out at their default are only counted, since preview would
show a change to them. The command is read-only. The
[support matrix](docs/support-matrix.md#unmanaged-settings-audit-unmanaged)
lists what each provider supports.

- `--fail-on-unmanaged`: exit non-zero if anything is listed.
- `--json <file>`: also write the report as JSON.
- `--strict`: exit non-zero if a resource can't be checked.

## `show-state` (debug)

Loads Terraform/OpenTofu state (via `tofu show -json`) and pretty-prints it as
JSON — a convenience for inspecting what the tool sees.

```bash
pulumi plugin run import -- show-state --state-file terraform.tfstate
pulumi plugin run import -- show-state --project-dir ./terraform --workspace dev
```

---

## Security note

Digests and state exports frequently contain secrets, and a digest may embed
sensitive values inside otherwise non-sensitive string fields. Treat generated
artifacts (`tf-digest.json`, `cfn-digest.json`, exported state) as sensitive and
`.gitignore` them. See [`SECURITY.md`](./SECURITY.md) to report vulnerabilities.

## Contributing

See [`CONTRIBUTING.md`](./CONTRIBUTING.md). Run `make check` (fmt-check + vet + lint)
before opening a PR.
