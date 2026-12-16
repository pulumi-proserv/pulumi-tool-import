// A pulumi-azure program that adopts resources built by hand, for
// TestAzureClickOpsImport (test/e2e/azure_clickops_test.go). The test creates
// the resources with az CLI commands, as someone working in the portal or a
// shell would, then imports them into this program with resolve program and
// patch-state program.
//
// The program is written the way the pulumi-clickops-import skill says: it
// declares what the team manages, with names and settings matching what's
// live, and leaves out what Azure creates and runs itself.

import * as pulumi from "@pulumi/pulumi";
import * as azure from "@pulumi/azure";

const config = new pulumi.Config("e2e");
const runId = config.require("runId");
const location = config.get("location") ?? "eastus";
const sqlLocation = config.get("sqlLocation") ?? "westus2";
const sqlAdminPassword = config.requireSecret("sqlAdminPassword");

const rg = new azure.core.ResourceGroup("rg", {
    name: `pti-co-${runId}`,
    location: location,
    tags: { purpose: "pulumi-tool-import-e2e", run_id: runId },
});

const nsg = new azure.network.NetworkSecurityGroup("nsg", {
    name: "pti-co-nsg",
    resourceGroupName: rg.name,
    location: rg.location,
});

const vnet = new azure.network.VirtualNetwork("vnet", {
    name: "pti-co-vnet",
    resourceGroupName: rg.name,
    location: rg.location,
    addressSpaces: ["10.50.0.0/16"],
});

new azure.network.Subnet("app", {
    name: "app",
    resourceGroupName: rg.name,
    virtualNetworkName: vnet.name,
    addressPrefixes: ["10.50.1.0/24"],
    // Azure now creates subnets as private; pulumi-azure defaults to true.
    defaultOutboundAccessEnabled: false,
});

new azure.authorization.UserAssignedIdentity("identity", {
    name: "pti-co-id",
    resourceGroupName: rg.name,
    location: rg.location,
});

const plan = new azure.appservice.ServicePlan("plan", {
    name: "pti-co-plan",
    resourceGroupName: rg.name,
    location: rg.location,
    osType: "Linux",
    skuName: "B1",
});

new azure.appservice.LinuxWebApp("web", {
    name: `pti-co-web-${runId}`,
    resourceGroupName: rg.name,
    location: rg.location,
    servicePlanId: plan.id,
    // What az webapp create (and the portal) set, where pulumi-azure's
    // defaults differ: declared so the import previews clean and an up
    // doesn't change the live site.
    clientAffinityEnabled: true,
    ftpPublishBasicAuthenticationEnabled: false,
    webdeployPublishBasicAuthenticationEnabled: false,
    siteConfig: {
        applicationStack: { nodeVersion: "22-lts" },
        alwaysOn: false,
        ftpsState: "FtpsOnly",
    },
});

new azure.mssql.Server("sql", {
    name: `pti-co-sql-${runId}`,
    resourceGroupName: rg.name,
    location: sqlLocation,
    version: "12.0",
    administratorLogin: "ptiadmin",
    administratorLoginPassword: sqlAdminPassword,
});
