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

package azurenative

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

type staticLoader struct {
	m       *Metadata
	version string
}

func (l staticLoader) Load(v string) (*Metadata, error) {
	if v != l.version {
		return nil, errors.New("no metadata for " + v)
	}
	return l.m, nil
}

func openProvider(t *testing.T, s *Strategy) *Provider {
	t.Helper()
	if s.Loader == nil {
		s.Loader = staticLoader{testMetadata(t), "3.27.0"}
	}
	p, err := s.Open(context.Background(), providers.OpenRequest{Version: "v3.27.0"})
	require.NoError(t, err)
	return p.(*Provider)
}

const (
	sub    = "00000000-0000-0000-0000-000000000001"
	rgID   = "/subscriptions/" + sub + "/resourceGroups/rg"
	vnetID = rgID + "/providers/Microsoft.Network/virtualNetworks/vnet"
	siteID = rgID + "/providers/Microsoft.Web/sites/api"
)

func importID(t *testing.T, p *Provider, m providers.Match) (providers.ImportID, bool, error) {
	t.Helper()
	return p.ImportID(context.Background(), m)
}

func TestImportID_FromProgramInputs(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{SubscriptionID: sub})
	id, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:network:Subnet", Name: "app",
		Source: providers.ImportFileSource{Inputs: map[string]interface{}{
			"resourceGroupName": "rg", "virtualNetworkName": "vnet", "subnetName": "snet-app",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, vnetID+"/subnets/snet-app", id.ID)
	assert.Equal(t, "arm-path:2024-05-01", id.Evidence)
	assert.Empty(t, id.Warning)
}

func TestImportID_FromARMAncestorID(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{})
	component := &providers.Match{Type: "example:appservice:WebApp", Name: "api"}
	site := &providers.Match{Type: "azure-native:web:WebApp", Name: "api", Parent: component,
		Source: providers.ImportFileSource{ID: siteID}}
	id, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:web:WebAppSlot", Name: "staging", Parent: site,
		Source: providers.ImportFileSource{Inputs: map[string]interface{}{"slot": "staging"}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, siteID+"/slots/staging", id.ID)
}

func TestImportID_FromInputDependencyID(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{SubscriptionID: sub})
	component := &providers.Match{Type: "example:networking:Networking", Name: "network"}
	vnet := &providers.Match{Type: "azure-native:network:VirtualNetwork", Name: "network-vnet", Parent: component,
		Source: providers.ImportFileSource{ID: vnetID}}
	other := &providers.Match{Type: "azure-native:resources:ResourceGroup",
		Source: providers.ImportFileSource{ID: "/subscriptions/" + sub + "/resourceGroups/other"}}
	id, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:network:Subnet", Name: "network-app", Parent: component,
		Source: providers.ImportFileSource{
			Inputs: map[string]interface{}{
				"resourceGroupName": "rg", "virtualNetworkName": unknownValue, "subnetName": "snet-app",
			},
			InputDeps: map[string][]*providers.Match{"virtualNetworkName": {vnet}, "subnetName": {other}},
		},
	})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, vnetID+"/subnets/snet-app", id.ID)
}

func TestImportID_InputDependencyThatIsNotAnARMAncestorContributesNothing(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{SubscriptionID: sub})
	plan := &providers.Match{Type: "azure-native:web:AppServicePlan",
		Source: providers.ImportFileSource{ID: rgID + "/providers/Microsoft.Web/serverfarms/vnet"}}
	_, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:network:Subnet",
		Source: providers.ImportFileSource{
			Inputs: map[string]interface{}{
				"resourceGroupName": "rg", "virtualNetworkName": unknownValue, "subnetName": "snet-app",
			},
			InputDeps: map[string][]*providers.Match{"virtualNetworkName": {plan}},
		},
	})
	assert.False(t, ok)
	assert.ErrorContains(t, err, "no value for virtualNetworkName")
}

func TestImportID_UnrelatedParentContributesNothing(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{})
	plan := &providers.Match{Type: "azure-native:web:AppServicePlan",
		Source: providers.ImportFileSource{ID: rgID + "/providers/Microsoft.Web/serverfarms/plan"}}
	_, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:web:WebApp", Name: "api", Parent: plan,
		Source: providers.ImportFileSource{Inputs: map[string]interface{}{}},
	})
	assert.False(t, ok)
	assert.ErrorContains(t, err, "no value for name, resourceGroupName, subscriptionId")
}

func TestImportID_CaseInsensitiveAncestor(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{})
	rg := &providers.Match{Type: "azure-native:resources:ResourceGroup",
		Source: providers.ImportFileSource{ID: "/subscriptions/" + sub + "/resourcegroups/rg"}}
	id, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:network:VirtualNetwork", Parent: rg,
		Source: providers.ImportFileSource{Inputs: map[string]interface{}{"virtualNetworkName": "vnet"}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, vnetID, id.ID)
}

