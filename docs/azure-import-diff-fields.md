# Azure Import Diff Fields Reference

Background for `data/azure-import-diff-fields.json`, the field data for the
bridged `azure` package (Terraform `azurerm`). It uses the AWS file's format
and categories; see [aws-import-diff-fields.md](aws-import-diff-fields.md).
Load it with `--fields data/azure-import-diff-fields.json`, or `--fields data`
to load every package's file.

The file is generated. Do not edit it by hand; regenerate it:

```sh
git clone --depth 1 --branch v4.81.0 https://github.com/hashicorp/terraform-provider-azurerm <azurerm>
git clone --depth 1 --branch v6.40.2 https://github.com/pulumi/pulumi-azure <pulumi-azure>
make update-azure-import-diff-fields AZURERM_CHECKOUT=<azurerm> PULUMI_AZURE_CHECKOUT=<pulumi-azure>
```

The generator (`internal/tools/azurermfields`) checks both checkouts against
the pins in `importids/azure/v6/source.json`: terraform-provider-azurerm
`v4.81.0`, the upstream of Pulumi `azure` `v6.40.2` (see
[plans/azure-azurerm-versions.md](plans/azure-azurerm-versions.md)).

## Method

1. Collect the fields each resource's acceptance tests pass to
   `data.ImportStep(...)`. Those are the fields the test harness ignores when
   comparing imported state with created state.
2. Find the resource's implementation: the `SupportedResources` entry for a
   pluginsdk resource, or the `sdk.Resource` type whose `ResourceType()`
   returns the name.
3. Keep a top-level field only if nothing reachable from Read or the importer
   (the custom importer for typed resources) sets it. Reachable means Read
   itself plus every package function or receiver method it references,
   transitively. A field is set by:
   - `d.Set("field", v)` or `metadata.ResourceData.Set("field", v)`;
   - for typed resources, an assignment to the model field tagged
     `tfschema:"field"`, or that key in a model literal.

   A value that is the prior state (`d.Get("field")`, or a variable assigned
   from it) is not a read: on import there is no prior state, so the field
   stays empty. That is how `zip_deploy_file` and `aadb2c_directory.display_name`
   qualify. Conditional sets count as reads, so those fields are left out.
4. Map the field to Pulumi with pulumi-azure's `bridge-metadata.json`
   (resource tokens and renamed properties) and drop it unless `schema.json`
   lists it as an input.
5. Record it as `not_read`. A literal schema `Default` is recorded as
   `default`, which patch-state uses when the digest has no value. Sensitive
   fields say so; their digest values come from stack config secrets.

Each entry's `_comment` cites the `ImportStep` line and the Read function.

## What is left out

Every ignored field that is not in the file is listed with its reason in
[azure-import-diff-fields-excluded.json](azure-import-diff-fields-excluded.json):

- `set by` / `assigned by`: Read or the importer sets it, at the cited line.
- `nested path`: paths such as `site_config.0.x` or `app_settings.%`. Only
  top-level fields are swept.
- `no schema entry`: the name is an attribute, not an argument.
- `write-only`: never stored in state.
- `no Pulumi azure resource` / `is not an input`: Pulumi azure v6.40.2 has no
  such resource or input.
- `resource implementation not found`: the test names a resource azurerm no
  longer registers.

`unresolved` lists `ImportStep` arguments that are not string literals, such
as a spread slice. Those fields are not swept.

## Limits

- The Read check is static. A set made through a function in another Go
  package that receives `d` is not seen. A repository-wide search at v4.81.0
  found no `Set("<field>", …)` for any listed field outside its own service
  package, except in unrelated resources.
- Nested fields are not covered.
- The fixture fields (`mssql` server `administrator_login_password`, database
  `sample_name` and `restore_dropped_database_id`, linux web app
  `zip_deploy_file`) were checked by hand first. The generator reproduces
  them, and leaves out `create_mode` (the importer sets it), `license_type`
  (Read sets it in some cases) and `creation_source_database_id` (the importer
  sets it).
