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
	"strings"
	"testing"
)

func fillTestState(t *testing.T, resources string) []interface{} {
	t.Helper()
	var out []interface{}
	if err := json.Unmarshal([]byte(resources), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func inputsOf(t *testing.T, raw []interface{}, urn string) map[string]interface{} {
	t.Helper()
	for _, r := range raw {
		m := r.(map[string]interface{})
		if m["urn"] == urn {
			in, _ := m["inputs"].(map[string]interface{})
			return in
		}
	}
	t.Fatalf("no resource %s", urn)
	return nil
}

const (
	provURN = "urn:pulumi:s::p::pulumi:providers:azure::workload"
	compURN = "urn:pulumi:s::p::pkg:index:Comp::c"
)

// A redacted secret in the preview must never become a provider input: the
// next import configures the provider with it and Azure rejects the
// subscription ID "[secret]".
func TestFillUnrecordedInputs_SkipsRedactedSecrets(t *testing.T) {
	raw := fillTestState(t, `[{"urn":"`+provURN+`","type":"pulumi:providers:azure","custom":true}]`)
	program := map[string]map[string]interface{}{provURN: {
		"subscriptionId": "[secret]", "version": "6.40.2",
	}}
	res := &PatchStateResult{}
	fillUnrecordedInputs(raw, program, res, true)

	in := inputsOf(t, raw, provURN)
	if _, has := in["subscriptionId"]; has {
		t.Fatalf("secret placeholder written to state: %v", in)
	}
	if in["version"] != "6.40.2" {
		t.Fatalf("version not filled: %v", in)
	}
	if len(res.Resources) != 1 || !strings.Contains(strings.Join(res.Resources[0].Notes, "\n"), "subscriptionId") {
		t.Fatalf("skipped secret not reported: %+v", res.Resources)
	}
}

// An input unknown at preview time (here, an ID of a resource not yet
// imported) must not be recorded as if it were the real value.
func TestFillUnrecordedInputs_SkipsUnknowns(t *testing.T) {
	raw := fillTestState(t, `[{"urn":"`+compURN+`","type":"pkg:index:Comp","custom":false}]`)
	program := map[string]map[string]interface{}{compURN: {
		"targetResourceId": unknownPlaceholder,
		"nested":           map[string]interface{}{"id": unknownPlaceholder},
		"name":             "app",
	}}
	res := &PatchStateResult{}
	fillUnrecordedInputs(raw, program, res, false)

	in := inputsOf(t, raw, compURN)
	if _, has := in["targetResourceId"]; has {
		t.Fatalf("unknown written to state: %v", in)
	}
	if _, has := in["nested"]; has {
		t.Fatalf("nested unknown written to state: %v", in)
	}
	if in["name"] != "app" {
		t.Fatalf("known input not filled: %v", in)
	}
}

// A component's inputs come only from the program, so a recorded value that
// differs from the current program (an earlier run's value, or a placeholder
// saved before this fix) is replaced. Otherwise preview shows the component
// as changed forever.
func TestFillUnrecordedInputs_ReplacesStaleComponentInputs(t *testing.T) {
	raw := fillTestState(t, `[{"urn":"`+compURN+`","type":"pkg:index:Comp","custom":false,
		"inputs":{"publicNetworkAccess":"Enabled","targetResourceId":"`+unknownPlaceholder+`","same":"x"}}]`)
	program := map[string]map[string]interface{}{compURN: {
		"publicNetworkAccess": "Disabled",
		"targetResourceId":    "/subscriptions/s/resourceGroups/g/providers/Microsoft.Web/sites/a",
		"same":                "x",
	}}
	res := &PatchStateResult{}
	fillUnrecordedInputs(raw, program, res, false)

	in := inputsOf(t, raw, compURN)
	if in["publicNetworkAccess"] != "Disabled" || !strings.HasSuffix(in["targetResourceId"].(string), "/sites/a") {
		t.Fatalf("stale inputs kept: %v", in)
	}
	if len(res.Resources) != 1 || len(res.Resources[0].Adds) != 2 {
		t.Fatalf("want 2 reported changes, got %+v", res.Resources)
	}
}

// A recorded component input is kept when the program's value is unknown or
// secret: the recorded one may be real, and the placeholder certainly is not.
func TestFillUnrecordedInputs_KeepsRecordedValueOverPlaceholder(t *testing.T) {
	raw := fillTestState(t, `[{"urn":"`+compURN+`","type":"pkg:index:Comp","custom":false,
		"inputs":{"targetResourceId":"/real"}}]`)
	program := map[string]map[string]interface{}{compURN: {"targetResourceId": unknownPlaceholder}}
	fillUnrecordedInputs(raw, program, &PatchStateResult{}, false)
	if got := inputsOf(t, raw, compURN)["targetResourceId"]; got != "/real" {
		t.Fatalf("recorded value overwritten: %v", got)
	}
}

// Provider inputs that are already recorded are left alone: they are what the
// provider was configured with.
func TestFillUnrecordedInputs_KeepsRecordedProviderInputs(t *testing.T) {
	raw := fillTestState(t, `[{"urn":"`+provURN+`","type":"pulumi:providers:azure","custom":true,
		"inputs":{"environment":"usgovernment"}}]`)
	program := map[string]map[string]interface{}{provURN: {"environment": "public"}}
	fillUnrecordedInputs(raw, program, &PatchStateResult{}, true)
	if got := inputsOf(t, raw, provURN)["environment"]; got != "usgovernment" {
		t.Fatalf("provider input overwritten: %v", got)
	}
}
