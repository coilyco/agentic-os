<script lang="ts">
  import { chooseCrashReports, crashReports, loadCrashReports } from "../lib/crash-reports.svelte";
  import { openAtLogin } from "../lib/open-at-login.svelte";

  void loadCrashReports();
</script>

<!-- One question at a time. Neither answer is styled as the chosen one. -->
{#if crashReports.ask && !openAtLogin.ask}
  <section class="ask" aria-labelledby="crash-reports-title">
    <h2 id="crash-reports-title">Send crash reports?</h2>
    <p>When Treehouse crashes or hits an error, it can send what went wrong to its developers, without host names, sign-in codes or your user folder name. You can change this in Settings.</p>
    <div class="row">
      <button class="button" type="button" onclick={() => chooseCrashReports(true)}>Send crash reports</button>
      <button class="button" type="button" onclick={() => chooseCrashReports(false)}>Don't send</button>
    </div>
  </section>
{/if}

<style>
  .ask { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; margin: 12px 16px 0; padding: 14px 16px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
  h2 { margin: 0; font-family: var(--font-display); font-size: 17px; font-weight: 600; }
  p { margin: 0; color: var(--text-soft); font-size: 15px; }
  .row { display: flex; flex-wrap: wrap; gap: 10px; }
</style>
