<script lang="ts">
  import { app, openHostedPage, openPage, refreshHostedPages } from "../lib/app.svelte";
  import type { PageShown } from "../lib/page-shown";
  import { onMount } from "svelte";

  // The page a step showed, kept where it was shown so it opens any number of times (COI-4957).
  let { page }: { page: PageShown } = $props();

  const published = $derived(page.kind === "published");
  const listed = $derived(published ? app.hostedPages.list.find((each) => each.page === page.id)?.title : app.artifacts[page.id]?.title);
  const title = $derived(listed || "A page");
  const signedOut = $derived(published && app.accounts.status !== "signed-in");
  const opening = $derived(published && app.hostedPages.opening === page.id);
  let tapped = $state(false);

  // The title comes from the account's list, which this screen may not have read yet.
  onMount(() => {
    if (published && !signedOut && !listed) void refreshHostedPages();
  });

  function open(): void {
    tapped = true;
    if (published) void openHostedPage(page.id);
    else openPage(page.id);
  }
</script>

<div class="page" role="group" aria-label={`Page: ${title}`}>
  <span class="title">{title}</span>
  <button type="button" class="button" data-page={page.id} disabled={signedOut} aria-busy={opening} aria-label={`Open ${title}`} onclick={open}>{opening ? "Opening" : "Open"}</button>
  {#if signedOut}
    <p class="note">Sign in to open this page.</p>
  {:else if tapped && published && app.hostedPages.openError && !app.hostedPages.open}
    <p class="failure" role="alert">{app.hostedPages.openError}</p>
  {/if}
</div>

<style>
  .page { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; margin: 6px 0; padding: 8px 8px 8px 12px; border: 1px solid var(--brand); border-radius: 10px; background: var(--surface); color: var(--text); }
  .title { flex: 1; min-width: 0; font: 600 15px/1.3 var(--font-body); overflow-wrap: anywhere; }
  .button { flex: none; justify-content: center; min-width: 72px; }
  p { flex-basis: 100%; margin: 0; font-size: 13px; }
  .note { color: var(--muted); }
  .failure { color: var(--danger-text); }
</style>
