<script lang="ts">
  import { declineOpenAtLogin, loadOpenAtLogin, openAtLogin, setOpenAtLogin } from "../lib/open-at-login.svelte";

  void loadOpenAtLogin();
</script>

{#if openAtLogin.ask}
  <section class="ask" aria-labelledby="open-at-login-title">
    <h2 id="open-at-login-title">Open Treehouse when you sign in to Windows?</h2>
    <p>It then comes back on its own after a restart. You can change this in Settings.</p>
    <div class="row">
      <button class="button primary" type="button" onclick={() => setOpenAtLogin(true)}>Open at sign-in</button>
      <button class="button" type="button" onclick={declineOpenAtLogin}>Not now</button>
    </div>
    <p class="failed" role="status">{openAtLogin.failed ? "Windows did not save that. Try again from Settings." : ""}</p>
  </section>
{/if}

<style>
  .ask { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; margin: 12px 16px 0; padding: 14px 16px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
  h2 { margin: 0; font-family: var(--font-display); font-size: 17px; font-weight: 600; }
  p { margin: 0; color: var(--text-soft); font-size: 15px; }
  .row { display: flex; flex-wrap: wrap; gap: 10px; }
  .failed { color: var(--muted); font-size: 14px; }
  .failed:empty { display: none; }
</style>
