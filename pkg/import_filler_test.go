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
	"testing"

	aws6 "github.com/pulumi-proserv/pulumi-tool-import/importids/aws/v6"
	aws7 "github.com/pulumi-proserv/pulumi-tool-import/importids/aws/v7"
	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/importid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFillImportFile_SingleMatch(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			"vpc": {
				TerraformPath: "module.vpc",
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:ec2/vpc:Vpc::vpc-main",
						TerraformAddress: "module.vpc.aws_vpc.main",
						ImportID:         "vpc-12345",
					},
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:ec2/subnet:Subnet::vpc-public_0",
						TerraformAddress: "module.vpc.aws_subnet.public[0]",
						ImportID:         "subnet-aaa",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:network:Vpc", Name: "vpc", Component: true},
			// Names follow ${parent}-${tfResourceName} convention
			{Type: "aws:ec2/vpc:Vpc", Name: "vpc-main", ID: "<PLACEHOLDER>", Parent: "vpc"},
			{Type: "aws:ec2/subnet:Subnet", Name: `vpc-public[0]`, ID: "<PLACEHOLDER>", Parent: "vpc"},
		},
	}

	mappings := map[string]string{
		"module.vpc": "vpc",
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 2, result.Filled)
	assert.Equal(t, 1, result.Skipped)
	assert.Equal(t, 0, result.Unmatched)
	assert.Empty(t, result.Warnings)

	assert.Equal(t, "vpc-12345", importFile.Resources[1].ID)
	assert.Equal(t, "subnet-aaa", importFile.Resources[2].ID)
}

func TestFillImportFile_NameMatchMultipleSameType(t *testing.T) {
	t.Parallel()

	// Two resources of the same type — matched by name, not disambiguation.
	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			"rds": {
				TerraformPath: "module.rds",
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:rds/cluster:Cluster::rds-primary",
						TerraformAddress: "module.rds.aws_rds_cluster.primary",
						ImportID:         "cluster-primary",
					},
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:rds/cluster:Cluster::rds-replica",
						TerraformAddress: "module.rds.aws_rds_cluster.replica",
						ImportID:         "cluster-replica",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:data:RdsCluster", Name: "rds", Component: true},
			{Type: "aws:rds/cluster:Cluster", Name: "rds-primary", ID: "<PLACEHOLDER>", Parent: "rds"},
			{Type: "aws:rds/cluster:Cluster", Name: "rds-replica", ID: "<PLACEHOLDER>", Parent: "rds"},
		},
	}

	mappings := map[string]string{
		"module.rds": "rds",
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 2, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Empty(t, result.Warnings)
	assert.Equal(t, "cluster-primary", importFile.Resources[1].ID)
	assert.Equal(t, "cluster-replica", importFile.Resources[2].ID)
}

func TestFillImportFile_TypeOnlyFallback(t *testing.T) {
	t.Parallel()

	// Names don't match convention but there's only one of each type → fallback works.
	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			"vpc": {
				TerraformPath: "module.vpc",
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:ec2/vpc:Vpc::vpc-main",
						TerraformAddress: "module.vpc.aws_vpc.main",
						ImportID:         "vpc-12345",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:network:Vpc", Name: "vpc", Component: true},
			// Name doesn't follow convention (legacy component)
			{Type: "aws:ec2/vpc:Vpc", Name: "vpc-my-custom-name", ID: "<PLACEHOLDER>", Parent: "vpc"},
		},
	}

	mappings := map[string]string{
		"module.vpc": "vpc",
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 1, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "vpc-12345", importFile.Resources[1].ID)
}

func TestFillImportFile_RootResources(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{},
		RootResources: []ModuleResource{
			{
				Mode:             "managed",
				TranslatedURN:    "urn:pulumi:dev::proj::aws:s3/bucket:Bucket::my_bucket",
				TerraformAddress: "aws_s3_bucket.my_bucket",
				ImportID:         "my-bucket-id",
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "aws:s3/bucket:Bucket", Name: "my_bucket", ID: "<PLACEHOLDER>"},
		},
	}

	result := FillImportFile(digest, importFile, nil, nil)

	assert.Equal(t, 1, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "my-bucket-id", importFile.Resources[0].ID)
}

func TestFillImportFile_MissingModule(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:data:Rds", Name: "rds", Component: true},
			{Type: "aws:rds/cluster:Cluster", Name: "rds-aurora_cluster", ID: "<PLACEHOLDER>", Parent: "rds"},
		},
	}

	mappings := map[string]string{
		"module.rds": "rds",
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 0, result.Filled)
	assert.Equal(t, 1, result.Unmatched)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "not found in digest")
}

func TestFillImportFile_DataSourcesSkipped(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			"vpc": {
				TerraformPath: "module.vpc",
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:ec2/vpc:Vpc::vpc-main",
						TerraformAddress: "module.vpc.aws_vpc.main",
						ImportID:         "vpc-123",
					},
					{
						Mode:             "data",
						TranslatedURN:    "",
						TerraformAddress: "module.vpc.data.aws_availability_zones.available",
						ImportID:         "",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:network:Vpc", Name: "vpc", Component: true},
			{Type: "aws:ec2/vpc:Vpc", Name: "vpc-main", ID: "<PLACEHOLDER>", Parent: "vpc"},
		},
	}

	mappings := map[string]string{
		"module.vpc": "vpc",
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 1, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "vpc-123", importFile.Resources[1].ID)
}

