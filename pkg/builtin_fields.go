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

// BuiltinFieldsFor returns the compiled-in field data of a bridged package
// (aws, azure), or nil. Callers must not modify it.
func BuiltinFieldsFor(pkgName string) *FieldsFile {
	switch pkgName {
	case "aws":
		return builtinAWSFields
	case "azure":
		return builtinAzureFields
	}
	return nil
}

// BuiltinFieldData returns every bridged package's compiled-in field data,
// merged into a new FieldsFile.
func BuiltinFieldData() *FieldsFile {
	merged := &FieldsFile{Fields: map[string]FieldCategory{}}
	for _, ff := range []*FieldsFile{builtinAWSFields, builtinAzureFields} {
		for typ, category := range ff.Fields {
			merged.Fields[typ] = category
		}
		for p, v := range ff.FalsyDefaultSuppression {
			if merged.FalsyDefaultSuppression == nil {
				merged.FalsyDefaultSuppression = map[string]string{}
			}
			merged.FalsyDefaultSuppression[p] = v
		}
	}
	return merged
}
