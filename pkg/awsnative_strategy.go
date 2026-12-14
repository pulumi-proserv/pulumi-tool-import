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

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/importid"
	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// CFNImportSource is a CloudFormation stack digest resource as resolve cfn
// sees it. Get reads a composition role from the resource's attributes.
type CFNImportSource struct {
	NativeImportID, ImportID, PhysicalID string
	Get                                  func(importid.Role) string
}

func (CFNImportSource) Kind() string { return providers.SourceCFNImport }

// newCFNRegistry serves resolve cfn, whose entries land in aws or aws-native.
func newCFNRegistry(cfnProvider string) *providers.Registry {
	return newRegistry(bridgedOptions{cfnProvider: cfnProvider})
}

// ResolveCFNImportID composes the import ID for a CloudFormation-sourced
// entry. An empty ID with a nil error means nothing could be resolved.
func ResolveCFNImportID(entryType, cfnProvider string, src CFNImportSource) (string, error) {
	return resolveCFNImportIDWith(newCFNRegistry(cfnProvider), cfnProvider, entryType, src)
}

func resolveCFNImportIDWith(reg *providers.Registry, cfnProvider, entryType string, src CFNImportSource) (string, error) {
	ctx := context.Background()
	strategy := reg.Lookup(entryType)
	if !providers.Accepts(strategy, providers.SourceCFNImport) {
		id, _, err := cfnImportIDChain(entryType, cfnProvider, src)
		return id.ID, err
	}
	provider, err := strategy.Open(ctx, providers.OpenRequest{})
	if err != nil {
		return "", err
	}
	resolver := provider.ImportIDs()
	if resolver == nil {
		// A CloudFormation entry outside aws/aws-native keeps the generic
		// digest chain, as before the registry existed.
		id, _, err := cfnImportIDChain(entryType, cfnProvider, src)
		return id.ID, err
	}
	id, _, err := resolver.ImportID(ctx, providers.Match{Type: entryType, Source: src})
	return id.ID, err
}

type awsNativeStrategy struct{ opts bridgedOptions }

// newAWSNativeStrategy serves aws-native (Cloud Control). It composes
// CloudFormation-sourced import IDs only.
func newAWSNativeStrategy(opts bridgedOptions) providers.Strategy {
	return &awsNativeStrategy{opts: opts}
}

func (s *awsNativeStrategy) Package() string { return "aws-native" }

// Accepts: aws-native composes CloudFormation-sourced import IDs only.
func (s *awsNativeStrategy) Accepts(kind string) bool { return kind == providers.SourceCFNImport }

func (s *awsNativeStrategy) Open(context.Context, providers.OpenRequest) (providers.Provider, error) {
	return &awsNativeProvider{cfnProvider: s.opts.cfnProvider}, nil
}

type awsNativeProvider struct{ cfnProvider string }

func (p *awsNativeProvider) ImportIDs() providers.ImportIDResolver         { return p }
func (p *awsNativeProvider) Importability() providers.ImportabilityChecker { return nil }
func (p *awsNativeProvider) Patcher() providers.StatePatcher               { return nil }

func (p *awsNativeProvider) ImportID(_ context.Context, m providers.Match) (providers.ImportID, bool, error) {
	src, ok := m.Source.(CFNImportSource)
	if !ok {
		return providers.ImportID{}, false, nil
	}
	return cfnImportIDChain(m.Type, p.cfnProvider, src)
}

// cfnImportIDChain is resolve cfn's ID order: the pre-resolved Cloud Control
// ID under --provider native, then spec composition, then the digest's
// pre-resolved lookup ID, then the physical ID.
func cfnImportIDChain(entryType, cfnProvider string, src CFNImportSource) (providers.ImportID, bool, error) {
	if cfnProvider == "native" && src.NativeImportID != "" {
		// aws-native entry types (aws-native:apigateway:*) aren't in the
		// classic-keyed spec table — use the pre-resolved native composite ID.
		return providers.ImportID{ID: src.NativeImportID, Evidence: "cfn:native"}, true, nil
	}
	id, handled, err := importid.Compose(entryType, cfnProvider, src.Get)
	if handled && err != nil {
		return providers.ImportID{}, false, err
	}
	if handled {
		return providers.ImportID{ID: id, Evidence: "cfn:spec"}, true, nil
	}
	return providers.ImportID{ID: cfnFallbackID(src), Evidence: "cfn:digest"}, true, nil
}

func cfnFallbackID(src CFNImportSource) string {
	if src.ImportID != "" {
		return src.ImportID
	}
	return src.PhysicalID
}
