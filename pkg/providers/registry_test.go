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
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeStrategy struct{ pkg string }

func (f fakeStrategy) Package() string { return f.pkg }
func (f fakeStrategy) Open(context.Context, OpenRequest) (Provider, error) {
	return nil, nil
}

func TestPackageOf(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"aws:s3/bucket:Bucket":        "aws",
		"azure-native:network:Subnet": "azure-native",
		"pulumi:providers:aws":        "pulumi",
		"nocolon":                     "",
		"":                            "",
	} {
		assert.Equal(t, want, PackageOf(in), in)
	}
}

func TestLookup_Registered(t *testing.T) {
	t.Parallel()
	aws := fakeStrategy{pkg: "aws"}
	r := NewRegistry(aws)
	assert.Equal(t, aws, r.Lookup("aws:s3/bucket:Bucket"))
}

func TestLookup_UnknownReturnsUnsupported(t *testing.T) {
	t.Parallel()
	r := NewRegistry(fakeStrategy{pkg: "aws"})
	s := r.Lookup("gcp:storage/bucket:Bucket")
	require.IsType(t, Unsupported{}, s)

	p, err := s.Open(context.Background(), OpenRequest{})
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Nil(t, p.ImportIDs())
	assert.Nil(t, p.Importability())
	assert.Nil(t, p.Patcher())
}

func TestNewRegistry_DuplicatePackagePanics(t *testing.T) {
	t.Parallel()
	assert.Panics(t, func() {
		NewRegistry(fakeStrategy{pkg: "aws"}, fakeStrategy{pkg: "aws"})
	})
}

type tfOnly struct{ Unsupported }

func (tfOnly) Accepts(kind string) bool { return kind == SourceTF }

func TestAccepts(t *testing.T) {
	t.Parallel()
	assert.True(t, Accepts(Unsupported{}, SourceImportFile), "a strategy without SourceAware accepts every source")
	assert.True(t, Accepts(tfOnly{}, SourceTF))
	assert.False(t, Accepts(tfOnly{}, SourceImportFile))
}
