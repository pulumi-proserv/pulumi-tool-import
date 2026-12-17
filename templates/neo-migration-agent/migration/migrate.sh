#!/usr/bin/env bash
# Imports a Terraform workspace into an existing Pulumi stack and checks that
# the program matches it. Safe to change code and run again: resources already
# in the stack are skipped.
#
# A failed step doesn't stop the run. Every later step that can still do
# something useful runs too, so one log shows as many problems as possible. The
# script then exits 0 whether or not the result is clean: read the report at the
# end of the log. It exits 2 if it cannot start.
#
# Run from the Pulumi project directory, with read-only cloud credentials.
#
# Required: TARGET_STACK  org/project/stack. The stack must already exist.
#           TF_DIR        Terraform root directory.
# Optional: MAPPING_FILE  mappings.yaml for `resolve` and `patch-state`.
#           BATCH_SIZE    resources per import batch (default 50).
#           TF_WORKSPACE  Terraform workspace, read by tofu.
#           TFC_HOSTNAME, TFC_ORGANIZATION, TFC_WORKSPACE, TFC_TOKEN
#                         read state from a Terraform Cloud-compatible API
#                         instead of the configured backend.
# shellcheck disable=SC2329 # `attempt` calls these functions indirectly
set -uo pipefail
umask 077 # .import holds state and decrypted backups

report=()
clean=1
state_args=()

# attempt NAME COMMAND... runs a step and records the result without stopping.
# `set -e` has no effect inside it, so step functions return on error themselves.
attempt() {
    local name="$1"
    shift
    printf '\n=== %s ===\n' "$name"
    if "$@"; then
        report+=("ok       $name")
    else
        report+=("FAILED   $name")
        clean=0
        return 1
    fi
}
skip() { report+=("skipped  $1: $2"); clean=0; }
die() { echo "CANNOT START: $*" >&2; exit 2; }
tool() { pulumi plugin run import -- "$@"; }

[[ -n "${TARGET_STACK:-}" ]] || die "set TARGET_STACK to org/project/stack"
[[ -n "${TF_DIR:-}" ]] || die "set TF_DIR to the Terraform root directory"
IFS=/ read -r org project stack extra <<<"$TARGET_STACK"
[[ -n "$org" && -n "$project" && -n "$stack" && -z "$extra" ]] ||
    die "TARGET_STACK must be org/project/stack"
[[ -f Pulumi.yaml ]] || die "run this from the Pulumi project directory"
[[ -d "$TF_DIR" ]] || die "TF_DIR not found: $TF_DIR"
for cmd in pulumi jq tofu; do
    command -v "$cmd" >/dev/null || die "$cmd is not installed"
done

mapping=()
if [[ -n "${MAPPING_FILE:-}" ]]; then
    [[ -f "$MAPPING_FILE" ]] || die "MAPPING_FILE not found: $MAPPING_FILE"
    mapping=(--mapping-file "$MAPPING_FILE")
fi

work=.import
git check-ignore -q "$work/x" || die "add $work/ to .gitignore: it will hold secrets"
rm -rf "$work"
mkdir -p "$work/backups" || die "cannot create $work"

run_digest() {
    if [[ -n "${TFC_HOSTNAME:-}" ]]; then
        tofu -chdir="$TF_DIR" init -input=false -backend=false || return
        state_args=(--hostname "$TFC_HOSTNAME" --organization "${TFC_ORGANIZATION:-}"
            --workspace "${TFC_WORKSPACE:-}" --token-env TFC_TOKEN)
    else
        tofu -chdir="$TF_DIR" init -input=false || return
        tofu -chdir="$TF_DIR" state pull >"$work/terraform.tfstate" || return
        [[ -s "$work/terraform.tfstate" ]] || { echo "Terraform state is empty" >&2; return 1; }
        state_args=(--state-file "$work/terraform.tfstate")
    fi
    # Writing secrets to the stack config here would hide one that is missing
    # from Git or ESC, because this checkout is thrown away.
    tool digest tf --from "$TF_DIR" --out "$work/digest.json" \
        --pulumi-project "$project" --pulumi-stack "$stack" --project-dir . \
        --skip-secrets "${state_args[@]}"
}

