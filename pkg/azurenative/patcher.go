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
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/providers"
)

const (
	secretSig    = "4dabf18193072939515e22adb298388d"
	unknownValue = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"
)

// Patcher compares an imported azure-native resource with the program's
// checked inputs. Imports copy the whole GET response into inputs, so the
// comparison runs both ways:
//
//   - Add: the program sets a field the import lacks, and the value is the
//     schema default, the live output, or what field data says Azure's
//     absence means. Without it preview shows a false update or replace.
//   - Drop: the import has a field the program does not set, and omitting it
//     leaves Azure unchanged: the provider re-reads it
//     (maintainSubResourceIfUnset on it or an ancestor) or field data marks
//     it omit_safe, or the REST API spec marks it read-only.
//   - Note: an import-only field the spec marks create-only. It stays in
//     state; Azure cannot change it after creation.
//   - Difference: every other import-only field, and every map-valued field
//     (tags) whose imported keys the program does not keep, since a PUT
//     replaces the whole map. Left in state for preview to show.
type Patcher struct {
	Meta   *Metadata
	Fields *FieldData // nil, or data that applies to Version
	// Spec classifies fields from the REST API spec. Entries apply only when
	// they were generated for the API version Meta gives the type.
	Spec *SpecFields
	// Azurerm labels unverified import-only fields that a pulumi-azure import
	// would not record, for the API version it was generated for. It never
	// drops them.
	Azurerm *AzurermFields
	Version string
}

type walker struct {
	meta    *Metadata
	fields  *FieldData
	spec    *SpecFields
	azurerm *AzurermFields
	typ     string
	api     string
	urn     string
	c       *providers.Corrections
	// self is the ARM resource at the current level: the resource itself at
	// the top, an array element whose id is a child of its parent's, or
	// nothing inside plain objects. Its values are what Azure derives from
	// the ID, so an import-only copy of them can be dropped.
	self armSelf
	// root is the resource's own ARM identity, kept at every level.
	root armSelf
	// pathName is the resource's path parameter input named "name", which
	// is never dropped.
	pathName bool
}

// armSelf is what Azure derives from one resource's ARM ID.
type armSelf struct{ id, name, typ string }

func (p *Patcher) Compare(_ context.Context, req providers.CompareRequest) (providers.Corrections, error) {
	res := p.Meta.Resource(req.Match.Type)
	if res == nil {
		return providers.Corrections{NoFieldData: true, Notes: []string{
			fmt.Sprintf("%s: %s is not in azure-native %s metadata", req.Match.URN, req.Match.Type, p.Version)}}, nil
	}
	if req.Program == nil {
		return providers.Corrections{Notes: []string{fmt.Sprintf(
			"%s: not in the preview, so not compared; \"pulumi preview --json\" leaves out unchanged resources unless run with --show-sames",
			req.Match.URN)}}, nil
	}
	c := providers.Corrections{}
	w := walker{meta: p.Meta, fields: p.Fields, spec: p.Spec, azurerm: p.Azurerm, typ: req.Match.Type, api: res.APIVersion,
		urn: req.Match.URN, c: &c, self: resourceSelf(res, req.Match), pathName: hasPathName(res)}
	w.root = w.self
	if v := p.Fields.APIVersion(req.Match.Type); v != "" && v != res.APIVersion {
		c.Notes = append(c.Notes, fmt.Sprintf(
			"%s: field data is for API version %s, but azure-native %s uses %s; its entries are not applied",
			req.Match.URN, v, p.Version, res.APIVersion))
	}
	w.object("", res.InputProperties(), req.Inputs, req.Program, req.Outputs, false, req.Match.URN)
	c.Changed = len(c.Adds)+len(c.Drops) > 0
	return c, nil
}

