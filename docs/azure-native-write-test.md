# Azure Native write test

The write test produces the `write-test` evidence in
`data/azure-native-import-diff-fields.json`. It answers one question per
field: if a program omits a field that import copied into state, does
`pulumi up` change Azure?

The spec classifier (`data/azure-native-spec-fields.json`) cannot answer
this. A spec says what Azure ignores (`readOnly`) and what it cannot change
(`x-ms-mutability`), but not what a PUT without a writable field does. Azure
may keep the value, reset it to a default, or clear it.

## Method

For each resource type, there is a list of candidate fields to test.

1. **Fixture (stack A).** `pulumi up` a small program that creates the
   resource the way the portal does, so its values are the ones real
   imports hold, mostly defaults. A run is evidence for the values it saw
   (`omit_keeps`). To show a field safe for any value (`omit_safe`), set a
   non-default value. A reset to the default would then be visible.
2. **Import (stack B).** Import the resource into a second stack. That
   program omits the candidates. Run `patch-state import-file`, then drop
   the candidates from state inputs.
3. **Before.** Read stack B's outputs for the resource. Outputs are what
   the provider's GET returned, already in SDK shape, so no ARM path mapping
   is needed.
4. **Omit.** Run `pulumi up` on stack B. The program and state both omit
   the candidates, so the provider sends a PUT without them.
5. **After.** Run `pulumi refresh` on stack B, then read outputs again.
6. **Classify.** `azurenative.ClassifyOmissions(meta, type, candidates,
   before, after, run)` (unit tested) returns, per candidate:
   - changed or removed → `omit_changes`, with the values before and after
     in the note;
   - unchanged, with a metadata default that differs from it → `omit_safe`.
     Azure kept a non-default value, so it does not reset the field;
   - unchanged otherwise (equal to the default, or no default known, which
     is most fields) → `omit_keeps` with that value;
   - inconclusive: the field was absent before the run.
   
   It also returns the type's API version, which goes under `apiVersions`.
7. **Record.** Review the entries and merge them into the field data file
   by hand, with an `evidence` description naming the run and provider
   version. A field absent before the run needs a fixture that sets it.
8. **Clean up.** `pulumi stack rm --force` on stack B, so nothing is
   deleted twice. Then `pulumi destroy` stack A and run the orphan check on
   the resource group.

Several fields are omitted in one run. A run that changes nothing
classifies all of them. If something changes, bisect only the changed
fields to find which omission caused it.

## Running it

The test is `test/e2e/azure_native_write_test.go`. It is a skeleton: every
step skips with "not implemented". It is triple-gated:

- the `e2e` and `azurewritetest` build tags;
- `PTI_AZURE_WRITE_TEST=1`;
- `ARM_SUBSCRIPTION_ID`.

Run it only in the team-ce subscription (ESC `team-ce/azure/team-ce`), never
against the read-only validation fixture:

```sh
PTI_AZURE_WRITE_TEST=1 ARM_SUBSCRIPTION_ID=... \
  go test -tags 'e2e azurewritetest' ./test/e2e -run TestAzureNativeWrite -timeout 60m
```

## To build

- Fixture programs under `test/e2e/testdata/azure-native-write/{vnet,private-endpoint,web}`,
  with one resource group per run and a random suffix.
- The steps in `writeRun`, using the Automation API or the CLI the other
  e2e tests use.
- An Azure orphan check, like the AWS one in `orphan_check.go`, that
  deletes the run's resource group as a last resort.
- A version check: the evidence is only valid for the azure-native version
  and API version used. Record both, and keep the field data file's
  `versions` range to what was tested.

## Field data categories

`data/azure-native-import-diff-fields.json` records the results:

| Category | Means | Compare |
|---|---|---|
| `omit_safe` | Omitting the field leaves Azure unchanged, for any value | Drops the import-only field |
| `omit_keeps` | Omitting the field left each value in `values` unchanged | Drops it only when the imported value is in `values`. Any other value is reported as untested |
| `omit_changes` | Omitting the field changed Azure | Reports it |
| `absent_means` | GET leaves the field out when it holds `value` | Adds a program value equal to `value` |

`omit_keeps` is the usual result for portal-style fixtures, whose values are
mostly defaults. One run is evidence for the value it saw, and for no other.
