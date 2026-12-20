<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { app } from "../lib/app.svelte";
  import { openPageFromNotification } from "../lib/push.svelte";
  import { pageAddresses } from "../lib/link-preview";
  import { pageCardFacts } from "../lib/page-card";

  // A Treehouse page named in a message, drawn from this device's own connection.
  // Anyone may write the address, because nothing here leaves the device.
  let { source }: { source: string } = $props();

  const pages = $derived(pageAddresses(source));
  const facts = (page: string, host: string | null) =>
    pageCardFacts(page, host, { artifacts: app.artifacts, sessions: app.sessions, published: app.hostedPages.list, hosts: app.hosts, attachedHostId: app.attachedHostId });
</script>

{#if pages.length}
  <ul class="pages" aria-label="Treehouse pages in this message">
    {#each pages as address (address.page)}
      {@const card = facts(address.page, address.host)}
      <li>
        <a class="card" data-page={address.page} data-state={card.state} href={address.href} onclick={(event) => { event.preventDefault(); openPageFromNotification(address.page, address.host); }}>
          <span class="where">{[card.from, card.where].filter(Boolean).join(" // ") || "Treehouse page"}</span>
          <span class="title"><UtcText text={card.title} /></span>
          <span class="state">{card.stateText}</span>
        </a>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .pages { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 4px; }
  .card { display: grid; gap: 2px; min-height: 44px; padding: 8px 10px; border: 1px solid var(--brand); border-radius: 8px; background: var(--surface); color: var(--text); font: 13px/1.35 var(--font-body); text-decoration: none; overflow-wrap: anywhere; }
  .card:hover { background: var(--hover); }
  .card:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .where { font-size: 12px; color: var(--muted); }
  .title { font-weight: 600; }
  .state { font-size: 12px; color: var(--text-soft); }
  .card[data-state="waiting"] .state { font-weight: 600; color: var(--text); }
</style>
