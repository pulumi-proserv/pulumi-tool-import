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

package azurenative

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

// Package is the Pulumi package this strategy serves.
const Package = "azure-native"

// MetadataLoader returns metadata for an exact provider version.
type MetadataLoader interface {
	Load(version string) (*Metadata, error)
}

// Strategy is the azure-native provider strategy.
type Strategy struct {
	Loader MetadataLoader
	// Fields is the field data file; it is used only for versions its
	// range covers.
	Fields *FieldData
	// Spec is the spec classifier's data; each entry is used only for the
	// API version it was generated for.
	Spec *SpecFields
	// SubscriptionID fills {subscriptionId} when neither the program nor an
	// ancestor's ID gives it (provider config or ARM_SUBSCRIPTION_ID).
	SubscriptionID string
}

func (s *Strategy) Package() string { return Package }

// Accepts: azure-native works from an import file and the program's preview.
// Terraform azurerm state is follow-up work.
func (s *Strategy) Accepts(kind string) bool { return kind == providers.SourceImportFile }

// Open loads the metadata for the version the request names, or the
// version pinned for azure-native in req.Providers.
func (s *Strategy) Open(_ context.Context, req providers.OpenRequest) (providers.Provider, error) {
	version := strings.TrimPrefix(req.Version, "v")
	if version == "" {
		version = strings.TrimPrefix(req.Providers[Package], "v")
	}
	if version == "" {
		return nil, errors.New("azure-native: provider version unknown; " +
			"set it on the import entry or the state's provider resource")
	}
	meta, err := s.Loader.Load(version)
	if err != nil {
		return nil, err
	}
	p := &Provider{meta: meta, spec: s.Spec, version: version, subscriptionID: s.SubscriptionID}
	if s.Fields != nil {
		if s.Fields.AppliesTo(version) {
			p.fields = s.Fields
		} else {
			p.warning = fmt.Sprintf("azure-native field data covers %s, not %s; import-only fields are reported, not dropped",
				s.Fields.Versions, version)
		}
	}
	return p, nil
}

// Provider is the strategy opened for one version.
type Provider struct {
	meta           *Metadata
	fields         *FieldData
	spec           *SpecFields
	version        string
	subscriptionID string
	warning        string
}

func (p *Provider) ImportIDs() providers.ImportIDResolver         { return p }
func (p *Provider) Importability() providers.ImportabilityChecker { return p }
func (p *Provider) Patcher() providers.StatePatcher {
	return &Patcher{Meta: p.meta, Fields: p.fields, Spec: p.spec, Version: p.version}
}

// OpenWarning is reported once per opened provider.
func (p *Provider) OpenWarning() string { return p.warning }

// Importable reads import support from the metadata: azure-native imports
// by reading the resource with GET.
func (p *Provider) Importable(_ context.Context, resourceType string) (providers.Support, string) {
	res := p.meta.Resource(resourceType)
	if res == nil {
		return providers.SupportUnknown, fmt.Sprintf("%s is not in azure-native %s metadata", resourceType, p.version)
	}
	switch strings.ToUpper(res.ReadMethod) {
	case "", "GET":
	case "HEAD":
		return providers.SupportNo, "read with HEAD: there is no GET to import from"
	default:
		return providers.SupportUnknown, "read with " + res.ReadMethod + ", not GET; import is untested"
	}
	switch {
	case res.Singleton:
		return providers.SupportYes, "singleton: it always exists, and delete only resets it"
	case res.DefaultBody != nil:
		return providers.SupportYes, "has a default body: delete resets it rather than removing it"
	}
	return providers.SupportYes, ""
}

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

