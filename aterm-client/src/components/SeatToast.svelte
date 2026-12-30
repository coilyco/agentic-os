<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import Icon from "./Icon.svelte";
  import { tip } from "../lib/tip";
  import { onMount, untrack } from "svelte";
  import { app, layout, openByPerson, openNotifications, openPage, openSeat, waitingSeats } from "../lib/app.svelte";
  import { detectCue, SETTLE_MS } from "../lib/attention";
  import { SWIPE_PX, TOAST_MS, toastFor, type Toast } from "../lib/toast";

  // A phone or any touch screen has no hover, so a seat that starts waiting says so here.
  let touch = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px), (pointer: coarse)").matches);
  // Taken when the cue fires, so a roster update cannot blank it before it is read.
  let toast = $state<Toast | null>(null);
  let held = false;
  let known: Set<string> | null = null;
  let attachedFor: string | null = null;
  let settleUntil = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let drag = $state({ x: 0, y: 0, active: false });
  let start: { x: number; y: number; id: number } | null = null;

  onMount(() => {
    const query = matchMedia("(max-width: 720px), (pointer: coarse)");
    const read = () => (touch = query.matches);
    read();
    query.addEventListener("change", read);
    // A backgrounded app does not spend the toast, so it is still there when Kai looks.
    const seen = () => (document.hidden ? clearTimeout(timer) : toast && arm());
    document.addEventListener("visibilitychange", seen);
    return () => {
      query.removeEventListener("change", read);
      document.removeEventListener("visibilitychange", seen);
      clearTimeout(timer);
    };
  });

  function hide(): void {
    clearTimeout(timer);
    toast = null;
    held = false;
    drag = { x: 0, y: 0, active: false };
    start = null;
  }

  function arm(): void {
    clearTimeout(timer);
    if (!held && !document.hidden) timer = setTimeout(hide, TOAST_MS);
  }

  function hold(on: boolean): void {
    held = on;
    if (on) clearTimeout(timer);
    else arm();
  }

  // Asks replay on attach, so the first moments after connecting are a baseline, not news.
  $effect(() => {
    const ids = waitingSeats().map((seat) => seat.sessionId);
    const open = openSeat();
    if (app.attachedHostId !== attachedFor) {
      attachedFor = app.attachedHostId;
      known = null;
      settleUntil = performance.now() + SETTLE_MS;
    }
    const settling = known === null || performance.now() < settleUntil;
    const result = detectCue(settling ? null : known, ids, open);
    known = result.known;
    if (result.fire && touch) {
      const next = toastFor(waitingSeats(), open);
      if (next) {
        toast = next;
        arm();
      }
    }
  });

  // A coordinator's notify that no system notice showed. It is not a waiting seat, so it skips the cue.
  $effect(() => {
    const note = app.noticeToast;
    if (!note) return;
    untrack(() => {
      app.noticeToast = null;
      toast = { sessionId: note.session, count: 1, text: `${note.title}: ${note.body}`, noteId: note.id, ...(note.page ? { pageId: note.page } : {}) };
      arm();
    });
  });

  // The seat on screen needs no toast: opening it by any route ends the toast.
  $effect(() => {
    if (toast && openSeat() === toast.sessionId) hide();
  });

  function openFirst(): void {
    // Read before hiding: hiding empties the toast.
    const id = toast?.sessionId;
    const pageId = toast?.pageId;
    const noteId = toast?.noteId;
    if (!id) return;
    hide();
    // A ping opens its row, never a bare seat (COI-6416).
    if (noteId) return openNotifications(noteId);
    // A page is what Kai came for, so a tap opens it, not the seat that left it.
    if (pageId) openPage(pageId);
    else openByPerson(id);
  }

  // The banner follows the finger, and a swipe up or sideways past SWIPE_PX dismisses it.
  function down(event: PointerEvent): void {
    if ((event.target as HTMLElement).closest("button")) return;
    start = { x: event.clientX, y: event.clientY, id: event.pointerId };
    (event.currentTarget as HTMLElement).setPointerCapture?.(event.pointerId);
    drag = { x: 0, y: 0, active: true };
    hold(true);
  }

  function move(event: PointerEvent): void {
    if (!start || event.pointerId !== start.id) return;
    const dx = event.clientX - start.x;
    const dy = event.clientY - start.y;
    // Sideways follows the finger, and up does too, but down only gives a little.
    drag = { x: Math.abs(dx) > Math.abs(dy) ? dx : 0, y: Math.abs(dy) >= Math.abs(dx) ? Math.min(dy, 12) : 0, active: true };
  }

  function up(event: PointerEvent): void {
    if (!start || event.pointerId !== start.id) return;
    const gone = Math.abs(drag.x) > SWIPE_PX || drag.y < -SWIPE_PX / 2;
    start = null;
    if (gone) hide();
    else {
      drag = { x: 0, y: 0, active: false };
      hold(false);
    }
  }
