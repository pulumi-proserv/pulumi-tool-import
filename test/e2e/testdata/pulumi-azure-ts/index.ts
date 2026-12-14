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

const zone = new azure.privatedns.Zone("blob_zone", {
    name: "privatelink.blob.core.windows.net",
    resourceGroupName: main.name,
    tags: tags,
});

new azure.privatedns.ZoneVirtualNetworkLink("blob_zone_link", {
    name: "pti-e2e-blob-link",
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

// A secret Azure never returns: container group secure environment
// variables are write-only. Terraform's random_password has state ID "none"
// and imports by its value, so it is not migrated: the value comes from the
// stack secret "digest tf" sets from Terraform state.
const apiKey = new pulumi.Config().requireSecret("worker_container_0_secure_environment_variables_API_KEY");

new azure.containerservice.Group("worker", {
    name: "pti-e2e-worker",
    resourceGroupName: main.name,
    location: main.location,
    osType: "Linux",
    ipAddressType: "None",
    restartPolicy: "Never",
    containers: [{
        name: "worker",
        image: "mcr.microsoft.com/azuredocs/aci-helloworld:latest",
        cpu: 0.5,
        memory: 0.5,
        environmentVariables: {
            MODE: "e2e",
        },
        secureEnvironmentVariables: {
            API_KEY: apiKey,
        },
    }],
    tags: tags,
});

// Storage account: the private endpoint target.
const storageName = `ptie2e${runId.toLowerCase().replace(/[^a-z0-9]/g, "")}`.substring(0, 24);

const data = new azure.storage.Account("data", {
    name: storageName,
    resourceGroupName: main.name,
    location: main.location,
    accountTier: "Standard",
    accountReplicationType: "LRS",
    minTlsVersion: "TLS1_2",
    publicNetworkAccessEnabled: false,
    tags: tags,
});

new azure.privatelink.Endpoint("data_endpoint", {
    name: "pti-e2e-blob-pe",
    resourceGroupName: main.name,
    location: main.location,
    subnetId: subnet.id,
    privateServiceConnection: {
        name: "blob",
        privateConnectionResourceId: data.id,
        subresourceNames: ["blob"],
        isManualConnection: false,
    },
    privateDnsZoneGroup: {
        name: "default",
        privateDnsZoneIds: [zone.id],
    },
    tags: tags,
});
