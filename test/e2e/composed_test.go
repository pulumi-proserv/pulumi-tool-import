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

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
)

// envMockAWSEndpoint names the moto server TestComposedImportIDsAgainstMockedAWS
// runs against, e.g. http://127.0.0.1:5000. Unset skips the test.
const envMockAWSEndpoint = "E2E_MOCK_AWS_ENDPOINT"

const composedProject = "tool-import-composed"

// composedImportIDCases are the resources in testdata/composed whose Pulumi
// import IDs "resolve tf" composes from several Terraform attributes, rather
// than passing the Terraform ID through.
var composedImportIDCases = []struct {
	typ, name string
}{
	{"aws:ec2/route:Route", "igw_route"},
	{"aws:ec2/securityGroupRule:SecurityGroupRule", "sgrule"},
	{"aws:ec2/routeTableAssociation:RouteTableAssociation", "assoc"},
	{"aws:kinesis/stream:Stream", "stream"},
	{"aws:cloudwatch/logStream:LogStream", "ls"},
	{"aws:iam/rolePolicyAttachment:RolePolicyAttachment", "rpa"},
}

// mockedAWSEnv builds the environment for tofu, pulumi and the tool when they
// should talk to the moto server and nothing else. Every inherited AWS_
// variable is dropped and the credentials are fake, so a client that ignores
// the endpoint fails against real AWS rather than acting on it.
func mockedAWSEnv(endpoint string, extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "AWS_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"AWS_ACCESS_KEY_ID=testing",
		"AWS_SECRET_ACCESS_KEY=testing",
		"AWS_REGION=us-west-2",
		"AWS_DEFAULT_REGION=us-west-2",
		"AWS_ENDPOINT_URL="+endpoint,
		"AWS_EC2_METADATA_DISABLED=true",
	)
	return append(env, extra...)
}

