<script lang="ts">
  import { appPush, appPushBlocked, appPushShown, push, pushBlocked, setAppPush, setPush } from "../lib/push.svelte";
  import { app } from "../lib/app.svelte";

  // In the app the switch registers the phone's push token with the broker. In a browser it
  // is Web Push through the daemon, which the browser decides: no worker, an insecure page.
  const inApp = appPushShown();
  const state = $derived(inApp ? appPush : push);
  const blocked = $derived(inApp ? appPushBlocked() : pushBlocked());

  async function flip(event: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const box = event.currentTarget;
    await (inApp ? setAppPush(box.checked) : setPush(box.checked));
    // A refusal leaves the switch where it was, and the box has already moved.
    box.checked = state.on;
  }
</script>

{#if inApp || app.webPush}
  <label class="switch">
    <input type="checkbox" role="switch" checked={state.on} disabled={(blocked !== null && !(inApp && state.on)) || state.busy} aria-busy={state.busy} aria-describedby="alerts-push-hint alerts-push-note" onchange={flip} />
    <span class="track" aria-hidden="true"></span>
    <span class="name">Notify when closed</span>
  </label>
  <p id="alerts-push-hint" class="hint">A notification on this device when a seat starts waiting on you, even with the app closed.</p>
  <p id="alerts-push-note" class={state.failed || blocked ? "blocked" : "hint"} role={state.failed ? "alert" : "status"}>
    {#if state.busy}{state.on ? "Turning off" : "Turning on"}...{:else if state.message}{state.message}{:else if blocked}{blocked}{/if}
  </p>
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
  .hint, .blocked { margin: 0 10px 4px; font-size: 12px; color: var(--muted); }
  .blocked { color: var(--warn-text); }
  .blocked::before { content: "! "; font-weight: 700; color: var(--warn); }
  /* A live region is kept in the page so a message is announced when it arrives, and takes no room while empty. */
  #alerts-push-note:empty { margin: 0; }
  #alerts-push-note:empty::before { content: none; }
</style>