func (w walker) object(prefix string, props map[string]*Property, in, prog, out map[string]interface{},
	maintained bool, urn string,
) {
	for _, k := range unionKeys(in, prog) {
		path := joinPath(prefix, k)
		prop := props[k]
		iv, inOK := in[k]
		pv, progOK := prog[k]
		ov, outOK := lookup(out, k)

		if progOK {
			if why := opaque(pv); why != "" {
				w.c.Notes = append(w.c.Notes, fmt.Sprintf("%s: %s is %s in the program; not compared", urn, path, why))
				continue
			}
		}

		switch {
		case progOK && !inOK:
			if reason, evidence, ok := w.explained(path, pv, prop, ov, outOK); ok {
				w.c.Adds = append(w.c.Adds, providers.FieldChange{Path: path, Value: pv, Reason: reason, Evidence: evidence})
			} else {
				w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Program: pv,
					Why: "program sets a value the import lacks"})
			}

		case inOK && !progOK:
			w.importOnly(path, prop, iv, maintained)

		case inOK && progOK:
			if prop.IsMap() {
				if !mapKeepsKeys(pv, iv) {
					w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Imported: iv, Program: pv,
						Why: whyMapReplaced, Fix: mapFix(path, pv, iv)})
				}
				continue
			}
			if prop.IsObjectArray() {
				oa, _ := ov.([]interface{})
				w.array(path, w.meta.ResolveRef(prop.Items.Ref).SDKProperties(), iv, pv, oa, maintained, urn)
				continue
			}
			im, iok := iv.(map[string]interface{})
			pm, pok := pv.(map[string]interface{})
			if !iok || !pok || prop == nil || prop.Ref == "" {
				// Scalars and scalar arrays the program sets: preview shows any
				// change, and it is the program's to make.
				continue
			}
			om, _ := ov.(map[string]interface{})
			inner := w
			inner.self = armSelf{}
			inner.object(path, w.meta.ResolveRef(prop.Ref).SDKProperties(), im, pm, om,
				maintained || prop.MaintainSubResourceIfUnset, urn)
		}
	}
}

// array pairs the elements of an object array the import and the program
// both set, and compares each pair as an object. Elements pair by "name",
// else by "id", when every element on both sides has a distinct one, and by
// position otherwise; the element's path segment says which ("[name=a]",
// "[id=/subscriptions/…]", "[0]"). An element only one side has is reported:
// the PUT sends the program's array as a whole.
//
// The array's own maintainSubResourceIfUnset is not passed down: it covers an
// array the program leaves unset, and here the program sets it.
func (w walker) array(path string, props map[string]*Property, iv, pv interface{}, out []interface{},
	maintained bool, urn string,
) {
	in, iok := iv.([]interface{})
	prog, pok := pv.([]interface{})
	if !iok || !pok {
		return
	}
	key := elementKey(in, prog)
	progUsed := make([]bool, len(prog))
	for i, ie := range in {
		sel := selector(key, ie, i)
		j := findElement(prog, key, ie, i)
		if j < 0 && implicitAccessRule(path, ie) {
			w.c.Drops = append(w.c.Drops, providers.FieldChange{Path: path + sel, Value: ie,
				Reason: "azure-implicit", Evidence: "omission-test"})
			continue
		}
		if j < 0 {
			w.c.Differences = append(w.c.Differences, providers.Difference{Path: path + sel, Imported: ie,
				Why: "imported element the program lacks"})
			continue
		}
		progUsed[j] = true
		im, imOK := ie.(map[string]interface{})
		pm, pmOK := prog[j].(map[string]interface{})
		if !imOK || !pmOK {
			continue
		}
		var om map[string]interface{}
		if k := findElement(out, key, ie, i); k >= 0 {
			om, _ = out[k].(map[string]interface{})
		}
		elem := w
		elem.self = childSelf(w.self, im)
		elem.object(path+sel, props, im, pm, om, maintained, urn)
	}
	for j, pe := range prog {
		if !progUsed[j] {
			w.c.Differences = append(w.c.Differences, providers.Difference{Path: path + selector(key, pe, j),
				Program: pe, Why: "program element the import lacks"})
		}
	}
}