func TestFillImportFile_PrefilledIDsUntouched(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			"vpc": {
				TerraformPath: "module.vpc",
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:ec2/vpc:Vpc::vpc-main",
						TerraformAddress: "module.vpc.aws_vpc.main",
						ImportID:         "vpc-999",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:network:Vpc", Name: "vpc", Component: true},
			{Type: "aws:ec2/vpc:Vpc", Name: "vpc-main", ID: "vpc-already-set", Parent: "vpc"},
		},
	}

	mappings := map[string]string{
		"module.vpc": "vpc",
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 0, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "vpc-already-set", importFile.Resources[1].ID)
}

func TestFillImportFile_ForEachMapping(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			`console_ui["mysvc"]`: {
				TerraformPath: `module.console_ui["mysvc"]`,
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    `urn:pulumi:dev::proj::aws:s3/bucket:Bucket::console_ui["mysvc"]-ui`,
						TerraformAddress: `module.console_ui["mysvc"].aws_s3_bucket.ui`,
						ImportID:         "mysvc-ui-bucket",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "example:compute:ConsoleUi", Name: `console_ui["mysvc"]`, Component: true},
			// Name follows convention: ${parent}-${tfResourceName}
			{Type: "aws:s3/bucket:Bucket", Name: `console_ui["mysvc"]-ui`, ID: "<PLACEHOLDER>", Parent: `console_ui["mysvc"]`},
		},
	}

	mappings := map[string]string{
		`module.console_ui["mysvc"]`: `console_ui["mysvc"]`,
	}

	result := FillImportFile(digest, importFile, mappings, nil)

	assert.Equal(t, 1, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "mysvc-ui-bucket", importFile.Resources[1].ID)
}

func TestFillImportFile_ResourceMappings(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{},
		RootResources: []ModuleResource{
			{
				Mode:             "managed",
				TranslatedURN:    "urn:pulumi:dev::proj::aws:s3/bucketV2:BucketV2::cm_cfn",
				TerraformAddress: `aws_s3_bucket.cm_cfn["my-service-develop"]`,
				ImportID:         "my-service-develop-bucket",
			},
			{
				Mode:             "managed",
				TranslatedURN:    "urn:pulumi:dev::proj::aws:s3/bucketV2:BucketV2::other_bucket",
				TerraformAddress: "aws_s3_bucket.other_bucket",
				ImportID:         "other-bucket-id",
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			// Root resource with a name that doesn't match TF convention
			{Type: "aws:s3/bucketV2:BucketV2", Name: `cm_cfn["my-service-develop"]`, ID: "<PLACEHOLDER>"},
			// Root resource that matches by name (handled by root matching)
			{Type: "aws:s3/bucketV2:BucketV2", Name: "other_bucket", ID: "<PLACEHOLDER>"},
		},
	}

	resourceMappings := map[string]string{
		`aws_s3_bucket.cm_cfn["my-service-develop"]`: `cm_cfn["my-service-develop"]`,
	}

	result := FillImportFile(digest, importFile, nil, resourceMappings)

	assert.Equal(t, 2, result.Filled) // 1 from resource mapping + 1 from root matching
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "my-service-develop-bucket", importFile.Resources[0].ID)
	assert.Equal(t, "other-bucket-id", importFile.Resources[1].ID)
}

// Pulumi renames colliding skeleton entries in registration order, so a
// mapping can name an entry of another type ("sql" became the private DNS
// zone, not the SQL server). The fill still follows the mapping, since a
// provider major can rename a type, but the mismatch must be reported.
func TestFillImportFile_ResourceMappingTypeMismatchWarns(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{},
		RootResources: []ModuleResource{{
			Mode:             "managed",
			TranslatedURN:    "urn:pulumi:dev::proj::azure:mssql/server:Server::sql",
			TerraformAddress: "azurerm_mssql_server.sql",
			ImportID:         "/servers/s",
		}},
	}
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "azure:privatedns/zone:Zone", Name: "sql", ID: "<PLACEHOLDER>"},
	}}

	result := FillImportFile(digest, importFile, nil, map[string]string{"azurerm_mssql_server.sql": "sql"})

	require.Len(t, result.Warnings, 1)
	assert.Equal(t, `resource mapping pairs "azurerm_mssql_server.sql" (azure:mssql/server:Server) `+
		`with "sql" of type azure:privatedns/zone:Zone`, result.Warnings[0])
}

