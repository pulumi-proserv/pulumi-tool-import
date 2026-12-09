# Azure Native write test

The write test produces the `write-test` evidence in the built-in field data
(`pkg/azurenative/zz_field_data.go`). It answers one question per
field: if a program omits a field that import copied into state, does
`pulumi up` change Azure?

The spec classifier (`pkg/azurenative/zz_spec_fields.go`) cannot answer
this. A spec says what Azure ignores (`readOnly`) and what it cannot change
(`x-ms-mutability`), but not what a PUT without a writable field does. Azure
may keep the value, reset it to a default, or clear it.

## Method

For each resource type, there is a list of candidate fields to test.

1. **Fixture (stack A).** `pulumi up` a small program that creates the
   resources the way the portal does, so their values are the ones real
   imports hold, mostly defaults. A run is evidence for the values it saw
   (`omit_keeps`). To show a field safe for any value (`omit_safe`), set a
   non-default value. A reset to the default would then be visible.
2. **Import (stack B).** Import the same resources into a second stack of
   the same program, unprotected, with IDs taken from stack A's state.
   The explicit provider is upped first (`up --target`), as in a real
   migration, so the import refers to it rather than creating it. Run `patch-state import-file --report-json`, and import its state.
3. **Guard.** Preview stack B. Anything but `same` or `update` stops the
   run before it writes.
4. **Candidates.** Every difference patch-state reported without a fix.
   Differences with a fix (tags, create-only fields, `omit_changes`)
   already have their answer.
5. **Before.** `pulumi refresh` stack B and read its outputs. Outputs are
   what the provider's GET returned, already in SDK shape, so no ARM path
   mapping is needed.
6. **Omit.** `pulumi up` stack B. The program never sets the candidates,
   so each resource gets one PUT without them.
7. **After.** `pulumi refresh` stack B, then read outputs again.
8. **Classify.** `azurenative.ClassifyOmissions(meta, type, candidates,
   before, after, run)` (unit tested) returns, per candidate:
   - changed or removed → `omit_changes`, with the values before and after
     in the note;
   - unchanged, with a metadata default that differs from it → `omit_safe`.
     Azure kept a non-default value, so it does not reset the field;
   - unchanged otherwise (equal to the default, or no default known, which
     is most fields) → `omit_keeps` with that value;
   - inconclusive: the field was absent before the run.
   
   It also returns the type's API version, which goes under `apiVersions`.
9. **Record.** The test writes one JSON file per fixture. Review the
   entries and merge them into the field data file by hand, with an
   `evidence` description naming the run and provider version. A field
   absent before the run needs a fixture that sets it.
10. **Clean up.** `pulumi stack rm --force` on stack B, which leaves Azure
    alone. Then `pulumi destroy` stack A and check ARM that its resource
    group, and any group tagged with the run ID, is gone.

All of a resource's candidates are omitted in one PUT. A field that
changed may have changed because of another omission, so bisect only the
changed fields before recording `omit_changes`.

## Running it

The test is `test/e2e/azure_native_write_test.go`, with fixtures under
`test/e2e/testdata/azure-native-write/`, pinned to azure-native 3.27.0:

- `web`: a Standard plan, an app and a slot, as the portal creates them;
- `web-vnet`: a Premium v3 plan, an API app with a managed identity joined
  to a delegated subnet, and a slot;
- `network`: a VNet, two subnets, a storage account and a private endpoint.

A fixture with a `seed/` program creates stack A from it. The seed is the
same project plus settings the main program leaves out (`web-vnet`: VNet
routing, `vnetRouteAllEnabled`, VNet `encryption`, and others), so those
settings are import-only in stack B and get tested at non-default values.
`PTI_WRITE_TEST_FIXTURES=web-vnet` runs only the named fixtures
(comma-separated).

It is gated by:

- the `e2e` and `azurewritetest` build tags;
- `PTI_AZURE_WRITE_TEST=1`;
- Azure credentials in `ARM_*`.

Run it only in the team-ce subscription, never against the read-only
validation fixture. Keep `-timeout` under the hour an ESC OIDC token lives,
since cleanup needs it, and start it detached: a killed process skips
cleanup.

```sh
esc run team-ce/azure/team-ce -- env PTI_AZURE_WRITE_TEST=1 PTI_WRITE_TEST_OUT=/path/to/out \
  go test -count=1 -tags 'e2e azurewritetest' ./test/e2e -run TestAzureNativeWrite -v -timeout 55m
```

## Field data categories

The test writes one JSON file per fixture to `PTI_WRITE_TEST_OUT`. Merge
them into the built-in field data, then review the diff of
`pkg/azurenative/zz_field_data.go`:

```sh
make merge-azure-native-write-results RESULTS="$PTI_WRITE_TEST_OUT/*.json"
```

The field data records these categories:

| Category | Means | Compare |
|---|---|---|
| `omit_safe` | Omitting the field leaves Azure unchanged, for any value | Drops the import-only field |
| `omit_keeps` | Omitting the field left each value in `values` unchanged | Drops it only when the imported value is in `values`. Any other value is reported as untested |
| `omit_changes` | Omitting the field changed Azure | Reports it |
| `absent_means` | GET leaves the field out when it holds `value` | Adds a program value equal to `value` |

`omit_keeps` is the usual result for portal-style fixtures, whose values are
mostly defaults. One run is evidence for the value it saw, and for no other.

Keys name array elements with `[]` (`subnets[].delegations[].actions`),
which matches every element; the classifier combines elements that share a
key, and a change in any of them makes the field `omit_changes`. An
`omit_keeps` entry for an object can list `match` keys: only those
subfields are compared with `values`, for objects where Azure writes free
text into the rest (`privateLinkServiceConnectionState` on `status`).

A value Azure generates per resource (`customDomainVerificationId`, the
site's `hostNameSslStates`) has no default to reset to, so one run that
keeps it is recorded as `omit_safe`, as for a kept non-default value.
