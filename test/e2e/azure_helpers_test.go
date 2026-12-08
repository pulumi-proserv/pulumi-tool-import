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
	"testing"
)

func TestAzureCredentialsMissing(t *testing.T) {
	full := azureCredentials{subscriptionID: "s", tenantID: "t", clientID: "c", oidcToken: "o"}
	if m := full.missing(); m != "" {
		t.Errorf("OIDC credentials reported missing %q", m)
	}
	secret := azureCredentials{subscriptionID: "s", tenantID: "t", clientID: "c", clientSecret: "x"}
	if m := secret.missing(); m != "" {
		t.Errorf("client-secret credentials reported missing %q", m)
	}
	if m := (azureCredentials{tenantID: "t", clientID: "c", oidcToken: "o"}).missing(); m != "ARM_SUBSCRIPTION_ID" {
		t.Errorf("missing() = %q, want ARM_SUBSCRIPTION_ID", m)
	}
	if m := (azureCredentials{subscriptionID: "s", tenantID: "t", clientID: "c"}).missing(); m != "ARM_OIDC_TOKEN or ARM_CLIENT_SECRET" {
		t.Errorf("missing() = %q, want the secret pair", m)
	}
}

func TestParseImportIDs(t *testing.T) {
	ids, err := parseImportIDs([]byte(`{"resources":[
		{"type":"azure:core/resourceGroup:ResourceGroup","name":"main","id":"/subscriptions/s/resourceGroups/rg"},
		{"type":"pulumi:providers:azure","name":"p","id":"x","component":true},
		{"type":"azure:network/subnet:Subnet","name":"endpoints","id":"<PLACEHOLDER>"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"azure:core/resourceGroup:ResourceGroup::main": "/subscriptions/s/resourceGroups/rg",
		"azure:network/subnet:Subnet::endpoints":       "<PLACEHOLDER>",
	}
	if len(ids) != len(want) {
		t.Fatalf("got %v, want %v", ids, want)
	}
	for k, v := range want {
		if ids[k] != v {
			t.Errorf("ids[%q] = %q, want %q", k, ids[k], v)
		}
	}
}

func TestResourceGroupGoneFromARMStatus(t *testing.T) {
	cases := []struct {
		status int
		body   string
		gone   bool
		err    bool
	}{
		{404, `{"error":{"code":"ResourceGroupNotFound"}}`, true, false},
		{200, `{"properties":{"provisioningState":"Deleting"}}`, false, false},
		{200, `{"properties":{"provisioningState":"Succeeded"}}`, false, false},
		{403, `{"error":{"code":"AuthorizationFailed"}}`, false, true},
	}
	for _, c := range cases {
		gone, detail, err := resourceGroupGoneFromARM(c.status, []byte(c.body))
		if gone != c.gone || (err != nil) != c.err {
			t.Errorf("status %d: gone=%v err=%v detail=%q, want gone=%v err=%v", c.status, gone, err, detail, c.gone, c.err)
		}
	}
}

func TestTaggedResourceGroupNames(t *testing.T) {
	names, err := taggedResourceGroupNames([]byte(`{"value":[{"name":"pti-e2e-a"},{"name":"pti-e2e-b"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "pti-e2e-a" || names[1] != "pti-e2e-b" {
		t.Errorf("names = %v", names)
	}
}
