## Type mapping

| azurerm | azure-native | ID template matches path | azurerm SDK models | azure-native API | Update style | Update calls |
|---|---|---|---|---|---|---|
| azurerm_resource_group | ResourceGroup | true | resources/2023-07-01/resourcegroups.ResourceGroup | 2024-03-01 | patch | resourcegroups.ResourceGroupsClient.Update PATCH; resourcegroups.ResourceGroupsClient.Get GET |
| azurerm_virtual_network | VirtualNetwork | true | network/2025-01-01/virtualnetworks.VirtualNetwork | 2024-05-01 | read-modify-write | virtualnetworks.VirtualNetworksClient.Get GET; virtualnetworks.VirtualNetworksClient.CreateOrUpdateThenPoll PUT |
| azurerm_subnet | Subnet | true | network/2025-01-01/subnets.Subnet | 2024-05-01 | read-modify-write | subnets.SubnetsClient.Get GET; subnets.SubnetsClient.CreateOrUpdateThenPoll PUT; virtualnetworks.VirtualNetworksClient.Get GET |
| azurerm_virtual_network_peering | VirtualNetworkPeering | true | network/2025-01-01/virtualnetworkpeerings.VirtualNetworkPeering | 2024-05-01 | read-modify-write | virtualnetworkpeerings.VirtualNetworkPeeringsClient.Get GET; virtualnetworkpeerings.VirtualNetworkPeeringsClient.CreateOrUpdateThenPoll PUT |
| azurerm_private_endpoint | PrivateEndpoint | true | network/2025-01-01/privateendpoints.PrivateEndpoint | 2024-05-01 | fresh-put+merge | privateendpoints.PrivateEndpointsClient.Get GET; privateendpoints.PrivateEndpointsClient.CreateOrUpdateThenPoll PUT; privatednszonegroups.PrivateDnsZoneGroupsClient.ListComplete GET; privatednszonegroups.PrivateDnsZoneGroupsClient.DeleteThenPoll DELETE; privatednszonegroups.PrivateDnsZoneGroupsClient.CreateOrUpdateThenPoll PUT; networkinterfaces.NetworkInterfacesClient.Get GET; privatednszonegroups.PrivateDnsZoneGroupsClient.Get GET |
| azurerm_private_endpoint#private_dns_zone_group | PrivateDnsZoneGroup | true | network/2025-01-01/privatednszonegroups.PrivateDnsZoneGroup | 2024-05-01 | fresh-put+merge | privateendpoints.PrivateEndpointsClient.Get GET; privateendpoints.PrivateEndpointsClient.CreateOrUpdateThenPoll PUT; privatednszonegroups.PrivateDnsZoneGroupsClient.ListComplete GET; privatednszonegroups.PrivateDnsZoneGroupsClient.DeleteThenPoll DELETE; privatednszonegroups.PrivateDnsZoneGroupsClient.CreateOrUpdateThenPoll PUT; networkinterfaces.NetworkInterfacesClient.Get GET; privatednszonegroups.PrivateDnsZoneGroupsClient.Get GET |
| azurerm_service_plan | AppServicePlan | true | web/2023-12-01/appserviceplans.AppServicePlan | 2025-05-01 | read-modify-write | appserviceplans.AppServicePlansClient.Get GET; appserviceplans.AppServicePlansClient.CreateOrUpdateThenPoll PUT |
| azurerm_windows_web_app | WebApp | true | web/2023-12-01/webapps.Site, web/2023-12-01/webapps.SiteConfigResource | 2025-05-01 | read-modify-write | webapps.WebAppsClient.Get GET; webapps.WebAppsClient.GetConfiguration GET; appserviceplans.AppServicePlansClient.Get GET; webapps.WebAppsClient.DeleteSwiftVirtualNetwork DELETE; webapps.WebAppsClient.CreateOrUpdateThenPoll PUT; webapps.WebAppsClient.UpdateMetadata PUT; webapps.WebAppsClient.UpdateApplicationSettings PUT; webapps.WebAppsClient.UpdateConnectionStrings PUT; webapps.WebAppsClient.UpdateSlotConfigurationNames PUT; webapps.WebAppsClient.UpdateAuthSettings PUT; webapps.WebAppsClient.UpdateAuthSettingsV2 PUT; webapps.WebAppsClient.DeleteBackupConfiguration DELETE; webapps.WebAppsClient.UpdateBackupConfiguration PUT; webapps.WebAppsClient.UpdateDiagnosticLogsConfig PUT; webapps.WebAppsClient.UpdateAzureStorageAccounts PUT; webapps.WebAppsClient.UpdateFtpAllowed PUT; webapps.WebAppsClient.UpdateScmAllowed PUT; webapps.WebAppsClient.ListPublishingCredentials POST |
| azurerm_linux_web_app | WebApp | true | web/2023-12-01/webapps.Site, web/2023-12-01/webapps.SiteConfigResource | 2025-05-01 | read-modify-write | webapps.WebAppsClient.Get GET; appserviceplans.AppServicePlansClient.Get GET; webapps.WebAppsClient.GetConfiguration GET; webapps.WebAppsClient.DeleteSwiftVirtualNetwork DELETE; webapps.WebAppsClient.CreateOrUpdateThenPoll PUT; webapps.WebAppsClient.UpdateApplicationSettings PUT; webapps.WebAppsClient.UpdateConnectionStrings PUT; webapps.WebAppsClient.UpdateSlotConfigurationNames PUT; webapps.WebAppsClient.UpdateAuthSettings PUT; webapps.WebAppsClient.UpdateAuthSettingsV2 PUT; webapps.WebAppsClient.DeleteBackupConfiguration DELETE; webapps.WebAppsClient.UpdateBackupConfiguration PUT; webapps.WebAppsClient.UpdateDiagnosticLogsConfig PUT; webapps.WebAppsClient.UpdateAzureStorageAccounts PUT; webapps.WebAppsClient.UpdateFtpAllowed PUT; webapps.WebAppsClient.UpdateScmAllowed PUT; webapps.WebAppsClient.ListPublishingCredentials POST |
| azurerm_windows_web_app_slot | WebAppSlot | true | web/2023-12-01/webapps.Site, web/2023-12-01/webapps.SiteConfigResource | 2025-05-01 | read-modify-write | webapps.WebAppsClient.GetSlot GET; webapps.WebAppsClient.Get GET; webapps.WebAppsClient.DeleteSwiftVirtualNetworkSlot DELETE; webapps.WebAppsClient.CreateOrUpdateSlotThenPoll PUT; webapps.WebAppsClient.UpdateConfigurationSlot PATCH; webapps.WebAppsClient.UpdateMetadataSlot PUT; webapps.WebAppsClient.UpdateApplicationSettingsSlot PUT; webapps.WebAppsClient.UpdateConnectionStringsSlot PUT; webapps.WebAppsClient.UpdateAuthSettingsSlot PUT; webapps.WebAppsClient.UpdateAuthSettingsV2Slot PUT; webapps.WebAppsClient.DeleteBackupConfigurationSlot DELETE; webapps.WebAppsClient.UpdateBackupConfigurationSlot PUT; webapps.WebAppsClient.UpdateDiagnosticLogsConfigSlot PUT; webapps.WebAppsClient.UpdateAzureStorageAccountsSlot PUT; webapps.WebAppsClient.UpdateFtpAllowedSlot PUT; webapps.WebAppsClient.UpdateScmAllowedSlot PUT; webapps.WebAppsClient.ListPublishingCredentialsSlot POST |
| azurerm_linux_web_app_slot | WebAppSlot | true | web/2023-12-01/webapps.Site, web/2023-12-01/webapps.SiteConfigResource | 2025-05-01 | read-modify-write | webapps.WebAppsClient.GetSlot GET; webapps.WebAppsClient.Get GET; webapps.WebAppsClient.DeleteSwiftVirtualNetworkSlot DELETE; webapps.WebAppsClient.CreateOrUpdateSlotThenPoll PUT; webapps.WebAppsClient.UpdateApplicationSettingsSlot PUT; webapps.WebAppsClient.UpdateConnectionStringsSlot PUT; webapps.WebAppsClient.UpdateAuthSettingsSlot PUT; webapps.WebAppsClient.UpdateAuthSettingsV2Slot PUT; webapps.WebAppsClient.DeleteBackupConfigurationSlot DELETE; webapps.WebAppsClient.UpdateBackupConfigurationSlot PUT; webapps.WebAppsClient.UpdateDiagnosticLogsConfigSlot PUT; webapps.WebAppsClient.UpdateAzureStorageAccountsSlot PUT; webapps.WebAppsClient.UpdateFtpAllowedSlot PUT; webapps.WebAppsClient.UpdateScmAllowedSlot PUT; webapps.WebAppsClient.ListPublishingCredentialsSlot POST |

