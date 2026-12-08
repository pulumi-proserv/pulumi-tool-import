# Azure Native spec field classes

`data/azure-native-spec-fields.json` classifies the PUT body fields of
azure-native resource types. The classes come from the Azure REST API specs,
at the API version that the provider's metadata records for each type.

`patch-state import-file --spec-fields data/azure-native-spec-fields.json`
uses it for fields that import copied into state but the program does not
set:

| Class | Spec rule | Compare |
|---|---|---|
| `read_only` | `readOnly: true`, or `x-ms-mutability` with neither `create` nor `update` | dropped from state inputs: reason `read_only`, evidence `spec` |
| `create_only` | `x-ms-mutability` with `create` but not `update` | kept in state and reported as a note |

A classified field also covers the fields under it. These sources take
precedence over the spec, in order:

1. maps, such as `tags`, which are always reported;
2. `maintainSubResourceIfUnset` fields from the metadata;
3. write-test entries in `azure-native-import-diff-fields.json`.

A type's entries apply only when the metadata of the provider version in
state gives it the same API version as the file. Otherwise the field stays
"unverified".

## Generating

```sh
# sparse-clone the pinned specs revision (about 450 MB for network, web, resources)
make update-azure-native-spec-fields AZURE_SPECS_WORK=/tmp/specs
# or use a checkout already at the pin
make update-azure-native-spec-fields AZURE_SPECS=<azure-rest-api-specs>
```

- **Specs revision.** The pin is pulumi-azure-native's
  `azure-rest-api-specs` submodule at the release tag:
  `gh api 'repos/pulumi/pulumi-azure-native/contents/azure-rest-api-specs?ref=v3.27.0'`.
  `AZURE_NATIVE_VERSION` and `AZURE_SPECS_REF` must change together.
- **Metadata.** It is read from the installed plugin, the same way as at
  runtime.
- **Types.** The default is the #128 types. Pass `--types` to the tool for
  more.
- **Unresolved types.** They are listed in `unresolved`, with the reason.

The walk:

- matches paths by shape: case-insensitive, with parameter names ignored,
  and including `x-ms-paths`;
- follows `allOf`, `$ref` across files and `x-ms-client-flatten`;
- takes SDK names from the metadata.

It enters object arrays and writes their element fields as
`delegations[].actions`. That entry matches every element Compare pairs,
whether by key (`delegations[name=a].actions`) or by position
(`delegations[0].actions`). It does not enter maps or arrays of primitives,
which Compare treats as whole values. Path parameters that azure-native exposes as inputs, such as
`name`, are never classified. A body's read-only `name` is not the input
that names the resource.
