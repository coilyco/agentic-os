<script lang="ts">
  import { tick } from "svelte";
  import Icon from "./Icon.svelte";
  import AskNotice from "./AskNotice.svelte";
  import NewPageCard from "./NewPageCard.svelte";
  import NoteCard from "./NoteCard.svelte";
  import SecretCard from "./SecretCard.svelte";
  import OpenedPageCard from "./OpenedPageCard.svelte";
  import StashCard from "./StashCard.svelte";
  import { tip } from "../lib/tip";
  import { app, attachedDrafts, attachedNotes, attachedSecrets, revealSignIn, unopenedAsks } from "../lib/app.svelte";
  import { unseenStashes } from "../lib/stash";
  import { clearLinkNotice, linkNotice } from "../lib/link-notice.svelte";
  import { newestOf, orderStack, type StackItem } from "../lib/notice-stack";
  import { putAway } from "../lib/page-dismissals.svelte";
  import { unseenPages } from "../lib/page-news";

  // The notification area: everything that wants the person, newest first, heading the main column on every view (COI-5263).
  // It folds while the soft keyboard is up, so the seat keeps its output.
  // `band` is the seat's empty header: the stack fills it and scrolls inside, so it never moves what is below.
  let { band = false }: { band?: boolean } = $props();
  const away = $derived(app.keyboardUp);

  // Re-read on each list refresh, which is when a page can turn up.
  // A page put away on another device is not news here either (COI-4804).
  const news = $derived(app.hostedPages.open ? [] : unseenPages(app.hostedPages.list, app.pagesSeen, Date.now()).filter((entry) => !putAway(entry.page, Date.parse(entry.updated))));
  const opened = $derived(app.openedPages.at(-1));
  const unseen = $derived(unseenStashes(attachedDrafts()));
  const items = $derived(
    orderStack([
      ...unopenedAsks().map((ask): StackItem => ({ kind: "ask", key: `ask-${ask.id}`, at: app.askAt[ask.id] ?? 0, ask })),
      ...attachedSecrets().map((secret): StackItem => ({ kind: "secret", key: `secret-${secret.id}`, at: secret.at, secret })),
      ...attachedNotes().map((note): StackItem => ({ kind: "note", key: `note-${note.id}`, at: note.at, note })),
      ...(news.length ? [{ kind: "pages", key: "pages", at: newestOf(news.map((entry) => entry.updated)) } satisfies StackItem] : []),
      ...(opened ? [{ kind: "opened", key: `opened-${opened.id}`, at: opened.at } satisfies StackItem] : []),
      ...(unseen.length ? [{ kind: "stash", key: "stash", at: Math.max(...unseen.map((draft) => draft.stashedAt)), unseen } satisfies StackItem] : []),
      ...(app.accounts.openedIn ? [{ kind: "sign-in", key: "sign-in", at: app.accounts.openedIn.at } satisfies StackItem] : []),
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
<div use:keepFocus class="stack" class:band class:filled={items.length > 0 && !away} hidden={away} role="status" aria-live="polite">
  {#if app.noteNotice}<p class="refusal" role="alert">{app.noteNotice}</p>{/if}
  {#each items as item (item.key)}
    {#if item.kind === "note"}
      <NoteCard note={item.note} />
    {:else if item.kind === "secret"}
      <SecretCard secret={item.secret} />
    {:else if item.kind === "stash"}
      <StashCard unseen={item.unseen} />
    {:else if item.kind === "ask"}
      <AskNotice ask={item.ask} />
    {:else if item.kind === "pages"}
      <NewPageCard {news} />
    {:else if item.kind === "opened" && opened}
      <OpenedPageCard page={opened} others={Math.max(app.openedPages.length - 1, 0)} />
    {:else if item.kind === "sign-in" && app.accounts.openedIn}
      <section class="card failed" aria-label="Sign-in opened on another desktop">
        <p class="said" role="status">Sign-in opened in {app.accounts.openedIn.app} on another desktop.</p>
        <button type="button" class="button" onclick={() => void revealSignIn()}>Switch to {app.accounts.openedIn.app}</button>
        <button type="button" class="button square" aria-label="Close" use:tip={"Close"} onclick={() => (app.accounts.openedIn = null)}><Icon name="close" /></button>
      </section>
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
  /* In the flow at the head of the column, so it never covers the list or the text entry below. */
  .stack.filled { border-bottom: 1px solid var(--line); }
  .stack.band.filled { position: absolute; inset: 4px 12px; max-height: none; padding: 0; gap: 4px; border-bottom: none; z-index: 2; }
  /* Who asks and the question share one row, so the card sits above the canopy vine at the band's foot instead of under it (COI-5862). */
  .stack.band :global(.ask-notice) { padding: 8px 12px 8px 16px; }
  .stack.band :global(.ask-notice .said) { flex-direction: row; align-items: baseline; gap: 12px; }
  .stack.band :global(.ask-notice .who) { flex: none; }
  .stack.band :global(.ask-notice .line) { flex: 1; min-width: 0; }
  /* One row for the pages card: its title, the buttons, then Dismiss. */
  .stack.band :global(section[aria-label="New pages for you"]) { flex-direction: row; align-items: center; flex-wrap: nowrap; overflow: hidden; }
  .stack.band :global(section[aria-label="New pages for you"] .head) { display: contents; }
  .stack.band :global(section[aria-label="New pages for you"] .who) { flex: none; }
  .stack.band :global(section[aria-label="New pages for you"] .open) { flex: 0 1 auto; min-width: 0; margin: 0; }
  /* On the label, since a flex button centres an overflowing title and clips its start (COI-5466). */
  .stack.band :global(section[aria-label="New pages for you"] .label) { overflow: hidden; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; line-height: 1.2; }
  .stack.band :global(section[aria-label="New pages for you"] .icon-button) { order: 9; margin-left: auto; }
  .stack.band :global(section[aria-label="New pages for you"] .more) { white-space: nowrap; }
  .refusal { margin: 0; padding: 16px; border-radius: 12px; border: 1px solid var(--danger); background: var(--danger-fill); color: var(--danger-text); font-size: 14px; }
  .card.failed { display: flex; align-items: center; gap: 12px; padding: 16px; border-radius: 12px; border: 1px solid var(--danger-text); background: var(--surface); color: var(--text); font-family: var(--font-display); }
  .said { flex: 1; min-width: 0; margin: 0; font: 600 18px/1.25 var(--font-display); overflow-wrap: anywhere; }
</style>
