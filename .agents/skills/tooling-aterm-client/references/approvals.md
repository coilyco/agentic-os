# Approvals

A seat can ask for a guarded action, such as minting a passkey enrollment code. The daemon holds it until Kai answers with her own key (COI-3960). The daemon half is COI-4014, and its frames are in `aterm/approval.go`.

## What Kai sees

* **Full screen, first.** When the attached host has one waiting, Treehouse puts it over everything: the host, what the action is, the seat that asked, and the time left. Focus lands on the heading, so a stray Enter answers nothing. With more than one waiting, the one that expires soonest comes first, and the line above the title says "1 of N waiting".
* **Approve and Deny.** Each one is signed. In the app, the device key signs through the plugin's `sign_approval` command, which adds the `treehouse-approve-v1` prefix itself, so an unlock signature can never stand for an approval. In a browser, the passkey the daemon offered signs. A device with neither says so in words, and nothing is answered.
* **Not now, or Escape.** Puts the prompt away on this page. It is still pending on the host, so it comes back after a reload.
* **From the notification.** An approval's push in the Android app has Approve and Deny buttons, and each needs the phone unlocked (`setAuthenticationRequired`). A button opens the app on that host, and the prompt answers with the choice at once. Signing it still takes the fingerprint, because the key is the app's. A tap on the body opens the prompt with nothing chosen.

## How it stays current

The daemon pushes the `approvals` list when one opens, settles or expires, and a subscribe gets it at once. The client also asks with `approvals` on each welcome and when the page comes back into view.

## Trying it with no daemon

The testbed mock's `approvals` option lists the `approval` and `device-key` features, and `mock.openApproval()` opens one. The `approval-prompt` journey stubs the plugin and checks Approve, Deny, Not now, Escape, and a plugin without `sign_approval`.

Not checked on a phone yet: the notification buttons and the unlock they ask for. They need the Android emulator lane or Kai's phone.