// TestComposedImportIDsAgainstMockedAWS proves each composed import ID is one
// the provider accepts and reads back to the resource Terraform created:
// "pulumi import" with it succeeds and the program then previews as "same".
// That is a property of the ID format and the provider, not of AWS, so a moto
// server stands in for the account.
func TestComposedImportIDsAgainstMockedAWS(t *testing.T) {
	endpoint := os.Getenv(envMockAWSEndpoint)
	if endpoint == "" {
		t.Skipf("%s is not set; start a moto server and point it there to run this test", envMockAWSEndpoint)
	}
	if u, err := url.Parse(endpoint); err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatalf("%s=%q: want a loopback URL such as http://127.0.0.1:5000. "+
			"This test sends fake credentials to it and must never reach a real endpoint.",
			envMockAWSEndpoint, endpoint)
	}

	ctx := context.Background()
	requireBinary(t, "tofu")
	requireBinary(t, "pulumi")
	requireGlobalLoginUntouched(t)

	repoRoot := repoRoot(t)
	binPath := buildTool(t, ctx, repoRoot)
	testdata := filepath.Join(repoRoot, "test", "e2e", "testdata")

	tmp := t.TempDir()
	backendDir := filepath.Join(tmp, "backend")
	pulumiHomeDir := filepath.Join(tmp, "pulumi-home")
	for _, dir := range []string{backendDir, pulumiHomeDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	env := mockedAWSEnv(endpoint,
		"PULUMI_BACKEND_URL=file://"+backendDir,
		"PULUMI_CONFIG_PASSPHRASE=",
		"PULUMI_HOME="+pulumiHomeDir,
	)

	tfDir := filepath.Join(tmp, "tf")
	if err := copyDir(filepath.Join(testdata, "composed", "tf"), tfDir); err != nil {
		t.Fatalf("copying tf fixture: %v", err)
	}
	runTofu(t, ctx, tfDir, env, "init", "-input=false")
	runTofu(t, ctx, tfDir, env, "apply", "-auto-approve", "-input=false")

	// The program shares the main fixture's npm dependencies and compiler
	// settings; only Pulumi.yaml and index.ts are its own.
	sharedTS := filepath.Join(testdata, "pulumi-ts")
	pulumiDir := filepath.Join(tmp, "pulumi")
	if err := copyDir(filepath.Join(testdata, "composed", "pulumi-ts"), pulumiDir); err != nil {
		t.Fatalf("copying pulumi fixture: %v", err)
	}
	if err := copyFile(filepath.Join(sharedTS, "tsconfig.json"), filepath.Join(pulumiDir, "tsconfig.json")); err != nil {
		t.Fatalf("copying tsconfig.json: %v", err)
	}
	for _, name := range []string{"package.json", "package-lock.json"} {
		if err := copyFile(filepath.Join(sharedTS, name), filepath.Join(pulumiDir, name)); err != nil {
			t.Fatalf("copying %s: %v", name, err)
		}
	}
	nodeModules := installNodeModules(t, ctx, sharedTS, env)
	if err := os.Symlink(nodeModules, filepath.Join(pulumiDir, "node_modules")); err != nil {
		t.Fatalf("linking node_modules into %s: %v", pulumiDir, err)
	}

	const stackName = "composed"
	runPulumi(t, ctx, pulumiDir, env, "stack", "init", stackName)
	runPulumi(t, ctx, pulumiDir, env, "config", "set", "aws:region", "us-west-2")

	digestPath := filepath.Join(tmp, "tf-digest.json")
	runTool(t, ctx, binPath, repoRoot, env, "digest", "tf",
		"--from", tfDir,
		"--state-file", filepath.Join(tfDir, "terraform.tfstate"),
		"--out", digestPath,
		"--pulumi-stack", stackName,
		"--pulumi-project", composedProject,
		"--project-dir", pulumiDir,
	)

	skeletonPath := filepath.Join(tmp, "import-skeleton.json")
	runPulumi(t, ctx, pulumiDir, env, "preview", "--stack", stackName, "--import-file", skeletonPath)

	filledPath := filepath.Join(tmp, "filled-import.json")
	runTool(t, ctx, binPath, repoRoot, env, "resolve", "tf",
		"--digest", digestPath,
		"--import-file", skeletonPath,
		"--out", filledPath,
		"--mapping-file", filepath.Join(testdata, "composed", "mappings.yaml"),
	)

	runPulumi(t, ctx, pulumiDir, env, "import",
		"--file", filledPath,
		"--stack", stackName,
		"--yes",
		"--generate-code=false",
	)

	ops := runPreviewJSON(t, ctx, pulumiDir, env, stackName).OpsByURN()
	for _, c := range composedImportIDCases {
		urn := expectedURN(composedProject, stackName, c.typ, c.name)
		op, ok := ops[urn]
		if !ok || op == "create" {
			t.Fatalf("%s has no step in the preview (ok=%v) or previews as %q — a composed import "+
				"ID that failed to import, or was left unresolved, previews as \"create\"", urn, ok, op)
		}
		t.Logf("%s previews as %q after import", urn, op)
		if op != "same" {
			logComposedImportDiff(t, ctx, pulumiDir, stackName, env, c.typ, c.name)
			t.Errorf("%s previews as %q, not \"same\" — a wrong-but-accepted composed import ID "+
				"still imports (pulumi import does not validate the ID against reality), but the "+
				"resource then disagrees with what Terraform created; run \"pulumi preview --diff\" "+
				"to see which attribute differs", urn, op)
		}
	}

	assertComposedRouteID(t, digestPath, filledPath)
}

// assertComposedRouteID pins that composeTFRoute ran, joining the route table
// ID onto the destination CIDR, rather than only that the import succeeded.
func assertComposedRouteID(t *testing.T, digestPath, filledPath string) {
	t.Helper()

	digest, err := pkg.LoadDigest(digestPath)
	if err != nil {
		t.Fatalf("loading digest %s: %v", digestPath, err)
	}
	var rtbID string
	for _, r := range digest.RootResources {
		if r.TerraformAddress == "aws_route_table.rt" {
			rtbID = r.ImportID
		}
	}
	if rtbID == "" {
		t.Fatalf("digest has no ImportID for aws_route_table.rt — cannot pin the composed route ID")
	}
	wantRouteID := rtbID + "_0.0.0.0/0"

	data, err := os.ReadFile(filledPath)
	if err != nil {
		t.Fatalf("reading filled import file %s: %v", filledPath, err)
	}
	var importFile pkg.ImportFile
	if err := json.Unmarshal(data, &importFile); err != nil {
		t.Fatalf("parsing filled import file %s: %v", filledPath, err)
	}
	for _, r := range importFile.Resources {
		if r.Name == "igw_route" && r.Type == "aws:ec2/route:Route" {
			if r.ID != wantRouteID {
				t.Errorf("the \"igw_route\" import entry has ID %q, want %q", r.ID, wantRouteID)
			} else {
				t.Logf("confirmed the composed route import ID is %q", r.ID)
			}
			return
		}
	}
	t.Fatalf("filled import file has no entry named %q", "igw_route")
}
