#!/usr/bin/env bash
# Build the on-device describe spike APK (COI-4492) on a GitHub-hosted runner.
# See tooling-aterm-client references/android-describe-spike.md.
set -euo pipefail

GRADLE_VERSION=8.14.4
GRADLE_SHA256=f1771298a70f6db5a29daf62378c4e18a17fc33c9ba6b14362e0cdf40610380d

out=${1:?usage: aterm-android-describe-spike.sh OUT.apk}
root=$(cd "$(dirname "$0")/../.." && pwd)
project="$root/aterm-android-spike/describe"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

curl -fsSL -o "$work/gradle.zip" "https://services.gradle.org/distributions/gradle-${GRADLE_VERSION}-bin.zip"
echo "${GRADLE_SHA256}  $work/gradle.zip" | sha256sum -c -
unzip -q "$work/gradle.zip" -d "$work"

JAVA_HOME=${JAVA_HOME_17_X64:-${JAVA_HOME:?JDK 17 is needed}}
export JAVA_HOME
"$work/gradle-${GRADLE_VERSION}/bin/gradle" -p "$project" --no-daemon :app:assembleDebug
cp "$project/app/build/outputs/apk/debug/app-debug.apk" "$out"

# The libraries merge their own permissions in, so the log names what the APK asks for.
aapt2=$(find "${ANDROID_HOME:?}/build-tools" -name aapt2 | sort -V | tail -1)
"$aapt2" dump permissions "$out"
