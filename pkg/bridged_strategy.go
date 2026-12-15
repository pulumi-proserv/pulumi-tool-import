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
	"context"
	"errors"
	"fmt"

	"github.com/pulumi-proserv/pulumi-tool-import/importids/catalog"
	"github.com/pulumi-proserv/pulumi-tool-import/internal/tfaddr"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/importid"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// TFSource is the Terraform digest's record for a matched resource.
type TFSource struct{ Resource *ModuleResource }

func (TFSource) Kind() string { return providers.SourceTF }

// CFNSource is the CloudFormation digest's record for a matched resource.
type CFNSource struct{ Resource *ModuleResource }

func (CFNSource) Kind() string { return providers.SourceCFN }

type bridgedOptions struct {
	importIDOverride *importid.Formats // --formats override
	fixedCatalog     *catalog.Catalog  // TranslateImportIDsWith; bypasses version selection
	// cfnProvider is resolve cfn's --provider ("classic" or "native"). When
	// set, Open needs no version: CloudFormation IDs come from the stack
	// digest, not the catalog.
	cfnProvider string
	// patch configures patch-state. When set, Open needs no version.
	patch *bridgedPatchOptions
	// azureNative is the azure-native strategy; nil registers one with the
	// default metadata loader, which reads nothing until Open.
	azureNative *azurenative.Strategy
	// armIDs composes pulumi-azure import IDs for the program source.
	armIDs *azureARMIDResolver
}

// newRegistry is the registry every command dispatches through: one bridged
// strategy per Terraform provider with an import-ID catalog, aws-native and
// azure-native. Other packages get providers.Unsupported. Each strategy
// declares the sources it works from, and callers report a pairing it does
// not accept instead of opening it.
func newRegistry(opts bridgedOptions) *providers.Registry {
	strategies := make([]providers.Strategy, 0, len(importid.Families)+2)
	for _, family := range importid.Families {
		strategies = append(strategies, newBridgedStrategy(family.Package, opts))
	}
	an := opts.azureNative
	if an == nil {
		an = &azurenative.Strategy{Loader: azurenative.NewLoader()}
	}
	strategies = append(strategies, newAWSNativeStrategy(opts), an)
	return providers.NewRegistry(strategies...)
}

type bridgedStrategy struct {
	pkg    string
	family *importid.Family // nil for a package without a catalog
	opts   bridgedOptions
}

// newBridgedStrategy serves a Terraform-bridged Pulumi package. Import IDs
// come from the importids catalog for the Pulumi major, when the package has
// one.
func newBridgedStrategy(pkgName string, opts bridgedOptions) providers.Strategy {
	s := &bridgedStrategy{pkg: pkgName, opts: opts}
	for i := range importid.Families {
		if importid.Families[i].Package == pkgName {
			s.family = &importid.Families[i]
		}
	}
	return s
}

func (s *bridgedStrategy) Package() string { return s.pkg }

// Accepts: bridged packages work from Terraform and CloudFormation sources,
// and patch-state also works from an import file, with the program's inputs
// as the values Read never returns. From the program, import IDs are
// composed for pulumi-azure only: its IDs are ARM IDs the program's inputs
// determine.
func (s *bridgedStrategy) Accepts(kind string) bool {
	switch kind {
	case providers.SourceTF, providers.SourceCFN, providers.SourceCFNImport:
		return true
	case providers.SourceImportFile:
		return s.opts.patch != nil || (s.pkg == azurePackage && s.opts.armIDs != nil)
	}
	return false
}

func (s *bridgedStrategy) Open(_ context.Context, req providers.OpenRequest) (providers.Provider, error) {
	if s.opts.patch != nil {
		return &bridgedProvider{patch: s.opts.patch, patchVersion: req.Version}, nil
	}
	if s.opts.armIDs != nil && s.pkg == azurePackage {
		return &bridgedProvider{arm: s.opts.armIDs}, nil
	}
	if s.opts.cfnProvider != "" {
		return &bridgedProvider{cfnProvider: s.opts.cfnProvider}, nil
	}
	if c := s.opts.fixedCatalog; c != nil {
		if s.family != nil && c.Formats.Provider != s.family.TFProvider {
			return &bridgedProvider{}, nil
		}
		return &bridgedProvider{catalog: c}, nil
	}
	if s.family == nil {
		return &bridgedProvider{}, nil
	}
	version := req.Version
	if version == "" {
		var err error
		version, err = s.family.Version(req.Providers)
		if err != nil {
			return nil, err
		}
	}
	// An override table belongs to one Terraform provider.
	override := s.opts.importIDOverride
	if override != nil && override.Provider != s.family.TFProvider {
		override = nil
	}
	c, err := s.family.ForVersion(version, override)
	if err != nil {
		return nil, err
	}
	return &bridgedProvider{catalog: c, warning: s.family.VersionWarning(version, c)}, nil
}

