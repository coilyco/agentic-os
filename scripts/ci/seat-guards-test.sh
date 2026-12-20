#!/usr/bin/env bash
# Builds the seat guardfiles with umbra and runs the fs guard cases against the binaries.
# Needs umbra and Go on PATH. Ports tests/test_fs_shims.py, which stays until this passes.
set -u
here=$(cd "$(dirname "$0")/../seat-guards" && pwd)
work=$(mktemp -d)
trap '/bin/rm -rf "$work"' EXIT
fails=0

# One project per tool: umbra refuses to merge two replacements into one binary.
for tool in rm mv find aws; do
  mkdir -p "$work/proj-$tool" && cp -R "$here/$tool/.umbra" "$work/proj-$tool/" || exit 2
  (cd "$work/proj-$tool" && umbra lock && umbra controls && umbra install --shim-dir "$work/shims") || exit 2
done

# controls must fail on a broken gate, or a pass proves nothing. Widened: /tmp, where
# the cases live, is a root, so the outside case is admitted. Narrowed: no shadow root.
mutate() {
  label=$1 sedexpr=$2 want=$3
  /bin/rm -rf "$work/proj-mut" && mkdir -p "$work/proj-mut" && cp -R "$here/rm/.umbra" "$work/proj-mut/"
  sed -i "$sedexpr" "$work/proj-mut/.umbra/rm.guardfile.kdl"
  out=$(cd "$work/proj-mut" && umbra lock >/dev/null 2>&1; umbra controls 2>&1); rc=$?
  if [ "$rc" -ne 0 ] && printf '%s' "$out" | grep -qF "$want"; then
    printf 'ok   controls fail on a %s gate\n' "$label"
  else
    printf 'FAIL controls on a %s gate (rc=%s, wanted a failure naming %s): %s\n' "$label" "$rc" "$want" "$out"
    fails=$((fails + 1))
  fi
}
mutate widened 's|^\( *\)root-env "AOS_FS_GUARD_ROOTS"|&\n\1root "/tmp"|' "outside the shadow"
mutate narrowed 's|root-parent-env "AOS_NATIVE_SESSION_PROJECTS"|root-parent-env "AOS_NO_SUCH_ROOT"|' "inside the shadow"

shadow="$work/private/tmp/u1/sess"
projects="$shadow/projects"
outside="$work/private/tmp/elsewhere"
mkdir -p "$projects" "$outside"
# A stand-in aws records the calls that reach it, so an admitted call is visible.
mkdir -p "$work/fake"
printf '#!/bin/sh\necho "$*" >> "$(dirname "$0")/calls"\n' >"$work/fake/aws"
chmod +x "$work/fake/aws"
SAFE_PATH="$work/shims:$work/fake:/usr/bin:/bin"

# call <dir> <tool> args...: runs the built binary with the shadow named, stderr in $err.
call() {
  dir=$1 tool=$2
  shift 2
  err=$(cd "$dir" && env AOS_NATIVE_SESSION_PROJECTS="$projects" PATH="$SAFE_PATH" "$work/shims/$tool" "$@" 2>&1 >/dev/null)
  rc=$?
}

# expect <label> <rc> <path or empty> <exists 0/1> -- <dir> <tool> args...
expect() {
  label=$1 want=$2 path=$3 exists=$4
  shift 5
  call "$@"
  ok=1
  [ "$rc" -eq "$want" ] || ok=0
  if [ -n "$path" ]; then
    if [ -e "$path" ] || [ -L "$path" ]; then [ "$exists" -eq 1 ] || ok=0; else [ "$exists" -eq 0 ] || ok=0; fi
  fi
  if [ "$want" -eq 2 ] && ! printf '%s' "$err" | grep -qF "${needle-outside the session shadow}"; then ok=0; fi
  if [ "$ok" -eq 1 ]; then printf 'ok   %s\n' "$label"; else printf 'FAIL %s (rc=%s, wanted %s): %s\n' "$label" "$rc" "$want" "$err"; fails=$((fails + 1)); fi
}

mkdir -p "$projects/tree/sub"
expect "rm inside the shadow runs" 0 "$projects/tree" 0 -- "$shadow" rm -rf "$projects/tree"

mkdir -p "$outside/decoy"
expect "rm outside is refused and leaves the decoy" 2 "$outside/decoy" 1 -- "$shadow" rm -rf "$outside/decoy"
rel=$(python3 -c 'import os,sys;print(os.path.relpath(sys.argv[1],sys.argv[2]))' "$outside/decoy" "$projects")
expect "rm relative escape is refused" 2 "$outside/decoy" 1 -- "$projects" rm -rf "$rel"

mkdir -p "$outside/real" && ln -s "$outside" "$projects/link"
expect "rm through a symlink parent is refused" 2 "$outside/real" 1 -- "$shadow" rm -rf "$projects/link/real"
expect "rm of a symlink inside removes the link only" 0 "$projects/link" 0 -- "$shadow" rm "$projects/link"

: >"$outside/-rf"
expect "double dash hides no operand" 2 "$outside/-rf" 1 -- "$shadow" rm -- "$outside/-rf"

