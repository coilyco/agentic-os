# Batch job rules

## No parallelism for rate-limited batch jobs

When a batch job's primary failure mode is upstream rate limiting (`gh` secondary limits, mod.io, ElevenLabs, Bluesky, Reddit, GitHub Search), serial execution is the correct default. Don't reach for `xargs -P`, GNU parallel, or goroutines as a "go faster" lever. A parallel run that trips the rate limit midway is strictly worse than a slow run that finishes cleanly - it leaves partial state across both sides and is harder to resume. If real throughput pressure exists, fix it with batched/bulk endpoints (GraphQL multi-query, batch APIs) before reaching for concurrency.

## Operator verb rules

Before a privileged op against AWS or k8s, use `aosguard ops <area> ...`. Enumerate the area with `aosguard ops <area> describe` rather than guessing a verb.
