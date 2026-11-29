import { app } from "./app.svelte";
import type { Approval, Choice } from "./approvals";

// What the full-screen prompt shows (COI-3960). The daemon does not push the list, so it
// is asked on connect, on return to the page, on an approval push, and while on screen.
export const approvals = $state({
  list: [] as Approval[],
  /** The one a push named, and the button pressed on it, once per tap. */
  focus: null as { id: string; choice: Choice | null; n: number } | null,
  /** Put off with Not now. They stay pending on the host and come back after a reload. */
  later: [] as string[],
  /** The one being signed right now. */
  busy: null as string | null,
  /** A refusal or failure, in words, for the one on screen. */
  error: "",
  /** The last settled answer, said for a moment before the prompt goes. */
  settled: null as { id: string; approve: boolean } | null,
});

let asked = 0;

export async function refreshApprovals(): Promise<void> {
  const channel = app.connection?.approvals;
  if (!channel) {
    approvals.list = [];
    return;
  }
  const mine = ++asked;
  try {
    const list = await channel.list();
    // A slower, older answer must not undo a newer one.
    if (mine === asked) approvals.list = list;
  } catch {
    // The host is reconnecting or refused. The next ask tries again.
  }
}

/** A tapped approval push, with the button pressed on it if any. */
export function focusApproval(id: string, choice: Choice | null): void {
  approvals.later = approvals.later.filter((each) => each !== id);
  approvals.focus = { id, choice, n: (approvals.focus?.n ?? 0) + 1 };
  void refreshApprovals();
}

export function putOff(id: string): void {
  if (!approvals.later.includes(id)) approvals.later = [...approvals.later, id];
  approvals.error = "";
}

/** The one shown: the tapped one, else the soonest to expire, never one put off. */
export function currentApproval(now: number): Approval | null {
  const live = approvals.list.filter((each) => each.expires > now && !approvals.later.includes(each.id));
  return live.find((each) => each.id === approvals.focus?.id) ?? live[0] ?? null;
}

export async function answerApproval(id: string, approve: boolean): Promise<void> {
  const channel = app.connection?.approvals;
  if (!channel || approvals.busy) return;
  approvals.busy = id;
  approvals.error = "";
  try {
    await channel.answer(id, approve);
    approvals.list = approvals.list.filter((each) => each.id !== id);
    approvals.settled = { id, approve };
    setTimeout(() => {
      if (approvals.settled?.id === id) approvals.settled = null;
    }, 2500);
  } catch (error) {
    approvals.error = error instanceof Error && error.message ? error.message : "The host did not take the answer.";
    void refreshApprovals();
  } finally {
    approvals.busy = null;
  }
}
