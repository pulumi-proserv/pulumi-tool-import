# Neo Terraform migration agent

This template creates a custom Pulumi Neo agent that migrates a Terraform workspace into one Pulumi stack. The
agent runs `pulumi-tool-import`, fixes the Pulumi program until a preview shows no changes, and pushes the result
to a branch or pull request. The stack then holds the imported state.

Each deployment creates an agent and a role for **one target stack**. The role can change that stack and open the
ESC environments you name. It can't use other stacks or environments.

This is experimental. It has been tested on a small AWS workspace whose Pulumi program was already drafted.

## Before you start

You need:

- **Permission to create roles and agents** in your Pulumi Cloud organization.
- **A target stack.** Create an empty one with `pulumi stack init <org>/<project>/<stack>`.
- **A GitHub repository that Neo can access**, with the Terraform code, a draft Pulumi program and a mappings
  file:

      resources:
        aws_s3_bucket.example: example
        module.web.aws_lb.this: web/this

- **An ESC environment with read-only cloud credentials**, set as `environmentVariables`. They must be able to
  read the Terraform state and the resources being migrated.
- **An ESC environment with the secrets from Terraform**, if it has any. Fill it once with
  `migration/setup-secrets.sh`, then import it in the target stack's config.

The agent runs code before anyone reviews it. It can read every secret in the Terraform state, so use credentials
that can't change anything and reach only what the migration needs. If either environment imports others, the role
also needs access to those: add them in `index.ts`.

## Create an agent

    mkdir neo-migration-agent && cd neo-migration-agent
    pulumi new https://github.com/pulumi-proserv/pulumi-tool-import/templates/neo-migration-agent
    pulumi up

| Setting | Meaning | Default |
| --- | --- | --- |
| `targetStack` | Stack to migrate into, as `project/stack` | required |
| `cloudEnvironment` | ESC environment with read-only cloud credentials, as `project/environment` | required |
| `secretsEnvironment` | ESC environment with the secrets from Terraform | none |
| `terraformDir` | Terraform root directory in the repository being migrated | `terraform` |
| `pulumiDir` | Pulumi project directory in that repository | `pulumi` |
| `mappingFile` | Mappings file in that repository | `migration/mappings.yaml` |
| `toolRef` | Branch, tag or commit of `pulumi-tool-import` that the agent runs | `main` |

Set `toolRef` to a commit if you want every run to use the same version.

## Migrate another stack

Add a stack to this project. Each one creates a separate agent and role:

    pulumi stack init app-prod
    pulumi config set targetStack app/prod
    pulumi config set cloudEnvironment app/prod-read-only
    pulumi up

## Run the agent

Start a task with the agent in Pulumi Cloud, and name the repository and the pull request or branch. For example:

> Migrate the Terraform workspace in acme/app, on the branch pulumi-migration.

Review the pull request before you merge it. When the migration is finished, run `pulumi destroy` here to delete
the agent and its role. This doesn't affect the migrated stack.
