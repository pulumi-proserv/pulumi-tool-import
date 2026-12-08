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

package azurenative

import (
	"encoding/json"
	"fmt"
)

// OmissionResult is a write test's verdict per candidate field.
type OmissionResult struct {
	// APIVersion is the type's API version in the metadata the run used;
	// the entries belong under it in the field data's apiVersions.
	APIVersion string
	// Entries are field data entries with evidence "write-test".
	Entries map[string]FieldEntry
	// Inconclusive names candidates the run cannot classify, and why.
	Inconclusive map[string]string
}

// ClassifyOmissions turns one write-test run into field data. before and
// after are the resource's outputs (what Azure returned from GET) after
// import and after "pulumi up" with the candidate fields omitted from state
// inputs and the program. A field Azure kept is omit_safe; one it changed
// or removed is omit_changes. A field whose value before equals the schema
// default is inconclusive: a PUT that reset it would look the same, so the
// fixture must set a non-default value. run names the run in each note.
func ClassifyOmissions(meta *Metadata, typ string, candidates []string, before, after map[string]interface{},
	run string,
) OmissionResult {
	res := OmissionResult{Entries: map[string]FieldEntry{}, Inconclusive: map[string]string{}}
	r := meta.Resource(typ)
	if r != nil {
		res.APIVersion = r.APIVersion
	}
	for _, path := range candidates {
		bv, ok := getPath(before, path)
		if !ok {
			res.Inconclusive[path] = "absent before the run"
			continue
		}
		if prop := meta.propertyAt(r, path); prop != nil && prop.Default != nil && equal(bv, prop.Default) {
			res.Inconclusive[path] = "value before equals the schema default; a reset would look unchanged"
			continue
		}
		av, aok := getPath(after, path)
		switch {
		case aok && equal(av, bv):
			res.Entries[path] = FieldEntry{Category: CategoryOmitSafe, Evidence: "write-test",
				Note: run + ": unchanged after omission"}
		case aok:
			res.Entries[path] = FieldEntry{Category: CategoryOmitChanges, Evidence: "write-test",
				Note: fmt.Sprintf("%s: %s before, %s after omission", run, compact(bv), compact(av))}
		default:
			res.Entries[path] = FieldEntry{Category: CategoryOmitChanges, Evidence: "write-test",
				Note: fmt.Sprintf("%s: %s before, absent after omission", run, compact(bv))}
		}
	}
	return res
}

// propertyAt returns the input property at a dotted SDK path, or nil.
func (m *Metadata) propertyAt(r *Resource, path string) *Property {
	if r == nil {
		return nil
	}
	props := r.InputProperties()
	var prop *Property
	for i, k := range splitPath(path) {
		if i > 0 {
			if prop == nil || prop.Ref == "" {
				return nil
			}
			props = m.ResolveRef(prop.Ref).SDKProperties()
		}
		prop = props[k]
	}
	return prop
}

func getPath(m map[string]interface{}, path string) (interface{}, bool) {
	var cur interface{} = m
	for _, k := range splitPath(path) {
		mm, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		if cur, ok = mm[k]; !ok {
			return nil, false
		}
	}
	return cur, true
}

func compact(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
