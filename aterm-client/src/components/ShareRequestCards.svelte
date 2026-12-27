<script lang="ts">
  import { app, approveShareRequest, denyShareRequest, openHostedPage } from "../lib/app.svelte";
  import type { PageFinding, ShareRequest } from "../lib/treehouse-pages";

  // A seat's request for a public link, answered here by the signed-in owner (COI-5733).
  // The card shows what the server's own scan found in the page the seat scanned, and the
  // preview opens that page privately. Approving makes a frozen copy anyone can read.
  const requests = $derived(app.hostedPages.requests);

  const where = (finding: PageFinding) => `${finding.rule} in ${finding.file}${finding.line ? `, line ${finding.line}` : ""}`;
  const lasts = (request: ShareRequest) => (request.expires === "never" ? "Until you revoke it" : `${request.expires.slice(0, -1)} days`);
  const personal = (request: ShareRequest) => request.findings.filter((finding) => finding.kind === "personal");
  const unscanned = (request: ShareRequest) => request.findings.filter((finding) => finding.kind === "unscanned");
</script>

{#if requests.list.length > 0}
  <section class="requests" aria-label="Public link requests">
    {#each requests.list as request (request.id)}
      <article class="card" aria-label={request.title}>
        <h3 class="th-heading th-heading--sm">A seat asks to make a page public</h3>
        <p class="title">{request.title}</p>
        <p class="meta">Link lasts: {lasts(request)}. {request.files} {request.files === 1 ? "file" : "files"}.</p>
        <ul class="files" aria-label="Files">{#each request.paths as path}<li>{path}</li>{/each}</ul>
        {#if personal(request).length}
          <p class="meta">This page holds personal data. Anyone with the link would see it.</p>
          <ul class="found" aria-label="Personal data">{#each personal(request) as finding}<li>{where(finding)}</li>{/each}</ul>
        {/if}
        {#if unscanned(request).length}
          <p class="meta">Not scannable, so look at them in the preview.</p>
          <ul class="found" aria-label="Not scannable">{#each unscanned(request) as finding}<li>{finding.file}</li>{/each}</ul>
        {/if}
        <p class="meta">People who open this can keep a copy, and revoking will not take it back.</p>
        <div class="row">
          <button class="button" type="button" onclick={() => openHostedPage(request.page)}>Preview</button>
          <button class="button primary" type="button" disabled={requests.busy !== ""} onclick={() => approveShareRequest(request)}>{personal(request).length ? "Make public anyway" : "Make public"}</button>
          <button class="button" type="button" disabled={requests.busy !== ""} onclick={() => denyShareRequest(request)}>Decline</button>
        </div>
      </article>
    {/each}
    {#if requests.error}<p class="failure" role="alert">{requests.error}</p>{/if}
  </section>
{/if}

<style>
  .requests { display: flex; flex-direction: column; gap: 10px; }
  .card { display: flex; flex-direction: column; gap: 8px; padding: 16px; border: 1px solid var(--control-line); border-radius: 12px; }
  .title { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
  .meta { margin: 0; font-size: 13px; color: var(--muted); }
  ul { margin: 0; padding-left: 1.2em; font-size: 13px; }
  .row { display: flex; gap: 10px; flex-wrap: wrap; }
  .failure { margin: 0; color: var(--danger-text); }
  button:disabled { opacity: 0.6; cursor: progress; }
</style>
