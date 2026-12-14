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

//go:build e2e && azurewritetest

// The azure-native write test creates real Azure resources. It needs both
// build tags and PTI_AZURE_WRITE_TEST=1, and is never part of a default or
// e2e run. Design: docs/azure-native-write-test.md. Run it in team-ce only:
//
//	esc run team-ce/azure/team-ce -- env PTI_AZURE_WRITE_TEST=1 \
//	  go test -count=1 -tags 'e2e azurewritetest' ./test/e2e -run TestAzureNativeWrite -v -timeout 55m
//
// Each fixture is created by stack A, imported into stack B with the same
// program, corrected with patch-state, and updated once from stack B with
// every unexplained import-only field omitted. Stack A destroys the
// resources; stack B is removed without touching Azure. Results go to
// PTI_WRITE_TEST_OUT (a new temporary directory if unset), one JSON file per
// fixture, for merging into data/azure-native-import-diff-fields.json.
package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pulumi-proserv/pulumi-tool-import/pkg/azurenative"
)

const writeProviderVersion = "3.27.0"

// writeFixture is one program under test/e2e/testdata/azure-native-write.
//
// A fixture with a seed/ directory creates stack A from seed/Pulumi.yaml (the
// same project, plus settings the main program leaves out), so those
// settings are import-only in stack B and become candidates.
type writeFixture struct {
	Dir   string
	Short string   // resource group infix: pti-wt-<Short>-<run ID>
	Types []string // resource types whose omissions are recorded
}

var writeFixtures = []writeFixture{
	{Dir: "web", Short: "web", Types: []string{
		"azure-native:web:AppServicePlan", "azure-native:web:WebApp", "azure-native:web:WebAppSlot"}},
	{Dir: "web-vnet", Short: "wv", Types: []string{
		"azure-native:web:AppServicePlan", "azure-native:web:WebApp", "azure-native:web:WebAppSlot",
		"azure-native:network:VirtualNetwork", "azure-native:network:Subnet"}},
	{Dir: "network", Short: "net", Types: []string{
		"azure-native:network:VirtualNetwork", "azure-native:network:Subnet",
		"azure-native:network:PrivateEndpoint", "azure-native:storage:StorageAccount"}},
}

// writeFixtureResult is the file written per fixture.
type writeFixtureResult struct {
	Fixture         string
	RunID           string
	ProviderVersion string
	Resources       []writeResourceResult
}

type writeResourceResult struct {
	URN, Type  string
	Candidates []string
	Result     azurenative.OmissionResult
}

