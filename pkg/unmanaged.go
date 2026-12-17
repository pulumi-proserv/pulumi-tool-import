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
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge/info"
	shim "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providermap"
)

// UnmanagedSetting is a live value the program doesn't declare.
type UnmanagedSetting struct {
	Path  string      `json:"path"`
	Value interface{} `json:"value"`
}

// UnmanagedResource lists one resource's unmanaged settings.
type UnmanagedResource struct {
	URN  string `json:"urn"`
	Type string `json:"type"`
	// Settings are Optional+Computed fields that hold a value in state the
	// program doesn't declare. Terraform-bridged providers never show a
	// difference for them, so a change made outside Pulumi stays unseen.
	Settings []UnmanagedSetting `json:"settings"`
	// MatchesDefault counts fields the program leaves out whose value is the
	// schema default: an up keeps them, and a change would show in preview.
	MatchesDefault int `json:"matchesDefault"`
}

// UnmanagedReport is the result of AuditUnmanaged.
type UnmanagedReport struct {
	Resources []UnmanagedResource `json:"resources"`
	// Unsupported names resources whose provider schema couldn't be loaded.
	Unsupported []string `json:"unsupported,omitempty"`
}

// Count is the number of unmanaged settings across all resources.
func (r *UnmanagedReport) Count() int {
	n := 0
	for _, res := range r.Resources {
		n += len(res.Settings)
	}
	return n
}

// TFResourceSchema is what the audit needs from a bridged provider for one
// Pulumi type: the Terraform schema and the bridge's field overrides.
type TFResourceSchema struct {
	Schema shim.SchemaMap
	Fields map[string]*info.Schema
}

// TFSchemaSource returns the Terraform schema for a Pulumi type of a bridged
// package at a version, or ok=false when the type isn't known.
type TFSchemaSource func(pkg, version, pulumiType string) (s TFResourceSchema, ok bool, err error)

// inlineChildren are Optional+Computed fields that hold what a separate
// resource type can also manage, such as a virtual network's subnets. When
// the stack has a resource of that type, the field reflects it, not a
// setting someone left unmanaged.
var inlineChildren = func() map[string]map[string][]string {
	sgRules := []string{
		"aws:ec2/securityGroupRule:SecurityGroupRule",
		"aws:vpc/securityGroupIngressRule:SecurityGroupIngressRule",
		"aws:vpc/securityGroupEgressRule:SecurityGroupEgressRule",
	}
	aclRules := []string{"aws:ec2/networkAclRule:NetworkAclRule"}
	routes := []string{"aws:ec2/route:Route"}
	return map[string]map[string][]string{
		"azure:network/virtualNetwork:VirtualNetwork": {"subnets": {"azure:network/subnet:Subnet"}},
		"azure:network/networkSecurityGroup:NetworkSecurityGroup": {
			"securityRules": {"azure:network/networkSecurityRule:NetworkSecurityRule"},
		},
		"azure:network/routeTable:RouteTable": {"routes": {"azure:network/route:Route"}},

		"aws:ec2/securityGroup:SecurityGroup":               {"ingress": sgRules, "egress": sgRules},
		"aws:ec2/defaultSecurityGroup:DefaultSecurityGroup": {"ingress": sgRules, "egress": sgRules},
		"aws:ec2/networkAcl:NetworkAcl":                     {"ingress": aclRules, "egress": aclRules},
		"aws:ec2/defaultNetworkAcl:DefaultNetworkAcl":       {"ingress": aclRules, "egress": aclRules},
		"aws:ec2/routeTable:RouteTable":                     {"routes": routes},
		"aws:ec2/defaultRouteTable:DefaultRouteTable":       {"routes": routes},
	}
}()

// managedSeparately reports whether the stack manages a resource's inline
// field through one of the separate resource types that can also hold it.
func managedSeparately(typ, path string, inStack map[string]bool) bool {
	for _, child := range inlineChildren[typ][path] {
		if inStack[child] {
			return true
		}
	}
	return false
}

// notBridged are packages with no Terraform schema behind them.
var notBridged = map[string]bool{"pulumi": true, "azure-native": true, "aws-native": true, "kubernetes": true}

