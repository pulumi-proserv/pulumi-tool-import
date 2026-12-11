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
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/metadata-3.27.0-subset.json is metadata-compact.json extracted
// from the azure-native 3.27.0 darwin-arm64 binary, cut down to the resources
// of the #128 import test and the write-test fixtures, and the types they
// reference.
var (
	fixtureOnce sync.Once
	fixture     *Metadata
	fixtureRaw  []byte
)

func testMetadata(t *testing.T) *Metadata {
	t.Helper()
	fixtureOnce.Do(func() {
		var err error
		fixtureRaw, err = os.ReadFile("testdata/metadata-3.27.0-subset.json")
		if err != nil {
			panic(err)
		}
		fixture, err = Parse(fixtureRaw)
		if err != nil {
			panic(err)
		}
	})
	return fixture
}

func TestParse_Fixture(t *testing.T) {
	t.Parallel()
	m := testMetadata(t)
	subnet := m.Resource("azure-native:network:Subnet")
	require.NotNil(t, subnet)
	assert.Equal(t, "2024-05-01", subnet.APIVersion)
	assert.Equal(t, "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/"+
		"Microsoft.Network/virtualNetworks/{virtualNetworkName}/subnets/{subnetName}", subnet.Path)

	vnet := m.Resource("azure-native:network:VirtualNetwork")
	props := vnet.InputProperties()
	assert.True(t, props["subnets"].MaintainSubResourceIfUnset)
	assert.Equal(t, false, props["enableVmProtection"].Default)
	assert.True(t, props["tags"].IsMap())
	assert.Contains(t, props, "resourceGroupName", "path parameters are inputs")
	assert.NotContains(t, props, "subscriptionId", "subscriptionId comes from provider config")

	pe := m.Resource("azure-native:network:PrivateEndpoint").InputProperties()
	assert.True(t, pe["subnet"].ForceNew)
	subnetType := m.ResolveRef(pe["subnet"].Ref).SDKProperties()
	assert.Equal(t, "Disabled", subnetType["privateEndpointNetworkPolicies"].Default)
}

func TestExtractFromBinary(t *testing.T) {
	t.Parallel()
	testMetadata(t)
	// The binary holds other JSON that starts like the metadata (the schema's
	// types section) before the real thing; extraction skips values that do
	// not decode to metadata with resources.
	decoy := []byte(`{"types":{"azure-native:x:Y":{}}}`)
	bin := append([]byte("\x7fELF\x00garbage"), decoy...)
	bin = append(bin, []byte("\x00\x01")...)
	bin = append(bin, fixtureRaw...)
	bin = append(bin, []byte("\x00trailing{\"x\":1}")...)

	m, err := ExtractFromBinary(bin)
	require.NoError(t, err)
	assert.Equal(t, len(fixture.Resources), len(m.Resources))
}

func TestExtractFromBinary_Missing(t *testing.T) {
	t.Parallel()
	_, err := ExtractFromBinary([]byte("no metadata here"))
	assert.ErrorContains(t, err, "not found")
}

func TestLoader_ExtractsThenCaches(t *testing.T) {
	t.Parallel()
	testMetadata(t)
	plugins := t.TempDir()
	bin := filepath.Join(plugins, "resource-azure-native-v3.27.0", "pulumi-resource-azure-native")
	require.NoError(t, os.MkdirAll(filepath.Dir(bin), 0o755))
	require.NoError(t, os.WriteFile(bin, append([]byte("prefix"), fixtureRaw...), 0o755))

	cache := t.TempDir()
	l := &Loader{CacheDir: cache, PluginDir: plugins}
	m, err := l.Load("v3.27.0")
	require.NoError(t, err)
	assert.NotNil(t, m.Resource("azure-native:web:WebAppSlot"))
	assert.FileExists(t, filepath.Join(cache, "3.27.0", "metadata.json.gz"))

	// A fresh loader reads the cache without the plugin.
	require.NoError(t, os.RemoveAll(plugins))
	m2, err := (&Loader{CacheDir: cache, PluginDir: plugins}).Load("3.27.0")
	require.NoError(t, err)
	assert.Equal(t, m.Resource("azure-native:web:WebAppSlot").Path, m2.Resource("azure-native:web:WebAppSlot").Path)
}

func TestLoader_PluginMissing(t *testing.T) {
	t.Parallel()
	l := &Loader{CacheDir: t.TempDir(), PluginDir: t.TempDir()}
	_, err := l.Load("3.99.0")
	assert.ErrorContains(t, err, "pulumi plugin install resource azure-native 3.99.0")
}

func TestLoader_VersionRequired(t *testing.T) {
	t.Parallel()
	_, err := (&Loader{}).Load("")
	assert.ErrorContains(t, err, "version is required")
}

// TestLoader_RealPlugin runs against an installed plugin when
// AZURE_NATIVE_TEST_VERSION names one (e.g. 3.27.0).
func TestLoader_RealPlugin(t *testing.T) {
	version := os.Getenv("AZURE_NATIVE_TEST_VERSION")
	if version == "" {
		t.Skip("AZURE_NATIVE_TEST_VERSION not set")
	}
	l := NewLoader()
	l.CacheDir = t.TempDir()
	m, err := l.Load(version)
	require.NoError(t, err)
	sub := m.Resource("azure-native:network:Subnet")
	require.NotNil(t, sub)
	assert.NotEmpty(t, sub.Path)
}
