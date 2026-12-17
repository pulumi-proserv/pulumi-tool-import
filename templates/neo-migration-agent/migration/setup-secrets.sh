#!/usr/bin/env bash
# Copies the secrets in a Terraform state to an ESC environment. Run it once, as
# someone who can write that environment, and again if those secrets change.
# migrate.sh then only reads it.
#
# Run from the Pulumi project directory, with `tofu init` done in TF_DIR.
#
# Required: TARGET_STACK  org/project/stack. Its key encrypts a scratch copy.
#           TF_DIR        Terraform root directory.
#           SECRETS_ENV   org/project/env. Created if missing. REPLACES its whole
#                         definition, so it must hold nothing else.
set -euo pipefail
umask 077
: "${TARGET_STACK:?}" "${TF_DIR:?}" "${SECRETS_ENV:?}"
IFS=/ read -r _ project stack <<<"$TARGET_STACK"

# Values go through files and pipes, never arguments or the log.
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp Pulumi.yaml "$work/"
tofu -chdir="$TF_DIR" state pull >"$work/terraform.tfstate"
pulumi plugin run import -- digest tf --from "$TF_DIR" --out "$work/digest.json" \
    --state-file "$work/terraform.tfstate" --skip-import-check \
    --pulumi-project "$project" --pulumi-stack "$TARGET_STACK" --project-dir "$work"
pulumi config --cwd "$work" --stack "$TARGET_STACK" --show-secrets --json >"$work/config.json"

# ESC takes a secret literally. In a plain value it reads `$` as the start of a
# reference, and `$$` as a literal `$`.
jq '{values: {pulumiConfig: map_values(
        if .secret then {"fn::secret": .value} else (.value | gsub("\\$"; "$$")) end)}}' \
    "$work/config.json" >"$work/env.json"
pulumi env get "$SECRETS_ENV" >/dev/null 2>&1 || pulumi env init "$SECRETS_ENV"
pulumi env edit "$SECRETS_ENV" --file - <"$work/env.json"

# `env edit` can exit 0 without saving, so compare what ESC returns.
pulumi env open "$SECRETS_ENV" pulumiConfig --format json >"$work/saved.json"
jq -en --slurpfile want "$work/config.json" --slurpfile got "$work/saved.json" \
    '($want[0] | map_values(.value)) == $got[0]' >/dev/null ||
    { echo "$SECRETS_ENV does not match the secrets in Terraform" >&2; exit 1; }
echo "Wrote $(jq length "$work/config.json") values to $SECRETS_ENV. Import it in the config of $TARGET_STACK:"
printf 'environment:\n  - %s\n' "${SECRETS_ENV#*/}"
echo "Pulumi.$stack.yaml should then hold no encrypted values."
