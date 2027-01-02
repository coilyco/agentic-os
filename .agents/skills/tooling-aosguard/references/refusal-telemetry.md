# Refusal telemetry

Every guard layer sends one span per refusal to Honeycomb, so a refusal is a
population an operator reads and no longer a line in one host's audit log
(COI-5420). Allowed calls are sampled for a denominator, and refusals never are.

## Layers

* **aosguard and umbra binaries** - `otelsink.FromEnv`, wired into every binary umbra generates. [Audit spans](https://github.com/coilyco/umbra/blob/main/docs/audit-spans.md).
* **mcp-beaver** - an `mcp refused` child span at each policy refusal, beside its existing request spans. [Telemetry](https://github.com/coilyco/mcp-beaver/blob/main/docs/telemetry.md). The caller's seat is not known server side, so these spans carry the tool and the server's `service.name` only.
* **PATH shims** (`rm`, `find`, `mv`, `git`, `aws`, `kubectl`, `helm`, `ssh`, `scp`, `sftp`) - the umbra guards send it through `otelsink`, and the Go kube and ssh guard sends the same span from [`seatguard/span.go`](../../../../aosguard-release/seatguard/span.go), mirroring [`scripts/fs-shims/refusal_span.py`](../../../../scripts/fs-shims/refusal_span.py).
* **Claude hooks** (`seat_login_guard.py`, `seat_secret_guard.py`, and `seat_rule_claim_guard.py` for its stop block) - the Python module `scripts/fs-shims/refusal_span.py`, imported from `fs-shims/`.

## Config

One set of variables serves every layer, and none is a literal in code.

* `OTEL_EXPORTER_OTLP_ENDPOINT` - the collector. Unset means no export and no child process. `OTEL_SDK_DISABLED=true` or `OTEL_TRACES_EXPORTER=none` also turns it off.
* `UMBRA_OTEL_ENDPOINT` - the same collector for a claude seat, whose launcher clears the `OTEL_EXPORTER_*` names. The standard variables win when set, and `OTEL_TRACES_EXPORTER=none` does not block it.
* `OTEL_EXPORTER_OTLP_HEADERS` - an ingest key header when a collector wants one. The estate's `otel-gateway` holds the key itself, so a seat that sends to it carries none.
* `UMBRA_OTEL_ATTR_ENV` - `seat.name=<VAR>,seat.role=<VAR>`, naming the variables that hold each value. Values resolve per call, and an unset variable adds nothing. Seats use `seat.name=ATERM_SESSION,seat.role=AGENT_GIT_ATTRIBUTION_ROLE,host.name=ATERM_NODE`.
* `UMBRA_OTEL_OK_SAMPLE` - the share of allowed calls the Go binaries export, default 0.1.

## Rollout

A seat host sets `treehouse_linux_otlp_endpoint` in the infrastructure inventory. The daemon unit then holds both variables and names them in `ATERM_SEAT_ENV`, so seats inherit them. Converge is hand-run (`just ansible-sync`), and the guards need the shims reinstalled by the same run.

## Contract

* **Never blocks.** The Go binaries export in a batch and drain at exit for at most 750ms. The Python layers start a detached child and return, so a dead collector costs one process start.
* **Never fails a call.** An unreachable collector, a bad config and a missing module all fall through to the refusal the guard already gave. Export errors are not printed.
* **A refusal is not an error.** Status is OK, `umbra.refused` is true and `umbra.outcome` is `refused`. A board that filters on error status shows zero refusals.
* **Same keys everywhere.** `umbra.verb`, `umbra.outcome`, `umbra.refused`, `umbra.exit_code`. The Python layers add `guard.layer` and `guard.rule`, and `service.name` names the layer. `host.name` is lowercase from every layer, so one host is one row (COI-5471).

## Not covered

An umbra replacement binary exits inside the library without a flush. The redaction hooks emit nothing.
