<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { backCloses } from "../lib/back.svelte";
  import type { ISearchOptions, SearchAddon } from "@xterm/addon-search";
  import { onMount } from "svelte";
  import { findColours, resolveColour } from "../lib/brand";
  import { findCountText } from "../lib/terminal-extras";

  let { search, initial = "", onclose }: { search: SearchAddon; initial?: string; onclose: () => void } = $props();

  // Hex only, since xterm paints these itself, so they come from the accent token.
  const options: ISearchOptions = {
    caseSensitive: false,
    decorations: findColours(resolveColour("var(--treehouse)"), resolveColour("var(--ground)")),
  };
  // svelte-ignore state_referenced_locally
  let query = $state(initial);
  let results = $state({ resultIndex: -1, resultCount: 0 });
  let input: HTMLInputElement;

  onMount(() => {
    const listening = search.onDidChangeResults((next) => (results = next));
    input.focus();
    input.select();
    if (query) search.findNext(query, { ...options, incremental: true });
    return () => {
      listening.dispose();
      search.clearDecorations();
    };
  });

  function change(): void {
    if (query) return void search.findNext(query, { ...options, incremental: true });
    search.clearDecorations();
    results = { resultIndex: -1, resultCount: 0 };
  }

  function step(back: boolean): void {
    if (!query) return;
    if (back) search.findPrevious(query, options);
    else search.findNext(query, options);
  }

  function keys(event: KeyboardEvent): void {
    if (event.key === "Enter") {
      event.preventDefault();
      step(event.shiftKey);
    } else if (event.key === "Escape") {
      event.preventDefault();
      onclose();
    }
  }
</script>

<div class="find" role="search" use:backCloses={onclose}>
  <input class="th-input" bind:this={input} bind:value={query} type="text" aria-label="Find in output" placeholder="Find in output" autocomplete="off" spellcheck="false" oninput={change} onkeydown={keys} />
  <span class="count" role="status">{findCountText(query, results)}</span>
  <button type="button" class="icon-button" aria-label="Previous match" use:tip={"Previous match"} onclick={() => step(true)}><Icon name="up" /></button>
  <button type="button" class="icon-button" aria-label="Next match" use:tip={"Next match"} onclick={() => step(false)}><Icon name="down" /></button>
  <button type="button" class="icon-button" aria-label="Close find" use:tip={"Close find"} onclick={onclose}><Icon name="close" /></button>
</div>

<style>
  .find { position: absolute; z-index: 4; top: 12px; right: 28px; display: flex; align-items: center; gap: 6px; padding: 6px; border-radius: 12px; border: 1px solid var(--control-line); background: var(--surface); }
  input { width: 200px; }
  .count { min-width: 56px; font-size: 13px; color: var(--muted); text-align: center; white-space: nowrap; }
  @media (max-width: 720px) {
    .find { right: 12px; left: 12px; }
    input { flex: 1; width: auto; min-width: 0; }
  }
</style>
