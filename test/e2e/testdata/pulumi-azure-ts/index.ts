// Pulumi azure (v6, bridged over azurerm) program mirroring
// test/e2e/testdata/azurerm, for TestAzurermBridgedImport (test/e2e/azure_test.go).
//
// Logical names are unique across types: pulumi renames colliding import
// skeleton entries in registration order, which would make the explicit
// pairing in testdata/azurerm-mappings.yaml unstable. Names, tags and locations must be byte-identical to
// what Terraform created, or the import is not zero-diff.

import * as pulumi from "@pulumi/pulumi";
import * as azure from "@pulumi/azure";

const e2eConfig = new pulumi.Config("e2e");
const runId = e2eConfig.require("runId");
const location = e2eConfig.get("location") ?? "eastus";
const sqlLocation = e2eConfig.get("sqlLocation") ?? "westus2";

const tags = {
    purpose: "pulumi-tool-import-e2e",
    run_id: runId,
};

const main = new azure.core.ResourceGroup("main", {
    name: `pti-e2e-${runId}`,
    location: location,
    tags: tags,
});

// module.network
const vnet = new azure.network.VirtualNetwork("this", {
    name: "pti-e2e-vnet",
    resourceGroupName: main.name,
    location: main.location,
    addressSpaces: ["10.42.0.0/16"],
    tags: tags,
});

const nsg = new azure.network.NetworkSecurityGroup("endpoints_nsg", {
    name: "pti-e2e-endpoints-nsg",
    resourceGroupName: main.name,
    location: main.location,
    securityRules: [{
        name: "deny-internet-inbound",
        priority: 4000,
        direction: "Inbound",
        access: "Deny",
        protocol: "*",
        sourcePortRange: "*",
        destinationPortRange: "*",
        sourceAddressPrefix: "Internet",
        destinationAddressPrefix: "*",
    }],
    tags: tags,
});

const subnet = new azure.network.Subnet("endpoints", {
    name: "endpoints",
    resourceGroupName: main.name,
    virtualNetworkName: vnet.name,
    addressPrefixes: ["10.42.1.0/24"],
    privateEndpointNetworkPolicies: "Disabled",
});

new azure.network.SubnetNetworkSecurityGroupAssociation("endpoints_nsg_assoc", {
    subnetId: subnet.id,
    networkSecurityGroupId: nsg.id,
});

const zone = new azure.privatedns.Zone("sql_zone", {
    name: "privatelink.database.windows.net",
    resourceGroupName: main.name,
    tags: tags,
});

new azure.privatedns.ZoneVirtualNetworkLink("sql_zone_link", {
    name: "pti-e2e-sql-link",
    resourceGroupName: main.name,
    privateDnsZoneName: zone.name,
    virtualNetworkId: vnet.id,
    registrationEnabled: false,
    tags: tags,
});

new azure.privatedns.ARecord("app_record", {
    name: "app",
    zoneName: zone.name,
    resourceGroupName: main.name,
    ttl: 300,
    records: ["10.42.1.10"],
    tags: tags,
});

// App Service
const plan = new azure.appservice.ServicePlan("app_plan", {
    name: "pti-e2e-plan",
    resourceGroupName: main.name,
    location: main.location,
    osType: "Linux",
    skuName: "B1",
    tags: tags,
});

new azure.appservice.LinuxWebApp("app", {
    name: `pti-e2e-app-${runId}`,
    resourceGroupName: main.name,
    location: main.location,
    servicePlanId: plan.id,
    httpsOnly: true,
    siteConfig: {
        alwaysOn: false,
        applicationStack: {
            nodeVersion: "20-lts",
        },
    },
    appSettings: {
        EXAMPLE_SETTING: "value",
    },
    tags: tags,
});

// SQL. Terraform's random_password has state ID "none" and imports by its
// value, so it is not migrated: the password comes from the stack secret
// "digest tf" sets from Terraform state.
const password = new pulumi.Config().requireSecret("sql_administrator_login_password");

const sql = new azure.mssql.Server("sql", {
    name: `pti-e2e-sql-${runId}-${sqlLocation}`,
    resourceGroupName: main.name,
    location: sqlLocation,
    version: "12.0",
    administratorLogin: "ptiadmin",
    administratorLoginPassword: password,
    minimumTlsVersion: "1.2",
    publicNetworkAccessEnabled: false,
    tags: tags,
});

new azure.mssql.Database("db", {
    name: "pti-e2e-db",
    serverId: sql.id,
    skuName: "Basic",
    maxSizeGb: 2,
    storageAccountType: "Local",
    transparentDataEncryptionEnabled: true,
    shortTermRetentionPolicy: {
        retentionDays: 7,
    },
    tags: tags,
});

new azure.privatelink.Endpoint("sql_endpoint", {
    name: "pti-e2e-sql-pe",
    resourceGroupName: main.name,
    location: main.location,
    subnetId: subnet.id,
    privateServiceConnection: {
        name: "sql",
        privateConnectionResourceId: sql.id,
        subresourceNames: ["sqlServer"],
        isManualConnection: false,
    },
    privateDnsZoneGroup: {
        name: "default",
        privateDnsZoneIds: [zone.id],
    },
    tags: tags,
});
