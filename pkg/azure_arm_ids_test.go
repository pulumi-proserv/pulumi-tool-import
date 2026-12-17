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

package pkg

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

const (
	rgID     = "/subscriptions/sub/resourceGroups/rg"
	vnetID   = rgID + "/providers/Microsoft.Network/virtualNetworks/vnet-1"
	siteID   = rgID + "/providers/Microsoft.Web/sites/api-1"
	serverID = rgID + "/providers/Microsoft.Sql/servers/sql-1"
)

func TestBuiltinAzureARMIDs_FixtureTypes(t *testing.T) {
	t.Parallel()
	ids := BuiltinAzureARMIDs()
	assert.Equal(t, "hashicorp/azurerm", ids.Provider)
	for typ, tmpl := range map[string]string{
		"azure:core/resourceGroup:ResourceGroup": "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}",
		"azure:network/subnet:Subnet": "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}" +
			"/providers/Microsoft.Network/virtualNetworks/{virtualNetworkName}/subnets/{subnetName}",
		"azure:privatedns/aRecord:ARecord": "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}" +
			"/providers/Microsoft.Network/privateDnsZones/{privateDnsZoneName}/A/{relativeRecordSetName}",
		"azure:appservice/linuxWebAppSlot:LinuxWebAppSlot": "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}" +
			"/providers/Microsoft.Web/sites/{siteName}/slots/{slotName}",
	} {
		require.Contains(t, ids.Types, typ)
		assert.Equal(t, tmpl, ids.Types[typ].Template, typ)
	}
	assert.Equal(t, map[string]string{"resourceGroupName": "name"},
		ids.Types["azure:core/resourceGroup:ResourceGroup"].Inputs)
	assert.Equal(t, map[string]string{
		"resourceGroupName": "resourceGroupName", "virtualNetworkName": "virtualNetworkName", "subnetName": "name",
	}, ids.Types["azure:network/subnet:Subnet"].Inputs)
}

func TestParseAzureARMIDs_RejectsInputForMissingSegment(t *testing.T) {
	t.Parallel()
	_, err := ParseAzureARMIDs([]byte(`{"Types":{"azure:x/y:Y":{"Template":"/subscriptions/{subscriptionId}/x/{name}",
		"Inputs":{"other":"other"}}}}`))
	assert.ErrorContains(t, err, `input for "other"`)
}

func armMatch(typ string, inputs map[string]interface{}) providers.Match {
	return providers.Match{Type: typ, Name: "r", Source: providers.ImportFileSource{Inputs: inputs}}
}