# Previews the program, writing its creates to an import skeleton.
preview_skeleton() {
    pulumi preview --stack "$TARGET_STACK" --json \
        --import-file "$work/skeleton.json" >"$work/preview.json" && return
    jq -r '.diagnostics[]?.message' "$work/preview.json" >&2
    return 1
}

# Explicit providers must be in state before anything is imported through them.
# Creating a provider changes stack state only.
create_providers() {
    pulumi up --stack "$TARGET_STACK" --yes --skip-preview "$@" && preview_skeleton
}

# Lists explicit providers the program would create, with the components that
# contain them: a targeted update fails if a parent is missing.
provider_targets() {
    jq -r '[.steps[]? | select(.op == "create")] as $creates
        | ($creates | map({key: .urn, value: (.newState.parent // "")}) | from_entries) as $parents
        | [$creates[].urn
            | select(test("pulumi:providers:[^:]+::") and (test("::default(_[^:]*)?$") | not))
            | recurse($parents[.] // empty; $parents[.] != null)]
        | unique[] | select(test("::pulumi:pulumi:Stack::") | not)' "$work/preview.json"
}

# Counts resources, leaving out components, in an import file.
count() { jq '[.resources[]? | select(.component != true)] | length' "$1"; }

# Writes ready.json with every resource that has an ID, and fails if any don't.
# Terraform gives every random_password the ID "none". Importing that would
# record the password itself as "none", and the next update would replace it.
run_resolve() {
    tool resolve tf --digest "$work/digest.json" --import-file "$work/skeleton.json" \
        ${mapping[@]+"${mapping[@]}"} --out "$work/resolved.json" || return
    jq '.resources |= map(select(.component == true or (.id | IN("<PLACEHOLDER>", "none") | not)))' \
        "$work/resolved.json" >"$work/ready.json" || return

    local missing
    missing=$(jq -r '.resources[]? | select(.component != true and (.id | IN("<PLACEHOLDER>", "none")))
        | "  \(.type)  \(.name)"' "$work/resolved.json") || return
    [[ -z "$missing" ]] && return
    printf 'No import ID for:\n%s\n' "$missing" >&2
    echo "Fix mappings.yaml, or remove resources that Terraform does not manage." >&2
    echo "For a RandomPassword, read the existing value from secret config instead." >&2
    return 1
}

attempt "digest" run_digest

if attempt "skeleton preview" preview_skeleton; then
    targets=()
    while IFS= read -r urn; do
        [[ -z "$urn" ]] || targets+=(--target "$urn")
    done < <(provider_targets)
    providers_ok=1
    if ((${#targets[@]})); then
        attempt "create providers" create_providers "${targets[@]}" || providers_ok=0
    fi

    if [[ ! -s "$work/digest.json" ]]; then
        skip "resolve, import, patch-state" "no digest"
    elif ((!providers_ok)); then
        skip "resolve, import, patch-state" "providers are not in state"
    else
        if (($(count "$work/skeleton.json") > 0)); then
            attempt "resolve" run_resolve
            if [[ ! -s "$work/ready.json" ]]; then
                skip "import" "resolve wrote no import file"
            elif (($(count "$work/ready.json") > 0)); then
                attempt "import" tool import --file "$work/ready.json" --project-dir . \
                    --stack "$TARGET_STACK" --batch-size "${BATCH_SIZE:-50}"
            fi
        else
            echo "Every resource in the program is already in the stack."
        fi

        non_importable=()
        if [[ -s "$work/resolved.non-importable.json" ]]; then
            non_importable=(--non-importable "$work/resolved.non-importable.json")
        fi
        attempt "patch-state" tool patch-state tf --digest "$work/digest.json" \
            --config-dir "$TF_DIR" --project-dir . --stack "$TARGET_STACK" \
            --backup-dir "$work/backups" \
            ${mapping[@]+"${mapping[@]}"} ${non_importable[@]+"${non_importable[@]}"}
    fi
    attempt "final preview" pulumi preview --stack "$TARGET_STACK" --diff --expect-no-changes
else
    skip "all later steps" "the program does not preview"
fi

printf '\n=== report ===\n'
printf '%s\n' "${report[@]}"
if ((clean)); then
    echo "CLEAN: $TARGET_STACK matches its program."
else
    echo "NOT CLEAN: fix the problems above and run this again."
fi
exit 0
