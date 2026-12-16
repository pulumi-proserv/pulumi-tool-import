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

package pkg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	ssmType      = "aws:ssm/parameter:Parameter"
	routeType    = "aws:ec2/route:Route"
	vpnRouteType = "aws:ec2/vpnConnectionRoute:VpnConnectionRoute"
)

func tfResource(address, pulumiType, id string) ModuleResource {
	return ModuleResource{Mode: "managed", TerraformAddress: address, ImportID: id,
		TranslatedURN: "urn:pulumi:dev::proj::" + pulumiType + "::x"}
}

func placeholder(pulumiType, name, parent, logicalName string) ImportEntry {
	return ImportEntry{Type: pulumiType, Name: name, Parent: parent, LogicalName: logicalName, ID: "<PLACEHOLDER>"}
}

func idsByName(f *ImportFile) map[string]string {
	ids := map[string]string{}
	for _, e := range f.Resources {
		if !e.Component {
			ids[e.Name] = e.ID
		}
	}
	return ids
}

// "bogus" is in the program but not in Terraform. It used to take password's
// ID whenever it came before password in the skeleton.
func TestFillImportFile_NeverGuesses(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{
		tfResource("aws_ssm_parameter.endpoint", ssmType, "/endpoint"),
		tfResource("aws_ssm_parameter.password", ssmType, "/password"),
	}}
	mappings := map[string]string{"aws_ssm_parameter.endpoint": "endpoint", "aws_ssm_parameter.password": "password"}
	for _, order := range [][]string{
		{"endpoint", "bogus", "password"}, {"password", "bogus", "endpoint"}, {"bogus", "password", "endpoint"},
	} {
		file := &ImportFile{}
		for _, name := range order {
			file.Resources = append(file.Resources, placeholder(ssmType, name, "", ""))
		}
		result := fillImportFile(t, digest, file, mappings)
		assert.Equal(t, map[string]string{"endpoint": "/endpoint", "password": "/password", "bogus": "<PLACEHOLDER>"}, idsByName(file))
		assert.Equal(t, []string{ssmType + " bogus"}, result.UnmatchedEntries)
	}

	// One entry and one candidate of its type is still not a pairing.
	file := &ImportFile{Resources: []ImportEntry{placeholder(ssmType, "endpoint", "", "")}}
	result := fillImportFile(t, &ModuleMap{RootResources: digest.RootResources[:1]}, file, nil)
	assert.Equal(t, 0, result.Filled)
	assert.Equal(t, 1, result.Unmatched)
}

func twoCerts() (*ModuleMap, *ImportFile) {
	const cert = "aws:iot/certificate:Certificate"
	digest := &ModuleMap{RootResources: []ModuleResource{
		tfResource(`module.certs["a"].aws_iot_certificate.cert`, cert, "id-a"),
		tfResource(`module.certs["b"].aws_iot_certificate.cert`, cert, "id-b"),
	}}
	file := &ImportFile{Resources: []ImportEntry{
		{Type: "app:index:Certs", Name: "certs-a", Component: true},
		{Type: "app:index:Certs", Name: "certs-b", Component: true},
		placeholder(cert, "cert", "certs-a", ""),
		placeholder(cert, "certCertificate", "certs-b", "cert"),
	}}
	return digest, file
}

func TestFillImportFile_ComponentChildNames(t *testing.T) {
	t.Parallel()
	digest, file := twoCerts()
	fillImportFile(t, digest, file, map[string]string{
		`module.certs["a"].aws_iot_certificate.cert`: "certs-a/cert",
		`module.certs["b"].aws_iot_certificate.cert`: "certs-b/cert",
	})
	assert.Equal(t, map[string]string{"cert": "id-a", "certCertificate": "id-b"}, idsByName(file))
}

