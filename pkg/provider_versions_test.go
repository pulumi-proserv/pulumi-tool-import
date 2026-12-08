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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildProviderVersions_FromDefaultProviderName(t *testing.T) {
	prov := func(urn string, inputs map[string]interface{}) interface{} {
		return map[string]interface{}{"urn": urn, "type": "pulumi:providers:azure-native", "custom": true, "inputs": inputs}
	}
	got := buildProviderVersions([]interface{}{
		prov("urn:pulumi:dev::p::pulumi:providers:azure-native::default_3_27_0", map[string]interface{}{}),
		prov("urn:pulumi:dev::p::pulumi:providers:azure-native::default_3_0_0_alpha_1", nil),
		prov("urn:pulumi:dev::p::pulumi:providers:azure-native::default", map[string]interface{}{}),
		prov("urn:pulumi:dev::p::pulumi:providers:azure-native::explicit", map[string]interface{}{}),
		prov("urn:pulumi:dev::p::pulumi:providers:azure-native::default_4_0_0", map[string]interface{}{"version": "4.1.0"}),
	})
	assert.Equal(t, map[string]string{
		"urn:pulumi:dev::p::pulumi:providers:azure-native::default_3_27_0":        "3.27.0",
		"urn:pulumi:dev::p::pulumi:providers:azure-native::default_3_0_0_alpha_1": "3.0.0-alpha.1",
		"urn:pulumi:dev::p::pulumi:providers:azure-native::default_4_0_0":         "4.1.0",
	}, got)
}
