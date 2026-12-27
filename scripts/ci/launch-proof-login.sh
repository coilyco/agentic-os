#!/usr/bin/env bash
# Log in to ghcr with the job's own token, which reads the packages this repo's
# workflows published. TOKEN and ACTOR come from the step.

set -euo pipefail

printf '%s' "$TOKEN" | docker login ghcr.io -u "$ACTOR" --password-stdin
