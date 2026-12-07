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

	"github.com/blang/semver/v4"
)

// Field categories in data/azure-native-import-diff-fields.json.
const (
	// CategoryOmitSafe: an import-only field the program may omit; a PUT
	// without it leaves Azure unchanged. Dropped from state inputs.
	CategoryOmitSafe = "omit_safe"
	// CategoryOmitChanges: omitting the field changes Azure. Always reported.
	CategoryOmitChanges = "omit_changes"
	// CategoryAbsentMeans: Azure leaves the field out of GET responses when
	// it holds Value, so a program setting Value is added to state.
	CategoryAbsentMeans = "absent_means"
)

// FieldData is the azure-native field data file.
type FieldData struct {
	Provider string                           `json:"provider"`
	Versions string                           `json:"versions"`
	Fields   map[string]map[string]FieldEntry `json:"fields"`

	versionRange semver.Range
}

// FieldEntry classifies one field of one resource type. Path is dotted,
// relative to the resource's inputs.
type FieldEntry struct {
	Category string      `json:"category"`
	Evidence string      `json:"evidence"`
	Value    interface{} `json:"value,omitempty"`
	Note     string      `json:"note,omitempty"`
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
		r, err := semver.ParseRange(f.Versions)
		if err != nil {
			return nil, fmt.Errorf("field data versions %q: %w", f.Versions, err)
		}
		f.versionRange = r
	}
	for typ, fields := range f.Fields {
		for path, e := range fields {
			switch e.Category {
			case CategoryOmitSafe, CategoryOmitChanges:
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

// AppliesTo reports whether the data covers provider version v. Data with
// no range applies to every version.
func (f *FieldData) AppliesTo(v string) bool {
	if f == nil {
		return false
	}
	if f.versionRange == nil {
		return true
	}
	sv, err := semver.ParseTolerant(v)
	if err != nil {
		return false
	}
	return f.versionRange(sv)
}

// Lookup returns the entry for a type and dotted path.
func (f *FieldData) Lookup(typ, path string) (FieldEntry, bool) {
	if f == nil {
		return FieldEntry{}, false
	}
	e, ok := f.Fields[typ][path]
	return e, ok
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func splitPath(path string) []string { return strings.Split(path, ".") }
