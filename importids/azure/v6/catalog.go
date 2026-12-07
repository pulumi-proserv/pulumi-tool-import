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

// Package azure contains import-ID behavior for Pulumi Azure v6 (Terraform azurerm v4).
package azure

import (
	_ "embed"

	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
)

//go:embed formats.json
var formats []byte

//go:embed source.json
var source []byte

// Load returns the generated table. azurerm's acceptance tests import every
// covered type by its state ID, so there are no composers.
func Load() *catalog.Catalog {
	return catalog.LoadEmbedded(formats, source, map[string]catalog.Composer{})
}
