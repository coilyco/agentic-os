<script lang="ts">
  import { app, reconnecting, retryNow, showHost } from "../lib/app.svelte";
  import { secondsUntil } from "../lib/backoff";
  import Vine from "./Vine.svelte";

  const link = $derived(app.link);
  const label = $derived(app.hosts.find((host) => host.id === app.attachedHostId)?.label ?? "The host");
  const shown = $derived(link.state !== "live" || app.newerBuild);
  // Five lost dials is about half a minute, long enough that launchd is not simply reviving it.
  const STILL_SILENT = 5;
  // Two lost dials is a restart that is taking its time, so the check is offered from there.
  const WHY_AFTER = 2;

  let now = $state(Date.now());
  $effect(() => {
    if (!reconnecting()) return;
    now = Date.now();
    const tick = setInterval(() => (now = Date.now()), 500);
    return () => clearInterval(tick);
  });
  const wait = $derived(link.state === "reconnecting" && link.retryAt !== null ? secondsUntil(link.retryAt, now) : null);
</script>

<!-- The status is on the page before it has words, since a status inserted with its text is not announced. -->
<div class="link" class:shown data-state={link.state}>
  <p class="line" role="status">
    {#if link.state === "reconnecting"}
      <strong>{label} is reconnecting.</strong>
      <span class="extra">It stopped answering, and your seats stay as they were until it is back.{#if link.attempt >= STILL_SILENT} Still no answer. The connection check says which hop broke.{/if}</span>
    {:else if link.state === "resting"}
      <strong>{label} stopped answering.</strong>
      <span class="extra">This page tried for an hour and has stopped. It tries again as soon as you open it, or press Retry now.</span>
    {:else if link.state === "restored"}
      <strong>{label} is back.</strong> <span class="extra">Your seats are live again.</span>
    {/if}
    {#if app.newerBuild}
      A newer Treehouse is ready. <span class="extra">Reload to use it.</span>
    {/if}
  </p>
  {#if link.state === "resting"}
    <button class="button" type="button" onclick={retryNow}>Retry now</button>
    <button class="button" type="button" onclick={showHost}>Check connection</button>
  {/if}
  {#if link.state === "reconnecting"}
    <span class="count mono" aria-hidden="true">{wait === null ? "Trying now" : `Next try in ${wait} s`}</span>
    <button class="button" type="button" onclick={retryNow} disabled={wait === null}>Retry now</button>
    {#if link.attempt >= WHY_AFTER}<button class="button" type="button" onclick={showHost}>Check connection</button>{/if}
  {/if}
  {#if app.newerBuild}
    <button class="button primary" type="button" onclick={() => location.reload()}>Reload</button>
  {/if}
  {#if link.state === "reconnecting" || link.state === "resting"}
    <!-- Grows while it dials, and stands still once it has stopped trying. -->
    <span class="rule"><Vine seed={4104} shape="rule" sides="start" growing={link.state === "reconnecting"} /></span>
  {/if}
</div>

<style>
  .link { flex: none; position: relative; display: flex; align-items: center; gap: 8px 14px; flex-wrap: wrap; }
  .link.shown { padding: 10px clamp(16px, 4vw, 48px); border-bottom: 1px solid var(--line); background: var(--surface); }
  .link[data-state="reconnecting"], .link[data-state="resting"] { border-bottom-color: var(--warn); background: var(--warn-fill); }
  .line { margin: 0; flex: 1 1 260px; font-size: 15px; }
  .link[data-state="reconnecting"] strong, .link[data-state="resting"] strong { color: var(--warn-text); }
  .rule { position: absolute; left: 0; right: 0; bottom: 0; }
  .count { font-size: 13px; color: var(--muted); }
  .button { min-height: 44px; }
  .button:disabled { opacity: 0.5; cursor: default; }
  /* A phone has no height to spare above the sheet, so the bar is one row. The words stay announced. */
  @media (max-width: 720px) {
    .link.shown { padding: 8px 16px; }
    .line { flex-basis: 150px; }
    .extra { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    .count { display: none; }
  }
  .link.shown > :global(*) { animation: fade-in 180ms var(--ease-arrive); }
</style>