func TestAzureARMIDResolver(t *testing.T) {
	t.Parallel()
	r := azureARMIDResolver{ids: BuiltinAzureARMIDs(), subscription: "sub"}
	ctx := context.Background()

	t.Run("inputs and subscription", func(t *testing.T) {
		t.Parallel()
		id, ok, err := r.ImportID(ctx, armMatch("azure:network/subnet:Subnet", map[string]interface{}{
			"name": "snet-app", "resourceGroupName": "rg", "virtualNetworkName": "vnet-1"}))
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, vnetID+"/subnets/snet-app", id.ID)
		assert.Equal(t, "arm-id:azurerm_subnet", id.Evidence)
	})

	t.Run("an input that is a parent's ARM ID", func(t *testing.T) {
		t.Parallel()
		id, _, err := r.ImportID(ctx, armMatch("azure:appservice/linuxWebAppSlot:LinuxWebAppSlot",
			map[string]interface{}{"name": "staging", "appServiceId": siteID}))
		require.NoError(t, err)
		assert.Equal(t, siteID+"/slots/staging", id.ID)
	})

	t.Run("a dependency's resolved ID when the input is unknown", func(t *testing.T) {
		t.Parallel()
		server := &providers.Match{Type: "azure:mssql/server:Server", Source: providers.ImportFileSource{ID: serverID}}
		m := armMatch("azure:mssql/database:Database", map[string]interface{}{"name": "db", "serverId": previewUnknown})
		src := m.Source.(providers.ImportFileSource)
		src.InputDeps = map[string][]*providers.Match{"serverId": {server}}
		m.Source = src
		id, _, err := r.ImportID(ctx, m)
		require.NoError(t, err)
		assert.Equal(t, serverID+"/databases/db", id.ID)
	})

	t.Run("a Pulumi ancestor's ID", func(t *testing.T) {
		t.Parallel()
		m := armMatch("azure:network/subnet:Subnet", map[string]interface{}{"name": "snet-app"})
		m.Parent = &providers.Match{Type: "azure:network/virtualNetwork:VirtualNetwork",
			Source: providers.ImportFileSource{ID: vnetID}}
		id, _, err := r.ImportID(ctx, m)
		require.NoError(t, err)
		assert.Equal(t, vnetID+"/subnets/snet-app", id.ID)
	})

	t.Run("the deepest matching reference wins", func(t *testing.T) {
		t.Parallel()
		// The VNet ID agrees with the resource group's, and adds the VNet.
		id, _, err := r.ImportID(ctx, armMatch("azure:network/subnet:Subnet", map[string]interface{}{
			"name": "snet-app", "a": rgID, "b": vnetID}))
		require.NoError(t, err)
		assert.Equal(t, vnetID+"/subnets/snet-app", id.ID)
	})

	t.Run("a reference to another type is ignored", func(t *testing.T) {
		t.Parallel()
		_, _, err := r.ImportID(ctx, armMatch("azure:appservice/linuxWebAppSlot:LinuxWebAppSlot",
			map[string]interface{}{"name": "staging", "servicePlanId": rgID + "/providers/Microsoft.Web/serverFarms/plan"}))
		assert.ErrorContains(t, err, "no value for resourceGroupName, siteName")
	})

	t.Run("a missing value names the segment and its input", func(t *testing.T) {
		t.Parallel()
		_, ok, err := r.ImportID(ctx, armMatch("azure:network/subnet:Subnet", map[string]interface{}{
			"name": "snet-app", "resourceGroupName": "rg", "virtualNetworkName": previewUnknown}))
		assert.False(t, ok)
		assert.ErrorContains(t, err,
			"no value for virtualNetworkName (input virtualNetworkName is not set or not known before the update)")
	})

	t.Run("no subscription", func(t *testing.T) {
		t.Parallel()
		_, _, err := azureARMIDResolver{ids: BuiltinAzureARMIDs()}.ImportID(ctx,
			armMatch("azure:core/resourceGroup:ResourceGroup", map[string]interface{}{"name": "rg"}))
		assert.ErrorContains(t, err, "subscriptionId (set --subscription or $ARM_SUBSCRIPTION_ID)")
	})

	t.Run("a type without a template", func(t *testing.T) {
		t.Parallel()
		_, ok, err := r.ImportID(ctx, armMatch("azure:nope/nope:Nope", nil))
		assert.NoError(t, err)
		assert.False(t, ok)
	})
}

func TestAzureARMIDResolver_ScopedTemplate(t *testing.T) {
	t.Parallel()
	r := azureARMIDResolver{subscription: "sub", ids: &AzureARMIDs{Types: map[string]AzureARMIDTemplate{
		"azure:x/lock:Lock": {Template: "{scope}/providers/Microsoft.Authorization/locks/{lockName}",
			Inputs: map[string]string{"scope": "scope", "lockName": "name"}},
	}}}
	id, _, err := r.ImportID(context.Background(), armMatch("azure:x/lock:Lock",
		map[string]interface{}{"name": "no-delete", "scope": rgID}))
	require.NoError(t, err)
	assert.Equal(t, rgID+"/providers/Microsoft.Authorization/locks/no-delete", id.ID)
}

func TestResolveProgramImportIDs_PulumiAzureAndAzureNative(t *testing.T) {
	t.Parallel()
	const stack = "urn:pulumi:dev::app::"
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "pulumi:providers:azure", Name: "workload"},
		{Type: "example:networking:Network", Name: "net", Component: true},
		{Type: "azure:network/subnet:Subnet", Name: "net-app", Parent: "net"},
		{Type: "azure:network/virtualNetwork:VirtualNetwork", Name: "net-vnet", Parent: "net"},
		{Type: "azure:core/resourceGroup:ResourceGroup", Name: "rg", ID: "<PLACEHOLDER>"},
		{Type: "azure-native:network:VirtualNetwork", Name: "native-vnet"},
		{Type: "aws:s3/bucket:Bucket", Name: "b"},
	}}
	vnetURN := stack + "example:networking:Network$azure:network/virtualNetwork:VirtualNetwork::net-vnet"
	subnet := step(stack+"example:networking:Network$azure:network/subnet:Subnet::net-app",
		map[string]interface{}{"name": "snet-app", "resourceGroupName": "rg", "virtualNetworkName": previewUnknown})
	subnet["newState"].(map[string]interface{})["propertyDependencies"] = map[string]interface{}{
		"virtualNetworkName": []interface{}{vnetURN},
	}
	preview := anPreview(t,
		subnet,
		step(vnetURN, map[string]interface{}{"name": "vnet-1", "resourceGroupName": "rg"}),
		step(stack+"azure:core/resourceGroup:ResourceGroup::rg", map[string]interface{}{"name": "rg"}),
		step(stack+"azure-native:network:VirtualNetwork::native-vnet",
			map[string]interface{}{"resourceGroupName": "rg", "virtualNetworkName": "vnet-2"}),
	)

	res := ResolveProgramImportIDs(importFile, preview, azureNativeTestStrategy(t), "sub", "3.27.0")

	assert.Equal(t, vnetID+"/subnets/snet-app", importFile.Resources[2].ID,
		"the subnet takes the VNet name from its dependency's resolved ID")
	assert.Equal(t, vnetID, importFile.Resources[3].ID)
	assert.Equal(t, rgID, importFile.Resources[4].ID)
	assert.Equal(t, rgID+"/providers/Microsoft.Network/virtualNetworks/vnet-2", importFile.Resources[5].ID)
	assert.Empty(t, importFile.Resources[6].ID)
	assert.Equal(t, 4, res.Filled, res.Notes)
	assert.Equal(t, []string{"aws:s3/bucket:Bucket b: aws import IDs not supported from the program; supply them in the import file"},
		res.Unsupported)
}

