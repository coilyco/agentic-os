import type { HarnessNotice, HarnessSettings } from "./protocol";

// What a seat's harness shows Kai beyond its transcript: warnings (COI-4107) and its
// mode, model and effort (COI-4108). The daemon reads them, see references/seat-state.md.

/** A notice with no text or a since the clock cannot read is dropped, never guessed. */
export function toNotices(views: { text?: unknown; since?: unknown }[]): HarnessNotice[] {
  const notices: HarnessNotice[] = [];
  for (const view of views) {
    const since = Date.parse(typeof view.since === "string" ? view.since : "");
    if (typeof view.text === "string" && view.text.trim() && Number.isFinite(since)) notices.push({ text: view.text, since });
  }
  return notices;
}

export function toHarness(view: { mode?: unknown; model?: unknown; effort?: unknown }): HarnessSettings {
  const read = (value: unknown) => (typeof value === "string" && value.trim() ? value.trim() : undefined);
  const mode = read(view.mode), model = read(view.model), effort = read(view.effort);
  return { ...(mode ? { mode } : {}), ...(model ? { model } : {}), ...(effort ? { effort } : {}) };
}

/** The three settings Claude Code shows, each "unknown" where the daemon read none. */
export function harnessRows(settings: HarnessSettings | undefined): { label: string; value: string }[] {
  return [
    { label: "Permission mode", value: settings?.mode ?? "unknown" },
    { label: "Model", value: settings?.model ?? "unknown" },
    { label: "Effort", value: settings?.effort ?? "unknown" },
  ];
}

/** How a pending dismiss is keyed, one per seat and warning. */
export function noticeKey(session: string, notice: string): string {
  return `${session}\n${notice}`;
}
