// Pulumi program mirroring test/e2e/testdata/composed/tf/main.tf. Logical
// names match the Terraform resource names, and every input matches what
// Terraform created, so each imported resource previews as "same".

import * as aws from "@pulumi/aws";

const name = "tool-import-composed";
const tags = { Name: name };

const main = new aws.ec2.Vpc("main", {
    cidrBlock: "10.42.0.0/16",
    tags: tags,
});

const rt = new aws.ec2.RouteTable("rt", {
    vpcId: main.id,
    tags: tags,
});

const igw = new aws.ec2.InternetGateway("igw", {
    vpcId: main.id,
    tags: tags,
});

new aws.ec2.Route("igw_route", {
    routeTableId: rt.id,
    destinationCidrBlock: "0.0.0.0/0",
    gatewayId: igw.id,
});

// description is ForceNew and the two toolchains default it differently
// ("Managed by Terraform" vs "Managed by Pulumi"). Left unset, the imported
// group previews as a replacement, and the rule below is replaced with it —
// which reads as a wrong import ID when it is only a mismatched default.
const sg = new aws.ec2.SecurityGroup("sg", {
    name: `${name}-sg`,
    description: "Managed by Terraform",
    vpcId: main.id,
    tags: tags,
});

new aws.ec2.SecurityGroupRule("sgrule", {
    type: "ingress",
    securityGroupId: sg.id,
    fromPort: 443,
    toPort: 443,
    protocol: "tcp",
    cidrBlocks: ["10.0.0.0/8", "10.1.0.0/16"],
});

const subnet = new aws.ec2.Subnet("subnet", {
    vpcId: main.id,
    cidrBlock: "10.42.1.0/24",
    tags: tags,
});

new aws.ec2.RouteTableAssociation("assoc", {
    subnetId: subnet.id,
    routeTableId: rt.id,
});

new aws.kinesis.Stream("stream", {
    name: `${name}-stream`,
    shardCount: 1,
    retentionPeriod: 24,
    tags: tags,
});

const lg = new aws.cloudwatch.LogGroup("lg", {
    name: `/${name}/lg`,
    retentionInDays: 1,
    tags: tags,
});

new aws.cloudwatch.LogStream("ls", {
    name: `${name}-ls`,
    logGroupName: lg.name,
});

const role = new aws.iam.Role("role", {
    name: `${name}-role`,
    // Keys in sorted order, as Terraform's jsonencode writes them.
    assumeRolePolicy: JSON.stringify({
        Statement: [{
            Action: "sts:AssumeRole",
            Effect: "Allow",
            Principal: { Service: "lambda.amazonaws.com" },
        }],
        Version: "2012-10-17",
    }),
    tags: tags,
});

new aws.iam.RolePolicyAttachment("rpa", {
    role: role.name,
    policyArn: "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole",
});
