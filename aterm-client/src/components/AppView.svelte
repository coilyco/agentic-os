<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { backCloses } from "../lib/back.svelte";
  import { onDestroy, onMount } from "svelte";
  import { app } from "../lib/app.svelte";
  import { theme } from "../lib/theme.svelte";
  import { openLink } from "../lib/link-notice.svelte";
  import { PostMessageTransport } from "@modelcontextprotocol/ext-apps/app-bridge";
  import { resultText, AppBridgeHandshakeBuffer, viewDocument, type DisplayMode, type HostContext, type View } from "../lib/mcp-apps";

  let { view }: { view: View } = $props();

  /** A view that has not asked to start by now is not going to. */
  const START_MS = 8000;
  const MIN_HEIGHT = 120;
  const MAX_INLINE_HEIGHT = 640;

  let frame: HTMLIFrameElement | undefined = $state();
  let height = $state(240);
  let fullscreen = $state(false);
  let silent = $state(false);
  let showText = $state(false);
  let bridge: AppBridgeHandshakeBuffer | undefined;
  let startTimer: ReturnType<typeof setTimeout> | undefined;
  let stopWatching: (() => void) | undefined;
  // A view re-sent with its result carries the same html, so srcdoc does not change and the view does not reload.
  const doc = $derived(viewDocument(view.html, view.csp));

  /** Inline the view sizes itself, so only its width is ours to say. Full screen fixes both. */
  function dimensions(): HostContext["containerDimensions"] {
    const width = frame?.clientWidth ?? 360;
    if (fullscreen) return { height: frame?.clientHeight ?? window.innerHeight, width };
    return { maxHeight: MAX_INLINE_HEIGHT, width };
  }

  function setMode(mode: DisplayMode): DisplayMode {
    fullscreen = mode === "fullscreen";
    bridge?.updateContext({ displayMode: mode, containerDimensions: dimensions() });
    return mode;
  }

  onMount(() => {
    bridge = new AppBridgeHandshakeBuffer(
      {
        callTool: (name, args) => app.connection?.views?.call(view.id, "tools/call", { name, arguments: args }) ?? Promise.reject(new Error("This host no longer forwards view calls.")),
        readResource: (uri) => app.connection?.views?.call(view.id, "resources/read", { uri }) ?? Promise.reject(new Error("This host no longer forwards view calls.")),
        openLink: (url) => void openLink(url),
        resize: (next) => (height = Math.max(MIN_HEIGHT, Math.ceil(next))),
        displayMode: setMode,
        started: () => (silent = false),
      },
      {
        theme: theme.resolved,
        displayMode: "inline",
        availableDisplayModes: ["inline", "fullscreen"],
        platform: matchMedia("(pointer: coarse)").matches ? "mobile" : "web",
        locale: navigator.language,
        timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        containerDimensions: dimensions(),
      },
    );
    // A sandboxed view has an opaque origin, so its window is how it is known.
    const win = frame?.contentWindow;
    if (win) void bridge.connect(new PostMessageTransport(win, win));
    sync();
    // Rotating, resizing and full screen move the frame, and the view lays out from it.
    const resized = frame && new ResizeObserver(() => bridge?.updateContext({ containerDimensions: dimensions() }));
    if (frame) resized?.observe(frame);
    stopWatching = () => resized?.disconnect();
    startTimer = setTimeout(() => {
      if (!bridge?.started) silent = true;
    }, START_MS);
  });

  function sync(): void {
    const { toolInput, toolResult, cancelled } = view;
    if (!bridge) return;
    // Views come from app state, whose proxies cannot be structured-cloned into a postMessage.
    bridge.setInput($state.snapshot(toolInput));
    if (toolResult) bridge.setResult($state.snapshot(toolResult));
    else if (cancelled !== undefined) bridge.cancel(cancelled);
  }

  $effect(sync);

  // Settings can flip the theme while a view is open.
  $effect(() => {
    bridge?.updateContext({ theme: theme.resolved });
  });

  onDestroy(() => {
    clearTimeout(startTimer);
    stopWatching?.();
    void bridge?.close();
  });

  async function close(): Promise<void> {
    await bridge?.teardown();
    app.connection?.views?.close(view.id);
    delete app.views[view.id];
  }

  function onKey(event: KeyboardEvent): void {
    if (fullscreen && event.key === "Escape") setMode("inline");
  }