func TestFillImportFile_ResourceMappingsFromModule(t *testing.T) {
	t.Parallel()

	// Resource-level mapping can also target resources inside TF modules.
	digest := &ModuleMap{
		Modules: map[string]*ModuleMapEntry{
			"rds": {
				TerraformPath: "module.rds",
				Resources: []ModuleResource{
					{
						Mode:             "managed",
						TranslatedURN:    "urn:pulumi:dev::proj::aws:rds/clusterInstance:ClusterInstance::rds-instance-0",
						TerraformAddress: `module.rds.aws_rds_cluster_instance.instance["writer"]`,
						ImportID:         "rds-writer-instance",
					},
				},
			},
		},
	}

	importFile := &ImportFile{
		Resources: []ImportEntry{
			{Type: "my:component:Rds", Name: "rds", Component: true},
			{Type: "aws:rds/clusterInstance:ClusterInstance", Name: "rds-instance-0", ID: "<PLACEHOLDER>", Parent: "rds"},
		},
	}

	resourceMappings := map[string]string{
		`module.rds.aws_rds_cluster_instance.instance["writer"]`: "rds-instance-0",
	}

	result := FillImportFile(digest, importFile, nil, resourceMappings)

	assert.Equal(t, 1, result.Filled)
	assert.Equal(t, 0, result.Unmatched)
	assert.Equal(t, "rds-writer-instance", importFile.Resources[1].ID)
}

func TestExtractTypeFromURN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		urn      string
		expected string
	}{
		{"urn:pulumi:dev::proj::aws:ec2/vpc:Vpc::main", "aws:ec2/vpc:Vpc"},
		{"urn:pulumi:stack::project::aws:rds/cluster:Cluster::name", "aws:rds/cluster:Cluster"},
		{"module.vpc.aws_vpc.main", ""},
		{"", ""},
		{"urn:pulumi:stack::project", ""},
	}

	for _, tt := range tests {
		t.Run(tt.urn, func(t *testing.T) {
			assert.Equal(t, tt.expected, extractTypeFromURN(tt.urn))
		})
	}
}

func TestExtractResourceName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		address  string
		expected string
	}{
		{"module.vpc.aws_vpc.main", "main"},
		{"module.vpc.aws_subnet.public[0]", "public[0]"},
		{`module.vpc.aws_ssm_parameter.params["my_key"]`, `params["my_key"]`},
		{"aws_s3_bucket.my_bucket", "my_bucket"},
		{`module.console_ui["mysvc"].aws_s3_bucket.ui`, "ui"},
		{`module.network["prod].eu"].data.aws_subnet.public["key].part\""]`, `public["key].part\""]`},
	}

	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			assert.Equal(t, tt.expected, extractResourceName(tt.address))
		})
	}
}

func TestExtractImportSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		parent   string
		expected string
	}{
		{"vpc-main", "vpc", "main"},
		{"rds-aurora_cluster", "rds", "aurora_cluster"},
		{`console_ui["mysvc"]-ui`, `console_ui["mysvc"]`, "ui"},
		{"my_bucket", "", "my_bucket"},
		// Name doesn't have parent prefix — return as-is
		{"unrelated-name", "vpc", "unrelated-name"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, extractImportSuffix(tt.name, tt.parent))
		})
	}
}

func TestNormalizeInstanceKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    string
		expected string
	}{
		{"main", "main"},
		{"public[0]", "public_0"},
		{`params["my_key"]`, "params_my_key"},
		{"instances[1]", "instances_1"},
		{`params["a].b\"\\c"]`, `params_a].b"\c`},
		{"params[", "params["},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, normalizeInstanceKey(tt.input))
		})
	}
}

