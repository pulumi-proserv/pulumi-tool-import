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
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadResourceMappings reads the mappings file "resolve tf" and "patch-state
// tf" share: a resources section of Terraform address to Pulumi resource (see
// pairMapped for the value forms). The returned warnings name sections that
// no longer pair anything.
func LoadResourceMappings(path string) (map[string]string, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("reading mapping file: %w", err)
	}
	var file struct {
		Resources map[string]string `yaml:"resources"`
		Modules   map[string]string `yaml:"modules"`
		Mappings  map[string]string `yaml:"mappings"` // old name for modules
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, nil, fmt.Errorf("parsing mapping file: %w", err)
	}
	var warnings []string
	if len(file.Modules)+len(file.Mappings) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%s: module mappings are ignored; map each resource under \"resources\"", path))
	}
	return file.Resources, warnings, nil
}

// mappingTarget is a Pulumi resource a mapping value can name: an import-file
// entry or a resource in state.
type mappingTarget struct {
	// key identifies the target to the caller.
	key          string
	resourceType string
	// path is the logical names of the target's components, outermost first,
	// then its own.
	path []string
	// partial is set when path may be missing outer components.
	partial bool
	// alias is a second name for the target: the one Pulumi gave a skeleton
	// entry whose logical name was taken.
	alias string
}

func (t mappingTarget) String() string {
	return fmt.Sprintf("%s (%s)", strings.Join(t.path, "/"), t.resourceType)
}

// namedBy reports whether a mapping value names the target: by its logical
// name, by "component/child" with any number of enclosing components, or by
// its alias.
func (t mappingTarget) namedBy(value string) bool {
	if value == t.alias && value != "" {
		return true
	}
	// Names can contain slashes, so compare whole names, not string suffixes:
	// "creds" does not name "secrets-/my/creds".
	for i := range t.path {
		if value == strings.Join(t.path[i:], "/") {
			return true
		}
	}
	return t.partial && strings.HasSuffix(value, "/"+strings.Join(t.path, "/"))
}

// pairMapped pairs Terraform resources with Pulumi resources by the mappings
// alone, returning target key to Terraform resource. Nothing is paired by
// type or by similar names: a wrong pairing imports or patches the wrong
// resource without any error.
//
// The Terraform resource's translated type only decides between targets that
// share the mapped name. A value that still names several targets, or two
// addresses mapped to one target, is an error. A mapping that crosses types
// is honoured with a warning, unless another address mapped to the same
// target has its type.
func pairMapped(
	digest *ModuleMap, mappings map[string]string, targets []mappingTarget, where string,
) (map[string]*ModuleResource, []string, error) {
	tfByAddress := map[string]*ModuleResource{}
	for i := range digest.RootResources {
		if r := &digest.RootResources[i]; r.Mode == "managed" {
			tfByAddress[r.TerraformAddress] = r
		}
	}
	collectAllResources(digest.Modules, tfByAddress)

	type claim struct {
		address   string
		typeMatch bool
	}
	claims := map[string][]claim{}
	byKey := map[string]mappingTarget{}
	var warnings, problems []string

	addresses := make([]string, 0, len(mappings))
	for address := range mappings {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)

	for _, address := range addresses {
		value := mappings[address]
		tf, ok := tfByAddress[address]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("TF resource %q from resource mapping not found in digest", address))
			continue
		}
		tfType := leafType(extractTypeFromURN(tf.TranslatedURN))

		var named, sameType []mappingTarget
		for _, t := range targets {
			if !t.namedBy(value) {
				continue
			}
			named = append(named, t)
			if t.resourceType == tfType {
				sameType = append(sameType, t)
			}
		}
		if len(named) > 1 && len(sameType) > 0 {
			named = sameType
		}
		switch len(named) {
		case 0:
			warnings = append(warnings, fmt.Sprintf("Pulumi resource %q from resource mapping not found in %s", value, where))
		case 1:
			t := named[0]
			byKey[t.key] = t
			// An unknown Terraform type cannot contradict the mapping.
			claims[t.key] = append(claims[t.key], claim{address, tfType == "" || tfType == t.resourceType})
		default:
			candidates := make([]string, 0, len(named))
			for _, t := range named {
				candidates = append(candidates, t.String())
			}
			sort.Strings(candidates)
			problems = append(problems, fmt.Sprintf("%q is mapped to %q, which names %d resources: %s; use component/child",
				address, value, len(named), strings.Join(candidates, ", ")))
		}
	}

	keys := make([]string, 0, len(claims))
	for key := range claims {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	paired := map[string]*ModuleResource{}
	for _, key := range keys {
		target, all := byKey[key], claims[key]
		var exact []claim
		for _, c := range all {
			if c.typeMatch {
				exact = append(exact, c)
			}
		}
		if len(all) > 1 && len(exact) == 1 {
			for _, c := range all {
				if !c.typeMatch {
					warnings = append(warnings, fmt.Sprintf("%q is mapped to %s, which %q matches by type; mapping ignored",
						c.address, target, exact[0].address))
				}
			}
			all = exact
		}
		if len(all) > 1 {
			claimants := make([]string, 0, len(all))
			for _, c := range all {
				claimants = append(claimants, c.address)
			}
			problems = append(problems, fmt.Sprintf("%s is mapped from %d TF resources: %s",
				target, len(all), strings.Join(claimants, ", ")))
			continue
		}
		tf := tfByAddress[all[0].address]
		if !all[0].typeMatch {
			warnings = append(warnings, fmt.Sprintf("resource mapping pairs %q (%s) with %q of type %s",
				tf.TerraformAddress, leafType(extractTypeFromURN(tf.TranslatedURN)), strings.Join(target.path, "/"), target.resourceType))
		}
		paired[key] = tf
	}
	if len(problems) > 0 {
		return nil, warnings, fmt.Errorf("ambiguous resource mappings:\n  %s", strings.Join(problems, "\n  "))
	}
	return paired, warnings, nil
}
