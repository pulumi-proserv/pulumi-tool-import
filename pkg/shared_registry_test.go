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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

func TestNewRegistry_ServesEveryPackage(t *testing.T) {
	t.Parallel()
	reg := newRegistry(bridgedOptions{})
	for typ, pkgName := range map[string]string{
		"aws:s3/bucket:Bucket":                   "aws",
		"azure:core/resourceGroup:ResourceGroup": "azure",
		"aws-native:s3:Bucket":                   "aws-native",
		"azure-native:network:VirtualNetwork":    "azure-native",
	} {
		assert.Equal(t, pkgName, reg.Lookup(typ).Package(), typ)
	}
	assert.Equal(t, providers.Unsupported{}, reg.Lookup("gcp:storage/bucket:Bucket"))
}

func TestTranslateImportIDs_NativeEntryIsUnsupportedForTerraform(t *testing.T) {
	t.Parallel()
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "azure-native:network:VirtualNetwork", Name: "vnet", ID: "/subscriptions/s/x"},
		{Type: "random:index/randomString:RandomString", Name: "suffix", ID: "abcd"},
	}}
	res := TranslateImportIDsForProviders(importFile, &ModuleMap{}, nil)
	assert.Equal(t, []string{"azure-native:network:VirtualNetwork vnet: azure-native import IDs are not " +
		"composed from Terraform state; the ID is left as is"}, res.Unsupported)
	assert.Empty(t, res.Notes)
	assert.Equal(t, "/subscriptions/s/x", importFile.Resources[0].ID)
}

func TestResolveImportFileIDs_UnsupportedPackageIsReported(t *testing.T) {
	t.Parallel()
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "gcp:storage/bucket:Bucket", Name: "b"},
		{Type: "aws:s3/bucket:Bucket", Name: "logs"},
	}}
	res := ResolveImportFileIDs(importFile, anPreview(t), NewImportFileRegistry(azureNativeTestStrategy(t)), nil)
	assert.Equal(t, []string{
		"gcp:storage/bucket:Bucket b: gcp import IDs not supported; supply them in the import file",
		"aws:s3/bucket:Bucket logs: aws import IDs not supported from an import file; supply them in the import file",
	}, res.Unsupported)
	assert.Empty(t, res.Notes)
	assert.Equal(t, 2, res.Unresolved)
}

func TestPatchStateFromPreview_UnsupportedPackageIsReported(t *testing.T) {
	t.Parallel()
	bucketURN := anStack + "aws:s3/bucket:Bucket::logs"
	gcpURN := anStack + "gcp:storage/bucket:Bucket::b"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": anStack + "pulumi:providers:aws::default_7_0_0", "type": "pulumi:providers:aws",
			"custom": true},
		map[string]interface{}{"urn": bucketURN, "type": "aws:s3/bucket:Bucket", "custom": true, "id": "logs"},
		map[string]interface{}{"urn": gcpURN, "type": "gcp:storage/bucket:Bucket", "custom": true, "id": "b"},
	}}}
	stateData, err := json.Marshal(state)
	require.NoError(t, err)

	_, result, err := PatchStateFromPreview(stateData, anPreview(t), NewImportFileRegistry(azureNativeTestStrategy(t)))
	require.NoError(t, err)
	assert.Equal(t, []string{
		bucketURN + ": aws state patching not supported from an import file; state left as imported",
		gcpURN + ": gcp state patching not supported; state left as imported",
	}, result.Unsupported)
	assert.Equal(t, 3, result.NoFields)
}

func TestPatchState_TerraformLeavesNativeResourcesUnsupported(t *testing.T) {
	t.Parallel()
	vnetURN := "urn:pulumi:dev::p::azure-native:network:VirtualNetwork::vnet"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": vnetURN, "type": "azure-native:network:VirtualNetwork", "custom": true, "id": "x"},
	}}}
	stateData, err := json.Marshal(state)
	require.NoError(t, err)
	_, result, err := PatchStateWithArchiveOptions(stateData, &ModuleMap{}, &FieldsFile{}, nil, nil, nil, "", ArchiveOptions{})
	require.NoError(t, err)
	assert.Equal(t, []string{vnetURN + ": azure-native state patching not supported from Terraform state; " +
		"state left as imported"}, result.Unsupported)
	assert.Equal(t, 1, result.NoFields)
}
