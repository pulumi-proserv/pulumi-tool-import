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

package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	iottypes "github.com/aws/aws-sdk-go-v2/service/iot/types"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/smithy-go"
)

func TestJSONPathDiffNamesPathsWithoutValues(t *testing.T) {
	t.Parallel()
	var a, b interface{}
	if err := json.Unmarshal([]byte(`{"r":[{"outputs":{"key":"s3cret-before","keep":1}}]}`), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"r":[{"outputs":{"key":"s3cret-after","keep":1}}]}`), &b); err != nil {
		t.Fatal(err)
	}

	paths := jsonPathDiff(a, b, "")
	if len(paths) != 1 || paths[0] != "$.r[0].outputs.key" {
		t.Fatalf("jsonPathDiff = %q, want exactly [\"$.r[0].outputs.key\"]", paths)
	}
	for _, p := range paths {
		for _, secret := range []string{"s3cret-before", "s3cret-after"} {
			if strings.Contains(p, secret) {
				t.Errorf("path %q leaks the value at that path — these documents hold decrypted secrets", p)
			}
		}
	}
}

func TestJSONPathDiffIdenticalDocuments(t *testing.T) {
	t.Parallel()
	var a, b interface{}
	doc := `{"r":[{"outputs":{"key":"v"}}],"n":2}`
	if err := json.Unmarshal([]byte(doc), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(doc), &b); err != nil {
		t.Fatal(err)
	}
	if paths := jsonPathDiff(a, b, ""); len(paths) != 0 {
		t.Errorf("jsonPathDiff on identical documents = %q, want none", paths)
	}
}

func TestJSONPathDiffReportsPresenceAndShape(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, before, after, want string
	}{
		{"only before", `{"a":1,"b":{"deep":1}}`, `{"a":1}`, "$.b (only before)"},
		{"only after", `{"a":1}`, `{"a":1,"b":{"deep":1}}`, "$.b (only after)"},
		{"length", `{"a":[1,2]}`, `{"a":[1]}`, "$.a (length 2 before, 1 after)"},
		{"type", `{"a":{"x":1}}`, `{"a":[1]}`, "$.a (type differs)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var a, b interface{}
			if err := json.Unmarshal([]byte(tc.before), &a); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.after), &b); err != nil {
				t.Fatal(err)
			}
			paths := jsonPathDiff(a, b, "")
			if len(paths) != 1 || paths[0] != tc.want {
				t.Errorf("jsonPathDiff = %q, want exactly [%q]", paths, tc.want)
			}
		})
	}
}

func TestExpectedURN(t *testing.T) {
	t.Parallel()

	got := expectedURN("tool-import-e2e", "e2e-123",
		"aws:ec2/vpnGatewayRoutePropagation:VpnGatewayRoutePropagation", "prop[0]")
	want := "urn:pulumi:e2e-123::tool-import-e2e::" +
		"aws:ec2/vpnGatewayRoutePropagation:VpnGatewayRoutePropagation::prop[0]"
	if got != want {
		t.Errorf("expectedURN() = %q, want %q", got, want)
	}
}

func TestCustomerGatewayAddressIsPerRunAndInTestNet3(t *testing.T) {
	t.Parallel()

	a := customerGatewayAddress("gh35742336679-1")
	b := customerGatewayAddress("gh35742227700-1")
	if a == b {
		t.Fatalf("two run IDs derived the same customer gateway address %q; "+
			"AWS would hand both runs the same gateway", a)
	}
	if a != customerGatewayAddress("gh35742336679-1") {
		t.Errorf("address is not deterministic for one run ID: %q then %q", a, customerGatewayAddress("gh35742336679-1"))
	}
	for _, addr := range []string{a, b, customerGatewayAddress("manual")} {
		var last int
		if _, err := fmt.Sscanf(addr, "203.0.113.%d", &last); err != nil {
			t.Fatalf("address %q is not in TEST-NET-3 (203.0.113.0/24): %v", addr, err)
		}
		if last < 1 || last > 254 {
			t.Errorf("address %q uses host part %d; want 1..254 so it is neither the network nor the broadcast address", addr, last)
		}
	}
}

// These two run IDs derived the same address, 203.0.113.62, and their
// concurrent CI runs shared one customer gateway.
func TestCustomerGatewayASNSeparatesAddressCollisions(t *testing.T) {
	t.Parallel()

	a, b := "gh46920042769-1", "gh46922892223-1"
	if customerGatewayAddress(a) != customerGatewayAddress(b) {
		t.Fatalf("fixture run IDs no longer collide on address; pick another colliding pair")
	}
	if customerGatewayASN(a) == customerGatewayASN(b) {
		t.Errorf("run IDs %s and %s derive the same address and ASN %d; AWS would hand both runs the same gateway",
			a, b, customerGatewayASN(a))
	}
	for _, id := range []string{a, b, "manual"} {
		if asn := customerGatewayASN(id); asn < 64513 || asn > 65534 {
			t.Errorf("ASN %d for %s is outside 64513..65534 (private, and not the VPN gateway's 64512)", asn, id)
		}
	}
}

func TestNonImportableSidecarPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		importFile string
		want       string
	}{
		{"imports-ready.json", "imports-ready.non-importable.json"},
		{"/tmp/e2e/filled-import.json", "/tmp/e2e/filled-import.non-importable.json"},
		{"noext", "noext.non-importable.json"},
	}
	for _, tt := range tests {
		t.Run(tt.importFile, func(t *testing.T) {
			if got := nonImportableSidecarPath(tt.importFile); got != tt.want {
				t.Errorf("nonImportableSidecarPath(%q) = %q, want %q", tt.importFile, got, tt.want)
			}
		})
	}
}

func TestSanitizedEnvDropsAWSProfile(t *testing.T) {
	t.Setenv("AWS_PROFILE", "some-profile")
	t.Setenv("SOME_OTHER_VAR", "kept")

	env := sanitizedEnv("EXTRA=1")

	for _, kv := range env {
		if strings.HasPrefix(kv, "AWS_PROFILE=") {
			t.Fatalf("sanitizedEnv() kept AWS_PROFILE: %v", env)
		}
	}
	var sawOther, sawExtra bool
	for _, kv := range env {
		if kv == "SOME_OTHER_VAR=kept" {
			sawOther = true
		}
		if kv == "EXTRA=1" {
			sawExtra = true
		}
	}
	if !sawOther {
		t.Errorf("sanitizedEnv() dropped an unrelated var: %v", env)
	}
	if !sawExtra {
		t.Errorf("sanitizedEnv() did not append extra entries: %v", env)
	}
}

func TestCopyDir(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "nested", "dst")

	if err := os.WriteFile(filepath.Join(src, "main.tf"), []byte("root file"), 0o644); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(src, "modules", "vpc")
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subdir, "vpc.tf"), []byte("module file"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := copyDir(src, dst); err != nil {
		t.Fatalf("copyDir() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dst, "main.tf"))
	if err != nil {
		t.Fatalf("reading copied root file: %v", err)
	}
	if string(got) != "root file" {
		t.Errorf("root file content = %q, want %q", got, "root file")
	}

	got, err = os.ReadFile(filepath.Join(dst, "modules", "vpc", "vpc.tf"))
	if err != nil {
		t.Fatalf("reading copied nested file: %v", err)
	}
	if string(got) != "module file" {
		t.Errorf("nested file content = %q, want %q", got, "module file")
	}

	if _, err := os.Stat(filepath.Join(src, "main.tf")); err != nil {
		t.Errorf("source file disappeared: %v", err)
	}
}

const fixtureStateJSON = `{
  "version": 4,
  "resources": [
    {"mode":"managed","type":"aws_vpc","name":"main",
     "instances":[{"attributes":{"id":"vpc-0abc"}}]},
    {"mode":"managed","type":"aws_vpn_gateway","name":"vgw",
     "instances":[{"attributes":{"id":"vgw-0abc"}}]},
    {"mode":"managed","type":"aws_customer_gateway","name":"cgw",
     "instances":[{"attributes":{"id":"cgw-0abc"}}]},
    {"mode":"managed","type":"aws_vpn_connection","name":"vpn",
     "instances":[{"attributes":{"id":"vpn-0abc"}}]},
    {"mode":"managed","type":"aws_iot_certificate","name":"cert",
     "instances":[{"attributes":{"id":"cert-west"}}]},
    {"mode":"managed","type":"aws_iot_certificate","name":"east",
     "instances":[{"attributes":{"id":"cert-east"}}]},
    {"module":"module.certs","mode":"managed","type":"aws_iot_certificate","name":"inmodule",
     "instances":[{"attributes":{"id":"cert-inmodule"}}]},
    {"mode":"managed","type":"aws_iot_certificate","name":"each",
     "instances":[
       {"index_key":"alpha","attributes":{"id":"cert-alpha"}},
       {"index_key":"beta","attributes":{"id":"cert-beta"}}
     ]},
    {"mode":"managed","type":"aws_vpclattice_target_group","name":"tg",
     "instances":[{"attributes":{"id":"tg-0abc"}}]},
    {"mode":"managed","type":"aws_lambda_function","name":"target",
     "instances":[{"attributes":{"function_name":"tool-import-e2e-lambda"}}]},
    {"mode":"managed","type":"aws_iam_role","name":"lambda",
     "instances":[{"attributes":{"name":"tool-import-e2e-lambda-role"}}]},
    {"mode":"data","type":"aws_caller_identity","name":"current",
     "instances":[{"attributes":{"id":"123456789012"}}]}
  ]
}`

func TestLoadFixtureResourceIDsCollectsEveryForEachInstance(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "terraform.tfstate"), []byte(fixtureStateJSON), 0o600); err != nil {
		t.Fatalf("writing state fixture: %v", err)
	}

	ids, err := loadFixtureResourceIDs(dir)
	if err != nil {
		t.Fatalf("loadFixtureResourceIDs() error = %v", err)
	}

	want := []string{"cert-alpha", "cert-beta"}
	if len(ids.eachIoTCertificateIDs) != len(want) {
		t.Fatalf("eachIoTCertificateIDs = %v, want %v — a for_each resource is one entry "+
			"with one instance per key, so every instance must be read", ids.eachIoTCertificateIDs, want)
	}
	for i, w := range want {
		if ids.eachIoTCertificateIDs[i] != w {
			t.Errorf("eachIoTCertificateIDs[%d] = %q, want %q", i, ids.eachIoTCertificateIDs[i], w)
		}
	}
}

func TestLoadFixtureResourceIDsReadsEveryCheckedResource(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "terraform.tfstate"), []byte(fixtureStateJSON), 0o600); err != nil {
		t.Fatalf("writing state fixture: %v", err)
	}

	ids, err := loadFixtureResourceIDs(dir)
	if err != nil {
		t.Fatalf("loadFixtureResourceIDs() error = %v", err)
	}

	for _, tt := range []struct {
		field string
		got   string
		want  string
	}{
		{"vpcID", ids.vpcID, "vpc-0abc"},
		{"vpnGatewayID", ids.vpnGatewayID, "vgw-0abc"},
		{"customerGatewayID", ids.customerGatewayID, "cgw-0abc"},
		{"vpnConnectionID", ids.vpnConnectionID, "vpn-0abc"},
		{"iotCertificateID", ids.iotCertificateID, "cert-west"},
		{"eastIoTCertificateID", ids.eastIoTCertificateID, "cert-east"},
		{"moduleIoTCertificateID", ids.moduleIoTCertificateID, "cert-inmodule"},
		{"targetGroupID", ids.targetGroupID, "tg-0abc"},
		{"lambdaFunctionName", ids.lambdaFunctionName, "tool-import-e2e-lambda"},
		{"iamRoleName", ids.iamRoleName, "tool-import-e2e-lambda-role"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.field, tt.got, tt.want)
		}
	}
}

func TestLoadFixtureResourceIDsMissingStateIsNotAnError(t *testing.T) {
	t.Parallel()

	ids, err := loadFixtureResourceIDs(t.TempDir())
	if err != nil {
		t.Fatalf("loadFixtureResourceIDs() on a missing state file error = %v, want nil", err)
	}
	if ids.vpcID != "" || len(ids.eachIoTCertificateIDs) != 0 {
		t.Errorf("loadFixtureResourceIDs() on a missing state file = %+v, want zero value", ids)
	}
}

func TestIsNotFoundErrRecognisesEveryServicesGoneCode(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		err  error
		want bool
	}{
		{"iam NoSuchEntity", &iamtypes.NoSuchEntityException{}, true},
		{"lambda ResourceNotFound", &lambdatypes.ResourceNotFoundException{}, true},
		{"iot ResourceNotFound", &iottypes.ResourceNotFoundException{}, true},
		{"ec2 vpn connection", &smithy.GenericAPIError{Code: "InvalidVpnConnectionID.NotFound"}, true},
		{"ec2 vpn gateway", &smithy.GenericAPIError{Code: "InvalidVpnGatewayID.NotFound"}, true},
		{"ec2 customer gateway", &smithy.GenericAPIError{Code: "InvalidCustomerGatewayID.NotFound"}, true},
		{"wrapped", fmt.Errorf("verifying role: %w", &iamtypes.NoSuchEntityException{}), true},

		{"access denied", &smithy.GenericAPIError{Code: "AccessDenied"}, false},
		{"throttled", &smithy.GenericAPIError{Code: "Throttling"}, false},
		{"nil", nil, false},
		{"not an API error", errors.New("dial tcp: no such host"), false},

		{"code named only in the message", errors.New("peer returned InvalidVpnGatewayID.NotFound"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := isNotFoundErr(tt.err); got != tt.want {
				t.Errorf("isNotFoundErr(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestIsNotFoundErrCoversEveryCheckedService(t *testing.T) {
	t.Parallel()

	for _, code := range []string{
		"InvalidVpnConnectionID.NotFound", "InvalidVpnGatewayID.NotFound",
		"InvalidCustomerGatewayID.NotFound", "ResourceNotFoundException", "NoSuchEntity",
	} {
		if !goneErrorCodes[code] {
			t.Errorf("goneErrorCodes is missing %q — the check using it will "+
				"report a correctly destroyed resource as an unverified survivor", code)
		}
	}
}

func TestEveryFixtureResourceIsAccountedForByTheOrphanSweep(t *testing.T) {
	t.Parallel()

	checkedByID := map[string]bool{
		"aws_vpc.main":                       true,
		"aws_vpn_gateway.vgw":                true,
		"aws_customer_gateway.cgw":           true,
		"aws_vpn_connection.vpn":             true,
		"aws_iot_certificate.cert":           true,
		"aws_iot_certificate.east":           true,
		"aws_iot_certificate.each":           true,
		"aws_iot_certificate.inmodule":       true,
		"aws_vpclattice_target_group.tg":     true,
		"aws_lambda_function.target":         true,
		"aws_iam_role.lambda":                true,
		"aws_kinesis_stream.stream":          true,
		"aws_cloudwatch_log_group.lg":        true,
		"aws_iam_role_policy_attachment.rpa": true,
	}

	exempt := map[string]string{
		"aws_route_table.rt":                            "inside the VPC; the tag scan reports the VPC, and a route table cannot outlive it",
		"aws_vpn_connection_route.route":                "a property of the VPN connection, which is checked by ID",
		"aws_vpn_gateway_route_propagation.prop":        "an association between two resources both checked by ID",
		"aws_iot_policy.policy":                         "free, and orphaning one is invisible to billing",
		"aws_iot_policy_attachment.policy_attach":       "an attachment between two resources both checked by ID",
		"aws_lambda_permission.vpclattice":              "a policy statement on the Lambda, which is checked by ID",
		"aws_vpclattice_target_group_attachment.attach": "an attachment to the target group, which is checked by ID",
		"aws_kms_key.secrets":                           "KMS keys cannot be deleted on demand; they enter a 7-day pending-deletion window, so 'gone' is not observable",
		"aws_kms_alias.secrets":                         "deleted with its key, which is itself unobservable per above",

		"aws_internet_gateway.igw":          "attached to the VPC; the tag scan reports the VPC, and an IGW cannot outlive it",
		"aws_route.igw_route":               "a route on a route table inside the VPC, checked via the VPC tag scan",
		"aws_security_group.sg":             "inside the VPC; the tag scan reports the VPC, and a security group cannot outlive it",
		"aws_security_group_rule.sgrule":    "a rule on the security group, which is covered by the VPC tag scan",
		"aws_subnet.subnet":                 "inside the VPC; the tag scan reports the VPC, and a subnet cannot outlive it",
		"aws_route_table_association.assoc": "an association between a subnet and a route table, both inside the VPC and covered by the VPC tag scan",
		"aws_cloudwatch_log_stream.ls":      "a child of the log group, which is checked by name",
	}

	declRe := regexp.MustCompile(`(?m)^resource "([^"]+)" "([^"]+)"`)

	var found []string
	err := filepath.Walk("testdata/tf", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || filepath.Ext(path) != ".tf" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range declRe.FindAllStringSubmatch(string(data), -1) {
			found = append(found, m[1]+"."+m[2])
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking testdata/tf: %v", err)
	}
	if len(found) == 0 {
		t.Fatal("found no resource declarations — has testdata/tf moved?")
	}

	for _, addr := range found {
		if checkedByID[addr] || exempt[addr] != "" {
			continue
		}
		t.Errorf("fixture resource %q has no orphan check and no exemption.\n"+
			"Either add a case to loadFixtureResourceIDs and a check to "+
			"verifyFixtureResourcesGone, or add it to the exempt map above with the "+
			"reason its survival is impossible or already detectable.", addr)
	}

	declared := make(map[string]bool, len(found))
	for _, addr := range found {
		declared[addr] = true
	}
	for addr := range checkedByID {
		if !declared[addr] {
			t.Errorf("checkedByID names %q, which testdata/tf no longer declares", addr)
		}
	}
	for addr := range exempt {
		if !declared[addr] {
			t.Errorf("exempt names %q, which testdata/tf no longer declares", addr)
		}
	}
}
