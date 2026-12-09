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
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

// Outcome is what a write test saw when the field was left out of an
// update.
type Outcome string

const (
	Changed   Outcome = "changed Azure"
	NoChange  Outcome = "no change"
	NotTested Outcome = "not tested"
)

// truthField is one import-only azure-native field with its ground truth.
type truthField struct {
	Type    string  `json:"type"`
	Path    string  `json:"path"` // generic: [] for elements
	Outcome Outcome `json:"outcome"`
	Label   string  `json:"label"`  // category or reason it came with
	Source  string  `json:"source"` // field-data, report or fixture-2
	InVal   bool    `json:"inValidation"`
}

type fieldData struct {
	Fields map[string]map[string]struct {
		Category string `json:"category"`
		Evidence string `json:"evidence"`
	} `json:"fields"`
}

type report struct {
	Resources []struct {
		Type  string
		Drops []struct {
			Path   string
			Reason string
		}
		Differences []struct {
			Path string
			Why  string
		}
	}
}

func outcomeOf(category string) (Outcome, bool) {
	switch category {
	case "omit_changes":
		return Changed, true
	case "omit_keeps", "omit_safe":
		return NoChange, true
	case "absent_means":
		return "", false // a group-1 add, not an omission
	}
	return NotTested, true
}

var keepTypes = map[string]bool{}

func init() {
	for _, r := range rmResources {
		keepTypes[r.Native] = true
	}
}

// loadTruth joins the write-test field data with the validation fixture's
// patch-state report. Field data wins where both have a field. Tags come
// from fixture 2, where omitting them removed the portal's hidden-link tag.
func loadTruth(fieldDataPath, reportPath string) ([]truthField, error) {
	var fd fieldData
	if fieldDataPath == "" {
		// The built-in write-test data, read in this tool's shape.
		b, err := json.Marshal(azurenative.BuiltinFieldData())
		if err == nil {
			err = json.Unmarshal(b, &fd)
		}
		if err != nil {
			return nil, err
		}
	} else if err := readJSONFile(fieldDataPath, &fd); err != nil {
		return nil, err
	}
	var rep report
	if err := readJSONFile(reportPath, &rep); err != nil {
		return nil, err
	}
	byKey := map[string]*truthField{}
	var order []string
	put := func(t truthField) *truthField {
		k := t.Type + " " + t.Path
		if old, ok := byKey[k]; ok {
			return old
		}
		byKey[k] = &t
		order = append(order, k)
		return byKey[k]
	}
	for typ, fields := range fd.Fields {
		if !keepTypes[typ] {
			continue
		}
		for path, e := range fields {
			o, ok := outcomeOf(e.Category)
			if !ok {
				continue
			}
			put(truthField{Type: typ, Path: genericPath(path), Outcome: o, Label: e.Category, Source: "field-data"})
		}
	}
	for _, r := range rep.Resources {
		for _, d := range r.Drops {
			t := put(truthField{Type: r.Type, Path: genericPath(d.Path), Outcome: NotTested, Label: d.Reason, Source: "report"})
			t.InVal = true
		}
		for _, d := range r.Differences {
			o, label := NotTested, whyLabel(d.Why)
			if label == "map replaced as whole" || label == "omitting changes Azure" {
				o = Changed
			}
			t := put(truthField{Type: r.Type, Path: genericPath(d.Path), Outcome: o, Label: label, Source: "report"})
			t.InVal = true
		}
	}
	// Fixture 2 (#140): tags sent as a whole map removed the hidden-link
	// tag on the web app.
	for _, typ := range []string{"azure-native:web:WebApp", "azure-native:web:WebAppSlot"} {
		t := put(truthField{Type: typ, Path: "tags", Outcome: Changed, Label: "map replaced as whole", Source: "fixture-2"})
		if t.Outcome != Changed {
			t.Outcome, t.Label = Changed, "map replaced as whole"
		}
	}
	out := make([]truthField, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

var specRef = regexp.MustCompile(`\s*\(.*$`)

func whyLabel(why string) string {
	switch {
	case strings.HasPrefix(why, "create-only"):
		return "create_only"
	case strings.HasPrefix(why, "map replaced"):
		return "map replaced as whole"
	case strings.HasPrefix(why, "omitting changes Azure"):
		return "omitting changes Azure"
	case strings.HasPrefix(why, "unverified"):
		return "unverified"
	}
	return specRef.ReplaceAllString(why, "")
}

func readJSONFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
