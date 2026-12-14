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

package cfn

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These goldens pin resolve cfn output across the provider-strategy refactor.
// A test dependency already registers -update in this binary; reuse it.
func updateGolden() bool {
	f := flag.Lookup("update")
	return f != nil && f.Value.String() == "true"
}

func goldenStackDigest() *StackDigest {
	return &StackDigest{Resources: []CfnResource{
		{LogicalID: "ApiPermission", CfnType: "AWS::Lambda::Permission", PulumiType: "aws:lambda/permission:Permission",
			Attributes: map[string]interface{}{"FunctionName": "fn-dev-api", "Id": "AllowApiGw"}},
		{LogicalID: "TaskPolicy", CfnType: "AWS::IAM::Policy", PulumiType: "aws:iam/policy:Policy",
			ImportID: "arn:aws:iam::123456789012:policy/p"},
		{LogicalID: "Dep", CfnType: "AWS::ApiGateway::Deployment", NativeImportID: "dep|abc",
			Attributes: map[string]interface{}{"RestApiId": "abc", "Id": "dep"}},
		{LogicalID: "NativeRes", CfnType: "AWS::ApiGateway::Resource", NativeImportID: "abc|res1",
			Attributes: map[string]interface{}{"RestApiId": "abc", "Id": "res1"}},
		{LogicalID: "Bucket", CfnType: "AWS::S3::Bucket", PulumiType: "aws:s3/bucket:Bucket", PhysicalID: "my-bucket"},
		{LogicalID: "BadPermission", CfnType: "AWS::Lambda::Permission", PulumiType: "aws:lambda/permission:Permission",
			PhysicalID: "fallback", Attributes: map[string]interface{}{"FunctionName": "fn"}},
	}}
}

func goldenCFNImportFile() *pkg.ImportFile {
	return &pkg.ImportFile{Resources: []pkg.ImportEntry{
		{Type: "aws:lambda/permission:Permission", Name: "app-ApiPermission"},
		{Type: "aws:iam/policy:Policy", Name: "app-TaskPolicy"},
		{Type: "aws:apigateway/deployment:Deployment", Name: "app-Dep"},
		{Type: "aws-native:apigateway:Resource", Name: "app-NativeRes"},
		{Type: "aws:s3/bucket:Bucket", Name: "app-Bucket"},
		{Type: "aws:lambda/permission:Permission", Name: "app-BadPermission"},
		{Type: "aws:s3/bucket:Bucket", Name: "app-Missing"},
		{Type: "example:index:Component", Name: "app", Component: true},
	}}
}

func TestGolden_ResolveCFN(t *testing.T) {
	for _, provider := range []string{"classic", "native"} {
		t.Run(provider, func(t *testing.T) {
			importFile := goldenCFNImportFile()
			res := FillFromDigest(goldenStackDigest(), importFile, nil, provider)
			assert.GreaterOrEqual(t, res.Filled, 4)

			got, err := json.MarshalIndent(map[string]interface{}{"importFile": importFile, "result": res}, "", "  ")
			require.NoError(t, err)
			got = append(got, '\n')

			path := filepath.Join("testdata", "strategy_golden", "resolve_cfn_"+provider+".golden")
			if updateGolden() {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, got, 0o644))
				return
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err, "missing golden %s; run with -update", path)
			assert.Equal(t, string(want), string(got))
		})
	}
}
