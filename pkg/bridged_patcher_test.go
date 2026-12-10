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
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openBridgedPatcher(t *testing.T, opts *bridgedPatchOptions) providers.StatePatcher {
	t.Helper()
	p, err := newBridgedStrategy("aws", bridgedOptions{patch: opts}).Open(context.Background(), providers.OpenRequest{})
	require.NoError(t, err)
	require.NotNil(t, p.Patcher())
	return p.Patcher()
}

func bucketFields(t *testing.T) *FieldsFile {
	return fieldsFileFromJSON(t, `{"fields": {"aws:s3/bucket:Bucket": {"forceDestroy": {"default": false}}}}`)
}

func TestBridgedCompare_NoMutation(t *testing.T) {
	t.Parallel()
	patcher := openBridgedPatcher(t, newBridgedPatchOptions(bucketFields(t), nil, "", ArchiveOptions{}, nil))
	inputs := map[string]interface{}{"bucket": "b"}
	outputs := map[string]interface{}{"bucket": "b"}
	req := providers.CompareRequest{
		Match:   providers.Match{URN: "urn:pulumi:dev::proj::aws:s3/bucket:Bucket::b", Name: "b", Type: "aws:s3/bucket:Bucket"},
		Inputs:  inputs,
		Outputs: outputs,
	}

	c, err := patcher.Compare(context.Background(), req)
	require.NoError(t, err)

	assert.Equal(t, map[string]interface{}{"bucket": "b"}, inputs)
	assert.Equal(t, map[string]interface{}{"bucket": "b"}, outputs)
	assert.True(t, c.Changed)
	require.Len(t, c.Adds, 1)
	assert.Equal(t, providers.FieldChange{Path: "forceDestroy", Value: false, Reason: "not_read", Evidence: "fields-file"}, c.Adds[0])

	resource := map[string]interface{}{"inputs": inputs, "outputs": outputs}
	require.NoError(t, patcher.WriteState(resource, c))
	assert.Equal(t, false, resource["inputs"].(map[string]interface{})["forceDestroy"])
}

func TestBridgedWriteState_RecoverRevert(t *testing.T) {
	t.Parallel()
	ff := fieldsFileFromJSON(t, `{"fields": {"aws:s3/bucketObject:BucketObject": {"acl": {"default": "private"}}}}`)
	patcher := openBridgedPatcher(t, newBridgedPatchOptions(ff, nil, "", ArchiveOptions{}, nil))
	inputs := map[string]interface{}{"bucket": "my-bucket", "key": "test.txt"}
	outputs := map[string]interface{}{
		"bucket": "my-bucket", "key": "test.txt", "acl": nil,
		"__pulumi_raw_state_delta": map[string]interface{}{"obj": map[string]interface{}{"ps": map[string]interface{}{
			"acl": map[string]interface{}{"plu": map[string]interface{}{"i": map[string]interface{}{"obj": map[string]interface{}{"ps": map[string]interface{}{}}}}},
		}}},
	}
	dig := &ModuleResource{Mode: "managed", TerraformAddress: "aws_s3_object.my_obj",
		Attributes: map[string]interface{}{"bucket": "my-bucket", "key": "test.txt", "acl": "private"}}
	req := providers.CompareRequest{
		Match: providers.Match{URN: "urn:pulumi:dev::proj::aws:s3/bucketObject:BucketObject::my-obj", Name: "my-obj",
			Type: "aws:s3/bucketObject:BucketObject", Source: TFSource{Resource: dig}},
		Inputs: inputs, Outputs: outputs,
	}

	c, err := patcher.Compare(context.Background(), req)
	require.NoError(t, err)
	assert.True(t, c.Tally.DeltaFailed)
	assert.False(t, c.Changed)

	resource := map[string]interface{}{}
	require.NoError(t, patcher.WriteState(resource, c))
	assert.Nil(t, resource["outputs"].(map[string]interface{})["acl"])
	assert.NotContains(t, resource["inputs"].(map[string]interface{}), "acl")
}