func TestAzureNativeWrite(t *testing.T) {
	if os.Getenv("PTI_AZURE_WRITE_TEST") != "1" {
		t.Skip("set PTI_AZURE_WRITE_TEST=1 to create Azure resources")
	}
	creds := azureCredentialsFromEnv()
	if missing := creds.missing(); missing != "" {
		t.Skipf("no Azure credentials (%s unset); run under esc run team-ce/azure/team-ce", missing)
	}
	requireBinary(t, "pulumi")
	requireGlobalLoginUntouched(t)

	ctx := context.Background()
	root := repoRoot(t)
	bin := buildTool(t, ctx, root)
	outDir := os.Getenv("PTI_WRITE_TEST_OUT")
	if outDir == "" {
		var err error
		if outDir, err = os.MkdirTemp("", "pti-azure-native-write-"); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("results go to %s", outDir)
	runID := newRunID()

	// Fixtures run one after another: each subtest's cleanup checks that no
	// group tagged with the run ID is left, which a parallel fixture's
	// group would fail.
	only := map[string]bool{}
	for _, d := range strings.Split(os.Getenv("PTI_WRITE_TEST_FIXTURES"), ",") {
		if d != "" {
			only[d] = true
		}
	}
	for _, fx := range writeFixtures {
		if len(only) > 0 && !only[fx.Dir] {
			continue
		}
		t.Run(fx.Dir, func(t *testing.T) {
			r := newWriteRun(t, ctx, creds, root, bin, fx, runID)
			r.createStackA()
			r.importIntoStackB()
			candidates := r.patchStackB()
			before := r.refreshedOutputs()
			r.upStackB()
			after := r.refreshedOutputs()
			r.record(outDir, candidates, before, after)
		})
	}
}

type writeRun struct {
	t      *testing.T
	ctx    context.Context
	creds  azureCredentials
	root   string
	bin    string
	fx     writeFixture
	runID  string
	dir    string // the program, with stacks "a" and "b"
	work   string // exports, previews and reports
	env    []string
	home   string
	rgName string
}

func newWriteRun(t *testing.T, ctx context.Context, creds azureCredentials, root, bin string,
	fx writeFixture, runID string) *writeRun {
	t.Helper()
	tmp := t.TempDir()
	r := &writeRun{t: t, ctx: ctx, creds: creds, root: root, bin: bin, fx: fx, runID: runID,
		dir: filepath.Join(tmp, "program"), work: filepath.Join(tmp, "work"), home: filepath.Join(tmp, "pulumi-home")}
	for _, d := range []string{r.work, r.home, filepath.Join(tmp, "backend")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyDir(filepath.Join(root, "test", "e2e", "testdata", "azure-native-write", fx.Dir), r.dir); err != nil {
		t.Fatalf("copying fixture: %v", err)
	}
	r.env = sanitizedEnv(
		"PULUMI_BACKEND_URL=file://"+filepath.Join(tmp, "backend"),
		"PULUMI_CONFIG_PASSPHRASE=",
		"PULUMI_HOME="+r.home,
	)
	r.rgName = "pti-wt-" + fx.Short + "-" + runID
	return r
}

func (r *writeRun) path(name string) string { return filepath.Join(r.work, name) }

// seedDir is where stack A runs: seed/ when the fixture has one.
func (r *writeRun) seedDir() string {
	if _, err := os.Stat(filepath.Join(r.dir, "seed", "Pulumi.yaml")); err == nil {
		return filepath.Join(r.dir, "seed")
	}
	return r.dir
}

func (r *writeRun) initStack(dir, stack string) {
	runPulumi(r.t, r.ctx, dir, r.env, "stack", "init", stack)
	runPulumi(r.t, r.ctx, dir, r.env, "config", "set", "--stack", stack, "runId", r.runID)
	if r.fx.Dir == "network" {
		runPulumi(r.t, r.ctx, dir, r.env, "config", "set", "--stack", stack,
			"storageAccountName", writeStorageAccountName(r.runID))
	}
}

// createStackA creates the fixture. Its cleanup destroys it and checks ARM
// that the resource group is gone.
func (r *writeRun) createStackA() {
	r.t.Helper()
	a := r.seedDir()
	r.initStack(a, "a")
	r.t.Cleanup(func() {
		out, err := runPulumiAllowFail(r.t, r.ctx, a, r.env, "destroy", "--stack", "a", "--yes", "--skip-preview")
		if err != nil {
			r.t.Errorf("RECOVERY: stack a destroy failed; delete resource group %s by hand (run_id=%s):\n%v\n%s",
				r.rgName, r.runID, err, out)
		}
		verifyAzureResourcesGone(r.t, r.ctx, r.creds, r.rgName, r.runID)
	})
	runPulumi(r.t, r.ctx, a, r.env, "up", "--stack", "a", "--yes", "--skip-preview")
	runPulumiToFile(r.t, r.ctx, a, r.env, r.path("a.json"), "stack", "export", "--stack", "a")
}

// importIntoStackB imports stack A's resources into stack B unprotected. Its
// cleanup removes stack B's state only.
func (r *writeRun) importIntoStackB() {
	r.t.Helper()
	r.initStack(r.dir, "b")
	r.t.Cleanup(func() {
		if out, err := runPulumiAllowFail(r.t, r.ctx, r.dir, r.env, "stack", "rm", "--stack", "b", "--force", "--yes"); err != nil {
			r.t.Logf("removing stack b: %v\n%s", err, out)
		}
	})
	// Create the explicit provider first, as the migration workflow does, so
	// the import refers to it through nameTable instead of creating it.
	runPulumiToFile(r.t, r.ctx, r.dir, r.env, r.path("b-provider-preview.json"), "preview", "--json", "--stack", "b")
	providerPreview, err := os.ReadFile(r.path("b-provider-preview.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	provs, err := providerCreateURNs(providerPreview)
	if err != nil {
		r.t.Fatal(err)
	}
	if len(provs) == 0 {
		r.t.Fatal("fixture declares no explicit provider")
	}
	up := []string{"up", "--stack", "b", "--yes", "--skip-preview"}
	for _, u := range provs {
		up = append(up, "--target", u)
	}
	runPulumi(r.t, r.ctx, r.dir, r.env, up...)
	runPulumi(r.t, r.ctx, r.dir, r.env, "preview", "--stack", "b", "--import-file", r.path("skeleton.json"))
	skeleton, err := os.ReadFile(r.path("skeleton.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	state, err := os.ReadFile(r.path("a.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	filled, missing, err := fillImportIDsFromState(skeleton, state)
	if err != nil {
		r.t.Fatal(err)
	}
	if len(missing) > 0 {
		r.t.Fatalf("no stack a resource for import entries %v", missing)
	}
	if err := os.WriteFile(r.path("import.json"), filled, 0o644); err != nil {
		r.t.Fatal(err)
	}
	runPulumi(r.t, r.ctx, r.dir, r.env, "import", "--stack", "b", "--file", r.path("import.json"),
		"--yes", "--protect=false", "--generate-code=false")
}

// patchStackB runs patch-state import-file and imports its result. Before
// any write, it requires a preview with nothing but updates, and returns
// the fields under test per URN.
func (r *writeRun) patchStackB() map[string][]string {
	r.t.Helper()
	runPulumiToFile(r.t, r.ctx, r.dir, r.env, r.path("b-imported.json"), "stack", "export", "--stack", "b")
	runPulumiToFile(r.t, r.ctx, r.dir, r.env, r.path("b-preview.json"), "preview", "--json", "--show-sames", "--stack", "b")
	runTool(r.t, r.ctx, r.bin, r.root, r.env, "patch-state", "import-file",
		"--state", r.path("b-imported.json"), "--preview-json", r.path("b-preview.json"),
		"--fields", filepath.Join(r.root, "data", "azure-native-import-diff-fields.json"),
		"--spec-fields", filepath.Join(r.root, "data", "azure-native-spec-fields.json"),
		"--report-json", r.path("b-report.json"), "-o", r.path("b-patched.json"))
	runPulumi(r.t, r.ctx, r.dir, r.env, "stack", "import", "--stack", "b", "--file", r.path("b-patched.json"))

	preview := runPreviewJSON(r.t, r.ctx, r.dir, r.env, "b")
	for urn, op := range preview.OpsByURN() {
		if op != "same" && op != "update" {
			r.t.Fatalf("stack b previews %s as %q; the write test only runs updates", urn, op)
		}
	}
	report, err := os.ReadFile(r.path("b-report.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	candidates, err := writeCandidates(report)
	if err != nil {
		r.t.Fatal(err)
	}
	return candidates
}

func (r *writeRun) refreshedOutputs() map[string]writeStateResource {
	r.t.Helper()
	runPulumi(r.t, r.ctx, r.dir, r.env, "refresh", "--stack", "b", "--yes", "--skip-preview")
	name := r.path("b-refreshed.json")
	runPulumiToFile(r.t, r.ctx, r.dir, r.env, name, "stack", "export", "--stack", "b")
	data, err := os.ReadFile(name)
	if err != nil {
		r.t.Fatal(err)
	}
	out, err := stateOutputsByURN(data)
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

// upStackB is the write under test: one PUT per resource with the
// candidates omitted, since the program never sets them.
func (r *writeRun) upStackB() {
	r.t.Helper()
	runPulumi(r.t, r.ctx, r.dir, r.env, "up", "--stack", "b", "--yes", "--skip-preview")
}

func (r *writeRun) record(outDir string, candidates map[string][]string, before, after map[string]writeStateResource) {
	r.t.Helper()
	meta, err := (&azurenative.Loader{PluginDir: filepath.Join(r.home, "plugins"), CacheDir: r.t.TempDir()}).
		Load(writeProviderVersion)
	if err != nil {
		r.t.Fatalf("loading azure-native %s metadata: %v", writeProviderVersion, err)
	}
	want := map[string]bool{}
	for _, typ := range r.fx.Types {
		want[typ] = true
	}
	res := writeFixtureResult{Fixture: r.fx.Dir, RunID: r.runID, ProviderVersion: writeProviderVersion}
	for urn, paths := range candidates {
		b, ok := before[urn]
		if !ok || !want[b.Type] {
			continue
		}
		got := azurenative.ClassifyOmissions(meta, b.Type, paths, b.Outputs, after[urn].Outputs, r.runID)
		res.Resources = append(res.Resources, writeResourceResult{URN: urn, Type: b.Type, Candidates: paths, Result: got})
		r.t.Logf("%s: %d entries, %d inconclusive", b.Type, len(got.Entries), len(got.Inconclusive))
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, r.fx.Dir+".json"), data, 0o644); err != nil {
		r.t.Fatal(err)
	}
}