## Fields: azurerm Read x write-test outcome

**All ground-truth fields**

| azurerm Read | Update style | changed Azure | no change | not tested | total |
|---|---|---|---|---|---|
| never-reads | fresh-put+merge | 0 | 1 | 2 | 3 |
| never-reads | read-modify-write | 0 | 49 | 11 | 60 |
| reads | fresh-put+merge | 0 | 2 | 0 | 2 |
| reads | read-modify-write | 3 | 71 | 4 | 78 |
| unmapped | - | 0 | 16 | 0 | 16 |
| **total** | | 3 | 139 | 17 | 159 |

**Validation-fixture leftovers only**

| azurerm Read | Update style | changed Azure | no change | not tested | total |
|---|---|---|---|---|---|
| never-reads | fresh-put+merge | 0 | 1 | 2 | 3 |
| never-reads | read-modify-write | 0 | 44 | 11 | 55 |
| reads | read-modify-write | 3 | 52 | 4 | 59 |
| unmapped | - | 0 | 15 | 0 | 15 |
| **total** | | 3 | 112 | 17 | 132 |


## By type

| type | reads | never-reads | unmapped | total |
|---|---|---|---|---|
| PrivateDnsZoneGroup | 0 | 1 | 0 | 1 |
| PrivateEndpoint | 2 | 2 | 0 | 4 |
| Subnet | 3 | 6 | 0 | 9 |
| VirtualNetwork | 4 | 0 | 0 | 4 |
| AppServicePlan | 5 | 6 | 2 | 13 |
| WebApp | 33 | 24 | 9 | 66 |
| WebAppSlot | 33 | 24 | 5 | 62 |