func TestTranslateImportIDs(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		RootResources: []ModuleResource{
			{
				Mode:             "managed",
				ImportID:         "aclid-123",
				TerraformAddress: "aws_wafv2_web_acl.my_acl",
				Attributes: map[string]interface{}{
					"name":  "my-waf-acl",
					"scope": "REGIONAL",
				},
			},
			{
				Mode:             "managed",
				ImportID:         "s3-key-abc",
				TerraformAddress: "aws_s3_object.my_obj",
				Attributes: map[string]interface{}{
					"bucket": "my-bucket",
					"key":    "path/to/file.txt",
				},
			},
			{
				Mode:             "managed",
				ImportID:         "rtbassoc-123",
				TerraformAddress: "aws_route_table_association.public",
				Attributes: map[string]interface{}{
					"subnet_id":      "subnet-abc",
					"route_table_id": "rtb-xyz",
				},
			},
			{
				Mode:             "managed",
				ImportID:         "arn:aws:ecs:us-east-1:123:service/my-cluster/my-svc",
				TerraformAddress: "aws_ecs_service.my_svc",
				Attributes: map[string]interface{}{
					"cluster": "arn:aws:ecs:us-east-1:123:cluster/my-cluster",
					"name":    "my-svc",
				},
			},
			{
				Mode:             "managed",
				ImportID:         "my-fn-id",
				TerraformAddress: "aws_lambda_permission.invoke",
				Attributes: map[string]interface{}{
					"function_name": "my-function",
					"statement_id":  "AllowInvoke",
				},
			},
			{
				Mode:             "managed",
				ImportID:         "not-translated",
				TerraformAddress: "aws_iam_role.my_role",
				Attributes:       map[string]interface{}{"name": "my-role"},
			},
		},
	}

	importFile := &ImportFile{
		NameTable: map[string]string{"provider": "urn:pulumi:stack::proj::pulumi:providers:aws::default"},
		Resources: []ImportEntry{
			{Type: "aws:wafv2/webAcl:WebAcl", Name: "my-acl", ID: "aclid-123", Provider: "aws-us-east-1"},
			{Type: "aws:s3/bucketObject:BucketObject", Name: "my-obj", ID: "s3-key-abc"},
			{Type: "aws:ec2/routeTableAssociation:RouteTableAssociation", Name: "public", ID: "rtbassoc-123"},
			{Type: "aws:ecs/service:Service", Name: "my-svc", ID: "arn:aws:ecs:us-east-1:123:service/my-cluster/my-svc"},
			{Type: "aws:lambda/permission:Permission", Name: "invoke", ID: "my-fn-id"},
			{Type: "aws:iam/role:Role", Name: "my-role", ID: "not-translated"},
		},
	}

	digest.Providers = map[string]string{"registry.terraform.io/hashicorp/aws": "aws@v7.24.0"}
	translated := TranslateImportIDs(importFile, digest)

	assert.Equal(t, 5, translated)

	// WAFv2: uuid -> id/name/scope
	assert.Equal(t, "aclid-123/my-waf-acl/REGIONAL", importFile.Resources[0].ID)

	// S3 BucketObject: key -> s3://bucket/key
	assert.Equal(t, "s3://my-bucket/path/to/file.txt", importFile.Resources[1].ID)

	// RouteTableAssociation: rtbassoc -> subnet/rtb
	assert.Equal(t, "subnet-abc/rtb-xyz", importFile.Resources[2].ID)

	// ECS Service: ARN -> cluster-name/service-name
	assert.Equal(t, "my-cluster/my-svc", importFile.Resources[3].ID)

	// Lambda Permission: id -> function/statement
	assert.Equal(t, "my-function/AllowInvoke", importFile.Resources[4].ID)

	// IAM Role: no translation needed
	assert.Equal(t, "not-translated", importFile.Resources[5].ID)

	// Provider and NameTable preserved
	assert.Equal(t, "aws-us-east-1", importFile.Resources[0].Provider)
	assert.NotNil(t, importFile.NameTable)
	assert.Equal(t, "urn:pulumi:stack::proj::pulumi:providers:aws::default", importFile.NameTable["provider"])
}

func TestTranslateImportIDsWithNotes(t *testing.T) {
	t.Parallel()
	formats := &importid.Formats{Provider: "hashicorp/aws", Version: "v0", Types: map[string]importid.FormatEntry{
		"aws_thing":  {Template: "{group}:{name}", Evidence: "t"},
		"aws_manual": {Manual: true, Docs: "terraform import aws_manual.x a/b/c", Evidence: "t"},
		"aws_route":  {Manual: true, Evidence: "t"},
		// Docs-only entries are review candidates, not evidence that the
		// state ID is wrong: no test proved a divergent form, so warning
		// about every one of them is noise.
		"aws_docsonly": {Manual: true, Docs: "terraform import aws_docsonly.x a/b", Evidence: "docs-only: multi-segment example in r/docsonly.html.markdown, no import test found"},
	}}
	digest := &ModuleMap{RootResources: []ModuleResource{
		{Mode: "managed", ImportID: "id-1", TerraformAddress: "aws_thing.ok", Attributes: map[string]interface{}{"group": "g", "name": "n"}},
		{Mode: "managed", ImportID: "id-2", TerraformAddress: "module.m.aws_thing.missing[0]", Attributes: map[string]interface{}{"group": "g"}},
		{Mode: "managed", ImportID: "id-3", TerraformAddress: "aws_manual.m", Attributes: map[string]interface{}{}},
		{Mode: "managed", ImportID: "id-4", TerraformAddress: "aws_route.r", Attributes: map[string]interface{}{"route_table_id": "rtb-1", "destination_cidr_block": "0.0.0.0/0"}},
		{Mode: "managed", ImportID: "id-5", TerraformAddress: "aws_untouched.u", Attributes: map[string]interface{}{}},
		{Mode: "managed", ImportID: "id-6", TerraformAddress: "aws_docsonly.d", Attributes: map[string]interface{}{}},
	}}
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "aws:x/thing:Thing", Name: "ok", ID: "id-1"},
		{Type: "aws:x/thing:Thing", Name: "missing", ID: "id-2"},
		{Type: "aws:x/manual:Manual", Name: "m", ID: "id-3"},
		{Type: "aws:ec2/route:Route", Name: "r", ID: "id-4"},
		{Type: "aws:x/untouched:Untouched", Name: "u", ID: "id-5"},
		{Type: "aws:x/docsonly:DocsOnly", Name: "d", ID: "id-6"},
	}}

	res := TranslateImportIDsWith(importFile, digest, &catalog.Catalog{Formats: formats, Composers: aws7.Load().Composers})

	assert.Equal(t, 2, res.Translated)
	assert.Equal(t, "g:n", importFile.Resources[0].ID)
	assert.Equal(t, "id-2", importFile.Resources[1].ID)
	assert.Equal(t, "id-3", importFile.Resources[2].ID)
	assert.Equal(t, "rtb-1_0.0.0.0/0", importFile.Resources[3].ID)
	assert.Equal(t, "id-5", importFile.Resources[4].ID)
	assert.Equal(t, "id-6", importFile.Resources[5].ID)
	require.Len(t, res.Notes, 2)
	assert.Contains(t, res.Notes[0], `module.m.aws_thing.missing[0]: cannot compose import ID "{group}:{name}": attribute "name" absent from state`)
	assert.Contains(t, res.Notes[1], `aws_manual.m: import ID must be composed by hand; documented form: terraform import aws_manual.x a/b/c`)
	for _, n := range res.Notes {
		assert.NotContains(t, n, "aws_docsonly.d", "a docs-only entry must not produce a note")
	}
}

