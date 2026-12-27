<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { fadeInNew } from "../lib/motion";
  import { onMount, tick } from "svelte";
  import Icon from "./Icon.svelte";
  import ShareRequestCards from "./ShareRequestCards.svelte";
  import { app, dismissPageNews, dismissPages, openHostedPage, openPage, refreshHostedPages, refreshPageViews, restorePage } from "../lib/app.svelte";
  import { pageMemory } from "../lib/page-dismissals.svelte";
  import { agoText, listRows, whyHidden, type ListRow } from "../lib/page-list";
  import { tip } from "../lib/tip";

  // Pages seats left for Kai, and every published one. Waiting ones come first.
  let { headingId }: { headingId: string } = $props();

  const signedIn = $derived(app.accounts.status === "signed-in");
  const rows = $derived(listRows(Object.values(app.artifacts), app.sessions, signedIn ? app.hostedPages.list : [], app.pageViews));
  let now = $state(Date.now());
  const sorted = $derived(rows.map((row) => ({ row, why: whyHidden(row, pageMemory, now) })));
  const shown = $derived(sorted.filter((each) => !each.why).map((each) => each.row));
  const hidden = $derived(sorted.filter((each) => each.why).map((each) => each.row));
  const ended = $derived(shown.filter((row) => row.seatEnded));
  let onDismissed = $state(false);
  const listed = $derived(onDismissed ? hidden : shown);
  const listError = $derived(signedIn ? app.hostedPages.listError : "");
  let said = $state("");
  let section = $state<HTMLElement>();

  onMount(() => {
    void refreshHostedPages();
    void refreshPageViews();
    const timer = setInterval(() => {
      now = Date.now();
      void refreshPageViews();
    }, 30_000);
    return () => clearInterval(timer);
  });

  const when = (row: ListRow) => (row.at === null ? "" : agoText(row.at, now));
  const under = (row: ListRow) => [row.from, when(row)].filter(Boolean).join(", ");
  const name = (row: ListRow) => [row.title, under(row), row.waiting ? "waiting for you" : "", row.unopened ? "not opened yet" : ""].filter(Boolean).join(", ");

  function open(row: ListRow): void {
    if (row.source === "published") void openHostedPage(row.id);
    else openPage(row.id);
  }

  /** The row that moves into the gap takes focus, so a keyboard can clear several in a row. */
  async function focusRow(index: number): Promise<void> {
    await tick();
    const sides = section?.querySelectorAll<HTMLButtonElement>("button.side") ?? [];
    (sides[Math.min(index, sides.length - 1)] ?? section?.querySelector<HTMLElement>("h2"))?.focus();
  }

  function put(row: ListRow, index: number): void {
    if (onDismissed) restorePage(row);
    else {
      dismissPages([row]);
      // Put away here is put away on the "new page" card too.
      dismissPageNews(app.hostedPages.list.filter((entry) => entry.page === row.id));
    }
    said = onDismissed ? `Brought back ${row.title}.` : `Dismissed ${row.title}. It is under Dismissed.`;
    void focusRow(index);
  }

  function clearEnded(): void {
    const count = ended.length;
    dismissPages(ended);
    said = `Dismissed ${count} ${count === 1 ? "page" : "pages"} from ended seats.`;
    void focusRow(0);
  }
</script>

