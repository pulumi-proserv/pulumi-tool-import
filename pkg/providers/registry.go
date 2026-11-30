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

package providers

import (
	"fmt"
	"strings"
)

// Registry selects a strategy by the package prefix of a resource type.
type Registry struct {
	byPackage map[string]Strategy
	fallback  Strategy
}

// NewRegistry panics when two strategies claim the same package.
func NewRegistry(strategies ...Strategy) *Registry {
	r := &Registry{byPackage: make(map[string]Strategy, len(strategies))}
	for _, s := range strategies {
		if _, dup := r.byPackage[s.Package()]; dup {
			panic(fmt.Sprintf("providers: duplicate strategy for package %q", s.Package()))
		}
		r.byPackage[s.Package()] = s
	}
	return r
}

// WithFallback returns a copy of r whose Lookup returns fallback, instead of
// Unsupported{}, for packages without a strategy.
func (r *Registry) WithFallback(fallback Strategy) *Registry {
	return &Registry{byPackage: r.byPackage, fallback: fallback}
}

// Lookup returns the fallback (Unsupported{} by default) for packages without
// a strategy.
func (r *Registry) Lookup(resourceType string) Strategy {
	if s, ok := r.byPackage[PackageOf(resourceType)]; ok {
		return s
	}
	if r.fallback != nil {
		return r.fallback
	}
	return Unsupported{}
}

// PackageOf returns the package prefix of a Pulumi type token:
// "aws:s3/bucket:Bucket" → "aws".
func PackageOf(resourceType string) string {
	if idx := strings.IndexByte(resourceType, ':'); idx > 0 {
		return resourceType[:idx]
	}
	return ""
}
