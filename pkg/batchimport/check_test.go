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
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/auto/optimport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingPreviewer fails any preview that includes a resource in fail.
type failingPreviewer struct {
	fail  map[string]string
	calls int
}

func (f *failingPreviewer) PreviewBatch(_ context.Context, rs []*optimport.ImportResource, _ map[string]string) error {
	f.calls++
	for _, r := range rs {
		if msg, ok := f.fail[r.Name]; ok {
			return errors.New(msg)
		}
	}
	return nil
}

func TestCheckIsolatesFailedReadsAndNamesPermission(t *testing.T) {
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
		"vpc": "error: reading EC2 VPC: operation error EC2: DescribeVpcs, api error UnauthorizedOperation: " +
			"You are not authorized to perform: ec2:DescribeVpcs on resource vpc-1",
	}}

	failures := Check(context.Background(), p, file, 10, nil)

	require.Len(t, failures, 2)
	assert.Equal(t, "web", failures[0].Key.Name)
	assert.Equal(t, "Microsoft.Web/sites/config/list/action", failures[0].Permission)
	assert.Equal(t, "vpc", failures[1].Key.Name)
	assert.Equal(t, "ec2:DescribeVpcs", failures[1].Permission)
	assert.Equal(t, 4, p.calls, "one batch, then each of its three resources alone")
}

func TestCheckReportsReadErrorsWithoutAPermission(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []*optimport.ImportResource{
		{Type: "azure:core/resourceGroup:ResourceGroup", Name: "rg", ID: "/subscriptions/s/resourceGroups/missing"},
	}}
	p := &failingPreviewer{fail: map[string]string{
		"rg": "\nerror: azure:core/resourceGroup:ResourceGroup rg: Preview failed: resource \"/subscriptions/s/resourceGroups/missing\" does not exist",
	}}

	failures := Check(context.Background(), p, file, 10, nil)

	require.Len(t, failures, 1)
	assert.Empty(t, failures[0].Permission)
	assert.Contains(t, failures[0].Err, "does not exist")
}

func TestCheckPassesWhenEveryReadSucceeds(t *testing.T) {
	t.Parallel()
	file := &ImportFile{Resources: []*optimport.ImportResource{{Type: "t", Name: "a", ID: "1"}, {Type: "t", Name: "b", ID: "2"}}}
	p := &failingPreviewer{}
	assert.Empty(t, Check(context.Background(), p, file, 1, nil))
	assert.Equal(t, 2, p.calls)
}
