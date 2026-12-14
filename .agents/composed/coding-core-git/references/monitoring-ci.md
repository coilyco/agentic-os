# Monitoring CI Status

Judge CI from GitHub Actions runs, never from checks. A seat's fine-grained PAT
cannot be granted Checks access, so on a private repo `gh pr checks`,
`statusCheckRollup`, and `commits/<sha>/check-runs` answer
`403 Resource not accessible by personal access token`.

## Check CI status

```bash
# Full 40-character head SHA. A short one matches no run and returns [].
SHA=$(gh api repos/$OWNER/$REPO/pulls/$PR --jq .head.sha)

gh run list --repo $OWNER/$REPO --commit $SHA --limit 100 \
  --json databaseId,workflowName,status,conclusion
```

Without `gh`, read `workflow_runs` from
`GET /repos/$OWNER/$REPO/actions/runs?head_sha=$SHA&per_page=100`.

Green is at least one run, every run `completed`, and every conclusion
`success`, `skipped`, or `neutral`. An empty list is not green. A check that
something other than Actions posts does not appear here, and branch protection
still enforces the required ones at merge time.

## Poll until complete

```bash
for i in $(seq 1 40); do
  VERDICT=$(gh run list --repo $OWNER/$REPO --commit $SHA --limit 100 \
    --json status,conclusion --jq '
      if length == 0 or any(.[]; .status != "completed") then "pending"
      elif all(.[]; .conclusion == "success" or .conclusion == "skipped"
                    or .conclusion == "neutral") then "green"
      else "red" end')
  echo "Check $i: $VERDICT"
  case "$VERDICT" in green | red) break ;; esac
  sleep 60
done
```

Read a red run with `gh run view <run-id> --repo $OWNER/$REPO --log-failed`.
`gh run view` and `gh run watch` also work, and their annotations 403 is the
same token limit rather than a failure.
