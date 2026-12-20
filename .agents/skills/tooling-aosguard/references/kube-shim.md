# The guarded `kubectl` and `helm`

`kubectl` and `helm` on an agent session's PATH are stubs that run [`scripts/fs-shims/kube_guard.py`](../../../../scripts/fs-shims/kube_guard.py) before the real tool, placed the same way as the [fs guard](fs-shims.md). A seat that may not change running systems launches with a read-only `KUBECONFIG`. This guard refuses the ordinary ways of naming an admin one instead (COI-4923).

## Two builds

The same guard is also a Go program, [`aosguard-release/seatguard/`](../../../../aosguard-release/seatguard/main.go), which replaces the Python one on a seat host (COI-5451). It reads the same config, gives the same refusals and sends the same span, and one set of tests runs both. It serves the five names `kubectl`, `helm`, `ssh`, `scp` and `sftp`, and dispatches on the name it was called by.

* **Shipped** - in `seat-guards-<os>-<arch>.tar.gz` on each aos release, five hard links to one binary.
* **Installed** - run `install.sh` with `AOS_SHIM_SKIP="kubectl helm ssh scp sftp"`, then copy those names from the tarball into the shim dir. The program finds the real tool from the dir it sits in, so copy it there and do not link it from elsewhere.
* **One difference** - a `host` pattern with a reversed range such as `[b-a]` matches nothing in Python. Go treats the config as unreadable and refuses.

It **narrows** that gap and does not close it. Seats run as the operator's user, so the admin file stays readable.

## Config

`~/.config/agentic-os/kube-guard.txt`, one directive per line. Any other line is ignored.

* `role <slug>` - a seat role that may use admin credentials. Repeatable.
* `path <file>` - an admin kubeconfig. A leading `~/` matches under the seat's home and the operator's. Repeatable.
* `context <name>` - an admin context name. Repeatable.
* `user <name>` - an admin kubeconfig user name. Repeatable.
* `message <text>` - what a refusal tells the seat to do instead. Optional.

With no file, nothing is refused. A file that is there and cannot be read refuses every `kubectl` and `helm` call.

## What it refuses

From a seat whose `AGENT_GIT_ATTRIBUTION_ROLE` is not a listed role (an unset role is not listed):

* **A named admin file** - `--kubeconfig` or a `KUBECONFIG` entry that resolves to a `path`, through any symlink. With neither, the default `~/.kube/config` is held to the same list.
* **A named admin context or user** - `--context`, `--kube-context`, `HELM_KUBECONTEXT` or `--user`.
* **An admin user** - whichever file is named, the guard asks `kubectl config view --minify` which user the call would authenticate as. This reads files and contacts no cluster, and it catches a copied or renamed admin file.

Everything else passes, so a read-only file and a local kind or k3d cluster work as before. Flags after `--` belong to the command run inside a pod and are not read.

## Choosing names

A context name is a poor key. A read file and an admin file often call the same cluster the same thing, and listing that name refuses the read too. The user name separates them, so give read users a name of their own and list the admin users.

## What it does not stop

It reads argv, the environment and the kubeconfig, so it catches a seat using the ordinary tools and not one that sets out to get past it:

* an absolute path to the real binary, or another binary that embeds it, such as `k3s kubectl`
* a changed role variable
* a client library, or any program that reads the file itself
* an admin file rewritten to use a user name that is not listed

These are the same accepted risks as the fs guard (COI-2730).
