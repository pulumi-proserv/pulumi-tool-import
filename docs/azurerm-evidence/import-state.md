## What an azurerm / pulumi-azure import puts in state

| azurerm resource | TF attributes | arguments | Read sets (inputs in state) | linked to an azure-native input | arguments with no Pulumi input |
|---|---|---|---|---|---|
| azurerm_resource_group | 4 | 4 | 4 | 3 | 0 |
| azurerm_virtual_network | 36 | 33 | 30 | 26 | 3 |
| azurerm_subnet | 19 | 18 | 18 | 14 | 0 |
| azurerm_virtual_network_peering | 13 | 13 | 12 | 9 | 0 |
| azurerm_private_endpoint | 40 | 22 | 22 | 16 | 0 |
| azurerm_private_endpoint#private_dns_zone_group | 40 | 22 | 22 | 2 | 0 |
| azurerm_service_plan | 12 | 12 | 12 | 9 | 0 |
| azurerm_windows_web_app | 309 | 284 | 268 | 71 | 9 |
| azurerm_linux_web_app | 290 | 266 | 256 | 59 | 5 |
| azurerm_windows_web_app_slot | 305 | 281 | 265 | 72 | 9 |
| azurerm_linux_web_app_slot | 288 | 263 | 253 | 59 | 5 |

## azure-native import-only fields vs the azurerm import

**All ground-truth fields**

| azurerm import | changed Azure | no change | not tested | total |
|---|---|---|---|---|
| in-state | 3 | 64 | 2 | 69 |
| output-only | 0 | 9 | 0 | 9 |
| not-recorded | 0 | 50 | 15 | 65 |
| unknown-to-azurerm | 0 | 16 | 0 | 16 |
| **total** | 3 | 139 | 17 | 159 |

**Validation-fixture leftovers only**

| azurerm import | changed Azure | no change | not tested | total |
|---|---|---|---|---|
| in-state | 3 | 44 | 2 | 49 |
| output-only | 0 | 8 | 0 | 8 |
| not-recorded | 0 | 45 | 15 | 60 |
| unknown-to-azurerm | 0 | 15 | 0 | 15 |
| **total** | 3 | 112 | 17 | 132 |


## Rule: drop an import-only field when azurerm's import would not record it as an input

| drops | tested | no change | changed | precision | safe fields dropped (recall) |
|---|---|---|---|---|---|
| all: 90 | 75 | 75 | 0 | 100% | 75/139 |
| validation: 83 | 68 | 68 | 0 | 100% | 68/112 |

## Fields that changed Azure when left out

| type | path | azurerm import | azurerm attributes |
|---|---|---|---|
| VirtualNetwork | `encryption` | in-state | azurerm_virtual_network:encryption, azurerm_virtual_network:encryption.enforcement |
| WebApp | `tags` | in-state | azurerm_windows_web_app:tags, azurerm_linux_web_app:tags |
| WebAppSlot | `tags` | in-state | azurerm_windows_web_app_slot:tags, azurerm_linux_web_app_slot:tags |

## Every ground-truth field

