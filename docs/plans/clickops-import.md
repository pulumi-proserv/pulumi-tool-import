# Plan: importing click-ops resources, pulumi-azure first

Supersedes the provider-strategies goal of
[azure-native-support.md](azure-native-support.md), which is done (#141,
#140, merged in #183). Parent issue: #128. Related: #63, #180, #182.

## Goal

A team has cloud resources built by hand (portal, CLI, scripts) and a Pulumi
program, usually built from components, that should own them. They have no
Terraform state, CloudFormation stack or ARM deployment to digest. The tool
takes them from the program's import skeleton to a clean, honest preview:

1. fill every import ID the program's inputs determine;
2. import;
3. correct the imported state (the patch-state step);
4. report what a clean preview still hides: values the cloud never returns,
   and settings no code declares.

Which live resources the program manages is decided by the user and the
agent writing it; the skills guide that review (step 3).

## Why pulumi-azure is the primary target

A side-by-side import of the same portal-built resources (#172) previewed:

| | pulumi-azure | azure-native |
|---|---|---|
| Fields differing after import | 10 | 186 |
| Replacements | 0 | 2 |

The bridged provider keeps imported resources quiet. Schema defaults,
Optional+Computed fields and azurerm's read code do the work the
azure-native patch rules had to rebuild from evidence. azure-native stays
supported; it is no longer on the critical path.

The cost of that quiet preview is that a setting the program leaves out is
silently kept, not managed. Step 4 makes that visible (#180).

## The source is the program

With no state to digest, the program is the source: `pulumi preview --json`
gives each resource's inputs and its dependencies on other resources, and
`pulumi preview --import-file` gives the skeleton to fill. The commands are
named after their source, like `resolve tf` and `resolve cfn`:

| Today | New name | Reads |
|---|---|---|
| `resolve import-file` | `resolve program` | import skeleton + preview JSON |
| `patch-state import-file` | `patch-state program` | imported state + preview JSON |

The old names stay as hidden aliases.

## Work

### 1. pulumi-azure import IDs from the program (#185, done)

A pulumi-azure import ID is the resource's ARM ID. For almost every type it
can be composed from inputs the program already sets.

- **Templates.** Generate, per pulumi-azure type, the ARM ID template of the
  azurerm resource it bridges, with named segments:
  `/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Network/virtualNetworks/{virtualNetworkName}/subnets/{subnetName}`.
  Source: the ID type each azurerm importer validates, and that ID type's
  `ID()` format and arguments, at the pinned azurerm revision
  (`importids/azure/v6/source.json`). The same scan already backs the
  azurerm evidence tool.
- **Segment values,** in order:
  1. the program input named for the segment (`resourceGroupName`,
     `virtualNetworkName`); the last segment comes from `name`;
  2. the ID of a resource the input depends on, or an input that already is
     an ARM ID, whose template is a prefix (a slot's `appServiceId`, a
     database's `serverId`);
  3. the ID of a Pulumi ancestor whose template is a prefix;
  4. `--subscription` / `$ARM_SUBSCRIPTION_ID` for `subscriptionId`.
- A type with no template, or a segment with no value, is reported by URN
  with the reason, and the entry is left for the user to fill. Filled
  entries are kept.
- Wire the bridged `azure` strategy into the program source for import IDs;
  `--azure-native-version` becomes optional.
- **Done when** the Azure e2e fixture's import file resolves with no
  hand-supplied IDs, and unit tests cover each segment rule.

### 2. Rename and document (done)

- `resolve program` / `patch-state program`, old names as hidden aliases.
- README and help text lead with pulumi-azure; azure-native is the second
  example.
- Skills: the migration and component-authoring skills describe the
  click-ops flow end to end.

### 3. Deciding what the program manages (skills, no command)

Which live resources the program should manage is a judgment about the
application: some resources the portal creates belong to the user and hold
real configuration (Application Insights, a managed identity, diagnostic
settings, firewall rules); others Azure creates and runs itself and can't be
managed on their own (a private endpoint's network interface, network
watchers, an AKS node resource group). The user and the agent writing the
program make that call, so it lives in the program-level
`pulumi-clickops-import` skill, not in the tool. That skill also holds the
click-ops flow that was in the component-authoring skill (provider choice,
import, patch-state, what a quiet preview hides):

- list what's live in scope: `az resource list` or Azure Resource Graph for
  a resource group or tag; for AWS, Resource Explorer, the Resource Groups
  Tagging API or AWS Config (each misses some resources);
- decide, for each resource, whether the program manages it, and record why
  the rest are left out;
- draft code for a resource to manage with `pulumi import --generate-code`
  and move it into the program or a component.

A `check coverage` command that compared the program with an inventory was
prototyped and dropped: the comparison is easy for an agent, and the tool
can't tell which differences matter. Its code is on commit 6861aad if drift
checking or exact pre-import matching is wanted later.

### 4. What a clean preview hides

- **Values the cloud never returns** (passwords, keys): reported per
  resource as config the operator must supply (#128); secret maps (#182).
- **Unmanaged settings:** Optional+Computed fields that hold a value the
  program doesn't declare (#180).
- **Permissions:** pulumi-azure reads web apps through `config/list`
  actions, which Azure's built-in Reader role lacks. Check access before
  import and say which action is missing.

### 5. AWS

Most AWS import IDs are generated by AWS (`vpc-…`) and can't be composed
from the program. AWS click-ops needs lookups by name or tag, or a
user-supplied map of resource to ID (#63). After pulumi-azure. The coverage
check in step 3 works for AWS after import.

## Out of scope

- Generating a program from live resources (`pulumi import
  --generate-code` already does this; the tool targets an existing program).
- Changing azure-native's patch evidence rules (#181).