// implicitAccessRule reports whether an element of a site's access
// restrictions is exactly the catch-all rule Azure appends on its own: "Deny
// all" after Allow rules, or "Allow all" when there are none. An update that
// leaves it out keeps it.
func implicitAccessRule(path string, e interface{}) bool {
	steps := parsePath(path)
	if len(steps) == 0 {
		return false
	}
	if k := steps[len(steps)-1].key; k != "ipSecurityRestrictions" && k != "scmIpSecurityRestrictions" {
		return false
	}
	m, ok := e.(map[string]interface{})
	if !ok || m["ipAddress"] != "Any" || !equal(m["priority"], math.MaxInt32) {
		return false
	}
	for k := range m {
		switch k {
		case "name", "action", "description", "ipAddress", "priority":
		default:
			return false
		}
	}
	return (m["name"] == "Deny all" && m["action"] == "Deny") || (m["name"] == "Allow all" && m["action"] == "Allow")
}

// elementKeys are the fields that identify an array element, in order of
// preference.
var elementKeys = []string{"name", "id"}

// elementKey returns the field every element of both arrays has a distinct,
// non-empty string value for, or "" to pair by position.
func elementKey(a, b []interface{}) string {
	for _, k := range elementKeys {
		if distinctKeys(a, k) && distinctKeys(b, k) {
			return k
		}
	}
	return ""
}

func distinctKeys(elems []interface{}, key string) bool {
	seen := map[string]bool{}
	for _, e := range elems {
		v := elementValue(e, key)
		if v == "" || seen[v] || strings.ContainsAny(v, "[]") {
			return false
		}
		seen[v] = true
	}
	return true
}

func elementValue(e interface{}, key string) string {
	m, _ := e.(map[string]interface{})
	v, _ := m[key].(string)
	return v
}

func selector(key string, e interface{}, i int) string {
	if key == "" {
		return "[" + strconv.Itoa(i) + "]"
	}
	return "[" + key + "=" + elementValue(e, key) + "]"
}

// findElement returns the index in elems of the element that pairs with e,
// the i-th element of the other array, or -1.
func findElement(elems []interface{}, key string, e interface{}, i int) int {
	if key == "" {
		if i < len(elems) {
			return i
		}
		return -1
	}
	want := elementValue(e, key)
	for j, c := range elems {
		if elementValue(c, key) == want {
			return j
		}
	}
	return -1
}

func (w walker) importOnly(path string, prop *Property, iv interface{}, maintained bool) {
	entry, hasEntry := w.fields.Lookup(w.typ, w.api, path)
	switch {
	case prop.IsMap():
		w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Imported: iv, Why: whyMapReplaced,
			Fix: setFix(path, iv)})
	case maintained || (prop != nil && prop.MaintainSubResourceIfUnset):
		w.c.Drops = append(w.c.Drops, providers.FieldChange{Path: path, Value: iv,
			Reason: "maintain-sub-resource", Evidence: "metadata"})
	case hasEntry && entry.Category == CategoryOmitSafe:
		w.c.Drops = append(w.c.Drops, providers.FieldChange{Path: path, Value: iv,
			Reason: CategoryOmitSafe, Evidence: entry.Evidence})
	case hasEntry && entry.Category == CategoryOmitKeeps:
		if containsValue(entry.Values, iv, entry.Match) {
			w.c.Drops = append(w.c.Drops, providers.FieldChange{Path: path, Value: iv,
				Reason: CategoryOmitKeeps, Evidence: entry.Evidence})
		} else {
			w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Imported: iv,
				Why: fmt.Sprintf("untested value; omitting kept %s (%s)", formatValues(entry.Values), entry.Evidence)})
		}
	case hasEntry && entry.Category == CategoryOmitChanges:
		w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Imported: iv,
			Why: "omitting changes Azure (" + entry.Evidence + ")", Fix: setFix(path, iv)})
	case w.derived(path, iv):
		w.c.Drops = append(w.c.Drops, providers.FieldChange{Path: path, Value: iv,
			Reason: "derived", Evidence: "arm-id"})
	default:
		w.specOnly(path, iv)
	}
}

