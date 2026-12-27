<script lang="ts">
  import { openAtLogin, setOpenAtLogin } from "../lib/open-at-login.svelte";

  // The box follows what Windows holds, so a refused change flips it back.
  async function change(box: HTMLInputElement): Promise<void> {
    await setOpenAtLogin(box.checked);
    box.checked = openAtLogin.on;
  }
</script>

{#if openAtLogin.available}
  <section aria-labelledby="open-at-login-label">
    <label class="switch">
      <input type="checkbox" role="switch" checked={openAtLogin.on} aria-describedby="open-at-login-hint" onchange={(event) => change(event.currentTarget)} />
      <span class="track" aria-hidden="true"></span>
      <span id="open-at-login-label" class="name">Open at sign-in</span>
    </label>
    <p id="open-at-login-hint" class="hint">Treehouse starts when you sign in to Windows.{openAtLogin.failed ? " Windows did not save that change." : ""}</p>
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
