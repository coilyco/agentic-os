#!/usr/bin/env bash
# Packs this host's seat guardfiles and Go kube and ssh guard as one tarball.
# usage: seat-guards-package.sh <version> <outdir>. Needs umbra and Go on PATH.
set -euo pipefail
version=${1:?usage: seat-guards-package.sh <version> <outdir>}
out=${2:?usage: seat-guards-package.sh <version> <outdir>}
here=$(cd "$(dirname "$0")/../seat-guards" && pwd)
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "unsupported machine $(uname -m)" >&2; exit 2 ;;
esac
work=$(mktemp -d)
trap '/bin/rm -rf "$work"' EXIT

# One project per tool: umbra refuses to merge two replacements into one binary.
for dir in "$here"/*/; do
  tool=$(basename "$dir")
  mkdir -p "$work/proj-$tool" && cp -R "$dir/.umbra" "$work/proj-$tool/"
  (cd "$work/proj-$tool" && umbra lock && umbra install --set-version "$version" --shim-dir "$work/bin")
done

# The guards that read config per call are one Go program under five names (COI-5451).
(cd "$here/../../aosguard-release" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$work/bin/kubectl" ./seatguard)
for tool in helm ssh scp sftp; do ln "$work/bin/kubectl" "$work/bin/$tool"; done

mkdir -p "$out"
name="seat-guards-$os-$arch.tar.gz"
tar -C "$work/bin" -czf "$out/$name" .
(cd "$out" && { sha256sum "$name" 2>/dev/null || shasum -a 256 "$name"; } >"$name.sha256")
echo "packed $out/$name ($(tar -tzf "$out/$name" | sed 's|^\./||' | grep -v '^$' | sort | tr '\n' ' '))"
