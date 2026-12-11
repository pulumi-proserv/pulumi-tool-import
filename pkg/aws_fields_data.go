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

// Curated by hand: edit this file directly. See docs/aws-import-diff-fields.md.

package pkg

// builtinAWSFields is the pulumi-aws field data.
var builtinAWSFields = &FieldsFile{
	Provider: "pulumi-aws",
	Fields: map[string]FieldCategory{
		"aws:acm/certificate:Certificate": {
			NotRead: map[string]FieldInfo{
				"certificateBody": {
					Comment: "Patched from digest (sensitive)",
				},
				"certificateChain": {
					Comment: "Patched from digest (sensitive)",
				},
				"privateKey": {
					Comment: "Patched from digest (sensitive)",
				},
			},
		},
		"aws:apigateway/integration:Integration": {
			NotRead: map[string]FieldInfo{
				"connectionType": {
					Default: "INTERNET",
				},
				"passthroughBehavior": {
					Default: "WHEN_NO_MATCH",
				},
				"timeoutInMillis": {
					Default: float64(29000),
				},
			},
		},
		"aws:apigateway/stage:Stage": {
			NotRead: map[string]FieldInfo{
				"cacheClusterEnabled": {
					Default: false,
				},
			},
		},
		"aws:ec2/securityGroup:SecurityGroup": {
			NotRead: map[string]FieldInfo{
				"revokeRulesOnDelete": {
					Default: false,
				},
			},
		},
		"aws:ecs/service:Service": {
			NotRead: map[string]FieldInfo{
				"waitForSteadyState": {
					Default: false,
				},
			},
		},
		"aws:ecs/taskDefinition:TaskDefinition": {
			NotRead: map[string]FieldInfo{
				"skipDestroy": {
					Default: false,
				},
			},
		},
		"aws:iam/role:Role": {
			NotRead: map[string]FieldInfo{
				"forceDetachPolicies": {
					Default: false,
				},
				"path": {
					Default: "/",
				},
			},
		},
		"aws:lambda/function:Function": {
			NotRead: map[string]FieldInfo{
				"code": {
					Asset:         "FileArchive",
					AssetKind:     func() *int { v := int(2); return &v }(),
					ArchiveFormat: func() *int { v := int(3); return &v }(),
					HashField:     "source_code_hash",
				},
				"publish": {
					Default: false,
				},
			},
		},
		"aws:rds/cluster:Cluster": {
			NotRead: map[string]FieldInfo{
				"applyImmediately": {
					Default: false,
				},
				"enableGlobalWriteForwarding": {
					Default: false,
				},
				"enableLocalWriteForwarding": {
					Default: false,
				},
				"masterPassword": {
					Comment: "Patched from digest (sensitive)",
				},
			},
		},
		"aws:rds/clusterInstance:ClusterInstance": {
			NotRead: map[string]FieldInfo{
				"applyImmediately": {
					Default: false,
				},
				"forceDestroy": {
					Default: false,
				},
			},
		},
		"aws:rds/clusterParameterGroup:ClusterParameterGroup": {
			NotRead: map[string]FieldInfo{
				"parameters": {
					Comment: "Patched from digest (Read filters by source=user)",
				},
			},
		},
		"aws:s3/bucket:Bucket": {
			NotRead: map[string]FieldInfo{
				"forceDestroy": {
					Default: false,
				},
			},
		},
		"aws:s3/bucketObject:BucketObject": {
			NotRead: map[string]FieldInfo{
				"acl": {
					Default: "private",
				},
				"content": {
					Comment: "Patched from digest when content was set in TF",
				},
				"forceDestroy": {
					Default: false,
				},
				"source": {
					Asset:     "FileAsset",
					AssetKind: func() *int { v := int(0); return &v }(),
				},
			},
		},
		"aws:secretsmanager/secret:Secret": {
			NotRead: map[string]FieldInfo{
				"forceOverwriteReplicaSecret": {
					Default: false,
				},
				"recoveryWindowInDays": {
					Default: float64(30),
				},
			},
		},
		"aws:secretsmanager/secretVersion:SecretVersion": {
			NotRead: map[string]FieldInfo{
				"secretString": {
					Comment: "Patched from digest (sensitive, resolved from stack config)",
				},
			},
		},
		"aws:sns/topicSubscription:TopicSubscription": {
			NotRead: map[string]FieldInfo{
				"confirmationTimeoutInMinutes": {
					Default: float64(1),
				},
				"endpointAutoConfirms": {
					Default: false,
				},
			},
		},
	},
	FalsyDefaultSuppression: map[string]string{
		"aws": "7.27.0",
	},
}
