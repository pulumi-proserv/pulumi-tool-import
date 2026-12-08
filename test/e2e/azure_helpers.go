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
	"fmt"
	"net/http"
	"os"
)

// azureCredentials are the ARM_* variables azurerm and the Pulumi azure
// provider both read: OIDC (as ESC's azure-login exports) or a client secret.
type azureCredentials struct {
	subscriptionID string
	tenantID       string
	clientID       string
	oidcToken      string
	clientSecret   string
}

func azureCredentialsFromEnv() azureCredentials {
	return azureCredentials{
		subscriptionID: os.Getenv("ARM_SUBSCRIPTION_ID"),
		tenantID:       os.Getenv("ARM_TENANT_ID"),
		clientID:       os.Getenv("ARM_CLIENT_ID"),
		oidcToken:      os.Getenv("ARM_OIDC_TOKEN"),
		clientSecret:   os.Getenv("ARM_CLIENT_SECRET"),
	}
}

// missing names the first absent credential, or "" when they are complete.
func (c azureCredentials) missing() string {
	switch {
	case c.subscriptionID == "":
		return "ARM_SUBSCRIPTION_ID"
	case c.tenantID == "":
		return "ARM_TENANT_ID"
	case c.clientID == "":
		return "ARM_CLIENT_ID"
	case c.oidcToken == "" && c.clientSecret == "":
		return "ARM_OIDC_TOKEN or ARM_CLIENT_SECRET"
	}
	return ""
}

// parseImportIDs maps "<type>::<name>" to the ID of every non-component
// entry of a Pulumi import file.
func parseImportIDs(data []byte) (map[string]string, error) {
	var file struct {
		Resources []struct {
			Type      string `json:"type"`
			Name      string `json:"name"`
			ID        string `json:"id"`
			Component bool   `json:"component"`
		} `json:"resources"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, r := range file.Resources {
		if !r.Component {
			ids[r.Type+"::"+r.Name] = r.ID
		}
	}
	return ids, nil
}

// resourceGroupGoneFromARM reads an ARM "get resource group" response. A
// group that is still deleting is not gone; any status but 200 and 404 is
// an error, since it says nothing about the group.
func resourceGroupGoneFromARM(status int, body []byte) (gone bool, detail string, err error) {
	switch status {
	case http.StatusNotFound:
		return true, "", nil
	case http.StatusOK:
		var rg struct {
			Properties struct {
				ProvisioningState string `json:"provisioningState"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(body, &rg); err != nil {
			return false, "", fmt.Errorf("parsing resource group: %w", err)
		}
		return false, "provisioningState " + rg.Properties.ProvisioningState, nil
	default:
		return false, "", fmt.Errorf("ARM returned %d: %s", status, body)
	}
}

// taggedResourceGroupNames reads an ARM "list resource groups" response.
func taggedResourceGroupNames(body []byte) ([]string, error) {
	var list struct {
		Value []struct {
			Name string `json:"name"`
		} `json:"value"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(list.Value))
	for _, v := range list.Value {
		names = append(names, v.Name)
	}
	return names, nil
}
