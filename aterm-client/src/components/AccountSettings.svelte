<script lang="ts">
  import { tick } from "svelte";
  import { app, showSignIn, signOut } from "../lib/app.svelte";

  // The account's place in Settings, so sign-out is reachable from any screen and not only the host picker.
  let busy = $state(false);

  async function toSignIn(): Promise<void> {
    showSignIn();
    await tick();
    document.querySelector<HTMLElement>("#account-title ~ button.primary")?.focus();
  }

  async function leave(): Promise<void> {
    busy = true;
    try {
      await signOut();
    } finally {
      busy = false;
    }
    await toSignIn();
  }
</script>

{#if app.accounts.configured}
  <section class="group" aria-labelledby="account-settings-label">
    <h2 id="account-settings-label">Account</h2>
    {#if app.accounts.status === "signed-in"}
      <p class="who">Signed in as <strong>{app.accounts.name}</strong>.</p>
      <div class="row">
        <button type="button" disabled={busy} onclick={leave}>{busy ? "Signing out" : "Sign out"}</button>
      </div>
      <p class="hint">Signing out ends the sign-in on this device, and your machines leave the host list until you sign in again. This device keeps its passkey and its key, so signing back in needs no new code.</p>
    {:else}
      <p class="who">Not signed in.</p>
      <div class="row">
        <button type="button" disabled={app.accounts.status === "signing-in"} onclick={toSignIn}>Sign in</button>
      </div>
    {/if}
  </section>
{/if}

<style>
  .group { display: flex; flex-direction: column; gap: 8px; }
  h2 { margin: 0 0 6px; font: 600 12px var(--font-body); letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  .who { margin: 0; color: var(--text); font-size: 15px; overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .row button { min-height: 44px; min-width: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 14px var(--font-body); }
  .row button:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  button:disabled { opacity: 0.5; cursor: progress; }
  .hint { margin: 0; color: var(--muted); font-size: 13px; }
</style>
