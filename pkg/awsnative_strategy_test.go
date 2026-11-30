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

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/importid"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func noRoles(importid.Role) string { return "" }

func TestAWSNativeImportID_UsesNativeImportID(t *testing.T) {
	t.Parallel()
	id, err := ResolveCFNImportID("aws-native:apigateway:Resource", "native",
		CFNImportSource{NativeImportID: "abc|res1", PhysicalID: "res1", Get: noRoles})
	require.NoError(t, err)
	assert.Equal(t, "abc|res1", id)
}

func TestRegistry_CFNRoutesByPackage(t *testing.T) {
	t.Parallel()
	opts := bridgedOptions{cfnProvider: "classic"}
	aws := &countingStrategy{inner: newBridgedStrategy("aws", opts), opens: map[string]int{}}
	native := &countingStrategy{inner: newAWSNativeStrategy(opts), opens: map[string]int{}}
	reg := providers.NewRegistry(aws, native)

	id, err := resolveCFNImportIDWith(reg, "classic", "aws:s3/bucket:Bucket", CFNImportSource{PhysicalID: "my-bucket", Get: noRoles})
	require.NoError(t, err)
	assert.Equal(t, "my-bucket", id)
	_, err = resolveCFNImportIDWith(reg, "classic", "aws-native:apigateway:Resource", CFNImportSource{PhysicalID: "res1", Get: noRoles})
	require.NoError(t, err)

	assert.Equal(t, 1, aws.opens[""])
	assert.Equal(t, 1, native.opens[""])
}
