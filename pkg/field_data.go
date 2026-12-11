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

package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

const fieldDataSuffix = "-import-diff-fields.json"

// FieldDataPath is where a package's field data lives in a data directory.
func FieldDataPath(dataDir, pkgName string) string {
	return filepath.Join(dataDir, pkgName+fieldDataSuffix)
}

// LoadFieldData reads a fields file, or every <package>-import-diff-fields.json
// in a directory merged into one. In the directory form each file may only
// name its own package's types. An empty path gives the compiled-in data.
func LoadFieldData(path string) (*FieldsFile, error) {
	if path == "" {
		return BuiltinFieldData(), nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("reading fields file: %w", err)
	}
	if !info.IsDir() {
		return LoadFieldsFile(path)
	}
	matches, err := filepath.Glob(filepath.Join(path, "*"+fieldDataSuffix))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	merged := &FieldsFile{Fields: map[string]FieldCategory{}}
	for _, file := range matches {
		pkgName := strings.TrimSuffix(filepath.Base(file), fieldDataSuffix)
		ff, err := LoadFieldsFile(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for typ, category := range ff.Fields {
			if providers.PackageOf(typ) != pkgName {
				return nil, fmt.Errorf("%s: %s does not belong to package %q", file, typ, pkgName)
			}
			merged.Fields[typ] = category
		}
		for p, v := range ff.FalsyDefaultSuppression {
			if p != pkgName {
				return nil, fmt.Errorf("%s: falsyDefaultSuppression for %q does not belong to package %q", file, p, pkgName)
			}
			if merged.FalsyDefaultSuppression == nil {
				merged.FalsyDefaultSuppression = map[string]string{}
			}
			merged.FalsyDefaultSuppression[p] = v
		}
	}
	return merged, nil
}
