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

package main

import (
	"regexp"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

var selectorRE = regexp.MustCompile(`\[[^\]]*\]`)

// genericPath turns element selectors into "[]": subnets[name=a].x and
// subnets[0].x both become subnets[].x.
func genericPath(p string) string {
	return selectorRE.ReplaceAllString(p, "[]")
}

// normWire lower-cases an ARM wire path and drops "properties" segments and
// array markers, so that client-flattened azure-native paths and nested
// go-azure-sdk model paths compare equal.
func normWire(p string) string {
	var out []string
	for _, s := range strings.Split(p, ".") {
		if s == "" || strings.EqualFold(s, "properties") {
			continue
		}
		out = append(out, strings.ToLower(strings.ReplaceAll(s, "[]", "")))
	}
	return strings.Join(out, ".")
}

// wirePath maps an azure-native input path (SDK names, [] for array
// elements) to its ARM wire path, following sdkName renames and
// x-ms-client-flatten containers. ok is false when a segment is not an
// input.
func wirePath(md *azurenative.Metadata, res *azurenative.Resource, path string) (string, bool) {
	props := res.InputProperties()
	var wire []string
	for _, seg := range strings.Split(genericPath(path), ".") {
		arr := strings.HasSuffix(seg, "[]")
		name := strings.TrimSuffix(seg, "[]")
		prop, ok := props[name]
		if !ok {
			return "", false
		}
		key := apiName(name, prop)
		wire = append(wire, prop.Containers...)
		if arr {
			key += "[]"
		}
		wire = append(wire, key)
		next := prop
		if arr || (prop.Type == "array" && prop.Items != nil) {
			if prop.Items == nil {
				return "", false
			}
			next = prop.Items
		}
		props = md.ResolveRef(next.Ref).SDKProperties()
	}
	return strings.Join(wire, "."), true
}

// apiName recovers the wire key of an SDK-named property. SDKProperties
// loses it, so it is looked up again on the parent.
func apiName(sdk string, prop *azurenative.Property) string {
	if prop.SdkName == "" {
		return sdk
	}
	if n, ok := wireNames[prop]; ok {
		return n
	}
	return sdk
}

// wireNames maps renamed properties back to their wire key. It is filled by
// indexWireNames before wirePath is used.
var wireNames = map[*azurenative.Property]string{}

func indexWireNames(md *azurenative.Metadata) {
	for _, t := range md.Types {
		for k, p := range t.Properties {
			if p.SdkName != "" {
				wireNames[p] = k
			}
		}
	}
	for _, r := range md.Resources {
		for _, prm := range r.PUT {
			if prm.Body != nil {
				for k, p := range prm.Body.Properties {
					if p.SdkName != "" {
						wireNames[p] = k
					}
				}
			}
		}
	}
}

var paramRE = regexp.MustCompile(`\{[^}]*\}`)

// normTemplate normalises an ARM path template: parameters become {} and
// the result is lower-case, so azure-native's {virtualNetworkName} matches
// go-azure-sdk's %s.
func normTemplate(p string) string {
	p = strings.ReplaceAll(p, "%s", "{}")
	p = paramRE.ReplaceAllString(p, "{}")
	return strings.TrimSuffix(strings.ToLower(p), "/")
}
