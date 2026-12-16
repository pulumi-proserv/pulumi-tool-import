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

// TestAzurermBridgedImport creates and destroys real Azure infrastructure,
// reading ARM_* credentials from the environment, for example:
//
//	esc run team-ce/azure/team-ce -- go test -count=1 -tags e2e ./test/e2e/ \
//	    -run TestAzurermBridgedImport -v -timeout 50m
//
// An OIDC token from ESC lives an hour, and "tofu destroy" in t.Cleanup needs
// it, so keep the -timeout under that. Start the test detached: a killed
// process skips t.Cleanup, and the recovery message it would print is the
// only record of where the Terraform state is.
package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const azurePulumiProject = "tool-import-azure-e2e"

func TestAzurermBridgedImport(t *testing.T) {
	t.Parallel() // alongside TestAzureClickOpsImport in the Azure e2e job
	ctx := context.Background()

	creds := azureCredentialsFromEnv()
	if missing := creds.missing(); missing != "" {
		t.Skipf("no Azure credentials (%s unset); run under esc run team-ce/azure/team-ce", missing)
	}
	requireBinary(t, "tofu")
	requireBinary(t, "pulumi")
	requireBinary(t, "npm")
	requireGlobalLoginUntouched(t)

	repoRoot := repoRoot(t)
	binPath := buildTool(t, ctx, repoRoot)

	// Not t.TempDir(): the Terraform state must survive a failed teardown.
	tfRoot, err := os.MkdirTemp("", "pulumi-tool-import-azure-e2e-tf-")
	if err != nil {
		t.Fatalf("creating tf working directory: %v", err)
	}
	tfDir := filepath.Join(tfRoot, "tf")
	if err := copyDir(filepath.Join(repoRoot, "test", "e2e", "testdata", "azurerm"), tfDir); err != nil {
		t.Fatalf("copying azurerm fixture: %v", err)
	}

	tmpRoot := t.TempDir()
	backendDir := filepath.Join(tmpRoot, "backend")
	pulumiHomeDir := filepath.Join(tmpRoot, "pulumi-home")
	for _, dir := range []string{backendDir, pulumiHomeDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	runID := newRunID()
	resourceGroup := "pti-e2e-" + runID
	t.Logf("run ID %s: fixture resource group %s", runID, resourceGroup)
	env := sanitizedEnv(
		"PULUMI_BACKEND_URL=file://"+backendDir,
		"PULUMI_CONFIG_PASSPHRASE=",
		"PULUMI_HOME="+pulumiHomeDir,
		"TF_VAR_run_id="+runID,
	)

	pulumiFixtureDir := filepath.Join(repoRoot, "test", "e2e", "testdata", "pulumi-azure-ts")
	nodeModulesDir := installNodeModules(t, ctx, pulumiFixtureDir, env)

	runTofu(t, ctx, tfDir, env, "init", "-input=false")
	t.Cleanup(func() {
		out, err := runTofuCombined(ctx, tfDir, env, "destroy", "-auto-approve", "-input=false")
		if err == nil {
			if rmErr := os.RemoveAll(tfRoot); rmErr != nil {
				t.Logf("removing %s: %v", tfRoot, rmErr)
			}
		} else {
			t.Errorf("RECOVERY: the Terraform state is preserved at %s — re-run\n"+
				"    esc run team-ce/azure/team-ce -- env TF_VAR_run_id=%s tofu -chdir=%s destroy -auto-approve\n"+
				"once the cause below is resolved, or delete resource group %s. Delete that directory afterwards.",
				tfDir, runID, tfDir, resourceGroup)
			t.Errorf("tofu destroy failed:\n%v\n%s", err, out)
		}
		verifyAzureResourcesGone(t, ctx, creds, resourceGroup, runID)
	})
	runTofu(t, ctx, tfDir, env, "apply", "-auto-approve", "-input=false")

	pulumiDir := filepath.Join(t.TempDir(), "pulumi")
	if err := copyDir(pulumiFixtureDir, pulumiDir); err != nil {
		t.Fatalf("copying pulumi fixture: %v", err)
	}
	if err := os.Symlink(nodeModulesDir, filepath.Join(pulumiDir, "node_modules")); err != nil {
		t.Fatalf("linking node_modules into %s: %v", pulumiDir, err)
	}
	digestTFDir := filepath.Join(t.TempDir(), "tf")
	if err := copyTerraformDir(tfDir, digestTFDir); err != nil {
		t.Fatalf("copying terraform fixture: %v", err)
	}

	const stackName = "e2e"
	runPulumi(t, ctx, pulumiDir, env, "stack", "init", stackName)
	runPulumi(t, ctx, pulumiDir, env, "config", "set", "--stack", stackName, "e2e:runId", runID)

	digestPath := filepath.Join(t.TempDir(), "tf-digest.json")
	runTool(t, ctx, binPath, repoRoot, env, "digest", "tf",
		"--from", digestTFDir,
		"--state-file", filepath.Join(digestTFDir, "terraform.tfstate"),
		"--out", digestPath,
		"--pulumi-stack", stackName,
		"--pulumi-project", azurePulumiProject,
		"--project-dir", pulumiDir,
	)

	skeletonPath := filepath.Join(t.TempDir(), "import-skeleton.json")
	runPulumi(t, ctx, pulumiDir, env, "preview", "--stack", stackName, "--import-file", skeletonPath)

	filledPath := filepath.Join(t.TempDir(), "filled-import.json")
	mappingsPath := filepath.Join(repoRoot, "test", "e2e", "testdata", "azurerm-mappings.yaml")
	out, err := runToolAllowFail(t, ctx, binPath, repoRoot, env, "resolve", "tf",
		"--digest", digestPath,
		"--import-file", skeletonPath,
		"--out", filledPath,
		"--mapping-file", mappingsPath,
	)
	if err != nil {
		t.Fatalf("resolve tf: %v\n%s", err, out)
	}
	for _, unwanted := range []string{"Unverified:", "WARNING", "set it by hand", "not composed"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("resolve tf output contains %q; want every ID resolved and catalog-verified", unwanted)
		}
	}
	assertEveryImportIDFilled(t, filledPath, resourceGroup)
	assertProgramResolvesSameIDs(t, ctx, binPath, repoRoot, pulumiDir, env, stackName, skeletonPath, filledPath)

	runPulumi(t, ctx, pulumiDir, env, "import",
		"--file", filledPath,
		"--stack", stackName,
		"--yes",
		"--generate-code=false",
	)

	out, err = runToolAllowFail(t, ctx, binPath, repoRoot, env, "patch-state", "tf",
		"--digest", digestPath,
		"--mapping-file", mappingsPath,
		// No --fields: the azure field data is built into the binary.
		"--config-dir", digestTFDir,
		"--project-dir", pulumiDir,
		"--stack", stackName,
		"--backup-dir", t.TempDir(),
	)
	if err != nil {
		t.Fatalf("patch-state tf: %v\n%s", err, out)
	}
	if !strings.Contains(out, "0 outstanding change(s) remain") {
		t.Errorf("patch-state tf did not report a clean preview:\n%s", out)
	}

	preview := runPreviewJSON(t, ctx, pulumiDir, env, stackName)
	for urn, op := range preview.OpsByURN() {
		if op != "same" {
			t.Errorf("after patch-state: %s previews as %q, want \"same\"", urn, op)
		}
	}
	if len(preview.Steps) == 0 {
		t.Errorf("after patch-state: preview has no steps")
	}
}

