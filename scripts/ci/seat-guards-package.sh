#!/usr/bin/env bash
# Builds every seat guardfile and packs this host's binaries as one tarball.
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

mkdir -p "$out"
name="seat-guards-$os-$arch.tar.gz"
tar -C "$work/bin" -czf "$out/$name" .
(cd "$out" && { sha256sum "$name" 2>/dev/null || shasum -a 256 "$name"; } >"$name.sha256")
echo "packed $out/$name ($(tar -tzf "$out/$name" | sed 's|^\./||' | grep -v '^$' | sort | tr '\n' ' '))"
