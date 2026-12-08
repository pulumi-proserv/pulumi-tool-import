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

import (
	"strings"
	"testing"
)

func TestGenerateClassifiesImportStepIgnores(t *testing.T) {
	out, err := generate("testdata/checkout", "testdata/pulumi/bridge-metadata.json", "testdata/pulumi/schema.json")
	if err != nil {
		t.Fatal(err)
	}

	thing := out.Fields["azure:demo/thing:Thing"]
	app := out.Fields["azure:demo/app:App"]

	notRead := map[string]map[string]field{"thing": thing, "app": app}
	want := map[string][]string{
		"thing": {"passwordValue", "keepFlag", "customData"},
		"app":   {"zipDeployFile", "token"},
	}
	for res, fields := range want {
		if len(notRead[res]) != len(fields) {
			t.Errorf("%s: got %d not_read fields %v, want %v", res, len(notRead[res]), keys(notRead[res]), fields)
		}
		for _, f := range fields {
			e, ok := notRead[res][f]
			if !ok {
				t.Errorf("%s.%s: want not_read", res, f)
				continue
			}
			if !strings.Contains(e.Comment, "ImportStep") || !strings.Contains(e.Comment, "terraform-provider-azurerm/internal/services/demo/") {
				t.Errorf("%s.%s: evidence %q must cite the ImportStep and Read", res, f, e.Comment)
			}
		}
	}
	if !strings.Contains(thing["passwordValue"].Comment, "sensitive") {
		t.Errorf("password evidence must say sensitive: %q", thing["passwordValue"].Comment)
	}
	if thing["keepFlag"].Default != true {
		t.Errorf("keep_flag default = %v, want true", thing["keepFlag"].Default)
	}
	if app["token"].Default != "abc" {
		t.Errorf("token default = %v, want abc", app["token"].Default)
	}
	if thing["passwordValue"].Default != nil {
		t.Errorf("password has no schema default")
	}

	wantExcluded := map[string]map[string]string{
		"azurerm_demo_thing": {
			"create_mode":    "set by",
			"license_type":   "set by",
			"helper_set":     "set by",
			"secret_wo":      "write-only",
			"nested.0.value": "nested",
		},
		"azurerm_demo_app": {
			"app_setting": "assigned by",
			"password":    "no schema entry",
		},
	}
	for typ, fields := range wantExcluded {
		for f, reason := range fields {
			got, ok := out.Excluded[typ][f]
			if !ok {
				t.Errorf("%s.%s: want excluded (%s)", typ, f, reason)
				continue
			}
			if !strings.Contains(got, reason) {
				t.Errorf("%s.%s: reason %q, want it to mention %q", typ, f, got, reason)
			}
		}
	}
	if len(out.Unresolved["azurerm_demo_thing"]) != 1 {
		t.Errorf("a non-literal ImportStep argument must be recorded as unresolved: %v", out.Unresolved)
	}
}

func keys(m map[string]field) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