// derived reports whether an import-only field at the current level holds
// exactly what Azure derives from the ID: its id, its name, or its type, or
// a web app's or slot's publishing user name.
func (w walker) derived(path string, iv interface{}) bool {
	v, ok := iv.(string)
	if path == "siteConfig.publishingUsername" {
		want := publishingUsername(w.typ, w.root.id)
		return ok && want != "" && v == want
	}
	steps := parsePath(path)
	if !ok || v == "" || w.self.id == "" || len(steps) == 0 {
		return false
	}
	switch steps[len(steps)-1].key {
	case "id":
		return strings.EqualFold(v, w.self.id)
	case "name":
		if len(steps) == 1 && w.pathName {
			return false
		}
		return v == w.self.name
	case "type":
		return w.self.typ != "" && strings.EqualFold(v, w.self.typ)
	}
	return false
}

// publishingUsername is the deployment user name Azure gives a web app,
// "$<site>", or a slot, "$<site>__<slot>", from the names in its ARM ID.
func publishingUsername(typ, id string) string {
	var site, slot string
	segs := strings.Split(strings.Trim(id, "/"), "/")
	for i := 0; i+1 < len(segs); i++ {
		switch {
		case strings.EqualFold(segs[i], "sites"):
			site = segs[i+1]
		case strings.EqualFold(segs[i], "slots"):
			slot = segs[i+1]
		}
	}
	switch {
	case site == "":
		return ""
	case typ == "azure-native:web:WebApp" && slot == "":
		return "$" + site
	case typ == "azure-native:web:WebAppSlot" && slot != "":
		return "$" + site + "__" + slot
	}
	return ""
}

// resourceSelf reads the resource's name from its ID, through the metadata
// path, and its ARM type from the path's literal segments after the last
// "providers".
func resourceSelf(res *Resource, m providers.Match) armSelf {
	src, _ := m.Source.(providers.ImportFileSource)
	if src.ID == "" {
		return armSelf{}
	}
	values := ParseID(res.Path, src.ID)
	ts := strings.Split(strings.Trim(res.Path, "/"), "/")
	if values == nil || len(ts) == 0 || !isParam(ts[len(ts)-1]) {
		return armSelf{}
	}
	self := armSelf{id: src.ID, name: values[strings.ToLower(strings.Trim(ts[len(ts)-1], "{}"))]}
	for i := len(ts) - 2; i >= 0; i-- {
		if strings.EqualFold(ts[i], "providers") {
			var parts []string
			for _, t := range ts[i+1:] {
				if !isParam(t) {
					parts = append(parts, t)
				}
			}
			self.typ = strings.Join(parts, "/")
			break
		}
	}
	return self
}

// childSelf is an array element's own ARM identity, when its imported id is
// "<parent id>/<collection>/<name>"; otherwise the element is a reference to
// something else and nothing is derived.
func childSelf(parent armSelf, elem map[string]interface{}) armSelf {
	id, _ := elem["id"].(string)
	if parent.id == "" || len(id) <= len(parent.id)+1 ||
		!strings.EqualFold(id[:len(parent.id)+1], parent.id+"/") {
		return armSelf{}
	}
	collection, name, ok := strings.Cut(id[len(parent.id)+1:], "/")
	if !ok || collection == "" || name == "" {
		return armSelf{}
	}
	if n, has := elem["name"].(string); has && n != name {
		return armSelf{}
	}
	self := armSelf{id: id, name: name}
	if parent.typ != "" {
		self.typ = parent.typ + "/" + collection
	}
	return self
}

func isParam(seg string) bool { return strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") }

func hasPathName(res *Resource) bool {
	for name, p := range res.PathParams() {
		if name == "name" || (p.Value != nil && p.Value.SdkName == "name") {
			return true
		}
	}
	return false
}

// specOnly classifies an import-only field the metadata and field data say
// nothing about, from the REST API spec.
func (w walker) specOnly(path string, iv interface{}) {
	sf, ok := w.spec.Lookup(w.typ, w.api, path)
	switch {
	case ok && sf.Category == SpecReadOnly:
		w.c.Drops = append(w.c.Drops, providers.FieldChange{Path: path, Value: iv,
			Reason: SpecReadOnly, Evidence: "spec"})
	case ok && sf.Category == SpecCreateOnly:
		w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Imported: iv,
			Why: "create-only in the spec (" + sf.Source + "); kept in state, and a different program value " +
				"would not change Azure", Fix: setFix(path, iv)})
	default:
		why := "unverified"
		// azurerm evidence only labels the field. What azurerm's import
		// records doesn't show that Azure keeps the value when azure-native's
		// update leaves it out, so it is never a reason to drop.
		if ev, ok := w.azurerm.Lookup(w.typ, w.api, path); ok {
			why += "; a pulumi-azure import would not record it (" + ev + ")"
		}
		w.c.Differences = append(w.c.Differences, providers.Difference{Path: path, Imported: iv, Why: why})
	}
}

