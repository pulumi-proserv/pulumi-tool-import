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

package cfn

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
)

func TestDiffFieldsHasApiGatewayIntegrationDefaults(t *testing.T) {
	t.Parallel()

	integration, ok := pkg.BuiltinFieldsFor("aws").Fields["aws:apigateway/integration:Integration"]
	require.True(t, ok, "expected aws:apigateway/integration:Integration entry in fields")

	_, ok = integration.NotRead["passthroughBehavior"]
	require.True(t, ok, "expected not_read.passthroughBehavior on aws:apigateway/integration:Integration")
}
