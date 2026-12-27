<script lang="ts">
  import { CODE_SHAPE, caretAfter, formatEnrollCode } from "../lib/enroll-code";

  // The code field for both unlock screens. It shows what is typed as `treehouse passkey enroll` printed it.
  let { id, value = $bindable(""), disabled = false }: { id: string; value?: string; disabled?: boolean } = $props();

  function reshape(event: Event & { currentTarget: HTMLInputElement }): void {
    const field = event.currentTarget;
    const raw = field.value;
    const next = formatEnrollCode(raw);
    const caret = caretAfter(raw.slice(0, field.selectionStart ?? raw.length), next);
    value = next;
    field.value = next;
    field.setSelectionRange(caret, caret);
  }
</script>

<label for={id} class="visually-hidden">Enrollment code</label>
<input
  class="th-input"
  {id}
  {value}
  oninput={reshape}
  placeholder={CODE_SHAPE}
  aria-describedby={`${id}-hint`}
  autocomplete="one-time-code"
  autocapitalize="none"
  autocorrect="off"
  spellcheck="false"
  enterkeyhint="go"
  {disabled}
/>
<p id={`${id}-hint`} class="code-hint">Eight letters and digits. Capitals and the dash are fine either way.</p>

<style>
  .code-hint { flex-basis: 100%; order: 3; margin: 0; color: var(--text-soft); font-size: 13px; }
</style>
