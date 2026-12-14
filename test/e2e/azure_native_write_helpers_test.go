// Copyright 2016-2025, Pulumi Corporation.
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

package e2e

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const writeStateFixture = `{"deployment":{"resources":[
 {"urn":"urn:pulumi:a::p::pulumi:providers:azure-native::anp","type":"pulumi:providers:azure-native","id":"pid"},
 {"urn":"urn:pulumi:a::p::azure-native:resources:ResourceGroup::rg","type":"azure-native:resources:ResourceGroup","id":"/subscriptions/s/resourceGroups/g",
  "outputs":{"name":"g","location":"eastus"}},
 {"urn":"urn:pulumi:a::p::azure-native:resources:ResourceGroup$azure-native:web:WebApp::app","type":"azure-native:web:WebApp","id":"/subscriptions/s/resourceGroups/g/providers/Microsoft.Web/sites/x",
  "outputs":{"httpsOnly":true,"siteConfig":{"http20Enabled":false}}}
]}}`

func TestFillImportIDsFromState(t *testing.T) {
	t.Parallel()
	skeleton := []byte(`{"resources":[
	  {"type":"pulumi:providers:azure-native","name":"anp"},
	  {"type":"azure-native:resources:ResourceGroup","name":"rg","id":""},
	  {"type":"azure-native:web:WebApp","name":"app","id":"","parent":"rg"},
	  {"type":"azure-native:web:WebAppSlot","name":"slot","id":""}]}`)
	out, missing, err := fillImportIDsFromState(skeleton, []byte(writeStateFixture))
	require.NoError(t, err)
	assert.Equal(t, []string{"azure-native:web:WebAppSlot::slot"}, missing)
	var f struct {
		Resources []map[string]interface{} `json:"resources"`
	}
	require.NoError(t, json.Unmarshal(out, &f))
	assert.NotContains(t, f.Resources[0], "id", "pulumi import creates providers, so they take no ID")
	assert.Equal(t, "/subscriptions/s/resourceGroups/g", f.Resources[1]["id"])
	assert.Equal(t, "/subscriptions/s/resourceGroups/g/providers/Microsoft.Web/sites/x", f.Resources[2]["id"])
	assert.Equal(t, "rg", f.Resources[2]["parent"], "other keys survive")
}

func TestStateOutputsByURN(t *testing.T) {
	t.Parallel()
	got, err := stateOutputsByURN([]byte(writeStateFixture))
	require.NoError(t, err)
	assert.Len(t, got, 2, "providers are skipped")
	app := got["urn:pulumi:a::p::azure-native:resources:ResourceGroup$azure-native:web:WebApp::app"]
	assert.Equal(t, "azure-native:web:WebApp", app.Type)
	assert.Equal(t, true, app.Outputs["httpsOnly"])
}

func TestWriteCandidates(t *testing.T) {
	t.Parallel()
	report := []byte(`{"Resources":[
	  {"URN":"urn:a","Type":"azure-native:web:WebApp","Differences":[
	    {"Path":"siteConfig.phpVersion","Why":"unverified"},
	    {"Path":"reserved","Why":"create-only in the spec","Fix":"set reserved = false in the program to match Azure"},
	    {"Path":"tags","Why":"map replaced as whole","Fix":"add tags[\"k\"] = \"v\" in the program to match Azure"},
	    {"Path":"siteConfig.ipSecurityRestrictions[name=Deny all]","Why":"imported element the program lacks"}]},
	  {"URN":"urn:b","Type":"azure-native:resources:ResourceGroup"}]}`)
	got, err := writeCandidates(report)
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"urn:a": {
		"siteConfig.phpVersion", "siteConfig.ipSecurityRestrictions[name=Deny all]"}}, got,
		"create-only and map differences have a known fix; omitting them is not under test")
}

func TestWriteStorageAccountName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "ptiwtlocal0a1b2c3d", writeStorageAccountName("local-0a1b2c3d"))
	assert.Equal(t, "ptiwtgh1234567890123451", writeStorageAccountName("gh123456789012345-1"))
}

func TestProviderCreateURNs(t *testing.T) {
	t.Parallel()
	preview := []byte(`{"steps":[
	  {"op":"create","urn":"urn:pulumi:b::p::pulumi:pulumi:Stack::p-b","newState":{"type":"pulumi:pulumi:Stack"}},
	  {"op":"create","urn":"urn:pulumi:b::p::pulumi:providers:azure-native::anp","newState":{"type":"pulumi:providers:azure-native"}},
	  {"op":"same","urn":"urn:pulumi:b::p::pulumi:providers:azure-native::old","newState":{"type":"pulumi:providers:azure-native"}},
	  {"op":"create","urn":"urn:pulumi:b::p::azure-native:resources:ResourceGroup::rg","newState":{"type":"azure-native:resources:ResourceGroup"}}]}`)
	got, err := providerCreateURNs(preview)
	require.NoError(t, err)
	assert.Equal(t, []string{"urn:pulumi:b::p::pulumi:providers:azure-native::anp"}, got)
}
