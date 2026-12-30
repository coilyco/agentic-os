<script lang="ts">
  import { tick } from "svelte";
  import Creature from "../components/Creature.svelte";
  import Icon from "../components/Icon.svelte";
  import { tip } from "../lib/tip";
  import { app, closeNotifications, openSeatOn } from "../lib/app.svelte";
  import { machineRows } from "../lib/machine-rows";
  import { clearNotice } from "../lib/notices.svelte";
  import { openExternal } from "../lib/open-external";
  import { openPageFromNotification, openSeatFromNotification } from "../lib/push.svelte";
  import { pastDue, type Push } from "../lib/pushlog";
  import { markDone, pushlog } from "../lib/pushlog.svelte";
  import { pushSections } from "../lib/pushlog-view.svelte";
  import { roleFor } from "../lib/sessions";

  // Every push Kai was sent in the last week (COI-6416). A push that asks something of her
  // sits under "Needs you" until she opens it, marks it done or what it asked is answered.
  let message = $state("");

  const machines = $derived(machineRows(app.hosts, app.attachedHostId, app.selectedHostId));
  const machineOf = (note: Push): string => {
    const row = note.host ? machines.find((each) => each.ids.includes(note.host!)) : undefined;
    return row?.label ?? app.hosts.find((host) => host.id === note.host)?.label ?? "";
  };
  const split = $derived(pushSections());
  const focus = $derived(app.notificationFocus);
  // Before a host answers, an unknown ping may only be unloaded, so it says nothing yet.
  const lost = $derived(focus !== null && app.attachedHostId !== null && !pushlog.list.some((note) => note.id === focus));
  const waiting = $derived(focus !== null && app.attachedHostId === null && !pushlog.list.some((note) => note.id === focus));
  const colorOf = (role: string): string => roleFor({ role, identity: "", seat: "" }, app.roles).color;

  const when = (at: number): string => new Date(at).toLocaleString([], { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });

  // The row a tap named comes into view and takes focus, so a keyboard lands on it too.
  $effect(() => {
    const id = focus;
    void pushlog.list.length;
    if (!id) return;
    void tick().then(() => {
      const row = document.querySelector<HTMLElement>(`[data-note="${CSS.escape(id)}"]`);
      row?.scrollIntoView?.({ block: "center" });
      row?.focus({ preventScroll: true });
    });
  });

  function open(note: Push): void {
    clearNotice(note.id);
    const there = note.host && note.host !== app.attachedHostId ? app.hosts.find((host) => host.id === note.host) : undefined;
    if (note.page) openPageFromNotification(note.page);
    else if (there) openSeatOn(there, note.session);
    else openSeatFromNotification(note.session);
  }

  async function record(url: string): Promise<void> {
    const result = await openExternal(url);
    message = result.ok ? "" : result.message;
  }

  function done(note: Push): void {
    clearNotice(note.id);
    markDone(note.id);
    // The daemon keeps who cleared it, so another device lists it as done too.
    if (!note.host || note.host === app.attachedHostId) app.connection?.markNoticeSeen?.(note.id);
  }
</script>

{#snippet row(note: Push, needs: boolean)}
  {@const machine = machineOf(note)}
  <li class="row" class:focused={focus === note.id} data-note={note.id} data-needs={needs} tabindex="-1" style:--accent={colorOf(note.role)}>
    <div class="who">
      <Creature role={note.role} color={colorOf(note.role)} size={32} />
      <div class="line">
        <span class="name">{note.identity || note.session}{#if machine}<span class="machine">on {machine}</span>{/if}</span>
        <time datetime={new Date(note.at).toISOString()}>{when(note.at)}</time>
      </div>
    </div>
    <p class="title">{note.title}</p>
    <p class="body">{note.body}</p>
    {#if needs && note.deadline !== undefined}
      <p class="deadline" class:late={pastDue(note, Date.now())}>{pastDue(note, Date.now()) ? "Deadline passed" : "Needs an answer by"} {when(note.deadline)}</p>
    {/if}
    {#if note.done}<p class="deadline">Marked done</p>{/if}
    <div class="actions">
      <button type="button" class="button" aria-label={`Open ${note.title}`} onclick={() => open(note)}>Open</button>
      {#if note.link}<button type="button" class="button" aria-label={`Open the record for ${note.title}`} onclick={() => void record(note.link!)}>Record</button>{/if}
      {#if needs}<button type="button" class="button" aria-label={`Mark done: ${note.title}`} onclick={() => done(note)}>Done</button>{/if}
    </div>
  </li>
{/snippet}

<section class="notifications" aria-labelledby="notifications-title">
  <header>
    <button type="button" class="button square back" aria-label="Back" use:tip={"Back"} onclick={closeNotifications}><Icon name="back" /></button>
    <h1 id="notifications-title" class="th-heading">Notifications</h1>
  </header>
  <p class="lede">Every push sent to you in the last 7 days, on this device.</p>
  {#if message}<p class="note" role="status">{message}</p>{/if}
  {#if lost}<p class="note" role="status">That push is not in this list. It may be older than 7 days.</p>{/if}
  {#if waiting}<p class="note" role="status">Connect to a host to load that push.</p>{/if}

  <h2 id="needs-title">Needs you <span class="n">{split.needs.length}</span></h2>
  {#if split.needs.length === 0}
    <p class="empty" data-testid="needs-empty">Nothing needs you right now.</p>
  {:else}
    <ul aria-labelledby="needs-title">
      {#each split.needs as note (note.id)}{@render row(note, true)}{/each}
    </ul>
  {/if}

  <h2 id="fyi-title">FYI <span class="n">{split.fyi.length}</span></h2>
  {#if split.fyi.length === 0}
    <p class="empty" data-testid="fyi-empty">No other pushes in the last 7 days.</p>
  {:else}
    <ul aria-labelledby="fyi-title">
      {#each split.fyi as note (note.id)}{@render row(note, false)}{/each}
    </ul>
  {/if}
</section>

<style>
  .notifications { max-width: 720px; width: 100%; box-sizing: border-box; padding: 24px clamp(16px, 4vw, 48px) 40px; display: flex; flex-direction: column; gap: 14px; animation: side-in 200ms var(--ease-arrive, ease-out); }
  header { display: flex; align-items: center; gap: 14px; }
  .lede, .empty { margin: 0; color: var(--muted); font-size: 15px; }
  h2 { margin: 10px 0 0; font-size: 15px; letter-spacing: 0.04em; text-transform: uppercase; color: var(--muted); }
  .n { margin-left: 6px; color: var(--text); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  .row { border: 1px solid var(--line, #0003); border-left: 4px solid var(--accent, var(--line)); border-radius: 10px; padding: 12px 14px; display: flex; flex-direction: column; gap: 6px; min-width: 0; background: var(--surface, transparent); }
  .row:focus { outline: none; }
  .row.focused { outline: 3px solid var(--accent, currentColor); outline-offset: 2px; background: color-mix(in srgb, var(--accent, currentColor) 12%, transparent); }
  .who { display: flex; align-items: center; gap: 10px; min-width: 0; }
  .line { display: flex; flex-wrap: wrap; column-gap: 10px; min-width: 0; }
  .name { font-weight: 600; overflow-wrap: anywhere; }
  .machine { font-weight: 400; color: var(--muted); margin-left: 0.4em; }
  time { color: var(--muted); font-size: 13px; }
  .title { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
  .body { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .deadline { margin: 0; font-size: 14px; color: var(--muted); }
  .deadline.late { color: var(--danger, #b3261e); font-weight: 600; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
  .note { margin: 0; }
</style>
