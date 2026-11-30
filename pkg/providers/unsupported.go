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

// Unsupported is the strategy for packages with no implementation: every
// capability is nil, so callers skip the step instead of applying another
// provider's rules.
type Unsupported struct{}

func (Unsupported) Package() string { return "" }

func (Unsupported) Open(context.Context, OpenRequest) (Provider, error) {
	return unsupportedProvider{}, nil
}

type unsupportedProvider struct{}

func (unsupportedProvider) ImportIDs() ImportIDResolver         { return nil }
func (unsupportedProvider) Importability() ImportabilityChecker { return nil }
func (unsupportedProvider) Patcher() StatePatcher               { return nil }