</script>

<svelte:window onkeydown={onKey} />

<article class="view" use:backCloses={fullscreen && (() => setMode("inline"))} class:fullscreen class:bordered={view.prefersBorder !== false} aria-label={`${view.tool} view`}>
  <header>
    <span class="tool mono">{view.tool}</span>
    <span class="server">{view.server}</span>
    <div class="actions">
      <button type="button" class="button" aria-pressed={showText} onclick={() => (showText = !showText)}>Text</button>
      <button type="button" class="button" onclick={() => setMode(fullscreen ? "inline" : "fullscreen")}>{fullscreen ? "Exit full screen" : "Full screen"}</button>
      <button type="button" class="icon-button outlined" aria-label={`Close the ${view.tool} view`} use:tip={`Close the ${view.tool} view`} onclick={close}><Icon name="close" /></button>
    </div>
  </header>

  {#if view.cancelled !== undefined && !view.toolResult}
    <p class="strip warn" role="status">The call was cancelled{view.cancelled ? `: ${view.cancelled}` : "."}</p>
  {:else if view.toolResult?.isError}
    <p class="strip danger" role="status">The tool reported an error. The view shows what it could.</p>
  {:else if !view.toolResult}
    <p class="strip" role="status">Waiting on the tool's result.</p>
  {/if}
  {#if silent}
    <p class="strip danger" role="alert">The view didn't start. The tool's text answer is below.</p>
  {/if}

  <iframe
    bind:this={frame}
    title={`${view.tool} from ${view.server}`}
    sandbox="allow-scripts"
    srcdoc={doc}
    style:height={fullscreen ? undefined : `${Math.min(height, MAX_INLINE_HEIGHT)}px`}
    hidden={silent}
  ></iframe>

  {#if showText || silent}
    <pre class="text">{resultText(view.toolResult)}</pre>
  {/if}
</article>

<style>
  .view { display: flex; flex-direction: column; border-radius: 10px; background: var(--surface); overflow: hidden; }
  .view.bordered { border: 1px solid var(--line); }
  .view.fullscreen { position: fixed; inset: 0; z-index: 20; border-radius: 0; padding-top: var(--top-clear); }
  header { display: flex; align-items: center; gap: 6px 10px; flex-wrap: wrap; padding: 8px 10px; border-bottom: 1px solid var(--line); }
  .tool { font-size: 13px; color: var(--text); overflow-wrap: anywhere; }
  .server { font-size: 12px; color: var(--muted); }
  .actions { margin-left: auto; display: flex; gap: 6px; }
  .button[aria-pressed="true"] { border-color: var(--brand); color: var(--brand); }
  .strip { margin: 0; padding: 8px 10px; font-size: 13px; color: var(--muted); border-bottom: 1px solid var(--line); }
  .strip.warn { color: var(--warn-text); background: var(--warn-fill); }
  .strip.danger { color: var(--danger-text); background: var(--danger-fill); }
  iframe { display: block; width: 100%; border: 0; background: var(--terminal); }
  iframe[hidden] { display: none; }
  .fullscreen iframe { flex: 1; }
  .text { margin: 0; padding: 10px; max-height: 240px; overflow: auto; white-space: pre-wrap; font-family: var(--font-mono); font-size: 12px; color: var(--text-soft); border-top: 1px solid var(--line); }
  .view.fullscreen { animation: swell-in 200ms var(--ease-arrive); }
</style>
