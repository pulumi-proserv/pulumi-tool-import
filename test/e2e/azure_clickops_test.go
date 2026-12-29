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

//go:build e2e

// TestAzureClickOpsImport creates real Azure resources with az CLI commands,
// as someone working by hand would, then adopts them into a pulumi-azure
// program with no Terraform state: resolve program, pulumi import,
// patch-state program. It reads ARM_* credentials from the environment:
//
//	esc run team-ce/azure/team-ce -- go test -count=1 -tags e2e ./test/e2e/ \
//	    -run TestAzureClickOpsImport -v -timeout 40m
//
// az runs with its own AZURE_CONFIG_DIR, so it never touches the caller's
// az login.
package e2e

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg"
)

// clickOpsUnreturned are the inputs the program sets that Azure never
// returns. patch-state program must report them and leave them unset, so
// they are the only differences the final preview may show.
var clickOpsUnreturned = []string{"administratorLoginPassword"}

func TestAzureClickOpsImport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	creds := azureCredentialsFromEnv()
	if missing := creds.missing(); missing != "" {
		t.Skipf("no Azure credentials (%s unset); run under esc run team-ce/azure/team-ce", missing)
	}
	requireBinary(t, "az")
	requireBinary(t, "pulumi")
	requireBinary(t, "npm")
	requireGlobalLoginUntouched(t)

	repoRoot := repoRoot(t)
	binPath := buildTool(t, ctx, repoRoot)

	tmpRoot := t.TempDir()
	backendDir := filepath.Join(tmpRoot, "backend")
	pulumiHomeDir := filepath.Join(tmpRoot, "pulumi-home")
	azConfigDir := filepath.Join(tmpRoot, "azure")
	for _, dir := range []string{backendDir, pulumiHomeDir, azConfigDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	// Its own run ID: TestAzurermBridgedImport runs alongside with newRunID's,
	// and each test's teardown check flags any other group carrying its tag.
	// The workflow's emergency teardown looks for both.
	runID := newRunID() + "-co"
	resourceGroup := "pti-co-" + runID
	t.Logf("run ID %s: resource group %s", runID, resourceGroup)
	env := sanitizedEnv(
		"PULUMI_BACKEND_URL=file://"+backendDir,
		"PULUMI_CONFIG_PASSPHRASE=",
		"PULUMI_HOME="+pulumiHomeDir,
		"AZURE_CONFIG_DIR="+azConfigDir,
		"AZURE_CORE_ONLY_SHOW_ERRORS=true",
	)

	pulumiFixtureDir := filepath.Join(repoRoot, "test", "e2e", "testdata", "pulumi-azure-clickops-ts")
	nodeModulesDir := installNodeModules(t, ctx, pulumiFixtureDir, env)

	azLogin(t, ctx, env, creds)
	password := clickOpsPassword(t)
	createClickOpsResources(t, ctx, env, creds, resourceGroup, runID, password)

	pulumiDir := filepath.Join(t.TempDir(), "pulumi")
	if err := copyDir(pulumiFixtureDir, pulumiDir); err != nil {
		t.Fatalf("copying pulumi fixture: %v", err)
	}
	if err := os.Symlink(nodeModulesDir, filepath.Join(pulumiDir, "node_modules")); err != nil {
		t.Fatalf("linking node_modules into %s: %v", pulumiDir, err)
	}
	const stackName = "e2e"
	runPulumi(t, ctx, pulumiDir, env, "stack", "init", stackName)
	runPulumi(t, ctx, pulumiDir, env, "config", "set", "--stack", stackName, "e2e:runId", runID)
	runPulumi(t, ctx, pulumiDir, env, "config", "set", "--stack", stackName, "--secret", "e2e:sqlAdminPassword", password)

	// The documented flow (skills/pulumi-clickops-import).
	skeletonPath := filepath.Join(t.TempDir(), "import.json")
	runPulumi(t, ctx, pulumiDir, env, "preview", "--stack", stackName, "--import-file", skeletonPath)
	programPreview := writePreviewJSON(t, ctx, pulumiDir, env, stackName, false)

	filledPath := filepath.Join(t.TempDir(), "imports-ready.json")
	out, err := runToolAllowFail(t, ctx, binPath, repoRoot, env, "resolve", "program",
		"--import-file", skeletonPath,
		"--preview-json", programPreview,
		"--subscription", creds.subscriptionID,
		"--out", filledPath,
		"--strict",
	)
	if err != nil {
		t.Fatalf("resolve program: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Unresolved:  0") {
		t.Errorf("resolve program left IDs unresolved:\n%s", out)
	}
	assertEveryImportIDFilled(t, filledPath, resourceGroup)
	assertImportCheck(t, ctx, binPath, repoRoot, pulumiDir, env, stackName, filledPath)

	runPulumi(t, ctx, pulumiDir, env, "import",
		"--file", filledPath,
		"--stack", stackName,
		"--yes",
		"--generate-code=false",
	)

	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, pulumiOutput(t, ctx, pulumiDir, env, "stack", "export", "--stack", stackName), 0o600); err != nil {
		t.Fatal(err)
	}
	importedPreview := writePreviewJSON(t, ctx, pulumiDir, env, stackName, true)
	patchedPath := filepath.Join(t.TempDir(), "patched.json")
	out, err = runToolAllowFail(t, ctx, binPath, repoRoot, env, "patch-state", "program",
		"--state", statePath,
		"--preview-json", importedPreview,
		"--out", patchedPath,
		"--strict",
	)
	if err != nil {
		t.Fatalf("patch-state program: %v\n%s", err, out)
	}
	for _, field := range clickOpsUnreturned {
		if !strings.Contains(out, "report  "+field+": the cloud never returns this field") {
			t.Errorf("patch-state program did not report %s as a value the cloud never returns:\n%s", field, out)
		}
	}
	runPulumi(t, ctx, pulumiDir, env, "stack", "import", "--stack", stackName, "--file", patchedPath)

	preview := runPreviewJSON(t, ctx, pulumiDir, env, stackName)
	for _, step := range preview.Steps {
		switch {
		case step.Op == "same":
		case step.Op == "update" && onlyUnreturned(step.DiffReasons):
			t.Logf("expected update on %s: %v (the program's value for a field Azure never returns)",
				step.URN, step.DiffReasons)
		default:
			t.Errorf("after patch-state program: %s previews as %q (diff %v); want \"same\", "+
				"or an update only on %v", step.URN, step.Op, step.DiffReasons, clickOpsUnreturned)
		}
	}
	if len(preview.Steps) == 0 {
		t.Errorf("after patch-state program: preview has no steps")
	}
	if t.Failed() {
		t.Logf("patch-state program output:\n%s", out)
		diff, _ := runPulumiAllowFail(t, ctx, pulumiDir, env, "preview", "--diff", "--stack", stackName)
		t.Logf("pulumi preview --diff:\n%s", diff)
	}

	assertUnmanagedAudit(t, ctx, binPath, repoRoot, pulumiDir, env, stackName)
}

