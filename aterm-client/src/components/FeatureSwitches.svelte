<script lang="ts">
  import { FEATURES, featureOn, setFeature } from "../lib/features.svelte";
</script>

<section class="features" aria-labelledby="features-label">
  <h2 id="features-label">Features</h2>
  <p class="hint lead">Each one is off until you turn it on, and while it is off nothing of it shows in a seat. New features land here, off.</p>
  <div class="switches">
    {#each FEATURES as each (each.id)}
      <label class="switch">
        <input type="checkbox" role="switch" checked={featureOn(each.id)} aria-describedby={`feature-${each.id}-hint`} onchange={(event) => setFeature(each.id, event.currentTarget.checked)} />
        <span class="track" aria-hidden="true"></span>
        <span class="name">{each.name}</span>
      </label>
      <p id={`feature-${each.id}-hint`} class="hint">{each.hint}</p>
    {/each}
  </div>
</section>

<style>
  h2 { margin: 0 0 6px; font: 600 12px var(--font-body); letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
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
  .lead { margin-bottom: 8px; }
</style>