func TestFillImportFile_AmbiguousNameIsAnError(t *testing.T) {
	t.Parallel()
	digest, file := twoCerts()
	_, err := FillImportFile(digest, file, map[string]string{`module.certs["a"].aws_iot_certificate.cert`: "cert"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "certs-a/cert")
	assert.Contains(t, err.Error(), "certs-b/cert")
	assert.Equal(t, "<PLACEHOLDER>", file.Resources[2].ID)
}

func TestFillImportFile_TwoAddressesForOneResourceIsAnError(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{
		tfResource("aws_ssm_parameter.a", ssmType, "/a"), tfResource("aws_ssm_parameter.b", ssmType, "/b"),
	}}
	file := &ImportFile{Resources: []ImportEntry{placeholder(ssmType, "p", "", "")}}
	_, err := FillImportFile(digest, file, map[string]string{"aws_ssm_parameter.a": "p", "aws_ssm_parameter.b": "p"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "aws_ssm_parameter.a, aws_ssm_parameter.b")
}

// Two types may share a logical name; the skeleton then renames one of them.
func TestFillImportFile_SharedNameSeparatedByType(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{
		tfResource("aws_route.route", routeType, "r"), tfResource("aws_vpn_connection_route.route", vpnRouteType, "v"),
	}}
	file := func(entries ...ImportEntry) *ImportFile { return &ImportFile{Resources: entries} }
	route := placeholder(routeType, "route", "", "")
	vpn := placeholder(vpnRouteType, "routeVpnConnectionRoute", "", "route")
	mappings := map[string]string{"aws_route.route": "route", "aws_vpn_connection_route.route": "route"}

	both := file(route, vpn)
	fillImportFile(t, digest, both, mappings)
	assert.Equal(t, map[string]string{"route": "r", "routeVpnConnectionRoute": "v"}, idsByName(both))

	// The skeleton's own name works too.
	renamed := file(route, vpn)
	fillImportFile(t, digest, renamed, map[string]string{"aws_vpn_connection_route.route": "routeVpnConnectionRoute"})
	assert.Equal(t, map[string]string{"route": "<PLACEHOLDER>", "routeVpnConnectionRoute": "v"}, idsByName(renamed))

	// On a rerun the route is already imported. Its mapping must not fall
	// through to the VPN route that shares the name.
	rerun := file(placeholder(vpnRouteType, "route", "", ""))
	result := fillImportFile(t, digest, rerun, mappings)
	assert.Equal(t, map[string]string{"route": "v"}, idsByName(rerun))
	assert.Len(t, result.Warnings, 1)
}

func TestFillImportFile_SlashInName(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{tfResource("aws_ssm_parameter.p", ssmType, "/p")}}
	for value, want := range map[string]string{
		"/my/creds": "/p", "store//my/creds": "/p", "creds": "<PLACEHOLDER>", "my/creds": "<PLACEHOLDER>",
	} {
		file := &ImportFile{Resources: []ImportEntry{
			{Type: "app:index:Store", Name: "store", Component: true}, placeholder(ssmType, "/my/creds", "store", ""),
		}}
		fillImportFile(t, digest, file, map[string]string{"aws_ssm_parameter.p": value})
		assert.Equal(t, want, file.Resources[1].ID, value)
	}
}

// When the component is already in the stack the skeleton holds only its
// children, and the name table its URN.
func TestFillImportFile_ParentAlreadyInStack(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{tfResource("module.a.aws_ssm_parameter.p", ssmType, "/p")}}
	for _, value := range []string{"p", "inner/p", "outer/inner/p"} {
		file := &ImportFile{
			NameTable: map[string]string{"innerComp": "urn:pulumi:dev::proj::app:index:Outer$app:index:Comp::inner"},
			Resources: []ImportEntry{placeholder(ssmType, "p", "innerComp", "")},
		}
		fillImportFile(t, digest, file, map[string]string{"module.a.aws_ssm_parameter.p": value})
		assert.Equal(t, "/p", file.Resources[0].ID, value)
	}
}

