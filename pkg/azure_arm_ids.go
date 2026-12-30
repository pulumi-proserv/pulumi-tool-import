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
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// AzureARMIDs is, per pulumi-azure type, the ARM ID template its import ID
// follows. A pulumi-azure import ID is the resource's ARM ID, so a program
// that sets the resource's name, resource group and parents determines it.
type AzureARMIDs struct {
	// Provider and Version name the azurerm release the templates come from.
	Provider string
	Version  string
	Types    map[string]AzureARMIDTemplate
}

// AzureARMIDTemplate is one type's ARM ID template.
type AzureARMIDTemplate struct {
	// Template has a {segment} for each value, such as
	// /subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Network/virtualNetworks/{virtualNetworkName}.
	Template string
	// Inputs maps a segment to the program input that holds its value,
	// where the type has one.
	Inputs map[string]string
	// Resource is the azurerm resource the type bridges, and Source the
	// file that declares the ID type, for the evidence.
	Resource string
	Source   string
}

// ParseAzureARMIDs reads AzureARMIDs JSON and checks every template.
func ParseAzureARMIDs(b []byte) (*AzureARMIDs, error) {
	var d AzureARMIDs
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	for typ, t := range d.Types {
		segs := armTemplateParams(t.Template)
		// A scoped type's template starts with a segment that holds a whole
		// ARM ID: {scope}/providers/....
		if !strings.HasPrefix(t.Template, "/") && !strings.HasPrefix(t.Template, "{") || len(segs) == 0 {
			return nil, fmt.Errorf("%s: template %q has no {segment}", typ, t.Template)
		}
		for seg := range t.Inputs {
			if !segs[seg] {
				return nil, fmt.Errorf("%s: input for %q, which template %q does not have", typ, seg, t.Template)
			}
		}
	}
	return &d, nil
}

// BuiltinAzureARMIDs is the built-in pulumi-azure ARM ID templates.
func BuiltinAzureARMIDs() *AzureARMIDs { return builtinAzureARMIDs }

func armTemplateParams(tmpl string) map[string]bool {
	out := map[string]bool{}
	for _, s := range strings.Split(tmpl, "/") {
		if isARMParam(s) {
			out[s[1:len(s)-1]] = true
		}
	}
	return out
}

func isARMParam(s string) bool { return len(s) > 2 && s[0] == '{' && s[len(s)-1] == '}' }

// azurePackage is the pulumi-azure package name.
const azurePackage = "azure"

// previewUnknown is the value "pulumi preview --json" shows for an input
// that is not known until the update.
const previewUnknown = unknownPlaceholder

// azureARMIDResolver composes pulumi-azure import IDs from the program's
// inputs for the program source.
type azureARMIDResolver struct {
	ids          *AzureARMIDs
	subscription string
}

// ImportID fills the type's template. Each segment takes, in order: the
// program input named for it; a value from an ARM ID the resource refers
// to, where that ID's path is a prefix of the template (an input that is
// an ARM ID, the resolved ID of a resource an input depends on, or the ID
// of a Pulumi ancestor); and for subscriptionId the configured
// subscription.
func (r azureARMIDResolver) ImportID(_ context.Context, m providers.Match) (providers.ImportID, bool, error) {
	src, ok := m.Source.(providers.ProgramSource)
	if !ok {
		return providers.ImportID{}, false, nil
	}
	if st, ok := azureScopedTypes[m.Type]; ok {
		return scopedImportID(m, src, st)
	}
	t, ok := r.ids.Types[m.Type]
	if !ok {
		return providers.ImportID{}, false, nil
	}
	fromRefs := armRefValues(t.Template, armRefs(src, m.Parent))
	var missing []string
	segs := strings.Split(t.Template, "/")
	for i, s := range segs {
		if !isARMParam(s) {
			continue
		}
		name := s[1 : len(s)-1]
		v := ""
		if in := t.Inputs[name]; in != "" {
			if x, ok := src.Inputs[in].(string); ok && x != previewUnknown {
				v = x
			}
		}
		if v == "" {
			v = fromRefs[strings.ToLower(name)]
		}
		if v == "" && name == "subscriptionId" {
			v = r.subscription
		}
		if v == "" {
			missing = append(missing, armMissing(name, t.Inputs[name]))
			continue
		}
		segs[i] = v
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return providers.ImportID{}, false, errImportIDNote{fmt.Sprintf(
			"%s: cannot compose import ID %s: no value for %s", armMatchName(m), t.Template, strings.Join(missing, ", "))}
	}
	return providers.ImportID{ID: strings.Join(segs, "/"), Evidence: "arm-id:" + t.Resource}, true, nil
}

// azureScopedType is a type that attaches to another resource of any kind:
// its import ID is that resource's whole ARM ID, a separator and its name.
// The generated templates can't hold these, because the scope spans a
// varying number of path segments.
type azureScopedType struct {
	resource   string // the azurerm resource
	scopeInput string
	separator  string
	// notScopes are types that can't be the scope. An input that depends on
	// one addresses something below it.
	notScopes map[string]bool
}

