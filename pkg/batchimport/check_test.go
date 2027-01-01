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

package batchimport

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/auto/optimport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingPreviewer fails any preview that includes a resource in fail,
// reporting each failure as pulumi import --json does: an error diagnostic
// with the resource's URN, then a summary with none. general, when set,
// fails every preview with one diagnostic that names no resource.
type failingPreviewer struct {
	fail    map[string]string
	general string
	calls   int
}

func (f *failingPreviewer) PreviewBatch(
	_ context.Context, rs []*optimport.ImportResource, _ map[string]string,
) ([]Diagnostic, error) {
	f.calls++
	if f.general != "" {
		return []Diagnostic{{Severity: "error", Message: f.general}}, errors.New("exit status 255")
	}
	var diags []Diagnostic
	for _, r := range rs {
		if msg, ok := f.fail[r.Name]; ok {
			urn := "urn:pulumi:dev::proj::" + r.Type + "::" + r.Name
			diags = append(diags, Diagnostic{URN: urn, Severity: "error", Message: msg})
		}
	}
	if len(diags) == 0 {
		return nil, nil
	}
	diags = append(diags, Diagnostic{Severity: "error", Message: "error: preview failed: step application failed"})
	return diags, errors.New("exit status 255")
}

func TestCheckTiesFailedReadsToResourcesAndNamesPermission(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []*optimport.ImportResource{
		{Type: "my:index:Component", Name: "app", Component: true},
		{Type: "azure:appservice/linuxWebApp:LinuxWebApp", Name: "web", ID: "/w"},
		{Type: "azure:network/virtualNetwork:VirtualNetwork", Name: "vnet", ID: "/v"},
		{Type: "aws:ec2/vpc:Vpc", Name: "vpc", ID: "vpc-1"},
	}}
	p := &failingPreviewer{fail: map[string]string{
		"web": "error: reading Linux Web App: unexpected status 403 (403 Forbidden) with error: AuthorizationFailed: " +
			"The client 'x' does not have authorization to perform action 'Microsoft.Web/sites/config/list/action' over scope '/w'",
		"vpc": "error:   sdk-v2/provider2.go:574: sdk.helper_schema: reading EC2 VPC: operation error EC2: DescribeVpcs, " +
			"api error UnauthorizedOperation: You are not authorized to perform: ec2:DescribeVpcs on resource vpc-1",
	}}

	failures := Check(context.Background(), p, file, 10, nil)

	require.Len(t, failures, 2)
	assert.Equal(t, "web", failures[0].Key.Name)
	assert.Equal(t, "Microsoft.Web/sites/config/list/action", failures[0].Permission)
	assert.Equal(t, "vpc", failures[1].Key.Name)
	assert.Equal(t, "ec2:DescribeVpcs", failures[1].Permission)
	assert.True(t, strings.HasPrefix(failures[1].Err, "reading EC2 VPC:"), failures[1].Err)
	assert.Equal(t, 1, p.calls, "one preview per batch")
}

func TestCheckReportsReadErrorsWithoutAPermission(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []*optimport.ImportResource{
		{Type: "azure:core/resourceGroup:ResourceGroup", Name: "rg", ID: "/subscriptions/s/resourceGroups/missing"},
	}}
	p := &failingPreviewer{fail: map[string]string{
		"rg": "error: Preview failed: resource '/subscriptions/s/resourceGroups/missing' does not exist\n",
	}}

	failures := Check(context.Background(), p, file, 10, nil)

	require.Len(t, failures, 1)
	assert.Empty(t, failures[0].Permission)
	assert.Equal(t, "Preview failed: resource '/subscriptions/s/resourceGroups/missing' does not exist", failures[0].Err)
}

func TestCheckReportsAnErrorNamingNoResourceOncePerBatch(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []*optimport.ImportResource{
		{Type: "t", Name: "a", ID: "1"}, {Type: "t", Name: "b", ID: "2"},
	}}
	p := &failingPreviewer{general: "error: Preview failed: 1 error occurred:\n\t* retrieving caller identity from STS: InvalidClientTokenId"}

	failures := Check(context.Background(), p, file, 10, nil)

	require.Len(t, failures, 1)
	assert.Equal(t, ResourceKey{}, failures[0].Key)
	assert.Equal(t, "Preview failed: 1 error occurred: retrieving caller identity from STS: InvalidClientTokenId", failures[0].Err)
}

func TestCheckPassesWhenEveryReadSucceeds(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []*optimport.ImportResource{{Type: "t", Name: "a", ID: "1"}, {Type: "t", Name: "b", ID: "2"}}}
	p := &failingPreviewer{}
	assert.Empty(t, Check(context.Background(), p, file, 1, nil))
	assert.Equal(t, 2, p.calls)
}

func TestKeyFromURNUsesTheResourcesOwnTypeUnderAParent(t *testing.T) {
	t.Parallel()
	k, ok := keyFromURN("urn:pulumi:dev::proj::my:index:Component$aws:ec2/vpc:Vpc::v1")
	require.True(t, ok)
	assert.Equal(t, ResourceKey{Type: "aws:ec2/vpc:Vpc", Name: "v1"}, k)
	_, ok = keyFromURN("")
	assert.False(t, ok)
}

// The shape pulumi import --preview-only --json prints when a read fails
// (pulumi v3.277.0, trimmed).
func TestDecodeDiagnosticsReadsImportJSON(t *testing.T) {
	t.Parallel()
	out := []byte(`{"config":{},"steps":[{"op":"import","urn":"urn:pulumi:dev::jt::aws:s3/bucketV2:BucketV2::b1"}],` +
		`"diagnostics":[{"urn":"urn:pulumi:dev::jt::aws:s3/bucketV2:BucketV2::b1","severity":"error",` +
		`"message":"error: Preview failed: resource 'x' does not exist\n"},` +
		`{"urn":null,"severity":"error","message":"error: preview failed: step application failed"}],"duration":1}`)

	diags, err := decodeDiagnostics(out)

	require.NoError(t, err)
	require.Len(t, diags, 2)
	assert.Equal(t, "urn:pulumi:dev::jt::aws:s3/bucketV2:BucketV2::b1", diags[0].URN)
	assert.Empty(t, diags[1].URN)
	_, err = decodeDiagnostics([]byte("error: no stack selected"))
	assert.Error(t, err)
}
