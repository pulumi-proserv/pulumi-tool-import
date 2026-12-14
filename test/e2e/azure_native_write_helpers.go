// Copyright 2016-2025, Pulumi Corporation.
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

package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The azure-native write test's file handling, kept apart from the test so
// it runs in every "go test".

type writeStateResource struct {
	Type    string
	ID      string
	Outputs map[string]interface{}
}

func parseStateResources(state []byte) ([]struct {
	URN     string                 `json:"urn"`
	Type    string                 `json:"type"`
	ID      string                 `json:"id"`
	Outputs map[string]interface{} `json:"outputs"`
}, error) {
	var s struct {
		Deployment struct {
			Resources []struct {
				URN     string                 `json:"urn"`
				Type    string                 `json:"type"`
				ID      string                 `json:"id"`
				Outputs map[string]interface{} `json:"outputs"`
			} `json:"resources"`
		} `json:"deployment"`
	}
	if err := json.Unmarshal(state, &s); err != nil {
		return nil, fmt.Errorf("parsing stack export: %w", err)
	}
	return s.Deployment.Resources, nil
}

// stateOutputsByURN reads a "pulumi stack export", skipping providers and
// the stack itself.
func stateOutputsByURN(state []byte) (map[string]writeStateResource, error) {
	res, err := parseStateResources(state)
	if err != nil {
		return nil, err
	}
	out := map[string]writeStateResource{}
	for _, r := range res {
		if strings.HasPrefix(r.Type, "pulumi:") {
			continue
		}
		out[r.URN] = writeStateResource{Type: r.Type, ID: r.ID, Outputs: r.Outputs}
	}
	return out, nil
}

// fillImportIDsFromState sets each import entry's ID from the resource with
// the same type and name in another stack of the same program. It returns
// the entries it could not fill as "<type>::<name>".
func fillImportIDsFromState(importFile, state []byte) ([]byte, []string, error) {
	res, err := parseStateResources(state)
	if err != nil {
		return nil, nil, err
	}
	ids := map[string]string{}
	for _, r := range res {
		name := r.URN[strings.LastIndex(r.URN, "::")+2:]
		ids[r.Type+"::"+name] = r.ID
	}
	var file map[string]interface{}
	if err := json.Unmarshal(importFile, &file); err != nil {
		return nil, nil, fmt.Errorf("parsing import file: %w", err)
	}
	entries, _ := file["resources"].([]interface{})
	var missing []string
	for _, e := range entries {
		m, ok := e.(map[string]interface{})
		// pulumi import creates providers rather than reading them, and
		// rejects a provider entry that has an ID.
		if !ok || m["component"] == true || strings.HasPrefix(fmt.Sprint(m["type"]), "pulumi:providers:") {
			continue
		}
		key := fmt.Sprint(m["type"]) + "::" + fmt.Sprint(m["name"])
		if id, ok := ids[key]; ok && id != "" {
			m["id"] = id
		} else {
			missing = append(missing, key)
		}
	}
	out, err := json.MarshalIndent(file, "", "  ")
	return out, missing, err
}

// writeCandidates picks, per resource, the differences patch-state left
// without a known fix: the fields whose omission is under test. A
// difference with a fix (tags, create-only fields, omit_changes) already
// has its answer.
func writeCandidates(reportJSON []byte) (map[string][]string, error) {
	var r struct {
		Resources []struct {
			URN         string
			Differences []struct {
				Path, Fix string
			}
		}
	}
	if err := json.Unmarshal(reportJSON, &r); err != nil {
		return nil, fmt.Errorf("parsing patch-state report: %w", err)
	}
	out := map[string][]string{}
	for _, rc := range r.Resources {
		for _, d := range rc.Differences {
			if d.Fix == "" {
				out[rc.URN] = append(out[rc.URN], d.Path)
			}
		}
	}
	return out, nil
}

// writeStorageAccountName fits a run ID to storage account rules: 3-24
// lowercase letters and digits, unique across Azure.
func writeStorageAccountName(runID string) string {
	var b strings.Builder
	b.WriteString("ptiwt")
	for _, c := range strings.ToLower(runID) {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
		}
	}
	s := b.String()
	if len(s) > 24 {
		s = s[:24]
	}
	return s
}

// providerCreateURNs lists the explicit providers a `pulumi preview --json`
// would create. The harness ups them before importing, as the migration
// workflow does, so the import refers to them instead of creating them.
func providerCreateURNs(previewJSON []byte) ([]string, error) {
	var p struct {
		Steps []struct {
			Op       string `json:"op"`
			URN      string `json:"urn"`
			NewState struct {
				Type string `json:"type"`
			} `json:"newState"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(previewJSON, &p); err != nil {
		return nil, fmt.Errorf("parsing preview: %w", err)
	}
	var urns []string
	for _, s := range p.Steps {
		if s.Op == "create" && strings.HasPrefix(s.NewState.Type, "pulumi:providers:") {
			urns = append(urns, s.URN)
		}
	}
	return urns, nil
}
