#!/usr/bin/env bash
# Installs OpenTofu and this checkout's import plugin, which migrate.sh needs.
# Linux only. Needs curl, git and jq.
#
# Optional: BIN_DIR  writable directory that comes first on PATH (default /usr/local/bin).
set -euo pipefail
case "$(uname -m)" in
x86_64)
    arch=amd64
    go_sha=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
    tofu_sha=e73868ab8abaca15d3c974dcf6a5e878860d6f2212867433aa3d8f2b43a492d9 ;;
aarch64 | arm64)
    arch=arm64
    go_sha=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
    tofu_sha=b31a2af2a99d49da6eb429cbbb5f4e8323f9c48d1aeb8c1294e4e5bdb5012416 ;;
*) echo "unsupported machine: $(uname -m)" >&2; exit 1 ;;
esac
for cmd in curl git jq; do
    command -v "$cmd" >/dev/null || { echo "$cmd is not installed" >&2; exit 1; }
done

src=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
bin=${BIN_DIR:-/usr/local/bin}
mkdir -p "$bin"
export PATH="$bin:$PATH"

work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
fetch() { # URL SHA256 FILE
    curl -fsSL --retry 3 -o "$work/$3" "$1"
    echo "$2  $work/$3" | sha256sum -c -
}

fetch "https://github.com/opentofu/opentofu/releases/download/v1.11.5/tofu_1.11.5_linux_$arch.tar.gz" "$tofu_sha" tofu.tgz
tar -xzf "$work/tofu.tgz" -C "$bin" tofu

fetch "https://go.dev/dl/go1.27.5.linux-$arch.tar.gz" "$go_sha" go.tgz
tar -xzf "$work/go.tgz" -C "$work"
(cd "$src" && GOPATH="$work/gopath" GOCACHE="$work/gocache" CGO_ENABLED=0 \
    "$work/go/bin/go" build -trimpath -ldflags "-s -w" -o "$bin/pulumi-tool-import" .)

tofu version
pulumi plugin run import -- resolve tf --help >/dev/null
echo "import plugin ok: $(git -C "$src" rev-parse --short HEAD)"
