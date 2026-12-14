<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { backCloses } from "../lib/back.svelte";
  import { onMount } from "svelte";
  import { describe, stepped, turned, type MediaItem } from "../lib/media";
  import type { MediaChannel } from "../lib/protocol";
  import { formatSize } from "../lib/images";
  import { inApp } from "../lib/open-external";
  import { bridge } from "../lib/device-key";
  import { saveAvailable, saveInApp } from "../lib/save-file";
  import Vine from "./Vine.svelte";

  let {
    channel,
    items,
    startId,
    seat,
    label,
    onclose,
    onseen,
    docked = false,
    bare = false,
    onpopout,
    focus = null,
    sheet = false,
  }: {
    channel: MediaChannel;
    items: MediaItem[];
    startId?: string;
    seat: string;
    label?: string;
    onclose: () => void;
    onseen: () => void;
    /** In the side panel beside the seat rather than over it: no trap, and Pop out beside Close (COI-3895). */
    docked?: boolean;
    /** Docked with no footer: the file alone, for a glance above a question. */
    bare?: boolean;
    onpopout?: (id: string) => void;
    /** A seat asked for this item. Each new `n` brings it up. */
    focus?: { id: string; n: number } | null;
    /** Docked in a panel that covers the seat, so a tap around the file closes it as it does over the seat (COI-4718). */
    sheet?: boolean;
  } = $props();

  // svelte-ignore state_referenced_locally
  let at = $state(Math.max(0, startId ? items.findIndex((item) => item.id === startId) : items.length - 1));
  // Sitting on the newest, so a frame that arrives takes the view. Stepping back leaves it be.
  // svelte-ignore state_referenced_locally
  let following = $state(at === items.length - 1);
  const current = $derived(items[Math.min(at, items.length - 1)]);
  const total = $derived(items.length);

  $effect(() => {
    if (items.length === 0) {
      if (!docked) onclose();
    } else if (following) at = items.length - 1;
    else if (at >= items.length) at = items.length - 1;
  });

  let jumped = 0;
  $effect(() => {
    if (!focus || focus.n === jumped) return;
    const index = items.findIndex((item) => item.id === focus.id);
    if (index === -1) return;
    jumped = focus.n;
    at = index;
    // The seat asked about this one, so a frame shared after it does not take the view.
    following = false;
  });

  type Load = { url?: string; error?: string; bytes?: number };
  let loads = $state<Record<string, Load>>({});
  let turns = $state<Record<string, number>>({});
  let note = $state("");
  let root = $state<HTMLDivElement>();
  let closeButton = $state<HTMLButtonElement>();
  const urls: string[] = [];
  const asked = new Set<string>();
  const blobs = new Map<string, Blob>();
  let saving = $state(false);

  async function ensure(item: MediaItem): Promise<string | undefined> {
    const held = loads[item.id]?.url;
    if (held) return held;
    if (asked.has(item.id)) return undefined;
    asked.add(item.id);
    loads[item.id] = { bytes: 0 };
    try {
      const blob = await channel.read(item, (bytes) => (loads[item.id] = { bytes }));
      const url = URL.createObjectURL(blob);
      urls.push(url);
      blobs.set(item.id, blob);
      loads[item.id] = { url };
      return url;
    } catch (error) {
      loads[item.id] = { error: error instanceof Error ? error.message : "The host would not send that file." };
      return undefined;
    } finally {
      asked.delete(item.id);
    }
  }

  // A file the viewer cannot show waits for Download. An image or video loads as it comes up.
  $effect(() => {
    const item = current;
    if (item && item.kind !== "file" && !loads[item.id]) void ensure(item);
    if (item && at === items.length - 1) onseen();
  });

  function go(direction: 1 | -1): void {
    at = stepped(at, total, direction);
    following = at === total - 1;
    note = "";
  }

  async function save(item: MediaItem): Promise<void> {
    note = "";
    const url = await ensure(item);
    if (!url) return;
    const invoke = bridge();
    const blob = blobs.get(item.id);
    if (invoke && blob) {
      saving = true;
      const result = await saveInApp(blob, item.name, invoke, (done, all) => (note = `Saving ${item.name}, ${Math.round((done / all) * 100)}%.`));
      saving = false;
      note = result.message;
      return;
    }
    const link = document.createElement("a");
    link.href = url;
    link.download = item.name;
    document.body.append(link);
    link.click();
    link.remove();
    note = `Asked this device to save ${item.name}. If nothing was saved, its browser blocked the download.`;
  }

  function retry(item: MediaItem): void {
    delete loads[item.id];
    void ensure(item);
  }

  function key(event: KeyboardEvent): void {
    if (docked && event.key === "Tab") return;
    if (event.key === "Escape") {
      event.preventDefault();
      onclose();
    } else if (event.key === "ArrowLeft" && !(event.target instanceof HTMLVideoElement)) go(-1);
    else if (event.key === "ArrowRight" && !(event.target instanceof HTMLVideoElement)) go(1);
    else if (event.key === "Tab" && root) {
      const stops = [...root.querySelectorAll<HTMLElement>("button:not([disabled]), video[controls]")];
      if (stops.length === 0) return;
      const first = stops[0]!;
      const last = stops[stops.length - 1]!;
      if (event.shiftKey && document.activeElement === first) (event.preventDefault(), last.focus());
      else if (!event.shiftKey && document.activeElement === last) (event.preventDefault(), first.focus());
    }
  }

  // Over the seat, Escape closes even when a button that just disabled has dropped focus (COI-4718).
  function escape(event: KeyboardEvent): void {
    if (docked || event.key !== "Escape" || event.defaultPrevented) return;
    event.preventDefault();
    onclose();
  }

  onMount(() => {
    // Docked, the viewer comes up beside whatever Kai is doing, so it leaves her focus where it is.
    const before = docked ? null : (document.activeElement as HTMLElement | null);
    if (!docked) closeButton?.focus();
    return () => {
      for (const url of urls) URL.revokeObjectURL(url);
      before?.focus?.();
    };
  });

  // The app's WebView drops a download without a word (checked on Android), so inside the
  // app Download goes through the savefile plugin. An app without it says so instead.
  const inside = inApp();
  let appCanSave = $state(false);
  let probed = $state(!inside);
  const canSave = $derived(!inside || appCanSave);
  onMount(() => {
    if (inside) void saveAvailable().then((place) => ((appCanSave = place !== null), (probed = true)));
  });
  const load = $derived(current ? loads[current.id] : undefined);
  const turn = $derived(current ? (turns[current.id] ?? 0) : 0);
