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
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
)

// CoverageResource is one resource the program declares, with the cloud IDs
// that identify it: an ARM ID, or an AWS import ID and ARN.
type CoverageResource struct {
	Label string   `json:"resource"`
	IDs   []string `json:"ids,omitempty"`
}

// CoverageMatch pairs a declared resource with the live ID it matched.
type CoverageMatch struct {
	Label string `json:"resource"`
	ID    string `json:"id"`
}

// CoverageReport compares the resources a program declares with an
// inventory of live resources.
type CoverageReport struct {
	// Undeclared are live resources the program doesn't declare.
	Undeclared []string `json:"undeclared"`
	// NoLiveMatch are declared resources whose ID isn't in the inventory.
	NoLiveMatch []CoverageResource `json:"noLiveMatch"`
	// NotListed are declared Azure resources under a live resource the
	// inventory lists, which inventories don't list themselves (subnets,
	// SQL configuration children).
	NotListed []CoverageResource `json:"notListed"`
	// NoID are declared resources with no known ID, so they can't be matched.
	NoID     []CoverageResource `json:"noId"`
	Matched  []CoverageMatch    `json:"matched"`
	Excluded []string           `json:"excluded"`
}

// HasGaps reports whether the program and the inventory disagree.
func (r *CoverageReport) HasGaps() bool {
	return len(r.Undeclared) > 0 || len(r.NoLiveMatch) > 0
}

// normalizeCloudID makes IDs comparable. ARM IDs are case-insensitive, so
// they are compared lowercased; other IDs (ARNs) are compared as given.
func normalizeCloudID(id string) string {
	id = strings.TrimSpace(id)
	if strings.HasPrefix(id, "/") {
		return strings.ToLower(strings.TrimRight(id, "/"))
	}
	return id
}

// inventoryKeys are the fields that hold a resource's ID in the JSON that
// inventory tools write: Azure Resource Graph and "az resource list" (id),
// AWS Resource Explorer (Arn) and the Resource Groups Tagging API
// (ResourceARN).
var inventoryKeys = []string{"id", "Id", "ID", "arn", "Arn", "ARN", "ResourceARN"}

// inventoryLists are the fields that hold the resource list when the JSON
// is an object: Resource Graph (data), Resource Explorer (Resources) and
// the Tagging API (ResourceTagMappingList).
var inventoryLists = []string{"data", "Resources", "ResourceTagMappingList", "resources"}

// ParseInventory reads a list of live resource IDs: one per line (blank
// lines and lines starting with # are skipped), or JSON as written by
// Azure Resource Graph, "az resource list", AWS Resource Explorer or the
// Resource Groups Tagging API.
func ParseInventory(data []byte) ([]string, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{') {
		var v interface{}
		if err := json.Unmarshal(trimmed, &v); err != nil {
			return nil, fmt.Errorf("parsing inventory JSON: %w", err)
		}
		return inventoryFromJSON(v)
	}
	var ids []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ids = append(ids, line)
	}
	return ids, sc.Err()
}

func inventoryFromJSON(v interface{}) ([]string, error) {
	if obj, ok := v.(map[string]interface{}); ok {
		for _, k := range inventoryLists {
			if list, ok := obj[k].([]interface{}); ok {
				return inventoryFromJSON(list)
			}
		}
		return nil, fmt.Errorf("inventory JSON object has none of the fields %s", strings.Join(inventoryLists, ", "))
	}
	list, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("inventory JSON must be an array or an object with a resource list")
	}
	var ids []string
	for i, item := range list {
		switch it := item.(type) {
		case string:
			ids = append(ids, it)
		case map[string]interface{}:
			id := ""
			for _, k := range inventoryKeys {
				if s, ok := it[k].(string); ok && s != "" {
					id = s
					break
				}
			}
			if id == "" {
				return nil, fmt.Errorf("inventory entry %d has none of the fields %s", i, strings.Join(inventoryKeys, ", "))
			}
			ids = append(ids, id)
		default:
			return nil, fmt.Errorf("inventory entry %d is neither a string nor an object", i)
		}
	}
	return ids, nil
}

// matchesExclusion reports whether a normalized ID matches a normalized
// exclusion pattern, where * matches within one path segment and a pattern
// ending in /** matches everything under its prefix.
func matchesExclusion(id, pattern string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "/**"); ok {
		return strings.HasPrefix(id, prefix+"/")
	}
	if !strings.Contains(pattern, "*") {
		return id == pattern
	}
	ok, err := path.Match(pattern, id)
	return err == nil && ok
}

