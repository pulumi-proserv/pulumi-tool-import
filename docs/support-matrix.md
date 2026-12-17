# Support matrix

pulumi-tool-import handles each resource with the strategy for its
destination Pulumi package. A strategy works from some sources and not
others. This page lists what each step does for each package and source.

`digest` and `import` don't depend on the destination package. `digest tf`
and `digest cfn` read the source. `import` runs `pulumi import` in batches for
any package.

## Import IDs (`resolve`)

| Package | Terraform (`resolve tf`) | CloudFormation (`resolve cfn`) | Program (`resolve program`) |
|---|---|---|---|
| `aws` | Catalog for the Pulumi major: `importids/aws/v6`, `importids/aws/v7` | Composed from the CloudFormation spec (`--provider classic`) | Unsupported |
| `azure` (azurerm) | Catalog `importids/azure/v6`. Every type imports by its state `id`. There is no v7 catalog | Not applicable | The ARM ID template generated from azurerm (1,009 types), filled from program inputs, the ARM IDs the resource refers to and the subscription |
| `aws-native` | Unsupported | Cloud Control IDs (`--provider native`) | Unsupported |
| `azure-native` | Unsupported | Not applicable | The type's ARM path from the provider metadata, filled from program inputs, an ARM ancestor's ID and the subscription |
| Any other package | The Terraform state ID is kept, silently. It is the import ID for most bridged providers | The digest's ID chain | Unsupported |

## Whether a type can be imported

| Package | How it is decided |
|---|---|
| Bridged (`aws`, `azure`, others) | `digest tf` asks the pinned Terraform provider for each type. Non-importable resources go to the `.non-importable.json` sidecar and are written into state by `patch-state tf --non-importable` |
| CloudFormation sources | `digest cfn` flags association and toggle types that have no import path |
| `azure-native` | The provider metadata: a HEAD read is unsupported, a POST read is unknown, and singleton and default-body types are importable, but deleting them only resets them. The strategy implements this, but no command reports it yet |

## State patching (`patch-state`)

| Package | Terraform (`patch-state tf`) | CloudFormation (`patch-state cfn`) | Program (`patch-state program`) |
|---|---|---|---|
| `aws` | Built-in field data, asset sentinels, Lambda code, raw-state deltas. Stack or file mode | Same field data, plus Lambda code download. File mode only | Built-in field data: fields Read never returns get the schema default; other program values and secrets are reported, not written |
| `azure` (azurerm) | Built-in field data. It covers only the fixture's types so far | Not applicable | As for `aws`, plus the web app access-restriction default action |
| `aws-native` | Unsupported | Unsupported | Unsupported |
| `azure-native` | Unsupported | Not applicable | Compared with the program's checked inputs from `pulumi preview --json`, using the built-in field data, spec classes and azurerm data. Inputs only |
| Any other package | Patched only for types the field data names. Otherwise counted as "No fields to patch" | Same as Terraform | Bridged: as for Terraform. Others: unsupported |

## Unmanaged settings (`audit unmanaged`)

| Package | What it does |
|---|---|
| `azure` (azurerm) | Lists Optional+Computed settings the program doesn't declare, from the provider's schema. Inline subnets, NSG rules and routes are skipped when the stack manages them as separate resources |
| `aws` | The same, skipping inline security group rules, network ACL rules and routes when the stack manages them as separate resources |
| Other bridged packages | The same check from the provider's schema. Inline blocks the stack manages as separate resources are listed, because no pairs are recorded for them |
| `azure-native`, `aws-native` and other non-bridged packages | Not checked: preview shows every live value the program leaves out |

## Unsupported resources and `--strict`

When a resource's package doesn't support a step for its source, `resolve`
and `patch-state` leave the resource as it is and print one line for it:

```
  UNSUPPORTED: azure-native:network:VirtualNetwork vnet: azure-native import IDs are not composed from Terraform state; the ID is left as is
  UNSUPPORTED: urn:pulumi:dev::p::gcp:storage/bucket:Bucket::b: gcp state patching not supported; state left as imported
```

The command still exits 0. Pass `--strict` to any `resolve` or
`patch-state` subcommand to make it exit non-zero instead, before it writes
the import file or the state. `resolve cfn` accepts the flag but never
reports a resource, because the digest's ID chain covers every package.

Provider resources (`pulumi:providers:*`) are never patched, so they aren't
reported.