## Rules

| rule | fires | tested | no change | changed | precision |
|---|---|---|---|---|---|
| never-reads AND fresh-put ⇒ omit safe | 3 | 1 | 1 | 0 | 100% |
| reads AND fresh-put ⇒ omit safe | 2 | 2 | 2 | 0 | 100% |
| never-reads (any Update) ⇒ omit safe | 63 | 50 | 50 | 0 | 100% |
| reads (any Update) ⇒ omit safe | 80 | 76 | 73 | 3 | 96% |
| unmapped ⇒ omit safe | 16 | 16 | 16 | 0 | 100% |

## Changed-Azure fields

| type | path | azurerm Read | Update | label |
|---|---|---|---|---|
| VirtualNetwork | `encryption` | reads internal/services/network/virtual_network_resource.go:471 | read-modify-write | omit_changes |
| WebApp | `tags` | reads internal/services/appservice/windows_web_app_resource.go:675 | read-modify-write | omit_changes |
| WebAppSlot | `tags` | reads internal/services/appservice/windows_web_app_slot_resource.go:650 | read-modify-write | map replaced as whole |

## Group 1: azurerm schema defaults

| type | path | program value | azurerm attribute | Default | DiffSuppressFunc | Computed |
|---|---|---|---|---|---|---|
| VirtualNetwork | `enableVmProtection` | false | `vm_protection_enabled` (not in schema) | | | |
| PrivateEndpoint | `subnet.privateEndpointNetworkPolicies` | Disabled | `private_endpoint_network_policies` (internal/services/network/subnet_resource.go:282) | `string(subnets.VirtualNetworkPrivateEndpointNetworkPoliciesDisabled)` |  | false |
| PrivateEndpoint | `subnet.privateLinkServiceNetworkPolicies` | Enabled | `private_link_service_network_policies_enabled` (internal/services/network/subnet_resource.go:289) | `true` |  | false |
| PrivateEndpoint | `customDnsConfigs` | [] | `custom_dns_configs` (internal/services/network/private_endpoint_resource.go:226) |  |  | true |
| WebAppSlot | `identity.type` | None | `type` (internal/services/appservice/helpers/common_web_app_schema.go:515) |  |  | false |