// Two managed resources can share a state ID (a resource and the association
// keyed by it, say). The import entry names only the ID, so which resource's
// attributes to compose from is unknowable — and composing from the wrong one
// yields a confident wrong import ID. Leave it alone and say so.
func TestTranslateImportIDsAmbiguousStateID(t *testing.T) {
	t.Parallel()
	formats := &importid.Formats{Provider: "hashicorp/aws", Version: "v0", Types: map[string]importid.FormatEntry{
		"aws_thing": {Template: "{group}:{name}", Evidence: "t"},
	}}
	digest := &ModuleMap{RootResources: []ModuleResource{
		{Mode: "managed", ImportID: "shared", TerraformAddress: "aws_thing.a", Attributes: map[string]interface{}{"group": "g1", "name": "n1"}},
		{Mode: "managed", ImportID: "shared", TerraformAddress: "aws_other.b", Attributes: map[string]interface{}{}},
		{Mode: "managed", ImportID: "solo", TerraformAddress: "aws_thing.c", Attributes: map[string]interface{}{"group": "g2", "name": "n2"}},
	}}
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "aws:x/thing:Thing", Name: "a", ID: "shared"},
		{Type: "aws:x/thing:Thing", Name: "c", ID: "solo"},
	}}

	res := TranslateImportIDsWith(importFile, digest, &catalog.Catalog{Formats: formats})

	assert.Equal(t, 1, res.Translated)
	assert.Equal(t, "shared", importFile.Resources[0].ID, "an ambiguous ID must be left for a human")
	assert.Equal(t, "g2:n2", importFile.Resources[1].ID)
	require.Len(t, res.Notes, 1)
	assert.Equal(t, `aws_other.b, aws_thing.a: share state ID "shared"; import ID left unresolved — set it by hand`, res.Notes[0])
}

// An azurerm subnet and its NSG association share the subnet's state ID, but
// their Pulumi types differ, so the import entry's type picks out the one to
// compose from.
func TestTranslateImportIDsSharedStateIDDisambiguatedByType(t *testing.T) {
	t.Parallel()
	formats := &importid.Formats{Provider: "hashicorp/aws", Version: "v0", Types: map[string]importid.FormatEntry{
		"aws_thing": {Template: "{group}:{name}", Evidence: "t"},
		"aws_other": {Template: "{kind}/{name}", Evidence: "t"},
	}}
	digest := &ModuleMap{RootResources: []ModuleResource{
		{Mode: "managed", ImportID: "shared", TerraformAddress: "aws_thing.a",
			TranslatedURN: "urn:pulumi:s::p::aws:x/thing:Thing::a",
			Attributes:    map[string]interface{}{"group": "g1", "name": "n1"}},
		{Mode: "managed", ImportID: "shared", TerraformAddress: "aws_other.b",
			TranslatedURN: "urn:pulumi:s::p::aws:x/other:Other::b",
			Attributes:    map[string]interface{}{"kind": "k", "name": "n2"}},
	}}
	importFile := &ImportFile{Resources: []ImportEntry{
		{Type: "aws:x/thing:Thing", Name: "a", ID: "shared"},
		{Type: "aws:x/other:Other", Name: "b", ID: "shared"},
	}}

	res := TranslateImportIDsWith(importFile, digest, &catalog.Catalog{Formats: formats})

	assert.Empty(t, res.Notes)
	assert.Equal(t, "g1:n1", importFile.Resources[0].ID)
	assert.Equal(t, "k/n2", importFile.Resources[1].ID)
	assert.Equal(t, 0, res.Unverified)
}

