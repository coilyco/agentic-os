<script lang="ts">
  import { untrack } from "svelte";
    import { app } from "../lib/app.svelte";
  import { pushUnavailable } from "../lib/push";
  import { appPush, appPushShown, registerOnSignIn } from "../lib/push.svelte";
  import { browserSubscribed, hostPush, pushHosts, readAllHostPush, readHostPush, subscribeHost, testHostPush, unsubscribeHost } from "../lib/push-hosts.svelte";
  import { brokerWords, reaches, testReachedNothing, testWords, webPushWords } from "../lib/push-words";
  import PushSwitch from "./PushSwitch.svelte";

  const inApp = appPushShown();
  const hosts = $derived(pushHosts());

  // Each host that answers is read once it is listed, and again when the list of them changes.
  $effect(() => {
    void hosts.map((host) => host.id).join(" ");
    untrack(() => void readAllHostPush());
  });
</script>

<section class="group" aria-labelledby="notifications-label">
  <h2 id="notifications-label">Notifications</h2>
  <p class="hint">Why a host does or does not reach you, and a test push through each. The phone app is reached through the broker, and only while it has no window open on that host.</p>

  {#if inApp || app.webPush}
    <div class="device" role="group" aria-labelledby="device-label">
      <h3 id="device-label">This device</h3>
      <PushSwitch />
      {#if inApp && appPush.on}
        <button type="button" class="button" disabled={appPush.busy} onclick={() => void registerOnSignIn()}>Register this device again</button>
      {/if}
    </div>
  {/if}

  <h3 id="hosts-push-label">Hosts</h3>
  {#if hosts.length === 0}
    <p class="hint" role="status">No host is answering now, so there is nothing to read.</p>
  {:else}
    <ul class="hosts" aria-labelledby="hosts-push-label">
      {#each hosts as host (host.id)}
        {@const row = hostPush[host.id]}
        {@const status = row?.status}
        <li>
          <div class="head">
            <span class="label">{host.label}</span>
            {#if status}
              <span class="verdict" class:bad={!reaches(status)}>{reaches(status) ? "Can send" : "Cannot send"}</span>
            {/if}
          </div>
          {#if !row || row.phase === "idle" || row.phase === "reading"}
            <p class="hint" role="status">Reading...</p>
          {:else if row.phase === "failed"}
            <p class="blocked" role="status">{row.message}</p>
          {:else if status}
            <p class="line">{webPushWords(status, Date.now())}</p>
            <p class="line">{brokerWords(status.broker)}</p>
            {#if !inApp && status.webPush}
              <p class="line">{browserSubscribed(host) ? "This browser is subscribed to this host." : "This browser is not subscribed to this host."}</p>
            {/if}
            <p class="hint">Question text in pushes is {status.questionText ? "on" : "off"} for this host. It is kept in the Treehouse config, not here.</p>
          {/if}
          <div class="actions">
            <button type="button" class="button" disabled={row?.busy !== ""} aria-busy={row?.busy === "test"} onclick={() => void testHostPush(host)}>{row?.busy === "test" ? "Sending..." : `Send test push from ${host.label}`}</button>
            {#if !inApp && status?.webPush && !host.brokered}
              <button type="button" class="button" disabled={row?.busy !== "" || pushUnavailable() !== null} onclick={() => void subscribeHost(host)}>{browserSubscribed(host) ? "Subscribe this browser again" : "Subscribe this browser"}</button>
              {#if browserSubscribed(host)}
                <button type="button" class="button" disabled={row?.busy !== ""} onclick={() => void unsubscribeHost(host)}>Unsubscribe this browser</button>
              {/if}
            {/if}
            <button type="button" class="button" disabled={row?.phase === "reading"} onclick={() => void readHostPush(host)}>Check again</button>
          </div>
          {#if !inApp && status?.webPush && !host.brokered && pushUnavailable()}
            <p class="hint">{pushUnavailable()}</p>
          {/if}
          {#if row?.test}
            <p class={testReachedNothing(row.test) ? "blocked" : "line"} role="status">{testWords(row.test)}{testReachedNothing(row.test) ? " Nothing took it, so check the lines above." : ""}</p>
          {:else if row?.action}
            <p class={row.actionFailed ? "blocked" : "line"} role={row.actionFailed ? "alert" : "status"}>{row.action}</p>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .group { display: flex; flex-direction: column; gap: 8px; }
  h2 { margin: 0 0 6px; font: 600 12px var(--font-body); letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  h3 { margin: 6px 0 2px; font: 600 14px var(--font-body); color: var(--text-soft); }
  .hint, .line, .blocked { margin: 0; font-size: 13px; }
  .hint { color: var(--muted); }
  .line { color: var(--text-soft); }
  .blocked { color: var(--warn-text); }
  .blocked::before { content: "! "; font-weight: 700; color: var(--warn); }
  .device { display: flex; flex-direction: column; align-items: flex-start; gap: 4px; padding: 8px 0; border-top: 1px solid var(--line); }
  .hosts { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; flex-direction: column; gap: 6px; padding: 16px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .label { font-weight: 600; overflow-wrap: anywhere; }
  /* The word carries the verdict, the colour only backs it. */
  .verdict { font: 600 12px var(--font-body); padding: 2px 8px; border-radius: 999px; border: 1px solid var(--brand); color: var(--text); }
  .verdict.bad { border-color: var(--warn); color: var(--warn-text); }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
</style>
