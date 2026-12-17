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
	"encoding/json"
	"errors"
	"testing"

	shim "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim"
	tfschema "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	unmanagedProv = "urn:pulumi:dev::app::pulumi:providers:azure::default_6_40_2"
	unmanagedWeb  = "urn:pulumi:dev::app::azure:appservice/linuxWebApp:LinuxWebApp::web"
	webType       = "azure:appservice/linuxWebApp:LinuxWebApp"
)

func optional(t shim.ValueType, computed bool, def interface{}) shim.Schema {
	return (&tfschema.Schema{Type: t, Optional: true, Computed: computed, Default: def}).Shim()
}

// A cut-down azurerm_linux_web_app: Optional+Computed fields, an Optional
// field with a default, a required field, an output, and a single nested
// block (site_config) holding more of each.
func webAppSchema() TFResourceSchema {
	siteConfig := (&tfschema.Resource{Schema: tfschema.SchemaMap{
		"always_on":         optional(shim.TypeBool, false, true),
		"worker_count":      optional(shim.TypeInt, true, nil),
		"ftps_state":        optional(shim.TypeString, false, "Disabled"),
		"default_documents": optional(shim.TypeList, true, nil),
	}}).Shim()
	return TFResourceSchema{Schema: tfschema.SchemaMap{
		"name":                            (&tfschema.Schema{Type: shim.TypeString, Required: true}).Shim(),
		"https_only":                      optional(shim.TypeBool, false, false),
		"client_affinity_enabled":         optional(shim.TypeBool, false, false),
		"key_vault_reference_identity_id": optional(shim.TypeString, true, nil),
		"virtual_network_subnet_id":       optional(shim.TypeString, true, nil),
		"default_hostname":                (&tfschema.Schema{Type: shim.TypeString, Computed: true}).Shim(),
		"site_config": (&tfschema.Schema{Type: shim.TypeList, Required: true, MaxItems: 1,
			Elem: siteConfig}).Shim(),
	}}
}

func unmanagedState(t *testing.T, inputs map[string]interface{}) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]interface{}{"deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": unmanagedProv, "type": "pulumi:providers:azure", "custom": true, "id": "p"},
		map[string]interface{}{"urn": "urn:pulumi:dev::app::my:App::app", "type": "my:App"},
		map[string]interface{}{"urn": unmanagedWeb, "type": webType, "custom": true, "id": "/w",
			"provider": unmanagedProv + "::p", "inputs": inputs},
	}}})
	require.NoError(t, err)
	return data
}

func TestAuditUnmanagedListsOptionalComputedValuesTheProgramOmits(t *testing.T) {
	t.Parallel()
	state := unmanagedState(t, map[string]interface{}{
		"name":                        "web",
		"httpsOnly":                   false, // program omits; equals the default
		"keyVaultReferenceIdentityId": "/ids/kv",
		"virtualNetworkSubnetId":      "", // empty: nothing to manage
		"defaultHostname":             "web.azurewebsites.net",
		"siteConfig": map[string]interface{}{
			"alwaysOn":         true, // program omits; equals the default
			"workerCount":      float64(3),
			"ftpsState":        "FtpsOnly", // program declares
			"defaultDocuments": []interface{}{"index.html"},
		},
	})
	preview := &PreviewDigest{Steps: []PreviewStep{{URN: unmanagedWeb, NewState: map[string]interface{}{
		"inputs": map[string]interface{}{
			"name":       "web",
			"siteConfig": map[string]interface{}{"ftpsState": "FtpsOnly"},
		},
	}}}}

	var calls []string
	rep, err := AuditUnmanaged(state, preview, func(pkg, version, typ string) (TFResourceSchema, bool, error) {
		calls = append(calls, pkg+"@"+version+" "+typ)
		return webAppSchema(), true, nil
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"azure@6.40.2 " + webType}, calls, "providers and components are skipped")
	require.Len(t, rep.Resources, 1)
	assert.Equal(t, []UnmanagedSetting{
		{Path: "keyVaultReferenceIdentityId", Value: "/ids/kv"},
		{Path: "siteConfig.defaultDocuments", Value: []interface{}{"index.html"}},
		{Path: "siteConfig.workerCount", Value: float64(3)},
	}, rep.Resources[0].Settings)
	assert.Equal(t, 2, rep.Resources[0].MatchesDefault)
	assert.Equal(t, 3, rep.Count())
	assert.Empty(t, rep.Unsupported)
}

func TestAuditUnmanagedWholeBlockWhenProgramOmitsIt(t *testing.T) {
	t.Parallel()
	s := webAppSchema()
	// An Optional+Computed block the program leaves out is one setting.
	s.Schema.(tfschema.SchemaMap)["site_config"] = (&tfschema.Schema{Type: shim.TypeList, Optional: true,
		Computed: true, MaxItems: 1, Elem: (&tfschema.Resource{Schema: tfschema.SchemaMap{}}).Shim()}).Shim()
	state := unmanagedState(t, map[string]interface{}{"name": "web",
		"siteConfig": map[string]interface{}{"workerCount": float64(3)}})
	preview := &PreviewDigest{Steps: []PreviewStep{{URN: unmanagedWeb,
		NewState: map[string]interface{}{"inputs": map[string]interface{}{"name": "web"}}}}}

	rep, err := AuditUnmanaged(state, preview, func(string, string, string) (TFResourceSchema, bool, error) {
		return s, true, nil
	})
	require.NoError(t, err)
	require.Len(t, rep.Resources, 1)
	assert.Equal(t, []UnmanagedSetting{{Path: "siteConfig", Value: map[string]interface{}{"workerCount": float64(3)}}},
		rep.Resources[0].Settings)
}

