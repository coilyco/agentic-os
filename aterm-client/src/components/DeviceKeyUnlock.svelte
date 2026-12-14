<script lang="ts">
  import EnrollCodeField from "./EnrollCodeField.svelte";
  import { enrollCodeComplete, formatEnrollCode } from "../lib/enroll-code";
  import { onMount } from "svelte";
  import { app } from "../lib/app.svelte";
  import { DeviceKeyError, keyOffer, type KeyStatus } from "../lib/device-key";
  import { resumeNotice } from "../lib/resume";
  import { needsPasskey } from "../lib/typing";
  import { deviceWords } from "../lib/device-words";

  // `always` is the host page, where enrollment stays reachable when nothing is locked.
  // `fallback` is under the account's button, so nothing here leads or opens itself.
  let { always = false, fallback = false }: { always?: boolean; fallback?: boolean } = $props();

  const channel = $derived(app.connection?.deviceKey);
  const hostName = $derived(app.hosts.find((host) => host.id === app.attachedHostId)?.label ?? "the host");
  const locked = $derived(needsPasskey(app.typing));
  const words = deviceWords();

  let status = $state<KeyStatus | null>(null);
  // The host did not know this phone's key, so a prompt cannot help and the steps open.
  let unknown = $state(false);
  let code = $state("");
  let busy = $state(false);
  let failure = $state("");

  const offer = $derived(locked || always ? keyOffer(status, app.typing.deviceKey ?? null, unknown) : null);
  // The host page keeps the code field when nothing is locked, with nothing to unlock.
  const canUnlock = $derived(!!offer?.unlock && locked);
  const summary = $derived(fallback ? "Set up a key with a code instead" : canUnlock ? "No key yet? Set one up with a code" : status?.enrolled && !locked ? `Set this ${words.device}'s key up again with a code` : "Set up a key with a code");

  async function refresh(): Promise<void> {
    try {
      status = (await channel?.status()) ?? null;
    } catch (error) {
      failure = error instanceof Error ? error.message : String(error);
    }
  }
  onMount(() => void refresh());

  async function run(task: () => Promise<void>): Promise<void> {
    busy = true;
    failure = "";
    try {
      await task();
      code = "";
      unknown = false;
    } catch (error) {
      if (error instanceof DeviceKeyError && error.reason === "device_key_unknown") unknown = true;
      failure = error instanceof Error ? error.message : String(error);
    } finally {
      busy = false;
      await refresh();
    }
  }

  function enroll(event: SubmitEvent): void {
    event.preventDefault();
    if (enrollCodeComplete(code)) void run(() => channel!.enroll(formatEnrollCode(code)));
  }
</script>

{#if offer}
  <div class="unlock">
    {#if offer.blocked}<p class="steps">{offer.blocked}</p>{/if}
    {#if app.resume}
      <p class="steps" role="status">{resumeNotice(app.resume)}</p>
    {/if}
    {#if canUnlock && app.resume !== "resuming"}
      <button class="button" class:primary={!fallback} type="button" disabled={busy} onclick={() => run(() => channel!.assert())}>
        {busy ? `Waiting for ${words.waiting}` : `Unlock with ${words.biometric}`}
      </button>
      <p class="hint">{words.asks}</p>
    {/if}
    {#if offer.enroll}
      <details open={!fallback && offer.enrollOpen}>
        <summary>{summary}</summary>
        <p class="steps">Enter a code from <code>treehouse passkey enroll</code> for {hostName}.</p>
        <form class="row" onsubmit={enroll}>
          <EnrollCodeField id="key-code" bind:value={code} disabled={busy} />
          <button class="button primary" type="submit" disabled={busy || !enrollCodeComplete(code)}>{busy ? `Waiting for your ${words.device}` : "Set up key"}</button>
        </form>
      </details>
    {/if}
    {#if failure}
      <p class="failure" role="alert">{failure}</p>
    {/if}
  </div>
{/if}

<style>
  .unlock { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; margin-top: 12px; }
  .steps { margin: 0; color: var(--text-soft); }
  code { font-family: var(--font-mono); font-size: 0.92em; color: var(--text); }
  .hint { margin: 0; font-size: 13px; color: var(--muted); }
  details { align-self: stretch; }
  summary { min-height: 44px; display: flex; align-items: center; gap: 8px; cursor: pointer; color: var(--text-soft); }
  summary::before { content: "+"; width: 1em; font-family: var(--font-mono); color: var(--brand); }
  details[open] > summary::before { content: "\2212"; }
  .row { display: flex; gap: 10px; flex-wrap: wrap; align-self: stretch; }
  .row :global(input) { flex: 1 1 200px; min-width: 0; min-height: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: var(--terminal); color: var(--text); font-family: var(--font-mono); }
  .failure { margin: 0; color: var(--danger-text); }
  button:disabled { opacity: 0.6; cursor: progress; }
</style>
