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

//go:build e2e

package e2e

import "testing"

func TestInjectionSubtestsCoverEveryShard(t *testing.T) {
	t.Parallel()

	perShard := make(map[int]int)
	names := make(map[string]bool)
	for _, st := range injectionSubtests {
		if st.shard < 1 || st.shard > e2eShards {
			t.Errorf("subtest %q is in shard %d; shards run 1 to %d, so it would never run in CI",
				st.name, st.shard, e2eShards)
		}
		if names[st.name] {
			t.Errorf("subtest name %q appears twice", st.name)
		}
		names[st.name] = true
		perShard[st.shard]++
	}
	for shard := 1; shard <= e2eShards; shard++ {
		if perShard[shard] == 0 {
			t.Errorf("shard %d has no subtests; its CI job would apply and destroy the fixture for nothing", shard)
		}
	}
}