// TestTranslateImportIDsOldSwitchParity pins the outcome for every Pulumi
// type the hand-written switch in TranslateImportIDs used to handle (deleted
// in 1d9f27a), against the EMBEDDED table. It is what makes the next provider
// bump safe: a regenerated table that changes any of these strings fails here
// instead of silently emitting a wrong import ID.
//
// Two rows deliberately differ from the old switch, because the provider's
// own import tests prove the old switch was wrong; each says so inline.
func TestTranslateImportIDsOldSwitchParity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		pulumi   string
		tfAddr   string
		stateID  string
		attrs    map[string]interface{}
		want     string
		whyDiffs string
	}{{
		name:    "wafv2 ip set",
		pulumi:  "aws:wafv2/ipSet:IpSet",
		tfAddr:  "aws_wafv2_ip_set.test",
		stateID: "a1b2c3d4-d5f6-7777-8888-9999aaaabbbb",
		attrs:   map[string]interface{}{"name": "example", "scope": "REGIONAL"},
		want:    "a1b2c3d4-d5f6-7777-8888-9999aaaabbbb/example/REGIONAL",
	}, {
		name:    "wafv2 web acl",
		pulumi:  "aws:wafv2/webAcl:WebAcl",
		tfAddr:  "aws_wafv2_web_acl.test",
		stateID: "a1b2c3d4-d5f6-7777-8888-9999aaaabbbb",
		attrs:   map[string]interface{}{"name": "example", "scope": "CLOUDFRONT"},
		want:    "a1b2c3d4-d5f6-7777-8888-9999aaaabbbb/example/CLOUDFRONT",
	}, {
		name:    "ec2 route",
		pulumi:  "aws:ec2/route:Route",
		tfAddr:  "aws_route.test",
		stateID: "r-rtb-0abc1234567890abc1080289494",
		attrs:   map[string]interface{}{"route_table_id": "rtb-0abc123", "destination_cidr_block": "10.42.0.0/16"},
		want:    "rtb-0abc123_10.42.0.0/16",
	}, {
		name:    "ec2 route table association (subnet)",
		pulumi:  "aws:ec2/routeTableAssociation:RouteTableAssociation",
		tfAddr:  "aws_route_table_association.test",
		stateID: "rtbassoc-0abc123",
		attrs:   map[string]interface{}{"subnet_id": "subnet-0abc123", "route_table_id": "rtb-0abc123"},
		want:    "subnet-0abc123/rtb-0abc123",
	}, {
		name:    "ec2 route table association (gateway)",
		pulumi:  "aws:ec2/routeTableAssociation:RouteTableAssociation",
		tfAddr:  "aws_route_table_association.gw",
		stateID: "rtbassoc-0def456",
		attrs:   map[string]interface{}{"gateway_id": "igw-0abc123", "route_table_id": "rtb-0abc123"},
		// DIFFERS from the old switch, which required subnet_id and so left a
		// gateway association's ID untranslated. The provider composes
		// subnet-or-gateway/route_table_id
		// (internal/service/ec2/vpc_route_table_association_test.go:257,
		// testAccRouteTabAssocImportStateIdFunc).
		want:     "igw-0abc123/rtb-0abc123",
		whyDiffs: "old switch left this as the state ID; the provider imports gateway associations by gateway_id/route_table_id",
	}, {
		name:    "ec2 security group rule",
		pulumi:  "aws:ec2/securityGroupRule:SecurityGroupRule",
		tfAddr:  "aws_security_group_rule.test",
		stateID: "sgrule-1234567890",
		attrs: map[string]interface{}{
			"security_group_id": "sg-0abc123", "type": "ingress", "protocol": "tcp",
			"from_port": 8000, "to_port": 8000, "cidr_blocks": []interface{}{"10.0.3.0/24"},
		},
		want: "sg-0abc123_ingress_tcp_8000_8000_10.0.3.0/24",
	}, {
		name:    "appautoscaling target",
		pulumi:  "aws:appautoscaling/target:Target",
		tfAddr:  "aws_appautoscaling_target.test",
		stateID: "service/my-cluster/my-service",
		attrs: map[string]interface{}{
			"service_namespace": "ecs", "resource_id": "service/my-cluster/my-service",
			"scalable_dimension": "ecs:service:DesiredCount",
		},
		want: "ecs/service/my-cluster/my-service/ecs:service:DesiredCount",
	}, {
		name:    "appautoscaling policy",
		pulumi:  "aws:appautoscaling/policy:Policy",
		tfAddr:  "aws_appautoscaling_policy.test",
		stateID: "my-scale-policy",
		attrs: map[string]interface{}{
			"service_namespace": "ecs", "resource_id": "service/my-cluster/my-service",
			"scalable_dimension": "ecs:service:DesiredCount", "name": "my-scale-policy",
		},
		want: "ecs/service/my-cluster/my-service/ecs:service:DesiredCount/my-scale-policy",
	}, {
		name:    "iam role policy attachment",
		pulumi:  "aws:iam/rolePolicyAttachment:RolePolicyAttachment",
		tfAddr:  "aws_iam_role_policy_attachment.test",
		stateID: "test-role-20260101000000000000000001",
		attrs:   map[string]interface{}{"role": "test-role", "policy_arn": "arn:aws:iam::123456789012:policy/test-policy"},
		want:    "test-role/arn:aws:iam::123456789012:policy/test-policy",
	}, {
		name:   "iam policy attachment",
		pulumi: "aws:iam/policyAttachment:PolicyAttachment",
		tfAddr: "aws_iam_policy_attachment.test",
		// The old switch emitted attrs["name"]. The provider sets the state ID
		// from the same attribute (internal/service/iam/policy_attachment.go:98,
		// d.SetId(d.Get(names.AttrName).(string))), so the type is correctly
		// absent from the table and the untranslated state ID already IS the
		// old switch's output.
		stateID: "test-attachment",
		attrs:   map[string]interface{}{"name": "test-attachment"},
		want:    "test-attachment",
	}, {
		name:    "opensearch serverless access policy",
		pulumi:  "aws:opensearch/serverlessAccessPolicy:ServerlessAccessPolicy",
		tfAddr:  "aws_opensearchserverless_access_policy.test",
		stateID: "example",
		attrs:   map[string]interface{}{"name": "example", "type": "data"},
		want:    "example/data",
	}, {
		name:    "opensearch serverless security policy",
		pulumi:  "aws:opensearch/serverlessSecurityPolicy:ServerlessSecurityPolicy",
		tfAddr:  "aws_opensearchserverless_security_policy.test",
		stateID: "example",
		attrs:   map[string]interface{}{"name": "example", "type": "encryption"},
		want:    "example/encryption",
	}, {
		name:    "ecs cluster",
		pulumi:  "aws:ecs/cluster:Cluster",
		tfAddr:  "aws_ecs_cluster.test",
		stateID: "arn:aws:ecs:us-east-1:123456789012:cluster/stateless-app",
		attrs:   map[string]interface{}{"name": "stateless-app"},
		want:    "stateless-app",
	}, {
		name:    "ecs service",
		pulumi:  "aws:ecs/service:Service",
		tfAddr:  "aws_ecs_service.test",
		stateID: "arn:aws:ecs:us-east-1:123456789012:service/my-cluster/my-service",
		attrs: map[string]interface{}{
			"cluster": "arn:aws:ecs:us-east-1:123456789012:cluster/my-cluster", "name": "my-service",
		},
		want: "my-cluster/my-service",
	}, {
		name:    "ecs task definition",
		pulumi:  "aws:ecs/taskDefinition:TaskDefinition",
		tfAddr:  "aws_ecs_task_definition.test",
		stateID: "mytaskfamily",
		attrs:   map[string]interface{}{"arn": "arn:aws:ecs:us-east-1:123456789012:task-definition/mytaskfamily:123"},
		want:    "arn:aws:ecs:us-east-1:123456789012:task-definition/mytaskfamily:123",
	}, {
		name:    "apigatewayv2 api mapping",
		pulumi:  "aws:apigatewayv2/apiMapping:ApiMapping",
		tfAddr:  "aws_apigatewayv2_api_mapping.test",
		stateID: "1122334",
		attrs:   map[string]interface{}{"domain_name": "ws-api.example.com"},
		want:    "1122334/ws-api.example.com",
	}, {
		name:   "kinesis stream",
		pulumi: "aws:kinesis/stream:Stream",
		tfAddr: "aws_kinesis_stream.test",
		// The state ID is the stream ARN (internal/service/kinesis/stream.go:215);
		// the import ID is the bare name, as the old switch also had it.
		stateID: "arn:aws:kinesis:us-east-1:123456789012:stream/terraform-kinesis-test",
		attrs:   map[string]interface{}{"name": "terraform-kinesis-test"},
		want:    "terraform-kinesis-test",
	}, {
		name:    "lambda permission",
		pulumi:  "aws:lambda/permission:Permission",
		tfAddr:  "aws_lambda_permission.test",
		stateID: "AllowExecutionFromCloudWatch",
		attrs: map[string]interface{}{
			"function_name": "my_test_lambda_function", "statement_id": "AllowExecutionFromCloudWatch",
		},
		want: "my_test_lambda_function/AllowExecutionFromCloudWatch",
	}, {
		name:    "lambda permission (qualified)",
		pulumi:  "aws:lambda/permission:Permission",
		tfAddr:  "aws_lambda_permission.qualified",
		stateID: "AllowExecutionFromCloudWatch",
		attrs: map[string]interface{}{
			"function_name": "my_test_lambda_function", "qualifier": "live",
			"statement_id": "AllowExecutionFromCloudWatch",
		},
		// DIFFERS from the old switch, which dropped the qualifier and would
		// have imported the unqualified permission. The provider composes
		// FUNCTION:QUALIFIER/STATEMENT
		// (internal/service/lambda/permission_test.go:827,
		// testAccPermissionImportStateIDFunc).
		want:     "my_test_lambda_function:live/AllowExecutionFromCloudWatch",
		whyDiffs: "old switch dropped the qualifier, producing an import ID for the wrong permission",
	}, {
		name:    "s3 bucket object",
		pulumi:  "aws:s3/bucketObject:BucketObject",
		tfAddr:  "aws_s3_bucket_object.test",
		stateID: "some/key.txt",
		attrs:   map[string]interface{}{"bucket": "some-bucket-name", "key": "some/key.txt"},
		want:    "s3://some-bucket-name/some/key.txt",
	}}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.whyDiffs != "" {
				t.Logf("differs from the old switch on purpose: %s", tc.whyDiffs)
			}
			digest := &ModuleMap{RootResources: []ModuleResource{
				{Mode: "managed", ImportID: tc.stateID, TerraformAddress: tc.tfAddr, Attributes: tc.attrs},
			}}
			importFile := &ImportFile{Resources: []ImportEntry{
				{Type: tc.pulumi, Name: "test", ID: tc.stateID},
			}}

			TranslateImportIDsWith(importFile, digest, aws7.Load())

			assert.Equal(t, tc.want, importFile.Resources[0].ID)
		})
	}
}

