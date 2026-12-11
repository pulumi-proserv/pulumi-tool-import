// Copyright 2016-2026, Pulumi Corporation.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

// rmResource names one azurerm resource and the code the analysis starts
// from. Roots are function names, or "Type.Method" for typed resources.
type rmResource struct {
	Name    string
	Package string // relative to the checkout
	Native  string // azure-native type token it corresponds to
	Read    []string
	Update  []string
	Schema  []string
	// Models are the go-azure-sdk model types Read flattens, as
	// "<package dir suffix>.<Type>", each with the azure-native path prefix
	// its wire paths sit under. A config sub-resource such as
	// SiteConfigResource holds siteConfig.* on its own.
	Models []modelRoot
	// Token is the pulumi-azure type that bridges this azurerm resource.
	Token string
	// TypedModel is a typed resource's tfschema model struct, empty for
	// untyped (pluginsdk) resources.
	TypedModel string
}

type modelRoot struct {
	Type   string // e.g. "web/2023-12-01/webapps.Site"
	Prefix string // azure-native wire prefix, e.g. "properties.siteConfig"
}

const (
	networkPkg = "internal/services/network"
	webPkg     = "internal/services/appservice"
	rgPkg      = "internal/services/resource"
)

var webModels = []modelRoot{
	{Type: "web/2023-12-01/webapps.Site"},
	{Type: "web/2023-12-01/webapps.SiteConfigResource", Prefix: "properties.siteConfig"},
}

// rmResources is the #128 scope: the azurerm resources behind the 9
// azure-native types.
var rmResources = []rmResource{
	{
		Name: "azurerm_resource_group", Package: rgPkg, Native: "azure-native:resources:ResourceGroup",
		Read: []string{"resourceResourceGroupRead"}, Update: []string{"resourceResourceGroupUpdate"},
		Schema: []string{"resourceResourceGroup"},
		Models: []modelRoot{{Type: "resources/2023-07-01/resourcegroups.ResourceGroup"}},
		Token:  "azure:core/resourceGroup:ResourceGroup",
	},
	{
		Name: "azurerm_virtual_network", Package: networkPkg, Native: "azure-native:network:VirtualNetwork",
		Read: []string{"resourceVirtualNetworkRead"}, Update: []string{"resourceVirtualNetworkUpdate"},
		Schema: []string{"resourceVirtualNetwork"},
		Models: []modelRoot{{Type: "network/2025-01-01/virtualnetworks.VirtualNetwork"}},
		Token:  "azure:network/virtualNetwork:VirtualNetwork",
	},
	{
		Name: "azurerm_subnet", Package: networkPkg, Native: "azure-native:network:Subnet",
		Read: []string{"resourceSubnetRead"}, Update: []string{"resourceSubnetUpdate"},
		Schema: []string{"resourceSubnet"},
		Models: []modelRoot{{Type: "network/2025-01-01/subnets.Subnet"}},
		Token:  "azure:network/subnet:Subnet",
	},
	{
		Name: "azurerm_virtual_network_peering", Package: networkPkg, Native: "azure-native:network:VirtualNetworkPeering",
		Read: []string{"resourceVirtualNetworkPeeringRead"}, Update: []string{"resourceVirtualNetworkPeeringUpdate"},
		Schema: []string{"resourceVirtualNetworkPeering"},
		Models: []modelRoot{{Type: "network/2025-01-01/virtualnetworkpeerings.VirtualNetworkPeering"}},
		Token:  "azure:network/virtualNetworkPeering:VirtualNetworkPeering",
	},
	{
		Name: "azurerm_private_endpoint", Package: networkPkg, Native: "azure-native:network:PrivateEndpoint",
		Read: []string{"resourcePrivateEndpointRead"}, Update: []string{"resourcePrivateEndpointUpdate"},
		Schema: []string{"resourcePrivateEndpoint"},
		Models: []modelRoot{{Type: "network/2025-01-01/privateendpoints.PrivateEndpoint"}},
		Token:  "azure:privatelink/endpoint:Endpoint",
	},
	{
		// The DNS zone group is a block of azurerm_private_endpoint.
		Name: "azurerm_private_endpoint#private_dns_zone_group", Package: networkPkg, Native: "azure-native:network:PrivateDnsZoneGroup",
		Read: []string{"resourcePrivateEndpointRead"}, Update: []string{"resourcePrivateEndpointUpdate"},
		Schema: []string{"resourcePrivateEndpoint"},
		Models: []modelRoot{{Type: "network/2025-01-01/privatednszonegroups.PrivateDnsZoneGroup"}},
		Token:  "azure:privatelink/endpoint:Endpoint",
	},
	{
		Name: "azurerm_service_plan", Package: webPkg, Native: "azure-native:web:AppServicePlan",
		Read: []string{"ServicePlanResource.Read"}, Update: []string{"ServicePlanResource.Update"},
		Schema:     []string{"ServicePlanResource.Arguments"},
		Models:     []modelRoot{{Type: "web/2023-12-01/appserviceplans.AppServicePlan"}},
		Token:      "azure:appservice/servicePlan:ServicePlan",
		TypedModel: "ServicePlanModel",
	},
	{
		Name: "azurerm_windows_web_app", Package: webPkg, Native: "azure-native:web:WebApp",
		Read: []string{"WindowsWebAppResource.Read"}, Update: []string{"WindowsWebAppResource.Update"},
		Schema: []string{"WindowsWebAppResource.Arguments", "WindowsWebAppResource.Attributes"}, Models: webModels,
		Token:      "azure:appservice/windowsWebApp:WindowsWebApp",
		TypedModel: "WindowsWebAppModel",
	},
	{
		Name: "azurerm_linux_web_app", Package: webPkg, Native: "azure-native:web:WebApp",
		Read: []string{"LinuxWebAppResource.Read"}, Update: []string{"LinuxWebAppResource.Update"},
		Schema: []string{"LinuxWebAppResource.Arguments", "LinuxWebAppResource.Attributes"}, Models: webModels,
		Token:      "azure:appservice/linuxWebApp:LinuxWebApp",
		TypedModel: "LinuxWebAppModel",
	},
	{
		Name: "azurerm_windows_web_app_slot", Package: webPkg, Native: "azure-native:web:WebAppSlot",
		Read: []string{"WindowsWebAppSlotResource.Read"}, Update: []string{"WindowsWebAppSlotResource.Update"},
		Schema: []string{"WindowsWebAppSlotResource.Arguments", "WindowsWebAppSlotResource.Attributes"}, Models: webModels,
		Token:      "azure:appservice/windowsWebAppSlot:WindowsWebAppSlot",
		TypedModel: "WindowsWebAppSlotModel",
	},
	{
		Name: "azurerm_linux_web_app_slot", Package: webPkg, Native: "azure-native:web:WebAppSlot",
		Read: []string{"LinuxWebAppSlotResource.Read"}, Update: []string{"LinuxWebAppSlotResource.Update"},
		Schema: []string{"LinuxWebAppSlotResource.Arguments", "LinuxWebAppSlotResource.Attributes"}, Models: webModels,
		Token:      "azure:appservice/linuxWebAppSlot:LinuxWebAppSlot",
		TypedModel: "LinuxWebAppSlotModel",
	},
}