</script>

<svelte:window onkeydown={escape} />

{#if current}
  <!-- Docked, the arrows step while the viewer holds focus. Over the seat it is a dialog. -->
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="viewer" use:backCloses={(!docked || bare) && onclose} data-docked={docked} role={docked ? "region" : "dialog"} aria-modal={docked ? undefined : "true"} aria-label={label ?? `Shared by ${seat}`} tabindex="-1" bind:this={root} onkeydown={key}>
    <header>
      <SeamVine seed={spotSeed(15)} edge="bottom" sides="end" reach={12} />
      <div class="who">
        <strong>{current.name}</strong>
        <span>{describe(current)}{total > 1 ? `, ${at + 1} of ${total}` : ""}</span>
      </div>
      <div class="actions">
        {#if docked && onpopout}<button type="button" onclick={() => onpopout(current.id)} aria-label={`Pop out ${current.name}`} use:tip={`Pop out ${current.name}`}><Icon name="popout" /></button>{/if}
        <button type="button" class="close" bind:this={closeButton} onclick={onclose} aria-label={docked ? "Close preview" : "Close"} use:tip={docked ? "Close preview" : "Close"}><Icon name="close" /></button>
      </div>
    </header>
    <!-- Escape and Close are the keyboard's way out, so the stage's tap has no key of its own. -->
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="stage" data-turned={turn % 180 !== 0} onclick={(event) => (!docked || sheet) && event.target === event.currentTarget && onclose()}>
      {#if load?.error}
        <div class="card" role="alert">
          <p>{load.error}</p>
          <button type="button" onclick={() => retry(current)}>Try again</button>
        </div>
      {:else if current.kind === "image"}
        {#if load?.url}
          <img src={load.url} alt={current.name} style:--turn={`${turn}deg`} />
        {:else}
          <p class="status" role="status">Loading {current.name}{load?.bytes ? `, ${formatSize(load.bytes)} so far` : ""}.</p>
          <Vine seed={4115} shape="sprig" growing />
        {/if}
      {:else if current.kind === "video"}
        {#if load?.url}
          <!-- svelte-ignore a11y_media_has_caption -->
          <video src={load.url} controls playsinline preload="metadata"></video>
        {:else}
          <p class="status" role="status">Loading {current.name}{load?.bytes ? `, ${formatSize(load.bytes)} so far` : ""}.</p>
          <Vine seed={4115} shape="sprig" growing />
        {/if}
      {:else}
        <div class="card">
          <p><strong>{current.name}</strong></p>
          <p>{describe(current)}</p>
          <p>Treehouse cannot show this kind of file.{canSave ? " Download it to open it elsewhere." : ""}</p>
          {#if probed && !canSave}<p>This app cannot save files yet. Open Treehouse in a browser on this device to download it.</p>{/if}
        </div>
      {/if}
    </div>
    {#if !bare}
    <footer>
      <SeamVine seed={spotSeed(16)} edge="top" sides="start" reach={12} />
      <button type="button" onclick={() => go(-1)} disabled={at === 0} aria-label="Previous file" use:tip={"Previous file"}><Icon name="prev" /></button>
      {#if current.kind === "image"}
        <button type="button" onclick={() => (turns[current.id] = turned(turn))} aria-label="Rotate" use:tip={"Rotate"}><Icon name="rotate" /></button>
      {/if}
      {#if canSave}<button type="button" onclick={() => void save(current)} disabled={saving} aria-label="Download" use:tip={"Download"}><Icon name="download" /></button>{/if}
      <button type="button" onclick={() => go(1)} disabled={at === total - 1} aria-label="Next file" use:tip={"Next file"}><Icon name="next" /></button>
    </footer>
    <p class="note" role="status">{note}</p>
    {/if}
  </div>
{:else if docked}
  <p class="empty">Nothing from {seat} on this branch yet. What it shows with <code>treehouse show</code> comes up here.</p>
{/if}

<style>
  header button, footer button { display: inline-flex; align-items: center; justify-content: center; min-width: 44px; }
  .viewer { position: fixed; inset: 0; z-index: 60; display: flex; flex-direction: column; background: var(--backdrop); color: var(--text); padding-top: var(--top-clear); padding-bottom: var(--bottom-clear); }
  header { flex: none; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 12px; border-bottom: 1px solid var(--line); }
  .actions { flex: none; display: flex; gap: 6px; }
  .who { min-width: 0; display: flex; flex-direction: column; }
  .who strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 600 15px var(--font-body); }
  .who span { font: 400 13px var(--font-body); color: var(--muted); }
  .stage { flex: 1 1 auto; min-height: 0; container-type: size; display: grid; place-items: center; overflow: hidden; padding: 8px; }
  img { max-width: 100cqw; max-height: 100cqh; object-fit: contain; transform: rotate(var(--turn, 0deg)); }
  .stage[data-turned="true"] img { max-width: calc(100cqh - 16px); max-height: calc(100cqw - 16px); }
  video { max-width: 100cqw; max-height: 100cqh; }
  .card { max-width: 32rem; padding: 16px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); display: grid; gap: 8px; }
  .card p, .status { margin: 0; font: 400 15px/1.5 var(--font-body); color: var(--text-soft); overflow-wrap: anywhere; }
  footer { flex: none; display: flex; gap: 6px; padding: 8px 12px; border-top: 1px solid var(--line); }
  button { min-height: 44px; padding: 0 10px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--surface); color: var(--text); font: 600 14px var(--font-body); }
  footer button { flex: 1 1 0; min-width: 44px; padding: 0 6px; }
  button:disabled { opacity: 0.4; }
  button:focus-visible, video:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .viewer[data-docked="true"] { position: static; inset: auto; z-index: auto; flex: 1; min-height: 0; background: transparent; padding: 0; }
  .viewer[data-docked="true"] header, .viewer[data-docked="true"] footer { padding-left: 0; padding-right: 0; }
  .viewer[data-docked="true"] .stage { padding: 8px 0; }
  .viewer[data-docked="true"] .note { padding: 0 0 4px; min-height: 0; }
  .viewer[data-docked="true"]:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .empty { margin: 0; padding-top: 12px; font: 400 15px/1.5 var(--font-body); color: var(--text-soft); }
  .note { flex: none; margin: 0; min-height: 22px; padding: 0 12px 24px; font: 400 12px var(--font-body); color: var(--muted); }
  .viewer[data-docked="false"] { animation: swell-in 200ms var(--ease-arrive); }
</style>
