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

// Spec field classes in data/azure-native-spec-fields.json, generated from
// the Azure REST API specs by internal/tools/azurenativespec.
const (
	// SpecReadOnly: readOnly, or x-ms-mutability without create or update.
	// Azure ignores it in a PUT body, so omitting it changes nothing.
	SpecReadOnly = "read_only"
	// SpecCreateOnly: x-ms-mutability has create but not update. Azure cannot
	// change it after creation.
	SpecCreateOnly = "create_only"
)

// SpecFields classifies body properties of each resource type's PUT
// operation, at the API version azure-native used for it.
type SpecFields struct {
	Provider        string                   `json:"provider"`
	ProviderVersion string                   `json:"providerVersion"`
	Specs           SpecSource               `json:"specs"`
	Resources       map[string]*SpecResource `json:"resources"`
	// Unresolved names types whose PUT operation was not found, and why.
	Unresolved map[string]string `json:"unresolved,omitempty"`
}

// SpecSource is the specs revision the data came from.
type SpecSource struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
}

// SpecResource is one type's classified fields. Paths are dotted SDK paths
// relative to the resource's inputs, as in the field data file.
type SpecResource struct {
	APIVersion  string            `json:"apiVersion"`
	File        string            `json:"file"`
	OperationID string            `json:"operationId"`
	Fields      map[string]string `json:"fields"`
}

// SpecField is a Lookup result: the classified path (the field itself or an
// ancestor) and its class.
type SpecField struct {
	Path     string
	Category string
	// Source is the spec file and operation, for reports.
	Source string
}

// LoadSpecFields reads and validates a spec fields file.
func LoadSpecFields(path string) (*SpecFields, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseSpecFields(data)
}

// ParseSpecFields parses and validates spec fields.
func ParseSpecFields(data []byte) (*SpecFields, error) {
	var s SpecFields
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parsing azure-native spec fields: %w", err)
	}
	if s.Provider != Package {
		return nil, fmt.Errorf("spec fields are for provider %q, not %s", s.Provider, Package)
	}
	for typ, r := range s.Resources {
		if r == nil || r.APIVersion == "" {
			return nil, fmt.Errorf("spec fields %s: apiVersion is required", typ)
		}
		for path, c := range r.Fields {
			if c != SpecReadOnly && c != SpecCreateOnly {
				return nil, fmt.Errorf("spec fields %s %s: unknown class %q", typ, path, c)
			}
		}
	}
	return &s, nil
}

// Lookup classifies a dotted path of a type, when the data was generated for
// apiVersion. A classified ancestor covers its descendants.
func (s *SpecFields) Lookup(typ, apiVersion, path string) (SpecField, bool) {
	if s == nil {
		return SpecField{}, false
	}
	r := s.Resources[typ]
	if r == nil || r.APIVersion != apiVersion {
		return SpecField{}, false
	}
	// Entries name array elements "x[]": try each prefix of the path, with
	// every element step before the last written that way.
	steps := parsePath(path)
	parts := make([]string, 0, len(steps))
	for i, st := range steps {
		p := strings.Join(append(parts, st.key), ".")
		if c, ok := r.Fields[p]; ok {
			return SpecField{Path: p, Category: c, Source: r.File + "#" + r.OperationID}, true
		}
		key := st.key
		if st.sel != "" && i < len(steps)-1 {
			key += "[]"
		}
		parts = append(parts, key)
	}
	return SpecField{}, false
}
