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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const armAPIVersion = "2021-04-01"

// verifyAzureResourcesGone checks ARM directly that the run's resource group,
// which holds every fixture resource, is gone, and that no other group
// carries the run's tag.
func verifyAzureResourcesGone(t *testing.T, ctx context.Context, creds azureCredentials, resourceGroup, runID string) {
	t.Helper()

	token, err := armToken(ctx, creds)
	if err != nil {
		t.Errorf("verifyAzureResourcesGone: %v — could not verify teardown; check resource group %s by hand",
			err, resourceGroup)
		return
	}
	sub := "https://management.azure.com/subscriptions/" + creds.subscriptionID

	eventuallyGone(t, "resource group "+resourceGroup, func() (bool, string, error) {
		status, body, err := armGet(ctx, token, sub+"/resourcegroups/"+resourceGroup+"?api-version="+armAPIVersion)
		if err != nil {
			return false, "", err
		}
		return resourceGroupGoneFromARM(status, body)
	})

	filter := url.QueryEscape(fmt.Sprintf("tagName eq 'run_id' and tagValue eq '%s'", runID))
	status, body, err := armGet(ctx, token, sub+"/resourcegroups?api-version="+armAPIVersion+"&$filter="+filter)
	if err != nil || status != http.StatusOK {
		t.Errorf("listing resource groups tagged run_id=%s: status %d, %v", runID, status, err)
		return
	}
	names, err := taggedResourceGroupNames(body)
	if err != nil {
		t.Errorf("parsing tagged resource groups: %v", err)
		return
	}
	for _, name := range names {
		t.Errorf("ORPHANED: resource group %s (run_id=%s) still exists in Azure after teardown — delete it by hand",
			name, runID)
	}
}

// armToken exchanges the OIDC token (or client secret) for an ARM token.
func armToken(ctx context.Context, creds azureCredentials) (string, error) {
	form := url.Values{
		"grant_type": {"client_credentials"},
		"client_id":  {creds.clientID},
		"scope":      {"https://management.azure.com/.default"},
	}
	if creds.oidcToken != "" {
		form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
		form.Set("client_assertion", creds.oidcToken)
	} else {
		form.Set("client_secret", creds.clientSecret)
	}
	endpoint := "https://login.microsoftonline.com/" + url.PathEscape(creds.tenantID) + "/oauth2/v2.0/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("requesting an ARM token: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading the ARM token response: %w", err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
		return "", fmt.Errorf("no ARM token (status %d): %s", resp.StatusCode, tok.Error)
	}
	return tok.AccessToken, nil
}

func armGet(ctx context.Context, token, u string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}