{#if rows.length || listError}
  <section class="pages" aria-labelledby={headingId} bind:this={section}>
    <div class="head">
      <h2 id={headingId} tabindex="-1">Pages for you {#if !onDismissed}<span class="n">{shown.length}</span>{/if}</h2>
      <div class="tools">
        {#if ended.length && !onDismissed}
          <button type="button" class="tool" onclick={clearEnded}>Clear all ended ({ended.length})</button>
        {/if}
        {#if hidden.length || onDismissed}
          <button type="button" class="tool" aria-pressed={onDismissed} onclick={(event) => { fadeInNew(event.currentTarget.closest("section"), "li"); onDismissed = !onDismissed; }}>Dismissed ({hidden.length})</button>
        {/if}
      </div>
    </div>
    <p class="visually-hidden" role="status">{said}</p>
    {#if signedIn}<ShareRequestCards />{/if}
    {#if listError}
      <p class="failure">Published pages could not load. <button type="button" class="tool" onclick={() => refreshHostedPages()}>Check again</button></p>
    {/if}
    {#if app.hostedPages.openError && !app.hostedPages.open}<p class="failure" role="alert">{app.hostedPages.openError}</p>{/if}
    {#if !listed.length}
      <p class="none">{onDismissed ? "Nothing is dismissed." : hidden.length ? "Nothing new here. The rest are under Dismissed." : "No pages yet."}</p>
    {:else}
      <ul>
        {#each listed as row, index (row.id)}
          <li class:waiting={row.waiting}>
            <button type="button" class="page" data-page={row.id} aria-label={name(row)} aria-busy={app.hostedPages.opening === row.id} onclick={() => open(row)}>
              <span class="text">
                <span class="title"><UtcText text={row.title} /></span>
                <span class="from">{row.from}{#if row.at !== null}, <time datetime={new Date(row.at).toISOString()}>{when(row)}</time>{/if}</span>
              </span>
              {#if row.waiting}<span class="chip">Waiting</span>{:else if row.unopened}<span class="chip new">Unopened</span>{:else}<span class="act">{app.hostedPages.opening === row.id ? "Opening" : "Open"}</span>{/if}
            </button>
            {#if onDismissed}
              <button type="button" class="side" aria-label={`Restore ${row.title}`} onclick={() => put(row, index)}>Restore</button>
            {:else}
              <button type="button" class="side" aria-label={`Dismiss ${row.title}`} use:tip={"Dismiss"} onclick={() => put(row, index)}><Icon name="close" /></button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if app.hostedPages.configured && app.accounts.status === "signed-out"}<p class="none">Sign in to see published pages here too.</p>{/if}
  </section>
{/if}

<style>
  .pages { display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 6px 12px; }
  h2 { margin: 0 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .pages:has(.waiting) h2 { color: var(--warn-text); }
  .n { margin-left: 4px; font-weight: 400; }
  .tools { display: flex; flex-wrap: wrap; gap: 6px; margin-left: auto; }
  .tool { min-height: 44px; padding: 0 12px; border-radius: 10px; border: 1px solid var(--control-line); background: transparent; color: var(--text-soft); font: 600 13px var(--font-body); }
  .tool[aria-pressed="true"] { background: color-mix(in srgb, var(--brand) 22%, var(--surface)); color: var(--text); }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 6px; }
  li { display: flex; align-items: stretch; gap: 6px; }
  .page { flex: 1; min-width: 0; min-height: 56px; display: flex; align-items: center; gap: 12px; padding: 8px 12px; border-radius: 10px; border: 1px solid var(--line); background: var(--terminal); color: var(--text); text-align: left; }
  .side { flex: none; min-width: 44px; padding: 0 10px; display: flex; align-items: center; justify-content: center; border-radius: 10px; border: 1px solid var(--line); background: transparent; color: var(--muted); font: 600 13px var(--font-body); }
  .page:hover, .side:hover, .tool:hover { border-color: var(--brand); }
  .waiting .page { background: color-mix(in srgb, var(--brand) 9%, var(--ground)); box-shadow: inset 2px 0 0 var(--brand); }
  .page:focus-visible, .side:focus-visible, .tool:focus-visible, h2:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .title { font-weight: 600; font-size: 15px; overflow-wrap: anywhere; }
  .from { font-size: 12px; color: var(--muted); overflow-wrap: anywhere; }
  .chip { flex: none; padding: 2px 8px; border-radius: 999px; font: 600 11px var(--font-mono); letter-spacing: 0.04em; text-transform: uppercase; color: var(--brand-ink); background: var(--brand); }
  .chip.new { background: transparent; color: var(--brand); box-shadow: inset 0 0 0 1px var(--brand); }
  .act { flex: none; font-size: 13px; color: var(--muted); }
  .none { margin: 0 4px; color: var(--muted); font-size: 13px; }
  .failure { margin: 0 4px; color: var(--danger-text); font-size: 13px; }
</style>
