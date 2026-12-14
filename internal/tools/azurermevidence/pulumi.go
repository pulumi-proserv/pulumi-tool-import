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

package main

import (
	"path/filepath"
	"strings"
	"unicode"
)

type pulumiProp struct {
	Ref   string      `json:"$ref"`
	Type  string      `json:"type"`
	Items *pulumiProp `json:"items"`
}

// pulumiSchema is the part of pulumi-azure's schema.json and
// bridge-metadata.json needed to name inputs.
type pulumiSchema struct {
	Resources map[string]struct {
		InputProperties map[string]*pulumiProp `json:"inputProperties"`
	} `json:"resources"`
	Types map[string]struct {
		Properties map[string]*pulumiProp `json:"properties"`
	} `json:"types"`
	// renames: type or resource token → Pulumi name → TF name.
	renames map[string]map[string]string
	// tokens: azurerm resource name → pulumi-azure type token.
	tokens map[string]string
}

func loadPulumiSchema(dir string) (*pulumiSchema, error) {
	var s pulumiSchema
	if err := readJSONFile(filepath.Join(dir, "schema.json"), &s); err != nil {
		return nil, err
	}
	var meta struct {
		Renames struct {
			RenamedProperties map[string]map[string]string `json:"renamedProperties"`
		} `json:"renames"`
		AutoAliasing struct {
			Resources map[string]struct {
				Current string `json:"current"`
			} `json:"resources"`
		} `json:"auto-aliasing"`
	}
	if err := readJSONFile(filepath.Join(dir, "bridge-metadata.json"), &meta); err != nil {
		return nil, err
	}
	s.renames = meta.Renames.RenamedProperties
	s.tokens = map[string]string{}
	for tf, r := range meta.AutoAliasing.Resources {
		s.tokens[tf] = r.Current
	}
	return &s, nil
}

// inputs maps each TF attribute path under a resource's inputs to its
// Pulumi input path. Nested blocks are walked through their types; a
// MaxItems=1 block is an object in Pulumi and a list in TF, and both use
// the same dotted path here.
func (s *pulumiSchema) inputs(token string) map[string]string {
	out := map[string]string{}
	r, ok := s.Resources[token]
	if !ok {
		return out
	}
	var walk func(owner string, props map[string]*pulumiProp, tfPrefix, puPrefix string, depth int)
	walk = func(owner string, props map[string]*pulumiProp, tfPrefix, puPrefix string, depth int) {
		if depth > 8 {
			return
		}
		for name, p := range props {
			tf, ok := s.renames[owner][name]
			if !ok {
				tf = snake(name)
			}
			tfPath, puPath := join(tfPrefix, tf), join(puPrefix, name)
			out[tfPath] = puPath
			ref := p.Ref
			if p.Items != nil {
				ref = p.Items.Ref
			}
			if strings.HasPrefix(ref, "#/types/") {
				t := strings.TrimPrefix(ref, "#/types/")
				walk(t, s.Types[t].Properties, tfPath, puPath, depth+1)
			}
		}
	}
	walk(token, r.InputProperties, "", "", 0)
	return out
}

func snake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
