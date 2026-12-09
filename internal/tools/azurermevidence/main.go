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

// Command azurermevidence maps azurerm resources and fields onto
// azure-native types and input paths, records what azurerm's Read reads and
// how its Update writes, and scores that against write-test ground truth.
//
// By default it writes that measurement (Phase 7a) to docs/azurerm-evidence.
// With --data-out it instead generates data/azure-native-azurerm-fields.json,
// finding the azurerm resources for each type by ARM path; see
// docs/azure-native-azurerm-fields.md.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

func main() {
	checkout := flag.String("azurerm", "", "azurerm checkout (v4.81.0)")
	version := flag.String("azure-native-version", "3.27.0", "azure-native version whose metadata to load")
	fieldData := flag.String("field-data", "data/azure-native-import-diff-fields.json", "write-test field data")
	reportPath := flag.String("report", "", "patch-state import-file --report-json output for the validation fixture")
	pulumiAzure := flag.String("pulumi-azure", "", "pulumi-azure checkout (v6.40.2); its schema.json and bridge-metadata.json name the inputs")
	out := flag.String("out", "docs/azurerm-evidence", "output directory")
	dataOut := flag.String("data-out", "", "generate this azure-native azurerm fields file instead of the measurement")
	source := flag.String("source", "importids/azure/v6/source.json", "azurerm and pulumi-azure version pins, checked against the checkouts")
	typeList := flag.String("types", "", "comma-separated azure-native types to generate")
	typesFrom := flag.String("types-from", "", "generate the types of this azure-native spec fields file")
	check := flag.Bool("check", false, "with --data-out: compare instead of writing")
	flag.Parse()
	var err error
	if *dataOut != "" {
		natives := strings.Split(*typeList, ",")
		if *typesFrom != "" {
			natives, err = specTypes(*typesFrom)
		}
		if err == nil {
			err = runGenerate(*source, *checkout, *pulumiAzure, *version, natives, *dataOut, *check)
		}
	} else {
		err = run(*checkout, *pulumiAzure, *version, *fieldData, *reportPath, *out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// rmFacts is what the analysis found for one azurerm resource.
type rmFacts struct {
	Name         string            `json:"name"`
	Native       string            `json:"native"`
	IDTemplates  map[string]string `json:"idTemplates"`
	NativePath   string            `json:"nativePath"`
	PathMatch    bool              `json:"pathMatch"`
	SDKAPI       []string          `json:"sdkApiVersions"`
	NativeAPI    string            `json:"nativeApiVersion"`
	ReadCalls    []sdkCall         `json:"readCalls"`
	UpdateCalls  []sdkCall         `json:"updateCalls"`
	UpdateStyle  string            `json:"updateStyle"`
	ModelReuse   []string          `json:"modelReuse,omitempty"`
	Schema       []schemaAttr      `json:"schema"`
	readPaths    map[string]string // normalised wire path → position
	writePaths   map[string]string
	knownPaths   map[string]bool
	byLeafSchema map[string][]schemaAttr
}

// fieldRow is one ground-truth field with the azurerm evidence for it.
type fieldRow struct {
	truthField
	Wire        string            `json:"wire"`
	AzurermRead string            `json:"azurermRead"` // reads, never-reads, unmapped
	ReadPos     string            `json:"readPos,omitempty"`
	UpdateWrite bool              `json:"updateWrites"`
	UpdateStyle string            `json:"updateStyle"`
	Resource    string            `json:"azurermResource"`
	ByResource  map[string]string `json:"byResource,omitempty"`
	Default     string            `json:"azurermDefault,omitempty"`
	DiffSupp    string            `json:"azurermDiffSuppress,omitempty"`
	Computed    bool              `json:"azurermComputed,omitempty"`
	SchemaAttr  string            `json:"azurermAttr,omitempty"`
}

func run(checkout, pulumiAzure, version, fieldDataPath, reportPath, outDir string) error {
	if checkout == "" || reportPath == "" || pulumiAzure == "" {
		return fmt.Errorf("--azurerm, --pulumi-azure and --report are required")
	}
	ps, err := loadPulumiSchema(filepath.Join(pulumiAzure, "provider/cmd/pulumi-resource-azure"))
	if err != nil {
		return err
	}
	md, err := azurenative.NewLoader().Load(version)
	if err != nil {
		return err
	}
	indexWireNames(md)
	a, err := load(checkout, networkPkg, webPkg, rgPkg)
	if err != nil {
		return err
	}
	var facts []*rmFacts
	for _, r := range rmResources {
		f, err := analyse(a, md, r)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Name, err)
		}
		facts = append(facts, f)
	}
	truth, err := loadTruth(fieldDataPath, reportPath)
	if err != nil {
		return err
	}
	var rows []fieldRow
	for _, t := range truth {
		rows = append(rows, classify(md, facts, t))
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(outDir+"/resources.json", facts); err != nil {
		return err
	}
	if err := writeJSON(outDir+"/fields.json", rows); err != nil {
		return err
	}
	if err := os.WriteFile(outDir+"/tables.md", []byte(tables(facts, rows)), 0o644); err != nil {
		return err
	}
	var states []*stateResource
	for _, r := range rmResources {
		s, err := importState(a, md, ps, r)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Name, err)
		}
		states = append(states, s)
	}
	var cov []coverageRow
	for _, row := range rows {
		c := coverage(states, md, row.truthField)
		if c.Status == "not-recorded" && row.AzurermRead == "unmapped" {
			c.Status = "unknown-to-azurerm"
		}
		cov = append(cov, coverageRow{truthField: row.truthField, Status: c.Status, Attrs: c.Attrs})
	}
	if err := writeJSON(outDir+"/import-state.json", states); err != nil {
		return err
	}
	if err := writeJSON(outDir+"/import-state-fields.json", cov); err != nil {
		return err
	}
	return os.WriteFile(outDir+"/import-state.md", []byte(stateTables(states, cov)), 0o644)
}

