#!/bin/sh
# Install the script guards and their git, rm, find, mv, ssh, scp, sftp, kubectl, helm
# and aws stubs into a shim directory, plus mktemp on macOS. usage: install.sh <shim-dir>.
# Copies rather than links: the stubs find the guard beside themselves, and a link
# would resolve to the checkout. AOS_SHIM_SKIP names tools whose stub is left alone,
# for a host that put a built guard binary there.
set -eu

here=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
dest=${1:?usage: install.sh <shim-dir>}

mkdir -p "$dest"
dest=$(CDPATH= cd -- "$dest" && pwd)
cp "$here/fs_guard.py" "$here/git_guard.py" "$here/ssh_guard.py" "$here/kube_guard.py" \
    "$here/aws_guard.py" "$here/refusal_span.py" "$dest/"
stub() {
    case " ${AOS_SHIM_SKIP:-} " in *" $1 "*) return 0 ;; esac
    printf '#!/bin/sh\nexec python3 -I "$(dirname "$0")/%s" %s "$@"\n' "$2" "$1" > "$dest/$1"
    chmod 0755 "$dest/$1"
}
stub git git_guard.py
for tool in rm find mv; do stub "$tool" fs_guard.py; done
for tool in ssh scp sftp; do stub "$tool" ssh_guard.py; done
for tool in kubectl helm; do stub "$tool" kube_guard.py; done
stub aws aws_guard.py
names="git rm find mv ssh scp sftp kubectl helm aws"
# GNU mktemp already honours TMPDIR, so only macOS needs the stub.
if [ "$(uname -s)" = Darwin ]; then
    stub mktemp fs_guard.py
    names="$names mktemp"
fi
# Claude Code sources CLAUDE_ENV_FILE before each Bash command. Its shell snapshot
# defines `find` as a function and may reorder PATH, and either one skips a stub.
printf 'unset -f find 2>/dev/null || :\nPATH="%s:$PATH"\n' "$dest" > "$dest/claude-env.sh"
echo "installed guard stubs ($names) into $dest"
