<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import PageFormNotice from "./PageFormNotice.svelte";
  import PageLinks from "./PageLinks.svelte";
  import PagesList from "./PagesList.svelte";
  import { app, openPage, viewsFor } from "../lib/app.svelte";
  import { isInline } from "../lib/inline-views.svelte";
  import { fromText, PAGE_SANDBOX, pageDocument, pageRows } from "../lib/artifact-pages";
  import type { Session } from "../lib/protocol";
  import Vine from "./Vine.svelte";

  let { session, focus = null }: { session: Session; focus?: { id: string; n: number } | null } = $props();
  // A view the transcript shows under its step is not shown here as well.
  const views = $derived(viewsFor(session.id).filter((view) => !isInline(session.id, view.id)));
  const inTranscript = $derived(viewsFor(session.id).length - views.length);
  // AppView holds AppBridge and its peers (ext-apps, the MCP SDK, zod), which outweigh the rest of
  // the client, so it loads when a view first exists. The two empty states never pay for it.
  const appView = $derived(views.length > 0 ? import("./AppView.svelte") : undefined);

  // A page a seat asked to bring up docks at the top, beside the seat's question.
  // A page kept by its host needs the reader's live store, so it offers the reader instead.
  let dockedId = $state<string | null>(null);
  let frame = $state<HTMLIFrameElement>();
  let linkFailed = $state({ message: "", address: "" });
  let seen = 0;
  $effect(() => {
    if (!focus || focus.n === seen) return;
    seen = focus.n;
    dockedId = focus.id;
    linkFailed = { message: "", address: "" };
  });
  const docked = $derived(dockedId ? app.artifacts[dockedId] : undefined);
  const dockedRow = $derived(docked ? pageRows([docked], app.sessions)[0] : undefined);
</script>

<div class="views">
  {#if dockedId}
    <section class="docked" aria-labelledby="docked-title">
      <SeamVine seed={spotSeed(23)} edge="bottom" sides="end" reach={8} />
      <header>
        <div class="who">
          <h3 id="docked-title">{dockedRow?.title ?? "This page is gone"}</h3>
          {#if dockedRow}<p class="from">{fromText(dockedRow)}</p>{/if}
        </div>
        {#if docked}<button type="button" class="button" onclick={() => openPage(docked.id)} aria-label={`Open ${dockedRow?.title ?? "the page"} full size`}>Open full</button>{/if}
        <button type="button" class="icon-button outlined" onclick={() => (dockedId = null)} aria-label="Put the page away" use:tip={"Put the page away"}><Icon name="close" /></button>
      </header>
      {#if !docked}
        <p class="empty" role="status">The seat closed this page, so there is nothing left to show.</p>
      {:else if dockedRow?.hosted || !docked.html}
        <p class="empty">This page opens full size{dockedRow?.hosted ? ", where its answers are kept" : ""}.</p>
      {:else}
        <PageLinks {frame} onfail={(message, address) => (linkFailed = { message, address })} />
        <PageFormNotice {frame} />
        {#if linkFailed.message}<p class="empty" role="alert">{linkFailed.message} <code>{linkFailed.address}</code></p>{/if}
        <iframe bind:this={frame} title={dockedRow?.title ?? "A seat's page"} sandbox={PAGE_SANDBOX} srcdoc={pageDocument(docked.html)}></iframe>
      {/if}
    </section>
  {/if}
  <!-- Every seat's pages, not just this one's: they are for Kai, wherever she is. -->
  <PagesList headingId="views-pages" />
  {#if !app.connection?.views}
    <p class="empty">This host doesn't forward MCP App views yet. Once its daemon does, a tool that returns a view opens it here, next to the terminal.</p>
  {:else if !appView && inTranscript > 0}
    <p class="empty">{inTranscript === 1 ? "A view is" : `${inTranscript} views are`} open in the transcript, under the step that opened {inTranscript === 1 ? "it" : "them"}.</p>
  {:else if !appView}
    <p class="empty">No tool has returned a view in this session yet. When one does, it opens here, and you can use it the way {session.identity} does.</p>
  {:else}
    {#await appView}
      <p class="empty" role="status">Opening the view.</p>
      <Vine seed={4114} shape="sprig" growing />
    {:then { default: AppView }}
      {#each views as view (view.id)}
        <AppView {view} />
      {/each}
    {:catch}
      <!-- A browser keeps a failed dynamic import for the life of the page, so only a reload can retry it. -->
      <p class="empty" role="alert">The view's code didn't load. <button type="button" class="retry" onclick={() => location.reload()}>Reload the page</button></p>
    {/await}
  {/if}
</div>

<style>
  .views { display: flex; flex-direction: column; gap: 12px; }
  .docked { display: flex; flex-direction: column; gap: 8px; padding-bottom: 12px; border-bottom: 1px solid var(--line); }
  .docked header { display: flex; align-items: center; gap: 8px; }
  .docked .who { flex: 1; min-width: 0; }
  .docked h3 { margin: 0; font: 600 15px var(--font-body); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .docked .from { margin: 0; font-size: 12px; color: var(--muted); }
  iframe { width: 100%; height: min(60vh, 560px); border: 1px solid var(--line); border-radius: 8px; background: transparent; }
  .empty { margin: 0; color: var(--muted); font-size: 13px; }
  .empty code { font-family: var(--font-mono); overflow-wrap: anywhere; user-select: all; }
  .retry { min-height: 32px; padding: 0 10px; border-radius: 6px; border: 1px solid var(--control-line); background: transparent; color: var(--text-soft); font-size: 12px; }
  .docked { animation: rise-in 180ms var(--ease-arrive); }
</style>
