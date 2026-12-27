# Warm Rust compile cache

## What is baked

The Rust payload of [the dev-base image](dev-base-image.md) carries `sccache`
and a precompiled copy of a Bevy wasm client's dependency set. cargo calls
`sccache` as its rustc wrapper (`RUSTC_WRAPPER`), and the cache directory
`/opt/sccache` already holds every registry crate that set needs. A consumer
building the same crates at the same versions links them from the cache.

Cold, a Bevy 0.19 wasm client compiles roughly 250 crates. Warm, only the
consumer's own crates compile, **provided the build sets
`CARGO_TARGET_DIR=/tmp/rust-warm-target`**, the directory the cache was built in.

## Measured

COI-1747 acceptance: the cold build of one consumer's wasm client, before and
after the cache. The consumer was `just client-build` in tally, which runs
`cargo build --profile wasm-dev --target wasm32-unknown-unknown -p tally_client`,
inside the Rust payload on a 16-core host (tally `5d5efa9`, 2026-12-27, a busy host).

* Before - 365s (6m05s), no cache.
* After, same target directory - 41s, 244 of 244 requests hit.
* After, any other target directory - 346s, 179 of 244 hit. The 65 misses are
  the whole bevy and wgpu stack, so almost nothing is saved.

## What decides a hit

sccache keys a compile on the rustc version, the flags, and the crate source,
including the path it compiles from. A miss is a normal compile, never a
failure, so every mismatch below costs time and nothing else.

* **Target directory** - crates with a build script read `OUT_DIR`, which sits
  under `CARGO_TARGET_DIR`, so a different directory misses them and everything
  built on them. `SCCACHE_BASEDIRS=/tmp` did not help, measured. Set
  `CARGO_TARGET_DIR=/tmp/rust-warm-target` and keep the build's output there.
* **Toolchain** - each version in `RUST_PINNED_VERSIONS` is warmed. A consumer on
  another version misses everywhere.
* **Profile** - `release` and `wasm-dev` are warmed, with the settings in
  [`rust-warm/Cargo.toml`](../docker/dev-base/rust-warm/Cargo.toml). A consumer
  that changes `opt-level`, `lto`, `strip`, or `debug` for those profiles misses.
* **Versions and features** - a crate misses when the consumer's `Cargo.lock`
  pins another version, or when feature unification turns on a feature the warm
  set lacks. Both are caught by the stats below, not by a failure.
* **Path** - `CARGO_HOME` is `/usr/local/cargo` in the image. A consumer that
  moves it, for example through an actions cache, misses everywhere.
* **Architecture** - only `linux/amd64` is warmed. The `linux/arm64` leg builds
  under qemu, where a Bevy compile would outrun the job, so arm64 gets an empty
  cache that still collects entries for the life of one container.
* **Workspace crates** - path dependencies and incremental builds never cache.

## Check a consumer

Run the build, then read the counters:

```
sccache --zero-stats
export CARGO_TARGET_DIR=/tmp/rust-warm-target
cargo build --profile wasm-dev --target wasm32-unknown-unknown -p <client>
sccache --show-stats
```

Hits equal to requests executed mean the warm set matched. A consumer that
wants no cache sets `RUSTC_WRAPPER=` empty, which cargo treats as unset.

## Keeping it aligned

The warm set tracks consumers, like the
[wasm-bindgen pin](pinned-wasm-toolchain.md#the-version-pin-that-is-not-free-to-float).
When the aligned Bevy version moves, edit the version in
`rust-warm/Cargo.toml` and refresh `rust-warm/Cargo.lock` from the consumer's
lock: copy the consumer's `Cargo.lock` over it, run `cargo metadata` once in
that directory so cargo prunes the entries the warm set does not use, and commit
the result. The image build reads the lock with `--locked`, so a stale lock
fails the build rather than warming the wrong versions.

## Cost

The Rust payload layer grows by 1.09GB: `/opt/sccache` is 567MB and the
registry sources it compiles from are 384MB, which a consumer would download anyway. The Rust payload
build grows by one dependency compile per pinned toolchain and profile.
