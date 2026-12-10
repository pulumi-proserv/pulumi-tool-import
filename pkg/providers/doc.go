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

// Package providers separates where resources come from from where they
// land. Sources (Terraform, CloudFormation) produce Matches: a Pulumi
// resource paired with the source's record of it. A Strategy, chosen by the
// package prefix of the resource's type token, decides what the destination
// provider needs: how to compose its import ID, whether the type can be
// imported, and which state corrections make a post-import preview show only
// real differences. A package with no strategy gets Unsupported, whose
// capabilities are all nil, so callers skip the step rather than apply
// another provider's rules.
package providers
