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
	"sort"
	"strings"
)

// group1 are the five fields the validation import lacked and the program
// set (#128); the question is whether an azurerm schema Default explains
// the program's value. The owner is the azurerm resource whose schema
// describes the field.
var group1 = []struct {
	Type, Path, Value, Owner, Attr string
}{
	{"azure-native:network:VirtualNetwork", "enableVmProtection", "false", "azurerm_virtual_network", "vm_protection_enabled"},
	{"azure-native:network:PrivateEndpoint", "subnet.privateEndpointNetworkPolicies", "Disabled", "azurerm_subnet", "private_endpoint_network_policies"},
	{"azure-native:network:PrivateEndpoint", "subnet.privateLinkServiceNetworkPolicies", "Enabled", "azurerm_subnet", "private_link_service_network_policies_enabled"},
	{"azure-native:network:PrivateEndpoint", "customDnsConfigs", "[]", "azurerm_private_endpoint", "custom_dns_configs"},
	{"azure-native:web:WebAppSlot", "identity.type", "None", "azurerm_windows_web_app_slot", "type"},
}

func tables(facts []*rmFacts, rows []fieldRow) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("## Type mapping\n\n")
	w("| azurerm | azure-native | ID template matches path | azurerm SDK models | azure-native API | Update style | Update calls |\n|---|---|---|---|---|---|---|\n")
	for _, f := range facts {
		var calls []string
		for _, c := range f.UpdateCalls {
			calls = append(calls, fmt.Sprintf("%s.%s %s", lastSeg(c.Client), c.Method, c.Verb))
		}
		w("| %s | %s | %v | %s | %s | %s | %s |\n", f.Name, short(f.Native), f.PathMatch,
			strings.Join(f.SDKAPI, ", "), f.NativeAPI, f.UpdateStyle, strings.Join(calls, "; "))
	}

	w("\n## Fields: azurerm Read x write-test outcome\n\n")
	cross(&b, rows, func(r fieldRow) bool { return true }, "All ground-truth fields")
	cross(&b, rows, func(r fieldRow) bool { return r.InVal }, "Validation-fixture leftovers only")

	w("\n## By type\n\n| type | reads | never-reads | unmapped | total |\n|---|---|---|---|---|\n")
	byType := map[string]map[string]int{}
	for _, r := range rows {
		if byType[r.Type] == nil {
			byType[r.Type] = map[string]int{}
		}
		byType[r.Type][r.AzurermRead]++
	}
	for _, t := range sortedKeys(byType) {
		m := byType[t]
		w("| %s | %d | %d | %d | %d |\n", short(t), m["reads"], m["never-reads"], m["unmapped"], m["reads"]+m["never-reads"]+m["unmapped"])
	}

	w("\n## Rules\n\n| rule | fires | tested | no change | changed | precision |\n|---|---|---|---|---|---|\n")
	rule := func(name string, fires func(fieldRow) bool) {
		var n, tested, ok, bad int
		for _, r := range rows {
			if !fires(r) {
				continue
			}
			n++
			switch r.Outcome {
			case NoChange:
				tested++
				ok++
			case Changed:
				tested++
				bad++
			}
		}
		prec := "n/a"
		if tested > 0 {
			prec = fmt.Sprintf("%.0f%%", 100*float64(ok)/float64(tested))
		}
		w("| %s | %d | %d | %d | %d | %s |\n", name, n, tested, ok, bad, prec)
	}
	rule("never-reads AND fresh-put ⇒ omit safe", func(r fieldRow) bool {
		return r.AzurermRead == "never-reads" && strings.HasPrefix(r.UpdateStyle, "fresh-put")
	})
	rule("reads AND fresh-put ⇒ omit safe", func(r fieldRow) bool {
		return r.AzurermRead == "reads" && strings.HasPrefix(r.UpdateStyle, "fresh-put")
	})
	rule("never-reads (any Update) ⇒ omit safe", func(r fieldRow) bool { return r.AzurermRead == "never-reads" })
	rule("reads (any Update) ⇒ omit safe", func(r fieldRow) bool { return r.AzurermRead == "reads" })
	rule("unmapped ⇒ omit safe", func(r fieldRow) bool { return r.AzurermRead == "unmapped" })

	w("\n## Changed-Azure fields\n\n| type | path | azurerm Read | Update | label |\n|---|---|---|---|---|\n")
	for _, r := range rows {
		if r.Outcome == Changed {
			w("| %s | `%s` | %s %s | %s | %s |\n", short(r.Type), r.Path, r.AzurermRead, r.ReadPos, r.UpdateStyle, r.Label)
		}
	}

	w("\n## Group 1: azurerm schema defaults\n\n| type | path | program value | azurerm attribute | Default | DiffSuppressFunc | Computed |\n|---|---|---|---|---|---|---|\n")
	for _, g := range group1 {
		var hit *schemaAttr
		for _, f := range facts {
			if f.Name != g.Owner {
				continue
			}
			for i := range f.Schema {
				if f.Schema[i].Name == g.Attr {
					hit = &f.Schema[i]
					break
				}
			}
		}
		if hit == nil {
			w("| %s | `%s` | %s | `%s` (not in schema) | | | |\n", short(g.Type), g.Path, g.Value, g.Attr)
			continue
		}
		w("| %s | `%s` | %s | `%s` (%s) | %s | %s | %v |\n", short(g.Type), g.Path, g.Value, g.Attr, hit.Pos, code(hit.Default), code(hit.DiffSuppressFunc), hit.Computed)
	}

	w("\n## Schema defaults and DiffSuppressFuncs on mapped ground-truth fields\n\n| type | path | outcome | azurerm attribute | Default | DiffSuppressFunc | Computed |\n|---|---|---|---|---|---|---|\n")
	for _, r := range rows {
		if r.Default == "" && r.DiffSupp == "" {
			continue
		}
		w("| %s | `%s` | %s | `%s` | %s | %s | %v |\n", short(r.Type), r.Path, r.Outcome, r.SchemaAttr, code(r.Default), code(r.DiffSupp), r.Computed)
	}
	return b.String()
}

