<script lang="ts">
  import { accountPathNow, app, cancelSignIn, signInThroughBrowser, unlockAgain, unlockThroughAccount } from "../lib/app.svelte";

  // A brokered connection starts locked and unlocks itself with the account. This is for the one that did not take.
  // A direct one has no unlock of the account's, so its button reopens the machine through it.
  const path = $derived(accountPathNow());
  const waiting = $derived(app.accounts.status === "signing-in");
  const show = $derived(app.brokered && !app.typing.allowed);
  const failed = $derived(!app.typing.allowed && (app.typing.reason === "unlock_refused" || app.typing.reason === "unlock_failed"));
</script>

{#if path.kind !== "none"}
  <div class="unlock">
    {#if path.kind === "reopen"}
      <button class="button primary" type="button" disabled={waiting} onclick={() => unlockThroughAccount()}>{waiting ? "Waiting for your sign-in" : "Unlock with your account"}</button>
      <p class="hint">Reopens {path.name} through your account. Your passkey is asked once at most.</p>
      {#if waiting}<button class="button" type="button" onclick={() => cancelSignIn()}>Cancel</button>{/if}
    {:else if path.kind === "offline"}
      <p class="hint">{path.name} is not connected to your account right now.</p>
    {:else}
      <p class="hint">{path.name} is not on your account.</p>
    {/if}
    {#if app.accounts.error}<p class="failure" role="alert">{app.accounts.error}</p>{/if}
  </div>
{:else if show && app.accounts.restored}
  <div class="unlock">
    <button class="button primary" type="button" onclick={() => signInThroughBrowser(true)}>Sign in to type</button>
    <p class="hint">You stayed signed in, so you can read. Typing needs your passkey once.</p>
  </div>
{:else if show && failed}
  <div class="unlock">
    <button class="button primary" type="button" onclick={() => unlockAgain()}>Unlock again</button>
    <p class="hint">This asks your account for a fresh unlock. After a few refusals it reconnects to start over.</p>
  </div>
{/if}

<style>
  .unlock { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; margin-top: 12px; }
  .hint { margin: 0; font-size: 13px; color: var(--muted); }
  .failure { margin: 0; color: var(--danger-text); }
</style>
