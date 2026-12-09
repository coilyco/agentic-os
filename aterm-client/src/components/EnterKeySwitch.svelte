<script lang="ts">
  import { enterSends, setEnterSends } from "../lib/enter-sends.svelte";

  // A desktop keeps Enter to send, so only a touch screen has anything to choose.
  const shown = typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;
</script>

{#if shown}
  <section class="enter" aria-labelledby="enter-label">
    <label class="switch">
      <input type="checkbox" role="switch" checked={enterSends.on} aria-describedby="enter-hint" onchange={(event) => setEnterSends(event.currentTarget.checked)} />
      <span class="track" aria-hidden="true"></span>
      <span id="enter-label" class="name">Return key sends</span>
    </label>
    <p id="enter-hint" class="hint">The keyboard's return key sends the message instead of starting a new line. The Send button still works.</p>
  </section>
{/if}

<style>
  .switch { position: relative; min-height: 44px; display: flex; align-items: center; gap: 12px; padding: 0 10px; border-radius: 8px; cursor: pointer; }
  .switch:hover { background: var(--hover); }
  input { position: absolute; opacity: 0; inset: 0; width: 100%; height: 100%; margin: 0; cursor: pointer; }
  .track { position: relative; flex: none; width: 36px; height: 20px; border-radius: 10px; border: 2px solid var(--control-line); background: transparent; }
  .track::after { content: ""; position: absolute; top: 2px; left: 2px; width: 12px; height: 12px; border-radius: 6px; background: var(--muted); transition: transform 120ms; }
  input:checked + .track { background: var(--brand); border-color: var(--brand); }
  input:checked + .track::after { transform: translateX(16px); background: var(--brand-ink); }
  input:focus-visible + .track { outline: 2px solid var(--brand); outline-offset: 3px; }
  .name { font-size: 14px; color: var(--text-soft); }
  .hint { margin: 0 10px 4px; font-size: 12px; color: var(--muted); }
</style>
