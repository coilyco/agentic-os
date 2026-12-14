<script lang="ts">
  import { tick } from "svelte";
  import Icon from "./Icon.svelte";
  import Markdown from "./Markdown.svelte";
  import When from "./When.svelte";
  import { backCloses } from "../lib/back.svelte";
  import { openLink } from "../lib/link-notice.svelte";
  import { AGENTS_FILE, asMarkdown, SeatFileRefused, type SeatFile, type SeatFileChannel, type SeatRepo } from "../lib/seat-files";
  import { linkTarget } from "../lib/terminal-extras";
  import { tip } from "../lib/tip";

  // Nothing is kept: every open asks the host again, so what shows is the file as it is now.
  let { channel, sessionId, identity, host, unlocked }: { channel: SeatFileChannel; sessionId: string; identity: string; host: string; unlocked: boolean } = $props();

  let repos = $state<SeatRepo[] | null>(null);
  let wanted = $state<{ repo: string; path: string } | null>(null);
  let file = $state<SeatFile | null>(null);
  let failure = $state<{ words: string; locked: boolean } | null>(null);
  let heading = $state<HTMLHeadingElement>();
  let root = $state<HTMLDivElement>();
  // The answer to an ask that has been replaced is dropped.
  let asked = 0;

  const failed = (error: unknown) => ({ words: error instanceof Error ? error.message : "The host did not answer.", locked: error instanceof SeatFileRefused && error.reason === "passkey_required" });

  async function load(): Promise<void> {
    const mine = ++asked;
    failure = null;
    repos = null;
    try {
      const listed = await channel.list(sessionId);
      if (mine !== asked) return;
      repos = listed;
      // With one checkout there is nothing to pick, so its AGENTS.md opens.
      const only = listed.length === 1 && listed[0]!.files.some((each) => each.path === AGENTS_FILE) ? listed[0] : undefined;
      if (only) await show(only.repo, AGENTS_FILE);
    } catch (error) {
      if (mine === asked) failure = failed(error);
    }
  }

  async function show(repo: string, path: string): Promise<void> {
    const mine = ++asked;
    wanted = { repo, path };
    file = null;
    failure = null;
    await tick();
    heading?.focus();
    try {
      const read = await channel.read(sessionId, repo, path);
      if (mine === asked) file = read;
    } catch (error) {
      if (mine === asked) failure = failed(error);
    }
  }

  async function back(): Promise<void> {
    const from = wanted;
    asked++;
    wanted = null;
    file = null;
    failure = null;
    await tick();
    const buttons = [...(root?.querySelectorAll<HTMLElement>("[data-file]") ?? [])];
    const row = buttons.find((each) => each.dataset.file === `${from?.repo}/${from?.path}`);
    row?.closest("details")?.setAttribute("open", "");
    row?.focus();
  }

  const again = () => (wanted ? show(wanted.repo, wanted.path) : load());

  function follow(href: string): void {
    const target = linkTarget(href);
    if (target) void openLink(target);
  }

  $effect(() => {
    void load();
    return () => void asked++;
  });

  // An unlock made elsewhere answers a refusal for want of one.
  $effect(() => {
    if (unlocked && failure?.locked) void again();
  });

  const others = (repo: SeatRepo) => repo.files.filter((each) => each.path !== AGENTS_FILE);
  const othersLabel = (repo: SeatRepo) => {
    const rest = others(repo);
    return rest.length === 1 ? rest[0]!.path : `${rest.length} more files`;
  };
</script>

