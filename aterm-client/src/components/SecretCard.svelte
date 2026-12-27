<script lang="ts">
  import Icon from "./Icon.svelte";
  import { answerSecret, app, cancelSecret } from "../lib/app.svelte";
  import type { SecretAsk } from "../lib/protocol";

  // A seat asked for a secret. The value goes to the daemon and on to SSM, and is kept nowhere
  // else: this field is cleared on send, and the seat is never told what was typed (COI-5710).
  let { secret }: { secret: SecretAsk } = $props();
  let value = $state("");
  const refusal = $derived(app.secretNotice[secret.id] ?? "");

  function save(event: SubmitEvent): void {
    event.preventDefault();
    if (!value) return;
    answerSecret(secret.id, value);
    value = "";
  }
</script>

<section class="card" aria-label={`Secret for ${secret.from}`}>
  <div class="head">
    <p class="who">{secret.from} asks for a secret</p>
    <button type="button" class="icon-button" aria-label={`Dismiss the secret form from ${secret.from}`} onclick={() => cancelSecret(secret.id)}><Icon name="close" /></button>
  </div>
  <p class="path">Stored at <code>{secret.path}</code>. {secret.from} never sees what you type.</p>
  {#if secret.note}<p class="note">{secret.note}</p>{/if}
  <form onsubmit={save}>
    <input type="password" name="secret" aria-label={`Secret for ${secret.path}`} autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" bind:value />
    <button type="submit" class="button" disabled={!value}>Save</button>
  </form>
  {#if refusal}<p class="refusal" role="alert">{refusal}</p>{/if}
</section>

<style>
  .card { display: flex; flex-direction: column; gap: 12px; padding: 16px; border-radius: 12px; border: 1px solid var(--brand); background: var(--surface); color: var(--text); font-family: var(--font-display); animation: edge-in 220ms var(--ease-arrive); }
  p { margin: 0; }
  .head { display: flex; align-items: center; gap: 8px; }
  .who { flex: 1; min-width: 0; font: 600 18px/1.25 var(--font-display); overflow-wrap: anywhere; }
  .path, .note { font: 400 15px/1.5 var(--font-body); overflow-wrap: anywhere; }
  code { font-family: var(--font-mono, monospace); }
  form { display: flex; gap: 8px; align-items: center; }
  input { flex: 1; min-width: 0; min-height: 44px; box-sizing: border-box; padding: 0 12px; font: 400 16px/1.2 var(--font-body); border-radius: 8px; border: 1px solid var(--line); background: var(--field, var(--surface)); color: var(--text); }
  .refusal { color: var(--danger, #b3261e); font: 400 14px/1.4 var(--font-body); }
</style>
