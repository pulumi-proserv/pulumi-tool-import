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
	"fmt"
	"strings"
)

type coverageRow struct {
	truthField
	Status string   `json:"azurermImport"`
	Attrs  []string `json:"azurermAttrs,omitempty"`
}

var statusOrder = []string{"in-state", "output-only", "not-recorded", "unknown-to-azurerm", "unmapped"}

func stateTables(states []*stateResource, cov []coverageRow) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("## What an azurerm / pulumi-azure import puts in state\n\n")
	w("| azurerm resource | TF attributes | arguments | Read sets (inputs in state) | linked to an azure-native input | arguments with no Pulumi input |\n|---|---|---|---|---|---|\n")
	for _, s := range states {
		var args, in, linked, noPulumi int
		for _, a := range s.Attrs {
			if a.Argument {
				args++
			}
			if a.InState {
				in++
				if len(a.Native) > 0 {
					linked++
				}
			}
			if a.NotInPulumi {
				noPulumi++
			}
		}
		w("| %s | %d | %d | %d | %d | %d |\n", s.Name, len(s.Attrs), args, in, linked, noPulumi)
	}

	w("\n## azure-native import-only fields vs the azurerm import\n\n")
	crossStatus(&b, cov, func(coverageRow) bool { return true }, "All ground-truth fields")
	crossStatus(&b, cov, func(r coverageRow) bool { return r.InVal }, "Validation-fixture leftovers only")

	w("\n## Rule: drop an import-only field when azurerm's import would not record it as an input\n\n")
	w("| drops | tested | no change | changed | precision | safe fields dropped (recall) |\n|---|---|---|---|---|---|\n")
	for _, scope := range []struct {
		name string
		keep func(coverageRow) bool
	}{{"all", func(coverageRow) bool { return true }}, {"validation", func(r coverageRow) bool { return r.InVal }}} {
		var drops, tested, ok, bad, safe int
		for _, r := range cov {
			if !scope.keep(r) {
				continue
			}
			if r.Outcome == NoChange {
				safe++
			}
			if r.Status == "in-state" {
				continue
			}
			drops++
			switch r.Outcome {
			case NoChange:
				tested++
				ok++
			case Changed:
				tested++
				bad++
			}
		}
		w("| %s: %d | %d | %d | %d | %s | %d/%d |\n", scope.name, drops, tested, ok, bad, pct(ok, tested), ok, safe)
	}

	w("\n## Fields that changed Azure when left out\n\n| type | path | azurerm import | azurerm attributes |\n|---|---|---|---|\n")
	for _, r := range cov {
		if r.Outcome == Changed {
			w("| %s | `%s` | %s | %s |\n", short(r.Type), r.Path, r.Status, strings.Join(r.Attrs, ", "))
		}
	}

	w("\n## Every ground-truth field\n\n| type | path | outcome | label | azurerm import | azurerm attributes |\n|---|---|---|---|---|---|\n")
	for _, r := range cov {
		w("| %s | `%s` | %s | %s | %s | %s |\n", short(r.Type), r.Path, r.Outcome, r.Label, r.Status, strings.Join(r.Attrs, ", "))
	}

	w("\n## Inputs each azurerm import records, with the azure-native fields they carry\n")
	for _, s := range states {
		w("\n### %s (`%s` → `%s`)\n\n| TF attribute | Pulumi input | azure-native input(s) | Default |\n|---|---|---|---|\n", s.Name, s.Token, short(s.Native))
		for _, a := range s.Attrs {
			if !a.InState {
				continue
			}
			nat := strings.Join(a.Native, ", ")
			if nat == "" {
				nat = "—"
			}
			w("| `%s` | `%s` | %s | %s |\n", a.TF, a.Pulumi, nat, code(a.Default))
		}
	}
	return b.String()
}

func crossStatus(b *strings.Builder, cov []coverageRow, keep func(coverageRow) bool, title string) {
	counts := map[string]map[Outcome]int{}
	for _, r := range cov {
		if !keep(r) {
			continue
		}
		if counts[r.Status] == nil {
			counts[r.Status] = map[Outcome]int{}
		}
		counts[r.Status][r.Outcome]++
	}
	fmt.Fprintf(b, "**%s**\n\n| azurerm import | changed Azure | no change | not tested | total |\n|---|---|---|---|---|\n", title)
	var tc, tn, tt int
	for _, k := range statusOrder {
		m, ok := counts[k]
		if !ok {
			continue
		}
		c, n, t := m[Changed], m[NoChange], m[NotTested]
		tc, tn, tt = tc+c, tn+n, tt+t
		fmt.Fprintf(b, "| %s | %d | %d | %d | %d |\n", k, c, n, t, c+n+t)
	}
	fmt.Fprintf(b, "| **total** | %d | %d | %d | %d |\n\n", tc, tn, tt, tc+tn+tt)
}

func pct(a, b int) string {
	if b == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(a)/float64(b))
}