{#snippet problem()}
  {#if failure}
    <div class="problem" role="alert">
      <p>{failure.words}</p>
      <button type="button" class="button quiet" onclick={() => void again()}>Try again</button>
    </div>
  {/if}
{/snippet}

<div class="docs" bind:this={root}>
  {#if wanted}
    <div class="reading" use:backCloses={() => void back()}>
      <header>
        <button type="button" class="icon-button" aria-label="Back to the files" use:tip={"Back"} onclick={() => void back()}><Icon name="back" /></button>
        <div class="name">
          <h3 tabindex="-1" bind:this={heading}>{wanted.path}</h3>
          <p class="where">{host} // {wanted.repo}{file?.branch ? ` // ${file.branch}` : ""}</p>
        </div>
        <button type="button" class="icon-button" aria-label="Read it again" use:tip={"Read it again"} onclick={() => void again()}><Icon name="rotate" /></button>
      </header>
      {#if failure}
        {@render problem()}
      {:else if !file}
        <p class="note" role="status">Reading {wanted.path}</p>
      {:else}
        {#if file.updatedAt !== undefined}<p class="note">Changed <When at={file.updatedAt} /></p>{/if}
        {#if file.redacted}<p class="note" role="status">The host blanked what looked like a token.</p>{/if}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="text" tabindex="0" role="region" aria-label={`Text of ${file.path}`}>
          {#if file.text}<Markdown source={asMarkdown(file.text)} onlink={follow} />{:else}<p class="note">This file is empty.</p>{/if}
        </div>
      {/if}
    </div>
  {:else if failure}
    {@render problem()}
  {:else if !repos}
    <p class="note" role="status">Looking for {identity}'s files</p>
  {:else if repos.length === 0}
    <p class="note">{identity} has no AGENTS.md, README.md or docs in a checkout on {host}.</p>
    <button type="button" class="button quiet" onclick={() => void load()}>Look again</button>
  {:else}
    <p class="note">{identity}'s checkouts on {host}</p>
    <ul>
      {#each repos as repo (repo.repo)}
        <li>
          <h3>{repo.repo}{#if repo.branch}<span class="branch">{repo.branch}</span>{/if}</h3>
          {#if repo.files.some((each) => each.path === AGENTS_FILE)}
            <button type="button" class="file first" data-file={`${repo.repo}/${AGENTS_FILE}`} aria-label={`${AGENTS_FILE} in ${repo.repo}`} onclick={() => void show(repo.repo, AGENTS_FILE)}><Icon name="files" />{AGENTS_FILE}</button>
          {/if}
          {#if others(repo).length}
            <details open={repos.length === 1}>
              <summary>{othersLabel(repo)}<span class="said"> in {repo.repo}</span></summary>
              {#each others(repo) as each (each.path)}
                <button type="button" class="file" data-file={`${repo.repo}/${each.path}`} onclick={() => void show(repo.repo, each.path)}>{each.path}</button>
              {/each}
            </details>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .docs { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
  .reading { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
  header { display: flex; align-items: flex-start; gap: 8px; }
  .name { flex: 1; min-width: 0; }
  h3 { margin: 0; font: 600 15px/1.35 var(--font-display); overflow-wrap: anywhere; }
  h3:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .where { margin: 2px 0 0; font: 400 12px/1.4 var(--font-mono); color: var(--muted); overflow-wrap: anywhere; }
  .note { margin: 0; font: 400 13px/1.5 var(--font-body); color: var(--text-soft); }
  .text { min-width: 0; }
  .text:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .problem { display: flex; flex-direction: column; align-items: flex-start; gap: 8px; }
  .problem p { margin: 0; font: 400 15px/1.5 var(--font-body); }
  ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; gap: 14px; }
  li { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .branch { margin-left: 8px; font: 400 12px var(--font-mono); color: var(--muted); }
  .file { min-height: 44px; width: 100%; display: flex; align-items: center; gap: 8px; padding: 0 10px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--text); font: 13px var(--font-mono); text-align: left; overflow-wrap: anywhere; }
  .file:not(.first) { margin-top: 4px; color: var(--text-soft); }
  .file:hover { border-color: var(--control-line); }
  .file:focus-visible, summary:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  summary { min-height: 44px; display: flex; align-items: center; font: 400 13px var(--font-body); color: var(--text-soft); cursor: pointer; }
  summary::before { content: "+"; width: 16px; font-family: var(--font-mono); }
  details[open] summary::before { content: "-"; }
  .said { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
