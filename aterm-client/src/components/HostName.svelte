<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  // A machine's name at accounts, the same on every device (COI-3970, references/host-name.md).
  import { tick } from "svelte";
  import { app, renameHost } from "../lib/app.svelte";
  import { HOST_NAME_MAX } from "../lib/host-name";
  import type { Host } from "../lib/protocol";

  let { host }: { host: Host } = $props();

  let editing = $state(false);
  let draft = $state("");
  let saving = $state(false);
  let failure = $state("");
  let field: HTMLInputElement | undefined = $state();
  let opener: HTMLButtonElement | undefined = $state();

  async function open(): Promise<void> {
    draft = host.label;
    failure = "";
    editing = true;
    await tick();
    field?.select();
  }

  async function close(): Promise<void> {
    editing = false;
    await tick();
    opener?.focus();
  }

  async function save(event: SubmitEvent): Promise<void> {
    event.preventDefault();
    const before = host.label;
    const name = draft.trim();
    saving = true;
    failure = "";
    const refused = await renameHost(host, name);
    saving = false;
    if (refused) {
      // The field goes back to the name accounts still holds, with the reason beside it.
      failure = refused;
      draft = before;
      await tick();
      field?.select();
      return;
    }
    if (name !== before) app.notice = `Renamed ${before} to ${name}. Your other devices show the new name within half a minute.`;
    await close();
  }

  function keys(event: KeyboardEvent): void {
    if (event.key !== "Escape" || saving) return;
    event.preventDefault();
    void close();
  }
</script>

{#if editing}
  <form class="rename" use:backCloses={() => !saving && void close()} onsubmit={save}>
    <label for="host-name">Name for this machine</label>
    <div class="row">
      <input
        id="host-name"
        bind:this={field}
        bind:value={draft}
        maxlength={HOST_NAME_MAX * 2}
        autocomplete="off"
        spellcheck="false"
        disabled={saving}
        aria-invalid={failure ? "true" : undefined}
        aria-describedby="host-name-hint"
        onkeydown={keys}
      />
      <button class="button primary" type="submit" disabled={saving || !draft.trim()}>{saving ? "Saving" : "Save name"}</button>
      <button class="button" type="button" disabled={saving} onclick={() => close()}>Cancel</button>
    </div>
    <p id="host-name-hint" class="hint" class:error={failure} role={failure ? "alert" : undefined}>
      {failure ? `Not renamed. ${failure}` : `Up to ${HOST_NAME_MAX} characters. Every device signed in to your account shows this name.`}
    </p>
  </form>
{:else}
  <button class="button primary rename-open" type="button" bind:this={opener} onclick={() => open()} aria-label={`Rename ${host.label}`}>Rename</button>
{/if}

<style>
  .rename { display: flex; flex-direction: column; gap: 8px; }
  label { font-weight: 600; }
  .row { display: flex; gap: 10px; flex-wrap: wrap; }
  .row input { flex: 1 1 220px; min-width: 0; min-height: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: var(--terminal); color: var(--text); font: inherit; }
  .hint { margin: 0; font-size: 13px; color: var(--muted); }
  .hint.error { color: var(--danger-text); }
  .rename-open { align-self: flex-start; }
  button:disabled { opacity: 0.6; cursor: progress; }
  .rename { animation: fade-in 150ms var(--ease-arrive); }
</style>
