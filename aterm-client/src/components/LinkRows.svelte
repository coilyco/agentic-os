<script lang="ts">
  import { fadeInNew } from "../lib/motion";
  import { linkAnswer, LINK_STALE_MS, wantLinks, type LinkAnswer } from "../lib/link-cache.svelte";
  import { findRefs, type LinkChannel } from "../lib/link-refs";

  let { source, channel, unlocked = true, onopen }: { source: string; channel: LinkChannel; unlocked?: boolean; onopen: (href: string) => void } = $props();

  // A transcript is full of refs, so a message shows three rows and keeps the rest behind a button.
  const FIRST = 3;
  let all = $state(false);
  const refs = $derived(findRefs(source, channel.patterns));
  // Two spellings of one issue answer with one key, and the first keeps the row.
  const rows = $derived.by(() => {
    const seen = new Set<string>();
    return refs.filter((ref) => {
      const answer = linkAnswer(channel, ref);
      if (!("key" in answer) || !answer.key) return true;
      const id = `${answer.source} ${answer.key}`;
      return seen.has(id) ? false : Boolean(seen.add(id));
    });
  });
  const shown = $derived(all ? rows : rows.slice(0, FIRST));

  // A string, so an answer that redraws the rows does not ask again: a refusal would loop.
  const wanted = $derived(shown.join("\n"));
  $effect(() => {
    void unlocked; // An unlock asks again at once, not at the next refresh.
    const asking = wanted ? wanted.split("\n") : [];
    const look = () => wantLinks(channel, asking);
    look();
    const timer = setInterval(look, LINK_STALE_MS);
    return () => clearInterval(timer);
  });

  function title(answer: LinkAnswer): string {
    if (answer.state === "ok") return answer.title ?? answer.ref;
    if (answer.state === "loading") return "Looking it up";
    if (answer.state === "locked") return "Unlock this device to see it";
    if (answer.state === "not_found") return "Nothing by this name";
    if (answer.state === "no_access") return "Your connector cannot open this";
    return "The connector did not answer. Trying again soon.";
  }

  function facts(answer: LinkAnswer): string {
    if (answer.state !== "ok") return "";
    return [answer.status?.name, answer.assignee].filter(Boolean).join(" // ");
  }
</script>

{#snippet body(answer: LinkAnswer)}
  <span class="ref">{answer.ref}</span>
  <span class="title">{title(answer)}</span>
  <span class="facts">{facts(answer)}</span>
{/snippet}

{#if refs.length}
  <ul class="links" aria-label="Linked in this message">
    {#each shown as ref (ref)}
      {@const answer = linkAnswer(channel, ref)}
      <!-- A connector's text is not trusted, so only an https address is opened. -->
      {@const href = "url" in answer && answer.url?.startsWith("https://") ? answer.url : undefined}
      <li data-state={answer.state}>
        {#if href}
          <a class="row" {href} rel="noopener noreferrer" onclick={(event) => { event.preventDefault(); onopen(href); }}>{@render body(answer)}</a>
        {:else}
          <span class="row">{@render body(answer)}</span>
        {/if}
      </li>
    {/each}
  </ul>
  {#if rows.length > FIRST}
    <button type="button" class="button more" aria-expanded={all} onclick={(event) => { fadeInNew(event.currentTarget.parentElement, ".links li"); all = !all; }}>{all ? "Show fewer" : `${rows.length - FIRST} more`}</button>
  {/if}
{/if}

<style>
  .links { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 4px; }
  /* Two lines from the start, so an answer arriving does not move the text below it. */
  .row { display: grid; grid-template-columns: auto 1fr; column-gap: 10px; align-content: center; min-height: 44px; padding: 5px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); color: var(--text); font: 13px/1.35 var(--font-body); text-decoration: none; }
  a.row:hover { background: var(--hover); }
  a.row:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .ref { font: 12px/1.5 var(--font-mono); white-space: nowrap; }
  a .ref { color: var(--brand); }
  .title { overflow: hidden; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow-wrap: anywhere; }
  li:not([data-state="ok"]) .title { color: var(--text-soft); }
  .facts { grid-column: 2; min-height: 1.35em; font-size: 12px; color: var(--muted); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .more { margin-top: 4px; }
</style>