// explained reports why a program value the import lacks is safe to add: it
// is what Azure already holds.
func (w walker) explained(path string, pv interface{}, prop *Property, ov interface{}, outOK bool,
) (reason, evidence string, ok bool) {
	if outOK && equal(pv, ov) {
		return "matches-output", "outputs", true
	}
	if e, has := w.fields.Lookup(w.typ, w.api, path); has && e.Category == CategoryAbsentMeans && equal(pv, e.Value) {
		return CategoryAbsentMeans, e.Evidence, true
	}
	if prop != nil && prop.Default != nil && equal(pv, prop.Default) {
		return "schema-default", "metadata", true
	}
	// An object the import lacks entirely is explained when every field the
	// program sets in it is.
	pm, isMap := pv.(map[string]interface{})
	if !isMap || len(pm) == 0 || prop == nil || prop.Ref == "" {
		return "", "", false
	}
	props := w.meta.ResolveRef(prop.Ref).SDKProperties()
	om, _ := ov.(map[string]interface{})
	reasons := map[string]string{}
	for _, k := range sortedKeys(pm) {
		cv, cok := lookup(om, k)
		r, e, ok := w.explained(joinPath(path, k), pm[k], props[k], cv, cok)
		if !ok {
			return "", "", false
		}
		reasons[r] = e
	}
	if len(reasons) == 1 {
		for r, e := range reasons {
			return r, e, true
		}
	}
	return "explained-by-fields", "mixed", true
}

// opaque names why a program value cannot be compared, or "".
func opaque(v interface{}) string {
	switch x := v.(type) {
	case string:
		if x == unknownValue {
			return "unknown"
		}
	case map[string]interface{}:
		if _, ok := x[secretSig]; ok {
			return "secret"
		}
	}
	return ""
}

// mapKeepsKeys reports whether the program's map keeps every imported key
// with its value, so a whole-map PUT loses nothing.
func mapKeepsKeys(program, imported interface{}) bool {
	pm, _ := program.(map[string]interface{})
	im, _ := imported.(map[string]interface{})
	for k, v := range im {
		pv, ok := pm[k]
		if !ok || !equal(pv, v) {
			return false
		}
	}
	return true
}

func lookup(m map[string]interface{}, k string) (interface{}, bool) {
	if m == nil {
		return nil, false
	}
	v, ok := m[k]
	return v, ok
}