// AWS inline rules and routes count as managed when the stack has any of the
// separate resource types that can hold them.
func TestManagedSeparatelyAWS(t *testing.T) {
	t.Parallel()
	const sg = "aws:ec2/securityGroup:SecurityGroup"
	assert.False(t, managedSeparately(sg, "ingress", map[string]bool{}))
	assert.True(t, managedSeparately(sg, "ingress",
		map[string]bool{"aws:vpc/securityGroupIngressRule:SecurityGroupIngressRule": true}))
	assert.True(t, managedSeparately(sg, "egress",
		map[string]bool{"aws:ec2/securityGroupRule:SecurityGroupRule": true}))
	assert.True(t, managedSeparately("aws:ec2/defaultRouteTable:DefaultRouteTable", "routes",
		map[string]bool{"aws:ec2/route:Route": true}))
	assert.True(t, managedSeparately("aws:ec2/networkAcl:NetworkAcl", "egress",
		map[string]bool{"aws:ec2/networkAclRule:NetworkAclRule": true}))
	assert.False(t, managedSeparately(sg, "tags",
		map[string]bool{"aws:ec2/securityGroupRule:SecurityGroupRule": true}))
}

// A virtual network's inline subnets aren't unmanaged when the stack manages
// subnets as separate resources; without one, they are.
func TestAuditUnmanagedSkipsInlineChildrenManagedSeparately(t *testing.T) {
	t.Parallel()
	const vnetURN = "urn:pulumi:dev::app::azure:network/virtualNetwork:VirtualNetwork::vnet"
	const subnetURN = "urn:pulumi:dev::app::azure:network/subnet:Subnet::app"
	vnetSchema := TFResourceSchema{Schema: tfschema.SchemaMap{
		"name":   (&tfschema.Schema{Type: shim.TypeString, Required: true}).Shim(),
		"subnet": optional(shim.TypeSet, true, nil),
	}}
	resources := func(withSubnet bool) []byte {
		rs := []interface{}{
			map[string]interface{}{"urn": unmanagedProv, "type": "pulumi:providers:azure", "custom": true, "id": "p"},
			map[string]interface{}{"urn": vnetURN, "type": "azure:network/virtualNetwork:VirtualNetwork",
				"custom": true, "id": "/v", "provider": unmanagedProv + "::p",
				"inputs": map[string]interface{}{"name": "vnet", "subnets": []interface{}{map[string]interface{}{"name": "app"}}}},
		}
		if withSubnet {
			rs = append(rs, map[string]interface{}{"urn": subnetURN, "type": "azure:network/subnet:Subnet",
				"custom": true, "id": "/s", "provider": unmanagedProv + "::p"})
		}
		data, err := json.Marshal(map[string]interface{}{"deployment": map[string]interface{}{"resources": rs}})
		require.NoError(t, err)
		return data
	}
	preview := &PreviewDigest{Steps: []PreviewStep{
		{URN: vnetURN, NewState: map[string]interface{}{"inputs": map[string]interface{}{"name": "vnet"}}},
		{URN: subnetURN, NewState: map[string]interface{}{"inputs": map[string]interface{}{}}},
	}}
	schemas := func(_, _, typ string) (TFResourceSchema, bool, error) {
		if typ == "azure:network/subnet:Subnet" {
			return TFResourceSchema{Schema: tfschema.SchemaMap{}}, true, nil
		}
		return vnetSchema, true, nil
	}

	rep, err := AuditUnmanaged(resources(true), preview, schemas)
	require.NoError(t, err)
	assert.Equal(t, 0, rep.Count())

	rep, err = AuditUnmanaged(resources(false), preview, schemas)
	require.NoError(t, err)
	assert.Equal(t, 1, rep.Count())
}

func TestAuditUnmanagedReportsWhatItCantCheck(t *testing.T) {
	t.Parallel()
	state := unmanagedState(t, map[string]interface{}{"name": "web"})

	rep, err := AuditUnmanaged(state, &PreviewDigest{}, func(string, string, string) (TFResourceSchema, bool, error) {
		return webAppSchema(), true, nil
	})
	require.NoError(t, err)
	assert.Equal(t, []string{unmanagedWeb + ": not in the preview"}, rep.Unsupported)

	preview := &PreviewDigest{Steps: []PreviewStep{{URN: unmanagedWeb,
		NewState: map[string]interface{}{"inputs": map[string]interface{}{"name": "web"}}}}}
	rep, err = AuditUnmanaged(state, preview, func(string, string, string) (TFResourceSchema, bool, error) {
		return TFResourceSchema{}, false, errors.New("no plugin")
	})
	require.NoError(t, err)
	assert.Equal(t, []string{unmanagedWeb + ": no plugin"}, rep.Unsupported)
}
