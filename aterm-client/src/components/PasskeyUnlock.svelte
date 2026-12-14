<script lang="ts">
  import EnrollCodeField from "./EnrollCodeField.svelte";
  import { enrollCodeComplete, formatEnrollCode } from "../lib/enroll-code";
  import { app } from "../lib/app.svelte";
  import { CAN_PASSKEY } from "../lib/build";
  import { passkeySupport } from "../lib/passkey";
  import { resumeNotice } from "../lib/resume";
  import { passkeyOffer } from "../lib/typing";
  import { deviceWords } from "../lib/device-words";

  // `always` is the host page, where enrollment stays reachable when nothing is locked.
  // `fallback` is under the account's button, so nothing here leads or opens itself.
  let { always = false, fallback = false }: { always?: boolean; fallback?: boolean } = $props();

  // The flag is reactive and the connection's feature list is not, so this reads the flag first and the channel only once it is set.
  const channel = $derived(app.passkeyAvailable ? app.connection?.passkey : undefined);
  const standing = $derived(app.typing.passkey);
  // Only the hosted page can run the ceremony. Sending a code from any other page would spend it for nothing.
  const offer = $derived(passkeyOffer(app.typing, { hosted: CAN_PASSKEY, channel: channel !== undefined, always, unsupported: passkeySupport() }));
  const hostName = $derived(app.hosts.find((host) => host.id === app.attachedHostId)?.label ?? "the host");

  let code = $state("");
  let busy = $state(false);
  let failure = $state("");

  async function run(task: () => Promise<void>): Promise<void> {
    busy = true;
    failure = "";
    try {
      await task();
      code = "";
    } catch (error) {
      failure = error instanceof Error ? error.message : String(error);
    } finally {
      busy = false;
    }
  }

  function enroll(event: SubmitEvent): void {
    event.preventDefault();
    if (enrollCodeComplete(code)) void run(() => channel!.enroll(formatEnrollCode(code)));
  }
</script>

{#snippet steps()}
  <p class="steps">Enter a code from <code>treehouse passkey enroll</code> for {hostName}.</p>
  <form class="row" onsubmit={enroll}>
    <EnrollCodeField id="enroll-code" bind:value={code} disabled={busy} />
    <button class="button primary" type="submit" disabled={busy || !enrollCodeComplete(code)}>{busy ? "Waiting for your device" : "Set up passkey"}</button>
  </form>
{/snippet}

{#if offer}
  <div class="unlock">
    {#if app.resume}
      <p class="steps" role="status">{resumeNotice(app.resume)}</p>
    {/if}
    {#if offer.blocked}<p class="steps">{offer.blocked}</p>{/if}
    {#if offer.unlock && app.resume !== "resuming"}
      <button class="button" class:primary={!fallback} type="button" disabled={busy} onclick={() => run(() => channel!.assert())}>
        {busy ? "Waiting for your device" : "Unlock with passkey"}
      </button>
      <p class="hint">Your device asks you to verify, with {deviceWords().verifies}.</p>
    {/if}
    {#if offer.enroll}
      {#if standing === "unenrolled" && !fallback}
        <p class="steps"><strong>No passkey is set up for this device yet.</strong></p>
      {/if}
      <details open={!fallback && offer.enrollOpen}>
        <summary>{fallback ? "Set up a passkey with a code instead" : standing === "unenrolled" ? "Set up a passkey with a code" : offer.unlock ? "No passkey yet? Set one up with a code" : "Set up a passkey with a code"}</summary>
        {@render steps()}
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
