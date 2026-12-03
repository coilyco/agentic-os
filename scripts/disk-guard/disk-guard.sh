#!/bin/sh
# Free space on the data volume when it drops below a floor, and say so through Sentry.
# Owner verbs first, never images, volumes or a person's files. COI-2766, COI-3921.
# usage: disk-guard.sh. Tunables are env vars, see docs/install.md#disk-pressure-guard.
set -eu

min_kib=${DISK_GUARD_MIN_KIB:-15728640}
# Pruning starts at min_kib, quietly. A page waits for space a prune could not win back.
alert_kib=${DISK_GUARD_ALERT_KIB:-8388608}
docker=${DISK_GUARD_DOCKER:-docker}
go=${DISK_GUARD_GO:-go}
uv=${DISK_GUARD_UV:-uv}
pip=${DISK_GUARD_PIP:-pip3}
pre_commit=${DISK_GUARD_PRE_COMMIT:-pre-commit}
aos=${DISK_GUARD_AOS:-aos}
# A killed Chrome leaves an app clone here (COI-3498). It is an APFS clonefile, so du
# overstates it and reaping bounds the count more than it frees space (COI-3936).
clone_dir=${DISK_GUARD_CHROME_CLONE_DIR:-$(dirname "$(getconf DARWIN_USER_TEMP_DIR 2>/dev/null || echo /nonexistent/T)")/X/com.google.Chrome.code_sign_clone}
clone_min_age=${DISK_GUARD_CHROME_CLONE_MIN_AGE:-60}
chrome_process=${DISK_GUARD_CHROME_PROCESS:-Google Chrome}
# Caches no tool clears. Set to "" to keep them all.
caches=${DISK_GUARD_CACHE_DIRS-"$HOME/Library/Caches/node-gyp $HOME/Library/Caches/pypoetry/artifacts $HOME/Library/Caches/grype/db/5"}
# uv waits up to 300s for its cache lock, which a long-lived uvx holds, stalling the run.
UV_LOCK_TIMEOUT=${DISK_GUARD_UV_LOCK_TIMEOUT:-30}
export UV_LOCK_TIMEOUT
dsn_file=${DISK_GUARD_SENTRY_DSN_FILE:-}
reporter=${DISK_GUARD_ALERT_SENTRY_BIN:-}
label=${DISK_GUARD_HOST:-$(hostname -s 2>/dev/null || echo host)}
volume=${DISK_GUARD_VOLUME:-}
if [ -z "$volume" ]; then
    # The data volume holds the user's files and Docker's disk on macOS.
    if [ -d /System/Volumes/Data ]; then volume=/System/Volumes/Data; else volume=/; fi
fi

free_kib() {
    df -Pk "$volume" | awk 'NR == 2 { print $4 }'
}

before=$(free_kib)
if [ "$before" -ge "$min_kib" ]; then
    exit 0
fi

stamp() { date -u +%Y-%m-%dT%H:%M:%SZ; }
echo "$(stamp) free ${before} KiB on $volume is below ${min_kib} KiB, freeing space"
failed=""
steps=""

# step NAME COMMAND...: one owner verb, skipped when its tool is absent, logged with what
# it reclaimed. Other writers share the volume, so a step can read below zero.
step() {
    name=$1
    shift
    if ! command -v "$1" >/dev/null 2>&1; then
        echo "$(stamp) step=$name skipped, no $1"
        return 0
    fi
    start=$(free_kib)
    if out=$("$@" 2>&1); then
        status=ok
    elif printf '%s' "$out" | grep -q 'when waiting for lock'; then
        # A tool busy beside running seats is not a fault, and reclaimed nothing.
        echo "$(stamp) step=$name lock-held, another process holds the cache"
        return 0
    else
        status=failed
        failed="$failed $name"
    fi
    reclaimed=$(($(free_kib) - start))
    steps="$steps $name=$reclaimed"
    echo "$(stamp) step=$name $status reclaimed=${reclaimed} KiB"
}