func cross(b *strings.Builder, rows []fieldRow, keep func(fieldRow) bool, title string) {
	type key struct{ read, style string }
	counts := map[key]map[Outcome]int{}
	for _, r := range rows {
		if !keep(r) {
			continue
		}
		style := r.UpdateStyle
		if style == "" {
			style = "-"
		}
		k := key{r.AzurermRead, style}
		if counts[k] == nil {
			counts[k] = map[Outcome]int{}
		}
		counts[k][r.Outcome]++
	}
	var keys []key
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].read != keys[j].read {
			return keys[i].read < keys[j].read
		}
		return keys[i].style < keys[j].style
	})
	fmt.Fprintf(b, "**%s**\n\n| azurerm Read | Update style | changed Azure | no change | not tested | total |\n|---|---|---|---|---|---|\n", title)
	var tc, tn, tt int
	for _, k := range keys {
		m := counts[k]
		c, n, t := m[Changed], m[NoChange], m[NotTested]
		tc, tn, tt = tc+c, tn+n, tt+t
		fmt.Fprintf(b, "| %s | %s | %d | %d | %d | %d |\n", k.read, k.style, c, n, t, c+n+t)
	}
	fmt.Fprintf(b, "| **total** | | %d | %d | %d | %d |\n\n", tc, tn, tt, tc+tn+tt)
}

func short(t string) string { return t[strings.LastIndex(t, ":")+1:] }

func lastSeg(s string) string { return s[strings.LastIndex(s, "/")+1:] }

func code(s string) string {
	if s == "" {
		return ""
	}
	return "`" + strings.ReplaceAll(s, "|", "\\|") + "`"
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