// Label names the provider in messages, such as "AWS import IDs not composed".
func (s *bridgedStrategy) Label() string {
	if s.family != nil {
		return s.family.Label
	}
	return s.pkg
}

type bridgedProvider struct {
	catalog     *catalog.Catalog
	warning     string
	cfnProvider string
	patch       *bridgedPatchOptions
	// patchVersion is the resource's provider version from the state, when
	// the patch engine knows it.
	patchVersion string
	arm          *azureARMIDResolver
}

func (p *bridgedProvider) ImportIDs() providers.ImportIDResolver         { return p }
func (p *bridgedProvider) Importability() providers.ImportabilityChecker { return nil }

func (p *bridgedProvider) Patcher() providers.StatePatcher {
	if p.patch == nil {
		return nil
	}
	return bridgedPatcher{opts: p.patch, version: p.patchVersion}
}

// OpenWarning is reported once per opened provider, before any entry is
// composed, matching where the catalog-age warning appeared before.
func (p *bridgedProvider) OpenWarning() string { return p.warning }

// errImportIDNote is an import-ID failure reported verbatim as a note.
type errImportIDNote struct{ msg string }

func (e errImportIDNote) Error() string { return e.msg }

func (p *bridgedProvider) ImportID(_ context.Context, m providers.Match) (providers.ImportID, bool, error) {
	if cfn, ok := m.Source.(CFNImportSource); ok {
		return cfnImportIDChain(m.Type, p.cfnProvider, cfn)
	}
	if _, ok := m.Source.(providers.ImportFileSource); ok && p.arm != nil {
		return p.arm.ImportID(context.Background(), m)
	}
	if p.catalog == nil {
		return providers.ImportID{}, false, nil
	}
	src, ok := m.Source.(TFSource)
	if !ok || src.Resource == nil {
		return providers.ImportID{}, false, nil
	}
	tf := src.Resource
	typ := tfaddr.ResourceType(tf.TerraformAddress)
	format, ok := p.catalog.Formats.Types[typ]
	if !ok {
		return providers.ImportID{}, false, nil
	}
	switch {
	case format.Template != "":
		id, err := importid.Expand(format.Template, tf.Attributes, tf.ImportID)
		if err != nil {
			return providers.ImportID{}, false, errImportIDNote{fmt.Sprintf("%s: cannot compose import ID %q: %v",
				tf.TerraformAddress, format.Template, err)}
		}
		return providers.ImportID{ID: id, Evidence: "catalog:" + typ}, true, nil
	case p.catalog.Composers[typ] != nil:
		id, ok := p.catalog.Composers[typ](tf.Attributes, tf.ImportID)
		if !ok {
			return providers.ImportID{}, false, errImportIDNote{fmt.Sprintf("%s: cannot compose import ID from state attributes; documented form: %s",
				tf.TerraformAddress, format.Docs)}
		}
		return providers.ImportID{ID: id, Evidence: "custom:" + typ}, true, nil
	default:
		// A docs-only entry is a review candidate — the docs show a
		// composite example and no import test was found — not evidence
		// that this resource's state ID is wrong. Warning about every one
		// of them buries the notes that were proven by a test.
		if !format.DocsOnly() {
			return providers.ImportID{}, false, errImportIDNote{fmt.Sprintf("%s: import ID must be composed by hand; documented form: %s",
				tf.TerraformAddress, format.Docs)}
		}
		return providers.ImportID{}, false, nil
	}
}

// importIDNote returns the note text for a resolver error.
func importIDNote(err error) string {
	var n errImportIDNote
	if errors.As(err, &n) {
		return n.msg
	}
	return err.Error()
}
