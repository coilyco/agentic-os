<script lang="ts">
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { backCloses } from "../lib/back.svelte";
  import { onMount, tick } from "svelte";
  import { pinnedLine, replyAge, replyKey } from "../lib/last-reply";
  import { parseLine } from "../lib/markdown";
  import { openExternal } from "../lib/open-external";
  import type { HostConnection, Session } from "../lib/protocol";
  import InlineText from "./InlineText.svelte";
  import Markdown from "./Markdown.svelte";
  import ReadAloudButton from "./ReadAloudButton.svelte";
  import { speakable } from "../lib/read-aloud";
  import Vine from "./Vine.svelte";

  let { session, connection, hidden = false }: { session: Session; connection: HostConnection; hidden?: boolean } = $props();

  const line = $derived(pinnedLine(session.lastReply));
  let now = $state(Date.now());
  const age = $derived(replyAge(session.lastReplyAt, now));

  let open = $state(false);
  // The whole text, by the reply it belongs to, so a reopen does not ask again.
  let held = $state<{ key: string; text: string; truncated: boolean } | undefined>();
  let failed = $state(false);
  let linkNote = $state("");
  let pin = $state<HTMLButtonElement>();
  let close = $state<HTMLButtonElement>();

  const key = $derived(replyKey(session.id, session.lastReplyAt, line));
  const whole = $derived(held?.key === key ? held : undefined);

  onMount(() => {
    const tickAge = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(tickAge);
  });

  async function show(): Promise<void> {
    open = true;
    failed = false;
    await tick();
    close?.focus();
    const channel = connection.lastReplies;
    if (!channel || whole) return;
    const asked = key;
    try {
      const reply = await channel.fetch(session.id);
      if (reply.text) held = { key: asked, text: reply.text, truncated: reply.truncated };
      else failed = true;
    } catch {
      failed = true;
    }
  }

  async function follow(href: string): Promise<void> {
    const opened = await openExternal(href);
    linkNote = opened.ok ? "" : opened.message;
  }

  async function hide(): Promise<void> {
    open = false;
    linkNote = "";
    await tick();
    pin?.focus();
  }
</script>

<svelte:window onkeydown={(event) => open && event.key === "Escape" && void hide()} />

{#if line && session.lastReplyAt !== undefined && !hidden}
  <button type="button" class="pin" bind:this={pin} onclick={show} aria-haspopup="dialog" aria-label={`Last reply from ${session.identity}${age ? `, ${age}` : ""}. Opens the whole reply.`}>
    <span class="label">Last reply{#if age}<span class="age">{age}</span>{/if}</span>
    <span class="line"><InlineText nodes={parseLine(line)} at={session.lastReplyAt} /></span>
  </button>
{/if}

{#if open}
  <div class="sheet" use:backCloses={() => void hide()} role="dialog" aria-modal="true" aria-label={`Last reply from ${session.identity}`}>
    <header>
      <SeamVine seed={spotSeed(19)} edge="bottom" sides="end" reach={8} />
      <h2 class="th-heading th-heading--sm">Last reply{#if age}<span class="age">{age}</span>{/if}</h2>
      <button type="button" class="icon-button outlined" bind:this={close} aria-label="Close" use:tip={"Close"} onclick={() => void hide()}><Icon name="close" /></button>
    </header>
    <div class="body">
      {#if whole}
        <ReadAloudButton id={`reply:${key}`} text={() => speakable(whole.text)} source="reply" subject="reply" />
        <!-- Focusable so a long reply scrolls by keyboard. -->
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="text" tabindex="0" role="region" aria-label="Full text of the last reply"><Markdown source={whole.text} onlink={(href) => void follow(href)} at={session.lastReplyAt} /></div>
        {#if whole.truncated}<p class="note">The host sent only the first 8 KiB of this reply.</p>{/if}
      {:else}
        <p class="text first"><InlineText nodes={parseLine(line)} at={session.lastReplyAt} /></p>
        <p class="note" role="status">{failed ? "The host would not send the whole reply, so only its first line shows." : connection.lastReplies ? "Loading the whole reply." : "This host sends only the first line of a reply."}</p>
        {#if !failed && connection.lastReplies}<Vine seed={4121} shape="sprig" growing />{/if}
      {/if}
      {#if linkNote}<p class="note" role="status">{linkNote}</p>{/if}
    </div>
  </div>
{/if}

<style>
  .pin { flex: none; display: flex; flex-direction: column; gap: 2px; width: 100%; min-height: 44px; margin: 0; padding: 6px 12px; box-sizing: border-box; text-align: left; border: 0; border-top: 1px solid var(--line); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .pin:focus-visible { outline: 2px solid var(--brand); outline-offset: -2px; }
  .label { display: flex; gap: 8px; font: 600 11px var(--font-body); letter-spacing: 0.06em; text-transform: uppercase; color: var(--muted); }
  .age { font-weight: 500; letter-spacing: 0; text-transform: none; }
  .line { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; font-size: 14px; line-height: 1.35; overflow-wrap: anywhere; }
  /* COI-3741: the whole reply is its own screen, with nothing of the seat behind it. */
  .sheet { position: fixed; z-index: 41; inset: 0; display: flex; flex-direction: column; background: var(--ground); padding: var(--top-clear) var(--safe-right) var(--bottom-clear) var(--safe-left); }
  header { flex: none; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 4px 12px 4px 16px; border-bottom: 1px solid var(--line); }
  h2 { display: flex; align-items: baseline; gap: 8px; }
  h2 .age { font: 400 13px var(--font-body); color: var(--muted); }
  .body { flex: 1 1 auto; min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding: 12px 16px; }
  .text { margin: 0; font: 14px/1.5 var(--font-body); overflow-wrap: anywhere; }
  .text:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .note { margin: 10px 0 0; font-size: 13px; color: var(--muted); }
  .sheet { animation: rise-in 180ms var(--ease-arrive); }
</style>
