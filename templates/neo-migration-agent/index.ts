import * as crypto from "crypto";
import * as fs from "fs";
import * as pulumi from "@pulumi/pulumi";
import * as pulumiservice from "@pulumi/pulumiservice";

const config = new pulumi.Config();
const org = pulumi.getOrganization();

// These values go into shell commands in the agent's instructions.
function checked(key: string, value: string): string {
    if (!/^[\w.\/-]+$/.test(value) || value.startsWith("-")) {
        throw new Error(`${key} may contain only letters, digits and . _ / -, and can't start with "-": "${value}"`);
    }
    return value;
}

// Splits "project/name". Accepts "org/project/name" for the current organization.
function parse(key: string, value: string): { project: string; name: string } {
    const parts = checked(key, value).split("/");
    if (parts.length === 3 && parts[0] === org) {
        parts.shift();
    }
    if (parts.length !== 2 || parts.some(part => part === "")) {
        throw new Error(`${key} must be project/name in the ${org} organization: "${value}"`);
    }
    return { project: parts[0], name: parts[1] };
}

const target = parse("targetStack", config.require("targetStack"));
const cloud = parse("cloudEnvironment", config.require("cloudEnvironment"));
const secretsEnvironment = config.get("secretsEnvironment");
const environments = [cloud];
if (secretsEnvironment) {
    environments.push(parse("secretsEnvironment", secretsEnvironment));
}

// Agent names allow lower-case letters, digits and hyphens, up to 64 characters. The hash
// keeps names distinct when shortening or replacing characters would make two the same.
const id = `${target.project}/${target.name}`;
const slug = id.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 44);
const hash = crypto.createHash("sha256").update(id).digest("hex").slice(0, 8);
const name = `tf-migrate-${slug}-${hash}`;

const stack = pulumiservice.getStackOutput({
    organizationName: org,
    projectName: target.project,
    stackName: target.name,
});

// The agent runs code before anyone reviews it, so it gets this one stack and the
// migration's own ESC environments, and nothing else.
const role = new pulumiservice.OrganizationRole("role", {
    organizationName: org,
    name,
    description: `Migrate Terraform into ${id} and open only the migration's ESC environments.`,
    permissions: pulumiservice.buildRolePermissionsOutput({
        stackRules: [{
            id: stack.stackId,
            scopes: ["stack:read", "stack:write", "stack:import", "stack:export", "stack:encrypt", "stack:decrypt"],
        }],
        environmentRules: environments.map(env => ({
            id: pulumiservice.getEnvironmentOutput({
                organizationName: org,
                projectName: env.project,
                name: env.name,
            }).environmentId,
            scopes: ["environment:read", "environment:open"],
        })),
    }).permissions,
});

const values: Record<string, string> = {
    TARGET_STACK: `${org}/${id}`,
    CLOUD_ENVIRONMENT: `${org}/${cloud.project}/${cloud.name}`,
    TERRAFORM_DIR: checked("terraformDir", config.get("terraformDir") || "terraform"),
    PULUMI_DIR: checked("pulumiDir", config.get("pulumiDir") || "pulumi"),
    MAPPING_FILE: checked("mappingFile", config.get("mappingFile") || "migration/mappings.yaml"),
    TOOL_REF: checked("toolRef", config.get("toolRef") || "main"),
};
const instructions = fs.readFileSync("instructions.md", "utf8").replace(/{{(\w+)}}/g, (_, key) => {
    if (!(key in values)) {
        throw new Error(`instructions.md uses an unknown value: ${key}`);
    }
    return values[key];
});

const agent = new pulumiservice.api.agents.Definition("agent", {
    orgName: org,
    name,
    displayName: `Terraform migration: ${id}`,
    purpose: `Migrates a Terraform workspace into the ${id} stack.`,
    customInstructions: instructions,
    roleId: role.roleId,
    approvalMode: "auto",
    enabledIntegrations: [],
});

export const agentName = name;
export const agentId = agent.definitionID;
export const roleId = role.roleId;
export const targetStack = values.TARGET_STACK;
