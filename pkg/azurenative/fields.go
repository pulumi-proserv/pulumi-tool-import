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
	"os"
	"strings"
)

// Field categories in data/azure-native-import-diff-fields.json.
const (
	// CategoryOmitSafe: an import-only field the program may omit; a PUT
	// without it leaves Azure unchanged. Dropped from state inputs.
	CategoryOmitSafe = "omit_safe"
	// CategoryOmitChanges: omitting the field changes Azure. Always reported.
	CategoryOmitChanges = "omit_changes"
	// CategoryOmitKeeps: a PUT without the field left each of Values
	// unchanged. Dropped from state inputs only when the imported value is
	// one of them; any other value is untested and reported.
	CategoryOmitKeeps = "omit_keeps"
	// CategoryAbsentMeans: Azure leaves the field out of GET responses when
	// it holds Value, so a program setting Value is added to state.
	CategoryAbsentMeans = "absent_means"
)

// FieldData is the azure-native field data file. Evidence is about the
// Azure service at one API version, not about an azure-native release, so
// each type's entries apply only where the provider uses that type's
// APIVersions entry.
type FieldData struct {
	Provider    string                           `json:"provider"`
	APIVersions map[string]string                `json:"apiVersions"`
	Fields      map[string]map[string]FieldEntry `json:"fields"`
	// EvidenceSources describes each evidence name entries cite, for
	// reviewers.
	EvidenceSources map[string]string `json:"evidence,omitempty"`
	// Versions is the retired provider-version range; it is rejected.
	Versions string `json:"versions,omitempty"`
}

// FieldEntry classifies one field of one resource type. Path is dotted,
// relative to the resource's inputs.
type FieldEntry struct {
	Category string      `json:"category"`
	Evidence string      `json:"evidence"`
	Value    interface{} `json:"value,omitempty"`
	// Values are the values an omit_keeps write test saw kept.
	Values []interface{} `json:"values,omitempty"`
	// Match, for omit_keeps object values, names the subfields compared
	// with Values; the others are free text Azure sets (a description).
	Match []string `json:"match,omitempty"`
	Note  string   `json:"note,omitempty"`
}

// LoadFieldData reads and validates a field data file.
func LoadFieldData(path string) (*FieldData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseFieldData(data)
}

// ParseFieldData parses and validates field data.
func ParseFieldData(data []byte) (*FieldData, error) {
	var f FieldData
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parsing azure-native field data: %w", err)
	}
	if f.Provider != "azure-native" {
		return nil, fmt.Errorf("field data is for provider %q, not azure-native", f.Provider)
	}
	if f.Versions != "" {
		return nil, fmt.Errorf("field data \"versions\" is retired; scope each type with \"apiVersions\" instead")
	}
	for typ, fields := range f.Fields {
		if f.APIVersions[typ] == "" {
			return nil, fmt.Errorf("%s: no apiVersions entry; evidence must name the API version it was gathered at", typ)
		}
		for path, e := range fields {
			if path != wildcardPath(path) {
				return nil, fmt.Errorf("%s %s: name array elements with [], as in %s", typ, path, wildcardPath(path))
			}
			if len(e.Match) > 0 {
				if e.Category != CategoryOmitKeeps {
					return nil, fmt.Errorf("%s %s: match applies only to %s", typ, path, CategoryOmitKeeps)
				}
				for _, v := range e.Values {
					obj, ok := v.(map[string]interface{})
					for _, k := range e.Match {
						if _, has := obj[k]; !ok || !has {
							return nil, fmt.Errorf("%s %s: match key %q is not in every value", typ, path, k)
						}
					}
				}
			}
			switch e.Category {
			case CategoryOmitSafe, CategoryOmitChanges:
			case CategoryOmitKeeps:
				if len(e.Values) == 0 {
					return nil, fmt.Errorf("%s %s: %s needs values", typ, path, e.Category)
				}
			case CategoryAbsentMeans:
				if e.Value == nil {
					return nil, fmt.Errorf("%s %s: %s needs a value", typ, path, e.Category)
				}
			default:
				return nil, fmt.Errorf("%s %s: unknown category %q", typ, path, e.Category)
			}
			if e.Evidence == "" {
				return nil, fmt.Errorf("%s %s: evidence is required", typ, path)
			}
		}
	}
	return &f, nil
}

// APIVersion returns the API version a type's entries were gathered at.
func (f *FieldData) APIVersion(typ string) string {
	if f == nil {
		return ""
	}
	return f.APIVersions[typ]
}

// Lookup finds the entry for a type at an API version and a dotted path.
// Entries for another API version never match. A path through array
// elements ("subnets[name=a].x") also matches the entry for every element
// ("subnets[].x").
func (f *FieldData) Lookup(typ, apiVersion, path string) (FieldEntry, bool) {
	if f == nil || f.APIVersions[typ] != apiVersion {
		return FieldEntry{}, false
	}
	if e, ok := f.Fields[typ][path]; ok {
		return e, true
	}
	e, ok := f.Fields[typ][wildcardPath(path)]
	return e, ok
}

func wildcardPath(path string) string {
	steps := parsePath(path)
	parts := make([]string, len(steps))
	for i, st := range steps {
		parts[i] = st.key
		if st.sel != "" {
			parts[i] += "[]"
		}
	}
	return strings.Join(parts, ".")
}

// splitPath returns the keys of a dotted path, dropping array selectors:
// "subnets[name=a].x" → ["subnets", "x"].
func splitPath(path string) []string {
	steps := parsePath(path)
	keys := make([]string, len(steps))
	for i, st := range steps {
		keys[i] = st.key
	}
	return keys
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// pathStep is one segment of a correction path: a key, and for an array
// element its selector ("name=a", "id=…", "0", or "*" for "[]") without
// brackets.
type pathStep struct{ key, sel string }

// parsePath splits "a.b[name=x].c" into steps. Selector values may contain
// dots (ARM IDs do) but never brackets; elementKey falls back to positions
// for such values.
func parsePath(path string) []pathStep {
	var steps []pathStep
	for len(path) > 0 {
		end := strings.IndexAny(path, ".[")
		if end < 0 {
			steps = append(steps, pathStep{key: path})
			break
		}
		st := pathStep{key: path[:end]}
		path = path[end:]
		if path[0] == '[' {
			closeIdx := strings.IndexByte(path, ']')
			if closeIdx < 0 {
				st.sel, path = path[1:], ""
			} else {
				st.sel, path = path[1:closeIdx], path[closeIdx+1:]
			}
			if st.sel == "" {
				st.sel = "*" // "[]": every element
			}
		}
		steps = append(steps, st)
		path = strings.TrimPrefix(path, ".")
	}
	return steps
}
