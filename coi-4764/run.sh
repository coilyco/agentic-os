#!/bin/bash
# COI-4764 runner: 5h of watch.py, pushed hourly so a relaunch loses nothing.
set -u
R=/home/coilysiren/coi4764-run/agentic-os; D=$R/coi-4764; cd $R
commit() { git add coi-4764 && git commit -q --no-gpg-sign -m "data(coi-4764): $1" && git push -q origin coi-4764-prompt-count; } >>$D/push.log 2>&1
START=$(date +%s); END=$((START + 5*3600))
echo "{\"t\": \"$(date -u +%FT%TZ)\", \"ev\": \"run_start\", \"end\": \"$(date -u -d @$END +%FT%TZ)\"}" >> $D/events.jsonl
python3 -I $D/watch.py $END 30 $D/events.jsonl 2>>$D/watch.err &
P=$!; NEXT=$((START + 3600)); H=1
while kill -0 $P 2>/dev/null; do
  sleep 60
  if [ "$(date +%s)" -ge "$NEXT" ]; then commit "hour $H checkpoint"; H=$((H+1)); NEXT=$((NEXT + 3600)); fi
done
echo "{\"t\": \"$(date -u +%FT%TZ)\", \"ev\": \"run_stop\"}" >> $D/events.jsonl
commit "final, run stopped"