// assertImportCheck runs import --dry-run: it must pass on the resolved file,
// and must name the resource whose read fails when one ID points at nothing.
func assertImportCheck(t *testing.T, ctx context.Context, binPath, repoRoot, pulumiDir string,
	env []string, stackName, filledPath string,
) {
	t.Helper()
	out, err := runToolAllowFail(t, ctx, binPath, repoRoot, env, "import",
		"--file", filledPath, "--project-dir", pulumiDir, "--stack", stackName, "--dry-run")
	if err != nil || !strings.Contains(out, "Check passed") {
		t.Fatalf("import --dry-run on the resolved file: %v\n%s", err, out)
	}

	data, err := os.ReadFile(filledPath)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var broken string
	for _, r := range file["resources"].([]any) {
		e := r.(map[string]any)
		if e["type"] == "azure:appservice/linuxWebApp:LinuxWebApp" {
			e["id"] = e["id"].(string) + "-missing"
			broken = e["name"].(string)
		}
	}
	if broken == "" {
		t.Fatal("no LinuxWebApp entry in the resolved file")
	}
	brokenPath := filepath.Join(t.TempDir(), "broken.json")
	data, _ = json.Marshal(file)
	if err := os.WriteFile(brokenPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = runToolAllowFail(t, ctx, binPath, repoRoot, env, "import",
		"--file", brokenPath, "--project-dir", pulumiDir, "--stack", stackName, "--dry-run")
	t.Logf("import --dry-run with a missing web app:\n%s", out)
	if err == nil || !strings.Contains(out, "Reads that failed: 1") || !strings.Contains(out, " "+broken+" (") {
		t.Errorf("import --dry-run did not report the web app whose ID points at nothing")
	}
}

// assertUnmanagedAudit runs audit unmanaged on the adopted stack: it loads
// pulumi-azure's real schema, checks every resource, and lists the
// Optional+Computed settings the program leaves to Azure.
func assertUnmanagedAudit(t *testing.T, ctx context.Context, binPath, repoRoot, pulumiDir string,
	env []string, stackName string,
) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(statePath, pulumiOutput(t, ctx, pulumiDir, env, "stack", "export", "--stack", stackName), 0o600); err != nil {
		t.Fatal(err)
	}
	previewPath := writePreviewJSON(t, ctx, pulumiDir, env, stackName, true)
	reportPath := filepath.Join(t.TempDir(), "unmanaged.json")
	out, err := runToolAllowFail(t, ctx, binPath, repoRoot, env, "audit", "unmanaged",
		"--state", statePath,
		"--preview-json", previewPath,
		"--json", reportPath,
		"--strict",
	)
	if err != nil {
		t.Fatalf("audit unmanaged: %v\n%s", err, out)
	}
	t.Logf("audit unmanaged:\n%s", out)
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	var rep pkg.UnmanagedReport
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatalf("parsing audit report: %v", err)
	}
	if rep.Count() == 0 {
		t.Errorf("audit unmanaged found no unmanaged settings; the web app leaves several to Azure")
	}
	for _, res := range rep.Resources {
		for _, s := range res.Settings {
			switch s.Path {
			case "administratorLoginPassword", "name":
				t.Errorf("audit unmanaged lists %s on %s, which the program declares", s.Path, res.URN)
			case "subnets":
				t.Errorf("audit unmanaged lists %s's inline subnets; the program manages them as Subnet resources",
					res.URN)
			}
		}
	}
}

