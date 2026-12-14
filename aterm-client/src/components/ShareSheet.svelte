<script lang="ts">
  import { backCloses } from "../lib/back.svelte";
  import { onMount, untrack } from "svelte";
  import { app, reconnecting, selectHost, selectSession } from "../lib/app.svelte";
  import { budgetRefusal, isImageType, prepare, refusalFor, uploadLine, type Channels, type Progress } from "../lib/attach";
  import { canSend } from "../lib/feedback";
  import { chipLabel, formatSize } from "../lib/images";
  import { listSeats } from "../lib/daemon-host";
  import { replyAge } from "../lib/last-reply";
  import { nameSeats, sessionCode } from "../lib/sessions";
  import type { Session } from "../lib/protocol";
  import { checkShares, discard, share } from "../lib/share.svelte";
  import { hostsToAsk, missingHosts, rankSeats, seatKey, type SeatChoice } from "../lib/share-seats";
  import { later } from "../lib/send-outbox";
  import { deliver, rememberPicture, sendToSeat } from "../lib/share-send";
  import { newSendId } from "../lib/compose";
  import { notePending } from "../lib/pending-sends.svelte";
  import { cacheKey } from "../lib/transcript-cache";
  import { typingNotice } from "../lib/typing";
  import Unlock from "./Unlock.svelte";

  // What Android's Share menu handed the app, and which seat on which host gets it.
  let dialog = $state<HTMLDialogElement>();
  let text = $state("");
  let chosen = $state.raw<SeatChoice | null>(null);
  let urls = $state<string[]>([]);
  let note = $state("");
  let info = $state("");
  let phase = $state<"editing" | "sending">("editing");
  let progress = $state.raw<Progress | null>(null);
  let cancel: AbortController | null = null;
  // Seats of hosts this page is not attached to, asked for while the sheet is up.
  let others = $state.raw<Record<string, Session[]>>({});
  let failed = $state.raw<ReadonlySet<string>>(new Set());
  const asked = new Set<string>();
  let now = $state(Date.now());

  const files = $derived(share.pending?.files ?? []);
  // The connection's feature list is not reactive, but `terminalSupport` leaves "unknown" when the welcome arrives, so reading it first re-runs this then.
  const welcomed = $derived(app.terminalSupport !== "unknown");
  const channels = $derived<Channels>(welcomed && app.connection ? { images: app.connection.images, files: app.connection.files } : {});
  const attached = $derived(app.hosts.find((host) => host.id === app.attachedHostId));
  const elsewhere = $derived(hostsToAsk(app.hosts, app.attachedHostId));
  const seats = $derived(
    rankSeats([
      // Just after a switch the attached list is still on its way, so the last answer stands in.
      ...(attached ? [{ host: attached, sessions: app.sessions.length || !others[attached.id] ? app.sessions : others[attached.id]! }] : []),
      ...elsewhere.flatMap((host) => (others[host.id] ? [{ host, sessions: others[host.id]! }] : [])),
    ]),
  );
  const missing = $derived(missingHosts(app.hosts, app.attachedHostId, failed));
  const chosenKey = $derived(chosen ? seatKey(chosen.hostId, chosen.session.id) : "");
  // Only a seat on the attached host can be sent to, once that host has welcomed and listed it.
  const seat = $derived(chosen && chosen.hostId === app.attachedHostId && welcomed ? app.sessions.find((session) => session.id === chosen!.session.id) : undefined);
  const refusals = $derived(seat ? [...new Set([...files.flatMap((file) => refusalFor(file, channels) ?? []), ...(budgetRefusal(files, channels) ?? [])])] : []);
  // The worst states first: nobody to share with, a host still connecting, a link that is down, locked typing.
  const blocker = $derived(
    !chosen && seats.length === 0
      ? missing.some((one) => one.why === "checking")
        ? "Still looking for seats. Your share waits here."
        : !app.connection
          ? "Not connected to a host yet. Your share waits here. If it does not connect, discard this, connect a host, and share again."
          : "No seat is up to share with. Start a seat, then share again. The original stays where it came from."
      : chosen && !seat
        ? `Connecting to ${chosen.hostLabel}. Send works once ${chosen.session.identity} is listed there.`
        : reconnecting()
          ? "The host is reconnecting. Send works again when it is back."
          : seat && !app.typing.allowed
            ? typingNotice(app.typing)
            : "",
  );

  $effect(() => {
    if (!dialog) return;
    if (share.open && !dialog.open) {
      dialog.showModal();
    } else if (!share.open && dialog.open) dialog.close();
  });

  // Each share starts from its own words, and the sheet starts with no stale line from the last one.
  $effect(() => {
    const pending = share.pending;
    untrack(() => {
      if (pending && !text) text = pending.text;
      if (!pending) {
        text = "";
        note = "";
        info = "";
        chosen = null;
      }
    });
  });

  $effect(() => {
    if (!share.open) {
      asked.clear();
      others = {};
      failed = new Set();
      return;
    }
    now = Date.now();
    for (const host of elsewhere) {
      if (asked.has(host.id)) continue;
      asked.add(host.id);
      listSeats(host.dial ?? host.address).then(
        (list) => (others = { ...others, [host.id]: nameSeats(list) }),
        () => (failed = new Set([...failed, host.id])),
      );
    }
  });

  // The seat on screen is the likely one, and a lone seat on this host leaves no choice to
  // make. Anything that would move to another host waits for a tap.
  $effect(() => {
    if (!share.open || chosen) return;
    const here = seats.filter((one) => one.hostId === app.attachedHostId);
    const likely = here.find((one) => one.session.id === app.selectedSession) ?? (seats.length === 1 ? here[0] : undefined);
    if (likely) untrack(() => (chosen = likely));
  });

  $effect(() => {
    const made = files.map((file) => (file instanceof Blob && isImageType(file.type) ? URL.createObjectURL(file) : ""));
    urls = made;
    return () => made.forEach((url) => url && URL.revokeObjectURL(url));
  });

  onMount(() => {
    const look = () => {
      if (document.visibilityState === "visible") void checkShares();
    };
    look();
    // A share while the app sits in the background brings it to the front, which is a visibility change.
    document.addEventListener("visibilitychange", look);
    return () => document.removeEventListener("visibilitychange", look);
  });

  function choose(one: SeatChoice): void {
    chosen = one;
    note = "";
    info = "";
    if (one.hostId !== app.attachedHostId) openHost(one.hostId);
  }

  function openHost(hostId: string): void {
    const host = app.hosts.find((each) => each.id === hostId);
    if (!host) return;
    // The host being left keeps its rows while it is asked again.
    if (attached) others = { ...others, [attached.id]: app.sessions };
    selectHost(host);
  }

  function remove(index: number): void {
    if (!share.pending || phase === "sending") return;
    share.pending.files[index]?.release?.();
    share.pending = { ...share.pending, files: share.pending.files.filter((_, at) => at !== index) };
    note = "";
    info = "";
  }

  const ready = $derived(!blocker && refusals.length === 0 && seat !== undefined && canSend(text, files.length) && phase === "editing");

  async function send(): Promise<void> {
    const connection = app.connection;
    const target = seat;
    if (!ready || !connection || !target) return;
    const abort = new AbortController();
    cancel = abort;
    phase = "sending";
    note = "";
    info = "";
    progress = null;
    try {
      const prepared = await prepare(files, 0, channels);
      if (prepared.ready.length < files.length) throw new Error(prepared.refusal ?? "A file could not be made ready.");
      if (prepared.info) info = prepared.info;
      const key = cacheKey(app.selectedHostId ?? "", target.id);
      const io = {
        input: (id: string, data: string) => connection.input(id, data),
        later: (run: () => void, ms: number, final?: boolean) => later(key, run, ms, () => connection.canType !== false, final),
      };
      const to = { id: target.id, seat: target.seat, paste: target.paste };
      // Sent as the composer sends (COI-4415): one `compose` frame where the host takes it, and
      // an entry in the seat's transcript that says what became of it.
      const hand = (words: string, paths: string[]) => {
        // The link may have gone while the files went up. Nothing has left yet.
        if (reconnecting()) throw new Error("The host is reconnecting, so nothing was sent.");
        const sendId = connection.canCompose && connection.compose ? newSendId() : undefined;
        notePending(key, words, Date.now(), paths.length, paths, sendId);
        if (sendId) connection.compose?.(to.id, words, paths, sendId);
        else deliver(io, to, words, paths);
      };
      const line = await sendToSeat(channels, io, to, text, prepared.ready, (at) => (progress = at), hand, rememberPicture, abort.signal);
      const id = target.id;
      discard();
      selectSession(id);
      if (line) app.notice = line;
    } catch (error) {
      const why = error instanceof Error && error.message ? error.message : "The upload failed.";
      note = `${abort.signal.aborted ? why : `Not sent. ${why}`} Your files and words stay here.`;
    } finally {
      phase = "editing";
      cancel = null;
    }
  }

  // Back and Escape stop an upload first, and close the sheet only when nothing is going up.
  function back(): void {
    if (phase === "sending") cancel?.abort();
    else dialog?.close();
  }