// ImportID fills the type's ARM path template. Each {param} comes from, in
// order: the program's input of that name, the ID of a Pulumi ancestor whose
// own template is a prefix of this one (a subnet's VNet, a slot's site), the
// ID of such a resource that the input depends on (a sibling VNet whose name
// is still unknown in the preview), the
// configured subscription, and for names the provider copies from the
// resource name (autoname "copy"), the Pulumi resource name.
func (p *Provider) ImportID(_ context.Context, m providers.Match) (providers.ImportID, bool, error) {
	res := p.meta.Resource(m.Type)
	if res == nil {
		return providers.ImportID{}, false, nil
	}
	src, ok := m.Source.(providers.ImportFileSource)
	if !ok {
		return providers.ImportID{}, false, nil
	}
	params := res.PathParams()
	fromAncestor := p.ancestorValues(res.Path, m.Parent)

	var missing, copied []string
	id := pathParam.ReplaceAllStringFunc(res.Path, func(seg string) string {
		name := seg[1 : len(seg)-1]
		param := params[name]
		sdk := name
		if param.Value != nil && param.Value.SdkName != "" {
			sdk = param.Value.SdkName
		}
		if v, ok := src.Inputs[sdk].(string); ok && v != "" && opaque(v) == "" {
			return v
		}
		if v := fromAncestor[strings.ToLower(name)]; v != "" {
			return v
		}
		if v := p.armValues(res.Path, src.InputDeps[sdk])[strings.ToLower(name)]; v != "" {
			return v
		}
		if name == "subscriptionId" && p.subscriptionID != "" {
			return p.subscriptionID
		}
		if param.Value != nil && param.Value.Autoname == "copy" && m.Name != "" {
			copied = append(copied, name)
			return m.Name
		}
		missing = append(missing, name)
		return seg
	})
	if len(missing) > 0 {
		sort.Strings(missing)
		return providers.ImportID{}, false, fmt.Errorf("%s: cannot compose import ID %s: no value for %s",
			nameOf(m), res.Path, strings.Join(missing, ", "))
	}
	out := providers.ImportID{ID: id, Evidence: "arm-path:" + res.APIVersion}
	if len(copied) > 0 {
		out.Warning = fmt.Sprintf("%s: %s taken from the resource name", nameOf(m), strings.Join(copied, ", "))
	}
	return out, true, nil
}

// ancestorValues parses the IDs of Pulumi ancestors whose ARM path template
// is a prefix of tmpl, keyed by lower-cased parameter name. A Pulumi parent
// that is not an ARM ancestor (a component, a plan for a site) contributes
// nothing.
func (p *Provider) ancestorValues(tmpl string, parent *providers.Match) map[string]string {
	var chain []*providers.Match
	for a := parent; a != nil; a = a.Parent {
		chain = append(chain, a)
	}
	return p.armValues(tmpl, chain)
}

// armValues parses the IDs of the given resources whose ARM path template is
// a prefix of tmpl, keyed by lower-cased parameter name. Earlier resources
// win.
func (p *Provider) armValues(tmpl string, ms []*providers.Match) map[string]string {
	out := map[string]string{}
	for _, a := range ms {
		src, ok := a.Source.(providers.ImportFileSource)
		if !ok || src.ID == "" {
			continue
		}
		res := p.meta.Resource(a.Type)
		if res == nil || !templatePrefix(res.Path, tmpl) {
			continue
		}
		for k, v := range ParseID(res.Path, src.ID) {
			if _, set := out[k]; !set {
				out[k] = v
			}
		}
	}
	return out
}

// ParseID matches an ARM ID against a path template, segment by segment and
// ignoring case in the literal segments, and returns the parameter values
// keyed by lower-cased name. It returns nil when the ID does not match.
func ParseID(tmpl, id string) map[string]string {
	ts := strings.Split(strings.Trim(tmpl, "/"), "/")
	is := strings.Split(strings.Trim(id, "/"), "/")
	if len(is) < len(ts) {
		return nil
	}
	out := map[string]string{}
	for i, t := range ts {
		if strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}") {
			out[strings.ToLower(t[1:len(t)-1])] = is[i]
			continue
		}
		if !strings.EqualFold(t, is[i]) {
			return nil
		}
	}
	return out
}

func templatePrefix(prefix, tmpl string) bool {
	ps := strings.Split(strings.Trim(prefix, "/"), "/")
	ts := strings.Split(strings.Trim(tmpl, "/"), "/")
	if len(ps) > len(ts) {
		return false
	}
	for i := range ps {
		if !strings.EqualFold(ps[i], ts[i]) {
			return false
		}
	}
	return true
}

func nameOf(m providers.Match) string {
	if m.URN != "" {
		return m.URN
	}
	return m.Type + " " + m.Name
}