func assertEveryImportIDFilled(t *testing.T, path, resourceGroup string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	file, err := parseImportIDs(data)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	if len(file) == 0 {
		t.Fatalf("%s has no resources", path)
	}
	for name, id := range file {
		if !strings.Contains(strings.ToLower(id), "/resourcegroups/"+strings.ToLower(resourceGroup)) {
			t.Errorf("import entry %s has ID %q, want an ARM ID in resource group %s", name, id, resourceGroup)
		}
	}
}

// assertProgramResolvesSameIDs resolves the skeleton again from the
// program alone, as for resources built by hand, and requires the same IDs
// that resolve tf took from the Terraform state.
func assertProgramResolvesSameIDs(t *testing.T, ctx context.Context, binPath, repoRoot, pulumiDir string,
	env []string, stackName, skeletonPath, fromTFPath string,
) {
	t.Helper()
	previewPath := filepath.Join(t.TempDir(), "program-preview.json")
	cmd := exec.CommandContext(ctx, "pulumi", "preview", "--json", "--stack", stackName)
	cmd.Dir = pulumiDir
	cmd.Env = env
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("pulumi preview --json: %v", err)
	}
	if err := os.WriteFile(previewPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	fromProgramPath := filepath.Join(t.TempDir(), "program-import.json")
	out, err := runToolAllowFail(t, ctx, binPath, repoRoot, env, "resolve", "program",
		"--import-file", skeletonPath,
		"--preview-json", previewPath,
		"--out", fromProgramPath,
	)
	if err != nil {
		t.Fatalf("resolve program: %v\n%s", err, out)
	}
	want := readImportIDs(t, fromTFPath)
	got := readImportIDs(t, fromProgramPath)
	for name, id := range want {
		if !strings.EqualFold(got[name], id) {
			t.Errorf("resolve program: %s has ID %q, want %q (from the Terraform state)", name, got[name], id)
		}
	}
	if t.Failed() {
		t.Logf("resolve program output:\n%s", out)
	}
}

func readImportIDs(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	ids, err := parseImportIDs(data)
	if err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	return ids
}
