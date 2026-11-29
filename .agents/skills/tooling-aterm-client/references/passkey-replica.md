# One enrollment for every daemon of Kai's (COI-3542)

A passkey or device key enrolled on one daemon unlocks every daemon of hers, and adding a host asks her to enroll nothing. Jev picked this shape over Treehouse accounts and a peer pull on 2026-11-11, 0.98 (the record has the evidence). Since COI-3949 the primary is kai-server's pod, the durable host, and the Mac follows it.

**The primary** is the daemon she enrolls on from a terminal of her own, never from inside a session. `treehouse passkey enroll` prints the code as before, then waits for the enrollment and publishes the store to the SSM SecureString `/coilysiren/aterm/passkeys` from that terminal, which holds her AWS session. `--no-publish` returns at once, `treehouse passkey publish` publishes by hand, and `ATERM_PASSKEYS_SSM=off` publishes nowhere. `treehouse passkey revoke` revokes here and publishes an empty store.

**A replica** starts with `--passkeys-from <file>` (`ATERM_PASSKEYS_FROM`), the file an ExternalSecret mounts from that parameter. A host with no secret mount gives `ssm:<parameter>` instead. The daemon then copies it to `passkeys-followed.json` once a minute with the `aws` on its PATH, keeps the copy when a read fails, and drops it once the parameter is gone. On a Mac those reads ride Kai's SSO session, so once it expires a revoke stops arriving. The daemon logs a `WARNING` after 15 minutes of failed reads. It re-reads the file when it changes, writes nothing, and answers mint, revoke, enroll and a device key add with `errFollowing`. A file that is gone publishes nothing, so no passkey is honored, and one that will not parse keeps what is held. A passkey's counter advances in memory only. A device key has no counter.

**What is published** is the store without attestation, which a login never reads, so a few devices fit a parameter. It holds public keys and the user handle, never a secret.

**Revocation** reaches a replica after the ExternalSecret refresh interval plus a reload, which is the lag to size for.

**The rule that a seat cannot add a device** (COI-3538) holds in the daemon, which refuses mint inside a session. A seat with `aosguard ops aws ssm put-parameter` could still write the parameter, so that path needs a deny for seats.

**A daemon in a container** is reached from its host by `ATERM_DAEMON_EXEC`, a command prefix that every verb dialing the daemon re-runs through. So `treehouse passkey enroll` on the host runs inside the container, where the code is minted outside every session. A `{tty}` field in the prefix becomes `-t` when stdin is a terminal and is dropped otherwise, so give `kubectl exec -i {tty}` and never a fixed `-it`. An explicit `ATERM_DAEMON_SOCKET` wins, which keeps a prefix that sets one from looping, and a host with neither gets a dial error that names both. kai-server's value and the phone path live in the deploy repo's `deploy-aterm` skill.

The test of the whole path is `TestAPasskeyEnrolledOnOneDaemonUnlocksAReplicaOverTheProtocol`.
