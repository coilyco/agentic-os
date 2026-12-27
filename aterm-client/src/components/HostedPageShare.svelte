<script lang="ts">
  import { app, makePagePublic, revokePagePublic } from "../lib/app.svelte";
  import type { PageFinding, PublicLink } from "../lib/treehouse-pages";

  // The open page as a link anyone can read (COI-5737). The click is the owner's
  // approval, and the server asks again only when the scan found personal data. It refuses a
  // secret outright. Only the signed-in owner holds a share token, so nobody else gets here.
  const share = $derived(app.hostedPages.share);
  const page = $derived(app.hostedPages.open!.page);
  let copied = $state("");

  const where = (finding: PageFinding) => `${finding.rule} in ${finding.file}${finding.line ? `, line ${finding.line}` : ""}`;
  const lapses = (link: PublicLink) => (link.expires === null ? "Never expires." : `Expires ${new Date(link.expires * 1000).toLocaleDateString()}.`);

  async function copy(link: PublicLink): Promise<void> {
    try {
      await navigator.clipboard.writeText(link.url);
      copied = link.token;
    } catch {
      // The field above holds the address, selected on focus, for a copy by hand.
    }
  }
</script>

{#if share.available}
  <section class="share" aria-label="Public link">
    {#each share.links as link (link.token)}
      <div class="row">
        <input class="th-input" readonly value={link.url} aria-label="Public link" onfocus={(event) => event.currentTarget.select()} />
        <button class="button" type="button" onclick={() => copy(link)}>{copied === link.token ? "Copied" : "Copy"}</button>
        <button class="button" type="button" onclick={() => revokePagePublic(page, link.token)} disabled={share.busy}>Revoke</button>
      </div>
      <p class="note">{lapses(link)} Anyone with this link can open a frozen copy. People who open it can keep a copy, and revoking will not take that back.</p>
    {:else}
      <div class="row">
        <label>Link lasts
          <select class="th-select" bind:value={app.hostedPages.share.expires} disabled={share.busy}>
            <option value="7d">7 days</option>
            <option value="30d">30 days</option>
            <option value="never">Until I revoke it</option>
          </select>
        </label>
        <button class="button" type="button" onclick={() => makePagePublic(page)} disabled={share.busy}>{share.busy ? "Working" : "Make public"}</button>
      </div>
    {/each}
    {#if share.needsAck}
      <div class="ask" role="alert">
        <p>This page holds personal data. Anyone with the link would see it.</p>
        <ul>{#each share.findings as finding}<li>{where(finding)}</li>{/each}</ul>
        <button class="button" type="button" onclick={() => makePagePublic(page, { acknowledge: true })} disabled={share.busy}>Make public anyway</button>
      </div>
    {:else if share.findings.length}
      <ul class="found">{#each share.findings as finding}<li>{where(finding)}</li>{/each}</ul>
    {/if}
    {#if share.error}<p class="failure" role="alert">{share.error}</p>{/if}
  </section>
{/if}

<style>
  .share { display: flex; flex-direction: column; gap: 12px; padding: 16px; border: 1px solid var(--line); border-radius: 12px; }
  .row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  input { flex: 1; width: auto; min-width: 12em; }
  .note, .ask p { margin: 0; font-size: 13px; }
  .ask { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; }
  ul { margin: 0; padding-left: 1.2em; font-size: 13px; }
  .failure { margin: 0; color: var(--danger-text); }
  button:disabled { opacity: 0.6; cursor: progress; }
</style>
