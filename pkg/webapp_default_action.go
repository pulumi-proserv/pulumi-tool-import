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
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// webAppTypes are the pulumi-azure web app types whose site config has
// access-restriction default actions.
var webAppTypes = map[string]bool{
	"azure:appservice/windowsWebApp:WindowsWebApp":         true,
	"azure:appservice/linuxWebApp:LinuxWebApp":             true,
	"azure:appservice/windowsWebAppSlot:WindowsWebAppSlot": true,
	"azure:appservice/linuxWebAppSlot:LinuxWebAppSlot":     true,
}

// webAppDefaultActions records the access-restriction default action Azure
// enforces when it returns none, for a web app imported from an import file.
//
// Azure returns a null default action for a site where none was set. azurerm
// stores it as "", and its schema Default is Allow, so preview shows a
// change. A write test (team-ce, 2026-12-10) showed what null means: Azure
// appends a catch-all rule (address "Any", priority 2147483647) that is
// "Allow all" while the site has no rules of its own and "Deny all" once it
// has one, and probes from outside matched (200 vs 403). azurerm's flatten
// code drops every "Any" rule, so in pulumi-azure state an empty rule list
// means only the catch-all exists.
//
// The enforced action is written into outputs, the state the bridge diffs
// against. Deny is reported: pulumi-azure's default would open the site.
// When scm uses the main site's rules, its meaning is untested and it is left.
func webAppDefaultActions(resType, sourceKind string, inputs, outputs map[string]interface{},
) ([]providers.FieldChange, []string) {
	if !webAppTypes[resType] || sourceKind != providers.SourceImportFile {
		return nil, nil
	}
	sc, ok := outputs["siteConfig"].(map[string]interface{})
	if !ok {
		return nil, nil
	}
	var adds []providers.FieldChange
	var notes []string
	for _, f := range []struct{ action, rules string }{
		{"ipRestrictionDefaultAction", "ipRestrictions"},
		{"scmIpRestrictionDefaultAction", "scmIpRestrictions"},
	} {
		if v, present := sc[f.action]; present && v != "" && v != nil {
			continue
		}
		if _, present := sc[f.action]; !present {
			continue
		}
		path := "siteConfig." + f.action
		if f.action == "scmIpRestrictionDefaultAction" && sc["scmUseMainIpRestriction"] == true {
			notes = append(notes, path+": Azure has no default action and scm uses the main site's rules; "+
				"what that means is untested, so it is left as imported")
			continue
		}
		rules, _ := sc[f.rules].([]interface{})
		action := "Allow"
		if len(rules) > 0 {
			action = "Deny"
			notes = append(notes, path+": Azure has no default action and the site has access rules, so it "+
				"denies unmatched traffic (Deny all); pulumi-azure's default is Allow, which would open the site. "+
				"Set Deny in the program to keep it closed")
		}
		sc[f.action] = action
		adds = append(adds, providers.FieldChange{Path: path, Value: action,
			Reason: "azure_catch_all_rule", Evidence: "write-test"})
	}
	return adds, notes
}
