<script lang="ts">
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { onMount, tick, untrack } from "svelte";
  import Terminal from "./Terminal.svelte";
  import { startsWithBang, TERMINAL_HINT, trackLine } from "../lib/bang";
  import { app, clearStaged, closeTerminal, colorOf, openTerminal, unlockTerminal } from "../lib/app.svelte";
  import { clearsLine } from "../lib/staged";
  import type { Session } from "../lib/protocol";
  import { exitText, paneState, paneText, shouldOpen, terminalFor } from "../lib/terminals";
  import { carriesFiles, dropOnShell } from "../lib/terminal-drop";
  import Vine from "./Vine.svelte";

  let { session, accent }: { session: Session; accent: string } = $props();

  const view = $derived(
    paneState({
      support: app.terminalSupport,
      loaded: app.terminalsLoaded,
      typing: app.typing,
      entry: terminalFor(app.terminals, session.id),
      opening: app.terminalOpening[session.id] === true,
      refusal: app.terminalRefusals[session.id],
      closed: app.terminalClosed.includes(session.id),
    }),
  );
  const text = $derived(paneText(view, session.identity));
  const watchOnly = $derived(app.typing.allowed ? null : app.typing.reason);

  // Choosing the Terminal tab is asking for a shell, so it opens one unless Kai closed it.
  $effect(() => {
    if (shouldOpen(view)) untrack(() => openTerminal(session.id));
  });

  // A command this seat staged, while its line is still on the shell's input.
  const staged = $derived(view.kind === "live" && app.staged[session.id]?.terminal === view.entry.id ? app.staged[session.id] : undefined);

  // The shell's input line from what is typed, for the "!" hint. A staged
  // command or a new shell puts a line there that typing did not, so it starts unknown.
  let line = $state<string | null>("");
  const lineOwner = $derived(view.kind === "live" ? `${view.entry.id}\n${staged?.body ?? ""}` : "");
  $effect(() => {
    line = lineOwner.endsWith("\n") || !lineOwner ? "" : null;
  });
  const bang = $derived(view.kind === "live" && line !== null && startsWithBang(line) ? TERMINAL_HINT : "");
  function typedIn(data: string): void {
    line = trackLine(line, data);
    if (clearsLine(data)) clearStaged(session.id);
  }

  let pane: HTMLDivElement;
  let primary = $state<HTMLButtonElement>();
  // Focus follows a button Kai pressed, never a tab she only arrived on.
  let focusShell = false;

  $effect(() => {
    if (view.kind === "live" && focusShell) {
      focusShell = false;
      void tick().then(focusTerminal);
    }
  });

  // A stage for the seat on screen brings this tab forward and puts the cursor in the shell.
  $effect(() => {
    const ask = app.stageFocus;
    if (ask?.seat !== session.id) return;
    untrack(() => {
      app.stageFocus = null;
      if (view.kind === "live") void tick().then(focusTerminal);
      else focusShell = true;
    });
  });

  // A file dropped on a live shell goes up and its path is typed, quoted, with no Enter.
  let dropping = $state(false);
  let dropNote = $state("");
  const takesDrop = (event: DragEvent): boolean => view.kind === "live" && carriesFiles(event);

  function dragOver(event: DragEvent): void {
    if (!takesDrop(event)) return;
    event.preventDefault();
    dropping = app.typing.allowed;
  }

  function dragLeave(event: DragEvent): void {
    if (!(event.currentTarget as Node).contains(event.relatedTarget as Node | null)) dropping = false;
  }

  function dropped(event: DragEvent): void {
    if (!takesDrop(event) || view.kind !== "live") return;
    event.preventDefault();
    dropping = false;
    const files = Array.from(event.dataTransfer?.files ?? []);
    if (!app.typing.allowed) dropNote = `This browser can watch the shell but not type into it (${app.typing.reason}).`;
    else if (app.connection) void dropOnShell(app.connection, view.entry.id, files, (words) => (dropNote = words));
  }

  function focusTerminal(): void {
    pane?.querySelector<HTMLTextAreaElement>("textarea")?.focus();
  }

  function reopen(): void {
    focusShell = true;
    openTerminal(session.id);
  }

  function dismiss(): void {
    closeTerminal(session.id);
    void tick().then(() => primary?.focus());
  }

  // The shell takes Tab and the arrows, so the keyboard needs a way out that it does not take.
  onMount(() => {
    const move = (event: KeyboardEvent) => {
      if (!event.ctrlKey || !event.altKey || (event.key !== "ArrowLeft" && event.key !== "ArrowRight")) return;
      event.preventDefault();
      event.stopPropagation();
      if (event.key === "ArrowLeft") document.getElementById("composer-input")?.focus();
      else focusTerminal();
    };
    window.addEventListener("keydown", move, true);
    return () => window.removeEventListener("keydown", move, true);
  });
</script>