func TestFormatEntryDocsOnly(t *testing.T) {
	assert.True(t, importid.FormatEntry{Evidence: "docs-only: x"}.DocsOnly())
	assert.False(t, importid.FormatEntry{Evidence: "terraform-provider-aws/internal/service/x_test.go:1 f"}.DocsOnly())
}

func TestTranslateImportIDsInIndexedModules(t *testing.T) {
	t.Parallel()
	for _, address := range []string{
		"module.network[0].aws_route.default",
		`module.network["prod.eu"].module.routes[0].aws_route.default["public"]`,
	} {
		t.Run(address, func(t *testing.T) {
			digest := &ModuleMap{Modules: map[string]*ModuleMapEntry{
				"network": {Resources: []ModuleResource{{
					Mode: "managed", TerraformAddress: address, ImportID: "r-opaque",
					Attributes: map[string]interface{}{
						"route_table_id": "rtb-123", "destination_cidr_block": "0.0.0.0/0",
					},
				}}},
			}}
			imports := &ImportFile{Resources: []ImportEntry{{
				Type: "aws:ec2/route:Route", Name: "default", ID: "r-opaque",
			}}}
			result := TranslateImportIDsWith(imports, digest, aws7.Load())
			assert.Equal(t, "rtb-123_0.0.0.0/0", imports.Resources[0].ID)
			assert.Equal(t, 1, result.Translated)
			assert.Empty(t, result.Notes)
		})
	}
}

