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

import "context"

// SourceRecord is a source's own record of a cloud resource (a Terraform
// digest resource, a CloudFormation resource, an import-file entry).
// Strategies type-assert the kinds they understand.
type SourceRecord interface{ Kind() string }

// ProgramSource is a resource of the Pulumi program, read from its preview:
// the program's checked inputs, and the import ID of its entry in the import
// file being filled. Native
// providers such as azure-native compose import IDs from these inputs.
type ProgramSource struct {
	ID     string                 // the entry's import ID; "" when not yet known
	Inputs map[string]interface{} // the program's inputs; nil without a preview
	// InputDeps maps an input to the entries in the same import file that
	// the preview says it depends on (propertyDependencies).
	InputDeps map[string][]*Match
}

func (ProgramSource) Kind() string { return SourceProgram }

// Source kinds, as SourceRecord.Kind returns them.
const (
	SourceTF        = "tf"
	SourceCFN       = "cfn"
	SourceCFNImport = "cfn-import"
	SourceProgram   = "program"
)

// SourceAware is implemented by strategies that understand only some
// sources. A strategy without it accepts every source.
type SourceAware interface {
	Accepts(kind string) bool
}

// Accepts reports whether s works from the given source kind.
func Accepts(s Strategy, kind string) bool {
	if a, ok := s.(SourceAware); ok {
		return a.Accepts(kind)
	}
	return true
}

// DescribeSource names a source kind for messages: "from Terraform state".
func DescribeSource(kind string) string {
	switch kind {
	case SourceTF:
		return "from Terraform state"
	case SourceCFN, SourceCFNImport:
		return "from CloudFormation"
	case SourceProgram:
		return "from the program"
	}
	return "from " + kind
}

// Match pairs a Pulumi resource with what the source knows about it.
type Match struct {
	URN, Name, Type string // Type is the Pulumi type token
	Parent          *Match
	Source          SourceRecord // nil when the source has no record for this resource
	ProviderRef     string       // the state resource's "provider" reference
}

// OpenRequest binds a strategy to one provider version.
type OpenRequest struct {
	Version   string            // explicit Pulumi provider version; "" resolves from Providers
	Providers map[string]string // the digest's provider pins
}

// Strategy is the per-package behaviour, opened once per provider version.
type Strategy interface {
	Package() string
	Open(ctx context.Context, req OpenRequest) (Provider, error)
}

// Provider exposes optional capabilities; nil means the step is not
// supported for this provider.
type Provider interface {
	ImportIDs() ImportIDResolver
	Importability() ImportabilityChecker
	Patcher() StatePatcher
}

// ImportID is a composed import ID and where it came from.
type ImportID struct{ ID, Evidence, Warning string }

// ImportIDResolver composes the ID "pulumi import" expects.
type ImportIDResolver interface {
	// ok is false when the provider has no rule for the type; the caller
	// leaves the ID unchanged.
	ImportID(ctx context.Context, m Match) (id ImportID, ok bool, err error)
}

// Support is the verdict on whether a resource type can be imported.
type Support int

const (
	SupportUnknown Support = iota
	SupportYes
	SupportNo
)

// ImportabilityChecker reports whether a resource type can be imported.
type ImportabilityChecker interface {
	Importable(ctx context.Context, resourceType string) (Support, string)
}

// CompareRequest is one imported resource to compare against its source
// and, when available, the program.
type CompareRequest struct {
	Match   Match
	Inputs  map[string]interface{}
	Outputs map[string]interface{}
	Program map[string]interface{} // nil when no preview was supplied
}

// FieldChange is one field a strategy adds to or drops from state.
type FieldChange struct {
	Path     string // dotted, e.g. "subnet.privateEndpointNetworkPolicies"
	Value    interface{}
	Reason   string // e.g. "not_read", "schema-default", "omit_safe"
	Evidence string // e.g. "fields-file", "metadata", "write-test"
}

// Difference is a field left for preview to show.
type Difference struct {
	Path              string
	Imported, Program interface{}
	Why               string
	// Fix is the program change that clears the difference by matching what
	// Azure holds, when one is known; "" otherwise.
	Fix string `json:",omitempty"`
}

// Tally carries the counters patch-state reports.
type Tally struct {
	FromSource, FromDefaults, SkippedSensitive, SkippedFalsySuppressed int
	DeltaValidated, DeltaFailed                                        bool
}

// Corrections is what Compare decided for one resource.
type Corrections struct {
	Adds        []FieldChange
	Drops       []FieldChange
	Differences []Difference
	Notes       []string
	Changed     bool // WriteState would change inputs or outputs
	NoFieldData bool // the provider has no field data for this type
	Tally       Tally
	State       interface{} // strategy-private data handed back to WriteState
}

// StatePatcher computes and writes state corrections. Compare has no side
// effects on the request maps; WriteState is the only call that writes.
type StatePatcher interface {
	Compare(ctx context.Context, req CompareRequest) (Corrections, error)
	WriteState(resource map[string]interface{}, c Corrections) error
}