<div class="pane" class:dropping bind:this={pane} role="presentation" ondragover={dragOver} ondragleave={dragLeave} ondrop={dropped}>
  {#if view.kind === "live" || view.kind === "exited"}
    <div class="bar">
      <SeamVine seed={spotSeed(14)} edge="bottom" sides="end" reach={4} />
      <!-- The label says where a ! line runs. A floating line covered a fresh prompt. -->
      {#if bang}<span class="name bang" aria-hidden="true">{bang}</span>{:else}<span class="name">Shell beside {session.identity}</span>{/if}
      <button type="button" class="button quiet" onclick={dismiss}>Close</button>
    </div>
    {#if staged}
      <section class="staged" aria-label={`A command ${session.identity} staged`}>
        <p class="who">{session.identity} staged this. Enter runs it, Ctrl+C clears it.</p>
        <code class="mono">{staged.body}</code>
        {#if staged.text}<p class="why">{staged.text}</p>{/if}
      </section>
    {/if}
    {#key view.entry.id}
      <Terminal connection={app.connection!} sessionId={view.entry.id} label={`shell beside ${session.identity}`} {accent} messages={[]} {colorOf} locked={!app.typing.allowed || view.kind === "exited"} ontype={typedIn} />
    {/key}
    <p class="hint mono"><SeamVine seed={spotSeed(13)} edge="top" sides="start" reach={10} />Ctrl+Alt+Left returns to {session.identity}</p>
    <p id={`bang-${session.id}`} class="visually-hidden" role="status">{bang}</p>
    <!-- Present from the first frame, since a status inserted at exit is not announced. -->
    <div role="status">
      {#if dropNote}
        <p class="note">{dropNote}</p>
      {/if}
      {#if watchOnly && view.kind === "live"}
        <p class="note">This browser can watch the shell but not type into it ({watchOnly}).</p>
      {:else if view.kind === "exited"}
        <div class="note">
          <span>{exitText(view.code)}</span>
          <button type="button" class="button primary" bind:this={primary} onclick={reopen}>Open a new terminal</button>
        </div>
      {/if}
    </div>
  {:else if text}
    <div class="th-empty" role={view.kind === "refused" ? "alert" : "status"} aria-busy={view.kind === "opening" || view.kind === "waiting"}>
      <h2 class="th-empty__title">{text.title}</h2>
      <p class="th-empty__body">{text.body}</p>
      {#if view.kind === "opening" || view.kind === "waiting"}<Vine seed={4113} shape="sprig" growing />{/if}
      {#if view.kind === "ready" || view.kind === "closed"}
        <button type="button" class="button primary" bind:this={primary} onclick={reopen}>Open terminal</button>
      {:else if view.kind === "refused" && app.terminalUnlock[session.id] && app.connection?.passkey}
        <button type="button" class="button primary" bind:this={primary} disabled={app.terminalUnlock[session.id] === "asking"} onclick={() => void unlockTerminal(session.id)}>Unlock with passkey</button>
        {#if app.terminalUnlockNote[session.id]}<p class="th-empty__body" role="alert">{app.terminalUnlockNote[session.id]}</p>{/if}
      {:else if view.kind === "refused"}
        <button type="button" class="button primary" bind:this={primary} onclick={reopen}>Try again</button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .pane { flex: 1; display: flex; flex-direction: column; min-height: 0; min-width: 0; }
  .pane.dropping { outline: 2px dashed var(--brand); outline-offset: -4px; }
  .bar { display: flex; align-items: center; justify-content: space-between; gap: 8px 12px; padding: 0 12px; border-bottom: 1px solid var(--line); }
  .name { font-family: var(--font-display); font-weight: 600; font-size: 14px; }
  .name.bang { font: 500 13px/1.3 var(--font-body); color: var(--text-soft); }
  .staged { display: flex; flex-direction: column; gap: 4px; padding: 8px 12px; border-bottom: 1px solid var(--warn-line); background: var(--warn-fill); }
  .staged .who { margin: 0; font-family: var(--font-display); font-weight: 600; font-size: 13px; color: var(--warn-text); }
  .staged code { font-size: 13px; color: var(--text); overflow-wrap: anywhere; white-space: pre-wrap; }
  .staged .why { margin: 0; font-size: 13px; color: var(--text-soft); }
  .hint { margin: 0; padding: 4px 12px; color: var(--muted); font-size: 11px; border-top: 1px solid var(--line); }
  /* A touch screen has no Ctrl to press. */
  @media (pointer: coarse) { .hint { display: none; } }
  .note { margin: 0; padding: 6px 12px; display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; border-top: 1px solid var(--warn); background: var(--warn-fill); color: var(--warn-text); font-size: 13px; }
  .pane :global(.term-frame) { min-height: 200px; }
  .pane > :global(*) { animation: fade-in 150ms var(--ease-arrive); }
</style>
