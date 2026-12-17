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
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/pulumi/pulumi/sdk/v3/go/auto/optimport"
)

// Previewer runs pulumi import --preview-only: the provider reads each
// resource as the real import would, and nothing is written to state.
type Previewer interface {
	PreviewBatch(ctx context.Context, rs []*optimport.ImportResource, nameTable map[string]string) error
}

// CheckFailure is a resource whose read failed in a preview-only import.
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
// returns the resources whose read fails. A batch that fails is retried one
// resource at a time, so each failure is tied to its resource.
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
		if p.PreviewBatch(ctx, withComponents(components, batch...), file.NameTable) == nil {
			continue
		}
		for _, r := range batch {
			err := p.PreviewBatch(ctx, withComponents(components, r), file.NameTable)
			if err == nil {
				continue
			}
			text := err.Error()
			failures = append(failures, CheckFailure{
				Key: keyOf(r), ID: r.ID, Permission: MissingPermission(text), Err: firstErrorLine(text),
			})
		}
	}
	return failures
}

// firstErrorLine picks the most useful line of a pulumi error: the first
// that mentions an error, else the first non-empty one.
func firstErrorLine(text string) string {
	var first string
	for _, l := range strings.Split(text, "\n") {
		// Progress rows start with an operation symbol such as "=" or "+".
		l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "=+-~ "))
		if l == "" {
			continue
		}
		if first == "" {
			first = l
		}
		if strings.Contains(strings.ToLower(l), "error") && !strings.HasPrefix(l, "code:") {
			return l
		}
	}
	return first
}
