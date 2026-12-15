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

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(text), 0o644))
}

// A fake azurerm checkout: a vendored SDK ID type used by a typed resource,
// azurerm's own parse ID types used by untyped resources through parse and
// validate, and a DNS record whose ID holds its record type.
func fakeCheckout(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "vendor/github.com/hashicorp/go-azure-sdk/resource-manager/web/2023-12-01/webapps/id_slot.go", `package webapps

func (id SlotId) ID() string {
	fmtString := "/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Web/sites/%s/slots/%s"
	return fmt.Sprintf(fmtString, id.SubscriptionId, id.ResourceGroupName, id.SiteName, id.SlotName)
}
`)
	write(t, root, "vendor/github.com/hashicorp/go-azure-helpers/resourcemanager/commonids/doc.go", "package commonids\n")
	write(t, root, "internal/services/appservice/linux_web_app_slot_resource.go", `package appservice

import (
	"github.com/hashicorp/go-azure-sdk/resource-manager/web/2023-12-01/webapps"
)

func (r LinuxWebAppSlotResource) ResourceType() string {
	return "azurerm_linux_web_app_slot"
}

func (r LinuxWebAppSlotResource) IDValidationFunc() pluginsdk.SchemaValidateFunc {
	return webapps.ValidateSlotID
}
`)
	write(t, root, "internal/services/synapse/parse/workspace.go", `package parse

func (id WorkspaceId) ID() string {
	fmtString := "/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Synapse/workspaces/%s"
	return fmt.Sprintf(fmtString, id.SubscriptionId, id.ResourceGroup, id.Name)
}
`)
	write(t, root, "internal/services/synapse/registration.go", `package synapse

func (r Registration) SupportedResources() map[string]*pluginsdk.Resource {
	return map[string]*pluginsdk.Resource{
		"azurerm_synapse_workspace":     resourceSynapseWorkspace(),
		"azurerm_synapse_workspace_key": resourceSynapseWorkspaceKey(),
	}
}
`)
	write(t, root, "internal/services/synapse/synapse_workspace_resource.go", `package synapse

import (
	"github.com/hashicorp/terraform-provider-azurerm/internal/services/synapse/parse"
)

func resourceSynapseWorkspace() *pluginsdk.Resource {
	return &pluginsdk.Resource{
		Importer: pluginsdk.ImporterValidatingResourceId(func(id string) error {
			_, err := parse.WorkspaceID(id)
			return err
		}),

		Schema: map[string]*pluginsdk.Schema{},
	}
}
`)
	write(t, root, "internal/services/synapse/synapse_workspace_key_resource.go", `package synapse

import (
	"github.com/hashicorp/terraform-provider-azurerm/internal/services/synapse/validate"
)

func resourceSynapseWorkspaceKey() *pluginsdk.Resource {
	return &pluginsdk.Resource{
		Importer: pluginsdk.ImporterValidatingResourceId(validate.WorkspaceID),
	}
}
`)
	write(t, root, "internal/services/privatedns/parse/record.go", `package parse

func (id RecordId) ID() string {
	fmtString := "/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Network/privateDnsZones/%s/%s/%s"
	return fmt.Sprintf(fmtString, id.SubscriptionId, id.ResourceGroupName, id.PrivateDnsZoneName, string(id.RecordType), id.RelativeRecordSetName)
}
`)
	write(t, root, "internal/services/privatedns/private_dns_a_record_resource.go", `package privatedns

import (
	"github.com/hashicorp/terraform-provider-azurerm/internal/services/privatedns/parse"
)

func (r PrivateDnsARecordResource) ResourceType() string {
	return "azurerm_private_dns_a_record"
}

func (r PrivateDnsARecordResource) IDValidationFunc() pluginsdk.SchemaValidateFunc {
	return parse.ValidateRecordID
}
`)
	return root
}

func TestScan(t *testing.T) {
	t.Parallel()
	root := fakeCheckout(t)
	ids, err := indexIDTypes(root)
	require.NoError(t, err)
	res, err := findResources(root)
	require.NoError(t, err)

	render := func(tf string, inputs ...string) (string, map[string]string) {
		t.Helper()
		require.Contains(t, res, tf)
		ty, why := res[tf].template(ids)
		require.NotNil(t, ty, why)
		in := map[string]bool{}
		for _, i := range inputs {
			in[i] = true
		}
		return ty.render(in, tf)
	}

	tmpl, in := render("azurerm_linux_web_app_slot", "name", "appServiceId")
	assert.Equal(t, "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Web/sites/{siteName}/slots/{slotName}", tmpl)
	assert.Equal(t, map[string]string{"slotName": "name"}, in, "siteName has no input; it comes from appServiceId")

	tmpl, in = render("azurerm_synapse_workspace", "name", "resourceGroupName")
	assert.Equal(t, "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Synapse/workspaces/{name}", tmpl)
	assert.Equal(t, map[string]string{"resourceGroupName": "resourceGroupName", "name": "name"}, in)

	tmpl, _ = render("azurerm_synapse_workspace_key")
	assert.Contains(t, tmpl, "/workspaces/{name}", "validate.WorkspaceID resolves to parse.WorkspaceId")

	tmpl, _ = render("azurerm_private_dns_a_record", "name", "zoneName", "resourceGroupName")
	assert.Equal(t, "/subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Network/privateDnsZones/{privateDnsZoneName}/A/{relativeRecordSetName}", tmpl)
}