</script>

<!-- The dialog is the sheet, a full screen. Discard or Escape drops what it holds. The original stays where it came from. -->
<dialog
  bind:this={dialog}
  class="sheet"
  use:backCloses={share.open && back}
  aria-labelledby="share-title"
  oncancel={(event) => { if (phase === "sending") { event.preventDefault(); cancel?.abort(); } }}
  onclose={() => { cancel?.abort(); if (share.open) discard(); }}
>
  <form method="dialog" class="body" onsubmit={(event) => { event.preventDefault(); void send(); }}>
    <h2 id="share-title">Send to a seat</h2>
    {#if blocker}<p class="refusal" role="alert">{blocker}</p>{/if}
    {#each refusals as line (line)}<p class="refusal" role="alert">{line}</p>{/each}
    {#if seat && !app.typing.allowed}<Unlock />{/if}
    {#if files.length}
      <ul class="chips" aria-label="Attachments to send">
        {#each files as file, index (file)}
          <li class="chip" class:named={!urls[index]}>
            {#if urls[index]}
              <img src={urls[index]} alt="" />
              <span class="chip-label">{chipLabel(index, file.size)}</span>
            {:else}
              <span class="file-name">{file.name}</span>
              <span class="file-size">{formatSize(file.size)}</span>
            {/if}
            <button class="chip-remove" type="button" aria-label={urls[index] ? `Remove image ${index + 1}` : `Remove ${file.name}`} disabled={phase === "sending"} onclick={() => remove(index)}>
              <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false"><path d="M6 6l12 12M18 6L6 18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
            </button>
          </li>
        {/each}
      </ul>
    {:else if !text.trim()}
      <p class="plain">Nothing left to send. Close this, and share again.</p>
    {/if}
    {#each share.pending?.notes ?? [] as line (line)}<p class="plain" role="status">{line}</p>{/each}
    {#if seats.length}
      <fieldset class="seats" disabled={phase === "sending"}>
        <legend>Send to</legend>
        {#each seats as one (seatKey(one.hostId, one.session.id))}
          <label class="seat">
            <input type="radio" name="share-seat" value={seatKey(one.hostId, one.session.id)} checked={chosenKey === seatKey(one.hostId, one.session.id)} onchange={() => choose(one)} />
            <span class="seat-name">{one.session.identity}</span>
            <!-- The harness and code tell two seats of one name apart. -->
            <span class="seat-role">{[one.session.role, `${one.session.seat} ${sessionCode(one.session)}`.trim(), one.hostLabel, replyAge(one.session.lastReplyAt, now)].filter(Boolean).join(" // ")}</span>
          </label>
        {/each}
      </fieldset>
    {/if}
    {#each missing as one (one.host.id)}
      {#if one.why === "open"}
        <button class="button" type="button" disabled={phase === "sending"} onclick={() => openHost(one.host.id)}>Show seats on {one.host.label}</button>
      {:else}
        <p class="plain" role="status">{one.why === "checking" ? `Still asking ${one.host.label} for its seats.` : `${one.host.label} is not answering, so its seats are not listed.`}</p>
      {/if}
    {/each}
    <label for="share-words">Words to go with it, if any</label>
    <textarea id="share-words" bind:value={text} rows="3" disabled={phase === "sending"}></textarea>
    <!-- Sticky, so progress and a failure are seen wherever the seats are scrolled. -->
    <div class="foot">
      {#if note}<p class="refusal" role="alert">{note}</p>{/if}
      <div class="status" role="status" aria-live="polite">{#if phase === "sending"}{uploadLine(progress)}{:else if info}{info}{/if}</div>
      {#if phase === "sending" && progress && progress.bytes > 0}
        <progress max={progress.bytes} value={progress.sent} aria-label={`Uploading ${progress.name}`}></progress>
      {/if}
      <div class="actions">
        {#if phase === "sending"}
          <button class="button" type="button" onclick={() => cancel?.abort()}>Cancel upload</button>
        {:else}
          <button class="button" type="button" onclick={discard}>Discard</button>
        {/if}
        <button class="button primary" type="submit" disabled={!ready}>{phase === "sending" ? "Sending" : chosen ? `Send to ${chosen.session.identity}` : "Pick a seat"}</button>
      </div>
    </div>
  </form>
</dialog>

<style>
  /* COI-3741: its own screen, edge to edge, with nothing of the seat behind it. */
  .sheet { margin: 0; padding: var(--top-clear) 0 0; border: none; border-radius: 0; background: var(--ground); color: var(--text); width: 100vw; max-width: 100vw; height: 100dvh; max-height: 100dvh; overflow: auto; }
  .sheet::backdrop { background: var(--ground); }
  .body { display: flex; flex-direction: column; gap: 10px; padding: 16px 16px 0; max-width: 560px; min-height: 100%; margin: 0 auto; box-sizing: border-box; }
  h2 { margin: 0; font: 600 20px/1.2 var(--font-display); }
  label { font-size: 15px; color: var(--text); }
  .plain { margin: 0; font-size: 14px; line-height: 1.45; color: var(--text-soft); }
  textarea { width: 100%; min-height: 72px; max-height: 30dvh; resize: vertical; padding: 11px 14px; border-radius: 10px; border: 1px solid var(--control-line); background: var(--terminal); color: var(--text); font: 15px/1.4 var(--font-body); }
  .chips { display: flex; flex-wrap: wrap; gap: 12px; margin: 0; padding: 6px 0 0; list-style: none; }
  .chip { position: relative; min-width: 0; max-width: 100%; }
  .chip.named { display: flex; flex-direction: column; justify-content: center; gap: 2px; min-height: 56px; padding: 8px 22px 8px 12px; border: 1px solid var(--control-line); border-radius: 8px; background: var(--terminal); }
  .file-name { font-size: 14px; overflow-wrap: anywhere; }
  .file-size { font-size: 13px; color: var(--muted); }
  .chip img { display: block; width: 88px; height: 88px; object-fit: cover; border-radius: 8px; background: var(--terminal); }
  .chip-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .chip-remove { position: absolute; top: -6px; right: -6px; width: 28px; height: 28px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: 1px solid var(--control-line); border-radius: 50%; background: var(--surface); color: var(--text); }
  .chip-remove::after { content: ""; position: absolute; inset: -8px; }
  .seats { margin: 0; padding: 0; border: 0; display: flex; flex-direction: column; gap: 6px; min-width: 0; }
  .seats legend { padding: 0 0 6px; font-size: 15px; }
  .seat { display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: center; column-gap: 10px; min-height: 48px; padding: 6px 12px; border: 1px solid var(--control-line); border-radius: 10px; }
  .seat:has(input:checked) { border-color: var(--brand); }
  .seat:has(input:focus-visible) { outline: 2px solid var(--brand); outline-offset: 2px; }
  .seat input { grid-row: span 2; }
  .seat-name { font-weight: 600; overflow-wrap: anywhere; }
  .seat-role { font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
  .status { font-size: 14px; line-height: 1.4; color: var(--text-soft); overflow-wrap: anywhere; }
  progress { width: 100%; height: 8px; accent-color: var(--brand); }
  .refusal { margin: 0; padding: 10px 12px; border-radius: 8px; background: var(--danger-fill); color: var(--danger-text); font-size: 14px; line-height: 1.4; }
  /* Send stays in view while the seats and words scroll under it, to the screen's edge. */
  .foot { position: sticky; bottom: 0; margin-top: auto; display: flex; flex-direction: column; gap: 8px; padding: 10px 0 var(--bottom-clear); background: var(--ground); }
  .actions { display: flex; justify-content: flex-end; gap: 8px; }
  .button:disabled { opacity: 0.5; cursor: not-allowed; }
  @media (max-width: 720px) {
    .actions .button { flex: 1; justify-content: center; }
  }
  .sheet[open] { animation: rise-in 200ms var(--ease-arrive); }
</style>
