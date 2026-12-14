# Which azurerm major each Pulumi `azure` major bridges

Answers the open question in [azure-native-support.md](azure-native-support.md).

`pulumi/pulumi-azure` builds from the `upstream` submodule (its
`provider/go.mod` replaces `terraform-provider-azurerm` with `../upstream`), so
the pairing is the submodule commit at each release tag, matched to an azurerm
release tag:

| Pulumi `azure` tag | `upstream` commit | azurerm tag |
|---|---|---|
| `v5.89.0` | `c3672e930519159ee00ff50bf844f47a09272f66` | `v3.116.0` |
| `v6.0.0` | `83622ed3ea75ef9dbbe6faf34b33473b21f10cca` | `v4.0.0` |
| `v6.40.2` (latest v6) | `5782a75422c68a0d0804ac16d97dcaf3df5ee2fa` | `v4.81.0` |
| `v7.0.0-alpha.0` | `9215c429172fbccf3c7c6197a246d23f7c3287af` | `v5.3.0` |

Commits were read with
`gh api 'repos/pulumi/pulumi-azure/contents/upstream?ref=<tag>' --jq .sha`
and resolved with `git describe --tags` in a clone of
`hashicorp/terraform-provider-azurerm`. Each commit is exactly the tag, with
no Pulumi-side patch commits on top.

So `azure` v5 bridges azurerm v3, v6 bridges azurerm v4, and v7 bridges
azurerm v5.

## Consequences

- The azurerm import-ID catalog is keyed by Pulumi major, as for AWS:
  `importids/azure/v6` is generated against azurerm `v4.81.0`.
- A workspace on azurerm `~> 4.0` (such as `test/e2e/testdata/azurerm`, locked
  at `4.81.0`) migrates to `azure` v6 without crossing an azurerm major.
- Crossing majors (an azurerm v3 workspace to `azure` v6, or v4 to v7) is not
  supported by the catalog: there is no fallback across majors, and resolve
  reports the unsupported major instead of guessing. Crossing a major is
  a provider upgrade, to be done in Terraform before or in Pulumi after the
  migration.
- `azure` v7 is alpha only (azurerm v5.3.0). No v7 catalog yet; add
  `importids/azure/v7` when v7 is released.