| type | path | outcome | label | azurerm import | azurerm attributes |
|---|---|---|---|---|---|
| PrivateDnsZoneGroup | `name` | not tested | derived | not-recorded |  |
| PrivateEndpoint | `customDnsConfigs` | no change | omit_safe | output-only | azurerm_private_endpoint:custom_dns_configs, azurerm_private_endpoint:custom_dns_configs.fqdn, azurerm_private_endpoint:custom_dns_configs.ip_addresses |
| PrivateEndpoint | `customNetworkInterfaceName` | no change | omit_safe | in-state | azurerm_private_endpoint:custom_network_interface_name |
| PrivateEndpoint | `privateLinkServiceConnections[].id` | not tested | derived | not-recorded |  |
| PrivateEndpoint | `privateLinkServiceConnections[].privateLinkServiceConnectionState` | no change | omit_keeps | not-recorded |  |
| Subnet | `delegations[].actions` | not tested | read_only | in-state | azurerm_subnet:delegation.service_delegation.actions |
| Subnet | `delegations[].id` | not tested | derived | not-recorded |  |
| Subnet | `delegations[].type` | not tested | derived | not-recorded |  |
| Subnet | `name` | not tested | derived | not-recorded |  |
| Subnet | `privateEndpointNetworkPolicies` | no change | omit_keeps | in-state | azurerm_subnet:private_endpoint_network_policies |
| Subnet | `privateLinkServiceNetworkPolicies` | no change | omit_keeps | in-state | azurerm_subnet:private_link_service_network_policies_enabled |
| Subnet | `serviceEndpoints[].locations` | no change | omit_keeps | not-recorded |  |
| Subnet | `serviceEndpoints[].provisioningState` | not tested | read_only | not-recorded |  |
| Subnet | `type` | not tested | derived | not-recorded |  |
| VirtualNetwork | `enableDdosProtection` | no change | omit_keeps | in-state | azurerm_virtual_network:ddos_protection_plan.enable |
| VirtualNetwork | `encryption` | changed Azure | omit_changes | in-state | azurerm_virtual_network:encryption, azurerm_virtual_network:encryption.enforcement |
| VirtualNetwork | `privateEndpointVNetPolicies` | no change | omit_keeps | in-state | azurerm_virtual_network:private_endpoint_vnet_policies |
| VirtualNetwork | `virtualNetworkPeerings` | not tested | maintain-sub-resource | not-recorded |  |
| AppServicePlan | `asyncScalingEnabled` | no change | omit_keeps | unknown-to-azurerm |  |
| AppServicePlan | `elasticScaleEnabled` | no change | omit_keeps | in-state | azurerm_service_plan:premium_plan_auto_scale_enabled |
| AppServicePlan | `hyperV` | not tested | create_only | not-recorded |  |
| AppServicePlan | `isCustomMode` | no change | omit_keeps | unknown-to-azurerm |  |
| AppServicePlan | `isSpot` | no change | omit_keeps | not-recorded |  |
| AppServicePlan | `isXenon` | not tested | create_only | not-recorded |  |
| AppServicePlan | `maximumElasticWorkerCount` | no change | omit_keeps | in-state | azurerm_service_plan:maximum_elastic_worker_count |
| AppServicePlan | `perSiteScaling` | no change | omit_keeps | in-state | azurerm_service_plan:per_site_scaling_enabled |
| AppServicePlan | `sku.family` | no change | omit_keeps | not-recorded |  |
| AppServicePlan | `sku.size` | no change | omit_keeps | not-recorded |  |
| AppServicePlan | `targetWorkerCount` | no change | omit_keeps | not-recorded |  |
| AppServicePlan | `targetWorkerSizeId` | no change | omit_keeps | not-recorded |  |
| AppServicePlan | `zoneRedundant` | no change | omit_keeps | in-state | azurerm_service_plan:zone_balancing_enabled |
| WebApp | `autoGeneratedDomainNameLabelScope` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `clientAffinityEnabled` | no change | omit_safe | in-state | azurerm_windows_web_app:client_affinity_enabled, azurerm_linux_web_app:client_affinity_enabled |
| WebApp | `clientAffinityProxyEnabled` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `clientCertEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app:client_certificate_enabled, azurerm_linux_web_app:client_certificate_enabled |
| WebApp | `clientCertMode` | no change | omit_keeps | in-state | azurerm_windows_web_app:client_certificate_mode, azurerm_linux_web_app:client_certificate_mode |
| WebApp | `containerSize` | no change | omit_keeps | not-recorded |  |
| WebApp | `customDomainVerificationId` | no change | omit_safe | output-only | azurerm_windows_web_app:custom_domain_verification_id, azurerm_linux_web_app:custom_domain_verification_id |
| WebApp | `dailyMemoryTimeQuota` | no change | omit_keeps | not-recorded |  |
| WebApp | `enabled` | no change | omit_keeps | in-state | azurerm_windows_web_app:enabled, azurerm_linux_web_app:enabled |
| WebApp | `endToEndEncryptionEnabled` | no change | omit_keeps | not-recorded |  |
| WebApp | `hostNameSslStates` | no change | omit_safe | not-recorded |  |
| WebApp | `hostNamesDisabled` | no change | omit_keeps | not-recorded |  |
| WebApp | `ipMode` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `keyVaultReferenceIdentity` | no change | omit_keeps | in-state | azurerm_windows_web_app:key_vault_reference_identity_id, azurerm_linux_web_app:key_vault_reference_identity_id |
| WebApp | `outboundVnetRouting` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `outboundVnetRouting.allTraffic` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `outboundVnetRouting.backupRestoreTraffic` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `outboundVnetRouting.contentShareTraffic` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `outboundVnetRouting.imagePullTraffic` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `publicNetworkAccess` | no change | omit_keeps | in-state | azurerm_windows_web_app:public_network_access_enabled, azurerm_linux_web_app:public_network_access_enabled |
| WebApp | `redundancyMode` | no change | omit_keeps | not-recorded |  |
| WebApp | `reserved` | not tested | create_only | not-recorded |  |
| WebApp | `scmSiteAlsoStopped` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.acrUseManagedIdentityCreds` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.container_registry_use_managed_identity, azurerm_linux_web_app:site_config.container_registry_use_managed_identity |
| WebApp | `siteConfig.alwaysOn` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.always_on, azurerm_linux_web_app:site_config.always_on |
| WebApp | `siteConfig.appCommandLine` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.app_command_line, azurerm_linux_web_app:site_config.app_command_line |
| WebApp | `siteConfig.autoHealEnabled` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.defaultDocuments` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.default_documents, azurerm_linux_web_app:site_config.default_documents |
| WebApp | `siteConfig.detailedErrorLoggingEnabled` | no change | omit_keeps | output-only | azurerm_windows_web_app:site_config.detailed_error_logging_enabled, azurerm_linux_web_app:site_config.detailed_error_logging_enabled |
| WebApp | `siteConfig.elasticWebAppScaleLimit` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.functionsRuntimeScaleMonitoringEnabled` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.http20Enabled` | no change | omit_safe | in-state | azurerm_windows_web_app:site_config.http2_enabled, azurerm_linux_web_app:site_config.http2_enabled |
| WebApp | `siteConfig.http20ProxyFlag` | no change | omit_keeps | unknown-to-azurerm |  |
| WebApp | `siteConfig.httpLoggingEnabled` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.ipSecurityRestrictions` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.ip_restriction, azurerm_linux_web_app:site_config.ip_restriction |
| WebApp | `siteConfig.ipSecurityRestrictions[]` | not tested | azure-implicit | in-state | azurerm_windows_web_app:site_config.ip_restriction, azurerm_linux_web_app:site_config.ip_restriction |
| WebApp | `siteConfig.linuxFxVersion` | no change | omit_keeps | output-only | azurerm_linux_web_app:site_config.linux_fx_version |
| WebApp | `siteConfig.loadBalancing` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.load_balancing_mode, azurerm_linux_web_app:site_config.load_balancing_mode |
| WebApp | `siteConfig.localMySqlEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.local_mysql_enabled, azurerm_linux_web_app:site_config.local_mysql_enabled |
| WebApp | `siteConfig.logsDirectorySizeLimit` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.managedPipelineMode` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.managed_pipeline_mode, azurerm_linux_web_app:site_config.managed_pipeline_mode |
| WebApp | `siteConfig.managedServiceIdentityId` | no change | omit_safe | not-recorded |  |
| WebApp | `siteConfig.minimumElasticInstanceCount` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.netFrameworkVersion` | no change | omit_safe | in-state | azurerm_windows_web_app:site_config.application_stack.dotnet_core_version, azurerm_windows_web_app:site_config.application_stack.dotnet_version |
| WebApp | `siteConfig.nodeVersion` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.numberOfWorkers` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.worker_count, azurerm_linux_web_app:site_config.worker_count |
| WebApp | `siteConfig.phpVersion` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.application_stack.php_version |
| WebApp | `siteConfig.powerShellVersion` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.preWarmedInstanceCount` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.publicNetworkAccess` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.pythonVersion` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.remoteDebuggingEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.remote_debugging_enabled, azurerm_linux_web_app:site_config.remote_debugging_enabled |
| WebApp | `siteConfig.remoteDebuggingVersion` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.remote_debugging_version, azurerm_linux_web_app:site_config.remote_debugging_version |
| WebApp | `siteConfig.requestTracingEnabled` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.scmIpSecurityRestrictions` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.scm_ip_restriction, azurerm_linux_web_app:site_config.scm_ip_restriction |
| WebApp | `siteConfig.scmIpSecurityRestrictionsUseMain` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.scm_use_main_ip_restriction, azurerm_linux_web_app:site_config.scm_use_main_ip_restriction |
| WebApp | `siteConfig.scmMinTlsVersion` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.scm_minimum_tls_version, azurerm_linux_web_app:site_config.scm_minimum_tls_version |
| WebApp | `siteConfig.scmType` | no change | omit_keeps | output-only | azurerm_windows_web_app:site_config.scm_type, azurerm_linux_web_app:site_config.scm_type |
| WebApp | `siteConfig.use32BitWorkerProcess` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.use_32_bit_worker, azurerm_linux_web_app:site_config.use_32_bit_worker |
| WebApp | `siteConfig.virtualApplications` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.virtual_application, azurerm_windows_web_app:site_config.virtual_application.physical_path, azurerm_windows_web_app:site_config.virtual_application.preload, azurerm_windows_web_app:site_config.virtual_application.virtual_directory.physical_path, azurerm_windows_web_app:site_config.virtual_application.virtual_directory.virtual_path, azurerm_windows_web_app:site_config.virtual_application.virtual_path |
| WebApp | `siteConfig.vnetName` | not tested | create_only | not-recorded |  |
| WebApp | `siteConfig.vnetPrivatePortsCount` | no change | omit_keeps | not-recorded |  |
| WebApp | `siteConfig.vnetRouteAllEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.vnet_route_all_enabled, azurerm_linux_web_app:site_config.vnet_route_all_enabled |
| WebApp | `siteConfig.webSocketsEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app:site_config.websockets_enabled, azurerm_linux_web_app:site_config.websockets_enabled |
| WebApp | `storageAccountRequired` | no change | omit_keeps | not-recorded |  |
| WebApp | `tags` | changed Azure | omit_changes | in-state | azurerm_windows_web_app:tags, azurerm_linux_web_app:tags |
| WebAppSlot | `autoGeneratedDomainNameLabelScope` | no change | omit_keeps | unknown-to-azurerm |  |
| WebAppSlot | `clientAffinityEnabled` | no change | omit_safe | in-state | azurerm_windows_web_app_slot:client_affinity_enabled, azurerm_linux_web_app_slot:client_affinity_enabled |
| WebAppSlot | `clientAffinityProxyEnabled` | no change | omit_keeps | unknown-to-azurerm |  |
| WebAppSlot | `clientCertEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:client_certificate_enabled, azurerm_linux_web_app_slot:client_certificate_enabled |
| WebAppSlot | `clientCertMode` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:client_certificate_mode, azurerm_linux_web_app_slot:client_certificate_mode |
| WebAppSlot | `containerSize` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `customDomainVerificationId` | no change | omit_safe | output-only | azurerm_windows_web_app_slot:custom_domain_verification_id, azurerm_linux_web_app_slot:custom_domain_verification_id |
| WebAppSlot | `dailyMemoryTimeQuota` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `enabled` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:enabled, azurerm_linux_web_app_slot:enabled |
| WebAppSlot | `endToEndEncryptionEnabled` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `hostNameSslStates` | no change | omit_safe | not-recorded |  |
| WebAppSlot | `hostNamesDisabled` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `httpsOnly` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:https_only, azurerm_linux_web_app_slot:https_only |
| WebAppSlot | `ipMode` | no change | omit_keeps | unknown-to-azurerm |  |
| WebAppSlot | `keyVaultReferenceIdentity` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:key_vault_reference_identity_id, azurerm_linux_web_app_slot:key_vault_reference_identity_id |
| WebAppSlot | `outboundVnetRouting` | no change | omit_keeps | unknown-to-azurerm |  |
| WebAppSlot | `publicNetworkAccess` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:public_network_access_enabled, azurerm_linux_web_app_slot:public_network_access_enabled |
| WebAppSlot | `redundancyMode` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `reserved` | not tested | create_only | not-recorded |  |
| WebAppSlot | `scmSiteAlsoStopped` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.acrUseManagedIdentityCreds` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.container_registry_use_managed_identity, azurerm_linux_web_app_slot:site_config.container_registry_use_managed_identity |
| WebAppSlot | `siteConfig.alwaysOn` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.always_on, azurerm_linux_web_app_slot:site_config.always_on |
| WebAppSlot | `siteConfig.appCommandLine` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.app_command_line, azurerm_linux_web_app_slot:site_config.app_command_line |
| WebAppSlot | `siteConfig.autoHealEnabled` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.defaultDocuments` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.default_documents, azurerm_linux_web_app_slot:site_config.default_documents |
| WebAppSlot | `siteConfig.detailedErrorLoggingEnabled` | no change | omit_keeps | output-only | azurerm_windows_web_app_slot:site_config.detailed_error_logging_enabled, azurerm_linux_web_app_slot:site_config.detailed_error_logging_enabled |
| WebAppSlot | `siteConfig.elasticWebAppScaleLimit` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.functionsRuntimeScaleMonitoringEnabled` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.http20Enabled` | no change | omit_safe | in-state | azurerm_windows_web_app_slot:site_config.http2_enabled, azurerm_linux_web_app_slot:site_config.http2_enabled |
| WebAppSlot | `siteConfig.http20ProxyFlag` | no change | omit_keeps | unknown-to-azurerm |  |
| WebAppSlot | `siteConfig.httpLoggingEnabled` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.ipSecurityRestrictions` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.ip_restriction, azurerm_linux_web_app_slot:site_config.ip_restriction |
| WebAppSlot | `siteConfig.linuxFxVersion` | no change | omit_keeps | output-only | azurerm_linux_web_app_slot:site_config.linux_fx_version |
| WebAppSlot | `siteConfig.loadBalancing` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.load_balancing_mode, azurerm_linux_web_app_slot:site_config.load_balancing_mode |
| WebAppSlot | `siteConfig.localMySqlEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.local_mysql_enabled, azurerm_linux_web_app_slot:site_config.local_mysql_enabled |
| WebAppSlot | `siteConfig.logsDirectorySizeLimit` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.managedPipelineMode` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.managed_pipeline_mode, azurerm_linux_web_app_slot:site_config.managed_pipeline_mode |
| WebAppSlot | `siteConfig.minimumElasticInstanceCount` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.netFrameworkVersion` | no change | omit_safe | in-state | azurerm_windows_web_app_slot:site_config.application_stack.dotnet_core_version, azurerm_windows_web_app_slot:site_config.application_stack.dotnet_version |
| WebAppSlot | `siteConfig.nodeVersion` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.numberOfWorkers` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.worker_count, azurerm_linux_web_app_slot:site_config.worker_count |
| WebAppSlot | `siteConfig.phpVersion` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.application_stack.php_version |
| WebAppSlot | `siteConfig.powerShellVersion` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.preWarmedInstanceCount` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.publicNetworkAccess` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.publishingUsername` | not tested | unverified | not-recorded |  |
| WebAppSlot | `siteConfig.pythonVersion` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.remoteDebuggingEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.remote_debugging_enabled, azurerm_linux_web_app_slot:site_config.remote_debugging_enabled |
| WebAppSlot | `siteConfig.remoteDebuggingVersion` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.remote_debugging_version, azurerm_linux_web_app_slot:site_config.remote_debugging_version |
| WebAppSlot | `siteConfig.requestTracingEnabled` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.scmIpSecurityRestrictions` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.scm_ip_restriction, azurerm_linux_web_app_slot:site_config.scm_ip_restriction |
| WebAppSlot | `siteConfig.scmIpSecurityRestrictionsUseMain` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.scm_use_main_ip_restriction, azurerm_linux_web_app_slot:site_config.scm_use_main_ip_restriction |
| WebAppSlot | `siteConfig.scmMinTlsVersion` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.scm_minimum_tls_version, azurerm_linux_web_app_slot:site_config.scm_minimum_tls_version |
| WebAppSlot | `siteConfig.scmType` | no change | omit_keeps | output-only | azurerm_windows_web_app_slot:site_config.scm_type, azurerm_linux_web_app_slot:site_config.scm_type |
| WebAppSlot | `siteConfig.use32BitWorkerProcess` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.use_32_bit_worker, azurerm_linux_web_app_slot:site_config.use_32_bit_worker |
| WebAppSlot | `siteConfig.virtualApplications` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.virtual_application, azurerm_windows_web_app_slot:site_config.virtual_application.physical_path, azurerm_windows_web_app_slot:site_config.virtual_application.preload, azurerm_windows_web_app_slot:site_config.virtual_application.virtual_directory.physical_path, azurerm_windows_web_app_slot:site_config.virtual_application.virtual_directory.virtual_path, azurerm_windows_web_app_slot:site_config.virtual_application.virtual_path |
| WebAppSlot | `siteConfig.vnetName` | not tested | create_only | not-recorded |  |
| WebAppSlot | `siteConfig.vnetPrivatePortsCount` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `siteConfig.vnetRouteAllEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.vnet_route_all_enabled, azurerm_linux_web_app_slot:site_config.vnet_route_all_enabled |
| WebAppSlot | `siteConfig.webSocketsEnabled` | no change | omit_keeps | in-state | azurerm_windows_web_app_slot:site_config.websockets_enabled, azurerm_linux_web_app_slot:site_config.websockets_enabled |
| WebAppSlot | `storageAccountRequired` | no change | omit_keeps | not-recorded |  |
| WebAppSlot | `tags` | changed Azure | map replaced as whole | in-state | azurerm_windows_web_app_slot:tags, azurerm_linux_web_app_slot:tags |

## Inputs each azurerm import records, with the azure-native fields they carry

### azurerm_resource_group (`azure:core/resourceGroup:ResourceGroup` → `ResourceGroup`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `location` | `location` | location |  |
| `managed_by` | `managedBy` | managedBy |  |
| `name` | `name` | — |  |
| `tags` | `tags` | tags |  |

### azurerm_virtual_network (`azure:network/virtualNetwork:VirtualNetwork` → `VirtualNetwork`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `address_space` | `addressSpaces` | addressSpace.addressPrefixes |  |
| `bgp_community` | `bgpCommunity` | bgpCommunities.virtualNetworkCommunity |  |
| `ddos_protection_plan` | `ddosProtectionPlan` | — |  |
| `ddos_protection_plan.enable` | `ddosProtectionPlan.enable` | enableDdosProtection |  |
| `ddos_protection_plan.id` | `ddosProtectionPlan.id` | ddosProtectionPlan.id |  |
| `dns_servers` | `dnsServers` | dhcpOptions |  |
| `edge_zone` | `edgeZone` | extendedLocation |  |
| `encryption` | `encryption` | encryption |  |
| `encryption.enforcement` | `encryption.enforcement` | encryption.enforcement |  |
| `flow_timeout_in_minutes` | `flowTimeoutInMinutes` | flowTimeoutInMinutes |  |
| `location` | `location` | location |  |
| `name` | `name` | — |  |
| `private_endpoint_vnet_policies` | `privateEndpointVnetPolicies` | privateEndpointVNetPolicies | `string(virtualnetworks.PrivateEndpointVNetPoliciesDisabled)` |
| `resource_group_name` | `resourceGroupName` | — |  |
| `subnet` | `subnets` | subnets |  |
| `subnet.address_prefixes` | `subnets.addressPrefixes` | subnets[].addressPrefix, subnets[].addressPrefixes |  |
| `subnet.default_outbound_access_enabled` | `subnets.defaultOutboundAccessEnabled` | subnets[].defaultOutboundAccess | `true` |
| `subnet.delegation` | `subnets.delegation` | subnets[].delegations |  |
| `subnet.delegation.name` | `subnets.delegation.name` | subnets[].delegations[].name |  |
| `subnet.delegation.service_delegation` | `subnets.delegation.serviceDelegation` | — |  |
| `subnet.delegation.service_delegation.actions` | `subnets.delegation.serviceDelegation.actions` | subnets[].delegations[].actions |  |
| `subnet.delegation.service_delegation.name` | `subnets.delegation.serviceDelegation.name` | subnets[].delegations[].serviceName |  |
| `subnet.name` | `subnets.name` | subnets[].name |  |
| `subnet.private_endpoint_network_policies` | `subnets.privateEndpointNetworkPolicies` | subnets[].privateEndpointNetworkPolicies | `string(subnets.VirtualNetworkPrivateEndpointNetworkPoliciesDisabled)` |
| `subnet.private_link_service_network_policies_enabled` | `subnets.privateLinkServiceNetworkPoliciesEnabled` | subnets[].privateLinkServiceNetworkPolicies | `true` |
| `subnet.route_table_id` | `subnets.routeTableId` | subnets[].routeTable.id |  |
| `subnet.security_group` | `subnets.securityGroup` | subnets[].networkSecurityGroup.id |  |
| `subnet.service_endpoint_policy_ids` | `subnets.serviceEndpointPolicyIds` | subnets[].serviceEndpointPolicies |  |
| `subnet.service_endpoints` | `subnets.serviceEndpoints` | subnets[].serviceEndpoints |  |
| `tags` | `tags` | tags |  |

### azurerm_subnet (`azure:network/subnet:Subnet` → `Subnet`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `address_prefixes` | `addressPrefixes` | addressPrefix, addressPrefixes |  |
| `default_outbound_access_enabled` | `defaultOutboundAccessEnabled` | defaultOutboundAccess | `true` |
| `delegation` | `delegations` | delegations |  |
| `delegation.name` | `delegations.name` | delegations[].name |  |
| `delegation.service_delegation` | `delegations.serviceDelegation` | — |  |
| `delegation.service_delegation.actions` | `delegations.serviceDelegation.actions` | delegations[].actions |  |
| `delegation.service_delegation.name` | `delegations.serviceDelegation.name` | delegations[].serviceName |  |
| `ip_address_pool` | `ipAddressPool` | ipamPoolPrefixAllocations |  |
| `ip_address_pool.id` | `ipAddressPool.id` | ipamPoolPrefixAllocations[].id |  |
| `ip_address_pool.number_of_ip_addresses` | `ipAddressPool.numberOfIpAddresses` | ipamPoolPrefixAllocations[].numberOfIpAddresses |  |
| `name` | `name` | — |  |
| `private_endpoint_network_policies` | `privateEndpointNetworkPolicies` | privateEndpointNetworkPolicies | `string(subnets.VirtualNetworkPrivateEndpointNetworkPoliciesDisabled)` |
| `private_link_service_network_policies_enabled` | `privateLinkServiceNetworkPoliciesEnabled` | privateLinkServiceNetworkPolicies | `true` |
| `resource_group_name` | `resourceGroupName` | — |  |
| `service_endpoint_policy_ids` | `serviceEndpointPolicyIds` | serviceEndpointPolicies |  |
| `service_endpoints` | `serviceEndpoints` | serviceEndpoints |  |
| `sharing_scope` | `sharingScope` | sharingScope |  |
| `virtual_network_name` | `virtualNetworkName` | — |  |

### azurerm_virtual_network_peering (`azure:network/virtualNetworkPeering:VirtualNetworkPeering` → `VirtualNetworkPeering`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `allow_forwarded_traffic` | `allowForwardedTraffic` | allowForwardedTraffic | `false` |
| `allow_gateway_transit` | `allowGatewayTransit` | allowGatewayTransit | `false` |
| `allow_virtual_network_access` | `allowVirtualNetworkAccess` | allowVirtualNetworkAccess | `true` |
| `local_subnet_names` | `localSubnetNames` | localSubnetNames |  |
| `name` | `name` | — |  |
| `only_ipv6_peering_enabled` | `onlyIpv6PeeringEnabled` | enableOnlyIPv6Peering |  |
| `peer_complete_virtual_networks_enabled` | `peerCompleteVirtualNetworksEnabled` | peerCompleteVnets | `true` |
| `remote_subnet_names` | `remoteSubnetNames` | remoteSubnetNames |  |
| `remote_virtual_network_id` | `remoteVirtualNetworkId` | remoteVirtualNetwork.id |  |
| `resource_group_name` | `resourceGroupName` | — |  |
| `use_remote_gateways` | `useRemoteGateways` | useRemoteGateways | `false` |
| `virtual_network_name` | `virtualNetworkName` | — |  |

### azurerm_private_endpoint (`azure:privatelink/endpoint:Endpoint` → `PrivateEndpoint`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `custom_network_interface_name` | `customNetworkInterfaceName` | customNetworkInterfaceName |  |
| `edge_zone` | `edgeZone` | extendedLocation |  |
| `ip_configuration` | `ipConfigurations` | ipConfigurations |  |
| `ip_configuration.member_name` | `ipConfigurations.memberName` | ipConfigurations[].memberName |  |
| `ip_configuration.name` | `ipConfigurations.name` | ipConfigurations[].name |  |
| `ip_configuration.private_ip_address` | `ipConfigurations.privateIpAddress` | ipConfigurations[].privateIPAddress |  |
| `ip_configuration.subresource_name` | `ipConfigurations.subresourceName` | ipConfigurations[].groupId |  |
| `location` | `location` | location |  |
| `name` | `name` | — |  |
| `private_dns_zone_group` | `privateDnsZoneGroup` | — |  |
| `private_dns_zone_group.name` | `privateDnsZoneGroup.name` | — |  |
| `private_dns_zone_group.private_dns_zone_ids` | `privateDnsZoneGroup.privateDnsZoneIds` | — |  |
| `private_service_connection` | `privateServiceConnection` | manualPrivateLinkServiceConnections, privateLinkServiceConnections |  |
| `private_service_connection.is_manual_connection` | `privateServiceConnection.isManualConnection` | — |  |
| `private_service_connection.name` | `privateServiceConnection.name` | manualPrivateLinkServiceConnections[].name, privateLinkServiceConnections[].name |  |
| `private_service_connection.private_connection_resource_alias` | `privateServiceConnection.privateConnectionResourceAlias` | manualPrivateLinkServiceConnections[].privateLinkServiceId, privateLinkServiceConnections[].privateLinkServiceId |  |
| `private_service_connection.private_connection_resource_id` | `privateServiceConnection.privateConnectionResourceId` | manualPrivateLinkServiceConnections[].privateLinkServiceId, privateLinkServiceConnections[].privateLinkServiceId |  |
| `private_service_connection.request_message` | `privateServiceConnection.requestMessage` | manualPrivateLinkServiceConnections[].requestMessage, privateLinkServiceConnections[].requestMessage |  |
| `private_service_connection.subresource_names` | `privateServiceConnection.subresourceNames` | manualPrivateLinkServiceConnections[].groupIds, privateLinkServiceConnections[].groupIds |  |
| `resource_group_name` | `resourceGroupName` | — |  |
| `subnet_id` | `subnetId` | subnet.id |  |
| `tags` | `tags` | tags |  |

### azurerm_private_endpoint#private_dns_zone_group (`azure:privatelink/endpoint:Endpoint` → `PrivateDnsZoneGroup`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `custom_network_interface_name` | `customNetworkInterfaceName` | — |  |
| `edge_zone` | `edgeZone` | — |  |
| `ip_configuration` | `ipConfigurations` | — |  |
| `ip_configuration.member_name` | `ipConfigurations.memberName` | — |  |
| `ip_configuration.name` | `ipConfigurations.name` | — |  |
| `ip_configuration.private_ip_address` | `ipConfigurations.privateIpAddress` | — |  |
| `ip_configuration.subresource_name` | `ipConfigurations.subresourceName` | — |  |
| `location` | `location` | — |  |
| `name` | `name` | — |  |
| `private_dns_zone_group` | `privateDnsZoneGroup` | — |  |
| `private_dns_zone_group.name` | `privateDnsZoneGroup.name` | privateDnsZoneConfigs[].name |  |
| `private_dns_zone_group.private_dns_zone_ids` | `privateDnsZoneGroup.privateDnsZoneIds` | privateDnsZoneConfigs[].privateDnsZoneId |  |
| `private_service_connection` | `privateServiceConnection` | — |  |
| `private_service_connection.is_manual_connection` | `privateServiceConnection.isManualConnection` | — |  |
| `private_service_connection.name` | `privateServiceConnection.name` | — |  |
| `private_service_connection.private_connection_resource_alias` | `privateServiceConnection.privateConnectionResourceAlias` | — |  |
| `private_service_connection.private_connection_resource_id` | `privateServiceConnection.privateConnectionResourceId` | — |  |
| `private_service_connection.request_message` | `privateServiceConnection.requestMessage` | — |  |
| `private_service_connection.subresource_names` | `privateServiceConnection.subresourceNames` | — |  |
| `resource_group_name` | `resourceGroupName` | — |  |
| `subnet_id` | `subnetId` | — |  |
| `tags` | `tags` | — |  |

### azurerm_service_plan (`azure:appservice/servicePlan:ServicePlan` → `AppServicePlan`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `app_service_environment_id` | `appServiceEnvironmentId` | hostingEnvironmentProfile.id |  |
| `location` | `location` | location |  |
| `maximum_elastic_worker_count` | `maximumElasticWorkerCount` | maximumElasticWorkerCount |  |
| `name` | `name` | — |  |
| `os_type` | `osType` | — |  |
| `per_site_scaling_enabled` | `perSiteScalingEnabled` | perSiteScaling | `false` |
| `premium_plan_auto_scale_enabled` | `premiumPlanAutoScaleEnabled` | elasticScaleEnabled | `false` |
| `resource_group_name` | `resourceGroupName` | — |  |
| `sku_name` | `skuName` | sku.name |  |
| `tags` | `tags` | tags |  |
| `worker_count` | `workerCount` | sku.capacity |  |
| `zone_balancing_enabled` | `zoneBalancingEnabled` | zoneRedundant |  |

### azurerm_windows_web_app (`azure:appservice/windowsWebApp:WindowsWebApp` → `WebApp`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `app_settings` | `appSettings` | — |  |
| `auth_settings` | `authSettings` | — |  |
| `auth_settings.active_directory` | `authSettings.activeDirectory` | — |  |
| `auth_settings.active_directory.allowed_audiences` | `authSettings.activeDirectory.allowedAudiences` | — |  |
| `auth_settings.active_directory.client_id` | `authSettings.activeDirectory.clientId` | — |  |
| `auth_settings.active_directory.client_secret` | `authSettings.activeDirectory.clientSecret` | — |  |
| `auth_settings.active_directory.client_secret_setting_name` | `authSettings.activeDirectory.clientSecretSettingName` | — |  |
| `auth_settings.additional_login_parameters` | `authSettings.additionalLoginParameters` | — |  |
| `auth_settings.allowed_external_redirect_urls` | `authSettings.allowedExternalRedirectUrls` | — |  |
| `auth_settings.default_provider` | `authSettings.defaultProvider` | — |  |
| `auth_settings.enabled` | `authSettings.enabled` | — |  |
| `auth_settings.facebook` | `authSettings.facebook` | — |  |
| `auth_settings.facebook.app_id` | `authSettings.facebook.appId` | — |  |
| `auth_settings.facebook.app_secret` | `authSettings.facebook.appSecret` | — |  |
| `auth_settings.facebook.app_secret_setting_name` | `authSettings.facebook.appSecretSettingName` | — |  |
| `auth_settings.facebook.oauth_scopes` | `authSettings.facebook.oauthScopes` | — |  |
| `auth_settings.github` | `authSettings.github` | — |  |
| `auth_settings.github.client_id` | `authSettings.github.clientId` | — |  |
| `auth_settings.github.client_secret` | `authSettings.github.clientSecret` | — |  |
| `auth_settings.github.client_secret_setting_name` | `authSettings.github.clientSecretSettingName` | — |  |
| `auth_settings.google` | `authSettings.google` | — |  |
| `auth_settings.google.client_id` | `authSettings.google.clientId` | — |  |
| `auth_settings.google.client_secret` | `authSettings.google.clientSecret` | — |  |
| `auth_settings.google.client_secret_setting_name` | `authSettings.google.clientSecretSettingName` | — |  |
| `auth_settings.google.oauth_scopes` | `authSettings.google.oauthScopes` | — |  |
| `auth_settings.issuer` | `authSettings.issuer` | — |  |
| `auth_settings.microsoft` | `authSettings.microsoft` | — |  |
| `auth_settings.microsoft.client_id` | `authSettings.microsoft.clientId` | — |  |
| `auth_settings.microsoft.client_secret` | `authSettings.microsoft.clientSecret` | — |  |
| `auth_settings.microsoft.client_secret_setting_name` | `authSettings.microsoft.clientSecretSettingName` | — |  |
| `auth_settings.microsoft.oauth_scopes` | `authSettings.microsoft.oauthScopes` | — |  |
| `auth_settings.runtime_version` | `authSettings.runtimeVersion` | — |  |
| `auth_settings.token_refresh_extension_hours` | `authSettings.tokenRefreshExtensionHours` | — | `72` |
| `auth_settings.token_store_enabled` | `authSettings.tokenStoreEnabled` | — | `false` |
| `auth_settings.twitter` | `authSettings.twitter` | — |  |
| `auth_settings.twitter.consumer_key` | `authSettings.twitter.consumerKey` | — |  |
| `auth_settings.twitter.consumer_secret` | `authSettings.twitter.consumerSecret` | — |  |
| `auth_settings.twitter.consumer_secret_setting_name` | `authSettings.twitter.consumerSecretSettingName` | — |  |
| `auth_settings.unauthenticated_client_action` | `authSettings.unauthenticatedClientAction` | — |  |
| `auth_settings_v2` | `authSettingsV2` | — |  |
| `auth_settings_v2.active_directory_v2` | `authSettingsV2.activeDirectoryV2` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_applications` | `authSettingsV2.activeDirectoryV2.allowedApplications` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_audiences` | `authSettingsV2.activeDirectoryV2.allowedAudiences` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_groups` | `authSettingsV2.activeDirectoryV2.allowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_identities` | `authSettingsV2.activeDirectoryV2.allowedIdentities` | — |  |
| `auth_settings_v2.active_directory_v2.client_id` | `authSettingsV2.activeDirectoryV2.clientId` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_certificate_thumbprint` | `authSettingsV2.activeDirectoryV2.clientSecretCertificateThumbprint` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_setting_name` | `authSettingsV2.activeDirectoryV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_client_applications` | `authSettingsV2.activeDirectoryV2.jwtAllowedClientApplications` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_groups` | `authSettingsV2.activeDirectoryV2.jwtAllowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.login_parameters` | `authSettingsV2.activeDirectoryV2.loginParameters` | — |  |
| `auth_settings_v2.active_directory_v2.tenant_auth_endpoint` | `authSettingsV2.activeDirectoryV2.tenantAuthEndpoint` | — |  |
| `auth_settings_v2.active_directory_v2.www_authentication_disabled` | `authSettingsV2.activeDirectoryV2.wwwAuthenticationDisabled` | — |  |
| `auth_settings_v2.apple_v2` | `authSettingsV2.appleV2` | — |  |
| `auth_settings_v2.apple_v2.client_id` | `authSettingsV2.appleV2.clientId` | — |  |
| `auth_settings_v2.apple_v2.client_secret_setting_name` | `authSettingsV2.appleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.auth_enabled` | `authSettingsV2.authEnabled` | — |  |
| `auth_settings_v2.azure_static_web_app_v2` | `authSettingsV2.azureStaticWebAppV2` | — |  |
| `auth_settings_v2.azure_static_web_app_v2.client_id` | `authSettingsV2.azureStaticWebAppV2.clientId` | — |  |
| `auth_settings_v2.config_file_path` | `authSettingsV2.configFilePath` | — |  |
| `auth_settings_v2.custom_oidc_v2` | `authSettingsV2.customOidcV2s` | — |  |
| `auth_settings_v2.custom_oidc_v2.client_id` | `authSettingsV2.customOidcV2s.clientId` | — |  |
| `auth_settings_v2.custom_oidc_v2.name` | `authSettingsV2.customOidcV2s.name` | — |  |
| `auth_settings_v2.custom_oidc_v2.name_claim_type` | `authSettingsV2.customOidcV2s.nameClaimType` | — |  |
| `auth_settings_v2.custom_oidc_v2.openid_configuration_endpoint` | `authSettingsV2.customOidcV2s.openidConfigurationEndpoint` | — |  |
| `auth_settings_v2.custom_oidc_v2.scopes` | `authSettingsV2.customOidcV2s.scopes` | — |  |
| `auth_settings_v2.default_provider` | `authSettingsV2.defaultProvider` | — |  |
| `auth_settings_v2.excluded_paths` | `authSettingsV2.excludedPaths` | — |  |
| `auth_settings_v2.facebook_v2` | `authSettingsV2.facebookV2` | — |  |
| `auth_settings_v2.facebook_v2.app_id` | `authSettingsV2.facebookV2.appId` | — |  |
| `auth_settings_v2.facebook_v2.app_secret_setting_name` | `authSettingsV2.facebookV2.appSecretSettingName` | — |  |
| `auth_settings_v2.facebook_v2.graph_api_version` | `authSettingsV2.facebookV2.graphApiVersion` | — |  |
| `auth_settings_v2.facebook_v2.login_scopes` | `authSettingsV2.facebookV2.loginScopes` | — |  |
| `auth_settings_v2.forward_proxy_convention` | `authSettingsV2.forwardProxyConvention` | — | `string(webapps.ForwardProxyConventionNoProxy)` |
| `auth_settings_v2.forward_proxy_custom_host_header_name` | `authSettingsV2.forwardProxyCustomHostHeaderName` | — |  |
| `auth_settings_v2.forward_proxy_custom_scheme_header_name` | `authSettingsV2.forwardProxyCustomSchemeHeaderName` | — |  |
| `auth_settings_v2.github_v2` | `authSettingsV2.githubV2` | — |  |
| `auth_settings_v2.github_v2.client_id` | `authSettingsV2.githubV2.clientId` | — |  |
| `auth_settings_v2.github_v2.client_secret_setting_name` | `authSettingsV2.githubV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.github_v2.login_scopes` | `authSettingsV2.githubV2.loginScopes` | — |  |
| `auth_settings_v2.google_v2` | `authSettingsV2.googleV2` | — |  |
| `auth_settings_v2.google_v2.client_id` | `authSettingsV2.googleV2.clientId` | — |  |
| `auth_settings_v2.google_v2.client_secret_setting_name` | `authSettingsV2.googleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.google_v2.login_scopes` | `authSettingsV2.googleV2.loginScopes` | — |  |
| `auth_settings_v2.http_route_api_prefix` | `authSettingsV2.httpRouteApiPrefix` | — | `"/.auth"` |
| `auth_settings_v2.login` | `authSettingsV2.login` | — |  |
| `auth_settings_v2.login.allowed_external_redirect_urls` | `authSettingsV2.login.allowedExternalRedirectUrls` | — |  |
| `auth_settings_v2.login.cookie_expiration_convention` | `authSettingsV2.login.cookieExpirationConvention` | — | `string(webapps.CookieExpirationConventionFixedTime)` |
| `auth_settings_v2.login.cookie_expiration_time` | `authSettingsV2.login.cookieExpirationTime` | — | `"08:00:00"` |
| `auth_settings_v2.login.logout_endpoint` | `authSettingsV2.login.logoutEndpoint` | — |  |
| `auth_settings_v2.login.nonce_expiration_time` | `authSettingsV2.login.nonceExpirationTime` | — | `"00:05:00"` |
| `auth_settings_v2.login.preserve_url_fragments_for_logins` | `authSettingsV2.login.preserveUrlFragmentsForLogins` | — | `false` |
| `auth_settings_v2.login.token_refresh_extension_time` | `authSettingsV2.login.tokenRefreshExtensionTime` | — | `72` |
| `auth_settings_v2.login.token_store_enabled` | `authSettingsV2.login.tokenStoreEnabled` | — | `false` |
| `auth_settings_v2.login.token_store_path` | `authSettingsV2.login.tokenStorePath` | — |  |
| `auth_settings_v2.login.token_store_sas_setting_name` | `authSettingsV2.login.tokenStoreSasSettingName` | — |  |
| `auth_settings_v2.login.validate_nonce` | `authSettingsV2.login.validateNonce` | — | `true` |
| `auth_settings_v2.microsoft_v2` | `authSettingsV2.microsoftV2` | — |  |
| `auth_settings_v2.microsoft_v2.client_id` | `authSettingsV2.microsoftV2.clientId` | — |  |
| `auth_settings_v2.microsoft_v2.client_secret_setting_name` | `authSettingsV2.microsoftV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.microsoft_v2.login_scopes` | `authSettingsV2.microsoftV2.loginScopes` | — |  |
| `auth_settings_v2.require_authentication` | `authSettingsV2.requireAuthentication` | — |  |
| `auth_settings_v2.require_https` | `authSettingsV2.requireHttps` | — | `true` |
| `auth_settings_v2.runtime_version` | `authSettingsV2.runtimeVersion` | — | ``~1`` |
| `auth_settings_v2.twitter_v2` | `authSettingsV2.twitterV2` | — |  |
| `auth_settings_v2.twitter_v2.consumer_key` | `authSettingsV2.twitterV2.consumerKey` | — |  |
| `auth_settings_v2.twitter_v2.consumer_secret_setting_name` | `authSettingsV2.twitterV2.consumerSecretSettingName` | — |  |
| `auth_settings_v2.unauthenticated_action` | `authSettingsV2.unauthenticatedAction` | — | `string(webapps.UnauthenticatedClientActionV2RedirectToLoginPage)` |
| `backup` | `backup` | — |  |
| `backup.enabled` | `backup.enabled` | — | `true` |
| `backup.name` | `backup.name` | — |  |
| `backup.schedule` | `backup.schedule` | — |  |
| `backup.schedule.frequency_interval` | `backup.schedule.frequencyInterval` | — |  |
| `backup.schedule.frequency_unit` | `backup.schedule.frequencyUnit` | — |  |
| `backup.schedule.keep_at_least_one_backup` | `backup.schedule.keepAtLeastOneBackup` | — | `false` |
| `backup.schedule.retention_period_days` | `backup.schedule.retentionPeriodDays` | — | `30` |
| `backup.schedule.start_time` | `backup.schedule.startTime` | — |  |
| `backup.storage_account_url` | `backup.storageAccountUrl` | — |  |
| `client_affinity_enabled` | `clientAffinityEnabled` | clientAffinityEnabled | `false` |
| `client_certificate_enabled` | `clientCertificateEnabled` | clientCertEnabled | `false` |
| `client_certificate_exclusion_paths` | `clientCertificateExclusionPaths` | clientCertExclusionPaths |  |
| `client_certificate_mode` | `clientCertificateMode` | clientCertMode | `string(webapps.ClientCertModeRequired)` |
| `connection_string` | `connectionStrings` | — |  |
| `connection_string.name` | `connectionStrings.name` | — |  |
| `connection_string.type` | `connectionStrings.type` | — |  |
| `connection_string.value` | `connectionStrings.value` | — |  |
| `enabled` | `enabled` | enabled | `true` |
| `ftp_publish_basic_authentication_enabled` | `ftpPublishBasicAuthenticationEnabled` | — | `true` |
| `https_only` | `httpsOnly` | httpsOnly | `false` |
| `identity` | `identity` | identity |  |
| `key_vault_reference_identity_id` | `keyVaultReferenceIdentityId` | keyVaultReferenceIdentity |  |
| `location` | `location` | location |  |
| `logs` | `logs` | — |  |
| `logs.application_logs` | `logs.applicationLogs` | — |  |
| `logs.application_logs.azure_blob_storage` | `logs.applicationLogs.azureBlobStorage` | — |  |
| `logs.application_logs.azure_blob_storage.level` | `logs.applicationLogs.azureBlobStorage.level` | — |  |
| `logs.application_logs.azure_blob_storage.retention_in_days` | `logs.applicationLogs.azureBlobStorage.retentionInDays` | — |  |
| `logs.application_logs.azure_blob_storage.sas_url` | `logs.applicationLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.application_logs.file_system_level` | `logs.applicationLogs.fileSystemLevel` | — |  |
| `logs.detailed_error_messages` | `logs.detailedErrorMessages` | — | `false` |
| `logs.failed_request_tracing` | `logs.failedRequestTracing` | — | `false` |
| `logs.http_logs` | `logs.httpLogs` | — |  |
| `logs.http_logs.azure_blob_storage` | `logs.httpLogs.azureBlobStorage` | — |  |
| `logs.http_logs.azure_blob_storage.retention_in_days` | `logs.httpLogs.azureBlobStorage.retentionInDays` | — | `0` |
| `logs.http_logs.azure_blob_storage.sas_url` | `logs.httpLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.http_logs.file_system` | `logs.httpLogs.fileSystem` | — |  |
| `logs.http_logs.file_system.retention_in_days` | `logs.httpLogs.fileSystem.retentionInDays` | — |  |
| `logs.http_logs.file_system.retention_in_mb` | `logs.httpLogs.fileSystem.retentionInMb` | — |  |
| `name` | `name` | — |  |
| `public_network_access_enabled` | `publicNetworkAccessEnabled` | publicNetworkAccess | `true` |
| `resource_group_name` | `resourceGroupName` | — |  |
| `service_plan_id` | `servicePlanId` | serverFarmId |  |
| `site_config` | `siteConfig` | — |  |
| `site_config.always_on` | `siteConfig.alwaysOn` | siteConfig.alwaysOn | `true` |
| `site_config.api_definition_url` | `siteConfig.apiDefinitionUrl` | siteConfig.apiDefinition.url |  |
| `site_config.api_management_api_id` | `siteConfig.apiManagementApiId` | — |  |
| `site_config.app_command_line` | `siteConfig.appCommandLine` | siteConfig.appCommandLine |  |
| `site_config.application_stack` | `siteConfig.applicationStack` | — |  |
| `site_config.application_stack.current_stack` | `siteConfig.applicationStack.currentStack` | — |  |
| `site_config.application_stack.docker_image_name` | `siteConfig.applicationStack.dockerImageName` | — |  |
| `site_config.application_stack.docker_registry_password` | `siteConfig.applicationStack.dockerRegistryPassword` | — |  |
| `site_config.application_stack.docker_registry_url` | `siteConfig.applicationStack.dockerRegistryUrl` | — |  |
| `site_config.application_stack.docker_registry_username` | `siteConfig.applicationStack.dockerRegistryUsername` | — |  |
| `site_config.application_stack.dotnet_core_version` | `siteConfig.applicationStack.dotnetCoreVersion` | siteConfig.netFrameworkVersion |  |
| `site_config.application_stack.dotnet_version` | `siteConfig.applicationStack.dotnetVersion` | siteConfig.netFrameworkVersion |  |
| `site_config.application_stack.java_embedded_server_enabled` | `siteConfig.applicationStack.javaEmbeddedServerEnabled` | — |  |
| `site_config.application_stack.java_version` | `siteConfig.applicationStack.javaVersion` | siteConfig.javaVersion |  |
| `site_config.application_stack.node_version` | `siteConfig.applicationStack.nodeVersion` | — |  |
| `site_config.application_stack.php_version` | `siteConfig.applicationStack.phpVersion` | siteConfig.phpVersion |  |
| `site_config.application_stack.python` | `siteConfig.applicationStack.python` | — | `false` |
| `site_config.application_stack.tomcat_version` | `siteConfig.applicationStack.tomcatVersion` | siteConfig.javaContainerVersion |  |
| `site_config.auto_heal_setting` | `siteConfig.autoHealSetting` | siteConfig.autoHealRules |  |
| `site_config.auto_heal_setting.action` | `siteConfig.autoHealSetting.action` | — |  |
| `site_config.auto_heal_setting.action.action_type` | `siteConfig.autoHealSetting.action.actionType` | siteConfig.autoHealRules.actions.actionType |  |
| `site_config.auto_heal_setting.action.custom_action` | `siteConfig.autoHealSetting.action.customAction` | — |  |
| `site_config.auto_heal_setting.action.custom_action.executable` | `siteConfig.autoHealSetting.action.customAction.executable` | siteConfig.autoHealRules.actions.customAction.exe |  |
| `site_config.auto_heal_setting.action.custom_action.parameters` | `siteConfig.autoHealSetting.action.customAction.parameters` | siteConfig.autoHealRules.actions.customAction.parameters |  |
| `site_config.auto_heal_setting.action.minimum_process_execution_time` | `siteConfig.autoHealSetting.action.minimumProcessExecutionTime` | siteConfig.autoHealRules.actions.minProcessExecutionTime |  |
| `site_config.auto_heal_setting.trigger` | `siteConfig.autoHealSetting.trigger` | — |  |
| `site_config.auto_heal_setting.trigger.private_memory_kb` | `siteConfig.autoHealSetting.trigger.privateMemoryKb` | siteConfig.autoHealRules.triggers.privateBytesInKB |  |
| `site_config.auto_heal_setting.trigger.requests` | `siteConfig.autoHealSetting.trigger.requests` | siteConfig.autoHealRules.triggers.requests.count, siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.requests.count` | `siteConfig.autoHealSetting.trigger.requests.count` | siteConfig.autoHealRules.triggers.requests.count |  |
| `site_config.auto_heal_setting.trigger.requests.interval` | `siteConfig.autoHealSetting.trigger.requests.interval` | siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request` | `siteConfig.autoHealSetting.trigger.slowRequest` | — |  |
| `site_config.auto_heal_setting.trigger.slow_request.count` | `siteConfig.autoHealSetting.trigger.slowRequest.count` | siteConfig.autoHealRules.triggers.slowRequests.count |  |
| `site_config.auto_heal_setting.trigger.slow_request.interval` | `siteConfig.autoHealSetting.trigger.slowRequest.interval` | siteConfig.autoHealRules.triggers.slowRequests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request.time_taken` | `siteConfig.autoHealSetting.trigger.slowRequest.timeTaken` | siteConfig.autoHealRules.triggers.slowRequests.timeTaken |  |
| `site_config.auto_heal_setting.trigger.status_code` | `siteConfig.autoHealSetting.trigger.statusCodes` | — |  |
| `site_config.auto_heal_setting.trigger.status_code.count` | `siteConfig.autoHealSetting.trigger.statusCodes.count` | siteConfig.autoHealRules.triggers.statusCodesRange[].count, siteConfig.autoHealRules.triggers.statusCodes[].count |  |
| `site_config.auto_heal_setting.trigger.status_code.interval` | `siteConfig.autoHealSetting.trigger.statusCodes.interval` | siteConfig.autoHealRules.triggers.statusCodesRange[].timeInterval, siteConfig.autoHealRules.triggers.statusCodes[].timeInterval |  |
| `site_config.auto_heal_setting.trigger.status_code.path` | `siteConfig.autoHealSetting.trigger.statusCodes.path` | siteConfig.autoHealRules.triggers.statusCodesRange[].path, siteConfig.autoHealRules.triggers.statusCodes[].path |  |
| `site_config.auto_heal_setting.trigger.status_code.status_code_range` | `siteConfig.autoHealSetting.trigger.statusCodes.statusCodeRange` | siteConfig.autoHealRules.triggers.statusCodesRange[].statusCodes, siteConfig.autoHealRules.triggers.statusCodes[].status |  |
| `site_config.auto_heal_setting.trigger.status_code.sub_status` | `siteConfig.autoHealSetting.trigger.statusCodes.subStatus` | siteConfig.autoHealRules.triggers.statusCodes[].subStatus |  |
| `site_config.auto_heal_setting.trigger.status_code.win32_status_code` | `siteConfig.autoHealSetting.trigger.statusCodes.win32StatusCode` | siteConfig.autoHealRules.triggers.statusCodes[].win32Status |  |
| `site_config.container_registry_managed_identity_client_id` | `siteConfig.containerRegistryManagedIdentityClientId` | siteConfig.acrUserManagedIdentityID |  |
| `site_config.container_registry_use_managed_identity` | `siteConfig.containerRegistryUseManagedIdentity` | siteConfig.acrUseManagedIdentityCreds | `false` |
| `site_config.cors` | `siteConfig.cors` | siteConfig.cors |  |
| `site_config.cors.allowed_origins` | `siteConfig.cors.allowedOrigins` | siteConfig.cors.allowedOrigins |  |
| `site_config.cors.support_credentials` | `siteConfig.cors.supportCredentials` | siteConfig.cors.supportCredentials | `false` |
| `site_config.default_documents` | `siteConfig.defaultDocuments` | siteConfig.defaultDocuments |  |
| `site_config.ftps_state` | `siteConfig.ftpsState` | siteConfig.ftpsState | `string(webapps.FtpsStateDisabled)` |
| `site_config.health_check_eviction_time_in_min` | `siteConfig.healthCheckEvictionTimeInMin` | — |  |
| `site_config.health_check_path` | `siteConfig.healthCheckPath` | siteConfig.healthCheckPath |  |
| `site_config.http2_enabled` | `siteConfig.http2Enabled` | siteConfig.http20Enabled | `false` |
| `site_config.ip_restriction` | `siteConfig.ipRestrictions` | siteConfig.ipSecurityRestrictions |  |
| `site_config.ip_restriction.action` | `siteConfig.ipRestrictions.action` | — | `"Allow"` |
| `site_config.ip_restriction.description` | `siteConfig.ipRestrictions.description` | — |  |
| `site_config.ip_restriction.headers` | `siteConfig.ipRestrictions.headers` | — |  |
| `site_config.ip_restriction.headers.x_azure_fdid` | `siteConfig.ipRestrictions.headers.xAzureFdids` | — |  |
| `site_config.ip_restriction.headers.x_fd_health_probe` | `siteConfig.ipRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_for` | `siteConfig.ipRestrictions.headers.xForwardedFors` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_host` | `siteConfig.ipRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.ip_restriction.ip_address` | `siteConfig.ipRestrictions.ipAddress` | — |  |
| `site_config.ip_restriction.name` | `siteConfig.ipRestrictions.name` | — |  |
| `site_config.ip_restriction.priority` | `siteConfig.ipRestrictions.priority` | — | `65000` |
| `site_config.ip_restriction.service_tag` | `siteConfig.ipRestrictions.serviceTag` | — |  |
| `site_config.ip_restriction.virtual_network_subnet_id` | `siteConfig.ipRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.ip_restriction_default_action` | `siteConfig.ipRestrictionDefaultAction` | siteConfig.ipSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.load_balancing_mode` | `siteConfig.loadBalancingMode` | siteConfig.loadBalancing | `string(webapps.SiteLoadBalancingLeastRequests)` |
| `site_config.local_mysql_enabled` | `siteConfig.localMysqlEnabled` | siteConfig.localMySqlEnabled | `false` |
| `site_config.managed_pipeline_mode` | `siteConfig.managedPipelineMode` | siteConfig.managedPipelineMode | `string(webapps.ManagedPipelineModeIntegrated)` |
| `site_config.minimum_tls_cipher_suite` | `siteConfig.minimumTlsCipherSuite` | siteConfig.minTlsCipherSuite |  |
| `site_config.minimum_tls_version` | `siteConfig.minimumTlsVersion` | siteConfig.minTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.remote_debugging_enabled` | `siteConfig.remoteDebuggingEnabled` | siteConfig.remoteDebuggingEnabled | `false` |
| `site_config.remote_debugging_version` | `siteConfig.remoteDebuggingVersion` | siteConfig.remoteDebuggingVersion |  |
| `site_config.scm_ip_restriction` | `siteConfig.scmIpRestrictions` | siteConfig.scmIpSecurityRestrictions |  |
| `site_config.scm_ip_restriction.action` | `siteConfig.scmIpRestrictions.action` | — | `"Allow"` |
| `site_config.scm_ip_restriction.description` | `siteConfig.scmIpRestrictions.description` | — |  |
| `site_config.scm_ip_restriction.headers` | `siteConfig.scmIpRestrictions.headers` | — |  |
| `site_config.scm_ip_restriction.headers.x_azure_fdid` | `siteConfig.scmIpRestrictions.headers.xAzureFdids` | — |  |
| `site_config.scm_ip_restriction.headers.x_fd_health_probe` | `siteConfig.scmIpRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_for` | `siteConfig.scmIpRestrictions.headers.xForwardedFors` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_host` | `siteConfig.scmIpRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.scm_ip_restriction.ip_address` | `siteConfig.scmIpRestrictions.ipAddress` | — |  |
| `site_config.scm_ip_restriction.name` | `siteConfig.scmIpRestrictions.name` | — |  |
| `site_config.scm_ip_restriction.priority` | `siteConfig.scmIpRestrictions.priority` | — | `65000` |
| `site_config.scm_ip_restriction.service_tag` | `siteConfig.scmIpRestrictions.serviceTag` | — |  |
| `site_config.scm_ip_restriction.virtual_network_subnet_id` | `siteConfig.scmIpRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.scm_ip_restriction_default_action` | `siteConfig.scmIpRestrictionDefaultAction` | siteConfig.scmIpSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.scm_minimum_tls_version` | `siteConfig.scmMinimumTlsVersion` | siteConfig.scmMinTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.scm_use_main_ip_restriction` | `siteConfig.scmUseMainIpRestriction` | siteConfig.scmIpSecurityRestrictionsUseMain | `false` |
| `site_config.use_32_bit_worker` | `siteConfig.use32BitWorker` | siteConfig.use32BitWorkerProcess | `true` |
| `site_config.virtual_application` | `siteConfig.virtualApplications` | siteConfig.virtualApplications |  |
| `site_config.virtual_application.physical_path` | `siteConfig.virtualApplications.physicalPath` | siteConfig.virtualApplications[].physicalPath |  |
| `site_config.virtual_application.preload` | `siteConfig.virtualApplications.preload` | siteConfig.virtualApplications[].preloadEnabled |  |
| `site_config.virtual_application.virtual_directory` | `siteConfig.virtualApplications.virtualDirectories` | — |  |
| `site_config.virtual_application.virtual_directory.physical_path` | `siteConfig.virtualApplications.virtualDirectories.physicalPath` | siteConfig.virtualApplications[].virtualDirectories[].physicalPath |  |
| `site_config.virtual_application.virtual_directory.virtual_path` | `siteConfig.virtualApplications.virtualDirectories.virtualPath` | siteConfig.virtualApplications[].virtualDirectories[].virtualPath |  |
| `site_config.virtual_application.virtual_path` | `siteConfig.virtualApplications.virtualPath` | siteConfig.virtualApplications[].virtualPath |  |
| `site_config.vnet_route_all_enabled` | `siteConfig.vnetRouteAllEnabled` | siteConfig.vnetRouteAllEnabled | `false` |
| `site_config.websockets_enabled` | `siteConfig.websocketsEnabled` | siteConfig.webSocketsEnabled | `false` |
| `site_config.worker_count` | `siteConfig.workerCount` | siteConfig.numberOfWorkers |  |
| `sticky_settings` | `stickySettings` | — |  |
| `sticky_settings.app_setting_names` | `stickySettings.appSettingNames` | — |  |
| `sticky_settings.connection_string_names` | `stickySettings.connectionStringNames` | — |  |
| `storage_account` | `storageAccounts` | — |  |
| `storage_account.access_key` | `storageAccounts.accessKey` | — |  |
| `storage_account.account_name` | `storageAccounts.accountName` | — |  |
| `storage_account.mount_path` | `storageAccounts.mountPath` | — |  |
| `storage_account.name` | `storageAccounts.name` | — |  |
| `storage_account.share_name` | `storageAccounts.shareName` | — |  |
| `storage_account.type` | `storageAccounts.type` | — |  |
| `tags` | `tags` | tags |  |
| `virtual_network_backup_restore_enabled` | `virtualNetworkBackupRestoreEnabled` | — | `false` |
| `virtual_network_image_pull_enabled` | `virtualNetworkImagePullEnabled` | — | `false` |
| `virtual_network_subnet_id` | `virtualNetworkSubnetId` | virtualNetworkSubnetId |  |
| `webdeploy_publish_basic_authentication_enabled` | `webdeployPublishBasicAuthenticationEnabled` | — | `true` |
| `zip_deploy_file` | `zipDeployFile` | — |  |