// Without logicalName, "pulumi import" would name the resource after the
// skeleton's renamed entry.
func TestImportFileKeepsLogicalName(t *testing.T) {
	t.Parallel()
	var file ImportFile
	require.NoError(t, json.Unmarshal([]byte(`{"resources":[{"type":"t","name":"routeVpn","logicalName":"route"}]}`), &file))
	out, err := json.Marshal(file)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"logicalName":"route"`)
}

const bucketPolicyFields = `{"fields": {"aws:s3/bucket:Bucket": {"forceDestroy": {"tfName": "force_destroy"}}}}`

func bucketState(urn, parent string) map[string]interface{} {
	return map[string]interface{}{"urn": urn, "type": "aws:s3/bucket:Bucket", "custom": true, "parent": parent,
		"inputs": map[string]interface{}{}, "outputs": map[string]interface{}{}}
}

func patchedForceDestroy(t *testing.T, mappings map[string]string) (map[string]interface{}, *PatchStateResult, error) {
	t.Helper()
	const stack, comp = "urn:pulumi:dev::proj::pulumi:pulumi:Stack::proj-dev", "urn:pulumi:dev::proj::app:index:Store::"
	const child = "urn:pulumi:dev::proj::app:index:Store$aws:s3/bucket:Bucket::"
	// The two "logs" children cannot share a URN, so one sits a level deeper.
	inner := "urn:pulumi:dev::proj::app:index:Outer$app:index:Store::b"
	resources := []interface{}{
		map[string]interface{}{"urn": stack, "type": "pulumi:pulumi:Stack"},
		map[string]interface{}{"urn": comp + "a", "type": "app:index:Store", "parent": stack},
		map[string]interface{}{"urn": inner, "type": "app:index:Store", "parent": stack},
		bucketState(child+"logs", comp+"a"),
		bucketState("urn:pulumi:dev::proj::app:index:Outer$app:index:Store$aws:s3/bucket:Bucket::logs", inner),
	}
	state, err := json.Marshal(map[string]interface{}{"version": 3, "deployment": map[string]interface{}{"resources": resources}})
	require.NoError(t, err)
	a := tfResource("module.a.aws_s3_bucket.logs", "aws:s3/bucket:Bucket", "a")
	a.Attributes = map[string]interface{}{"force_destroy": true}
	b := tfResource("module.b.aws_s3_bucket.logs", "aws:s3/bucket:Bucket", "b")
	b.Attributes = map[string]interface{}{"force_destroy": false}

	out, result, err := PatchState(state, &ModuleMap{RootResources: []ModuleResource{a, b}},
		fieldsFileFromJSON(t, bucketPolicyFields), mappings, nil, "")
	if err != nil {
		return nil, nil, err
	}
	var parsed struct {
		Deployment struct {
			Resources []struct {
				Parent string                 `json:"parent"`
				Type   string                 `json:"type"`
				Inputs map[string]interface{} `json:"inputs"`
			} `json:"resources"`
		} `json:"deployment"`
	}
	require.NoError(t, json.Unmarshal(out, &parsed))
	got := map[string]interface{}{}
	for _, r := range parsed.Deployment.Resources {
		if r.Type == "aws:s3/bucket:Bucket" {
			got[urnName(r.Parent)] = r.Inputs["forceDestroy"]
		}
	}
	return got, result, nil
}

func TestPatchState_SameNameUnderTwoComponents(t *testing.T) {
	t.Parallel()
	got, result, err := patchedForceDestroy(t, map[string]string{
		"module.a.aws_s3_bucket.logs": "a/logs", "module.b.aws_s3_bucket.logs": "b/logs",
	})
	require.NoError(t, err)
	assert.Equal(t, 2, result.DigestMapped)
	assert.Equal(t, true, got["a"])
	assert.NotEqual(t, true, got["b"])

	_, _, err = patchedForceDestroy(t, map[string]string{"module.a.aws_s3_bucket.logs": "logs"})
	require.ErrorContains(t, err, "a/logs")
}

func TestPatchState_NeverGuesses(t *testing.T) {
	t.Parallel()
	got, result, err := patchedForceDestroy(t, nil)
	require.NoError(t, err)
	assert.Equal(t, 0, result.DigestMapped)
	assert.Equal(t, map[string]interface{}{"a": nil, "b": nil}, got)
}

func TestLoadResourceMappings(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mappings.yaml")
	require.NoError(t, os.WriteFile(path, []byte("modules:\n  module.a: a\nresources:\n  aws_vpc.main: main\n"), 0o600))
	mappings, warnings, err := LoadResourceMappings(path)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"aws_vpc.main": "main"}, mappings)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "module mappings are ignored")
}
