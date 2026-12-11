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

const windowsWebAppType = "azure:appservice/windowsWebApp:WindowsWebApp"

// webAppState is a pulumi-azure web app as "pulumi import" left it: Read
// stores "" for a default action Azure returns as null, and its flatten code
// drops Azure's catch-all rule (address "Any"), so only user rules remain.
func webAppState(t *testing.T, siteConfig map[string]interface{}) ([]byte, string) {
	t.Helper()
	provURN := anStack + "pulumi:providers:azure::default_6_40_2"
	appURN := anStack + windowsWebAppType + "::app"
	state := map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": []interface{}{
		map[string]interface{}{"urn": provURN, "type": "pulumi:providers:azure", "custom": true, "id": "p1",
			"inputs": map[string]interface{}{"version": "6.40.2"}},
		map[string]interface{}{"urn": appURN, "type": windowsWebAppType, "custom": true, "id": "/app",
			"provider": provURN + "::p1",
			"inputs":   map[string]interface{}{"name": "app", "siteConfig": map[string]interface{}{}},
			"outputs":  map[string]interface{}{"name": "app", "siteConfig": siteConfig}},
	}}}
	data, err := json.Marshal(state)
	require.NoError(t, err)
	return data, appURN
}

func patchWebApp(t *testing.T, siteConfig map[string]interface{}) (map[string]interface{}, ResourceCorrections, *PatchStateResult) {
	t.Helper()
	stateData, appURN := webAppState(t, siteConfig)
	preview := anPreview(t, step(appURN, map[string]interface{}{"name": "app"}))
	out, result, err := PatchStateFromPreview(stateData, preview,
		NewImportFilePatchRegistry(azureNativeTestStrategy(t), &FieldsFile{Fields: map[string]FieldCategory{}}))
	require.NoError(t, err)
	var patched map[string]interface{}
	require.NoError(t, json.Unmarshal(out, &patched))
	var outputs map[string]interface{}
	for _, raw := range patched["deployment"].(map[string]interface{})["resources"].([]interface{}) {
		if r := raw.(map[string]interface{}); r["urn"] == appURN {
			outputs = r["outputs"].(map[string]interface{})["siteConfig"].(map[string]interface{})
		}
	}
	var rc ResourceCorrections
	for _, r := range result.Resources {
		if r.URN == appURN {
			rc = r
		}
	}
	return outputs, rc, result
}

func TestWebAppDefaultAction_NoRulesMeansAllow(t *testing.T) {
	t.Parallel()
	sc, rc, result := patchWebApp(t, map[string]interface{}{
		"ipRestrictionDefaultAction": "", "ipRestrictions": []interface{}{},
		"scmIpRestrictionDefaultAction": "", "scmIpRestrictions": []interface{}{},
	})
	assert.Equal(t, "Allow", sc["ipRestrictionDefaultAction"])
	assert.Equal(t, "Allow", sc["scmIpRestrictionDefaultAction"])
	assert.Equal(t, []providers.FieldChange{
		{Path: "siteConfig.ipRestrictionDefaultAction", Value: "Allow", Reason: "azure_catch_all_rule", Evidence: "write-test"},
		{Path: "siteConfig.scmIpRestrictionDefaultAction", Value: "Allow", Reason: "azure_catch_all_rule", Evidence: "write-test"},
	}, rc.Adds)
	assert.Empty(t, rc.Notes)
	assert.Equal(t, 1, result.Patched)
}

func TestWebAppDefaultAction_RulesMeanDenyAndAreReported(t *testing.T) {
	t.Parallel()
	rule := map[string]interface{}{"name": "office", "action": "Allow", "ipAddress": "203.0.113.1/32", "priority": 100}
	sc, rc, _ := patchWebApp(t, map[string]interface{}{
		"ipRestrictionDefaultAction": "", "ipRestrictions": []interface{}{rule},
		"scmIpRestrictionDefaultAction": "Allow", "scmIpRestrictions": []interface{}{},
	})
	assert.Equal(t, "Deny", sc["ipRestrictionDefaultAction"])
	assert.Equal(t, "Allow", sc["scmIpRestrictionDefaultAction"], "a value Azure returned is never changed")
	assert.Equal(t, []providers.FieldChange{
		{Path: "siteConfig.ipRestrictionDefaultAction", Value: "Deny", Reason: "azure_catch_all_rule", Evidence: "write-test"},
	}, rc.Adds)
	assert.Equal(t, []string{
		"siteConfig.ipRestrictionDefaultAction: Azure has no default action and the site has access rules, so it " +
			"denies unmatched traffic (Deny all); pulumi-azure's default is Allow, which would open the site. " +
			"Set Deny in the program to keep it closed",
	}, rc.Notes)
}

func TestWebAppDefaultAction_ScmUsingMainRulesIsLeftAndReported(t *testing.T) {
	t.Parallel()
	sc, rc, _ := patchWebApp(t, map[string]interface{}{
		"ipRestrictionDefaultAction": "Deny", "ipRestrictions": []interface{}{},
		"scmIpRestrictionDefaultAction": "", "scmIpRestrictions": []interface{}{},
		"scmUseMainIpRestriction": true,
	})
	assert.Equal(t, "", sc["scmIpRestrictionDefaultAction"])
	assert.Empty(t, rc.Adds)
	assert.Equal(t, []string{
		"siteConfig.scmIpRestrictionDefaultAction: Azure has no default action and scm uses the main site's " +
			"rules; what that means is untested, so it is left as imported",
	}, rc.Notes)
}

func TestWebAppDefaultAction_TerraformSourceIsUntouched(t *testing.T) {
	t.Parallel()
	inputs := map[string]interface{}{"siteConfig": map[string]interface{}{}}
	outputs := map[string]interface{}{"siteConfig": map[string]interface{}{
		"ipRestrictionDefaultAction": "", "ipRestrictions": []interface{}{}}}
	adds, notes := webAppDefaultActions(windowsWebAppType, providers.SourceTF, inputs, outputs)
	assert.Empty(t, adds)
	assert.Empty(t, notes)
	assert.Equal(t, "", outputs["siteConfig"].(map[string]interface{})["ipRestrictionDefaultAction"])
}