</script>

<!-- Present from the first frame, since a status inserted with its text is not always announced. -->
<div class="region" role="status" aria-live="polite" data-reading={layout.reading}>
  {#if toast}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <!-- The swipe is a pointer gesture only, and Dismiss is its keyboard and screen reader route. -->
    <div
      class="toast"
      role="group"
      aria-label="Waiting seats"
      class:dragging={drag.active}
      style:transform={`translate(${drag.x}px, ${drag.y}px)`}
      style:opacity={drag.active ? Math.max(0.35, 1 - Math.max(Math.abs(drag.x), -drag.y * 2) / 240) : 1}
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
      onpointerenter={() => hold(true)}
      onpointerleave={() => { if (!start) hold(false); }}
      onfocusin={() => hold(true)}
      onfocusout={() => hold(false)}
    >
      <button type="button" class="button open" aria-label={`Open: ${toast.text}`} onclick={openFirst}>Open</button>
      <span class="text"><UtcText text={toast.text} /></span>
      <button type="button" class="dismiss" aria-label="Dismiss" use:tip={"Dismiss"} onclick={hide}><Icon name="close" /></button>
    </div>
  {/if}
</div>

<style>
  /* Anchored to the top edge, inside the safe area, the width of the screen (COI-3906). It covers the
     seat bar only while it is up, and a swipe, Open or Dismiss clears it. */
  .region { position: fixed; z-index: 60; top: 0; left: 0; right: 0; display: flex; justify-content: center; pointer-events: none; }
  .toast { pointer-events: auto; touch-action: none; user-select: none; width: 100%; min-height: 56px; display: flex; align-items: center; gap: 10px; padding: max(var(--top-clear), calc(var(--safe-top) + var(--stamp-row) + 6px)) calc(var(--safe-right) + 6px) 6px calc(var(--safe-left) + 8px); border-bottom: 2px solid var(--brand); background: var(--surface); color: var(--text); text-align: left; font-family: var(--font-display); box-shadow: 0 6px 24px var(--shade); transition: transform 180ms ease, opacity 180ms ease; }
  /* A question's sheet has the whole screen and names the other askers itself (COI-4955). Clipped, so it is still announced. */
  :global(body:has([data-sheet="true"])) .region { clip-path: inset(50%); }
  .toast.dragging { transition: none; }
  .open { flex: none; }
  .text { flex: 1; min-width: 0; font-weight: 600; font-size: 15px; overflow-wrap: anywhere; }
  .dismiss { flex: none; width: 44px; height: 44px; display: grid; place-items: center; border: none; border-radius: 8px; background: none; color: var(--muted); }
  .open:focus-visible, .dismiss:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* On its side the height is the scarce thing: a pill in the corner beside the rail, one line, not a full-width row. */
  .region[data-reading="true"] { left: auto; right: max(8px, var(--safe-right)); top: 6px; width: min(480px, calc(100vw - 52px - var(--safe-left) - 16px)); }
  .region[data-reading="true"] .toast { min-height: 0; padding: 0 0 0 4px; gap: 6px; border: 1px solid var(--brand); border-radius: 12px; }
  .region[data-reading="true"] .text { font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  /* Wider than a phone, the popup floats in the canopy band at the top of the main column, so it never covers a sidebar. */
  @media (min-width: 721px) {
    .region { position: sticky; top: 0; left: auto; right: auto; width: 100%; height: 0; flex: none; }
    .toast { align-self: flex-start; width: auto; min-height: 0; margin: calc(var(--top-clear) + 8px) 16px 0; padding: 0 0 0 4px; border: 1px solid var(--brand); border-radius: 12px; }
    .region[data-reading="true"] { position: fixed; height: auto; }
  }
  @media (prefers-reduced-motion: reduce) { .toast { transition: none; } }
  .toast { animation: bar-down 220ms var(--ease-arrive); }
</style>