: >"$outside/a.tmp"
expect "find -delete outside is refused" 2 "$outside/a.tmp" 1 -- "$shadow" find "$outside" -name '*.tmp' -delete
expect "read-only find outside passes" 0 "" 0 -- "$shadow" find "$outside" -name '*.tmp'
expect "find -exec outside is refused" 2 "$outside/a.tmp" 1 -- "$shadow" find "$outside" -exec rm '{}' ';'
: >"$projects/e.tmp"
expect "find -exec inside runs" 0 "" 0 -- "$shadow" find "$projects" -name e.tmp -exec test -e '{}' ';'
needle="" expect "find -exec with a glued terminator is still refused" 2 "" 0 -- "$shadow" find "$projects" -exec test -e '{}x' ';'
for flag in -L -H -P -O2; do
  expect "find $flag does not hide the start point" 2 "$outside/decoy" 1 -- "$projects" find "$flag" "$outside/decoy" -delete
done
expect "find -fprint outside is refused" 2 "$outside/report" 0 -- "$projects" find . -fprint "$outside/report"
printf '%s\0' "$outside/decoy" >"$projects/starts"
expect "find -files0-from writing is refused" 2 "$outside/decoy" 1 -- "$projects" find -files0-from "$projects/starts" -delete

: >"$projects/a"
expect "mv to outside is refused" 2 "$projects/a" 1 -- "$shadow" mv "$projects/a" "$outside/a"
expect "mv inside runs" 0 "$projects/b" 1 -- "$shadow" mv "$projects/a" "$projects/b"
: >"$outside/keep"
expect "mv -t inside of an outside file is refused" 2 "$outside/keep" 1 -- "$shadow" mv -t "$projects" "$outside/keep"
for spelling in "-t$outside" "-vt$outside" "--target=$outside" "--target-dir=$outside"; do
  : >"$projects/file"
  expect "mv $spelling is checked" 2 "$projects/file" 1 -- "$shadow" mv "$spelling" "$projects/file"
done
: >"$projects/c"
expect "mv -S value is not read as a path" 0 "$projects/d" 1 -- "$projects" mv -S /bak c d

mkdir -p "$outside/sub" && : >"$outside/victim" && ln -s "$outside/sub" "$projects/dl"
for operand in "dl/../victim" "$projects/dl/../victim" "dl/.." "dl/../"; do
  expect "rm $operand is judged where the kernel goes" 2 "$outside/victim" 1 -- "$projects" rm -rf "$operand"
done

# reached <label> <1 if the stand-in must see the call, else 0> -- <aws args>
reached() {
  label=$1 want=$2
  shift 3
  : >"$work/fake/calls"
  call "$shadow" aws "$@"
  seen=0
  [ -s "$work/fake/calls" ] && seen=1
  if [ "$seen" -eq "$want" ] && { [ "$want" -eq 1 ] || [ "$rc" -ne 0 ]; }; then
    printf 'ok   %s\n' "$label"
  else
    printf 'FAIL %s (rc=%s, reached=%s): %s\n' "$label" "$rc" "$seen" "$err"
    fails=$((fails + 1))
  fi
}
reached "aws ssm delete-parameter is refused" 0 -- ssm delete-parameter --name x
reached "aws ssm delete-parameters is refused" 0 -- ssm delete-parameters --names a b
reached "a global flag before ssm does not hide it" 0 -- --region us-east-1 ssm delete-parameter --name x
reached "a global flag after ssm does not hide it" 0 -- ssm --region us-east-1 delete-parameter --name x
reached "an abbreviated global flag does not hide it" 0 -- --reg us-east-1 ssm delete-parameter --name x
reached "aws ssm get-parameter is forwarded" 1 -- ssm get-parameter --name x
reached "aws s3 ls is forwarded" 1 -- s3 ls
reached "a global flag before a forwarded verb is forwarded" 1 -- --region us-east-1 ssm get-parameter --name x

# Inert with no roots named, and bound by AOS_FS_GUARD_ROOTS alone.
mkdir -p "$work/free/v"
err=$(env -u AOS_NATIVE_SESSION_PROJECTS -u AOS_FS_GUARD_ROOTS PATH="$SAFE_PATH" "$work/shims/rm" -rf "$work/free/v" 2>&1); rc=$?
if [ "$rc" -eq 0 ] && [ ! -e "$work/free/v" ]; then echo "ok   inert with no roots named"; else echo "FAIL inert with no roots named: $err"; fails=$((fails + 1)); fi
mkdir -p "$work/free/keep"
err=$(env -u AOS_NATIVE_SESSION_PROJECTS AOS_FS_GUARD_ROOTS="$projects" PATH="$SAFE_PATH" "$work/shims/rm" -rf "$work/free/keep" 2>&1); rc=$?
if [ "$rc" -eq 2 ] && [ -e "$work/free/keep" ]; then echo "ok   AOS_FS_GUARD_ROOTS alone binds"; else echo "FAIL AOS_FS_GUARD_ROOTS alone binds (rc=$rc): $err"; fails=$((fails + 1)); fi

printf '\n%s case(s) failed\n' "$fails"
[ "$fails" -eq 0 ]
