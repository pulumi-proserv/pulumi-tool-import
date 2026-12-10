# Fixture for TestComposedImportIDsAgainstMockedAWS (test/e2e/composed_test.go).
#
# It runs against a moto server, never real AWS: the test points every AWS
# client at the server with AWS_ENDPOINT_URL and gives them fake credentials.
# What it proves is that each Pulumi import ID "resolve tf" composes is one the
# provider accepts and reads back to the same resource, so a mock that answers
# the provider's reads is enough.
#
# One resource per composition category in pkg/importid:
#   - aws_route: one-of-three destination attributes joined onto the route
#     table ID (TFCustom).
#   - aws_security_group_rule: a list attribute (cidr_blocks) joined into the
#     ID (TFCustom).
#   - aws_route_table_association: a conditional choice between two possible
#     target attributes (TFCustom).
#   - aws_kinesis_stream: the state ID is the ARN, but the composer must
#     import by name instead (TFCustom alias).
#   - aws_cloudwatch_log_stream: a scraped two-field template
#     ({log_group_name}:{id}).
#   - aws_iam_role_policy_attachment: a scraped two-field template
#     ({role}/{policy_arn}).
# The rest exist because those six need them.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.100"
    }
  }
}

provider "aws" {
  region = "us-west-2"
}

locals {
  name = "tool-import-composed"
  tags = {
    Name = local.name
  }
}

resource "aws_vpc" "main" {
  cidr_block = "10.42.0.0/16"
  tags       = local.tags
}

resource "aws_route_table" "rt" {
  vpc_id = aws_vpc.main.id
  tags   = local.tags
}

resource "aws_internet_gateway" "igw" {
  vpc_id = aws_vpc.main.id
  tags   = local.tags
}

resource "aws_route" "igw_route" {
  route_table_id         = aws_route_table.rt.id
  destination_cidr_block = "0.0.0.0/0"
  gateway_id             = aws_internet_gateway.igw.id
}

resource "aws_security_group" "sg" {
  name   = "${local.name}-sg"
  vpc_id = aws_vpc.main.id
  tags   = local.tags
}

resource "aws_security_group_rule" "sgrule" {
  type              = "ingress"
  security_group_id = aws_security_group.sg.id
  from_port         = 443
  to_port           = 443
  protocol          = "tcp"
  cidr_blocks       = ["10.0.0.0/8", "10.1.0.0/16"]
}

resource "aws_subnet" "subnet" {
  vpc_id     = aws_vpc.main.id
  cidr_block = "10.42.1.0/24"
  tags       = local.tags
}

resource "aws_route_table_association" "assoc" {
  subnet_id      = aws_subnet.subnet.id
  route_table_id = aws_route_table.rt.id
}

resource "aws_kinesis_stream" "stream" {
  name             = "${local.name}-stream"
  shard_count      = 1
  retention_period = 24
  tags             = local.tags
}

resource "aws_cloudwatch_log_group" "lg" {
  name              = "/${local.name}/lg"
  retention_in_days = 1
  tags              = local.tags
}

resource "aws_cloudwatch_log_stream" "ls" {
  name           = "${local.name}-ls"
  log_group_name = aws_cloudwatch_log_group.lg.name
}

resource "aws_iam_role" "role" {
  name = "${local.name}-role"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "lambda.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })
  tags = local.tags
}

resource "aws_iam_role_policy_attachment" "rpa" {
  role       = aws_iam_role.role.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
}
