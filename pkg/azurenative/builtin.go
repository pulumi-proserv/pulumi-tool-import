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
	"fmt"
	"strings"
)

// BuiltinFieldData returns the compiled-in write-test field data. Callers
// must not modify it.
func BuiltinFieldData() *FieldData { return builtinFieldData }

// BuiltinSpecFields returns the compiled-in REST API spec classes.
func BuiltinSpecFields() *SpecFields { return builtinSpecFields }

// BuiltinAzurermFields returns the compiled-in azurerm import data.
func BuiltinAzurermFields() *AzurermFields { return builtinAzurermFields }

// MergeOmissions returns f with one write-test result for typ folded in.
// Evidence recorded for another API version is replaced. A result entry is
// combined with an entry of the same evidence the way one run combines its
// own: omit_changes wins over omit_keeps, which wins over omit_safe, and
// omit_keeps values are joined. Entries with other evidence (reviewed by
// hand, an absent_means default, an azure-implicit rule) are kept. f is not
// modified.
func (f *FieldData) MergeOmissions(typ string, r OmissionResult) (*FieldData, error) {
	if r.APIVersion == "" {
		return nil, fmt.Errorf("%s: the result has no API version", typ)
	}
	out := &FieldData{Provider: Package, APIVersions: map[string]string{}, Fields: map[string]map[string]FieldEntry{}}
	if f != nil {
		out.EvidenceSources = f.EvidenceSources
		for t, v := range f.APIVersions {
			out.APIVersions[t] = v
		}
		for t, entries := range f.Fields {
			out.Fields[t] = map[string]FieldEntry{}
			for p, e := range entries {
				out.Fields[t][p] = e
			}
		}
	}
	if out.APIVersions[typ] != r.APIVersion {
		delete(out.Fields, typ)
		out.APIVersions[typ] = r.APIVersion
	}
	if out.Fields[typ] == nil {
		out.Fields[typ] = map[string]FieldEntry{}
	}
	for path, e := range r.Entries {
		p := wildcardPath(path) // results from before keys used [] name elements by position or name
		cur, ok := out.Fields[typ][p]
		switch {
		case !ok:
			out.Fields[typ][p] = e
		case cur.Evidence == e.Evidence:
			if strings.Contains(cur.Note, e.Note) {
				e.Note = cur.Note // this run was merged before
			}
			out.Fields[typ][p] = combineEntries(cur, e)
		}
	}
	return out, nil
}
