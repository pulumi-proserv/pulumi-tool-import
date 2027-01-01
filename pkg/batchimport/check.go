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

package batchimport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/pulumi/pulumi/sdk/v3/go/auto/optimport"
)

// Previewer runs pulumi import --preview-only: the provider reads each
// resource as the real import would, and nothing is written to state.
type Previewer interface {
	// PreviewBatch returns the preview's diagnostics, and an error when the
	// preview failed.
	PreviewBatch(ctx context.Context, rs []*optimport.ImportResource, nameTable map[string]string) ([]Diagnostic, error)
}

// Diagnostic is one entry of the diagnostics list that pulumi import --json
// prints. URN is empty for messages about the whole operation.
type Diagnostic struct {
	URN      string `json:"urn"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// decodeDiagnostics reads the diagnostics from pulumi import --json output.
func decodeDiagnostics(out []byte) ([]Diagnostic, error) {
	i := bytes.IndexByte(out, '{')
	if i < 0 {
		return nil, fmt.Errorf("no JSON in pulumi output")
	}
	var doc struct {
		Diagnostics []Diagnostic `json:"diagnostics"`
	}
	if err := json.NewDecoder(bytes.NewReader(out[i:])).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decoding pulumi output: %w", err)
	}
	return doc.Diagnostics, nil
}

// CheckFailure is a resource whose read failed in a preview-only import. Key
// is zero when the error is not about one resource, e.g. the provider
// could not start; it then applies to every resource in the batch.
type CheckFailure struct {
	Key ResourceKey
	ID  string
	// Permission is the action the cloud said the caller lacks, when the
	// error names one.
	Permission string
	Err        string
}

// permissionPatterns pull the missing action out of a cloud's access-denied
// error.
var permissionPatterns = []*regexp.Regexp{
	// Azure: "... does not have authorization to perform action
	// 'Microsoft.Web/sites/config/list/action' over scope ..."
	regexp.MustCompile(`authorization to perform action '([^']+)'`),
	// AWS: "... is not authorized to perform: ec2:DescribeVpcs on resource ..."
	regexp.MustCompile(`not authorized to perform: ([A-Za-z0-9-]+:[A-Za-z0-9*]+)`),
}

// MissingPermission returns the action an access-denied error names, or "".
func MissingPermission(errText string) string {
	for _, p := range permissionPatterns {
		if m := p.FindStringSubmatch(errText); m != nil {
			return m[1]
		}
	}
	return ""
}

// Check runs a preview-only import of file's resources in batches and
// returns the resources whose read fails, matched by URN from the preview's
// diagnostics.
func Check(ctx context.Context, p Previewer, file *ImportFile, batchSize int, progress io.Writer) []CheckFailure {
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	var components, importable []*optimport.ImportResource
	for _, r := range file.Resources {
		if r.Component {
			components = append(components, r)
		} else {
			importable = append(importable, r)
		}
	}
	batches := (len(importable) + batchSize - 1) / batchSize
	var failures []CheckFailure
	for start := 0; start < len(importable); start += batchSize {
		batch := importable[start:min(start+batchSize, len(importable))]
		if progress != nil {
			fmt.Fprintf(progress, "Checking batch %d/%d (%d resources)\n", start/batchSize+1, batches, len(batch))
		}
		diags, err := p.PreviewBatch(ctx, withComponents(components, batch...), file.NameTable)
		if err == nil {
			continue
		}
		failures = append(failures, batchFailures(batch, diags, err)...)
	}
	return failures
}

// batchFailures ties a failed preview's error diagnostics to the resources
// they name. When none names a resource, the failure is reported once for
// the batch.
func batchFailures(batch []*optimport.ImportResource, diags []Diagnostic, err error) []CheckFailure {
	byKey := map[ResourceKey][]string{}
	var general []string
	for _, d := range diags {
		if d.Severity != "error" {
			continue
		}
		if k, ok := keyFromURN(d.URN); ok {
			byKey[k] = append(byKey[k], d.Message)
		} else {
			general = append(general, d.Message)
		}
	}
	var failures []CheckFailure
	for _, r := range batch {
		msgs := byKey[keyOf(r)]
		if len(msgs) == 0 {
			continue
		}
		failures = append(failures, CheckFailure{
			Key: keyOf(r), ID: r.ID,
			Permission: MissingPermission(strings.Join(msgs, "\n")),
			Err:        cleanMessage(msgs[0]),
		})
	}
	if len(failures) > 0 {
		return failures
	}
	text := err.Error()
	if len(general) > 0 {
		text = strings.Join(general, "\n")
	}
	return []CheckFailure{{Permission: MissingPermission(text), Err: cleanMessage(text)}}
}

// keyFromURN returns the type and name a resource URN ends with. A child's
// type segment lists its parents' types first, separated by "$".
func keyFromURN(urn string) (ResourceKey, bool) {
	parts := strings.Split(urn, "::")
	if len(parts) < 4 || !strings.HasPrefix(urn, "urn:pulumi:") {
		return ResourceKey{}, false
	}
	typ := parts[len(parts)-2]
	if i := strings.LastIndex(typ, "$"); i >= 0 {
		typ = typ[i+1:]
	}
	return ResourceKey{Type: typ, Name: parts[len(parts)-1]}, true
}

// cleanMessage returns a diagnostic's first line without the "error:"
// prefix and the bridge's source-location prefix. A multi-error list
// ("1 error occurred:\n\t* ...") is joined onto that line first.
func cleanMessage(msg string) string {
	msg = strings.TrimSpace(strings.ReplaceAll(msg, "\n\t* ", " "))
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	msg = strings.TrimSpace(strings.TrimPrefix(msg, "error:"))
	if _, rest, ok := strings.Cut(msg, "sdk.helper_schema: "); ok {
		msg = rest
	}
	return msg
}