func onlyUnreturned(reasons []string) bool {
	if len(reasons) == 0 {
		return false
	}
	for _, r := range reasons {
		if !slices.Contains(clickOpsUnreturned, r) {
			return false
		}
	}
	return true
}

// clickOpsPassword meets Azure SQL's complexity rules.
func clickOpsPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "Pti-" + hex.EncodeToString(b) + "-Aa1"
}

func azLogin(t *testing.T, ctx context.Context, env []string, creds azureCredentials) {
	t.Helper()
	args := []string{"login", "--service-principal", "--username", creds.clientID, "--tenant", creds.tenantID, "--output", "none"}
	if creds.oidcToken != "" {
		args = append(args, "--federated-token", creds.oidcToken)
	} else {
		args = append(args, "--password", creds.clientSecret)
	}
	if out, err := azCombined(ctx, env, args...); err != nil {
		t.Fatalf("az login: %v\n%s", err, out)
	}
	runAz(t, ctx, env, "account", "set", "--subscription", creds.subscriptionID)
}

// createClickOpsResources builds what the program adopts, with the CLI's
// defaults, as a person would. The resource group carries the run tag that
// verifyAzureResourcesGone and the workflow's emergency teardown look for;
// nothing else is tagged.
func createClickOpsResources(t *testing.T, ctx context.Context, env []string, creds azureCredentials,
	resourceGroup, runID, password string,
) {
	t.Helper()
	t.Cleanup(func() {
		if out, err := azCombined(ctx, env, "group", "delete", "--name", resourceGroup, "--yes"); err != nil &&
			!strings.Contains(out, "could not be found") {
			t.Errorf("RECOVERY: deleting resource group %s failed; delete it by hand:\n"+
				"    az group delete --name %s --yes\n%v\n%s", resourceGroup, resourceGroup, err, out)
		}
		verifyAzureResourcesGone(t, ctx, creds, resourceGroup, runID)
	})

	g := []string{"--resource-group", resourceGroup}
	runAz(t, ctx, env, "group", "create", "--name", resourceGroup, "--location", "eastus",
		"--tags", "purpose=pulumi-tool-import-e2e", "run_id="+runID)
	runAz(t, ctx, env, append([]string{"network", "nsg", "create", "--name", "pti-co-nsg"}, g...)...)
	runAz(t, ctx, env, append([]string{"network", "vnet", "create", "--name", "pti-co-vnet",
		"--address-prefixes", "10.50.0.0/16", "--subnet-name", "app", "--subnet-prefixes", "10.50.1.0/24"}, g...)...)
	runAz(t, ctx, env, append([]string{"identity", "create", "--name", "pti-co-id"}, g...)...)
	runAz(t, ctx, env, append([]string{"appservice", "plan", "create", "--name", "pti-co-plan",
		"--is-linux", "--sku", "B1"}, g...)...)
	runAz(t, ctx, env, append([]string{"webapp", "create", "--name", "pti-co-web-" + runID,
		"--plan", "pti-co-plan", "--runtime", "NODE:22-lts"}, g...)...)
	runAz(t, ctx, env, append([]string{"sql", "server", "create", "--name", "pti-co-sql-" + runID,
		"--location", "westus2", "--admin-user", "ptiadmin", "--admin-password", password}, g...)...)
}

func runAz(t *testing.T, ctx context.Context, env []string, args ...string) {
	t.Helper()
	if out, err := azCombined(ctx, env, append(args, "--output", "none")...); err != nil {
		t.Fatalf("az %s: %v\n%s", strings.Join(args[:min(3, len(args))], " "), err, out)
	}
}

func azCombined(ctx context.Context, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "az", args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func pulumiOutput(t *testing.T, ctx context.Context, dir string, env []string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(ctx, "pulumi", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if exitErr, ok := err.(*exec.ExitError); ok {
			stderr = string(exitErr.Stderr)
		}
		t.Fatalf("pulumi %s: %v\n%s", strings.Join(args, " "), err, stderr)
	}
	return out
}

func writePreviewJSON(t *testing.T, ctx context.Context, dir string, env []string, stackName string, showSames bool) string {
	t.Helper()
	args := []string{"preview", "--json", "--stack", stackName}
	if showSames {
		args = append(args, "--show-sames")
	}
	path := filepath.Join(t.TempDir(), "preview.json")
	if err := os.WriteFile(path, pulumiOutput(t, ctx, dir, env, args...), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
