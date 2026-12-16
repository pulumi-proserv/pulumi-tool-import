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
	"github.com/stretchr/testify/require"
)

const rg = "/subscriptions/s1/resourceGroups/rg"

func TestParseInventoryFormats(t *testing.T) {
	cases := map[string]string{
		"lines":          "# az resource list\n" + rg + "/providers/Microsoft.Web/sites/api\n\n",
		"array":          `["` + rg + `/providers/Microsoft.Web/sites/api"]`,
		"az list":        `[{"id":"` + rg + `/providers/Microsoft.Web/sites/api","name":"api"}]`,
		"resource graph": `{"count":1,"data":[{"id":"` + rg + `/providers/Microsoft.Web/sites/api"}]}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			ids, err := ParseInventory([]byte(in))
			require.NoError(t, err)
			assert.Equal(t, []string{rg + "/providers/Microsoft.Web/sites/api"}, ids)
		})
	}

	arn := "arn:aws:s3:::logs"
	for name, in := range map[string]string{
		"resource explorer": `{"Resources":[{"Arn":"` + arn + `"}]}`,
		"tagging api":       `{"ResourceTagMappingList":[{"ResourceARN":"` + arn + `"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			ids, err := ParseInventory([]byte(in))
			require.NoError(t, err)
			assert.Equal(t, []string{arn}, ids)
		})
	}

	_, err := ParseInventory([]byte(`{"value":[]}`))
	assert.ErrorContains(t, err, "none of the fields")
	_, err = ParseInventory([]byte(`[{"name":"api"}]`))
	assert.ErrorContains(t, err, "entry 0")
}

func TestCheckCoverageAzure(t *testing.T) {
	site := rg + "/providers/Microsoft.Web/sites/api"
	vnet := rg + "/providers/Microsoft.Network/virtualNetworks/vnet"
	nic := rg + "/providers/Microsoft.Network/networkInterfaces/pe-nic"
	ai := rg + "/providers/Microsoft.Insights/components/api-ai"
	rule := rg + "/providers/Microsoft.Sql/servers/sql/firewallRules/AllowAllWindowsAzureIps"

	program := []CoverageResource{
		{Label: "rg", IDs: []string{rg}},
		// Case differs from the inventory: ARM IDs are case-insensitive.
		{Label: "site", IDs: []string{"/subscriptions/s1/resourcegroups/RG/providers/Microsoft.Web/sites/API"}},
		{Label: "vnet", IDs: []string{vnet}},
		{Label: "subnet", IDs: []string{vnet + "/subnets/app"}},
		{Label: "typo", IDs: []string{rg + "/providers/Microsoft.Sql/servers/sqll"}},
		{Label: "unknown"},
	}
	inventory := []string{site, vnet, nic, ai, rule}
	rep := CheckCoverage(program, inventory, []string{
		rg + "/providers/Microsoft.Sql/servers/*/firewallRules/*",
	})

	assert.Equal(t, []string{ai, nic}, rep.Undeclared)
	assert.Equal(t, []string{rule}, rep.Excluded)
	assert.Equal(t, []CoverageMatch{{Label: "site", ID: site}, {Label: "vnet", ID: vnet}}, rep.Matched)
	assert.Equal(t, []string{"rg", "subnet"}, labels(rep.NotListed))
	assert.Equal(t, []string{"typo"}, labels(rep.NoLiveMatch))
	assert.Equal(t, []string{"unknown"}, labels(rep.NoID))
	assert.True(t, rep.HasGaps())
}

func TestCheckCoverageExclusionSubtree(t *testing.T) {
	ai := rg + "/providers/Microsoft.Insights/components/api-ai"
	rep := CheckCoverage(nil, []string{ai}, []string{rg + "/providers/Microsoft.Insights/**"})
	assert.Equal(t, []string{ai}, rep.Excluded)
	assert.False(t, rep.HasGaps())
}

func TestCheckCoverageAWSByARN(t *testing.T) {
	export := `{"deployment":{"resources":[
		{"urn":"urn:pulumi:dev::p::pulumi:providers:aws::default","type":"pulumi:providers:aws","custom":true,"id":"x"},
		{"urn":"urn:pulumi:dev::p::my:Comp::c","type":"my:Comp","custom":false},
		{"urn":"urn:pulumi:dev::p::aws:s3/bucketV2:BucketV2::logs","type":"aws:s3/bucketV2:BucketV2","custom":true,
		 "id":"logs","outputs":{"arn":"arn:aws:s3:::logs"}},
		{"urn":"urn:pulumi:dev::p::aws:ec2/vpc:Vpc::main","type":"aws:ec2/vpc:Vpc","custom":true,
		 "id":"vpc-1","outputs":{"arn":"arn:aws:ec2:us-east-1:111:vpc/vpc-1"}}
	]}}`
	program, err := CoverageFromStackExport([]byte(export))
	require.NoError(t, err)
	require.Len(t, program, 2)

	rep := CheckCoverage(program, []string{
		"arn:aws:s3:::logs",
		"arn:aws:ec2:us-east-1:111:vpc/vpc-1",
		"arn:aws:ec2:us-east-1:111:security-group/sg-9",
	}, nil)
	assert.Len(t, rep.Matched, 2)
	assert.Equal(t, []string{"arn:aws:ec2:us-east-1:111:security-group/sg-9"}, rep.Undeclared)
}

func TestCoverageFromImportFile(t *testing.T) {
	f := &ImportFile{Resources: []ImportEntry{
		{Type: "my:index:App", Name: "app", Component: true},
		{Type: "pulumi:providers:azure", Name: "default"},
		{Type: "azure:appservice/linuxWebApp:LinuxWebApp", Name: "api", ID: rg + "/providers/Microsoft.Web/sites/api"},
		{Type: "azure:network/subnet:Subnet", Name: "app"},
	}}
	got := CoverageFromImportFile(f)
	assert.Equal(t, []CoverageResource{
		{Label: "azure:appservice/linuxWebApp:LinuxWebApp api", IDs: []string{rg + "/providers/Microsoft.Web/sites/api"}},
		{Label: "azure:network/subnet:Subnet app"},
	}, got)
}

func labels(rs []CoverageResource) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Label)
	}
	return out
}
