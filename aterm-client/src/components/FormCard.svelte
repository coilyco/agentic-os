<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { FORM_KEYS, type ScreenForm } from "../lib/screen-form";

  let { form, identity, onkey, locked = false, lockedLabel = "Read only" }: {
    form: ScreenForm;
    identity: string;
    /** One key for the seat's form. The form moves, and the next screen read redraws the card. */
    onkey: (key: string) => void;
    locked?: boolean;
    lockedLabel?: string;
  } = $props();
  let screenEl = $state<HTMLPreElement>();
  // The cursor row holds the answer, so it stays in view however long the form is.
  $effect(() => {
    void form.rows;
    screenEl?.querySelector(".cursor")?.scrollIntoView?.({ block: "nearest" });
  });
</script>

<section class="card" aria-labelledby="form-heading" data-menu="form">
  <div class="body">
    <p class="asker"><span>{identity}{#if locked}<span class="chip">{lockedLabel}</span>{/if}</span></p>
    <h2 id="form-heading" class="th-heading th-heading--sm">{form.title}</h2>
    <pre class="screen" aria-live="polite" bind:this={screenEl}>{#each form.rows as row, at (at)}<span class="row" class:cursor={row.trimStart().startsWith("❯")}>{row || " "}</span>{/each}</pre>
  </div>
  <div class="actions">
    <button class="button square" type="button" disabled={locked} aria-label="Move up" use:tip={"Move up"} onclick={() => onkey(FORM_KEYS.up)}><Icon name="up" /></button>
    <button class="button square" type="button" disabled={locked} aria-label="Move down" use:tip={"Move down"} onclick={() => onkey(FORM_KEYS.down)}><Icon name="down" /></button>
    {#if form.sideways}
      <button class="button" type="button" disabled={locked} aria-label="Move left" onclick={() => onkey(FORM_KEYS.left)}>Left</button>
      <button class="button" type="button" disabled={locked} aria-label="Move right" onclick={() => onkey(FORM_KEYS.right)}>Right</button>
    {/if}
    {#if form.tab}<button class="button" type="button" disabled={locked} onclick={() => onkey(FORM_KEYS.tab)}>Tab</button>{/if}
    <button class="button primary" type="button" disabled={locked} onclick={() => onkey(FORM_KEYS.enter)}>Select</button>
    <button class="button" type="button" disabled={locked} onclick={() => onkey(FORM_KEYS.esc)}>Cancel</button>
  </div>
</section>

<style>
  .card { margin: 0 12px; border-radius: 12px; border: 1px solid var(--brand); background: var(--raised); display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
  .body { flex: 1 1 auto; min-height: 0; overflow-y: auto; padding: 16px 16px 12px; display: flex; flex-direction: column; gap: 12px; }
  .asker { margin: 0; font-size: 12px; letter-spacing: 0.08em; text-transform: uppercase; color: var(--brand); }
  .chip { margin-left: 10px; padding: 2px 8px; border-radius: 999px; border: 1px solid var(--chip-line); color: var(--text-soft); text-transform: none; letter-spacing: 0; }
  .screen { margin: 0; display: flex; flex-direction: column; font: 13px/1.45 var(--font-mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .row.cursor { font-weight: 700; color: var(--brand); }
  .actions { flex: none; display: flex; flex-wrap: wrap; gap: 8px; padding: 0 16px 16px; }
  .actions .primary { flex: 1 1 auto; }
  button:disabled { opacity: 0.5; cursor: default; }
  .card { animation: lift-in 200ms var(--ease-arrive); }
</style>