### azurerm_linux_web_app (`azure:appservice/linuxWebApp:LinuxWebApp` → `WebApp`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `app_settings` | `appSettings` | — |  |
| `auth_settings` | `authSettings` | — |  |
| `auth_settings.active_directory` | `authSettings.activeDirectory` | — |  |
| `auth_settings.active_directory.allowed_audiences` | `authSettings.activeDirectory.allowedAudiences` | — |  |
| `auth_settings.active_directory.client_id` | `authSettings.activeDirectory.clientId` | — |  |
| `auth_settings.active_directory.client_secret` | `authSettings.activeDirectory.clientSecret` | — |  |
| `auth_settings.active_directory.client_secret_setting_name` | `authSettings.activeDirectory.clientSecretSettingName` | — |  |
| `auth_settings.additional_login_parameters` | `authSettings.additionalLoginParameters` | — |  |
| `auth_settings.allowed_external_redirect_urls` | `authSettings.allowedExternalRedirectUrls` | — |  |
| `auth_settings.default_provider` | `authSettings.defaultProvider` | — |  |
| `auth_settings.enabled` | `authSettings.enabled` | — |  |
| `auth_settings.facebook` | `authSettings.facebook` | — |  |
| `auth_settings.facebook.app_id` | `authSettings.facebook.appId` | — |  |
| `auth_settings.facebook.app_secret` | `authSettings.facebook.appSecret` | — |  |
| `auth_settings.facebook.app_secret_setting_name` | `authSettings.facebook.appSecretSettingName` | — |  |
| `auth_settings.facebook.oauth_scopes` | `authSettings.facebook.oauthScopes` | — |  |
| `auth_settings.github` | `authSettings.github` | — |  |
| `auth_settings.github.client_id` | `authSettings.github.clientId` | — |  |
| `auth_settings.github.client_secret` | `authSettings.github.clientSecret` | — |  |
| `auth_settings.github.client_secret_setting_name` | `authSettings.github.clientSecretSettingName` | — |  |
| `auth_settings.google` | `authSettings.google` | — |  |
| `auth_settings.google.client_id` | `authSettings.google.clientId` | — |  |
| `auth_settings.google.client_secret` | `authSettings.google.clientSecret` | — |  |
| `auth_settings.google.client_secret_setting_name` | `authSettings.google.clientSecretSettingName` | — |  |
| `auth_settings.google.oauth_scopes` | `authSettings.google.oauthScopes` | — |  |
| `auth_settings.issuer` | `authSettings.issuer` | — |  |
| `auth_settings.microsoft` | `authSettings.microsoft` | — |  |
| `auth_settings.microsoft.client_id` | `authSettings.microsoft.clientId` | — |  |
| `auth_settings.microsoft.client_secret` | `authSettings.microsoft.clientSecret` | — |  |
| `auth_settings.microsoft.client_secret_setting_name` | `authSettings.microsoft.clientSecretSettingName` | — |  |
| `auth_settings.microsoft.oauth_scopes` | `authSettings.microsoft.oauthScopes` | — |  |
| `auth_settings.runtime_version` | `authSettings.runtimeVersion` | — |  |
| `auth_settings.token_refresh_extension_hours` | `authSettings.tokenRefreshExtensionHours` | — | `72` |
| `auth_settings.token_store_enabled` | `authSettings.tokenStoreEnabled` | — | `false` |
| `auth_settings.twitter` | `authSettings.twitter` | — |  |
| `auth_settings.twitter.consumer_key` | `authSettings.twitter.consumerKey` | — |  |
| `auth_settings.twitter.consumer_secret` | `authSettings.twitter.consumerSecret` | — |  |
| `auth_settings.twitter.consumer_secret_setting_name` | `authSettings.twitter.consumerSecretSettingName` | — |  |
| `auth_settings.unauthenticated_client_action` | `authSettings.unauthenticatedClientAction` | — |  |
| `auth_settings_v2` | `authSettingsV2` | — |  |
| `auth_settings_v2.active_directory_v2` | `authSettingsV2.activeDirectoryV2` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_applications` | `authSettingsV2.activeDirectoryV2.allowedApplications` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_audiences` | `authSettingsV2.activeDirectoryV2.allowedAudiences` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_groups` | `authSettingsV2.activeDirectoryV2.allowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_identities` | `authSettingsV2.activeDirectoryV2.allowedIdentities` | — |  |
| `auth_settings_v2.active_directory_v2.client_id` | `authSettingsV2.activeDirectoryV2.clientId` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_certificate_thumbprint` | `authSettingsV2.activeDirectoryV2.clientSecretCertificateThumbprint` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_setting_name` | `authSettingsV2.activeDirectoryV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_client_applications` | `authSettingsV2.activeDirectoryV2.jwtAllowedClientApplications` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_groups` | `authSettingsV2.activeDirectoryV2.jwtAllowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.login_parameters` | `authSettingsV2.activeDirectoryV2.loginParameters` | — |  |
| `auth_settings_v2.active_directory_v2.tenant_auth_endpoint` | `authSettingsV2.activeDirectoryV2.tenantAuthEndpoint` | — |  |
| `auth_settings_v2.active_directory_v2.www_authentication_disabled` | `authSettingsV2.activeDirectoryV2.wwwAuthenticationDisabled` | — |  |
| `auth_settings_v2.apple_v2` | `authSettingsV2.appleV2` | — |  |
| `auth_settings_v2.apple_v2.client_id` | `authSettingsV2.appleV2.clientId` | — |  |
| `auth_settings_v2.apple_v2.client_secret_setting_name` | `authSettingsV2.appleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.auth_enabled` | `authSettingsV2.authEnabled` | — |  |
| `auth_settings_v2.azure_static_web_app_v2` | `authSettingsV2.azureStaticWebAppV2` | — |  |
| `auth_settings_v2.azure_static_web_app_v2.client_id` | `authSettingsV2.azureStaticWebAppV2.clientId` | — |  |
| `auth_settings_v2.config_file_path` | `authSettingsV2.configFilePath` | — |  |
| `auth_settings_v2.custom_oidc_v2` | `authSettingsV2.customOidcV2s` | — |  |
| `auth_settings_v2.custom_oidc_v2.client_id` | `authSettingsV2.customOidcV2s.clientId` | — |  |
| `auth_settings_v2.custom_oidc_v2.name` | `authSettingsV2.customOidcV2s.name` | — |  |
| `auth_settings_v2.custom_oidc_v2.name_claim_type` | `authSettingsV2.customOidcV2s.nameClaimType` | — |  |
| `auth_settings_v2.custom_oidc_v2.openid_configuration_endpoint` | `authSettingsV2.customOidcV2s.openidConfigurationEndpoint` | — |  |
| `auth_settings_v2.custom_oidc_v2.scopes` | `authSettingsV2.customOidcV2s.scopes` | — |  |
| `auth_settings_v2.default_provider` | `authSettingsV2.defaultProvider` | — |  |
| `auth_settings_v2.excluded_paths` | `authSettingsV2.excludedPaths` | — |  |
| `auth_settings_v2.facebook_v2` | `authSettingsV2.facebookV2` | — |  |
| `auth_settings_v2.facebook_v2.app_id` | `authSettingsV2.facebookV2.appId` | — |  |
| `auth_settings_v2.facebook_v2.app_secret_setting_name` | `authSettingsV2.facebookV2.appSecretSettingName` | — |  |
| `auth_settings_v2.facebook_v2.graph_api_version` | `authSettingsV2.facebookV2.graphApiVersion` | — |  |
| `auth_settings_v2.facebook_v2.login_scopes` | `authSettingsV2.facebookV2.loginScopes` | — |  |
| `auth_settings_v2.forward_proxy_convention` | `authSettingsV2.forwardProxyConvention` | — | `string(webapps.ForwardProxyConventionNoProxy)` |
| `auth_settings_v2.forward_proxy_custom_host_header_name` | `authSettingsV2.forwardProxyCustomHostHeaderName` | — |  |
| `auth_settings_v2.forward_proxy_custom_scheme_header_name` | `authSettingsV2.forwardProxyCustomSchemeHeaderName` | — |  |
| `auth_settings_v2.github_v2` | `authSettingsV2.githubV2` | — |  |
| `auth_settings_v2.github_v2.client_id` | `authSettingsV2.githubV2.clientId` | — |  |
| `auth_settings_v2.github_v2.client_secret_setting_name` | `authSettingsV2.githubV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.github_v2.login_scopes` | `authSettingsV2.githubV2.loginScopes` | — |  |
| `auth_settings_v2.google_v2` | `authSettingsV2.googleV2` | — |  |
| `auth_settings_v2.google_v2.client_id` | `authSettingsV2.googleV2.clientId` | — |  |
| `auth_settings_v2.google_v2.client_secret_setting_name` | `authSettingsV2.googleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.google_v2.login_scopes` | `authSettingsV2.googleV2.loginScopes` | — |  |
| `auth_settings_v2.http_route_api_prefix` | `authSettingsV2.httpRouteApiPrefix` | — | `"/.auth"` |
| `auth_settings_v2.login` | `authSettingsV2.login` | — |  |
| `auth_settings_v2.login.allowed_external_redirect_urls` | `authSettingsV2.login.allowedExternalRedirectUrls` | — |  |
| `auth_settings_v2.login.cookie_expiration_convention` | `authSettingsV2.login.cookieExpirationConvention` | — | `string(webapps.CookieExpirationConventionFixedTime)` |
| `auth_settings_v2.login.cookie_expiration_time` | `authSettingsV2.login.cookieExpirationTime` | — | `"08:00:00"` |
| `auth_settings_v2.login.logout_endpoint` | `authSettingsV2.login.logoutEndpoint` | — |  |
| `auth_settings_v2.login.nonce_expiration_time` | `authSettingsV2.login.nonceExpirationTime` | — | `"00:05:00"` |
| `auth_settings_v2.login.preserve_url_fragments_for_logins` | `authSettingsV2.login.preserveUrlFragmentsForLogins` | — | `false` |
| `auth_settings_v2.login.token_refresh_extension_time` | `authSettingsV2.login.tokenRefreshExtensionTime` | — | `72` |
| `auth_settings_v2.login.token_store_enabled` | `authSettingsV2.login.tokenStoreEnabled` | — | `false` |
| `auth_settings_v2.login.token_store_path` | `authSettingsV2.login.tokenStorePath` | — |  |
| `auth_settings_v2.login.token_store_sas_setting_name` | `authSettingsV2.login.tokenStoreSasSettingName` | — |  |
| `auth_settings_v2.login.validate_nonce` | `authSettingsV2.login.validateNonce` | — | `true` |
| `auth_settings_v2.microsoft_v2` | `authSettingsV2.microsoftV2` | — |  |
| `auth_settings_v2.microsoft_v2.client_id` | `authSettingsV2.microsoftV2.clientId` | — |  |
| `auth_settings_v2.microsoft_v2.client_secret_setting_name` | `authSettingsV2.microsoftV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.microsoft_v2.login_scopes` | `authSettingsV2.microsoftV2.loginScopes` | — |  |
| `auth_settings_v2.require_authentication` | `authSettingsV2.requireAuthentication` | — |  |
| `auth_settings_v2.require_https` | `authSettingsV2.requireHttps` | — | `true` |
| `auth_settings_v2.runtime_version` | `authSettingsV2.runtimeVersion` | — | ``~1`` |
| `auth_settings_v2.twitter_v2` | `authSettingsV2.twitterV2` | — |  |
| `auth_settings_v2.twitter_v2.consumer_key` | `authSettingsV2.twitterV2.consumerKey` | — |  |
| `auth_settings_v2.twitter_v2.consumer_secret_setting_name` | `authSettingsV2.twitterV2.consumerSecretSettingName` | — |  |
| `auth_settings_v2.unauthenticated_action` | `authSettingsV2.unauthenticatedAction` | — | `string(webapps.UnauthenticatedClientActionV2RedirectToLoginPage)` |
| `backup` | `backup` | — |  |
| `backup.enabled` | `backup.enabled` | — | `true` |
| `backup.name` | `backup.name` | — |  |
| `backup.schedule` | `backup.schedule` | — |  |
| `backup.schedule.frequency_interval` | `backup.schedule.frequencyInterval` | — |  |
| `backup.schedule.frequency_unit` | `backup.schedule.frequencyUnit` | — |  |
| `backup.schedule.keep_at_least_one_backup` | `backup.schedule.keepAtLeastOneBackup` | — | `false` |
| `backup.schedule.retention_period_days` | `backup.schedule.retentionPeriodDays` | — | `30` |
| `backup.schedule.start_time` | `backup.schedule.startTime` | — |  |
| `backup.storage_account_url` | `backup.storageAccountUrl` | — |  |
| `client_affinity_enabled` | `clientAffinityEnabled` | clientAffinityEnabled | `false` |
| `client_certificate_enabled` | `clientCertificateEnabled` | clientCertEnabled | `false` |
| `client_certificate_exclusion_paths` | `clientCertificateExclusionPaths` | clientCertExclusionPaths |  |
| `client_certificate_mode` | `clientCertificateMode` | clientCertMode | `"Required"` |
| `connection_string` | `connectionStrings` | — |  |
| `connection_string.name` | `connectionStrings.name` | — |  |
| `connection_string.type` | `connectionStrings.type` | — |  |
| `connection_string.value` | `connectionStrings.value` | — |  |
| `enabled` | `enabled` | enabled | `true` |
| `ftp_publish_basic_authentication_enabled` | `ftpPublishBasicAuthenticationEnabled` | — | `true` |
| `https_only` | `httpsOnly` | httpsOnly | `false` |
| `identity` | `identity` | identity |  |
| `key_vault_reference_identity_id` | `keyVaultReferenceIdentityId` | keyVaultReferenceIdentity |  |
| `location` | `location` | location |  |
| `logs` | `logs` | — |  |
| `logs.application_logs` | `logs.applicationLogs` | — |  |
| `logs.application_logs.azure_blob_storage` | `logs.applicationLogs.azureBlobStorage` | — |  |
| `logs.application_logs.azure_blob_storage.level` | `logs.applicationLogs.azureBlobStorage.level` | — |  |
| `logs.application_logs.azure_blob_storage.retention_in_days` | `logs.applicationLogs.azureBlobStorage.retentionInDays` | — |  |
| `logs.application_logs.azure_blob_storage.sas_url` | `logs.applicationLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.application_logs.file_system_level` | `logs.applicationLogs.fileSystemLevel` | — |  |
| `logs.detailed_error_messages` | `logs.detailedErrorMessages` | — | `false` |
| `logs.failed_request_tracing` | `logs.failedRequestTracing` | — | `false` |
| `logs.http_logs` | `logs.httpLogs` | — |  |
| `logs.http_logs.azure_blob_storage` | `logs.httpLogs.azureBlobStorage` | — |  |
| `logs.http_logs.azure_blob_storage.retention_in_days` | `logs.httpLogs.azureBlobStorage.retentionInDays` | — | `0` |
| `logs.http_logs.azure_blob_storage.sas_url` | `logs.httpLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.http_logs.file_system` | `logs.httpLogs.fileSystem` | — |  |
| `logs.http_logs.file_system.retention_in_days` | `logs.httpLogs.fileSystem.retentionInDays` | — |  |
| `logs.http_logs.file_system.retention_in_mb` | `logs.httpLogs.fileSystem.retentionInMb` | — |  |
| `name` | `name` | — |  |
| `public_network_access_enabled` | `publicNetworkAccessEnabled` | publicNetworkAccess | `true` |
| `resource_group_name` | `resourceGroupName` | — |  |
| `service_plan_id` | `servicePlanId` | serverFarmId |  |
| `site_config` | `siteConfig` | — |  |
| `site_config.always_on` | `siteConfig.alwaysOn` | siteConfig.alwaysOn | `true` |
| `site_config.api_definition_url` | `siteConfig.apiDefinitionUrl` | siteConfig.apiDefinition.url |  |
| `site_config.api_management_api_id` | `siteConfig.apiManagementApiId` | siteConfig.apiManagementConfig.id |  |
| `site_config.app_command_line` | `siteConfig.appCommandLine` | siteConfig.appCommandLine |  |
| `site_config.application_stack` | `siteConfig.applicationStack` | — |  |
| `site_config.application_stack.docker_image_name` | `siteConfig.applicationStack.dockerImageName` | — |  |
| `site_config.application_stack.docker_registry_password` | `siteConfig.applicationStack.dockerRegistryPassword` | — |  |
| `site_config.application_stack.docker_registry_url` | `siteConfig.applicationStack.dockerRegistryUrl` | — |  |
| `site_config.application_stack.docker_registry_username` | `siteConfig.applicationStack.dockerRegistryUsername` | — |  |
| `site_config.application_stack.dotnet_version` | `siteConfig.applicationStack.dotnetVersion` | — |  |
| `site_config.application_stack.go_version` | `siteConfig.applicationStack.goVersion` | — |  |
| `site_config.application_stack.java_server` | `siteConfig.applicationStack.javaServer` | — |  |
| `site_config.application_stack.java_server_version` | `siteConfig.applicationStack.javaServerVersion` | — |  |
| `site_config.application_stack.java_version` | `siteConfig.applicationStack.javaVersion` | — |  |
| `site_config.application_stack.node_version` | `siteConfig.applicationStack.nodeVersion` | — |  |
| `site_config.application_stack.php_version` | `siteConfig.applicationStack.phpVersion` | — |  |
| `site_config.application_stack.python_version` | `siteConfig.applicationStack.pythonVersion` | — |  |
| `site_config.auto_heal_setting` | `siteConfig.autoHealSetting` | siteConfig.autoHealRules |  |
| `site_config.auto_heal_setting.action` | `siteConfig.autoHealSetting.action` | siteConfig.autoHealRules.actions.actionType, siteConfig.autoHealRules.actions.minProcessExecutionTime |  |
| `site_config.auto_heal_setting.action.action_type` | `siteConfig.autoHealSetting.action.actionType` | siteConfig.autoHealRules.actions.actionType |  |
| `site_config.auto_heal_setting.action.minimum_process_execution_time` | `siteConfig.autoHealSetting.action.minimumProcessExecutionTime` | siteConfig.autoHealRules.actions.minProcessExecutionTime |  |
| `site_config.auto_heal_setting.trigger` | `siteConfig.autoHealSetting.trigger` | — |  |
| `site_config.auto_heal_setting.trigger.requests` | `siteConfig.autoHealSetting.trigger.requests` | siteConfig.autoHealRules.triggers.requests.count, siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.requests.count` | `siteConfig.autoHealSetting.trigger.requests.count` | siteConfig.autoHealRules.triggers.requests.count |  |
| `site_config.auto_heal_setting.trigger.requests.interval` | `siteConfig.autoHealSetting.trigger.requests.interval` | siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request` | `siteConfig.autoHealSetting.trigger.slowRequest` | — |  |
| `site_config.auto_heal_setting.trigger.slow_request.count` | `siteConfig.autoHealSetting.trigger.slowRequest.count` | siteConfig.autoHealRules.triggers.slowRequests.count |  |
| `site_config.auto_heal_setting.trigger.slow_request.interval` | `siteConfig.autoHealSetting.trigger.slowRequest.interval` | siteConfig.autoHealRules.triggers.slowRequests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request.time_taken` | `siteConfig.autoHealSetting.trigger.slowRequest.timeTaken` | siteConfig.autoHealRules.triggers.slowRequests.timeTaken |  |
| `site_config.auto_heal_setting.trigger.status_code` | `siteConfig.autoHealSetting.trigger.statusCodes` | — |  |
| `site_config.auto_heal_setting.trigger.status_code.count` | `siteConfig.autoHealSetting.trigger.statusCodes.count` | siteConfig.autoHealRules.triggers.statusCodesRange[].count, siteConfig.autoHealRules.triggers.statusCodes[].count |  |
| `site_config.auto_heal_setting.trigger.status_code.interval` | `siteConfig.autoHealSetting.trigger.statusCodes.interval` | siteConfig.autoHealRules.triggers.statusCodesRange[].timeInterval, siteConfig.autoHealRules.triggers.statusCodes[].timeInterval |  |
| `site_config.auto_heal_setting.trigger.status_code.path` | `siteConfig.autoHealSetting.trigger.statusCodes.path` | siteConfig.autoHealRules.triggers.statusCodesRange[].path, siteConfig.autoHealRules.triggers.statusCodes[].path |  |
| `site_config.auto_heal_setting.trigger.status_code.status_code_range` | `siteConfig.autoHealSetting.trigger.statusCodes.statusCodeRange` | siteConfig.autoHealRules.triggers.statusCodesRange[].statusCodes, siteConfig.autoHealRules.triggers.statusCodes[].status |  |
| `site_config.auto_heal_setting.trigger.status_code.sub_status` | `siteConfig.autoHealSetting.trigger.statusCodes.subStatus` | siteConfig.autoHealRules.triggers.statusCodes[].subStatus |  |
| `site_config.auto_heal_setting.trigger.status_code.win32_status_code` | `siteConfig.autoHealSetting.trigger.statusCodes.win32StatusCode` | siteConfig.autoHealRules.triggers.statusCodes[].win32Status |  |
| `site_config.container_registry_managed_identity_client_id` | `siteConfig.containerRegistryManagedIdentityClientId` | siteConfig.acrUserManagedIdentityID |  |
| `site_config.container_registry_use_managed_identity` | `siteConfig.containerRegistryUseManagedIdentity` | siteConfig.acrUseManagedIdentityCreds | `false` |
| `site_config.cors` | `siteConfig.cors` | siteConfig.cors |  |
| `site_config.cors.allowed_origins` | `siteConfig.cors.allowedOrigins` | siteConfig.cors.allowedOrigins |  |
| `site_config.cors.support_credentials` | `siteConfig.cors.supportCredentials` | siteConfig.cors.supportCredentials | `false` |
| `site_config.default_documents` | `siteConfig.defaultDocuments` | siteConfig.defaultDocuments |  |
| `site_config.ftps_state` | `siteConfig.ftpsState` | siteConfig.ftpsState | `string(webapps.FtpsStateDisabled)` |
| `site_config.health_check_eviction_time_in_min` | `siteConfig.healthCheckEvictionTimeInMin` | — |  |
| `site_config.health_check_path` | `siteConfig.healthCheckPath` | siteConfig.healthCheckPath |  |
| `site_config.http2_enabled` | `siteConfig.http2Enabled` | siteConfig.http20Enabled | `false` |
| `site_config.ip_restriction` | `siteConfig.ipRestrictions` | siteConfig.ipSecurityRestrictions |  |
| `site_config.ip_restriction.action` | `siteConfig.ipRestrictions.action` | — | `"Allow"` |
| `site_config.ip_restriction.description` | `siteConfig.ipRestrictions.description` | — |  |
| `site_config.ip_restriction.headers` | `siteConfig.ipRestrictions.headers` | — |  |
| `site_config.ip_restriction.headers.x_azure_fdid` | `siteConfig.ipRestrictions.headers.xAzureFdids` | — |  |
| `site_config.ip_restriction.headers.x_fd_health_probe` | `siteConfig.ipRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_for` | `siteConfig.ipRestrictions.headers.xForwardedFors` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_host` | `siteConfig.ipRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.ip_restriction.ip_address` | `siteConfig.ipRestrictions.ipAddress` | — |  |
| `site_config.ip_restriction.name` | `siteConfig.ipRestrictions.name` | — |  |
| `site_config.ip_restriction.priority` | `siteConfig.ipRestrictions.priority` | — | `65000` |
| `site_config.ip_restriction.service_tag` | `siteConfig.ipRestrictions.serviceTag` | — |  |
| `site_config.ip_restriction.virtual_network_subnet_id` | `siteConfig.ipRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.ip_restriction_default_action` | `siteConfig.ipRestrictionDefaultAction` | siteConfig.ipSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.load_balancing_mode` | `siteConfig.loadBalancingMode` | siteConfig.loadBalancing | `"LeastRequests"` |
| `site_config.local_mysql_enabled` | `siteConfig.localMysqlEnabled` | siteConfig.localMySqlEnabled | `false` |
| `site_config.managed_pipeline_mode` | `siteConfig.managedPipelineMode` | siteConfig.managedPipelineMode | `string(webapps.ManagedPipelineModeIntegrated)` |
| `site_config.minimum_tls_cipher_suite` | `siteConfig.minimumTlsCipherSuite` | siteConfig.minTlsCipherSuite |  |
| `site_config.minimum_tls_version` | `siteConfig.minimumTlsVersion` | siteConfig.minTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.remote_debugging_enabled` | `siteConfig.remoteDebuggingEnabled` | siteConfig.remoteDebuggingEnabled | `false` |
| `site_config.remote_debugging_version` | `siteConfig.remoteDebuggingVersion` | siteConfig.remoteDebuggingVersion |  |
| `site_config.scm_ip_restriction` | `siteConfig.scmIpRestrictions` | siteConfig.scmIpSecurityRestrictions |  |
| `site_config.scm_ip_restriction.action` | `siteConfig.scmIpRestrictions.action` | — | `"Allow"` |
| `site_config.scm_ip_restriction.description` | `siteConfig.scmIpRestrictions.description` | — |  |
| `site_config.scm_ip_restriction.headers` | `siteConfig.scmIpRestrictions.headers` | — |  |
| `site_config.scm_ip_restriction.headers.x_azure_fdid` | `siteConfig.scmIpRestrictions.headers.xAzureFdids` | — |  |
| `site_config.scm_ip_restriction.headers.x_fd_health_probe` | `siteConfig.scmIpRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_for` | `siteConfig.scmIpRestrictions.headers.xForwardedFors` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_host` | `siteConfig.scmIpRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.scm_ip_restriction.ip_address` | `siteConfig.scmIpRestrictions.ipAddress` | — |  |
| `site_config.scm_ip_restriction.name` | `siteConfig.scmIpRestrictions.name` | — |  |
| `site_config.scm_ip_restriction.priority` | `siteConfig.scmIpRestrictions.priority` | — | `65000` |
| `site_config.scm_ip_restriction.service_tag` | `siteConfig.scmIpRestrictions.serviceTag` | — |  |
| `site_config.scm_ip_restriction.virtual_network_subnet_id` | `siteConfig.scmIpRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.scm_ip_restriction_default_action` | `siteConfig.scmIpRestrictionDefaultAction` | siteConfig.scmIpSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.scm_minimum_tls_version` | `siteConfig.scmMinimumTlsVersion` | siteConfig.scmMinTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.scm_use_main_ip_restriction` | `siteConfig.scmUseMainIpRestriction` | siteConfig.scmIpSecurityRestrictionsUseMain | `false` |
| `site_config.use_32_bit_worker` | `siteConfig.use32BitWorker` | siteConfig.use32BitWorkerProcess | `true` |
| `site_config.vnet_route_all_enabled` | `siteConfig.vnetRouteAllEnabled` | siteConfig.vnetRouteAllEnabled | `false` |
| `site_config.websockets_enabled` | `siteConfig.websocketsEnabled` | siteConfig.webSocketsEnabled | `false` |
| `site_config.worker_count` | `siteConfig.workerCount` | siteConfig.numberOfWorkers |  |
| `sticky_settings` | `stickySettings` | — |  |
| `sticky_settings.app_setting_names` | `stickySettings.appSettingNames` | — |  |
| `sticky_settings.connection_string_names` | `stickySettings.connectionStringNames` | — |  |
| `storage_account` | `storageAccounts` | — |  |
| `storage_account.access_key` | `storageAccounts.accessKey` | — |  |
| `storage_account.account_name` | `storageAccounts.accountName` | — |  |
| `storage_account.mount_path` | `storageAccounts.mountPath` | — |  |
| `storage_account.name` | `storageAccounts.name` | — |  |
| `storage_account.share_name` | `storageAccounts.shareName` | — |  |
| `storage_account.type` | `storageAccounts.type` | — |  |
| `tags` | `tags` | tags |  |
| `virtual_network_backup_restore_enabled` | `virtualNetworkBackupRestoreEnabled` | — | `false` |
| `virtual_network_subnet_id` | `virtualNetworkSubnetId` | virtualNetworkSubnetId |  |
| `vnet_image_pull_enabled` | `vnetImagePullEnabled` | — | `false` |
| `webdeploy_publish_basic_authentication_enabled` | `webdeployPublishBasicAuthenticationEnabled` | — | `true` |
| `zip_deploy_file` | `zipDeployFile` | — |  |

### azurerm_windows_web_app_slot (`azure:appservice/windowsWebAppSlot:WindowsWebAppSlot` → `WebAppSlot`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `app_service_id` | `appServiceId` | — |  |
| `app_settings` | `appSettings` | — |  |
| `auth_settings` | `authSettings` | — |  |
| `auth_settings.active_directory` | `authSettings.activeDirectory` | — |  |
| `auth_settings.active_directory.allowed_audiences` | `authSettings.activeDirectory.allowedAudiences` | — |  |
| `auth_settings.active_directory.client_id` | `authSettings.activeDirectory.clientId` | — |  |
| `auth_settings.active_directory.client_secret` | `authSettings.activeDirectory.clientSecret` | — |  |
| `auth_settings.active_directory.client_secret_setting_name` | `authSettings.activeDirectory.clientSecretSettingName` | — |  |
| `auth_settings.additional_login_parameters` | `authSettings.additionalLoginParameters` | — |  |
| `auth_settings.allowed_external_redirect_urls` | `authSettings.allowedExternalRedirectUrls` | — |  |
| `auth_settings.default_provider` | `authSettings.defaultProvider` | — |  |
| `auth_settings.enabled` | `authSettings.enabled` | — |  |
| `auth_settings.facebook` | `authSettings.facebook` | — |  |
| `auth_settings.facebook.app_id` | `authSettings.facebook.appId` | — |  |
| `auth_settings.facebook.app_secret` | `authSettings.facebook.appSecret` | — |  |
| `auth_settings.facebook.app_secret_setting_name` | `authSettings.facebook.appSecretSettingName` | — |  |
| `auth_settings.facebook.oauth_scopes` | `authSettings.facebook.oauthScopes` | — |  |
| `auth_settings.github` | `authSettings.github` | — |  |
| `auth_settings.github.client_id` | `authSettings.github.clientId` | — |  |
| `auth_settings.github.client_secret` | `authSettings.github.clientSecret` | — |  |
| `auth_settings.github.client_secret_setting_name` | `authSettings.github.clientSecretSettingName` | — |  |
| `auth_settings.google` | `authSettings.google` | — |  |
| `auth_settings.google.client_id` | `authSettings.google.clientId` | — |  |
| `auth_settings.google.client_secret` | `authSettings.google.clientSecret` | — |  |
| `auth_settings.google.client_secret_setting_name` | `authSettings.google.clientSecretSettingName` | — |  |
| `auth_settings.google.oauth_scopes` | `authSettings.google.oauthScopes` | — |  |
| `auth_settings.issuer` | `authSettings.issuer` | — |  |
| `auth_settings.microsoft` | `authSettings.microsoft` | — |  |
| `auth_settings.microsoft.client_id` | `authSettings.microsoft.clientId` | — |  |
| `auth_settings.microsoft.client_secret` | `authSettings.microsoft.clientSecret` | — |  |
| `auth_settings.microsoft.client_secret_setting_name` | `authSettings.microsoft.clientSecretSettingName` | — |  |
| `auth_settings.microsoft.oauth_scopes` | `authSettings.microsoft.oauthScopes` | — |  |
| `auth_settings.runtime_version` | `authSettings.runtimeVersion` | — |  |
| `auth_settings.token_refresh_extension_hours` | `authSettings.tokenRefreshExtensionHours` | — | `72` |
| `auth_settings.token_store_enabled` | `authSettings.tokenStoreEnabled` | — | `false` |
| `auth_settings.twitter` | `authSettings.twitter` | — |  |
| `auth_settings.twitter.consumer_key` | `authSettings.twitter.consumerKey` | — |  |
| `auth_settings.twitter.consumer_secret` | `authSettings.twitter.consumerSecret` | — |  |
| `auth_settings.twitter.consumer_secret_setting_name` | `authSettings.twitter.consumerSecretSettingName` | — |  |
| `auth_settings.unauthenticated_client_action` | `authSettings.unauthenticatedClientAction` | — |  |
| `auth_settings_v2` | `authSettingsV2` | — |  |
| `auth_settings_v2.active_directory_v2` | `authSettingsV2.activeDirectoryV2` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_applications` | `authSettingsV2.activeDirectoryV2.allowedApplications` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_audiences` | `authSettingsV2.activeDirectoryV2.allowedAudiences` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_groups` | `authSettingsV2.activeDirectoryV2.allowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_identities` | `authSettingsV2.activeDirectoryV2.allowedIdentities` | — |  |
| `auth_settings_v2.active_directory_v2.client_id` | `authSettingsV2.activeDirectoryV2.clientId` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_certificate_thumbprint` | `authSettingsV2.activeDirectoryV2.clientSecretCertificateThumbprint` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_setting_name` | `authSettingsV2.activeDirectoryV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_client_applications` | `authSettingsV2.activeDirectoryV2.jwtAllowedClientApplications` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_groups` | `authSettingsV2.activeDirectoryV2.jwtAllowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.login_parameters` | `authSettingsV2.activeDirectoryV2.loginParameters` | — |  |
| `auth_settings_v2.active_directory_v2.tenant_auth_endpoint` | `authSettingsV2.activeDirectoryV2.tenantAuthEndpoint` | — |  |
| `auth_settings_v2.active_directory_v2.www_authentication_disabled` | `authSettingsV2.activeDirectoryV2.wwwAuthenticationDisabled` | — |  |
| `auth_settings_v2.apple_v2` | `authSettingsV2.appleV2` | — |  |
| `auth_settings_v2.apple_v2.client_id` | `authSettingsV2.appleV2.clientId` | — |  |
| `auth_settings_v2.apple_v2.client_secret_setting_name` | `authSettingsV2.appleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.auth_enabled` | `authSettingsV2.authEnabled` | — |  |
| `auth_settings_v2.azure_static_web_app_v2` | `authSettingsV2.azureStaticWebAppV2` | — |  |
| `auth_settings_v2.azure_static_web_app_v2.client_id` | `authSettingsV2.azureStaticWebAppV2.clientId` | — |  |
| `auth_settings_v2.config_file_path` | `authSettingsV2.configFilePath` | — |  |
| `auth_settings_v2.custom_oidc_v2` | `authSettingsV2.customOidcV2s` | — |  |
| `auth_settings_v2.custom_oidc_v2.client_id` | `authSettingsV2.customOidcV2s.clientId` | — |  |
| `auth_settings_v2.custom_oidc_v2.name` | `authSettingsV2.customOidcV2s.name` | — |  |
| `auth_settings_v2.custom_oidc_v2.name_claim_type` | `authSettingsV2.customOidcV2s.nameClaimType` | — |  |
| `auth_settings_v2.custom_oidc_v2.openid_configuration_endpoint` | `authSettingsV2.customOidcV2s.openidConfigurationEndpoint` | — |  |
| `auth_settings_v2.custom_oidc_v2.scopes` | `authSettingsV2.customOidcV2s.scopes` | — |  |
| `auth_settings_v2.default_provider` | `authSettingsV2.defaultProvider` | — |  |
| `auth_settings_v2.excluded_paths` | `authSettingsV2.excludedPaths` | — |  |
| `auth_settings_v2.facebook_v2` | `authSettingsV2.facebookV2` | — |  |
| `auth_settings_v2.facebook_v2.app_id` | `authSettingsV2.facebookV2.appId` | — |  |
| `auth_settings_v2.facebook_v2.app_secret_setting_name` | `authSettingsV2.facebookV2.appSecretSettingName` | — |  |
| `auth_settings_v2.facebook_v2.graph_api_version` | `authSettingsV2.facebookV2.graphApiVersion` | — |  |
| `auth_settings_v2.facebook_v2.login_scopes` | `authSettingsV2.facebookV2.loginScopes` | — |  |
| `auth_settings_v2.forward_proxy_convention` | `authSettingsV2.forwardProxyConvention` | — | `string(webapps.ForwardProxyConventionNoProxy)` |
| `auth_settings_v2.forward_proxy_custom_host_header_name` | `authSettingsV2.forwardProxyCustomHostHeaderName` | — |  |
| `auth_settings_v2.forward_proxy_custom_scheme_header_name` | `authSettingsV2.forwardProxyCustomSchemeHeaderName` | — |  |
| `auth_settings_v2.github_v2` | `authSettingsV2.githubV2` | — |  |
| `auth_settings_v2.github_v2.client_id` | `authSettingsV2.githubV2.clientId` | — |  |
| `auth_settings_v2.github_v2.client_secret_setting_name` | `authSettingsV2.githubV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.github_v2.login_scopes` | `authSettingsV2.githubV2.loginScopes` | — |  |
| `auth_settings_v2.google_v2` | `authSettingsV2.googleV2` | — |  |
| `auth_settings_v2.google_v2.client_id` | `authSettingsV2.googleV2.clientId` | — |  |
| `auth_settings_v2.google_v2.client_secret_setting_name` | `authSettingsV2.googleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.google_v2.login_scopes` | `authSettingsV2.googleV2.loginScopes` | — |  |
| `auth_settings_v2.http_route_api_prefix` | `authSettingsV2.httpRouteApiPrefix` | — | `"/.auth"` |
| `auth_settings_v2.login` | `authSettingsV2.login` | — |  |
| `auth_settings_v2.login.allowed_external_redirect_urls` | `authSettingsV2.login.allowedExternalRedirectUrls` | — |  |
| `auth_settings_v2.login.cookie_expiration_convention` | `authSettingsV2.login.cookieExpirationConvention` | — | `string(webapps.CookieExpirationConventionFixedTime)` |
| `auth_settings_v2.login.cookie_expiration_time` | `authSettingsV2.login.cookieExpirationTime` | — | `"08:00:00"` |
| `auth_settings_v2.login.logout_endpoint` | `authSettingsV2.login.logoutEndpoint` | — |  |
| `auth_settings_v2.login.nonce_expiration_time` | `authSettingsV2.login.nonceExpirationTime` | — | `"00:05:00"` |
| `auth_settings_v2.login.preserve_url_fragments_for_logins` | `authSettingsV2.login.preserveUrlFragmentsForLogins` | — | `false` |
| `auth_settings_v2.login.token_refresh_extension_time` | `authSettingsV2.login.tokenRefreshExtensionTime` | — | `72` |
| `auth_settings_v2.login.token_store_enabled` | `authSettingsV2.login.tokenStoreEnabled` | — | `false` |
| `auth_settings_v2.login.token_store_path` | `authSettingsV2.login.tokenStorePath` | — |  |
| `auth_settings_v2.login.token_store_sas_setting_name` | `authSettingsV2.login.tokenStoreSasSettingName` | — |  |
| `auth_settings_v2.login.validate_nonce` | `authSettingsV2.login.validateNonce` | — | `true` |
| `auth_settings_v2.microsoft_v2` | `authSettingsV2.microsoftV2` | — |  |
| `auth_settings_v2.microsoft_v2.client_id` | `authSettingsV2.microsoftV2.clientId` | — |  |
| `auth_settings_v2.microsoft_v2.client_secret_setting_name` | `authSettingsV2.microsoftV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.microsoft_v2.login_scopes` | `authSettingsV2.microsoftV2.loginScopes` | — |  |
| `auth_settings_v2.require_authentication` | `authSettingsV2.requireAuthentication` | — |  |
| `auth_settings_v2.require_https` | `authSettingsV2.requireHttps` | — | `true` |
| `auth_settings_v2.runtime_version` | `authSettingsV2.runtimeVersion` | — | ``~1`` |
| `auth_settings_v2.twitter_v2` | `authSettingsV2.twitterV2` | — |  |
| `auth_settings_v2.twitter_v2.consumer_key` | `authSettingsV2.twitterV2.consumerKey` | — |  |
| `auth_settings_v2.twitter_v2.consumer_secret_setting_name` | `authSettingsV2.twitterV2.consumerSecretSettingName` | — |  |
| `auth_settings_v2.unauthenticated_action` | `authSettingsV2.unauthenticatedAction` | — | `string(webapps.UnauthenticatedClientActionV2RedirectToLoginPage)` |
| `backup` | `backup` | — |  |
| `backup.enabled` | `backup.enabled` | — | `true` |
| `backup.name` | `backup.name` | — |  |
| `backup.schedule` | `backup.schedule` | — |  |
| `backup.schedule.frequency_interval` | `backup.schedule.frequencyInterval` | — |  |
| `backup.schedule.frequency_unit` | `backup.schedule.frequencyUnit` | — |  |
| `backup.schedule.keep_at_least_one_backup` | `backup.schedule.keepAtLeastOneBackup` | — | `false` |
| `backup.schedule.retention_period_days` | `backup.schedule.retentionPeriodDays` | — | `30` |
| `backup.schedule.start_time` | `backup.schedule.startTime` | — |  |
| `backup.storage_account_url` | `backup.storageAccountUrl` | — |  |
| `client_affinity_enabled` | `clientAffinityEnabled` | clientAffinityEnabled | `false` |
| `client_certificate_enabled` | `clientCertificateEnabled` | clientCertEnabled | `false` |
| `client_certificate_exclusion_paths` | `clientCertificateExclusionPaths` | clientCertExclusionPaths |  |
| `client_certificate_mode` | `clientCertificateMode` | clientCertMode | `string(webapps.ClientCertModeRequired)` |
| `connection_string` | `connectionStrings` | — |  |
| `connection_string.name` | `connectionStrings.name` | — |  |
| `connection_string.type` | `connectionStrings.type` | — |  |
| `connection_string.value` | `connectionStrings.value` | — |  |
| `enabled` | `enabled` | enabled | `true` |
| `ftp_publish_basic_authentication_enabled` | `ftpPublishBasicAuthenticationEnabled` | — | `true` |
| `https_only` | `httpsOnly` | httpsOnly | `false` |
| `identity` | `identity` | identity |  |
| `key_vault_reference_identity_id` | `keyVaultReferenceIdentityId` | keyVaultReferenceIdentity |  |
| `logs` | `logs` | — |  |
| `logs.application_logs` | `logs.applicationLogs` | — |  |
| `logs.application_logs.azure_blob_storage` | `logs.applicationLogs.azureBlobStorage` | — |  |
| `logs.application_logs.azure_blob_storage.level` | `logs.applicationLogs.azureBlobStorage.level` | — |  |
| `logs.application_logs.azure_blob_storage.retention_in_days` | `logs.applicationLogs.azureBlobStorage.retentionInDays` | — |  |
| `logs.application_logs.azure_blob_storage.sas_url` | `logs.applicationLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.application_logs.file_system_level` | `logs.applicationLogs.fileSystemLevel` | — |  |
| `logs.detailed_error_messages` | `logs.detailedErrorMessages` | — | `false` |
| `logs.failed_request_tracing` | `logs.failedRequestTracing` | — | `false` |
| `logs.http_logs` | `logs.httpLogs` | — |  |
| `logs.http_logs.azure_blob_storage` | `logs.httpLogs.azureBlobStorage` | — |  |
| `logs.http_logs.azure_blob_storage.retention_in_days` | `logs.httpLogs.azureBlobStorage.retentionInDays` | — | `0` |
| `logs.http_logs.azure_blob_storage.sas_url` | `logs.httpLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.http_logs.file_system` | `logs.httpLogs.fileSystem` | — |  |
| `logs.http_logs.file_system.retention_in_days` | `logs.httpLogs.fileSystem.retentionInDays` | — |  |
| `logs.http_logs.file_system.retention_in_mb` | `logs.httpLogs.fileSystem.retentionInMb` | — |  |
| `name` | `name` | — |  |
| `public_network_access_enabled` | `publicNetworkAccessEnabled` | publicNetworkAccess | `true` |
| `service_plan_id` | `servicePlanId` | serverFarmId |  |
| `site_config` | `siteConfig` | — |  |
| `site_config.always_on` | `siteConfig.alwaysOn` | siteConfig.alwaysOn | `true` |
| `site_config.api_definition_url` | `siteConfig.apiDefinitionUrl` | siteConfig.apiDefinition.url |  |
| `site_config.api_management_api_id` | `siteConfig.apiManagementApiId` | siteConfig.apiManagementConfig.id |  |
| `site_config.app_command_line` | `siteConfig.appCommandLine` | siteConfig.appCommandLine |  |
| `site_config.application_stack` | `siteConfig.applicationStack` | — |  |
| `site_config.application_stack.current_stack` | `siteConfig.applicationStack.currentStack` | — |  |
| `site_config.application_stack.docker_image_name` | `siteConfig.applicationStack.dockerImageName` | — |  |
| `site_config.application_stack.docker_registry_password` | `siteConfig.applicationStack.dockerRegistryPassword` | — |  |
| `site_config.application_stack.docker_registry_url` | `siteConfig.applicationStack.dockerRegistryUrl` | — |  |
| `site_config.application_stack.docker_registry_username` | `siteConfig.applicationStack.dockerRegistryUsername` | — |  |
| `site_config.application_stack.dotnet_core_version` | `siteConfig.applicationStack.dotnetCoreVersion` | siteConfig.netFrameworkVersion |  |
| `site_config.application_stack.dotnet_version` | `siteConfig.applicationStack.dotnetVersion` | siteConfig.netFrameworkVersion |  |
| `site_config.application_stack.java_embedded_server_enabled` | `siteConfig.applicationStack.javaEmbeddedServerEnabled` | — |  |
| `site_config.application_stack.java_version` | `siteConfig.applicationStack.javaVersion` | siteConfig.javaVersion |  |
| `site_config.application_stack.node_version` | `siteConfig.applicationStack.nodeVersion` | — |  |
| `site_config.application_stack.php_version` | `siteConfig.applicationStack.phpVersion` | siteConfig.phpVersion |  |
| `site_config.application_stack.python` | `siteConfig.applicationStack.python` | — | `false` |
| `site_config.application_stack.tomcat_version` | `siteConfig.applicationStack.tomcatVersion` | siteConfig.javaContainerVersion |  |
| `site_config.auto_heal_setting` | `siteConfig.autoHealSetting` | siteConfig.autoHealRules |  |
| `site_config.auto_heal_setting.action` | `siteConfig.autoHealSetting.action` | — |  |
| `site_config.auto_heal_setting.action.action_type` | `siteConfig.autoHealSetting.action.actionType` | siteConfig.autoHealRules.actions.actionType |  |
| `site_config.auto_heal_setting.action.custom_action` | `siteConfig.autoHealSetting.action.customAction` | — |  |
| `site_config.auto_heal_setting.action.custom_action.executable` | `siteConfig.autoHealSetting.action.customAction.executable` | siteConfig.autoHealRules.actions.customAction.exe |  |
| `site_config.auto_heal_setting.action.custom_action.parameters` | `siteConfig.autoHealSetting.action.customAction.parameters` | siteConfig.autoHealRules.actions.customAction.parameters |  |
| `site_config.auto_heal_setting.action.minimum_process_execution_time` | `siteConfig.autoHealSetting.action.minimumProcessExecutionTime` | siteConfig.autoHealRules.actions.minProcessExecutionTime |  |
| `site_config.auto_heal_setting.trigger` | `siteConfig.autoHealSetting.trigger` | — |  |
| `site_config.auto_heal_setting.trigger.private_memory_kb` | `siteConfig.autoHealSetting.trigger.privateMemoryKb` | siteConfig.autoHealRules.triggers.privateBytesInKB |  |
| `site_config.auto_heal_setting.trigger.requests` | `siteConfig.autoHealSetting.trigger.requests` | siteConfig.autoHealRules.triggers.requests.count, siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.requests.count` | `siteConfig.autoHealSetting.trigger.requests.count` | siteConfig.autoHealRules.triggers.requests.count |  |
| `site_config.auto_heal_setting.trigger.requests.interval` | `siteConfig.autoHealSetting.trigger.requests.interval` | siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request` | `siteConfig.autoHealSetting.trigger.slowRequest` | — |  |
| `site_config.auto_heal_setting.trigger.slow_request.count` | `siteConfig.autoHealSetting.trigger.slowRequest.count` | siteConfig.autoHealRules.triggers.slowRequests.count |  |
| `site_config.auto_heal_setting.trigger.slow_request.interval` | `siteConfig.autoHealSetting.trigger.slowRequest.interval` | siteConfig.autoHealRules.triggers.slowRequests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request.time_taken` | `siteConfig.autoHealSetting.trigger.slowRequest.timeTaken` | siteConfig.autoHealRules.triggers.slowRequests.timeTaken |  |
| `site_config.auto_heal_setting.trigger.status_code` | `siteConfig.autoHealSetting.trigger.statusCodes` | — |  |
| `site_config.auto_heal_setting.trigger.status_code.count` | `siteConfig.autoHealSetting.trigger.statusCodes.count` | siteConfig.autoHealRules.triggers.statusCodesRange[].count, siteConfig.autoHealRules.triggers.statusCodes[].count |  |
| `site_config.auto_heal_setting.trigger.status_code.interval` | `siteConfig.autoHealSetting.trigger.statusCodes.interval` | siteConfig.autoHealRules.triggers.statusCodesRange[].timeInterval, siteConfig.autoHealRules.triggers.statusCodes[].timeInterval |  |
| `site_config.auto_heal_setting.trigger.status_code.path` | `siteConfig.autoHealSetting.trigger.statusCodes.path` | siteConfig.autoHealRules.triggers.statusCodesRange[].path, siteConfig.autoHealRules.triggers.statusCodes[].path |  |
| `site_config.auto_heal_setting.trigger.status_code.status_code_range` | `siteConfig.autoHealSetting.trigger.statusCodes.statusCodeRange` | siteConfig.autoHealRules.triggers.statusCodesRange[].statusCodes, siteConfig.autoHealRules.triggers.statusCodes[].status |  |
| `site_config.auto_heal_setting.trigger.status_code.sub_status` | `siteConfig.autoHealSetting.trigger.statusCodes.subStatus` | siteConfig.autoHealRules.triggers.statusCodes[].subStatus |  |
| `site_config.auto_heal_setting.trigger.status_code.win32_status_code` | `siteConfig.autoHealSetting.trigger.statusCodes.win32StatusCode` | siteConfig.autoHealRules.triggers.statusCodes[].win32Status |  |
| `site_config.auto_swap_slot_name` | `siteConfig.autoSwapSlotName` | siteConfig.autoSwapSlotName |  |
| `site_config.container_registry_managed_identity_client_id` | `siteConfig.containerRegistryManagedIdentityClientId` | siteConfig.acrUserManagedIdentityID |  |
| `site_config.container_registry_use_managed_identity` | `siteConfig.containerRegistryUseManagedIdentity` | siteConfig.acrUseManagedIdentityCreds | `false` |
| `site_config.cors` | `siteConfig.cors` | siteConfig.cors |  |
| `site_config.cors.allowed_origins` | `siteConfig.cors.allowedOrigins` | siteConfig.cors.allowedOrigins |  |
| `site_config.cors.support_credentials` | `siteConfig.cors.supportCredentials` | siteConfig.cors.supportCredentials | `false` |
| `site_config.default_documents` | `siteConfig.defaultDocuments` | siteConfig.defaultDocuments |  |
| `site_config.ftps_state` | `siteConfig.ftpsState` | siteConfig.ftpsState | `string(webapps.FtpsStateDisabled)` |
| `site_config.health_check_eviction_time_in_min` | `siteConfig.healthCheckEvictionTimeInMin` | — |  |
| `site_config.health_check_path` | `siteConfig.healthCheckPath` | siteConfig.healthCheckPath |  |
| `site_config.http2_enabled` | `siteConfig.http2Enabled` | siteConfig.http20Enabled | `false` |
| `site_config.ip_restriction` | `siteConfig.ipRestrictions` | siteConfig.ipSecurityRestrictions |  |
| `site_config.ip_restriction.action` | `siteConfig.ipRestrictions.action` | — | `"Allow"` |
| `site_config.ip_restriction.description` | `siteConfig.ipRestrictions.description` | — |  |
| `site_config.ip_restriction.headers` | `siteConfig.ipRestrictions.headers` | — |  |
| `site_config.ip_restriction.headers.x_azure_fdid` | `siteConfig.ipRestrictions.headers.xAzureFdids` | — |  |
| `site_config.ip_restriction.headers.x_fd_health_probe` | `siteConfig.ipRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_for` | `siteConfig.ipRestrictions.headers.xForwardedFors` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_host` | `siteConfig.ipRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.ip_restriction.ip_address` | `siteConfig.ipRestrictions.ipAddress` | — |  |
| `site_config.ip_restriction.name` | `siteConfig.ipRestrictions.name` | — |  |
| `site_config.ip_restriction.priority` | `siteConfig.ipRestrictions.priority` | — | `65000` |
| `site_config.ip_restriction.service_tag` | `siteConfig.ipRestrictions.serviceTag` | — |  |
| `site_config.ip_restriction.virtual_network_subnet_id` | `siteConfig.ipRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.ip_restriction_default_action` | `siteConfig.ipRestrictionDefaultAction` | siteConfig.ipSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.load_balancing_mode` | `siteConfig.loadBalancingMode` | siteConfig.loadBalancing | `string(webapps.SiteLoadBalancingLeastRequests)` |
| `site_config.local_mysql_enabled` | `siteConfig.localMysqlEnabled` | siteConfig.localMySqlEnabled | `false` |
| `site_config.managed_pipeline_mode` | `siteConfig.managedPipelineMode` | siteConfig.managedPipelineMode | `string(webapps.ManagedPipelineModeIntegrated)` |
| `site_config.minimum_tls_cipher_suite` | `siteConfig.minimumTlsCipherSuite` | siteConfig.minTlsCipherSuite |  |
| `site_config.minimum_tls_version` | `siteConfig.minimumTlsVersion` | siteConfig.minTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.remote_debugging_enabled` | `siteConfig.remoteDebuggingEnabled` | siteConfig.remoteDebuggingEnabled | `false` |
| `site_config.remote_debugging_version` | `siteConfig.remoteDebuggingVersion` | siteConfig.remoteDebuggingVersion |  |
| `site_config.scm_ip_restriction` | `siteConfig.scmIpRestrictions` | siteConfig.scmIpSecurityRestrictions |  |
| `site_config.scm_ip_restriction.action` | `siteConfig.scmIpRestrictions.action` | — | `"Allow"` |
| `site_config.scm_ip_restriction.description` | `siteConfig.scmIpRestrictions.description` | — |  |
| `site_config.scm_ip_restriction.headers` | `siteConfig.scmIpRestrictions.headers` | — |  |
| `site_config.scm_ip_restriction.headers.x_azure_fdid` | `siteConfig.scmIpRestrictions.headers.xAzureFdids` | — |  |
| `site_config.scm_ip_restriction.headers.x_fd_health_probe` | `siteConfig.scmIpRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_for` | `siteConfig.scmIpRestrictions.headers.xForwardedFors` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_host` | `siteConfig.scmIpRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.scm_ip_restriction.ip_address` | `siteConfig.scmIpRestrictions.ipAddress` | — |  |
| `site_config.scm_ip_restriction.name` | `siteConfig.scmIpRestrictions.name` | — |  |
| `site_config.scm_ip_restriction.priority` | `siteConfig.scmIpRestrictions.priority` | — | `65000` |
| `site_config.scm_ip_restriction.service_tag` | `siteConfig.scmIpRestrictions.serviceTag` | — |  |
| `site_config.scm_ip_restriction.virtual_network_subnet_id` | `siteConfig.scmIpRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.scm_ip_restriction_default_action` | `siteConfig.scmIpRestrictionDefaultAction` | siteConfig.scmIpSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.scm_minimum_tls_version` | `siteConfig.scmMinimumTlsVersion` | siteConfig.scmMinTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.scm_use_main_ip_restriction` | `siteConfig.scmUseMainIpRestriction` | siteConfig.scmIpSecurityRestrictionsUseMain | `false` |
| `site_config.use_32_bit_worker` | `siteConfig.use32BitWorker` | siteConfig.use32BitWorkerProcess |  |
| `site_config.virtual_application` | `siteConfig.virtualApplications` | siteConfig.virtualApplications |  |
| `site_config.virtual_application.physical_path` | `siteConfig.virtualApplications.physicalPath` | siteConfig.virtualApplications[].physicalPath |  |
| `site_config.virtual_application.preload` | `siteConfig.virtualApplications.preload` | siteConfig.virtualApplications[].preloadEnabled |  |
| `site_config.virtual_application.virtual_directory` | `siteConfig.virtualApplications.virtualDirectories` | — |  |
| `site_config.virtual_application.virtual_directory.physical_path` | `siteConfig.virtualApplications.virtualDirectories.physicalPath` | siteConfig.virtualApplications[].virtualDirectories[].physicalPath |  |
| `site_config.virtual_application.virtual_directory.virtual_path` | `siteConfig.virtualApplications.virtualDirectories.virtualPath` | siteConfig.virtualApplications[].virtualDirectories[].virtualPath |  |
| `site_config.virtual_application.virtual_path` | `siteConfig.virtualApplications.virtualPath` | siteConfig.virtualApplications[].virtualPath |  |
| `site_config.vnet_route_all_enabled` | `siteConfig.vnetRouteAllEnabled` | siteConfig.vnetRouteAllEnabled | `false` |
| `site_config.websockets_enabled` | `siteConfig.websocketsEnabled` | siteConfig.webSocketsEnabled | `false` |
| `site_config.worker_count` | `siteConfig.workerCount` | siteConfig.numberOfWorkers |  |
| `storage_account` | `storageAccounts` | — |  |
| `storage_account.access_key` | `storageAccounts.accessKey` | — |  |
| `storage_account.account_name` | `storageAccounts.accountName` | — |  |
| `storage_account.mount_path` | `storageAccounts.mountPath` | — |  |
| `storage_account.name` | `storageAccounts.name` | — |  |
| `storage_account.share_name` | `storageAccounts.shareName` | — |  |
| `storage_account.type` | `storageAccounts.type` | — |  |
| `tags` | `tags` | tags |  |
| `virtual_network_backup_restore_enabled` | `virtualNetworkBackupRestoreEnabled` | — | `false` |
| `virtual_network_image_pull_enabled` | `virtualNetworkImagePullEnabled` | — | `false` |
| `virtual_network_subnet_id` | `virtualNetworkSubnetId` | virtualNetworkSubnetId |  |
| `webdeploy_publish_basic_authentication_enabled` | `webdeployPublishBasicAuthenticationEnabled` | — | `true` |
| `zip_deploy_file` | `zipDeployFile` | — |  |