func analyse(a *analyzer, md *azurenative.Metadata, r rmResource) (*rmFacts, error) {
	read, err := a.closure(r.Package, r.Read)
	if err != nil {
		return nil, err
	}
	update, err := a.closure(r.Package, r.Update)
	if err != nil {
		return nil, err
	}
	schema, err := a.closure(r.Package, r.Schema)
	if err != nil {
		return nil, err
	}
	f := &rmFacts{
		Name: r.Name, Native: r.Native, IDTemplates: a.idTemplates(read),
		ReadCalls: a.sdkCalls(read), UpdateCalls: a.sdkCalls(update),
		Schema:    a.schemaAttrs(schema),
		readPaths: map[string]string{}, writePaths: map[string]string{}, knownPaths: map[string]bool{},
		byLeafSchema: map[string][]schemaAttr{},
	}
	res := md.Resource(r.Native)
	if res == nil {
		return nil, fmt.Errorf("azure-native type %s not in metadata", r.Native)
	}
	f.NativePath, f.NativeAPI = res.Path, res.APIVersion
	for _, tmpl := range f.IDTemplates {
		if normTemplate(tmpl) == normTemplate(res.Path) {
			f.PathMatch = true
		}
	}
	readUses := fieldUses(read, a.fset)
	writeUses := fieldUses(update, a.fset)
	for _, m := range r.Models {
		root, err := a.sdkType(m.Type)
		if err != nil {
			return nil, err
		}
		f.SDKAPI = append(f.SDKAPI, m.Type)
		for key, paths := range modelPaths(root, m.Prefix) {
			for _, p := range paths {
				f.knownPaths[p] = true
				if pos, ok := readUses[key]; ok {
					f.readPaths[p] = pos
				}
				if pos, ok := writeUses[key]; ok {
					f.writePaths[p] = pos
				}
			}
		}
	}
	var own []string
	for _, m := range r.Models {
		own = append(own, m.Type[:strings.LastIndex(m.Type, ".")])
	}
	// Update usually ends by calling Read; only code Read does not reach
	// can build the update body.
	inRead := map[*ast.FuncDecl]bool{}
	for _, fd := range read {
		inRead[fd.decl] = true
	}
	var updateOnly []fnDecl
	for _, fd := range update {
		if !inRead[fd.decl] {
			updateOnly = append(updateOnly, fd)
		}
	}
	f.ModelReuse = a.modelReuse(updateOnly, own)
	f.UpdateStyle = updateStyle(f.UpdateCalls, own, len(f.ModelReuse) > 0)
	for _, s := range f.Schema {
		k := leafKey(s.Name)
		f.byLeafSchema[k] = append(f.byLeafSchema[k], s)
	}
	return f, nil
}

