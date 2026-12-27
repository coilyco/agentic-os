# A browser on this host types only after an unlock, when the daemon asks (COI-3569)

**The hole.** The daemon judges a loopback browser by its socket's owning process, walked up the process table. A browser outside every seat's tree, such as Kai's own Chrome driven by an agent through an extension, is a person at the keyboard to that walk, so it types as Kai. `typingRefusal` in `aterm/daemon.go` is the one place that decides.

**The design.** `treehouse daemon --loopback-unlock`, or `ATERM_LOOPBACK_UNLOCK`, makes a web peer on this host unlock before it types, by the same passkey or device-key assertion a remote device uses. Jev picked it over a per-client token held by the native app, probability 1.0 and confidence 1.0. Two reasons carry it:

* **User presence.** An agent that drives Kai's page cannot satisfy a passkey or device key. A token the app holds sits in the page's reach, so it fails the case this record names.
* **No new machinery.** The assertion handlers already accept any `web` client, and one gate changed.

**What it gates.** Typing and the operator-only frames that call `typingRefusal`. A locked loopback browser still reads: the welcome carries `typing {allowed: false, reason: passkey_required, passkey, device_key}`, as for a remote device. A unix socket peer, such as the `treehouse` verbs in Kai's terminal, is untouched. A browser under a session keeps its `session_descendant` refusal.

**The cost to Kai's typing.** With the setting on, each loopback browser or desktop-app connection waits for one passkey or device-key tap before it types. The idle lock does not apply to it, so the unlock lasts the connection. The resume proof is not exercised for it here.

**It is off by default.** A test daemon needs loopback to type without a person, which the emulator lane relies on ([android-emulator.md](android-emulator.md)), and Kai has not chosen the tap yet. Until a daemon sets it, the hole stays open there, so the host that holds real seats should set it.

**Checked.** `aterm/daemon_loopback_unlock_test.go` judges a loopback browser with the setting off, on and unlocked, a unix peer, and a browser under a session. **Not checked:** the client's unlock card for a loopback origin, which no browser run covered, and the resume proof for a loopback connection.
