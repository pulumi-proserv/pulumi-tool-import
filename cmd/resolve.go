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

package cmd

import "github.com/spf13/cobra"

func newResolveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resolve",
		Short: "Fill a Pulumi import file from a Terraform (tf) or CloudFormation (cfn) digest, or from the program",
	}
	addStrictFlag(cmd)
	cmd.AddCommand(newResolveTfCmd())
	cmd.AddCommand(newResolveCfnCmd())
	cmd.AddCommand(newResolveProgramCmd())
	cmd.AddCommand(renamed(newResolveProgramCmd(), "import-file", "resolve program"))
	return cmd
}

func init() { rootCmd.AddCommand(newResolveCmd()) }