func TestTranslateImportIDsSelectsDestinationCatalog(t *testing.T) {
	digest := &ModuleMap{
		Providers: map[string]string{"registry.opentofu.org/hashicorp/aws": "aws@v7.24.0"},
		Modules: map[string]*ModuleMapEntry{"outer": {Modules: map[string]*ModuleMapEntry{"inner": {
			Resources: []ModuleResource{{Mode: "managed", TerraformAddress: `module.outer["0"].module.inner.aws_route.route`, ImportID: "r-opaque",
				Attributes: map[string]interface{}{"route_table_id": "rtb-1", "destination_cidr_block": "0.0.0.0/0"}}},
		}}}},
	}
	for _, version := range []string{"", "v6.83.4", "v7.48.0"} {
		file := &ImportFile{Resources: []ImportEntry{{Type: "aws:ec2/route:Route", Name: "route", ID: "r-opaque", Version: version}}}
		result := TranslateImportIDsForProviders(file, digest, nil)
		assert.Equal(t, 1, result.Translated)
		assert.Equal(t, "rtb-1_0.0.0.0/0", file.Resources[0].ID)
		assert.Empty(t, result.Notes)
	}
	// An entry's destination version wins over the digest; the v6 table may
	// never be paired with the v7 composers, even for an explicit override.
	file := &ImportFile{Resources: []ImportEntry{{Type: "aws:ec2/route:Route", Name: "route", ID: "r-opaque", Version: "7.48.0"}}}
	result := TranslateImportIDsForProviders(file, digest, aws6.Load().Formats)
	assert.Zero(t, result.Translated)
	assert.Equal(t, "r-opaque", file.Resources[0].ID)
	require.Len(t, result.Notes, 1)
	assert.Contains(t, result.Notes[0], "major 7")
	for _, providers := range []map[string]string{nil, {"hashicorp/aws": "aws@v8.0.0"}, {"hashicorp/aws": "dynamic@6.66.0"}} {
		digest.Providers = providers
		file.Resources[0].Version = ""
		result := TranslateImportIDsForProviders(file, digest, nil)
		assert.Zero(t, result.Translated)
		assert.NotEmpty(t, result.Notes)
		assert.Equal(t, "r-opaque", file.Resources[0].ID)
	}
}

func TestProviderAndNameTablePreserved(t *testing.T) {
	t.Parallel()

	digest := &ModuleMap{
		RootResources: []ModuleResource{
			{
				Mode:             "managed",
				ImportID:         "vpc-123",
				TranslatedURN:    "urn:pulumi:stack::proj::aws:ec2/vpc:Vpc::my-vpc",
				TerraformAddress: "aws_vpc.main",
			},
		},
	}

	importFile := &ImportFile{
		NameTable: map[string]string{
			"aws-us-east-1": "urn:pulumi:stack::proj::pulumi:providers:aws::aws-us-east-1",
		},
		Resources: []ImportEntry{
			{Type: "aws:ec2/vpc:Vpc", Name: "my-vpc", ID: "<PLACEHOLDER>", Provider: "aws-us-east-1"},
		},
	}

	resourceMappings := map[string]string{
		"aws_vpc.main": "my-vpc",
	}

	result := FillImportFile(digest, importFile, nil, resourceMappings)
	require.Equal(t, 1, result.Filled)

	// ID was filled
	assert.Equal(t, "vpc-123", importFile.Resources[0].ID)

	// Provider preserved through fill
	assert.Equal(t, "aws-us-east-1", importFile.Resources[0].Provider)

	// NameTable preserved
	assert.Equal(t, "urn:pulumi:stack::proj::pulumi:providers:aws::aws-us-east-1",
		importFile.NameTable["aws-us-east-1"])
}
