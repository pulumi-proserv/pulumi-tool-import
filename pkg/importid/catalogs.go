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

package importid

import (
	"fmt"
	"sort"
	"strings"

	"github.com/blang/semver/v4"
	aws6 "github.com/pulumi-proserv/pulumi-tool-import/importids/aws/v6"
	aws7 "github.com/pulumi-proserv/pulumi-tool-import/importids/aws/v7"
	azure6 "github.com/pulumi-proserv/pulumi-tool-import/importids/azure/v6"
	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/provideraddr"
)

type Formats = catalog.Formats
type FormatEntry = catalog.FormatEntry

func Expand(template string, attrs map[string]interface{}, stateID string) (string, error) {
	return catalog.Expand(template, attrs, stateID)
}

// Family is one Terraform provider bridged into one Pulumi package, with an
// import-ID catalog per Pulumi major.
type Family struct {
	TFProvider string // "hashicorp/aws"
	Package    string // Pulumi package, "aws"
	Label      string // for messages, "AWS"
	TFLabel    string // the Terraform provider in messages, "AWS"
	Regenerate string // the make target that regenerates a catalog
	Catalogs   map[uint64]func() *catalog.Catalog
}

var (
	AWS = Family{TFProvider: "hashicorp/aws", Package: "aws", Label: "AWS", TFLabel: "AWS", Regenerate: "make update-import-id-formats",
		Catalogs: map[uint64]func() *catalog.Catalog{6: aws6.Load, 7: aws7.Load}}
	Azure = Family{TFProvider: "hashicorp/azurerm", Package: "azure", Label: "Azure", TFLabel: "azurerm", Regenerate: "make update-azure-import-id-formats",
		Catalogs: map[uint64]func() *catalog.Catalog{6: azure6.Load}}
)

// Families lists every provider with an import-ID catalog.
var Families = []Family{AWS, Azure}

func (f Family) supported() string {
	majors := make([]uint64, 0, len(f.Catalogs))
	for m := range f.Catalogs {
		majors = append(majors, m)
	}
	sort.Slice(majors, func(i, j int) bool { return majors[i] < majors[j] })
	parts := make([]string, len(majors))
	for i, m := range majors {
		parts[i] = fmt.Sprint(m)
	}
	return strings.Join(parts, ", ")
}

// LoadFormats reads an override table for any provider with a catalog.
func LoadFormats(path string) (*Formats, error) {
	f, err := catalog.LoadFormats(path)
	if err != nil {
		return nil, err
	}
	for _, fam := range Families {
		if f.Provider == fam.TFProvider {
			return f, nil
		}
	}
	return nil, fmt.Errorf("unsupported provider %q: only hashicorp/aws and hashicorp/azurerm import-ID formats are supported", f.Provider)
}

// AWSVersion finds the resolved destination pin, allowing equivalent registry hosts.
func AWSVersion(providers map[string]string) (string, error) { return AWS.Version(providers) }

// Version finds the family's resolved destination pin in the digest,
// allowing equivalent registry hosts.
func (f Family) Version(providers map[string]string) (string, error) {
	var pin string
	for _, addr := range provideraddr.Equivalents("registry.terraform.io/" + f.TFProvider) {
		if candidate := providers[addr]; candidate != "" {
			if pin != "" && candidate != pin {
				return "", fmt.Errorf("conflicting %s provider pins %q and %q", f.Label, pin, candidate)
			}
			pin = candidate
		}
	}
	name, version, found := strings.Cut(pin, "@")
	if !found || name != f.Package || version == "" {
		return "", fmt.Errorf("missing statically bridged Pulumi %s version; re-run digest tf or set the import entry's version (supported majors: %s)", f.Label, f.supported())
	}
	return version, nil
}

// ForAWSVersion selects by Pulumi major, never by the Terraform source major.
func ForAWSVersion(version string, override *Formats) (*catalog.Catalog, error) {
	return AWS.ForVersion(version, override)
}

// ForVersion selects by Pulumi major, never by the Terraform source major.
// An override replaces the table only within its declared Pulumi major.
func (f Family) ForVersion(version string, override *Formats) (*catalog.Catalog, error) {
	v, err := semver.ParseTolerant(version)
	if err != nil {
		return nil, fmt.Errorf("invalid Pulumi %s version %q: %w", f.Label, version, err)
	}
	load, ok := f.Catalogs[v.Major]
	if !ok {
		return nil, fmt.Errorf("unsupported Pulumi %s major %d (supported: %s)", f.Label, v.Major, f.supported())
	}
	c := load()
	if override != nil {
		ov, err := semver.ParseTolerant(override.PulumiVersion)
		if err != nil || ov.Major != v.Major {
			return nil, fmt.Errorf("import-ID override must declare pulumiVersion in major %d; got %q", v.Major, override.PulumiVersion)
		}
		if override.Provider != c.Formats.Provider {
			return nil, fmt.Errorf("import-ID override provider %q does not match %q", override.Provider, c.Formats.Provider)
		}
		upstream, err := semver.ParseTolerant(override.Version)
		expected, expectedErr := semver.ParseTolerant(c.Formats.Version)
		if err != nil || expectedErr != nil || upstream.Major != expected.Major {
			return nil, fmt.Errorf("import-ID override upstream version %q is incompatible with Pulumi %s major %d", override.Version, f.Label, v.Major)
		}
		if err := override.Validate(); err != nil {
			return nil, err
		}
		c.Formats = override
	}
	return c, nil
}

func VersionWarning(version string, c *catalog.Catalog) string { return AWS.VersionWarning(version, c) }

func (f Family) VersionWarning(version string, c *catalog.Catalog) string {
	requested, err := semver.ParseTolerant(version)
	generated, genErr := semver.ParseTolerant(c.Formats.PulumiVersion)
	if err != nil || genErr != nil || !requested.GT(generated) {
		return ""
	}
	return fmt.Sprintf("Pulumi %s %s is newer than the catalog generated for %s (Terraform %s %s); update the matching importids/%s/v%d source pin and run %s", f.Label, version, c.Formats.PulumiVersion, f.TFLabel, c.Formats.Version, f.Package, requested.Major, f.Regenerate)
}