// AuditUnmanaged lists, for each custom resource of a Terraform-bridged
// package in an exported state, the Optional+Computed fields that hold a
// value the program doesn't declare. The program's inputs come from
// "pulumi preview --json". Nothing is changed.
func AuditUnmanaged(stateData []byte, preview *PreviewDigest, schemas TFSchemaSource) (*UnmanagedReport, error) {
	var export struct {
		Deployment struct {
			Resources []interface{} `json:"resources"`
		} `json:"deployment"`
	}
	if err := json.Unmarshal(stateData, &export); err != nil {
		return nil, fmt.Errorf("parsing state: %w", err)
	}
	versions := buildProviderVersions(export.Deployment.Resources)
	program := preview.ProgramInputsByURN()
	inStack := map[string]bool{}
	for _, raw := range export.Deployment.Resources {
		if r, ok := raw.(map[string]interface{}); ok {
			typ, _ := r["type"].(string)
			inStack[typ] = true
		}
	}
	rep := &UnmanagedReport{}
	for _, raw := range export.Deployment.Resources {
		r, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		typ, _ := r["type"].(string)
		urn, _ := r["urn"].(string)
		custom, _ := r["custom"].(bool)
		pkgName := providerPackage(typ)
		if !custom || notBridged[pkgName] || strings.HasPrefix(typ, "pulumi:providers:") {
			continue
		}
		provRef, _ := r["provider"].(string)
		version := lookupProviderVersion(provRef, versions)
		if version == "" {
			rep.Unsupported = append(rep.Unsupported, urn+": provider version unknown")
			continue
		}
		s, ok, err := schemas(pkgName, version, typ)
		if err != nil {
			rep.Unsupported = append(rep.Unsupported, fmt.Sprintf("%s: %v", urn, err))
			continue
		}
		if !ok {
			rep.Unsupported = append(rep.Unsupported, urn+": type not in the "+pkgName+" "+version+" schema")
			continue
		}
		inputs, _ := r["inputs"].(map[string]interface{})
		declared, hasProgram := program[urn]
		if !hasProgram {
			rep.Unsupported = append(rep.Unsupported, urn+": not in the preview")
			continue
		}
		res := UnmanagedResource{URN: urn, Type: typ}
		walkUnmanaged(s.Schema, s.Fields, inputs, declared, "", &res)
		kept := res.Settings[:0]
		for _, set := range res.Settings {
			if !managedSeparately(typ, set.Path, inStack) {
				kept = append(kept, set)
			}
		}
		res.Settings = kept
		if len(res.Settings) > 0 || res.MatchesDefault > 0 {
			rep.Resources = append(rep.Resources, res)
		}
	}
	sort.Slice(rep.Resources, func(i, j int) bool { return rep.Resources[i].URN < rep.Resources[j].URN })
	sort.Strings(rep.Unsupported)
	return rep, nil
}

// walkUnmanaged compares one level of state inputs with the program's,
// descending into single nested blocks (siteConfig) the program declares.
func walkUnmanaged(schema shim.SchemaMap, fields map[string]*info.Schema, state, program map[string]interface{},
	prefix string, res *UnmanagedResource,
) {
	type field struct {
		tf string
		s  shim.Schema
	}
	var all []field
	schema.Range(func(tf string, s shim.Schema) bool {
		all = append(all, field{tf, s})
		return true
	})
	sort.Slice(all, func(i, j int) bool { return all[i].tf < all[j].tf })

	for _, f := range all {
		s := f.s
		if !s.Optional() && !s.Required() {
			continue // output only
		}
		name := tfbridge.TerraformToPulumiNameV2(f.tf, schema, fields)
		value := state[name]
		if isEmptyValue(value) {
			continue
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		declaredValue, declared := program[name]

		if inner, ok := value.(map[string]interface{}); ok {
			if elem, isBlock := s.Elem().(shim.Resource); isBlock {
				if programInner, ok := declaredValue.(map[string]interface{}); ok {
					var innerFields map[string]*info.Schema
					if fi := fields[f.tf]; fi != nil && fi.Elem != nil {
						innerFields = fi.Elem.Fields
					}
					walkUnmanaged(elem.Schema(), innerFields, inner, programInner, path, res)
					continue
				}
			}
		}
		if declared {
			continue
		}
		switch {
		case s.Optional() && s.Computed():
			res.Settings = append(res.Settings, UnmanagedSetting{Path: path, Value: value})
		case s.Default() != nil && fmt.Sprint(s.Default()) == fmt.Sprint(value):
			res.MatchesDefault++
		}
		// Any other field the program leaves out differs from what the
		// program implies, so preview already shows it.
	}
}

// BridgedTFSchemas loads Terraform schemas from the installed bridged
// provider's mapping, caching one mapping per package and version.
func BridgedTFSchemas() TFSchemaSource {
	type loaded struct {
		prov   *info.Provider
		byType map[string]string
		err    error
	}
	cache := map[string]*loaded{}
	return func(pkgName, version, pulumiType string) (TFResourceSchema, bool, error) {
		key := pkgName + "@" + version
		l := cache[key]
		if l == nil {
			l = &loaded{}
			l.prov, l.err = getMappingFromStaticallyBridgedProvider(
				&providermap.BridgedPulumiProvider{Identifier: pkgName, Version: version},
				providermap.TerraformProviderName(pkgName))
			if l.err == nil {
				l.byType = map[string]string{}
				for tf, ri := range l.prov.Resources {
					if ri != nil {
						l.byType[string(ri.Tok)] = tf
					}
				}
			}
			cache[key] = l
		}
		if l.err != nil {
			return TFResourceSchema{}, false, fmt.Errorf("loading %s schema: %w", key, l.err)
		}
		tf, ok := l.byType[pulumiType]
		if !ok {
			return TFResourceSchema{}, false, nil
		}
		r := l.prov.P.ResourcesMap().Get(tf)
		if r == nil {
			return TFResourceSchema{}, false, nil
		}
		return TFResourceSchema{Schema: r.Schema(), Fields: l.prov.Resources[tf].Fields}, true, nil
	}
}