# Never `go clean -cache`, which empties the cache under a running build. Go bumps an
# entry's mtime when a build uses it, once it is an hour old, so two idle hours is unused.
trim_go_cache() {
    cache=$("$go" env GOCACHE) || return 1
    case $cache in /*) [ -d "$cache" ] || return 0 ;; *) return 0 ;; esac
    find "$cache" -mindepth 2 -maxdepth 2 -path "$cache/[0-9a-f][0-9a-f]/*" \
        \( -name '*-a' -o -name '*-d' \) -mmin +120 -exec rm -rf {} +
}

step docker-build-cache "$docker" builder prune -f
if command -v "$go" >/dev/null 2>&1; then
    step go-build-cache trim_go_cache
else
    echo "$(stamp) step=go-build-cache skipped, no $go"
fi
# Never --force, which prunes beside seats reading the cache.
step uv-cache "$uv" cache prune
step pip-cache "$pip" cache purge
step pre-commit "$pre_commit" gc
# aos keeps a live, recent or unpushed shadow (docs/native-shadow.md).
step dead-shadows "$aos" _native-shadow --reap
# chrome_starts prints each running browser's start, epoch seconds, one per line. -x keeps
# out its helpers. A test sets DISK_GUARD_CHROME_STARTS_CMD instead.
chrome_starts() {
    for pid in $(pgrep -x "$chrome_process" 2>/dev/null); do
        lstart=$(ps -o lstart= -p "$pid" 2>/dev/null | xargs)
        [ -n "$lstart" ] && date -j -f '%a %b %d %T %Y' "$lstart" +%s 2>/dev/null
    done
    return 0
}
starts_cmd=${DISK_GUARD_CHROME_STARTS_CMD:-chrome_starts}

# Keep a clone under clone_min_age minutes old, or one a browser started 20 minutes before
# to 1 minute after. lsof cannot tell, since every clone hardlinks one binary (COI-3921).
if [ -d "$clone_dir" ]; then
    start=$(free_kib)
    reaped=0
    starts=$($starts_cmd)
    now=$(date +%s)
    for clone in $(find "$clone_dir" -mindepth 1 -maxdepth 1 -type d -name 'code_sign_clone.*' 2>/dev/null); do
        mtime=$(stat -c %Y "$clone" 2>/dev/null || stat -f %m "$clone" 2>/dev/null) || continue
        [ $((now - mtime)) -ge $((clone_min_age * 60)) ] || continue
        backed=no
        for started in $starts; do
            if [ "$started" -ge $((mtime - 1200)) ] && [ "$started" -le $((mtime + 60)) ]; then
                backed=yes
                break
            fi
        done
        [ "$backed" = no ] || continue
        rm -rf "$clone" && reaped=$((reaped + 1))
    done
    reclaimed=$(($(free_kib) - start))
    steps="$steps chrome-clones=$reclaimed"
    echo "$(stamp) step=chrome-clones ok removed=${reaped} reclaimed=${reclaimed} KiB"
fi
for dir in $caches; do
    [ -d "$dir" ] || continue
    start=$(free_kib)
    if rm -rf "$dir"; then status=ok; else status=failed; failed="$failed cache:$dir"; fi
    reclaimed=$(($(free_kib) - start))
    steps="$steps $(basename "$dir")=$reclaimed"
    echo "$(stamp) step=cache-dir $dir $status reclaimed=${reclaimed} KiB"
done

after=$(free_kib)
echo "$(stamp) free before=${before} KiB after=${after} KiB"

# One error event per run that ends below the page floor. The DSN rides the environment,
# never argv, as the fleet reporter takes it.
dsn=$(tr -d '[:space:]' 2>/dev/null <"$dsn_file" || true)
if [ "$after" -ge "$alert_kib" ]; then
    echo "$(stamp) free ${after} KiB is above the ${alert_kib} KiB page floor, no page"
elif [ -n "$dsn" ] && [ -x "$reporter" ]; then
    if SENTRY_DSN="$dsn" ALERT_SOURCE=disk-guard ALERT_LEVEL=error \
        ALERT_MESSAGE="${label} data volume below its free-space floor
free before=${before} KiB after=${after} KiB, prune floor=${min_kib} KiB, page floor=${alert_kib} KiB, reclaimed per step:${steps}" \
        ALERT_FINGERPRINT="disk-guard,${label}" ALERT_TAGS="host=${label}" "$reporter" >/dev/null 2>&1; then
        echo "$(stamp) sent an error event to Sentry"
    else
        echo "$(stamp) the Sentry report failed" >&2
    fi
else
    echo "$(stamp) cannot report to Sentry, no DSN at '${dsn_file}' or no reporter '${reporter}'" >&2
fi

if [ -n "$failed" ]; then
    echo "$(stamp) these steps failed:${failed}" >&2
    exit 1
fi
