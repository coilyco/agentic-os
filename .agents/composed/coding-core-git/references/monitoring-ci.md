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

## Wait until complete

Every seat spends one shared API quota, so polling your own way can fail everyone
with a 403. Run one waiter for all the commits you are waiting on, from this
skill's directory:

```bash
python3 scripts/wait-ci.py $OWNER/$REPO@$SHA [$OWNER/$OTHER@$SHA2 ...]
```

It exits 0 green, 1 red, 2 still pending, 3 unreadable. If you write a loop
anyway: 60 seconds or slower, one call per unfinished commit, and on a 403 or 429
that names a rate limit, stop until `gh api rate_limit` shows it reset.

Read a red run with `gh run view <run-id> --repo $OWNER/$REPO --log-failed`. Its
annotations 403 is the token limit rather than a failure. `gh run watch` refreshes
every 3 seconds unless you pass `--interval 60`.
