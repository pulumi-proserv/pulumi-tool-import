---
name: pulumi-clickops-import
description: Bring cloud resources built by hand (Azure portal, CLI, scripts) under a hand-authored Pulumi program when there is no Terraform state, CloudFormation stack or ARM deployment to migrate from, and drive the import to an honest zero-diff preview. Covers deciding with the user which live resources the program should manage, choosing pulumi-azure over azure-native for imports, filling import IDs from the program with `resolve program`, importing, correcting imported state with `patch-state program`, the program changes its reports call for, and what a quiet preview still hides. Use when adopting portal-built or otherwise hand-built Azure resources into Pulumi. Companion skill - pulumi-component-authoring, for the components the program uses.
---

# Click-ops resources → Pulumi program

Brings resources built by hand under a Pulumi program that you write, and
imports them so the first preview shows only real differences.

**Core principle:** the program is the source. With no Terraform or
CloudFormation state, the program's inputs say what each resource is, and
pulumi-tool-import builds import IDs and corrects imported state from them.
The tool doesn't decide what the program should contain; you and the user do.

## 1. Decide what the program manages

List what's live in scope and go through it with the user before writing
code:

```bash
az resource list -g <resource-group> -o table
# or, for a tag across resource groups, Azure Resource Graph:
az graph query -q "resources | where tags.app == 'web' | project id, type, name"
```

These lists leave out child resources (subnets, a database's TDE setting) and
the resource group itself; the program declares those too.

- **Manage** resources the portal created for the user that hold
  configuration: Application Insights and Log Analytics workspaces from the
  web app wizard, managed identities, diagnostic settings, a private
  endpoint's DNS zone group, firewall rules. Left out, they stay unmanaged,
  and a rebuild in a new environment loses them.
- **Leave out** resources Azure creates and runs itself, which can't be
  managed on their own: a private endpoint's network interface, network
  watchers, an AKS cluster's node resource group.
- **Record** what's left out and why (a short list in the program's README is
  enough), so the next reviewer doesn't redo the analysis.

To draft code for a resource you don't know how to express, run
`pulumi import --generate-code` for it in a scratch stack and move the result
into the program or a component.

## 2. Choose the provider: prefer pulumi-azure

Write the program against `@pulumi/azure` (the bridged provider) unless a
resource needs something only azure-native has. Imported pulumi-azure
resources preview far quieter: the provider's schema defaults,
Optional+Computed fields and azurerm's read code keep a resource quiet when
the program leaves a field out. azure-native copies every field Azure returns
into the resource's inputs, so each one the program omits is a potential
difference.

Before settling on pulumi-azure, check:

- **Permissions.** Reading a web app calls `config/list` actions, which
  Azure's built-in Reader role lacks, so import and refresh fail with a 403
  for a read-only identity. Grant `Microsoft.Web/sites/config/list/action`
  (and the slot equivalent); `import --dry-run` (step 3) finds any other
  missing action before import. Set `azure:resourceProviderRegistrations: none`
  where the identity can't register resource providers.
- **Defaults that differ from Azure's.** Where the program leaves these out,
  the preview shows an update, and an `up` changes the live resource. Declare
  the live value:
  - web apps: basic-auth publishing (`ftpPublishBasicAuthenticationEnabled`,
    `webdeployPublishBasicAuthenticationEnabled`) is `false` on new sites,
    `clientAffinityEnabled` is `true`, and in `siteConfig` `alwaysOn` is
    `false` on Basic plans and `ftpsState` is `FtpsOnly`;
  - subnets: `defaultOutboundAccessEnabled` is `false` on new subnets.

  pulumi-azure's defaults are the opposite for each.
- **Settings azurerm can't express.** The web app `kind`, service endpoint
  `locations` and the private DNS zone config name have no inputs. Each
  azurerm release pins one API version per service, often older than
  azure-native's default, so newer settings may be missing (for example
  `outboundVnetRouting` on web apps, where azurerm offers
  `vnetRouteAllEnabled`). Use azure-native for a resource that needs one.

## 3. Import

```bash
pulumi preview --json > preview.json               # the program's inputs
pulumi preview --import-file import.json           # the import skeleton
pulumi plugin run import -- resolve program \
  --import-file import.json --preview-json preview.json -o imports-ready.json
pulumi plugin run import -- import \
  --file imports-ready.json --project-dir . --stack <stack> --dry-run
pulumi import --file imports-ready.json --yes --generate-code=false
```

`import --dry-run` reads every resource as the import will, without importing.
If a read fails, it names the resource, and the missing permission when the
cloud's error gives one. Fix those before importing.

`resolve program` builds each ARM ID from the program's inputs (`name`,
`resourceGroupName`, parent IDs such as a slot's `appServiceId`), the IDs of
resources it depends on, and the subscription (`--subscription` or
`$ARM_SUBSCRIPTION_ID`). An entry it can't fill is reported with the input it
needed: set that input to the resource's real name, or put the ID in the
file. Create the program's explicit providers first
(`pulumi up --target <provider URN>`), so the import refers to them.

## 4. Correct the imported state

```bash
pulumi stack export > state.json
pulumi preview --json --show-sames > preview.json
pulumi plugin run import -- patch-state program \
  --state state.json --preview-json preview.json -o patched.json
pulumi stack import --file patched.json
pulumi preview --diff
```

`patch-state program` fills fields the cloud never returns from the program's
inputs, and for azure-native drops import-only fields only where there is
evidence Azure keeps them. What it can't settle it reports, with a `fix:`
where one program change would clear it. Make those changes in the program:

- **Tags.** azure-native sends `tags` whole, so an `up` deletes any tag the
  program leaves out, such as the `hidden-link: …` tags the portal adds to
  link a web app to Application Insights. Declare them.
- **Create-only and path values.** Values such as a TDE or auditing policy
  name (`Current`, `Default`) must match Azure's case exactly, or the
  resource is replaced.
- **Values Azure never returns**, such as a SQL administrator password. The
  tool reports them (`the cloud never returns this field`) and leaves them
  out of state, because nothing can check the program's value against
  Azure. The preview shows an update for each, and `up` sends the program's
  value to Azure. Ask the user which they want:
  - supply the current value (secrets in stack config or an ESC
    environment), so the update re-sets what Azure already has;
  - rotate it on purpose, after checking what else uses it;
  - or manage it outside Pulumi (for example in Key Vault) and leave it out
    of the program.

  Don't copy the value into state to quiet the preview: if it's wrong,
  state and Azure disagree, and nothing shows it.
- Use `ignoreChanges` only for a value the program can't declare, scoped to
  that key and with a comment saying why: it hides what the program manages.

Pass `--strict` to make resources the tool can't handle an error instead of
an `UNSUPPORTED:` line.

## 5. What a quiet preview hides

A zero-diff preview means nothing the program declares will change. It
doesn't mean the program describes the resource:

- An Optional+Computed field the program omits never shows a difference, so
  a live setting in it stays unmanaged. List them:

  ```bash
  pulumi stack export > state.json
  pulumi preview --json --show-sames > preview.json
  pulumi plugin run import -- audit unmanaged --state state.json --preview-json preview.json
  ```

  Go through the list with the user. Declare, with its current value, each
  setting that matters (security, scaling, networking, identity); the rest
  can stay with Azure. Declaring a value doesn't change the resource, and
  from then on a change made outside Pulumi shows in preview.
- Fields the provider doesn't model are invisible to it.
