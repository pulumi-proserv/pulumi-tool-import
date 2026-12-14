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

package azurenative

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoSpecFieldsLoad(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	s, err := LoadSpecFields(filepath.Join(filepath.Dir(file), "..", "..", "data", "azure-native-spec-fields.json"))
	require.NoError(t, err)
	meta := testMetadata(t)
	for _, typ := range []string{
		"azure-native:network:Subnet", "azure-native:network:VirtualNetwork",
		"azure-native:network:VirtualNetworkPeering", "azure-native:network:PrivateEndpoint",
		"azure-native:network:PrivateDnsZoneGroup", "azure-native:web:AppServicePlan",
		"azure-native:web:WebApp", "azure-native:web:WebAppSlot", "azure-native:resources:ResourceGroup",
	} {
		r, ok := s.Resources[typ]
		if assert.True(t, ok, typ) {
			assert.Equal(t, meta.Resource(typ).APIVersion, r.APIVersion, typ)
			assert.NotEmpty(t, r.File, typ)
		}
	}
}
