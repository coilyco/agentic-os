// The page the person last backed out of, which the next message is about (COI-4957).

export interface PageRef {
  page: string;
  title: string;
  /** Published, not shown by a seat, so the other reader reopens it. */
  hosted?: boolean;
  /** The seat on screen at the close. Null goes with the next send to any seat. */
  session: string | null;
}

export const pageRef = $state({ current: null as PageRef | null, closes: 0 });

export function notePageClosed(ref: PageRef): void {
  pageRef.current = ref;
  pageRef.closes += 1;
}

export function forgetPageRef(): void {
  pageRef.current = null;
}

/** False when no message box is on screen, so the caller can put focus elsewhere. */
export function focusComposer(): boolean {
  const box = document.querySelector<HTMLTextAreaElement>("#composer-input");
  box?.focus();
  return box !== null;
}
