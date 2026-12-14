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

// Package azurenative reads the Azure Native provider's resource metadata
// and implements the azure-native provider strategy.
//
// The metadata is the provider's own metadata-compact.json: per resource, the
// ARM path template, the API version, the PUT parameters with their body
// properties (defaults, forceNew, maintainSubResourceIfUnset) and how the
// resource is read. The upstream repository does not commit this file (it
// is generated at build time) and releases do not publish it, but every
// provider binary embeds it with go:embed. Extracting it from the plugin
// binary is the only source that matches a pinned provider version exactly.
package azurenative

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Metadata is the subset of metadata-compact.json the strategy uses.
type Metadata struct {
	Resources map[string]*Resource   `json:"resources"`
	Types     map[string]*ObjectType `json:"types"`
}

// Resource is one resource type's metadata.
type Resource struct {
	APIVersion        string                 `json:"apiVersion"`
	Path              string                 `json:"path"`
	PUT               []Parameter            `json:"PUT"`
	ReadMethod        string                 `json:"readMethod,omitempty"`
	ReadPath          string                 `json:"readPath,omitempty"`
	Singleton         bool                   `json:"singleton,omitempty"`
	DefaultBody       map[string]interface{} `json:"defaultBody,omitempty"`
	DefaultProperties map[string]interface{} `json:"defaultProperties,omitempty"`
}

// Parameter is one PUT parameter: a path segment, a query value or the body.
type Parameter struct {
	Name     string      `json:"name"`
	Location string      `json:"location"`
	Required bool        `json:"required,omitempty"`
	Value    *Property   `json:"value,omitempty"`
	Body     *ObjectType `json:"body,omitempty"`
}

// ObjectType is an object's properties, keyed by API name.
type ObjectType struct {
	Properties map[string]*Property `json:"properties"`
	Required   []string             `json:"required,omitempty"`
}

// Property is one property's metadata.
type Property struct {
	Type                       string      `json:"type,omitempty"`
	Ref                        string      `json:"$ref,omitempty"`
	Items                      *Property   `json:"items,omitempty"`
	AdditionalProperties       *Property   `json:"additionalProperties,omitempty"`
	Containers                 []string    `json:"containers,omitempty"`
	Default                    interface{} `json:"default,omitempty"`
	ForceNew                   bool        `json:"forceNew,omitempty"`
	MaintainSubResourceIfUnset bool        `json:"maintainSubResourceIfUnset,omitempty"`
	Autoname                   string      `json:"autoname,omitempty"`
	SdkName                    string      `json:"sdkName,omitempty"`
	IsStringSet                bool        `json:"isStringSet,omitempty"`
}

// IsMap reports whether the property is a map-valued input such as tags,
// which a PUT replaces as a whole.
func (p *Property) IsMap() bool {
	return p != nil && p.Type == "object" && p.AdditionalProperties != nil && p.Ref == ""
}

// IsObjectArray reports whether p is an array of objects with their own type.
func (p *Property) IsObjectArray() bool {
	return p != nil && p.Type == "array" && p.Items != nil && p.Items.Ref != ""
}

// metadataPrefix is how metadata-compact.json begins: its first key is
// "types" and every type token starts with the package name.
var metadataPrefix = []byte(`{"types":{"azure-native:`)

// ExtractFromBinary finds the metadata embedded in an azure-native plugin
// binary and decodes it. The binary embeds the JSON uncompressed.
func ExtractFromBinary(bin []byte) (*Metadata, error) {
	var lastErr error
	for off := 0; ; {
		i := bytes.Index(bin[off:], metadataPrefix)
		if i < 0 {
			break
		}
		start := off + i
		m, err := Parse(bin[start:])
		if err == nil && len(m.Resources) > 0 {
			return m, nil
		}
		lastErr = err
		off = start + 1
	}
	if lastErr != nil {
		return nil, fmt.Errorf("azure-native metadata not found in binary: %w", lastErr)
	}
	return nil, errors.New("azure-native metadata not found in binary")
}

// Parse decodes the first JSON value in data, ignoring anything after it.
func Parse(data []byte) (*Metadata, error) {
	var m Metadata
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&m); err != nil {
		return nil, fmt.Errorf("decoding azure-native metadata: %w", err)
	}
	return &m, nil
}

// Resource returns a resource type's metadata, or nil.
func (m *Metadata) Resource(token string) *Resource {
	if m == nil {
		return nil
	}
	return m.Resources[token]
}

// ResolveRef returns the object type a "#/types/..." reference names.
func (m *Metadata) ResolveRef(ref string) *ObjectType {
	if m == nil || ref == "" {
		return nil
	}
	return m.Types[strings.TrimPrefix(ref, "#/types/")]
}

// Body returns the resource's PUT body type, or nil.
func (r *Resource) Body() *ObjectType {
	for _, p := range r.PUT {
		if p.Location == "body" {
			return p.Body
		}
	}
	return nil
}

// PathParams returns the resource's path parameters by API name.
func (r *Resource) PathParams() map[string]Parameter {
	out := map[string]Parameter{}
	for _, p := range r.PUT {
		if p.Location == "path" {
			out[p.Name] = p
		}
	}
	return out
}

// InputProperties returns the resource's SDK input properties, keyed by SDK
// name: the body properties plus the path parameters (resourceGroupName,
// subnetName, ...), which azure-native exposes as inputs too.
func (r *Resource) InputProperties() map[string]*Property {
	out := map[string]*Property{}
	for _, p := range r.PUT {
		switch {
		case p.Location == "body" && p.Body != nil:
			for name, prop := range p.Body.Properties {
				out[sdkName(name, prop)] = prop
			}
		case p.Location == "path" && p.Value != nil && p.Name != "subscriptionId":
			out[sdkName(p.Name, p.Value)] = p.Value
		}
	}
	return out
}

// Properties returns an object type's properties keyed by SDK name.
func (t *ObjectType) SDKProperties() map[string]*Property {
	out := map[string]*Property{}
	if t == nil {
		return out
	}
	for name, prop := range t.Properties {
		out[sdkName(name, prop)] = prop
	}
	return out
}

func sdkName(apiName string, p *Property) string {
	if p != nil && p.SdkName != "" {
		return p.SdkName
	}
	return apiName
}
