# The guarded `aws`

`aws` on a session's PATH is a stub that runs [`scripts/fs-shims/aws_guard.py`](../../../../scripts/fs-shims/aws_guard.py) before the real tool, placed the same way as the [fs guard](fs-shims.md). From a seat it refuses `ssm delete-parameter` and `ssm delete-parameters`, because a deleted parameter cannot be brought back (COI-5072). Every other call passes.

It is a guard and not an IAM deny because a seat may run under the operator's own AWS session, which IAM cannot tell apart from the operator.

## What it checks

* **A seat** is a call with `AGENT_GIT_ATTRIBUTION_ROLE`, `AOS_NATIVE_SESSION` or `AOS_FS_GUARD_ROOTS` set. With none of them, as for a person or a plain CI job, the delete passes.
* **A delete** is the token `ssm` with `delete-parameter` or `delete-parameters` anywhere after it. Positions are not read, because `aws` takes global options, abbreviated ones such as `--reg` too, before and after `ssm`. It does not accept an abbreviated operation name.
* **No config and no override.** `aosguard ops aws` withholds both verbs for any caller.

A refusal is exit 2 and names the operation. It reaches no binary.

## Why it is a script and not an umbra replacement

An umbra `replace` wrap with `default-allow` states this as `never run`, and a global flag missing from umbra's value-flag table, such as `--cli-binary-format raw`, shifts the positionals so the rule misses. A replacement also needs a Go build on every host.

## What it does not stop

* an absolute path to the real `aws`, or a `PATH` that drops the shim directory
* an SDK call such as boto3, Terraform, or another tool that deletes without running `aws`
* a remote shell reached over `ssh` or `kubectl exec`, unless it has the guard too
* an `aws` CLI alias defined in `~/.aws/cli/alias`, or cleared seat variables
* a native Windows seat, where the stubs are not installed

These are the same accepted risks as the fs guard (COI-2730).

## Tests

`tests/test_aws_shim.py` runs the installed stub in front of a fake `aws`.
