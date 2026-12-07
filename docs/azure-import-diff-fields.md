# Azure Import Diff Fields Reference

Background for `data/azure-import-diff-fields.json`, the field data for the
bridged `azure` package (Terraform `azurerm`). It uses the AWS file's format
and categories; see [aws-import-diff-fields.md](aws-import-diff-fields.md).
Load it with `--fields data/azure-import-diff-fields.json`, or `--fields data`
to load every package's file.

## Method

Built against terraform-provider-azurerm `v4.81.0`, the upstream of Pulumi
`azure` `v6.40.2` (see [plans/azure-azurerm-versions.md](plans/azure-azurerm-versions.md)).

1. Collect the fields each resource's acceptance tests pass to
   `data.ImportStep(...)`. Those are the fields the test harness ignores when
   comparing imported state with created state.
2. Keep a field only if the resource's Read (and custom importer) never sets
   it. Fields Read sets conditionally, or the importer sets, are left out.
3. Record it as `not_read`. No azurerm field below has a schema `Default`, so
   patch-state copies the value from the Terraform digest. Sensitive values
   (`(sensitive)` in the digest) come from stack config secrets.

So far this covers the resource types in `test/e2e/testdata/azurerm`.

## Fields

| Pulumi type | Field | Evidence |
|---|---|---|
| `azure:mssql/server:Server` | `administratorLoginPassword` | ignored by `ImportStep` in `internal/services/mssql/mssql_server_resource_test.go`; sensitive, never set by Read |
| `azure:mssql/database:Database` | `sampleName` | ignored by `ImportStep` in `mssql_database_resource_test.go`; not set by Read |
| `azure:mssql/database:Database` | `restoreDroppedDatabaseId` | ignored by `ImportStep`; not set by Read |
| `azure:appservice/linuxWebApp:LinuxWebApp` | `zipDeployFile` | ignored by `ImportStep`; Read copies it from prior state, so import has none |

Considered and left out:

- `azurerm_mssql_database.create_mode`: the custom importer sets it.
- `azurerm_mssql_database.license_type` and `creation_source_database_id`:
  Read or the importer sets them in some cases.
- `azurerm_private_endpoint.private_dns_zone_group`: Read sets it.
- `azurerm_linux_web_app.site_credential.0.password`: an output, not an input.
