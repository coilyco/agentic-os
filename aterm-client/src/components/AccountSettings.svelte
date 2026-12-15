<script lang="ts">
  import { tick } from "svelte";
  import { app, showSignIn, signOut, signOutEverywhere } from "../lib/app.svelte";
  import PasskeySettings from "./PasskeySettings.svelte";

  // The account's place in Settings, so sign-out is reachable from any screen and not only the host picker.
  let busy = $state(false);
  let asking = $state(false);
  let failed = $state(false);
  let everywhere = $state<HTMLButtonElement>();
  let cancel = $state<HTMLButtonElement>();

  async function ask(): Promise<void> {
    failed = false;
    asking = true;
    await tick();
    cancel?.focus();
  }

  async function keep(): Promise<void> {
    asking = false;
    await tick();
    everywhere?.focus();
  }

  async function leaveEverywhere(): Promise<void> {
    busy = true;
    failed = false;
    try {
      await signOutEverywhere();
      asking = false;
    } catch {
      failed = true;
      return;
    } finally {
      busy = false;
    }
    await toSignIn();
  }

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
        <button type="button" disabled={busy} onclick={leave}>{busy && !asking ? "Signing out" : "Sign out"}</button>
        <button type="button" bind:this={everywhere} disabled={busy || asking} onclick={ask}>Sign out everywhere</button>
      </div>
      {#if asking}
        <div class="confirm" role="group" aria-label="Sign out everywhere?">
          <p>This signs out every device on this account, this one included. Use it for a lost phone or computer. A device that is connected right now can stay connected for up to 10 minutes.</p>
          <div class="row">
            <button type="button" disabled={busy} onclick={leaveEverywhere}>{busy ? "Signing out" : "Yes, sign out everywhere"}</button>
            <button type="button" bind:this={cancel} disabled={busy} onclick={keep}>Cancel</button>
          </div>
          {#if failed}
            <p role="alert">Accounts did not do it, so your devices are still signed in. Check this device's connection, then try again.</p>
          {/if}
        </div>
      {/if}
      <p class="hint">Signing out ends the sign-in on this device, and your machines leave the host list until you sign in again. This device keeps its passkey and its key, so signing back in needs no new code.</p>
      <PasskeySettings />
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
  .confirm { display: flex; flex-direction: column; gap: 8px; padding: 10px 12px; border-radius: 10px; border: 1px solid var(--warn-line); background: var(--warn-fill); }
  .confirm p { margin: 0; font-size: 14px; line-height: 1.4; color: var(--warn-text); }
  .hint { margin: 0; color: var(--muted); font-size: 13px; }
</style>
