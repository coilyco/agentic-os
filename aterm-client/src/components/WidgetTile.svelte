<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { tick } from "svelte";
  import { openExternal } from "../lib/open-external";
  import { drawWidget, widgetStatus, type Widget } from "../lib/widgets";

  // One widget. Every word in it was written or fetched by someone else, so all of it is text.
  let { widget, from = "", now, onremove, onpin }: { widget: Widget; from?: string; now: number; onremove?: () => void; onpin?: () => Promise<boolean> } = $props();

  const blocks = $derived(drawWidget(widget));
  const status = $derived(widgetStatus(widget, now));
  const site = $derived(widget.link ? new URL(widget.link).hostname : "");
  const heading = $derived(`widget-${widget.id}`);
  let asking = $state(false);
  let openFailed = $state("");
  let pinFailed = $state(false);

  async function pin(): Promise<void> {
    pinFailed = !(await onpin!());
  }
  let keep = $state<HTMLButtonElement>();
  let remove = $state<HTMLButtonElement>();

  async function ask(): Promise<void> {
    asking = true;
    await tick();
    keep?.focus();
  }

  async function cancel(): Promise<void> {
    asking = false;
    await tick();
    remove?.focus();
  }

  async function open(): Promise<void> {
    openFailed = "";
    const opened = await openExternal(widget.link!);
    if (!opened.ok) openFailed = opened.message;
  }
</script>

<article class="tile" aria-labelledby={heading} data-tone={status.tone}>
  <div class="head">
    <h3 id={heading}><UtcText text={widget.title} /></h3>
    {#if onremove && !asking}
      <button type="button" class="tool" bind:this={remove} aria-label={`Remove widget ${widget.title}`} onclick={ask}>Remove</button>
    {/if}
  </div>

  {#if asking}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div class="ask" role="group" aria-label={`Remove widget ${widget.title}?`} onkeydown={(event) => event.key === "Escape" && cancel()}>
      <p>Remove this widget from every device?</p>
      <button type="button" class="button" bind:this={keep} onclick={cancel}>Keep it</button>
      <button type="button" class="button gone" onclick={() => onremove?.()}>Remove it</button>
    </div>
  {:else}
    {#each blocks as block}
      {#if block.type === "stat"}
        <p class="stat"><span class="label">{block.label}</span> <span class="value"><UtcText text={String(block.value)} /></span></p>
      {:else if block.type === "text"}
        <p class="text"><UtcText text={block.text} /></p>
      {:else if block.type === "rows"}
        {#if block.rows.length}
          <ul>
            {#each block.rows as row}
              <li><span class="title"><UtcText text={row.title} /></span> {#if row.detail}<span class="detail"><UtcText text={row.detail} /></span>{/if}</li>
            {/each}
          </ul>
          {#if block.more}<p class="more">+{block.more} more</p>{/if}
        {:else}
          <p class="more">Nothing to list</p>
        {/if}
      {:else}
        <div class="progress">
          <p><span class="label">{block.label}</span> <span>{block.value} of {block.of}</span></p>
          {#if block.fraction !== null}
            <div class="track" role="progressbar" aria-label={block.label || widget.title} aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(block.fraction * 100)} aria-valuetext={`${block.value} of ${block.of}`}>
              <div class="fill" style:width={`${block.fraction * 100}%`}></div>
            </div>
          {/if}
        </div>
      {/if}
    {/each}
  {/if}

  <div class="foot">
    <p class="status">{status.words}{#if from}<span class="from">{` // from ${from}`}</span>{/if}</p>
    {#if widget.link}<button type="button" class="tool link" onclick={open}>Open {site}</button>{/if}
    {#if onpin && !asking}<button type="button" class="tool link" onclick={pin}>Add to home screen</button>{/if}
  </div>
  {#if pinFailed}<p class="failed" role="alert">Android did not add it. Touch and hold your home screen, then pick Widgets.</p>{/if}
  {#if openFailed}<p class="failed" role="alert">{openFailed}</p>{/if}
</article>

<style>
  .tile { min-width: 0; display: flex; flex-direction: column; gap: 8px; padding: 6px 12px 10px; border: 1px solid var(--line); border-radius: 10px; background: var(--terminal); overflow-wrap: anywhere; }
  p, ul { margin: 0; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 44px; }
  h3 { margin: 0; min-width: 0; font-size: 15px; font-weight: 600; }
  .tool { flex: none; min-height: 44px; min-width: 44px; padding: 0 8px; border: 1px solid transparent; border-radius: 8px; background: transparent; color: var(--muted); font: inherit; font-size: 13px; }
  .tool:hover { border-color: var(--control-line); color: var(--text); }
  button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .ask { display: flex; flex-wrap: wrap; gap: 8px; }
  .ask p { flex-basis: 100%; font-size: 14px; }
  .gone { border-color: var(--danger-line); color: var(--danger-text); }
  .stat { display: flex; flex-direction: column; }
  .label, .more { font-size: 13px; color: var(--muted); }
  .value { font-family: var(--font-display); font-size: 32px; font-weight: 600; line-height: 1.15; }
  .text { font-size: 14px; color: var(--text-soft); }
  ul { padding: 0; list-style: none; display: flex; flex-direction: column; gap: 4px; }
  li { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; font-size: 14px; }
  .title { min-width: 0; }
  .detail { flex: none; max-width: 45%; font-size: 13px; color: var(--muted); text-align: right; }
  .progress { display: flex; flex-direction: column; gap: 4px; }
  .progress p { display: flex; justify-content: space-between; gap: 8px; font-size: 14px; }
  .track { height: 8px; border-radius: 4px; background: var(--track); overflow: hidden; }
  .fill { height: 100%; background: var(--brand); }
  .foot { margin-top: auto; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 8px; }
  .status { min-height: 24px; font-size: 12px; color: var(--muted); }
  .tile[data-tone="warn"] .status { color: var(--warn-text); }
  .link { flex: 0 1 auto; margin-left: -8px; color: var(--brand); text-align: left; overflow-wrap: anywhere; }
  .failed { font-size: 13px; color: var(--danger-text); }
</style>
