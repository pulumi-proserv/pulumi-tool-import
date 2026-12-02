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

const bucketType = "aws:s3/bucket:Bucket"

func rootBucket(name string) stateResourceInfo {
	return stateResourceInfo{name: name, resourceType: bucketType, isRoot: true}
}

func digestBucket(tfName, pulumiName string) ModuleResource {
	return ModuleResource{Mode: "managed", TerraformAddress: "aws_s3_bucket." + tfName,
		TranslatedURN: "urn:pulumi:dev::proj::" + bucketType + "::" + pulumiName}
}

// Run each case many times: the old fallback depended on map iteration order.
const nameMapRuns = 50

func TestBuildDigestNameMap_RootMatchesTranslatedName(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{
		digestBucket("a_bucket", "a-bucket"),
		digestBucket("b_bucket", "b-bucket"),
	}}
	state := map[string]stateResourceInfo{"a-bucket": rootBucket("a-bucket"), "b-bucket": rootBucket("b-bucket")}
	for i := 0; i < nameMapRuns; i++ {
		got := BuildDigestNameMap(digest, nil, nil, nil, state)
		require.Len(t, got, 2)
		assert.Equal(t, "aws_s3_bucket.a_bucket", got["a-bucket"].TerraformAddress)
		assert.Equal(t, "aws_s3_bucket.b_bucket", got["b-bucket"].TerraformAddress)
	}
}

func TestBuildDigestNameMap_AmbiguousFallbackNotGuessed(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{digestBucket("logs", "logs")}}
	state := map[string]stateResourceInfo{"first": rootBucket("first"), "second": rootBucket("second")}
	for i := 0; i < nameMapRuns; i++ {
		assert.Empty(t, BuildDigestNameMap(digest, nil, nil, nil, state))
	}
}

func TestBuildDigestNameMap_SingleUnambiguousFallbackStillMatches(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{digestBucket("logs", "logs")}}
	state := map[string]stateResourceInfo{"renamed": rootBucket("renamed")}
	got := BuildDigestNameMap(digest, nil, nil, nil, state)
	require.Contains(t, got, "renamed")
	assert.Equal(t, "aws_s3_bucket.logs", got["renamed"].TerraformAddress)
}

func TestBuildDigestNameMap_MappedDigestNotReused(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{RootResources: []ModuleResource{digestBucket("logs", "logs")}}
	state := map[string]stateResourceInfo{"mapped": rootBucket("mapped"), "other": rootBucket("other")}
	for i := 0; i < nameMapRuns; i++ {
		got := BuildDigestNameMap(digest, nil, map[string]string{"aws_s3_bucket.logs": "mapped"}, nil, state)
		require.Len(t, got, 1)
		assert.Contains(t, got, "mapped")
	}
}

func TestBuildDigestNameMap_ModuleAmbiguousFallbackNotGuessed(t *testing.T) {
	t.Parallel()
	digest := &ModuleMap{Modules: map[string]*ModuleMapEntry{"module.store": {TerraformPath: "module.store", Resources: []ModuleResource{
		{Mode: "managed", TerraformAddress: "module.store.aws_s3_bucket.logs",
			TranslatedURN: "urn:pulumi:dev::proj::" + bucketType + "::store-logs"},
	}}}}
	state := map[string]stateResourceInfo{
		"store-first":  {name: "store-first", resourceType: bucketType, parentName: "store"},
		"store-second": {name: "store-second", resourceType: bucketType, parentName: "store"},
	}
	for i := 0; i < nameMapRuns; i++ {
		assert.Empty(t, BuildDigestNameMap(digest, map[string]string{"module.store": "store"}, nil, nil, state))
	}
}