func TestImportID_AutonameCopyFallsBackToNameWithWarning(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{SubscriptionID: sub})
	id, ok, err := importID(t, p, providers.Match{
		URN: "urn:x", Type: "azure-native:network:Subnet", Name: "snet-app",
		Source: providers.ImportFileSource{Inputs: map[string]interface{}{
			"resourceGroupName": "rg", "virtualNetworkName": "vnet",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, vnetID+"/subnets/snet-app", id.ID)
	assert.Equal(t, "urn:x: subnetName taken from the resource name", id.Warning)
}

func TestImportID_RandomAutonameIsNotGuessed(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{SubscriptionID: sub})
	_, ok, err := importID(t, p, providers.Match{
		Type: "azure-native:network:VirtualNetwork", Name: "vnet",
		Source: providers.ImportFileSource{Inputs: map[string]interface{}{"resourceGroupName": "rg"}},
	})
	assert.False(t, ok)
	assert.ErrorContains(t, err, "no value for virtualNetworkName")
}

func TestImportID_OtherSourcesAndTypesAreLeftAlone(t *testing.T) {
	t.Parallel()
	p := openProvider(t, &Strategy{})
	_, ok, err := importID(t, p, providers.Match{Type: "azure-native:network:Subnet"})
	assert.NoError(t, err)
	assert.False(t, ok)
	_, ok, err = importID(t, p, providers.Match{Type: "azure-native:compute:VirtualMachine",
		Source: providers.ImportFileSource{}})
	assert.NoError(t, err)
	assert.False(t, ok)
}

func TestImportable(t *testing.T) {
	t.Parallel()
	m := &Metadata{Resources: map[string]*Resource{
		"azure-native:x:Plain":     {Path: "/a/{b}"},
		"azure-native:x:Head":      {Path: "/a/{b}", ReadMethod: "HEAD"},
		"azure-native:x:Post":      {Path: "/a/{b}", ReadMethod: "POST"},
		"azure-native:x:Singleton": {Path: "/a/default", Singleton: true},
		"azure-native:x:Defaulted": {Path: "/a/{b}", DefaultBody: map[string]interface{}{"x": 1}},
	}}
	p := openProvider(t, &Strategy{Loader: staticLoader{m, "3.27.0"}})
	for typ, want := range map[string]providers.Support{
		"azure-native:x:Plain":     providers.SupportYes,
		"azure-native:x:Head":      providers.SupportNo,
		"azure-native:x:Post":      providers.SupportUnknown,
		"azure-native:x:Singleton": providers.SupportYes,
		"azure-native:x:Defaulted": providers.SupportYes,
		"azure-native:x:Missing":   providers.SupportUnknown,
	} {
		got, reason := p.Importable(context.Background(), typ)
		assert.Equal(t, want, got, typ)
		if typ != "azure-native:x:Plain" {
			assert.NotEmpty(t, reason, typ)
		}
	}
}

func TestOpen_VersionFromProviderPins(t *testing.T) {
	t.Parallel()
	s := &Strategy{Loader: staticLoader{testMetadata(t), "3.27.0"}}
	_, err := s.Open(context.Background(), providers.OpenRequest{Providers: map[string]string{"azure-native": "3.27.0"}})
	assert.NoError(t, err)
	_, err = s.Open(context.Background(), providers.OpenRequest{})
	assert.ErrorContains(t, err, "version unknown")
}

// Field data is scoped by API version, not provider version: it reaches the
// patcher for any provider version, and Compare applies it per type.
func TestOpen_FieldDataReachesThePatcherForAnyProviderVersion(t *testing.T) {
	t.Parallel()
	fields := mustFields(t, `{"provider":"azure-native","apiVersions":{},"fields":{}}`)
	p := openProvider(t, &Strategy{Fields: fields})
	assert.Same(t, fields, p.fields)
}

func TestParseID(t *testing.T) {
	t.Parallel()
	tmpl := "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Web/sites/{name}"
	assert.Equal(t, map[string]string{"subscriptionid": sub, "resourcegroupname": "rg", "name": "api"},
		ParseID(tmpl, siteID+"/slots/staging"))
	assert.Nil(t, ParseID(tmpl, vnetID))
	assert.Nil(t, ParseID(tmpl, rgID))
}

func TestOpen_SpecFieldsReachThePatcher(t *testing.T) {
	t.Parallel()
	spec := subnetSpec("2024-05-01")
	p := openProvider(t, &Strategy{Loader: staticLoader{testMetadata(t), "3.27.0"}, Spec: spec})
	assert.Same(t, spec, p.Patcher().(*Patcher).Spec)
}