## Schema defaults and DiffSuppressFuncs on mapped ground-truth fields

| type | path | outcome | azurerm attribute | Default | DiffSuppressFunc | Computed |
|---|---|---|---|---|---|---|
| Subnet | `privateEndpointNetworkPolicies` | no change | `private_endpoint_network_policies` | `string(subnets.VirtualNetworkPrivateEndpointNetworkPoliciesDisabled)` |  | false |
| Subnet | `privateLinkServiceNetworkPolicies` | no change | `private_link_service_network_policies_enabled` | `true` |  | false |
| VirtualNetwork | `privateEndpointVNetPolicies` | no change | `private_endpoint_vnet_policies` | `string(virtualnetworks.PrivateEndpointVNetPoliciesDisabled)` |  | false |
| AppServicePlan | `perSiteScaling` | no change | `per_site_scaling_enabled` | `false` |  | false |
| WebApp | `clientAffinityEnabled` | no change | `client_affinity_enabled` | `false` |  | false |
| WebApp | `enabled` | no change | `enabled` | `true` |  | false |
| WebApp | `publicNetworkAccess` | no change | `public_network_access_enabled` | `true` |  | false |
| WebApp | `siteConfig.alwaysOn` | no change | `always_on` | `true` |  | false |
| WebApp | `siteConfig.localMySqlEnabled` | no change | `local_mysql_enabled` | `false` |  | false |
| WebApp | `siteConfig.managedPipelineMode` | no change | `managed_pipeline_mode` | `string(webapps.ManagedPipelineModeIntegrated)` |  | false |
| WebApp | `siteConfig.publicNetworkAccess` | no change | `public_network_access_enabled` | `true` |  | false |
| WebApp | `siteConfig.remoteDebuggingEnabled` | no change | `remote_debugging_enabled` | `false` |  | false |
| WebApp | `siteConfig.vnetRouteAllEnabled` | no change | `vnet_route_all_enabled` | `false` |  | false |
| WebApp | `siteConfig.webSocketsEnabled` | no change | `websockets_enabled` | `false` |  | false |
| WebAppSlot | `clientAffinityEnabled` | no change | `client_affinity_enabled` | `false` |  | false |
| WebAppSlot | `enabled` | no change | `enabled` | `true` |  | false |
| WebAppSlot | `httpsOnly` | no change | `https_only` | `false` |  | false |
| WebAppSlot | `publicNetworkAccess` | no change | `public_network_access_enabled` | `true` |  | false |
| WebAppSlot | `siteConfig.alwaysOn` | no change | `always_on` | `true` |  | false |
| WebAppSlot | `siteConfig.localMySqlEnabled` | no change | `local_mysql_enabled` | `false` |  | false |
| WebAppSlot | `siteConfig.managedPipelineMode` | no change | `managed_pipeline_mode` | `string(webapps.ManagedPipelineModeIntegrated)` |  | false |
| WebAppSlot | `siteConfig.publicNetworkAccess` | no change | `public_network_access_enabled` | `true` |  | false |
| WebAppSlot | `siteConfig.remoteDebuggingEnabled` | no change | `remote_debugging_enabled` | `false` |  | false |
| WebAppSlot | `siteConfig.vnetRouteAllEnabled` | no change | `vnet_route_all_enabled` | `false` |  | false |
| WebAppSlot | `siteConfig.webSocketsEnabled` | no change | `websockets_enabled` | `false` |  | false |
