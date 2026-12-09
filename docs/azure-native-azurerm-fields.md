# azure-native azurerm fields

`pkg/azurenative/zz_azurerm_fields.go` lists, for each azure-native type,
the input paths that azurerm knows about but a pulumi-azure import of the
same resource would not record as an input. `patch-state import-file` uses
this built-in data to drop such fields from imported state with reason
`not_imported_by_azurerm`. The write test turns it off with the hidden
`--without-azurerm-evidence` flag, so those fields still get tested.

## When it applies

A field is dropped only if all of these hold:

- it is in the imported state but not in the program;
- it is not a map (a PUT replaces a whole map, so tags always stay a
  difference);
- the write-test field data, the provider metadata, the ARM ID and the
  REST API spec say nothing about it, because those come first;
- the data was generated for the API version azure-native uses for the
  type.

Fields that azurerm's API version doesn't have get no entry, so they stay
`unverified`.

## How it is generated

`internal/tools/azurermevidence` reads the azurerm and pulumi-azure
checkouts pinned in `importids/azure/v6/source.json`:

1. **Resources.** It matches each azure-native type's ARM path to the
   azurerm resources whose import ID has that path. A type with no match
   is matched through its parent instead, for resources azurerm reads as
   a block of the parent, such as a private endpoint's DNS zone group.
   Each resource's Read must GET a model from the type's own namespace.
   Every bridged match counts: WebApp combines the Windows and Linux web
   and function apps.
2. **What the import records.** An azurerm attribute is recorded as an
   input when three things hold:
   - it and every block above it are arguments;
   - Read sets it;
   - pulumi-azure's schema has an input for it.
3. **Which azure-native fields it carries.** The go-azure-sdk model fields
   in the value Read sets give the azure-native wire paths.
4. **Classification.** A path is not recorded when azurerm's models know it
   but no recorded attribute carries it, an ancestor of it or a descendant.

Regenerate it with:

    make update-azure-native-azurerm-fields AZURERM_CHECKOUT=<dir> PULUMI_AZURE_CHECKOUT=<dir>

Add `AZURERM_FIELDS_CHECK=1` to compare instead of writing.

## Evidence

The rule was checked against the write tests for the #128 types:

- **Every field.** It drops 58 of 159 import-only fields. All 47 tested
  drops left Azure unchanged.
- **Fields that changed Azure.** All 3 (WebApp and WebAppSlot `tags`, and
  VNet `encryption`) are recorded by azurerm, so they are never dropped.
- **Validation fixture without write-test data.** It settles 43 of 114
  unverified fields. Write tests agree on 42; the other is
  `siteConfig.publishingUsername`, which nothing else settled.

It is static analysis, not a guarantee. azurerm can leave a field out
because its updates re-send what Azure holds. azure-native's updates send
only the program's fields, so a drop relies on Azure keeping the value,
which is what the write tests showed. Write tests stay the stronger
evidence and take precedence.