var azureScopedTypes = map[string]azureScopedType{
	// ParseMonitorDiagnosticId: "<target resource ID>|<name>".
	"azure:monitoring/diagnosticSetting:DiagnosticSetting": {
		resource: "azurerm_monitor_diagnostic_setting", scopeInput: "targetResourceId", separator: "|",
		// A logical SQL server takes no diagnostic settings. Its auditing
		// uses its master database: <server ID>/databases/master.
		notScopes: map[string]bool{"azure:mssql/server:Server": true},
	},
	"azure:management/lock:Lock": {
		resource: "azurerm_management_lock", scopeInput: "scope",
		separator: "/providers/Microsoft.Authorization/locks/",
	},
}

// scopedImportID composes an azureScopedType's ID. The scope is the input
// itself or, when the preview doesn't know it, the resolved ID of the one
// resource it depends on. The preview can't show whether the program adds to
// that ID (site.id + "/slots/x"), so that case carries a warning. With several
// dependencies the scope is reported, not guessed.
func scopedImportID(m providers.Match, src providers.ProgramSource, st azureScopedType) (providers.ImportID, bool, error) {
	scope, _ := src.Inputs[st.scopeInput].(string)
	unknown := scope == previewUnknown
	if placeholderKind(scope) != "" || !strings.HasPrefix(scope, "/") {
		scope = ""
	}
	warning := ""
	if unknown {
		if deps := src.InputDeps[st.scopeInput]; len(deps) == 1 && !st.notScopes[deps[0].Type] {
			if ds, ok := deps[0].Source.(providers.ProgramSource); ok {
				scope = ds.ID
			}
		}
	}
	name, _ := src.Inputs["name"].(string)
	if placeholderKind(name) != "" {
		name = ""
	}
	if unknown && scope != "" {
		warning = fmt.Sprintf("%s: import ID assumes %s is exactly %s; if the program adds to that ID, correct the entry",
			armMatchName(m), st.scopeInput, scope)
	}
	var missing []string
	if name == "" {
		missing = append(missing, armMissing("name", "name"))
	}
	if scope == "" {
		missing = append(missing, armMissing("scope", st.scopeInput))
	}
	if len(missing) > 0 {
		return providers.ImportID{}, false, errImportIDNote{fmt.Sprintf(
			"%s: cannot compose import ID {scope}%s{name}: no value for %s",
			armMatchName(m), st.separator, strings.Join(missing, ", "))}
	}
	return providers.ImportID{ID: scope + st.separator + name, Evidence: "arm-id:" + st.resource, Warning: warning}, true, nil
}

func armMissing(seg, input string) string {
	switch {
	case seg == "subscriptionId":
		return "subscriptionId (set --subscription or $ARM_SUBSCRIPTION_ID)"
	case input != "":
		return fmt.Sprintf("%s (input %s is not set or not known before the update)", seg, input)
	}
	return seg
}

func armMatchName(m providers.Match) string {
	if m.URN != "" {
		return m.URN
	}
	return m.Type + " " + m.Name
}

// armRefs lists the ARM IDs a resource refers to: string inputs that are
// ARM IDs, the resolved IDs of resources its inputs depend on, and the IDs
// of its Pulumi ancestors. Earlier ones win.
func armRefs(src providers.ProgramSource, parent *providers.Match) []string {
	var out []string
	for _, k := range armSortedKeys(src.Inputs) {
		if s, ok := src.Inputs[k].(string); ok && strings.HasPrefix(strings.ToLower(s), "/subscriptions/") {
			out = append(out, s)
		}
	}
	for _, k := range armSortedKeys(src.InputDeps) {
		for _, d := range src.InputDeps[k] {
			if ds, ok := d.Source.(providers.ProgramSource); ok && ds.ID != "" {
				out = append(out, ds.ID)
			}
		}
	}
	for a := parent; a != nil; a = a.Parent {
		if as, ok := a.Source.(providers.ProgramSource); ok && as.ID != "" {
			out = append(out, as.ID)
		}
	}
	return out
}

func armSortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// armRefValues takes segment values from ARM IDs whose path matches a
// leading part of tmpl that ends in a segment, keyed by lower-cased
// segment name. A reference that matches more of the template wins over
// one that matches less; among equals, the earlier one wins.
func armRefValues(tmpl string, refs []string) map[string]string {
	ts := strings.Split(strings.Trim(tmpl, "/"), "/")
	out := map[string]string{}
	depth := map[string]int{}
	for _, ref := range refs {
		is := strings.Split(strings.Trim(ref, "/"), "/")
		if len(is) > len(ts) || len(is) == 0 || !isARMParam(ts[len(is)-1]) {
			continue
		}
		vals := map[string]string{}
		ok := true
		for i, seg := range is {
			if isARMParam(ts[i]) {
				vals[strings.ToLower(ts[i][1:len(ts[i])-1])] = seg
			} else if !strings.EqualFold(ts[i], seg) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for k, v := range vals {
			if d, set := depth[k]; !set || len(is) > d {
				out[k], depth[k] = v, len(is)
			}
		}
	}
	return out
}