// CheckCoverage compares the resources a program declares with a list of
// live resource IDs. Exclusions name live resources left unmanaged on
// purpose; they're reported apart and never count as gaps.
func CheckCoverage(program []CoverageResource, inventory, exclusions []string) CoverageReport {
	var rep CoverageReport
	var patterns []string
	for _, e := range exclusions {
		patterns = append(patterns, normalizeCloudID(e))
	}

	live := map[string]string{} // normalized → as listed
	for _, id := range inventory {
		if n := normalizeCloudID(id); n != "" {
			live[n] = strings.TrimSpace(id)
		}
	}

	claimed := map[string]bool{}
	for _, r := range program {
		var ids []string
		for _, id := range r.IDs {
			if n := normalizeCloudID(id); n != "" {
				ids = append(ids, n)
			}
		}
		if len(ids) == 0 {
			rep.NoID = append(rep.NoID, r)
			continue
		}
		matched := ""
		for _, n := range ids {
			if _, ok := live[n]; ok {
				matched = n
				break
			}
		}
		switch {
		case matched != "":
			claimed[matched] = true
			rep.Matched = append(rep.Matched, CoverageMatch{Label: r.Label, ID: live[matched]})
		case underListed(ids, live):
			rep.NotListed = append(rep.NotListed, r)
		default:
			rep.NoLiveMatch = append(rep.NoLiveMatch, r)
		}
	}

	for n, id := range live {
		if claimed[n] {
			continue
		}
		excluded := false
		for _, p := range patterns {
			if matchesExclusion(n, p) {
				excluded = true
				break
			}
		}
		if excluded {
			rep.Excluded = append(rep.Excluded, id)
		} else {
			rep.Undeclared = append(rep.Undeclared, id)
		}
	}

	sort.Strings(rep.Undeclared)
	sort.Strings(rep.Excluded)
	sort.Slice(rep.Matched, func(i, j int) bool { return rep.Matched[i].Label < rep.Matched[j].Label })
	for _, l := range [][]CoverageResource{rep.NoLiveMatch, rep.NotListed, rep.NoID} {
		sort.Slice(l, func(i, j int) bool { return l[i].Label < l[j].Label })
	}
	return rep
}

// underListed reports whether an inventory leaves out a declared ARM ID by
// design, so its absence isn't evidence of a mistake:
//   - a child of a listed resource: Azure inventories list top-level
//     resources and leave out most children (subnets, a database's TDE
//     setting);
//   - a container of listed resources: "az resource list" and Resource
//     Graph's resources table list what's in a resource group, not the
//     group itself.
func underListed(ids []string, live map[string]string) bool {
	for _, n := range ids {
		if !strings.HasPrefix(n, "/") {
			continue
		}
		for p := n; ; {
			i := strings.LastIndex(p, "/")
			if i <= 0 {
				break
			}
			p = p[:i]
			if _, ok := live[p]; ok && strings.Contains(p, "/providers/") {
				return true
			}
		}
		for l := range live {
			if strings.HasPrefix(l, n+"/") {
				return true
			}
		}
	}
	return false
}

// CoverageFromImportFile lists the resources an import file declares, with
// the IDs it holds (fill them first with "resolve program"). Components and
// providers have no cloud resource and are left out.
func CoverageFromImportFile(f *ImportFile) []CoverageResource {
	var out []CoverageResource
	for _, e := range f.Resources {
		if e.Component || strings.HasPrefix(e.Type, "pulumi:providers:") {
			continue
		}
		r := CoverageResource{Label: e.Type + " " + e.Name}
		if e.ID != "" {
			r.IDs = []string{e.ID}
		}
		out = append(out, r)
	}
	return out
}

// CoverageFromStackExport lists the custom resources in "pulumi stack
// export" output, with their ID and, where the provider records one, their
// ARN. Use it after import, when the cloud has assigned IDs the program
// can't know beforehand (most AWS resources).
func CoverageFromStackExport(data []byte) ([]CoverageResource, error) {
	var export struct {
		Deployment struct {
			Resources []struct {
				URN     string                 `json:"urn"`
				Type    string                 `json:"type"`
				Custom  bool                   `json:"custom"`
				ID      string                 `json:"id"`
				Delete  bool                   `json:"delete"`
				Outputs map[string]interface{} `json:"outputs"`
			} `json:"resources"`
		} `json:"deployment"`
	}
	if err := json.Unmarshal(data, &export); err != nil {
		return nil, fmt.Errorf("parsing stack export: %w", err)
	}
	var out []CoverageResource
	for _, r := range export.Deployment.Resources {
		if !r.Custom || r.Delete || strings.HasPrefix(r.Type, "pulumi:providers:") {
			continue
		}
		c := CoverageResource{Label: r.URN}
		if r.ID != "" {
			c.IDs = append(c.IDs, r.ID)
		}
		if arn, ok := r.Outputs["arn"].(string); ok && arn != "" && arn != r.ID {
			c.IDs = append(c.IDs, arn)
		}
		out = append(out, c)
	}
	return out, nil
}