func unionKeys(a, b map[string]interface{}) []string {
	seen := map[string]bool{}
	for k := range a {
		seen[k] = true
	}
	for k := range b {
		seen[k] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// equal compares JSON-shaped values, treating every numeric representation
// (json.Number, float64, int) by value.
func equal(a, b interface{}) bool {
	return reflect.DeepEqual(normalize(a), normalize(b))
}

func normalize(v interface{}) interface{} {
	switch x := v.(type) {
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case float32:
		return float64(x)
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, e := range x {
			out[k] = normalize(e)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, e := range x {
			out[i] = normalize(e)
		}
		return out
	}
	return v
}

// WriteState applies Adds and Drops to the resource's inputs. Outputs and
// __meta are left alone: azure-native reads them back on refresh.
func (p *Patcher) WriteState(resource map[string]interface{}, c providers.Corrections) error {
	if len(c.Adds) == 0 && len(c.Drops) == 0 {
		return nil
	}
	inputs, _ := resource["inputs"].(map[string]interface{})
	if inputs == nil {
		inputs = map[string]interface{}{}
		resource["inputs"] = inputs
	}
	for _, a := range c.Adds {
		setPath(inputs, a.Path, a.Value)
	}
	for _, d := range c.Drops {
		deletePath(inputs, d.Path)
	}
	return nil
}

// setPath sets the value at path, creating missing objects. A path through
// an array element that is not there changes nothing.
func setPath(m map[string]interface{}, path string, v interface{}) {
	steps := parsePath(path)
	m, last := walkTo(m, steps, true)
	if m != nil && last.sel == "" {
		m[last.key] = v
	}
}

func deletePath(m map[string]interface{}, path string) {
	steps := parsePath(path)
	m, last := walkTo(m, steps, false)
	switch {
	case m == nil:
	case last.sel == "":
		delete(m, last.key)
	default:
		elems, _ := m[last.key].([]interface{})
		if i := elementIndex(elems, last.sel); i >= 0 {
			m[last.key] = append(append([]interface{}{}, elems[:i]...), elems[i+1:]...)
		}
	}
}

// walkTo returns the object that holds the path's last step.
func walkTo(m map[string]interface{}, steps []pathStep, create bool) (map[string]interface{}, pathStep) {
	for _, st := range steps[:len(steps)-1] {
		if st.sel != "" {
			m = elementOf(m[st.key], st.sel)
		} else {
			next, ok := m[st.key].(map[string]interface{})
			if !ok && create {
				next = map[string]interface{}{}
				m[st.key] = next
			}
			m = next
		}
		if m == nil {
			return nil, pathStep{}
		}
	}
	return m, steps[len(steps)-1]
}

// elementOf returns the element of an array that a selector ("name=a",
// "id=…", "0") picks out, or nil.
func elementOf(v interface{}, sel string) map[string]interface{} {
	elems, _ := v.([]interface{})
	i := elementIndex(elems, sel)
	if i < 0 {
		return nil
	}
	m, _ := elems[i].(map[string]interface{})
	return m
}

// elementIndex returns the index of the element a selector picks out, or -1.
func elementIndex(elems []interface{}, sel string) int {
	if key, want, ok := strings.Cut(sel, "="); ok {
		for i, e := range elems {
			if elementValue(e, key) == want {
				return i
			}
		}
		return -1
	}
	i, err := strconv.Atoi(sel)
	if err != nil || i < 0 || i >= len(elems) {
		return -1
	}
	return i
}

// containsValue reports whether v is one of values. With match, object
// values are compared on those subfields only.
func containsValue(values []interface{}, v interface{}, match []string) bool {
	for _, x := range values {
		if len(match) == 0 {
			if equal(x, v) {
				return true
			}
			continue
		}
		xo, ok1 := x.(map[string]interface{})
		vo, ok2 := v.(map[string]interface{})
		if !ok1 || !ok2 {
			continue
		}
		same := true
		for _, k := range match {
			if !equal(xo[k], vo[k]) {
				same = false
				break
			}
		}
		if same {
			return true
		}
	}
	return false
}

func formatValues(values []interface{}) string {
	parts := make([]string, len(values))
	for i, v := range values {
		b, err := json.Marshal(v)
		if err != nil {
			parts[i] = fmt.Sprint(v)
			continue
		}
		parts[i] = string(b)
	}
	return strings.Join(parts, ", ")
}

// setFix asks the program to declare the value Azure holds.
// whyMapReplaced explains a map difference: azure-native PUTs a map such as
// tags whole, so keys only Azure holds are deleted by the next up. Editing
// state would hide that, so the program must declare them.
const whyMapReplaced = "map replaced as whole: an up removes keys the program does not declare"

func setFix(path string, v interface{}) string {
	return fmt.Sprintf("set %s = %s in the program to match Azure", path, compact(v))
}

// mapFix lists the keys a program-set map must add or change to keep what
// Azure holds. Keys the program adds are its own change, and stay.
func mapFix(path string, program, imported interface{}) string {
	pm, _ := program.(map[string]interface{})
	im, _ := imported.(map[string]interface{})
	var parts []string
	for _, k := range sortedKeys(im) {
		pv, ok := pm[k]
		switch {
		case !ok:
			parts = append(parts, fmt.Sprintf("add %s[%q] = %s", path, k, compact(im[k])))
		case !equal(pv, im[k]):
			parts = append(parts, fmt.Sprintf("set %s[%q] = %s", path, k, compact(im[k])))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + " in the program to match Azure"
}
