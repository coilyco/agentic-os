<script lang="ts">
  import { tick } from "svelte";
  import Icon from "./Icon.svelte";
  import NewPageCard from "./NewPageCard.svelte";
  import NoteCard from "./NoteCard.svelte";
  import OpenedPageCard from "./OpenedPageCard.svelte";
  import { tip } from "../lib/tip";
  import { app, attachedNotes } from "../lib/app.svelte";
  import { clearLinkNotice, linkNotice } from "../lib/link-notice.svelte";
  import { newestOf, orderStack, type StackItem } from "../lib/notice-stack";
  import { putAway } from "../lib/page-dismissals.svelte";
  import { unseenPages } from "../lib/page-news";

  // The notification area: everything that wants the person, newest first, under the text entry and never over it (COI-5213).
  // `floor` is the stack on a screen with no text entry, which stays at the bottom of the scrolling page.
  // `away` folds it while the soft keyboard is up, so the seat keeps its output.
  let { floor = false, away = false }: { floor?: boolean; away?: boolean } = $props();

  // Re-read on each list refresh, which is when a page can turn up.
  // A page put away on another device is not news here either (COI-4804).
  const news = $derived(app.hostedPages.open ? [] : unseenPages(app.hostedPages.list, app.pagesSeen, Date.now()).filter((entry) => !putAway(entry.page, Date.parse(entry.updated))));
  const opened = $derived(app.openedPages.at(-1));
  const items = $derived(
    orderStack([
      ...attachedNotes().map((note): StackItem => ({ kind: "note", key: `note-${note.id}`, at: note.at, note })),
      ...(news.length ? [{ kind: "pages", key: "pages", at: newestOf(news.map((entry) => entry.updated)) } satisfies StackItem] : []),
      ...(opened ? [{ kind: "opened", key: `opened-${opened.id}`, at: opened.at } satisfies StackItem] : []),
      ...(linkNotice.text ? [{ kind: "link-failed", key: "link-failed", at: linkNotice.at } satisfies StackItem] : []),
    ]),
  );

  // A dismissed item leaves a hole under the finger or the focus. Once it is gone (a note's goes when the daemon answers),
  // focus moves to the Dismiss button now in its place, or the last one.
  const DISMISS = 'button[aria-label^="Dismiss"]';
  let dismissing: { index: number; count: number } | null = null;
  function keepFocus(root: HTMLElement): { destroy: () => void } {
    const buttons = () => [...root.querySelectorAll<HTMLElement>(DISMISS)];
    const clicked = (event: MouseEvent) => {
      const button = event.target instanceof Element ? event.target.closest<HTMLElement>(DISMISS) : null;
      if (button) dismissing = { index: buttons().indexOf(button), count: buttons().length };
    };
    root.addEventListener("click", clicked);
    $effect(() => {
      void items;
      void tick().then(() => {
        const now = buttons();
        if (!dismissing || now.length >= dismissing.count) return;
        now[Math.min(dismissing.index, now.length - 1)]?.focus();
        dismissing = null;
      });
    });
    return { destroy: () => root.removeEventListener("click", clicked) };
  }
</script>

<!-- Present from the first frame, since a status inserted with its text is not always announced. -->
<div use:keepFocus class="stack" class:floor class:filled={items.length > 0 && !away} hidden={away} role="status" aria-live="polite">
  {#if app.noteNotice}<p class="refusal" role="alert">{app.noteNotice}</p>{/if}
  {#each items as item (item.key)}
    {#if item.kind === "note"}
      <NoteCard note={item.note} />
    {:else if item.kind === "pages"}
      <NewPageCard {news} />
    {:else if item.kind === "opened" && opened}
      <OpenedPageCard page={opened} others={Math.max(app.openedPages.length - 1, 0)} />
    {:else if item.kind === "link-failed"}
      <section class="card failed" aria-label="A link did not open">
        <p class="said" role="alert">{linkNotice.text}</p>
        <button type="button" class="button square" aria-label="Close" use:tip={"Close"} onclick={clearLinkNotice}><Icon name="close" /></button>
      </section>
    {/if}
  {/each}
</div>

<style>
  .stack { flex: none; display: flex; flex-direction: column; gap: 8px; box-sizing: border-box; min-width: 0; }
  .stack[hidden] { display: none; }
  /* Tall enough for a few notes, then it scrolls inside itself, so it never takes the seat's whole screen. */
  .stack.filled { max-height: 45dvh; overflow-y: auto; overscroll-behavior: contain; padding: 8px calc(var(--safe-right) + 12px) 8px 12px; }
  /* A screen with no text entry keeps the stack in view however far the page above it scrolls. */
  .stack.floor.filled { position: sticky; bottom: 0; z-index: 4; padding-bottom: calc(var(--bottom-clear) + 8px); background: var(--ground); border-top: 1px solid var(--line); }
  .refusal { margin: 0; padding: 8px 12px; border-radius: 8px; border: 1px solid var(--danger); background: var(--danger-fill); color: var(--danger-text); font-size: 14px; }
  .card.failed { display: flex; align-items: center; gap: 8px; padding: 8px 8px 8px 16px; border-radius: 10px; border: 1px solid var(--danger-text); background: var(--surface); color: var(--text); font-family: var(--font-display); }
  .said { flex: 1; min-width: 0; margin: 0; font-weight: 600; font-size: 15px; overflow-wrap: anywhere; }
</style>
