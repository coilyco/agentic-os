# Pinned WASM toolchain

## What is baked

`wasm-pack`, `wasm-opt`, and the `wasm-bindgen` CLI are all baked into the Rust
payload of [the dev-base image](dev-base-image.md) for one reason: wasm-pack
downloads whichever of them PATH does not already supply, in the middle of a
build, from GitHub releases, with nothing bounding the fetch.

That makes it the same failure documented for pinned toolchains in
[dev-base-image.md](dev-base-image.md#pinned-rust-toolchains) - a repo going red
on runner egress rather than on its own code. galaxy-gen#89 is the wasm-bindgen
instance: six runs spent the runner's entire 30m budget on that one download,
each having compiled the crate itself in under seven seconds.

## The version pin that is not free to float

`WASM_BINDGEN_VERSION` differs from the other pins beside it. wasm-pack compares
the CLI it finds against the `wasm-bindgen` **crate** version a consumer locks,
and downloads the matching CLI when the two differ. A stale pin therefore does
not fail - it silently restores the stall this bake removes.

So this pin tracks consumers rather than leading them, and the fleet's Rust
repos align on one value rather than the image carrying one per repo: a repo
whose lock has drifted bumps to match the image, not the other way around.
Bump the pin when the aligned version moves. A caret dependency such as
`wasm-bindgen = "^0.2"` moves on any `cargo update` with no deliberate edit, so
a repo can drift off the aligned version without anyone choosing it, and that
drift is the thing to catch, not to accommodate.

A consumer that would rather have drift fail loudly than silently re-download
can build with `wasm-pack build --mode no-install`, which makes wasm-pack use
the PATH binaries and error on a mismatch instead of fetching.

## Arch coverage

`WASM_BINDGEN_ARCH` resolves in
[`prepare-build-stage.sh`](../docker/dev-base/prepare-build-stage.sh) beside
every other tool's arch var. Upstream ships `x86_64` and `aarch64`
`unknown-linux-musl` tarballs, so both build arches take the musl build and
neither depends on the host glibc.

Only the binaries wasm-pack invokes are kept: `wasm-bindgen` for build and
`wasm-bindgen-test-runner` for `wasm-pack test`. `wasm2es6js` ships in the same
tarball and wasm-pack never calls it.

## Warm Rust compile cache

The Rust payload carries `sccache` (`RUSTC_WRAPPER`, cache in `/opt/sccache`) and
a precompiled copy of a Bevy wasm client's dependency set, built from
[`rust-warm/Cargo.toml`](../docker/dev-base/rust-warm/Cargo.toml) for each pin
and for the `release` and `wasm-dev` profiles. A consumer building the same
crates at the same versions links them from the cache. Cold, that is about 250
crates.

### Measured

COI-1747: `cargo build --profile wasm-dev --target wasm32-unknown-unknown -p
tally_client` (tally `5d5efa9`, 2026-12-27, 16-core host under load), cold build
before and after.

* Before - 365s, no cache.
* After, `CARGO_TARGET_DIR=/tmp/rust-warm-target` - 41s, 244 of 244 hit.
* After, any other target directory - 346s, 179 of 244 hit. The 65 misses are
  the whole bevy and wgpu stack, so almost nothing is saved.

### What decides a hit

A miss is a normal compile, never a failure.

* **Target directory** - crates with a build script read `OUT_DIR`, under
  `CARGO_TARGET_DIR`, so another directory misses them and everything built on
  them. `SCCACHE_BASEDIRS=/tmp` did not help. Build with
  `CARGO_TARGET_DIR=/tmp/rust-warm-target`.
* **Toolchain and profile** - each `RUST_PINNED_VERSIONS` entry is warmed, with
  the profile settings in the warm `Cargo.toml`. Another version, or a changed
  `opt-level`, `lto`, `strip` or `debug`, misses.
* **Versions and features** - a different `Cargo.lock` pin, or a feature the warm
  set lacks, misses.
* **`CARGO_HOME`** - fixed at `/usr/local/cargo`. Moving it misses everywhere.
* **Architecture** - only `linux/amd64` is warmed, since a Bevy compile under
  qemu would outrun the arm64 job. arm64 starts empty.
* **Workspace crates** - path dependencies and incremental builds never cache.

To check a consumer, run `sccache --zero-stats`, the build with the target
directory above, then `sccache --show-stats`. Hits equal to requests executed
mean the set matched. `RUSTC_WRAPPER=` empty turns the cache off.

### Keeping it aligned

When the aligned Bevy version moves, edit the version in `rust-warm/Cargo.toml`,
copy the consumer's `Cargo.lock` over `rust-warm/Cargo.lock`, run `cargo
metadata` there once so cargo prunes unused entries, and commit. The image build
reads the lock with `--locked`, so a stale lock fails rather than warming the
wrong versions.

### Cost

The Rust payload layer grows by 1.09GB: `/opt/sccache` is 567MB and the registry
sources are 384MB. The build adds one dependency compile per pin and profile.