### azurerm_linux_web_app_slot (`azure:appservice/linuxWebAppSlot:LinuxWebAppSlot` → `WebAppSlot`)

| TF attribute | Pulumi input | azure-native input(s) | Default |
|---|---|---|---|
| `app_service_id` | `appServiceId` | — |  |
| `app_settings` | `appSettings` | — |  |
| `auth_settings` | `authSettings` | — |  |
| `auth_settings.active_directory` | `authSettings.activeDirectory` | — |  |
| `auth_settings.active_directory.allowed_audiences` | `authSettings.activeDirectory.allowedAudiences` | — |  |
| `auth_settings.active_directory.client_id` | `authSettings.activeDirectory.clientId` | — |  |
| `auth_settings.active_directory.client_secret` | `authSettings.activeDirectory.clientSecret` | — |  |
| `auth_settings.active_directory.client_secret_setting_name` | `authSettings.activeDirectory.clientSecretSettingName` | — |  |
| `auth_settings.additional_login_parameters` | `authSettings.additionalLoginParameters` | — |  |
| `auth_settings.allowed_external_redirect_urls` | `authSettings.allowedExternalRedirectUrls` | — |  |
| `auth_settings.default_provider` | `authSettings.defaultProvider` | — |  |
| `auth_settings.enabled` | `authSettings.enabled` | — |  |
| `auth_settings.facebook` | `authSettings.facebook` | — |  |
| `auth_settings.facebook.app_id` | `authSettings.facebook.appId` | — |  |
| `auth_settings.facebook.app_secret` | `authSettings.facebook.appSecret` | — |  |
| `auth_settings.facebook.app_secret_setting_name` | `authSettings.facebook.appSecretSettingName` | — |  |
| `auth_settings.facebook.oauth_scopes` | `authSettings.facebook.oauthScopes` | — |  |
| `auth_settings.github` | `authSettings.github` | — |  |
| `auth_settings.github.client_id` | `authSettings.github.clientId` | — |  |
| `auth_settings.github.client_secret` | `authSettings.github.clientSecret` | — |  |
| `auth_settings.github.client_secret_setting_name` | `authSettings.github.clientSecretSettingName` | — |  |
| `auth_settings.google` | `authSettings.google` | — |  |
| `auth_settings.google.client_id` | `authSettings.google.clientId` | — |  |
| `auth_settings.google.client_secret` | `authSettings.google.clientSecret` | — |  |
| `auth_settings.google.client_secret_setting_name` | `authSettings.google.clientSecretSettingName` | — |  |
| `auth_settings.google.oauth_scopes` | `authSettings.google.oauthScopes` | — |  |
| `auth_settings.issuer` | `authSettings.issuer` | — |  |
| `auth_settings.microsoft` | `authSettings.microsoft` | — |  |
| `auth_settings.microsoft.client_id` | `authSettings.microsoft.clientId` | — |  |
| `auth_settings.microsoft.client_secret` | `authSettings.microsoft.clientSecret` | — |  |
| `auth_settings.microsoft.client_secret_setting_name` | `authSettings.microsoft.clientSecretSettingName` | — |  |
| `auth_settings.microsoft.oauth_scopes` | `authSettings.microsoft.oauthScopes` | — |  |
| `auth_settings.runtime_version` | `authSettings.runtimeVersion` | — |  |
| `auth_settings.token_refresh_extension_hours` | `authSettings.tokenRefreshExtensionHours` | — | `72` |
| `auth_settings.token_store_enabled` | `authSettings.tokenStoreEnabled` | — | `false` |
| `auth_settings.twitter` | `authSettings.twitter` | — |  |
| `auth_settings.twitter.consumer_key` | `authSettings.twitter.consumerKey` | — |  |
| `auth_settings.twitter.consumer_secret` | `authSettings.twitter.consumerSecret` | — |  |
| `auth_settings.twitter.consumer_secret_setting_name` | `authSettings.twitter.consumerSecretSettingName` | — |  |
| `auth_settings.unauthenticated_client_action` | `authSettings.unauthenticatedClientAction` | — |  |
| `auth_settings_v2` | `authSettingsV2` | — |  |
| `auth_settings_v2.active_directory_v2` | `authSettingsV2.activeDirectoryV2` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_applications` | `authSettingsV2.activeDirectoryV2.allowedApplications` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_audiences` | `authSettingsV2.activeDirectoryV2.allowedAudiences` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_groups` | `authSettingsV2.activeDirectoryV2.allowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.allowed_identities` | `authSettingsV2.activeDirectoryV2.allowedIdentities` | — |  |
| `auth_settings_v2.active_directory_v2.client_id` | `authSettingsV2.activeDirectoryV2.clientId` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_certificate_thumbprint` | `authSettingsV2.activeDirectoryV2.clientSecretCertificateThumbprint` | — |  |
| `auth_settings_v2.active_directory_v2.client_secret_setting_name` | `authSettingsV2.activeDirectoryV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_client_applications` | `authSettingsV2.activeDirectoryV2.jwtAllowedClientApplications` | — |  |
| `auth_settings_v2.active_directory_v2.jwt_allowed_groups` | `authSettingsV2.activeDirectoryV2.jwtAllowedGroups` | — |  |
| `auth_settings_v2.active_directory_v2.login_parameters` | `authSettingsV2.activeDirectoryV2.loginParameters` | — |  |
| `auth_settings_v2.active_directory_v2.tenant_auth_endpoint` | `authSettingsV2.activeDirectoryV2.tenantAuthEndpoint` | — |  |
| `auth_settings_v2.active_directory_v2.www_authentication_disabled` | `authSettingsV2.activeDirectoryV2.wwwAuthenticationDisabled` | — |  |
| `auth_settings_v2.apple_v2` | `authSettingsV2.appleV2` | — |  |
| `auth_settings_v2.apple_v2.client_id` | `authSettingsV2.appleV2.clientId` | — |  |
| `auth_settings_v2.apple_v2.client_secret_setting_name` | `authSettingsV2.appleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.auth_enabled` | `authSettingsV2.authEnabled` | — |  |
| `auth_settings_v2.azure_static_web_app_v2` | `authSettingsV2.azureStaticWebAppV2` | — |  |
| `auth_settings_v2.azure_static_web_app_v2.client_id` | `authSettingsV2.azureStaticWebAppV2.clientId` | — |  |
| `auth_settings_v2.config_file_path` | `authSettingsV2.configFilePath` | — |  |
| `auth_settings_v2.custom_oidc_v2` | `authSettingsV2.customOidcV2s` | — |  |
| `auth_settings_v2.custom_oidc_v2.client_id` | `authSettingsV2.customOidcV2s.clientId` | — |  |
| `auth_settings_v2.custom_oidc_v2.name` | `authSettingsV2.customOidcV2s.name` | — |  |
| `auth_settings_v2.custom_oidc_v2.name_claim_type` | `authSettingsV2.customOidcV2s.nameClaimType` | — |  |
| `auth_settings_v2.custom_oidc_v2.openid_configuration_endpoint` | `authSettingsV2.customOidcV2s.openidConfigurationEndpoint` | — |  |
| `auth_settings_v2.custom_oidc_v2.scopes` | `authSettingsV2.customOidcV2s.scopes` | — |  |
| `auth_settings_v2.default_provider` | `authSettingsV2.defaultProvider` | — |  |
| `auth_settings_v2.excluded_paths` | `authSettingsV2.excludedPaths` | — |  |
| `auth_settings_v2.facebook_v2` | `authSettingsV2.facebookV2` | — |  |
| `auth_settings_v2.facebook_v2.app_id` | `authSettingsV2.facebookV2.appId` | — |  |
| `auth_settings_v2.facebook_v2.app_secret_setting_name` | `authSettingsV2.facebookV2.appSecretSettingName` | — |  |
| `auth_settings_v2.facebook_v2.graph_api_version` | `authSettingsV2.facebookV2.graphApiVersion` | — |  |
| `auth_settings_v2.facebook_v2.login_scopes` | `authSettingsV2.facebookV2.loginScopes` | — |  |
| `auth_settings_v2.forward_proxy_convention` | `authSettingsV2.forwardProxyConvention` | — | `string(webapps.ForwardProxyConventionNoProxy)` |
| `auth_settings_v2.forward_proxy_custom_host_header_name` | `authSettingsV2.forwardProxyCustomHostHeaderName` | — |  |
| `auth_settings_v2.forward_proxy_custom_scheme_header_name` | `authSettingsV2.forwardProxyCustomSchemeHeaderName` | — |  |
| `auth_settings_v2.github_v2` | `authSettingsV2.githubV2` | — |  |
| `auth_settings_v2.github_v2.client_id` | `authSettingsV2.githubV2.clientId` | — |  |
| `auth_settings_v2.github_v2.client_secret_setting_name` | `authSettingsV2.githubV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.github_v2.login_scopes` | `authSettingsV2.githubV2.loginScopes` | — |  |
| `auth_settings_v2.google_v2` | `authSettingsV2.googleV2` | — |  |
| `auth_settings_v2.google_v2.client_id` | `authSettingsV2.googleV2.clientId` | — |  |
| `auth_settings_v2.google_v2.client_secret_setting_name` | `authSettingsV2.googleV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.google_v2.login_scopes` | `authSettingsV2.googleV2.loginScopes` | — |  |
| `auth_settings_v2.http_route_api_prefix` | `authSettingsV2.httpRouteApiPrefix` | — | `"/.auth"` |
| `auth_settings_v2.login` | `authSettingsV2.login` | — |  |
| `auth_settings_v2.login.allowed_external_redirect_urls` | `authSettingsV2.login.allowedExternalRedirectUrls` | — |  |
| `auth_settings_v2.login.cookie_expiration_convention` | `authSettingsV2.login.cookieExpirationConvention` | — | `string(webapps.CookieExpirationConventionFixedTime)` |
| `auth_settings_v2.login.cookie_expiration_time` | `authSettingsV2.login.cookieExpirationTime` | — | `"08:00:00"` |
| `auth_settings_v2.login.logout_endpoint` | `authSettingsV2.login.logoutEndpoint` | — |  |
| `auth_settings_v2.login.nonce_expiration_time` | `authSettingsV2.login.nonceExpirationTime` | — | `"00:05:00"` |
| `auth_settings_v2.login.preserve_url_fragments_for_logins` | `authSettingsV2.login.preserveUrlFragmentsForLogins` | — | `false` |
| `auth_settings_v2.login.token_refresh_extension_time` | `authSettingsV2.login.tokenRefreshExtensionTime` | — | `72` |
| `auth_settings_v2.login.token_store_enabled` | `authSettingsV2.login.tokenStoreEnabled` | — | `false` |
| `auth_settings_v2.login.token_store_path` | `authSettingsV2.login.tokenStorePath` | — |  |
| `auth_settings_v2.login.token_store_sas_setting_name` | `authSettingsV2.login.tokenStoreSasSettingName` | — |  |
| `auth_settings_v2.login.validate_nonce` | `authSettingsV2.login.validateNonce` | — | `true` |
| `auth_settings_v2.microsoft_v2` | `authSettingsV2.microsoftV2` | — |  |
| `auth_settings_v2.microsoft_v2.client_id` | `authSettingsV2.microsoftV2.clientId` | — |  |
| `auth_settings_v2.microsoft_v2.client_secret_setting_name` | `authSettingsV2.microsoftV2.clientSecretSettingName` | — |  |
| `auth_settings_v2.microsoft_v2.login_scopes` | `authSettingsV2.microsoftV2.loginScopes` | — |  |
| `auth_settings_v2.require_authentication` | `authSettingsV2.requireAuthentication` | — |  |
| `auth_settings_v2.require_https` | `authSettingsV2.requireHttps` | — | `true` |
| `auth_settings_v2.runtime_version` | `authSettingsV2.runtimeVersion` | — | ``~1`` |
| `auth_settings_v2.twitter_v2` | `authSettingsV2.twitterV2` | — |  |
| `auth_settings_v2.twitter_v2.consumer_key` | `authSettingsV2.twitterV2.consumerKey` | — |  |
| `auth_settings_v2.twitter_v2.consumer_secret_setting_name` | `authSettingsV2.twitterV2.consumerSecretSettingName` | — |  |
| `auth_settings_v2.unauthenticated_action` | `authSettingsV2.unauthenticatedAction` | — | `string(webapps.UnauthenticatedClientActionV2RedirectToLoginPage)` |
| `backup` | `backup` | — |  |
| `backup.enabled` | `backup.enabled` | — | `true` |
| `backup.name` | `backup.name` | — |  |
| `backup.schedule` | `backup.schedule` | — |  |
| `backup.schedule.frequency_interval` | `backup.schedule.frequencyInterval` | — |  |
| `backup.schedule.frequency_unit` | `backup.schedule.frequencyUnit` | — |  |
| `backup.schedule.keep_at_least_one_backup` | `backup.schedule.keepAtLeastOneBackup` | — | `false` |
| `backup.schedule.retention_period_days` | `backup.schedule.retentionPeriodDays` | — | `30` |
| `backup.schedule.start_time` | `backup.schedule.startTime` | — |  |
| `backup.storage_account_url` | `backup.storageAccountUrl` | — |  |
| `client_affinity_enabled` | `clientAffinityEnabled` | clientAffinityEnabled | `false` |
| `client_certificate_enabled` | `clientCertificateEnabled` | clientCertEnabled | `false` |
| `client_certificate_exclusion_paths` | `clientCertificateExclusionPaths` | clientCertExclusionPaths |  |
| `client_certificate_mode` | `clientCertificateMode` | clientCertMode | `"Required"` |
| `connection_string` | `connectionStrings` | — |  |
| `connection_string.name` | `connectionStrings.name` | — |  |
| `connection_string.type` | `connectionStrings.type` | — |  |
| `connection_string.value` | `connectionStrings.value` | — |  |
| `enabled` | `enabled` | enabled | `true` |
| `ftp_publish_basic_authentication_enabled` | `ftpPublishBasicAuthenticationEnabled` | — | `true` |
| `https_only` | `httpsOnly` | httpsOnly | `false` |
| `identity` | `identity` | identity |  |
| `key_vault_reference_identity_id` | `keyVaultReferenceIdentityId` | keyVaultReferenceIdentity |  |
| `logs` | `logs` | — |  |
| `logs.application_logs` | `logs.applicationLogs` | — |  |
| `logs.application_logs.azure_blob_storage` | `logs.applicationLogs.azureBlobStorage` | — |  |
| `logs.application_logs.azure_blob_storage.level` | `logs.applicationLogs.azureBlobStorage.level` | — |  |
| `logs.application_logs.azure_blob_storage.retention_in_days` | `logs.applicationLogs.azureBlobStorage.retentionInDays` | — |  |
| `logs.application_logs.azure_blob_storage.sas_url` | `logs.applicationLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.application_logs.file_system_level` | `logs.applicationLogs.fileSystemLevel` | — |  |
| `logs.detailed_error_messages` | `logs.detailedErrorMessages` | — | `false` |
| `logs.failed_request_tracing` | `logs.failedRequestTracing` | — | `false` |
| `logs.http_logs` | `logs.httpLogs` | — |  |
| `logs.http_logs.azure_blob_storage` | `logs.httpLogs.azureBlobStorage` | — |  |
| `logs.http_logs.azure_blob_storage.retention_in_days` | `logs.httpLogs.azureBlobStorage.retentionInDays` | — | `0` |
| `logs.http_logs.azure_blob_storage.sas_url` | `logs.httpLogs.azureBlobStorage.sasUrl` | — |  |
| `logs.http_logs.file_system` | `logs.httpLogs.fileSystem` | — |  |
| `logs.http_logs.file_system.retention_in_days` | `logs.httpLogs.fileSystem.retentionInDays` | — |  |
| `logs.http_logs.file_system.retention_in_mb` | `logs.httpLogs.fileSystem.retentionInMb` | — |  |
| `name` | `name` | — |  |
| `public_network_access_enabled` | `publicNetworkAccessEnabled` | publicNetworkAccess | `true` |
| `service_plan_id` | `servicePlanId` | serverFarmId |  |
| `site_config` | `siteConfig` | — |  |
| `site_config.always_on` | `siteConfig.alwaysOn` | siteConfig.alwaysOn | `true` |
| `site_config.api_definition_url` | `siteConfig.apiDefinitionUrl` | siteConfig.apiDefinition.url |  |
| `site_config.api_management_api_id` | `siteConfig.apiManagementApiId` | siteConfig.apiManagementConfig.id |  |
| `site_config.app_command_line` | `siteConfig.appCommandLine` | siteConfig.appCommandLine |  |
| `site_config.application_stack` | `siteConfig.applicationStack` | — |  |
| `site_config.application_stack.docker_image_name` | `siteConfig.applicationStack.dockerImageName` | — |  |
| `site_config.application_stack.docker_registry_password` | `siteConfig.applicationStack.dockerRegistryPassword` | — |  |
| `site_config.application_stack.docker_registry_url` | `siteConfig.applicationStack.dockerRegistryUrl` | — |  |
| `site_config.application_stack.docker_registry_username` | `siteConfig.applicationStack.dockerRegistryUsername` | — |  |
| `site_config.application_stack.dotnet_version` | `siteConfig.applicationStack.dotnetVersion` | — |  |
| `site_config.application_stack.go_version` | `siteConfig.applicationStack.goVersion` | — |  |
| `site_config.application_stack.java_server` | `siteConfig.applicationStack.javaServer` | — |  |
| `site_config.application_stack.java_server_version` | `siteConfig.applicationStack.javaServerVersion` | — |  |
| `site_config.application_stack.java_version` | `siteConfig.applicationStack.javaVersion` | — |  |
| `site_config.application_stack.node_version` | `siteConfig.applicationStack.nodeVersion` | — |  |
| `site_config.application_stack.php_version` | `siteConfig.applicationStack.phpVersion` | — |  |
| `site_config.application_stack.python_version` | `siteConfig.applicationStack.pythonVersion` | — |  |
| `site_config.auto_heal_setting` | `siteConfig.autoHealSetting` | siteConfig.autoHealRules |  |
| `site_config.auto_heal_setting.action` | `siteConfig.autoHealSetting.action` | siteConfig.autoHealRules.actions.actionType, siteConfig.autoHealRules.actions.minProcessExecutionTime |  |
| `site_config.auto_heal_setting.action.action_type` | `siteConfig.autoHealSetting.action.actionType` | siteConfig.autoHealRules.actions.actionType |  |
| `site_config.auto_heal_setting.action.minimum_process_execution_time` | `siteConfig.autoHealSetting.action.minimumProcessExecutionTime` | siteConfig.autoHealRules.actions.minProcessExecutionTime |  |
| `site_config.auto_heal_setting.trigger` | `siteConfig.autoHealSetting.trigger` | — |  |
| `site_config.auto_heal_setting.trigger.requests` | `siteConfig.autoHealSetting.trigger.requests` | siteConfig.autoHealRules.triggers.requests.count, siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.requests.count` | `siteConfig.autoHealSetting.trigger.requests.count` | siteConfig.autoHealRules.triggers.requests.count |  |
| `site_config.auto_heal_setting.trigger.requests.interval` | `siteConfig.autoHealSetting.trigger.requests.interval` | siteConfig.autoHealRules.triggers.requests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request` | `siteConfig.autoHealSetting.trigger.slowRequest` | — |  |
| `site_config.auto_heal_setting.trigger.slow_request.count` | `siteConfig.autoHealSetting.trigger.slowRequest.count` | siteConfig.autoHealRules.triggers.slowRequests.count |  |
| `site_config.auto_heal_setting.trigger.slow_request.interval` | `siteConfig.autoHealSetting.trigger.slowRequest.interval` | siteConfig.autoHealRules.triggers.slowRequests.timeInterval |  |
| `site_config.auto_heal_setting.trigger.slow_request.time_taken` | `siteConfig.autoHealSetting.trigger.slowRequest.timeTaken` | siteConfig.autoHealRules.triggers.slowRequests.timeTaken |  |
| `site_config.auto_heal_setting.trigger.status_code` | `siteConfig.autoHealSetting.trigger.statusCodes` | — |  |
| `site_config.auto_heal_setting.trigger.status_code.count` | `siteConfig.autoHealSetting.trigger.statusCodes.count` | siteConfig.autoHealRules.triggers.statusCodesRange[].count, siteConfig.autoHealRules.triggers.statusCodes[].count |  |
| `site_config.auto_heal_setting.trigger.status_code.interval` | `siteConfig.autoHealSetting.trigger.statusCodes.interval` | siteConfig.autoHealRules.triggers.statusCodesRange[].timeInterval, siteConfig.autoHealRules.triggers.statusCodes[].timeInterval |  |
| `site_config.auto_heal_setting.trigger.status_code.path` | `siteConfig.autoHealSetting.trigger.statusCodes.path` | siteConfig.autoHealRules.triggers.statusCodesRange[].path, siteConfig.autoHealRules.triggers.statusCodes[].path |  |
| `site_config.auto_heal_setting.trigger.status_code.status_code_range` | `siteConfig.autoHealSetting.trigger.statusCodes.statusCodeRange` | siteConfig.autoHealRules.triggers.statusCodesRange[].statusCodes, siteConfig.autoHealRules.triggers.statusCodes[].status |  |
| `site_config.auto_heal_setting.trigger.status_code.sub_status` | `siteConfig.autoHealSetting.trigger.statusCodes.subStatus` | siteConfig.autoHealRules.triggers.statusCodes[].subStatus |  |
| `site_config.auto_heal_setting.trigger.status_code.win32_status_code` | `siteConfig.autoHealSetting.trigger.statusCodes.win32StatusCode` | siteConfig.autoHealRules.triggers.statusCodes[].win32Status |  |
| `site_config.auto_swap_slot_name` | `siteConfig.autoSwapSlotName` | siteConfig.autoSwapSlotName |  |
| `site_config.container_registry_managed_identity_client_id` | `siteConfig.containerRegistryManagedIdentityClientId` | siteConfig.acrUserManagedIdentityID |  |
| `site_config.container_registry_use_managed_identity` | `siteConfig.containerRegistryUseManagedIdentity` | siteConfig.acrUseManagedIdentityCreds | `false` |
| `site_config.cors` | `siteConfig.cors` | siteConfig.cors |  |
| `site_config.cors.allowed_origins` | `siteConfig.cors.allowedOrigins` | siteConfig.cors.allowedOrigins |  |
| `site_config.cors.support_credentials` | `siteConfig.cors.supportCredentials` | siteConfig.cors.supportCredentials | `false` |
| `site_config.default_documents` | `siteConfig.defaultDocuments` | siteConfig.defaultDocuments |  |
| `site_config.ftps_state` | `siteConfig.ftpsState` | siteConfig.ftpsState | `string(webapps.FtpsStateDisabled)` |
| `site_config.health_check_eviction_time_in_min` | `siteConfig.healthCheckEvictionTimeInMin` | — |  |
| `site_config.health_check_path` | `siteConfig.healthCheckPath` | siteConfig.healthCheckPath |  |
| `site_config.http2_enabled` | `siteConfig.http2Enabled` | siteConfig.http20Enabled | `false` |
| `site_config.ip_restriction` | `siteConfig.ipRestrictions` | siteConfig.ipSecurityRestrictions |  |
| `site_config.ip_restriction.action` | `siteConfig.ipRestrictions.action` | — | `"Allow"` |
| `site_config.ip_restriction.description` | `siteConfig.ipRestrictions.description` | — |  |
| `site_config.ip_restriction.headers` | `siteConfig.ipRestrictions.headers` | — |  |
| `site_config.ip_restriction.headers.x_azure_fdid` | `siteConfig.ipRestrictions.headers.xAzureFdids` | — |  |
| `site_config.ip_restriction.headers.x_fd_health_probe` | `siteConfig.ipRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_for` | `siteConfig.ipRestrictions.headers.xForwardedFors` | — |  |
| `site_config.ip_restriction.headers.x_forwarded_host` | `siteConfig.ipRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.ip_restriction.ip_address` | `siteConfig.ipRestrictions.ipAddress` | — |  |
| `site_config.ip_restriction.name` | `siteConfig.ipRestrictions.name` | — |  |
| `site_config.ip_restriction.priority` | `siteConfig.ipRestrictions.priority` | — | `65000` |
| `site_config.ip_restriction.service_tag` | `siteConfig.ipRestrictions.serviceTag` | — |  |
| `site_config.ip_restriction.virtual_network_subnet_id` | `siteConfig.ipRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.ip_restriction_default_action` | `siteConfig.ipRestrictionDefaultAction` | siteConfig.ipSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.load_balancing_mode` | `siteConfig.loadBalancingMode` | siteConfig.loadBalancing | `"LeastRequests"` |
| `site_config.local_mysql_enabled` | `siteConfig.localMysqlEnabled` | siteConfig.localMySqlEnabled | `false` |
| `site_config.managed_pipeline_mode` | `siteConfig.managedPipelineMode` | siteConfig.managedPipelineMode | `string(webapps.ManagedPipelineModeIntegrated)` |
| `site_config.minimum_tls_cipher_suite` | `siteConfig.minimumTlsCipherSuite` | siteConfig.minTlsCipherSuite |  |
| `site_config.minimum_tls_version` | `siteConfig.minimumTlsVersion` | siteConfig.minTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.remote_debugging_enabled` | `siteConfig.remoteDebuggingEnabled` | siteConfig.remoteDebuggingEnabled | `false` |
| `site_config.remote_debugging_version` | `siteConfig.remoteDebuggingVersion` | siteConfig.remoteDebuggingVersion |  |
| `site_config.scm_ip_restriction` | `siteConfig.scmIpRestrictions` | siteConfig.scmIpSecurityRestrictions |  |
| `site_config.scm_ip_restriction.action` | `siteConfig.scmIpRestrictions.action` | — | `"Allow"` |
| `site_config.scm_ip_restriction.description` | `siteConfig.scmIpRestrictions.description` | — |  |
| `site_config.scm_ip_restriction.headers` | `siteConfig.scmIpRestrictions.headers` | — |  |
| `site_config.scm_ip_restriction.headers.x_azure_fdid` | `siteConfig.scmIpRestrictions.headers.xAzureFdids` | — |  |
| `site_config.scm_ip_restriction.headers.x_fd_health_probe` | `siteConfig.scmIpRestrictions.headers.xFdHealthProbe` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_for` | `siteConfig.scmIpRestrictions.headers.xForwardedFors` | — |  |
| `site_config.scm_ip_restriction.headers.x_forwarded_host` | `siteConfig.scmIpRestrictions.headers.xForwardedHosts` | — |  |
| `site_config.scm_ip_restriction.ip_address` | `siteConfig.scmIpRestrictions.ipAddress` | — |  |
| `site_config.scm_ip_restriction.name` | `siteConfig.scmIpRestrictions.name` | — |  |
| `site_config.scm_ip_restriction.priority` | `siteConfig.scmIpRestrictions.priority` | — | `65000` |
| `site_config.scm_ip_restriction.service_tag` | `siteConfig.scmIpRestrictions.serviceTag` | — |  |
| `site_config.scm_ip_restriction.virtual_network_subnet_id` | `siteConfig.scmIpRestrictions.virtualNetworkSubnetId` | — |  |
| `site_config.scm_ip_restriction_default_action` | `siteConfig.scmIpRestrictionDefaultAction` | siteConfig.scmIpSecurityRestrictionsDefaultAction | `webapps.DefaultActionAllow` |
| `site_config.scm_minimum_tls_version` | `siteConfig.scmMinimumTlsVersion` | siteConfig.scmMinTlsVersion | `string(webapps.SupportedTlsVersionsOnePointTwo)` |
| `site_config.scm_use_main_ip_restriction` | `siteConfig.scmUseMainIpRestriction` | siteConfig.scmIpSecurityRestrictionsUseMain | `false` |
| `site_config.use_32_bit_worker` | `siteConfig.use32BitWorker` | siteConfig.use32BitWorkerProcess | `true` |
| `site_config.vnet_route_all_enabled` | `siteConfig.vnetRouteAllEnabled` | siteConfig.vnetRouteAllEnabled | `false` |
| `site_config.websockets_enabled` | `siteConfig.websocketsEnabled` | siteConfig.webSocketsEnabled | `false` |
| `site_config.worker_count` | `siteConfig.workerCount` | siteConfig.numberOfWorkers |  |
| `storage_account` | `storageAccounts` | — |  |
| `storage_account.access_key` | `storageAccounts.accessKey` | — |  |
| `storage_account.account_name` | `storageAccounts.accountName` | — |  |
| `storage_account.mount_path` | `storageAccounts.mountPath` | — |  |
| `storage_account.name` | `storageAccounts.name` | — |  |
| `storage_account.share_name` | `storageAccounts.shareName` | — |  |
| `storage_account.type` | `storageAccounts.type` | — |  |
| `tags` | `tags` | tags |  |
| `virtual_network_backup_restore_enabled` | `virtualNetworkBackupRestoreEnabled` | — | `false` |
| `virtual_network_subnet_id` | `virtualNetworkSubnetId` | virtualNetworkSubnetId |  |
| `vnet_image_pull_enabled` | `vnetImagePullEnabled` | — | `false` |
| `webdeploy_publish_basic_authentication_enabled` | `webdeployPublishBasicAuthenticationEnabled` | — | `true` |
| `zip_deploy_file` | `zipDeployFile` | — |  |
