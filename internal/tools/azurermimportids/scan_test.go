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
	"testing"
)

func TestScanClassifiesImportSteps(t *testing.T) {
	types, err := scan("testdata/checkout")
	if err != nil {
		t.Fatal(err)
	}

	subnet, ok := types["azurerm_subnet"]
	if !ok {
		t.Fatal("azurerm_subnet: plain ImportStep must yield a pass-through entry")
	}
	if subnet.Template != "{id}" || subnet.Manual {
		t.Errorf("azurerm_subnet: got %+v, want template {id}", subnet)
	}
	if want := "terraform-provider-azurerm/internal/services/network/subnet_resource_test.go:11 acceptance.TestData.ImportStep (imports the state ID)"; subnet.Evidence != want {
		t.Errorf("azurerm_subnet evidence = %q, want %q", subnet.Evidence, want)
	}
	if want := "terraform-provider-azurerm/website/docs/r/subnet.html.markdown"; subnet.DocsSource != want {
		t.Errorf("azurerm_subnet docsSource = %q, want %q", subnet.DocsSource, want)
	}
	if subnet.Docs == "" {
		t.Error("azurerm_subnet: docs example missing")
	}

	if _, ok := types["azurerm_subnet_no_import"]; ok {
		t.Error("a type with no import step has no evidence and must be absent")
	}

	// A negative test (ExpectError) does not establish an accepted form.
	if e := types["azurerm_subnet_override"]; e.Template != "{id}" {
		t.Errorf("azurerm_subnet_override: an ExpectError override must not displace ImportStep evidence; got %+v", e)
	}

	positive := types["azurerm_subnet_positive"]
	if !positive.Manual || positive.Template != "" {
		t.Errorf("azurerm_subnet_positive: a passing explicit import ID must be manual; got %+v", positive)
	}
}
