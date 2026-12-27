<script lang="ts">
  import Markdown from "./Markdown.svelte";
  import When from "./When.svelte";
  import { linear, moveStatus, openRecord, sendComment } from "../lib/linear.svelte";
  import { safeUrl, type LinearChannel } from "../lib/linear";
  import { openExternal } from "../lib/open-external";

  let { channel }: { channel: LinearChannel } = $props();
  const open = $derived(linear.open);
  const record = $derived(open?.read?.record);
  const draft = $derived(open ? (linear.drafts[open.key] ?? "") : "");
  const posting = $derived(linear.post.phase === "posting");
  const moving = $derived(linear.move.phase === "moving");
  const link = $derived(record ? safeUrl(record.url) : "");
  const cut = $derived(!!open?.read && (open.read.more || open.read.moreComments));
  let seen = $state("");

  async function follow(href: string): Promise<void> {
    const opened = await openExternal(href);
    seen = opened.ok ? "" : opened.message;
  }
</script>

{#if !open}
  <!-- A record is chosen from the list, so this has nothing to draw until one is. -->
{:else if open.phase === "loading" && !record}
  <div class="th-empty" role="status"><p class="th-empty__title">Reading {open.key}.</p></div>
{:else if open.phase === "failed" || !record}
  <div class="th-empty" role="alert">
    <p class="th-empty__title">{open.key} did not load.</p>
    <p class="th-empty__body">{open.words}</p>
    <button type="button" class="button" onclick={() => void openRecord(channel, open.key)}>Try again</button>
  </div>
{:else}
  <article class="record" aria-labelledby="linear-record-title" aria-busy={open.phase === "loading"}>
    <header>
      <p class="line"><span class="key">{record.key}</span><span class="status">{record.status.name}</span>{#if record.assignee}<span class="who">{record.assignee}</span>{/if}</p>
      <h2 id="linear-record-title" class="th-heading th-heading--sm">{record.title}</h2>
      {#if record.parent}
        <p class="rel">Under <button type="button" class="jump" onclick={() => void openRecord(channel, record.parent!.key)}>{record.parent.key} {record.parent.title}</button></p>
      {/if}
    </header>

    <section aria-label="Description">
      {#if record.description}
        <Markdown source={record.description} onlink={(href) => void follow(href)} />
      {:else}
        <p class="none">No description.</p>
      {/if}
    </section>

    {#if record.children.length}
      <section aria-labelledby="linear-children">
        <h3 id="linear-children" class="sub">Under this record</h3>
        <ul class="kids">
          {#each record.children as child (child.key)}
            <li><button type="button" class="jump" onclick={() => void openRecord(channel, child.key)}>{child.key} {child.title}</button> <span class="status">{child.status.name}</span></li>
          {/each}
        </ul>
      </section>
    {/if}

    <section aria-labelledby="linear-comments">
      <h3 id="linear-comments" class="sub">Comments <span class="n">{record.comments.length}</span></h3>
      {#if record.comments.length === 0}
        <p class="none">No comments yet.</p>
      {:else}
        <ol class="comments">
          {#each record.comments as comment (comment.id)}
            <li>
              <p class="by">{comment.author ?? "Someone"}{#if comment.created !== undefined} <When at={comment.created} />{/if}</p>
              <Markdown source={comment.body} onlink={(href) => void follow(href)} />
            </li>
          {/each}
        </ol>
      {/if}
    </section>

    {#if cut}
      <p class="cut">
        Some of this was cut for length{open.read?.moreComments ? ", and only the oldest comments are here" : ""}.
        {#if link}<button type="button" class="jump" onclick={() => void follow(link)}>Read the rest on Linear</button>{/if}
      </p>
    {/if}
    {#if seen}<p class="failure" role="alert">{seen}</p>{/if}

    {#if channel.write}
      <section class="write" aria-labelledby="linear-reply">
        <h3 id="linear-reply" class="sub">Reply</h3>
        <label class="th-field">
          <span class="th-label">Comment on {record.key}</span>
          <textarea class="th-textarea" rows="4" value={draft} oninput={(event) => (linear.drafts[record.key] = event.currentTarget.value)} aria-describedby={linear.post.phase === "failed" ? "linear-post-error" : undefined} aria-invalid={linear.post.phase === "failed"}></textarea>
        </label>
        <div class="th-button-row">
          <button type="button" class="button primary" aria-busy={posting} disabled={!draft.trim() && !posting} onclick={() => void sendComment(channel, record.key)}>{posting ? "Posting" : "Comment"}</button>
        </div>
        {#if linear.post.phase === "failed"}<p id="linear-post-error" class="failure" role="alert">Not posted. {linear.post.words} What you wrote is still here.</p>{/if}

        {#if record.nextStatuses.length}
          <h3 class="sub">Move {record.key}</h3>
          <div class="th-button-row moves">
            {#each record.nextStatuses as next (next.name)}
              <button type="button" class="button" aria-busy={moving && linear.move.to === next.name} onclick={() => void moveStatus(channel, record.key, next.name)}>{moving && linear.move.to === next.name ? `Moving to ${next.name}` : next.name}</button>
            {/each}
          </div>
        {/if}
        {#if linear.move.phase === "failed"}<p class="failure" role="alert">Not moved. {linear.move.words}</p>{/if}
      </section>
    {:else}
      <p class="none">This host reads Linear and cannot change it, so there is no reply or status control here.</p>
    {/if}
    <p class="visually-hidden" role="status">{linear.done}</p>
    {#if linear.done}<p class="done" aria-hidden="true">{linear.done}</p>{/if}
  </article>
{/if}

<style>
  .record { display: flex; flex-direction: column; gap: 18px; min-width: 0; }
  header { display: flex; flex-direction: column; gap: 6px; }
  header h2 { margin: 0; overflow-wrap: anywhere; }
  .line { margin: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .key { font: 600 13px/1.3 var(--font-mono, monospace); color: var(--muted); }
  .status { padding: 0 8px; border: 1px solid var(--control-line); border-radius: 999px; font-size: 12px; line-height: 20px; color: var(--text-soft); overflow-wrap: anywhere; }
  .who { font-size: 13px; color: var(--muted); }
  .rel, .cut, .none { margin: 0; color: var(--muted); font-size: 13px; }
  .rel { display: flex; flex-wrap: wrap; align-items: center; column-gap: 6px; }
  .sub { margin: 0 0 8px; font-size: 14px; font-weight: 600; color: var(--text-soft); }
  .n { color: var(--muted); font-weight: 400; }
  .kids, .comments { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .comments li { padding: 12px 14px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); min-width: 0; }
  .by { margin: 0 0 4px; font-size: 13px; color: var(--muted); display: flex; flex-wrap: wrap; gap: 6px; }
  .by :global(.stamp) { margin-left: 0; }
  .jump { min-height: 44px; padding: 0; border: 0; background: none; color: var(--brand); font: inherit; text-align: left; text-decoration: underline; cursor: pointer; overflow-wrap: anywhere; }
  .write { display: flex; flex-direction: column; gap: 10px; }
  .write .sub:not(#linear-reply) { margin-top: 10px; }
  .moves { flex-wrap: wrap; }
  .failure { margin: 0; color: var(--danger-text); font-size: 14px; }
  .done { margin: 0; color: var(--text-soft); font-size: 14px; }
</style>
