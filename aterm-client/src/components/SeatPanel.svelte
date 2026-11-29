<script lang="ts">
  import ReloadSeat from "./ReloadSeat.svelte";
  import { reloadable } from "../lib/app.svelte";
  import type { Session } from "../lib/protocol";
  import { CHOICES } from "../lib/seat-view";
  import { viewChoice } from "../lib/view-choice.svelte";

  // The Seat tab: the settings that belong to this one seat, moved out of the header so it names the seat and little else.
  let { session, onfind, findChord }: { session: Session; onfind: () => void; findChord: string } = $props();
  const id = $props.id();
  const current = $derived(viewChoice.current);

  // Arrows move between the five as a radio group does.
  function key(event: KeyboardEvent): void {
    const step = event.key === "ArrowDown" || event.key === "ArrowRight" ? 1 : event.key === "ArrowUp" || event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const radios = [...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('[role="radio"]:not(:disabled)')];
    const next = radios[(radios.indexOf(document.activeElement as HTMLButtonElement) + step + radios.length) % radios.length];
    next?.focus();
    next?.click();
  }
</script>

<div class="seat">
  <section aria-labelledby={`${id}-view`}>
    <h2 id={`${id}-view`}>View</h2>
    {#if current}
      {#if !viewChoice.levels}<p class="quiet">This host sends no transcript, so only the screen views are open.</p>{/if}
      <!-- svelte-ignore a11y_interactive_supports_focus -->
      <div class="choices" role="radiogroup" aria-labelledby={`${id}-view`} onkeydown={key}>
        {#each CHOICES as each (each.choice)}
          {@const off = !viewChoice.levels && !each.choice.startsWith("raw")}
          <button type="button" role="radio" aria-checked={current === each.choice} disabled={off} tabindex={current === each.choice ? 0 : -1} onclick={() => viewChoice.pick?.(each.choice)}>
            <span class="name">{each.label}</span>
            {#if !off}<span class="detail">{each.detail}</span>{/if}
          </button>
        {/each}
      </div>
    {/if}
  </section>

  <section aria-labelledby={`${id}-find`}>
    <h2 id={`${id}-find`}>Find</h2>
    <button type="button" class="row" onclick={onfind}>
      <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="1.6" /><path d="M10.5 10.5L14 14" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
      <span>Find in output</span>
      <kbd>{findChord}</kbd>
    </button>
  </section>

  <section aria-labelledby={`${id}-connectors`}>
    <h2 id={`${id}-connectors`}>Connectors</h2>
    {#if !reloadable(session)}<p class="quiet">Reload connectors shows here when {session.identity} is idle.</p>{/if}
    <ReloadSeat {session} />
  </section>
</div>

<style>
  .seat { display: flex; flex-direction: column; gap: 20px; }
  section { display: flex; flex-direction: column; gap: 8px; }
  h2 { margin: 0; font: 600 13px var(--font-body); letter-spacing: 0.04em; text-transform: uppercase; color: var(--muted); }
  .choices { display: flex; flex-direction: column; gap: 6px; }
  [role="radio"] { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; min-height: 44px; padding: 8px 12px; border: 1px solid var(--control-line); border-radius: 10px; background: transparent; color: var(--text); text-align: left; }
  [role="radio"][aria-checked="true"] { border-color: var(--brand); background: color-mix(in srgb, var(--brand) 22%, var(--surface)); }
  [role="radio"]:disabled { opacity: 0.55; cursor: not-allowed; }
  .name { font: 600 15px var(--font-body); }
  .detail { font-size: 13px; color: var(--muted); }
  .row { display: flex; align-items: center; gap: 10px; min-height: 44px; padding: 0 12px; border: 1px solid var(--control-line); border-radius: 10px; background: transparent; color: var(--text); font: 600 14px var(--font-body); text-align: left; }
  .row span { flex: 1; }
  kbd { font: 500 12px var(--font-mono, monospace); color: var(--muted); }
  [role="radio"]:hover, .row:hover { border-color: var(--brand); }
  [role="radio"]:focus-visible, .row:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .quiet { margin: 0; font-size: 13px; color: var(--muted); }
</style>
