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

// Command fielddata maintains the compiled-in field data:
//
//	fielddata convert --kind <kind> --from data.json   replace a data set
//	fielddata merge --from results.json [--from ...]   merge write-test results
//	                                                   into the azure-native data
//	fielddata export --kind <kind>                     print a data set as JSON
//
// Kinds: aws, azure, azure-arm-ids, azure-native, azure-native-spec,
// azure-native-azurerm.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/internal/fielddata"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	kind := fs.String("kind", "", "data set: "+strings.Join(fielddata.Names(), ", "))
	root := fs.String("root", ".", "repository root")
	var from multi
	fs.Var(&from, "from", "JSON file (merge: repeatable)")
	_ = fs.Parse(os.Args[2:])
	var err error
	switch os.Args[1] {
	case "convert":
		err = convert(*root, *kind, from)
	case "merge":
		err = merge(*root, from)
	case "export":
		err = export(*kind)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fielddata:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: fielddata convert|merge|export [flags]")
	os.Exit(2)
}

func convert(root, kind string, from []string) error {
	k, ok := fielddata.Kinds[kind]
	if !ok || len(from) != 1 {
		return fmt.Errorf("convert needs --kind (%s) and one --from", strings.Join(fielddata.Names(), ", "))
	}
	data, err := os.ReadFile(from[0])
	if err != nil {
		return err
	}
	return k.WriteJSON(root, data, false)
}

// writeResult is the part of a write-test fixture result file
// (test/e2e/azure_native_write_test.go) that becomes field data.
type writeResult struct {
	Fixture   string
	Resources []struct {
		Type   string
		Result azurenative.OmissionResult
	}
}

// merge folds write-test fixture results into the azure-native field data.
func merge(root string, from []string) error {
	if len(from) == 0 {
		return fmt.Errorf("merge needs at least one --from")
	}
	merged := azurenative.BuiltinFieldData()
	for _, path := range from {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var r writeResult
		if err := json.Unmarshal(data, &r); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if len(r.Resources) == 0 {
			return fmt.Errorf("%s: no write-test resources; is it a fixture result file?", path)
		}
		for _, res := range r.Resources {
			if merged, err = merged.MergeOmissions(res.Type, res.Result); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			fmt.Fprintf(os.Stderr, "%s: %s: %d entries, %d inconclusive\n", r.Fixture, res.Type,
				len(res.Result.Entries), len(res.Result.Inconclusive))
		}
	}
	return fielddata.Kinds["azure-native"].Write(root, merged, false)
}

func export(kind string) error {
	var v any
	switch kind {
	case "aws":
		v = pkg.BuiltinFieldsFor("aws")
	case "azure":
		v = pkg.BuiltinFieldsFor("azure")
	case "azure-arm-ids":
		v = pkg.BuiltinAzureARMIDs()
	case "azure-native":
		v = azurenative.BuiltinFieldData()
	case "azure-native-spec":
		v = azurenative.BuiltinSpecFields()
	case "azure-native-azurerm":
		v = azurenative.BuiltinAzurermFields()
	default:
		return fmt.Errorf("unknown --kind %q", kind)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