func TestAzureARMIDResolver_ScopedTypes(t *testing.T) {
	t.Parallel()
	r := azureARMIDResolver{ids: BuiltinAzureARMIDs(), subscription: "sub"}
	ctx := context.Background()
	const diag = "azure:monitoring/diagnosticSetting:DiagnosticSetting"
	const lock = "azure:management/lock:Lock"

	for name, tc := range map[string]struct{ typ, input, scope, want string }{
		"diagnostic setting on a site": {diag, "targetResourceId", siteID, siteID + "|to-law"},
		"diagnostic setting on a child": {
			diag, "targetResourceId", serverID + "/databases/master", serverID + "/databases/master|to-law"},
		"lock on a server": {lock, "scope", serverID, serverID + "/providers/Microsoft.Authorization/locks/to-law"},
		"lock on a subscription": {
			lock, "scope", "/subscriptions/sub", "/subscriptions/sub/providers/Microsoft.Authorization/locks/to-law"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			id, ok, err := r.ImportID(ctx, armMatch(tc.typ, map[string]interface{}{"name": "to-law", tc.input: tc.scope}))
			require.NoError(t, err)
			require.True(t, ok)
			assert.Equal(t, tc.want, id.ID)
		})
	}

	t.Run("the scope's resolved ID when the input is unknown", func(t *testing.T) {
		t.Parallel()
		site := &providers.Match{Source: providers.ImportFileSource{ID: siteID}}
		workspace := &providers.Match{Source: providers.ImportFileSource{ID: rgID + "/providers/Microsoft.OperationalInsights/workspaces/law"}}
		m := armMatch(diag, map[string]interface{}{"name": "to-law", "targetResourceId": previewUnknown})
		src := m.Source.(providers.ImportFileSource)
		src.InputDeps = map[string][]*providers.Match{"logAnalyticsWorkspaceId": {workspace}, "targetResourceId": {site}}
		m.Source = src
		id, _, err := r.ImportID(ctx, m)
		require.NoError(t, err)
		assert.Equal(t, siteID+"|to-law", id.ID)
	})

	t.Run("an unknown scope with several dependencies is not guessed", func(t *testing.T) {
		t.Parallel()
		// Such as an ID the program builds from a server ID: which parts it adds is unknown.
		m := armMatch(lock, map[string]interface{}{"name": "to-law", "scope": previewUnknown})
		src := m.Source.(providers.ImportFileSource)
		src.InputDeps = map[string][]*providers.Match{"scope": {
			{Source: providers.ImportFileSource{ID: siteID}}, {Source: providers.ImportFileSource{ID: serverID}}}}
		m.Source = src
		_, ok, err := r.ImportID(ctx, m)
		assert.False(t, ok)
		assert.ErrorContains(t, err, "no value for scope")
	})

	t.Run("a diagnostic setting below a SQL server is not guessed", func(t *testing.T) {
		t.Parallel()
		server := &providers.Match{Type: "azure:mssql/server:Server", Source: providers.ImportFileSource{ID: serverID}}
		m := armMatch(diag, map[string]interface{}{"name": "audit", "targetResourceId": previewUnknown})
		src := m.Source.(providers.ImportFileSource)
		src.InputDeps = map[string][]*providers.Match{"targetResourceId": {server}}
		m.Source = src
		_, ok, err := r.ImportID(ctx, m)
		assert.False(t, ok)
		assert.ErrorContains(t, err, "input targetResourceId is not set or not known")
	})

	t.Run("a missing name is reported", func(t *testing.T) {
		t.Parallel()
		_, ok, err := r.ImportID(ctx, armMatch(lock, map[string]interface{}{"scope": serverID}))
		assert.False(t, ok)
		assert.ErrorContains(t, err, "no value for name")
	})
}
