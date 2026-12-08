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
	"strconv"
	"strings"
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
// inputs and the program. run names the run in each note.
//
//   - Changed or removed: omit_changes.
//   - Unchanged, and the metadata has a default that differs from it:
//     omit_safe. Azure kept a non-default value, so it is not resetting the
//     field.
//   - Unchanged otherwise (equal to the default, or no default known):
//     omit_keeps with that value. A reset to an unknown default would look
//     the same, so the run is evidence for this value only.
//   - Absent before the run: inconclusive.
func ClassifyOmissions(meta *Metadata, typ string, candidates []string, before, after map[string]interface{},
	run string,
) OmissionResult {
	res := OmissionResult{Entries: map[string]FieldEntry{}, Inconclusive: map[string]string{}}
	r := meta.Resource(typ)
	if r != nil {
		res.APIVersion = r.APIVersion
	}
	add := func(path string, e FieldEntry) {
		key := wildcardPath(path)
		if cur, ok := res.Entries[key]; ok {
			e = combineEntries(cur, e)
		}
		res.Entries[key] = e
	}
	for _, path := range candidates {
		bv, ok := getPath(before, path)
		if !ok {
			res.Inconclusive[path] = "absent before the run"
			continue
		}
		av, aok := getPath(after, path)
		switch {
		case !aok:
			add(path, FieldEntry{Category: CategoryOmitChanges, Evidence: "write-test",
				Note: fmt.Sprintf("%s: %s before, absent after omission", run, compact(bv))})
		case !equal(av, bv):
			add(path, FieldEntry{Category: CategoryOmitChanges, Evidence: "write-test",
				Note: fmt.Sprintf("%s: %s before, %s after omission", run, compact(bv), compact(av))})
		default:
			prop := meta.propertyAt(r, path)
			switch {
			case prop != nil && prop.Default != nil && !equal(bv, prop.Default):
				add(path, FieldEntry{Category: CategoryOmitSafe, Evidence: "write-test",
					Note: fmt.Sprintf("%s: unchanged after omission; %s is not the schema default", run, plain(bv))})
			case prop != nil && prop.Default != nil:
				add(path, FieldEntry{Category: CategoryOmitKeeps, Evidence: "write-test",
					Values: []interface{}{bv}, Note: run + ": unchanged after omission; equals the schema default"})
			default:
				add(path, FieldEntry{Category: CategoryOmitKeeps, Evidence: "write-test",
					Values: []interface{}{bv}, Note: run + ": unchanged after omission; no schema default to compare"})
			}
		}
	}
	return res
}

// combineEntries merges two results for one [] path, from different
// elements. Any change wins; kept values add up; omit_safe holds only if
// both elements were omit_safe.
func combineEntries(a, b FieldEntry) FieldEntry {
	rank := map[string]int{CategoryOmitSafe: 0, CategoryOmitKeeps: 1, CategoryOmitChanges: 2}
	if rank[b.Category] > rank[a.Category] {
		a, b = b, a
	}
	out := a
	if a.Note != b.Note {
		out.Note = a.Note + "; " + b.Note
	}
	switch out.Category {
	case CategoryOmitChanges:
		out.Values = nil
	case CategoryOmitKeeps:
		out.Values = append([]interface{}{}, a.Values...)
		for _, v := range b.Values {
			if !containsValue(out.Values, v, nil) {
				out.Values = append(out.Values, v)
			}
		}
	}
	return out
}

// plain formats a value for a note: strings bare, everything else as JSON.
func plain(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return compact(v)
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
	for _, st := range parsePath(path) {
		mm, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		if cur, ok = mm[st.key]; !ok {
			return nil, false
		}
		if st.sel == "" {
			continue
		}
		if cur, ok = element(cur, st.sel); !ok {
			return nil, false
		}
	}
	return cur, true
}

// element picks an array element by a compare selector: "name=a", "id=…"
// or a position.
func element(v interface{}, sel string) (interface{}, bool) {
	arr, ok := v.([]interface{})
	if !ok {
		return nil, false
	}
	if key, want, isKey := strings.Cut(sel, "="); isKey {
		for _, e := range arr {
			if elementValue(e, key) == want {
				return e, true
			}
		}
		return nil, false
	}
	i, err := strconv.Atoi(sel)
	if err != nil || i < 0 || i >= len(arr) {
		return nil, false
	}
	return arr[i], true
}

func compact(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}