// updateStyle classifies an Update from the SDK calls it makes on the
// resource's own clients and whether it reuses a GET response's model
// whole (model := *existing.Model, or *existing.Model.Properties) as the
// body. A GET whose fields are copied one by one into a new body is a fresh
// PUT that merges those fields.
func updateStyle(calls []sdkCall, ownPkgs []string, reuse bool) string {
	var get, put, patch bool
	for _, c := range calls {
		own := false
		for _, p := range ownPkgs {
			if strings.HasPrefix(c.Client, p+".") {
				own = true
			}
		}
		if !own {
			continue
		}
		switch c.Verb {
		case "GET":
			get = true
		case "PUT":
			put = true
		case "PATCH":
			patch = true
		}
	}
	switch {
	case put && reuse:
		return "read-modify-write"
	case put && get:
		return "fresh-put+merge"
	case put:
		return "fresh-put"
	case patch:
		return "patch"
	}
	return "none"
}

// leafKey normalises a name for matching an azurerm attribute to an ARM
// property: lower-case, no underscores, and without an "enabled" suffix or
// "is"/"enable" prefix.
func leafKey(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "_", ""))
	s = strings.TrimSuffix(s, "enabled")
	s = strings.TrimPrefix(s, "enable")
	s = strings.TrimPrefix(s, "is")
	return s
}

func classify(md *azurenative.Metadata, facts []*rmFacts, t truthField) fieldRow {
	row := fieldRow{truthField: t, AzurermRead: "unmapped"}
	res := md.Resource(t.Type)
	wire, ok := wirePath(md, res, t.Path)
	if !ok {
		return row
	}
	row.Wire = wire
	n := normWire(wire)
	for _, f := range facts {
		if f.Native != t.Type {
			continue
		}
		state, pos := "", ""
		if p, ok := f.readPaths[n]; ok {
			state, pos = "reads", p
		} else if p := readsUnder(f.readPaths, n); p != "" {
			state, pos = "reads", f.readPaths[p]
		} else if f.knownPaths[n] {
			state = "never-reads"
		}
		if state == "" {
			continue
		}
		if row.ByResource == nil {
			row.ByResource = map[string]string{}
		}
		row.ByResource[f.Name] = state
		// The first azurerm resource that maps the field wins, unless a
		// later one reads it; for web types the Windows resource comes
		// first, as the fixtures are Windows.
		if row.Resource == "" || (row.AzurermRead != "reads" && state == "reads") {
			row.AzurermRead, row.ReadPos, row.Resource, row.UpdateStyle = state, pos, f.Name, f.UpdateStyle
			_, row.UpdateWrite = f.writePaths[n]
			leaf := n[strings.LastIndex(n, ".")+1:]
			if ss := f.byLeafSchema[leafKey(leaf)]; len(ss) > 0 {
				row.SchemaAttr, row.Default, row.DiffSupp, row.Computed = ss[0].Name, ss[0].Default, ss[0].DiffSuppressFunc, ss[0].Computed
			}
		}
	}
	return row
}

func readsUnder(paths map[string]string, n string) string {
	var hits []string
	for p := range paths {
		if strings.HasPrefix(p, n+".") {
			hits = append(hits, p)
		}
	}
	sort.Strings(hits)
	if len(hits) == 0 {
		return ""
	}
	return hits[0]
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
