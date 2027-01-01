# Import mechanics

## Contents

- [Generate the import skeleton](#generate-the-import-skeleton)
- [Write mappings.yaml](#write-mappingsyaml)
- [Fill IDs with import-id-match](#fill-ids-with-import-id-match)
- [Import-file hygiene](#import-file-hygiene)
- [Multi-provider setup](#multi-provider-setup)
- [Run the import](#run-the-import)
- [Digest caveats](#digest-caveats)

## Generate the import skeleton

```bash
pulumi preview --import-file .import/imports.json
```

The skeleton's types and names come from your hand-authored program, so write the
program code for a node *before* generating its import entries.

## Write `mappings.yaml`

The mappings file is the only source of pairings. `resolve tf` and
`patch-state tf` never match by type or by similar names, so write one line for
every Terraform resource that the program declares:

```yaml
resources:
  # TF resource address → name the Pulumi program gives the resource
  "aws_s3_bucket.assets": "assets"
  "module.my_rds.aws_rds_cluster.aurora_cluster": "my_rds-cluster"
  # component/child, when two components have a child with the same name
  "module.certs[\"a\"].aws_iot_certificate.cert": "certs-a/cert"
  "module.certs[\"b\"].aws_iot_certificate.cert": "certs-b/cert"
```

- **Take each pairing from the source.** Compare the component's source with the
  Terraform module. Two resources having the same type is not evidence that they
  are the same resource.
- **Use the program's name, not the skeleton's.** Pulumi adds a type suffix to
  skeleton names that collide (`route` becomes `routeVpnConnectionRoute`, with
  `"logicalName": "route"`). Map to `route`; the resource types separate them,
  and the same line then works for `patch-state tf`.
- **Leave out resources with no TF equivalent.** If one exists in the cloud,
  look up the import ID format in the Pulumi registry and set the ID by hand
  (e.g. `RolePolicyAttachment` imports as `<role-name>/<policy-arn>`).
- **Don't map `random_password`.** Its state ID is `none`, and importing that
  records the password as `none`. Read the value from the stack secret that
  `digest tf` wrote instead.

## Fill IDs with `import-id-match`

```bash
pulumi plugin run import -- import-id-match \
  --digest .import/tf-digest.json \
  --import-file .import/imports.json \
  --mapping-file mappings.yaml \
  --out .import/imports-ready.json
```

The command fills placeholder IDs from the digest for the resources the mappings
name, lists every entry it left unfilled, translates TF import IDs into Pulumi format for many resource types
(S3 BucketObject, WAFv2, ECS, Lambda, IAM, …), and preserves `provider` fields
and the `nameTable` from the input file. The output is ready to import — no
post-processing.

Add a mapping for each unfilled entry, or remove the resource from the program,
until none are left. Common causes:

- **Type mismatch.** Use the current AWS provider major version and the
  non-`V2` types — TF `aws_s3_bucket` maps to `aws:s3/bucket:Bucket`, not
  `BucketV2`.
- **The program defines different resources than TF does.** Fix the program to
  match TF state exactly.
- **Missing resources.** If TF manages resources the program doesn't create, add
  them.
- **Unsupported import-ID format.** When an import fails with "resource does not
  exist", first treat it as a *wrong ID format*, not a missing resource: check
  the type's documented format (`pulumi package get-schema aws`, the `## Import`
  section). Composition uses the destination **Pulumi AWS major**: the modules
  `importids/aws/v6` and `importids/aws/v7` each own an embedded `formats.json`
  and `composers.go`. Tables are generated from the upstream revision recorded
  in that module's `source.json` via `make update-import-id-formats`. A conditional
  shape needs a composer in the matching major's module. `resolve tf` reports
  manual entries without a composer and missing/unsupported destination pins;
  it never substitutes another major's catalog. An explicit import entry
  `version` takes precedence over the digest's `aws@version` pin. If neither
  templates nor composers cover the type, set the ID by hand. The same message
  also appears when the type has no importer at all — see below. For azurerm
  workspaces the destination is the bridged `azure` package. Its catalog,
  `importids/azure/v6`, imports every azurerm type by its state `id`, keyed by
  the digest's `azure@version` pin. There is no v7 catalog while `azure` v7 is
  alpha. Entries for native packages get an `UNSUPPORTED:` line and keep their
  ID.
- **Non-importable types.** Some Terraform resource types declare no importer,
  so no ID can ever import them; the attempt fails with the same misleading
  "resource '<id>' does not exist". `digest tf` detects these by asking the
  provider directly and flags them `nonImportable`, and `resolve tf` leaves them
  out of the import file and records them in a `*.non-importable.json` sidecar.
  `patch-state tf --non-importable <sidecar>` then writes them into state; see
  [docs/non-importable-resources.md](../../../docs/non-importable-resources.md).
  Where an importable equivalent exists, prefer it — e.g. use
  `aws:iam/rolePolicyAttachment:RolePolicyAttachment` rather than
  `aws:iam/policyAttachment:PolicyAttachment`.

## Import-file hygiene

- **Keep `component: true` entries.** `pulumi import` needs them so children can
  resolve their `parent` through the `nameTable`; without them the import fails
  with `has no entry in 'nameTable'`. The components themselves are not imported
  as cloud resources.
- **Remove `command:local:Command` entries.** There is no physical resource to
  read.
- **Remove resources absent from the digest.** A resource that appears in the
  preview but has no digest entry (e.g. something TF declared but never applied)
  will be *created* on the first `pulumi up` rather than imported.

  > **Only remove an entry when the resource really doesn't exist yet.** Dropping
  > an entry for infrastructure that *does* exist converts an import into a
  > create, and that is safe only if the resource's Create tolerates a
  > pre-existing object. Association and toggle resources often don't:
  > `aws_vpn_gateway_route_propagation` retries only on `GatewayNotAttached` with
  > no "already enabled" path, and `aws_vpn_connection_route` surfaces the error
  > directly — so the first `pulumi up` dies partway through the stack. For
  > resources that exist but cannot be imported, write them into state instead of
  > letting them be created — `patch-state tf --non-importable` does this from
  > the sidecar `resolve tf` wrote.
- **Don't let components create resources TF doesn't manage.** If a component
  creates extra resources, put them behind a flag and disable it in the migration
  program.
- **Set config that gates conditional resource creation *before* importing.** If
  the program creates resources conditionally (`isImport ? undefined : new
  RandomPassword(...)`), set the flag first so those resources never enter the
  import file. Otherwise they import from TF state and then show as deletes,
  because the program no longer creates them. If that already happened, remove
  them with `pulumi state delete --force`.

## Multi-provider setup

When TF uses multiple provider aliases (e.g. `aws` and `aws.useast2`):

1. Create an explicit `aws.Provider` per region in the program.
2. Pass providers to components (`{ providers: [provider] }`) and bare resources
   (`{ provider: provider }`).
3. Set `s3UsEast1RegionalEndpoint: "legacy"` on the `us-east-1` provider to avoid
   S3 `PermanentRedirect` errors during import.
4. **Run `pulumi up --target <provider-urns>` BEFORE `pulumi import`.** Providers
   must already exist in state; providers created during the import cause S3
   operations to fail with 301 redirects.

## Run the import

Use the tool's `import` command at every stack size. It batches the file, puts
**all** `component: true` entries in every batch so parent references resolve,
and — when a batch does not fully land — re-imports that batch's resources
individually to identify exactly which import IDs are bad. A bare
`pulumi import` stops at the first bad ID and leaves a partial import whose
error does not say which resources landed.

```bash
# Print the plan and read every resource without importing. This needs cloud
# credentials, like the import (wrap in `pulumi env run <esc-env> --` for ESC)
pulumi plugin run import -- import \
  --file .import/imports-ready.json \
  --project-dir . --stack "<org>/<project>/<stack>" --dry-run

# Import (wrap in `pulumi env run <esc-env> --` if you use ESC for credentials)
pulumi plugin run import -- import \
  --file .import/imports-ready.json \
  --project-dir . --stack "<org>/<project>/<stack>" --batch-size 100
```

Pass `--stack` fully qualified: a bare stack name resolves against your
default org, which may not be the stack's org. The command always imports unprotected
and without code generation, so there is no `--protect=false` or
`--generate-code=false` to remember.

The run ends with a summary and, if anything failed, a table naming each failed
resource, the import ID attempted, and the error. Fix those IDs and re-run:
resources already in state are skipped automatically (`--no-resume` disables it).

Success is determined by reading stack state, not by the importer's exit status,
so neither the cosmetic `parse resource provider reference` message nor the
Automation API's spurious `failed to read generated code` error (which it returns
after a *successful* import whenever code generation is off) is mistaken for a
failure.

Then run `pulumi preview --diff` and classify what comes back — see
`diff-taxonomy.md` and `patch-state.md`.

`-tags` / `~tagsAll` diffs are expected: imported resources carry explicit `tags`
read from the cloud, while the program supplies them through `aws:defaultTags`.
Removing the explicit `tags` is a no-op because `tagsAll` still carries the same
values. To keep the initial diff small, seed `defaultTags` with the tag the old
tooling wrote (e.g. `createdBy: "TerraformCloud"`) and switch it to `"Pulumi"`
when you are ready — then call that out as the one intentional change.

## Digest caveats

- **The digest can contain embedded secrets** in *non-sensitive* TF attributes —
  a secret inside a larger string value (e.g. an API key in a CloudFormation
  `template_body`) is not redacted, because only TF-flagged sensitive attributes
  are. Always keep the digest inside the gitignored `.import/` directory.
- Data-source attributes (especially `template_body` from
  `aws_cloudformation_stack`) can be very large as well as secret-bearing.
