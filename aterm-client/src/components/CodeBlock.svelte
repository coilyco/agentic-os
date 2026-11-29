<script lang="ts">
  import { onDestroy } from "svelte";

  let { text }: { text: string } = $props();

  let shown = $state<"" | "done" | "selected">("");
  let code = $state<HTMLElement | undefined>();
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function copy(): Promise<void> {
    clearTimeout(timer);
    try {
      await navigator.clipboard.writeText(text);
      shown = "done";
    } catch {
      // Only a secure page may write the clipboard, so the block is left selected for a manual copy.
      const range = document.createRange();
      if (code) range.selectNodeContents(code);
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
      shown = "selected";
    }
    timer = setTimeout(() => (shown = ""), 2500);
  }

  onDestroy(() => clearTimeout(timer));
</script>

<div class="code">
  <button type="button" class="copy" onclick={() => void copy()}>{shown === "done" ? "Copied" : shown === "selected" ? "Selected" : "Copy"}</button>
  <p class="visually-hidden" role="status">{shown === "done" ? "Copied the code block." : shown === "selected" ? "This page cannot write the clipboard. The code is selected, so copy it by hand." : ""}</p>
  <pre><code bind:this={code}>{text}</code></pre>
</div>

<style>
  /* The button sits in a strip above the code, so it never covers a line at any width. */
  .code { position: relative; margin: 0 0 0.7em; border-radius: 8px; border: 1px solid var(--line); background: var(--surface); }
  pre { margin: 0; padding: 36px 12px 10px; overflow-x: auto; font: 13px/1.45 var(--font-mono); }
  code { padding: 0; border: 0; background: none; font: inherit; overflow-wrap: normal; }
  .copy {
    position: absolute; top: 4px; right: 4px; min-width: 64px; height: 28px; padding: 0 10px;
    border: 1px solid var(--control-line); border-radius: 6px; background: var(--raised); color: var(--muted);
    font: 500 12px var(--font-body); cursor: pointer;
  }
  /* A finger gets a 44px target without the strip growing. */
  .copy::before { content: ""; position: absolute; inset: -8px -4px; }
  .copy:hover, .copy:focus-visible { color: var(--text-soft); border-color: var(--brand); }
</style>
