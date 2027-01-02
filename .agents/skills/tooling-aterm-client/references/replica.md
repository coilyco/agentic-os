# Replica sets: daemon state a peer keeps a copy of

Notes, and next widgets and feedback reports, lived in one daemon's state directory, so a client attached to another host could not read them while their host was down (COI-5810, under COI-5802). A replica set is keyed state that every linked daemon holds a copy of. A client attached to any one of them reads and writes it, and the copies converge with no coordinator and no hand step.

## The rule

Every entry is `{key, at, deleted?, value}`. **The larger `at` wins a key, on every replica.** A removal is an entry too, a tombstone, since a peer still holding the key would otherwise bring it back.

* **`at` is a hybrid logical clock stamp**, `<unix ms, 13 digits>.<counter, 6 digits>.<replica>`, so the strings compare as the stamps do. A replica takes the clock past every stamp it has seen, so a write made after reading an entry always outranks it, whatever the two hosts' clocks say. A peer's stamp pulls the clock ahead by at most one hour, so a host set to next year cannot make every later write here lose.
* **The replica part** is the daemon's tailnet short name and breaks a tie the same way everywhere.
* **A value is JSON of at most 2 MiB** (`maxReplicaValue`), under the 4 MiB mesh frame. A key is a letter or digit then letters, digits and `_./:@-`, at most 160, with no `..` or `//`, since a key may become a path.
* **A set's `tombstones` is how many removals it keeps**, the oldest dropped first, and zero keeps them all, for a key that is never reused. A peer away longer than a capped set remembers can bring a removed key back. Notes keep 1024.

## Over the mesh

Two frames on the [mesh link](mesh.md), `treehouse.mesh.v1`, both answered `mesh_reply`:

* **`mesh_replica_sync {replica_set, replica_have: {key: at}}`** answers `{replica_entries, replica_want, replica_more}`: the entries the asker lacks or holds older, the keys the asker should send, and whether the batch was cut at 3 MiB. The asker merges, sends what was wanted with `mesh_replica_push`, and asks again while `replica_more` is set.
* **`mesh_replica_push {replica_set, replica_entries}`** merges entries and answers empty.

**When.** A change goes to every linked peer as it happens (`replicaPush`, best effort). Every set is reconciled with a peer when its link comes up and every five minutes after, so a push lost to a dropped link is repaired by the next reconcile. A set the peer does not hold answers empty, so a newer daemon is never an error to an older one.

**Trust.** The mesh admits a device, not a process on it ([the residual](mesh.md#what-the-listener-refuses)). A peer can write any key of a set, as it can already type a stamped message. A set never holds anything the mesh could not already move.

## On disk

`replica-<set>.json` beside the daemon's other state, `{format: "aterm.replica.v1", set, entries}`, 0600, temp file and rename. A file of another format is an error and the set starts empty.

## Adding a set

Build a `replicaSet` with a name and a tombstone cap, `registerReplica` it in `newDaemon`, and project it into the store's own view. A remote change reaches the store through the set's `remote` hook, a local one is pushed by default.

## Sets

* **notes** - key is the note id, value the note. See [notes.md](notes.md#one-set-per-daemon-and-its-peers).
* **widgets** - key is `<host>:<widget id>`, value the host's widget as its client sees it. Removals keep 256. See [widgets.md](widgets.md#peers-widgets).
* **feedback** - key is `report/<record>`, value the report and the host that took it. Removals never occur. See [feedback.md](feedback.md#when-the-host-is-down-coi-5810).
* **claude-usage** - key is `account/<digest>`, value the host that reads that account's plan usage and when. Removals keep 16. See [widgets.md](widgets.md#claude-plan-usage).
* **timers** and **timer-claims** - key is `<host>:<timer id>`, value the pending timer, or the claim a peer made on it. Removals keep 1024. See [seat-timers.md](seat-timers.md#when-the-host-is-gone).