func TestBridgedCompare_NoFieldData(t *testing.T) {
	t.Parallel()
	patcher := openBridgedPatcher(t, newBridgedPatchOptions(bucketFields(t), nil, "", ArchiveOptions{}, nil))
	c, err := patcher.Compare(context.Background(), providers.CompareRequest{
		Match:  providers.Match{Name: "q", Type: "aws:sqs/queue:Queue"},
		Inputs: map[string]interface{}{}, Outputs: map[string]interface{}{},
	})
	require.NoError(t, err)
	assert.True(t, c.NoFieldData)
	assert.False(t, c.Changed)
}

func TestBridgedCompare_CFNUsesPulumiNames(t *testing.T) {
	t.Parallel()
	patcher := openBridgedPatcher(t, newBridgedPatchOptions(bucketFields(t), nil, "", ArchiveOptions{}, nil))
	dig := &ModuleResource{Mode: "managed", Attributes: map[string]interface{}{"forceDestroy": true}}
	c, err := patcher.Compare(context.Background(), providers.CompareRequest{
		Match:  providers.Match{Name: "b", Type: "aws:s3/bucket:Bucket", Source: CFNSource{Resource: dig}},
		Inputs: map[string]interface{}{}, Outputs: map[string]interface{}{},
	})
	require.NoError(t, err)
	require.Len(t, c.Adds, 1)
	assert.Equal(t, true, c.Adds[0].Value)
	assert.Equal(t, 1, c.Tally.FromSource)
}

// The Lambda code download is AWS-only: a FileArchive field on another
// package must fail on the missing archive, not call the Lambda API.
func TestBridgedCompare_LambdaDownloadOnlyForAWS(t *testing.T) {
	dir := t.TempDir()
	archiveLambdaServer(t, nil, "", http.StatusForbidden)
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(server.Close)
	t.Setenv("AWS_ENDPOINT_URL_LAMBDA", server.URL)
	ff := fieldsFileFromJSON(t, `{"fields": {"azure:appservice/functionApp:FunctionApp": {"code": {"asset": "FileArchive"}}}}`)
	patcher := openBridgedPatcher(t, newBridgedPatchOptions(ff, nil, dir, ArchiveOptions{}, nil))
	req := providers.CompareRequest{
		Match: providers.Match{URN: "urn:pulumi:dev::proj::azure:appservice/functionApp:FunctionApp::f", Name: "f",
			Type: "azure:appservice/functionApp:FunctionApp",
			Source: TFSource{Resource: &ModuleResource{TerraformAddress: "azurerm_function_app.f",
				Attributes: map[string]interface{}{"filename": "missing.zip", "function_name": "fn"}}}},
	}

	_, err := patcher.Compare(context.Background(), req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot reconstruct")
	assert.False(t, called, "must not call the Lambda API")
}

func TestBridgedCompare_AzureFieldsFromDigest(t *testing.T) {
	t.Parallel()
	ff, err := LoadFieldData(FieldDataPath(filepath.Join("..", "data"), "azure"))
	require.NoError(t, err)
	patcher := openBridgedPatcher(t, newBridgedPatchOptions(ff, nil, "", ArchiveOptions{}, nil))
	req := providers.CompareRequest{
		Match: providers.Match{URN: "urn:pulumi:dev::proj::azure:mssql/database:Database::db", Name: "db",
			Type: "azure:mssql/database:Database",
			Source: TFSource{Resource: &ModuleResource{TerraformAddress: "azurerm_mssql_database.db",
				Attributes: map[string]interface{}{"name": "db", "sample_name": "AdventureWorksLT"}}}},
		Inputs:  map[string]interface{}{"name": "db"},
		Outputs: map[string]interface{}{"name": "db"},
	}

	c, err := patcher.Compare(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, c.Adds, 1)
	assert.Equal(t, "sampleName", c.Adds[0].Path)
	assert.Equal(t, "AdventureWorksLT", c.Adds[0].Value)
}
