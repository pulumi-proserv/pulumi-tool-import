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

//go:build e2e && azurewritetest

// The azure-native write test creates real Azure resources. It needs both
// build tags and PTI_AZURE_WRITE_TEST=1, and is never part of a default or
// e2e run. Design: docs/azure-native-write-test.md.
//
//	PTI_AZURE_WRITE_TEST=1 ARM_SUBSCRIPTION_ID=... \
//	  go test -tags 'e2e azurewritetest' ./test/e2e -run TestAzureNativeWrite -timeout 60m
package e2e

import (
	"os"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// writeCase is one resource type under test. The fixture program creates
// the resource the way the portal does; each unchanged candidate becomes
// omit_keeps evidence for the value it held (see ClassifyOmissions).
type writeCase struct {
	Type       string
	Fixture    string   // test/e2e/testdata/azure-native-write/<dir>
	Candidates []string // dotted SDK input paths to omit
}

var writeCases = []writeCase{
	{Type: "azure-native:network:VirtualNetwork", Fixture: "vnet",
		Candidates: []string{"enableDdosProtection", "enableVmProtection", "encryption", "dhcpOptions"}},
	{Type: "azure-native:network:Subnet", Fixture: "vnet",
		Candidates: []string{"defaultOutboundAccess", "privateEndpointNetworkPolicies", "serviceEndpoints"}},
	{Type: "azure-native:network:PrivateEndpoint", Fixture: "private-endpoint",
		Candidates: []string{"customNetworkInterfaceName", "customDnsConfigs", "ipConfigurations"}},
	{Type: "azure-native:web:AppServicePlan", Fixture: "web",
		Candidates: []string{"perSiteScaling", "elasticScaleEnabled", "zoneRedundant"}},
	{Type: "azure-native:web:WebApp", Fixture: "web",
		Candidates: []string{"siteConfig.http20Enabled", "siteConfig.netFrameworkVersion", "clientAffinityEnabled", "tags"}},
	{Type: "azure-native:web:WebAppSlot", Fixture: "web",
		Candidates: []string{"siteConfig.http20Enabled", "siteConfig.netFrameworkVersion", "clientAffinityEnabled"}},
}

func TestAzureNativeWrite(t *testing.T) {
	if os.Getenv("PTI_AZURE_WRITE_TEST") != "1" {
		t.Skip("set PTI_AZURE_WRITE_TEST=1 to create Azure resources")
	}
	if os.Getenv("ARM_SUBSCRIPTION_ID") == "" {
		t.Skip("ARM_SUBSCRIPTION_ID is not set")
	}
	for _, tc := range writeCases {
		t.Run(tc.Type, func(t *testing.T) {
			run := writeRun{t: t, tc: tc}
			run.createFixture()    // stack A: pulumi up the fixture; destroy and orphan-check in Cleanup
			run.importIntoStackB() // stack B: pulumi import, patch-state import-file
			before := run.outputs()
			run.upWithCandidatesOmitted() // program and state inputs omit tc.Candidates
			run.refresh()
			after := run.outputs()
			got := azurenative.ClassifyOmissions(run.metadata(), tc.Type, tc.Candidates, before, after, run.name())
			run.record(got) // merged into data/azure-native-import-diff-fields.json by hand
		})
	}
}

// writeRun holds one case's stacks. Every step is unimplemented; the
// skeleton fixes the sequence and the seam to ClassifyOmissions.
type writeRun struct {
	t  *testing.T
	tc writeCase
}

func (r writeRun) todo(step string) {
	r.t.Helper()
	r.t.Skip("azure-native write test step not implemented: " + step)
}

func (r writeRun) createFixture()           { r.todo("create fixture") }
func (r writeRun) importIntoStackB()        { r.todo("import into stack B") }
func (r writeRun) upWithCandidatesOmitted() { r.todo("up with candidates omitted") }
func (r writeRun) refresh()                 { r.todo("refresh") }
func (r writeRun) outputs() map[string]interface{} {
	r.todo("read outputs")
	return nil
}

func (r writeRun) metadata() *azurenative.Metadata {
	r.todo("load metadata")
	return nil
}
func (r writeRun) name() string                      { return r.t.Name() }
func (r writeRun) record(azurenative.OmissionResult) { r.todo("record result") }
