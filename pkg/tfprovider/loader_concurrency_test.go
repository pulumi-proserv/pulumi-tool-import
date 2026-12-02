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

package tfprovider

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/vendored/opentofu/addrs"

	"github.com/apparentlymart/go-versions/versions"
	"github.com/stretchr/testify/require"
)

func testAddr(t *testing.T, s string) addrs.Provider {
	t.Helper()
	addr, diags := addrs.ParseProviderSourceString(s)
	require.False(t, diags.HasErrors(), "parse %q", s)
	return addr
}

func testVersion(t *testing.T, s string) versions.Version {
	t.Helper()
	v, err := versions.ParseVersion(s)
	require.NoError(t, err)
	return v
}

func TestProviderInstallLockExcludesTheSamePath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	addr := testAddr(t, "registry.opentofu.org/hashicorp/aws")
	version := testVersion(t, "5.100.0")

	unlock := mustLock(t, dir, addr, version)

	acquired := make(chan struct{})
	go func() {
		defer close(acquired)
		if release, err := lockProviderInstall(dir, addr, version); err == nil {
			release()
		}
	}()

	select {
	case <-acquired:
		t.Fatal("a second caller acquired the lock for the same provider path while it was held")
	case <-time.After(50 * time.Millisecond):
	}

	unlock()

	select {
	case <-acquired:
	case <-time.After(10 * time.Second):
		t.Fatal("the second caller never acquired the lock after it was released")
	}
}

func TestProviderInstallLockIsPerPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	aws := testAddr(t, "registry.opentofu.org/hashicorp/aws")
	random := testAddr(t, "registry.opentofu.org/hashicorp/random")
	v5 := testVersion(t, "5.100.0")
	v6 := testVersion(t, "6.0.0")

	held := mustLock(t, dir, aws, v5)
	defer held()

	for name, unlock := range map[string]func(){
		"different provider":  mustLock(t, dir, random, v5),
		"different version":   mustLock(t, dir, aws, v6),
		"different cache dir": mustLock(t, t.TempDir(), aws, v5),
	} {
		require.NotNil(t, unlock, name)
		unlock()
	}
}

// lockHolderEnv makes the test binary act as a second process that holds the
// install lock on the named cache dir until its stdin closes.
const lockHolderEnv = "TFPROVIDER_TEST_HOLD_LOCK_IN"

func TestMain(m *testing.M) {
	if dir := os.Getenv(lockHolderEnv); dir != "" {
		release, err := lockProviderInstall(dir,
			addrs.MustParseProviderSourceString("registry.opentofu.org/hashicorp/aws"),
			versions.MustParseVersion("5.100.0"))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("locked")
		_, _ = io.Copy(io.Discard, os.Stdin)
		release()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestProviderInstallLockExcludesOtherProcesses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), lockHolderEnv+"="+dir)
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = stdin.Close(); _ = cmd.Wait() })

	line, err := bufio.NewReader(stdout).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "locked\n", line)

	acquired := make(chan struct{})
	go func() {
		defer close(acquired)
		if release, err := lockProviderInstall(dir, testAddr(t, "registry.opentofu.org/hashicorp/aws"),
			testVersion(t, "5.100.0")); err == nil {
			release()
		}
	}()

	select {
	case <-acquired:
		t.Fatal("acquired the install lock while another process held it")
	case <-time.After(200 * time.Millisecond):
	}

	require.NoError(t, stdin.Close())

	select {
	case <-acquired:
	case <-time.After(10 * time.Second):
		t.Fatal("never acquired the install lock after the other process released it")
	}
}

func mustLock(t *testing.T, dir string, addr addrs.Provider, version versions.Version) func() {
	t.Helper()
	release, err := lockProviderInstall(dir, addr, version)
	require.NoError(t, err)
	return release
}
