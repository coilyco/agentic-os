#!/usr/bin/env bash
# Builds the seat guardfiles with umbra and runs the fs, aws and git cases against them.
# Needs umbra and Go on PATH. Ports tests/test_fs_shims.py, which stays until this passes.
set -u
here=$(cd "$(dirname "$0")/../seat-guards" && pwd)
work=$(mktemp -d)
trap '/bin/rm -rf "$work"' EXIT
fails=0

# One project per tool: umbra refuses to merge two replacements into one binary.
for tool in rm mv find chmod aws git; do
  mkdir -p "$work/proj-$tool" && cp -R "$here/$tool/.umbra" "$work/proj-$tool/" || exit 2
  (cd "$work/proj-$tool" && umbra lock && umbra controls && umbra install --shim-dir "$work/$([ "$tool" = git ] && echo gitshims || echo shims)") || exit 2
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
grant_env=

# call <dir> <tool> args...: runs the built binary with the shadow named, stderr in $err.
call() {
  dir=$1 tool=$2
  shift 2
  # shellcheck disable=SC2086 # grant_env is a list of NAME=value words by design
  err=$(cd "$dir" && env AOS_NATIVE_SESSION_PROJECTS="$projects" $grant_env PATH="$SAFE_PATH" "$work/shims/$tool" "$@" 2>&1 >/dev/null)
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

# COI-5520: the git hooks a seat may not remove, move over or rewrite, inside the shadow.
mkdir -p "$projects/repo/.git/hooks" && : >"$projects/repo/.git/hooks/pre-commit" && : >"$projects/x"
expect "rm of a git hook is refused" 2 "$projects/repo/.git/hooks/pre-commit" 1 -- "$shadow" rm "$projects/repo/.git/hooks/pre-commit"
expect "rm of the git directory is refused" 2 "$projects/repo/.git" 1 -- "$shadow" rm -rf "$projects/repo/.git"
expect "mv over a git hook is refused" 2 "$projects/x" 1 -- "$shadow" mv "$projects/x" "$projects/repo/.git/hooks/pre-commit"
expect "mv of a git hook is refused" 2 "$projects/repo/.git/hooks/pre-commit" 1 -- "$shadow" mv "$projects/repo/.git/hooks/pre-commit" "$projects/x"
expect "rm beside the hooks still runs" 0 "$projects/repo/notes" 0 -- "$shadow" rm -f "$projects/repo/notes"

# COI-5526: a find that starts above a repository skips the hooks it walks into.
: >"$projects/repo/empty1"
expect "find -delete from above a repo runs" 0 "$projects/repo/empty1" 0 -- "$shadow" find "$projects/repo" -type f -empty -delete
expect "find -delete leaves the git hook" 0 "$projects/repo/.git/hooks/pre-commit" 1 -- "$shadow" find "$projects/repo" -type f -empty -delete
expect "find -delete of the hooks directory is refused" 2 "$projects/repo/.git/hooks/pre-commit" 1 -- "$shadow" find "$projects/repo/.git/hooks" -delete
needle="inside .git/hooks" expect "find -delete from the repo root is refused over .git" 2 "$projects/repo/.git/hooks/pre-commit" 1 -- "$projects/repo" find .git -delete

# COI-5523: chmod judges the files, not the mode, and may not switch a hook off.
chmod 755 "$projects/repo/.git/hooks/pre-commit" && : >"$projects/plain" && : >"$outside/cmfile" && ln -s "$projects/repo/.git/hooks/pre-commit" "$projects/hooklink"
expect "chmod -x of a git hook is refused" 2 "$projects/repo/.git/hooks/pre-commit" 1 -- "$shadow" chmod -x "$projects/repo/.git/hooks/pre-commit"
[ -x "$projects/repo/.git/hooks/pre-commit" ] && echo "ok   the hook stayed executable" || { echo "FAIL the hook lost its bit"; fails=$((fails + 1)); }
expect "chmod through a link to a hook is refused" 2 "" 0 -- "$shadow" chmod -x "$projects/hooklink"
expect "chmod a-x of the hooks directory is refused" 2 "" 0 -- "$shadow" chmod a-x "$projects/repo/.git/hooks"
expect "chmod -R from above a repo is refused" 2 "" 0 -- "$projects" chmod -R a-x .
expect "chmod outside is refused" 2 "$outside/cmfile" 1 -- "$shadow" chmod +x "$outside/cmfile"
[ ! -x "$outside/cmfile" ] && echo "ok   the outside file stayed as it was" || { echo "FAIL the outside file changed"; fails=$((fails + 1)); }
expect "chmod +x of a file inside runs" 0 "" 0 -- "$shadow" chmod +x "$projects/plain"
[ -x "$projects/plain" ] && echo "ok   chmod +x took effect" || { echo "FAIL chmod +x did not run"; fails=$((fails + 1)); }
expect "chmod with a dash mode inside runs" 0 "" 0 -- "$projects" chmod -x plain
[ ! -x "$projects/plain" ] && echo "ok   chmod -x took effect" || { echo "FAIL chmod -x did not run"; fails=$((fails + 1)); }

# COI-5494: the command a find -exec runs, and links a find or mv follows (COI-5495).
mkdir -p "$outside/decoy2" && : >"$outside/decoy2/d1"
expect "find -exec rm outside is refused" 2 "$outside/decoy2" 1 -- "$shadow" find "$projects" -maxdepth 0 -exec rm -rf "$outside/decoy2" ';'
expect "find -exec /usr/bin/rm is refused" 2 "$outside/decoy2" 1 -- "$shadow" find "$projects" -maxdepth 0 -exec /usr/bin/rm -rf "$outside/decoy2" ';'
expect "find -execdir rm is refused" 2 "$outside/decoy2" 1 -- "$shadow" find "$projects" -maxdepth 0 -execdir rm -rf "$outside/decoy2" ';'
expect "find -exec cp onto an outside file is refused" 2 "$outside/decoy2/d1" 1 -- "$shadow" find "$projects" -maxdepth 0 -exec cp /dev/null "$outside/decoy2/d1" ';'
expect "find -exec find -delete is refused" 2 "$outside/decoy2" 1 -- "$shadow" find "$projects" -maxdepth 0 -exec find "$outside/decoy2" -delete ';'
: >"$projects/a"
expect "find -exec mv outside is refused" 2 "$projects/a" 1 -- "$shadow" find "$projects" -maxdepth 0 -exec /usr/bin/mv "$projects/a" "$outside/a" ';'
mkdir -p "$outside/real2" && : >"$outside/real2/d1" && ln -s "$outside/real2" "$projects/link2"
expect "find -L -delete is refused" 2 "$outside/real2/d1" 1 -- "$shadow" find -L "$projects" -name 'd*' -delete
expect "find -L . -delete is refused" 2 "$outside/real2/d1" 1 -- "$projects" find -L . -delete
expect "find -H link -delete is refused" 2 "$outside/real2/d1" 1 -- "$projects" find -H link2 -mindepth 1 -delete
expect "mv into a linked directory is refused" 2 "$projects/a" 1 -- "$projects" mv a link2
expect "mv -t a linked directory is refused" 2 "$projects/a" 1 -- "$projects" mv -t link2 a
/bin/rm -f "$projects/a" "$projects/link2"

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

# COI-5648: a role grant in fs-guard.txt reaches one file outside the shadow.
mkdir -p "$work/home/.config/agentic-os" && : >"$outside/app.cfg" && : >"$outside/app.cfg.tmp" && : >"$projects/new"
printf 'write ops 2099-12-31T23:59Z %s\ndelete ops 2099-12-31T23:59Z %s\n' "$outside/app.cfg" "$outside/app.cfg.tmp" >"$work/home/.config/agentic-os/fs-guard.txt"
grant_env="HOME=$work/home AGENT_GIT_ATTRIBUTION_ROLE=ops"
expect "mv onto a write-granted file outside runs" 0 "$projects/new" 0 -- "$shadow" mv "$projects/new" "$outside/app.cfg"
expect "rm of a delete-granted file outside runs" 0 "$outside/app.cfg.tmp" 0 -- "$shadow" rm -f "$outside/app.cfg.tmp"
: >"$outside/app.cfg.tmp" && : >"$projects/new"
expect "rm of a file granted only for write is refused" 2 "$outside/app.cfg" 1 -- "$shadow" rm "$outside/app.cfg"
expect "rm -rf of a granted file is refused" 2 "$outside/app.cfg.tmp" 1 -- "$shadow" rm -rf "$outside/app.cfg.tmp"
expect "mv --backup onto a granted file is refused" 2 "$projects/new" 1 -- "$shadow" mv --backup "$projects/new" "$outside/app.cfg"
expect "mv onto an ungranted file outside is refused" 2 "$projects/new" 1 -- "$shadow" mv "$projects/new" "$outside/keep"
grant_env="HOME=$work/home AGENT_GIT_ATTRIBUTION_ROLE=other"
expect "another role's grant admits nothing" 2 "$outside/app.cfg.tmp" 1 -- "$shadow" rm "$outside/app.cfg.tmp"
grant_env="HOME=$work/home"
expect "no role admits nothing" 2 "$outside/app.cfg.tmp" 1 -- "$shadow" rm "$outside/app.cfg.tmp"
grant_env=

# COI-5434: a hook or CI job runs the guards under env -i, with no HOME.
mkdir -p "$work/nohome" && : >"$work/nohome/a" && : >"$work/nohome/b"
nohome() {
  label=$1 dir=$2
  shift 2
  err=$(cd "$work/nohome" && env -i PATH="$dir:$work/fake:/usr/bin:/bin" "$@" 2>&1 >/dev/null)
  rc=$?
  if [ "$rc" -eq 0 ] && [ -z "$err" ]; then printf 'ok   %s\n' "$label"; else printf 'FAIL %s (rc=%s): %s\n' "$label" "$rc" "$err"; fails=$((fails + 1)); fi
}
nohome "rm runs with HOME unset" "$work/shims" rm -f "$work/nohome/none"
nohome "mv runs with HOME unset" "$work/shims" mv a c
nohome "find runs with HOME unset" "$work/shims" find . -maxdepth 0
nohome "chmod runs with HOME unset" "$work/shims" chmod +x b
nohome "aws runs with HOME unset" "$work/shims" aws s3 ls
# A caller such as trufflehog execs git with one variable, so no PATH at all.
nopath() {
  label=$1 bin=$2
  shift 2
  err=$(cd "$work/nohome" && env -i FOO=1 "$bin" "$@" 2>&1 >/dev/null)
  rc=$?
  if [ "$rc" -eq 0 ] && [ -z "$err" ]; then printf 'ok   %s\n' "$label"; else printf 'FAIL %s (rc=%s): %s\n' "$label" "$rc" "$err"; fails=$((fails + 1)); fi
}
nopath "rm runs with no PATH" "$work/shims/rm" -f "$work/nohome/none"
nopath "mv runs with no PATH" "$work/shims/mv" b d
nopath "find runs with no PATH" "$work/shims/find" . -maxdepth 0
nopath "chmod runs with no PATH" "$work/shims/chmod" +x d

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

# git has its own shim dir and PATH, so the fs cases above never meet it.
# Only the shim and the system git, so the binary under test is the one that runs.
export PATH="$work/gitshims:/usr/bin:/bin"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.test GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.test
tree="$work/gittree"
/usr/bin/git init -q "$tree" || exit 2
: >"$tree/f" && /usr/bin/git -C "$tree" add f

footer="is denied (umbra git guard, COI-2724)"

# refused <reason> <git args...>: rc 2 and the retired guard's exact stderr line.
# extra_env holds NAME=value words to set for the next call.
extra_env=
refused() {
  reason=$1
  shift
  # shellcheck disable=SC2086 # extra_env is a list of words by design
  err=$(cd "$tree" && env $extra_env git "$@" 2>&1 >/dev/null)
  rc=$?
  if [ "$rc" -eq 2 ] && [ "$err" = "git: $reason $footer" ]; then
    printf 'ok   refused: git %s\n' "$*"
  else
    printf 'FAIL git %s (rc=%s): %s\n' "$*" "$rc" "$err"
    fails=$((fails + 1))
  fi
}

refused '-n on `commit`' commit -n -m x
refused '-n on `commit`' commit -an -m x
refused '--no-verify on `commit`' commit --no-verify -m x
refused '--no-verify on `commit`' commit --no-v -m x
refused '--no-verify on `merge`' merge --no-verify x
refused '--force on `push`' push --force origin main
refused '-f on `push`' push -f origin main
refused '--forc on `push`' push --forc origin main
refused '--mirror on `push`' push --mirror origin
refused '--mirror on `push`' push --mir origin
refused 'the forcing refspec +main on `push`' push origin +main
refused '--no-verify on `commit`' -C "$tree" commit --no-verify -m x
refused 'a write to core.hooksPath' config core.hooksPath /x
refused 'a write to remote.o.mirror' config remote.o.mirror true
refused 'core.hooksPath on the command line' -c core.hooksPath=/x status
refused 'an alias defined on the command line' -c alias.x=commit status
refused 'a mirror remote set on the command line' --config-env remote.o.mirror=V status
extra_env="GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/x"
refused 'GIT_CONFIG_KEY_0 setting core.hooksPath' status
extra_env="GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=alias.ci GIT_CONFIG_VALUE_0=commit"
refused 'GIT_CONFIG_KEY_0 defining an alias' status
extra_env=

# An effective hooksPath written straight into .git/config, outside the tree.
printf '[core]\n\thooksPath = %s\n' "$work" >>"$tree/.git/config"
refused "an effective core.hooksPath of '$work', outside the work tree" commit -m x
refused "an effective core.hooksPath of '$work', outside the work tree" push origin main
/usr/bin/git -C "$tree" config --unset core.hooksPath

# A forcing refspec and an alias written straight into .git/config, past argv.
printf '[remote "origin"]\n\tpush = +main:main\n' >>"$tree/.git/config"
refused "an effective remote.origin.push of '+main:main' (the forcing refspec +main:main)" push
/usr/bin/git -C "$tree" config --unset remote.origin.push
printf '[alias]\n\tc = commit --no-verify\n\tsh = !git status\n' >>"$tree/.git/config"
refused 'the alias `c` (--no-verify on `commit`)' c -m x
refused 'the shell alias `sh`' sh
/usr/bin/git -C "$tree" config --unset alias.c
/usr/bin/git -C "$tree" config --unset alias.sh

# Passes: the attributed commit that made the Python guard necessary, and a pre-verb flag.
msg='Name <a@b.c> (d); $x'
(cd "$tree" && git commit -q -m "$msg") && got=$(/usr/bin/git -C "$tree" log -1 --format=%s)
if [ "${got:-}" = "$msg" ]; then echo "ok   attributed commit with <, (, ; and \$ passes"; else printf 'FAIL attributed commit: got %q\n' "${got:-}"; fails=$((fails + 1)); fi
if git -C "$tree" status >/dev/null 2>&1; then echo "ok   git -C <dir> status passes"; else echo "FAIL git -C <dir> status"; fails=$((fails + 1)); fi
nohome "git runs with HOME unset" "$work/gitshims" git -C "$tree" status
nopath "git runs with no PATH" "$work/gitshims/git" -C "$tree" log --oneline
# git's own status and silence: a miss is 1 and a fatal is 128, never umbra's 3.
err=$(cd "$tree" && git config --get core.hooksPath 2>&1); rc=$?
if [ "$rc" -eq 1 ] && [ -z "$err" ]; then echo "ok   a config miss exits 1 and prints nothing"; else printf 'FAIL config miss (rc=%s): %s\n' "$rc" "$err"; fails=$((fails + 1)); fi
err=$(cd "$work" && git status 2>&1 >/dev/null); rc=$?
if [ "$rc" -eq 128 ] && [ "$err" = "fatal: not a git repository (or any of the parent directories): .git" ]; then echo "ok   a fatal exits 128 with git's own line"; else printf 'FAIL fatal (rc=%s): %s\n' "$rc" "$err"; fails=$((fails + 1)); fi
(cd "$tree" && git diff --quiet --cached); rc=$?
if [ "$rc" -eq 0 ]; then echo "ok   a clean index exits 0"; else echo "FAIL diff --quiet (rc=$rc)"; fails=$((fails + 1)); fi
: >"$tree/g" && /usr/bin/git -C "$tree" add g
(cd "$tree" && git diff --quiet --cached); rc=$?
if [ "$rc" -eq 1 ]; then echo "ok   git diff --quiet exits 1 on a difference"; else echo "FAIL diff --quiet (rc=$rc)"; fails=$((fails + 1)); fi

printf '\n%s case(s) failed\n' "$fails"
[ "$fails" -eq 0 ]
