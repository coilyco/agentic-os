<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import { onMount, tick, type Snippet } from "svelte";
  import { backCloses } from "../lib/back.svelte";
  import type { CardMemo } from "../lib/card-memo.svelte";
  import { progressText, type TabReading } from "../lib/dialog-tabs";
  import { clock } from "../lib/permission";
  import { advanceIndex, isChatRow, nextRowIndex, takesNote, type Choice, echoIndex } from "../lib/choices";

  let { since, choice, identity, memo, tabs = null, ontab, onmove, onpreview, onanswer, oncancel, focusToken = 0, onfocused, locked = false, cancelLocked = locked, lockedLabel = "Read only", sheet = false, also }: {
    /** When the seat began holding this prompt, in epoch milliseconds, for a permission's waiting time. */
    since?: number;
    choice: Choice;
    identity: string;
    /** The card's working state, held by its parent so a rebuilt card keeps its text box and draft. */
    memo: CardMemo;
    /** A multi-question dialog's tabs and the current one, read off its screen. */
    tabs?: TabReading | null;
    /** Asked to move to a tab. The pane presses the arrows. */
    ontab?: (index: number) => void;
    /** Asked to move the seat's highlight down one row. The pane types the arrow. */
    onmove?: () => void;
    /** Asked to move the seat's highlight onto an option, so its preview shows. Nothing is answered. */
    onpreview?: (index: number) => void;
    /** Each change asks the card to take the keyboard, as when you alt-tab in. */
    focusToken?: number;
    /** Said once the card has taken the keyboard, so the request is spent and a later card does not repeat it. */
    onfocused?: () => void;
    /** Indexes of the picked options, the typed text when "Type something." was one, and the note sent with the pick. */
    onanswer: (picks: number[], text?: string, note?: string) => void;
    oncancel: () => void;
    /** The daemon refuses this connection's answers. The composer below says why. */
    locked?: boolean;
    /** An ask is cancelled by `cancel_ask`, which the guard leaves open. A menu's Esc is typed. */
    cancelLocked?: boolean;
    /** What the chip says while locked. A link that is down is not a read-only connection. */
    lockedLabel?: string;
    /** The card has a phone's whole screen, and Minimize puts it back to a bar. */
    sheet?: boolean;
    /** Drawn under the asker line: the other questions waiting. */
    also?: Snippet;
  } = $props();

  let card: HTMLElement;
  const permission = $derived(choice.permission);
  // A permission prompt counts seconds, so the card redraws once a second while one is up.
  let now = $state(Date.now());
  $effect(() => {
    if (!permission) return;
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  const blockIn = $derived(permission?.secondsLeft == null ? null : Math.max(0, Math.round(permission.secondsLeft - (now - permission.readAt) / 1000)));
  const waited = $derived(permission && since ? Math.max(0, Math.floor((now - since) / 1000)) : null);
  // On a phone the card can be minimized to a bar, so what is behind it can be read.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px)").matches);
  onMount(() => {
    const query = matchMedia("(max-width: 720px)");
    const read = () => (narrow = query.matches);
    query.addEventListener("change", read);
    return () => query.removeEventListener("change", read);
  });
  // A phone on its side is wide, and still gets the sheet and its way out.
  const foldable = $derived(narrow || sheet || memo.collapsed);
  const folded = $derived(memo.collapsed && foldable);
  const progress = $derived(tabs ? progressText(tabs) : "");
  let lastFocus = 0;
  $effect(() => {
    if (focusToken && focusToken !== lastFocus) {
      lastFocus = focusToken;
      card?.querySelector<HTMLButtonElement>("button.option, button.advance")?.focus();
      onfocused?.();
    }
  });
  // The field replaces the button that was just clicked, or opens under it, and the page's focus does not follow by itself.
  $effect(() => {
    if (memo.writing === -1 || !memo.focused) return;
    void tick().then(() => {
      const field = card?.querySelector<HTMLInputElement>("#choice-text");
      field?.focus();
      // The card scrolls inside itself, and the box it just opened must not sit below the fold.
      field?.scrollIntoView({ block: "nearest" });
    });
  });
  // A screen too short for the dialog scrolls its top away for good.
  const hidden = $derived(choice.hidden ?? 0);
  const lost = $derived(choice.cursor === -1);
  // Nothing on screen says where the highlight is in a multi-select, so no tap can be placed until it shows.
  const stuck = $derived(lost && choice.multi);
  const notice = $derived(hidden === 1 ? "The first option is off the top of this screen." : `The first ${hidden} options are off the top of this screen.`);
  const freeIndex = $derived(choice.options.findIndex((option) => option.freeText));
  // A harness's own Next row rides in the pinned footer, so a long list never scrolls it away.
  const advance = $derived(advanceIndex(choice));
  const echo = $derived(echoIndex(choice));
  // A multi-select's Next applies the picks first, so it is the card's one submit and the list has no row for it.
  const next = $derived(nextRowIndex(choice));
  const nextLabel = $derived(next === -1 ? "" : (choice.options[next]?.label ?? ""));
  // Claude Code draws that row without a number, so the rows after it count one fewer than their place in the list.
  const shown = (index: number): number => choice.options[index]?.number ?? index + 1 - (next !== -1 && next < index ? 1 : 0);
  const rows = $derived(choice.options.flatMap((_, index) => (index === next ? [] : [index])));
  // A question with previews shows one box, on the option the seat's highlight is on.
  const previews = $derived(choice.options.some((option) => option.preview !== undefined));
  const previewable = (index: number): boolean => choice.options[index]?.held !== undefined || (previews && !choice.multi && !choice.options[index]?.freeText && !isChatRow(choice.options[index]));
  // Which held preview is open. A screen dialog's box follows the seat's highlight instead.
  let open = $state(-1);
  const boxText = (index: number): string | undefined => choice.options[index]?.preview ?? (open === index ? choice.options[index]?.held : undefined);
  const note = $derived(memo.note.trim());

  // A Preview press waits for the seat to redraw with the box on the option, then brings the box into view.
  const shownAt = $derived(choice.options.findIndex((option) => option.preview !== undefined));
  let peeked = -1;
  const showBox = (): Promise<void> => tick().then(() => card?.querySelector(".box")?.scrollIntoView({ block: "nearest" }));
  $effect(() => {
    if (peeked === -1 || shownAt !== peeked) return;
    peeked = -1;
    void showBox();
  });

  function peek(index: number): void {
    if (choice.options[index]?.held !== undefined) {
      open = open === index ? -1 : index;
      if (open === index) void showBox();
    } else if (shownAt === index) void showBox();
    else {
      peeked = index;
      onpreview?.(index);
    }
  }

  async function openNote(): Promise<void> {
    memo.noting = true;
    await tick();
    card?.querySelector<HTMLInputElement>("#choice-note")?.focus();
  }

  // A press on a button takes focus from the composer, the keyboard closes and the card moves under the tap.
  function holdComposer(event: MouseEvent): void {
    if (document.activeElement?.id === "composer-input" && (event.target as Element).closest("button")) event.preventDefault();
  }

  function pick(index: number): void {
    if (choice.multi) {
      memo.picked = memo.picked.includes(index) ? memo.picked.filter((each) => each !== index) : [...memo.picked, index];
      memo.writing = choice.options[index]?.freeText && memo.picked.includes(index) ? index : choice.options[index]?.freeText ? -1 : memo.writing;
      if (memo.writing !== -1) memo.focused = true;
      return;
    }
    if (choice.options[index]?.freeText) {
      memo.writing = index;
      memo.focused = true;
      return;
    }
    onanswer([index], undefined, note && takesNote(choice, index) ? note : undefined);
  }

  // The box beside Answer is about 150px on a phone, so its hint has to be short there.
  const placeholder = $derived(narrow ? "Your own answer" : "Type your own answer");

  // A field taken out of the page fires no blur worth believing, so only a field still there was left on purpose.
  function leave(event: FocusEvent): void {
    if ((event.currentTarget as HTMLElement).isConnected) memo.focused = false;
  }

  function submitText(event: SubmitEvent): void {
    event.preventDefault();
    if (memo.text.trim()) onanswer([memo.writing], memo.text.trim());
  }

  function submitMulti(): void {
    const typed = freeIndex !== -1 && memo.picked.includes(freeIndex) ? memo.text.trim() : undefined;
    onanswer([...memo.picked].sort((a, b) => a - b), typed);
  }

  function keys(event: KeyboardEvent): void {
    if (locked && !(event.key === "Escape" && !cancelLocked)) return;
    const card = (event.currentTarget as HTMLElement).closest(".card");
    const buttons = [...(card?.querySelectorAll<HTMLButtonElement>("button.option, button.advance") ?? [])];
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const digit = Number(event.key);
    if (hidden === 0 && Number.isInteger(digit) && digit >= 1 && digit <= rows.length) {
      event.preventDefault();
      pick(rows[digit - 1]!);
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const next = at === -1 ? 0 : (at + (event.key === "ArrowDown" ? 1 : -1) + buttons.length) % buttons.length;
      buttons[next]?.focus();
    } else if (choice.multi && event.key === "Enter" && (memo.picked.length || next !== -1)) {
      // Space toggles an option, Enter submits, as checkboxes do.
      event.preventDefault();
      submitMulti();
    } else if (event.key === "Escape" && choice.cancellable) {
      event.preventDefault();
      oncancel();
    }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="card" class:folded aria-labelledby="choice-question" data-writing={memo.writing !== -1} bind:this={card} onmousedown={holdComposer} use:backCloses={sheet && (() => (memo.collapsed = true))}>
  <div class="body">
    <p class="asker">
      <span>{identity} {choice.waiting ? "is waiting on Enter" : "is asking"}{#if choice.header}<span class="chip">{choice.header}</span>{/if}{#if choice.step}<span class="chip">{choice.step}</span>{/if}{#if locked}<span class="chip">{lockedLabel}</span>{/if}</span>
      {#if foldable}<button type="button" class="button fold" aria-expanded={!folded} onclick={() => (memo.collapsed = !memo.collapsed)}>{folded ? "Show question" : "Minimize"}</button>{/if}
    </p>
  {@render also?.()}
  {#if permission && !folded}
    <div class="permission">
      {#if permission.title}<p class="ptitle">{permission.title}</p>{/if}
      <!-- A scrolling box must take the keyboard, or a long script cannot be read without a pointer. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      {#if permission.script.length}<pre class="script" tabindex="0" aria-label={`${permission.title || "Command"}, in full`}>{permission.script.join("\n")}</pre>{/if}
      {#if permission.reason}<p class="reason">{permission.reason}</p>{/if}
      {#if waited !== null || blockIn !== null}
        <p class="clock" class:soon={blockIn !== null && blockIn <= 15}>
          {#if waited !== null}<span>Waiting {clock(waited)}</span>{/if}
          {#if blockIn !== null}<span>{blockIn === 0 ? "Blocking now" : `Blocks itself in ${clock(blockIn)}`}</span>{/if}
        </p>
      {/if}
    </div>
  {/if}
  <h2 id="choice-question" class="th-heading th-heading--sm" class:peek={folded}><UtcText text={(permission ? permission.ask : "") || choice.question || (hidden ? "The question is off the top of this screen" : "Pick one")} /></h2>
  {#if !folded}
  {#if hidden}<p class="notice" role="note">{notice}{stuck ? " The highlight is up there too." : ""}</p>{/if}
  {#if tabs}
    <div class="tabs">
      {#if progress}<p class="progress">{progress}</p>{/if}
      <div class="tabrow" role="group" aria-label="Questions">
        {#each tabs.tabs as tab, index (index)}
          <button type="button" class="tab" class:current={index === tabs.current} aria-current={index === tabs.current ? "step" : undefined} aria-label={tab.answered ? `${tab.label}, answered` : tab.label} disabled={locked} onclick={() => ontab?.(index)}>
            {#if tab.answered}<span class="done" aria-hidden="true">✓</span>{/if}{tab.label}
          </button>
        {/each}
      </div>
    </div>
  {/if}
  {#if choice.multi && !stuck}<p class="hint">Pick any, then {next === -1 ? "submit" : nextLabel.toLowerCase()}.</p>{/if}
  {#if !choice.waiting}
  <ol hidden={stuck}>
    {#each choice.options as option, index (index)}
      {#if index !== advance && index !== next && index !== echo}
      <li class:row={previewable(index)}>
        {#if memo.writing === index && !choice.multi}
          <form class="write" onsubmit={submitText}>
            <label for="choice-text" class="visually-hidden">Your own answer</label>
            <!-- svelte-ignore a11y_autofocus -->
            <input id="choice-text" class="th-input" bind:value={memo.text} placeholder={placeholder} autocomplete="off" onfocus={() => (memo.focused = true)} onblur={leave} autofocus />
            <button class="button primary" type="submit" disabled={!memo.text.trim()}>Answer</button>
          </form>
        {:else}
          <button class="option th-option" disabled={locked || (lost && option.freeText)} aria-pressed={choice.multi ? memo.picked.includes(index) : undefined} onclick={() => pick(index)} onkeydown={keys}>
            <span class="number" aria-hidden="true">{choice.multi && memo.picked.includes(index) ? "✓" : shown(index)}</span>
            <span class="text">
              <span class="label"><UtcText text={option.freeText ? "Something else…" : option.label} />{#if option.recommended}<span class="chip">Recommended</span>{/if}</span>
              {#if option.description}<span class="description"><UtcText text={option.description} /></span>{:else if lost && option.freeText}<span class="description">Move the highlight onto this row to type.</span>{/if}
            </span>
          </button>
          {#if previewable(index)}
            <button type="button" class="button peek-option" aria-label={`Preview ${option.label}`} aria-pressed={boxText(index) !== undefined} disabled={option.held === undefined && (locked || lost)} onclick={() => peek(index)}>Preview</button>
            {#if boxText(index) !== undefined}
              <div class="preview">
                <p class="caption" aria-hidden="true">Preview</p>
                <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                <div class="box" role="region" tabindex="0" aria-label={`Preview of ${option.label}`}><pre>{boxText(index)}</pre></div>
              </div>
            {/if}
          {/if}
          {#if choice.multi && memo.writing === index}
            <label for="choice-text" class="visually-hidden">Your own answer</label>
            <!-- svelte-ignore a11y_autofocus -->
            <input id="choice-text" class="th-input multi-text" bind:value={memo.text} placeholder={placeholder} autocomplete="off" onfocus={() => (memo.focused = true)} onblur={leave} autofocus />
          {/if}
        {/if}
      </li>
      {/if}
    {/each}
  </ol>
  {#if choice.notes && !stuck}
    <div class="note">
      {#if memo.noting}
        <label for="choice-note">Note with your answer</label>
        <input id="choice-note" class="th-input" bind:value={memo.note} placeholder="Goes with the option you pick" autocomplete="off" disabled={locked} />
        <p class="hint">Sent with the option you pick, except Chat about this.</p>
      {:else}
        <button type="button" class="button note-open" disabled={locked} onclick={openNote}>{memo.note ? "Edit note" : "Add a note"}</button>
      {/if}
    </div>
  {/if}
  {/if}
  <p class="keys" aria-hidden="true" hidden={stuck || hidden > 0 || choice.waiting}>
    {choice.multi ? `1 to ${rows.length} to pick // Enter to ${next === -1 ? "submit" : nextLabel.toLowerCase()}` : `1 to ${choice.options.length} to answer`}{choice.cancellable ? " // Esc to cancel" : ""}
  </p>
  {/if}
  </div>
  {#if !folded}
  <div class="actions">
    {#if choice.waiting}
      <button class="button primary advance" disabled={locked} onclick={() => pick(0)} onkeydown={keys}>{choice.options[0]?.label}</button>
    {:else if advance !== -1 && !stuck}
      <button class="button primary advance" disabled={locked} onclick={() => pick(advance)} onkeydown={keys}>{choice.options[advance]?.label}</button>
    {/if}
    {#if stuck}
      <button class="button primary" disabled={locked} onclick={() => onmove?.()}>Move highlight down</button>
    {:else if choice.multi && next !== -1}
      <button class="button primary advance" onclick={submitMulti} disabled={locked}>{nextLabel}</button>
    {:else if choice.multi}
      <button class="button primary" onclick={submitMulti} disabled={locked || memo.picked.length === 0}>Submit {memo.picked.length || ""}</button>
    {/if}
    {#if choice.cancellable}
      <button class="button" disabled={cancelLocked} onclick={oncancel} onkeydown={keys}>Cancel</button>
    {/if}
  </div>
  {/if}
</section>

<style>
  /* The question and options scroll inside the card, the buttons never do: the overlay bounds the height. */
  .card { margin: 0 12px; border-radius: 12px; border: 1px solid var(--brand); background: var(--raised); display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
  .body {
    flex: 1 1 auto; min-height: 0; overflow-y: auto; padding: 16px; display: flex; flex-direction: column; gap: 12px;
    /* Shadows that show only on the side with more to scroll to. */
    background:
      linear-gradient(var(--raised) 30%, transparent) top / 100% 24px local no-repeat,
      linear-gradient(transparent, var(--raised) 70%) bottom / 100% 24px local no-repeat,
      radial-gradient(farthest-side at 50% 0, rgb(0 0 0 / 0.55), transparent) top / 100% 10px scroll no-repeat,
      radial-gradient(farthest-side at 50% 100%, rgb(0 0 0 / 0.55), transparent) bottom / 100% 10px scroll no-repeat;
  }
  .asker { margin: 0; display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; letter-spacing: 0.08em; text-transform: uppercase; color: var(--brand); }
  .fold { flex: none; letter-spacing: 0; text-transform: none; }
  .fold:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .tabs { display: flex; flex-direction: column; gap: 6px; }
  .progress { margin: 0; font-size: 12px; color: var(--muted); }
  .tabrow { display: flex; gap: 6px; overflow-x: auto; scrollbar-width: none; }
  .tab { flex: none; min-height: 36px; padding: 0 12px; display: inline-flex; align-items: center; gap: 6px; border-radius: 999px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 13px var(--font-body); }
  .tab.current { border-color: var(--brand); background: var(--selected); }
  .tab:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .done { color: var(--brand); }
  @media (pointer: coarse) { .tab { min-height: 44px; } }
  .card.folded .body { padding: 6px 12px 10px; gap: 2px; overflow: hidden; background: none; }
  .peek { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-size: 14px; font-weight: 400; }
  .chip { margin-left: 10px; padding: 2px 8px; border-radius: 999px; border: 1px solid var(--chip-line); color: var(--text-soft); text-transform: none; letter-spacing: 0; }
  h2 { white-space: pre-line; overflow-wrap: anywhere; }
  .permission { display: flex; flex-direction: column; gap: 8px; }
  .ptitle { margin: 0; font-size: 13px; font-weight: 600; letter-spacing: 0.04em; color: var(--text-soft); }
  /* Drawn as the harness drew it: line breaks kept, scrolling sideways instead of rewrapping, so a flag or quote is never cut by the card. */
  .script { margin: 0; padding: 10px 12px; max-height: 40vh; overflow: auto; border-radius: 8px; border: 1px solid var(--chip-line); background: var(--terminal); color: var(--text); font: 13px/1.45 var(--font-mono); white-space: pre; }
  .script:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .reason { margin: 0; font-size: 15px; font-weight: 600; color: var(--text); }
  .clock { margin: 0; display: flex; flex-wrap: wrap; gap: 4px 16px; font: 13px var(--font-mono); color: var(--muted); }
  .clock.soon span:last-child { color: var(--brand); font-weight: 600; }
  .hint { margin: 0; font-size: 13px; color: var(--muted); }
  .notice { margin: 0; padding: 8px 10px; border-radius: 8px; border: 1px solid var(--chip-line); font-size: 13px; color: var(--text-soft); }
  ol[hidden], .keys[hidden] { display: none; }
  ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  /* The row is a th-option, so its box, check and checked fill come from controls.css. */
  .option { width: 100%; font: inherit; text-align: left; }
  /* Plain :focus too, since focus set by script may not count as visible. */
  .option:focus { outline: 2px solid var(--brand); outline-offset: 2px; border-color: var(--brand); background: var(--selected); }
  .number { flex: none; width: 22px; height: 22px; border-radius: 6px; display: inline-flex; align-items: center; justify-content: center; font: 12px var(--font-mono); color: var(--brand); border: 1px solid var(--chip-line); }
  [aria-pressed="true"] .number { background: var(--brand); color: var(--brand-ink); }
  .text { display: flex; flex-direction: column; gap: 2px; }
  .label { font-weight: 600; }
  .label .chip { margin-left: 8px; font-size: 11px; white-space: nowrap; vertical-align: 1px; }
  .description { font-size: 13px; color: var(--muted); }
  .row { display: flex; flex-wrap: wrap; gap: 8px; align-items: stretch; }
  .row .option { flex: 1 1 0; min-width: 0; width: auto; }
  .peek-option { flex: none; min-width: 44px; padding: 0 12px; }
  .peek-option[aria-pressed="true"] { border-color: var(--brand); color: var(--brand); }
  .peek-option:focus-visible, .box:focus-visible, .note input:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  /* The box's text is wrapped as the harness drew it, so it scrolls sideways at a phone's width and never rewraps. */
  .preview { flex: 1 0 100%; margin: 0; min-width: 0; }
  .preview .caption { margin: 0 0 4px; font-size: 12px; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  .box { padding: 8px 10px; max-height: 40vh; overflow: auto; border-radius: 8px; border: 1px solid var(--chip-line); background: var(--terminal); color: var(--text); font: 12px/1.4 var(--font-mono); }
  .box pre { margin: 0; font: inherit; white-space: pre; }
  .note { display: flex; flex-direction: column; gap: 6px; }
  .note label { font-size: 13px; color: var(--text-soft); }
  .note input { width: 100%; }
  .note-open { align-self: flex-start; }
  @media (pointer: coarse) { .peek-option { min-height: 44px; } }
  .write { display: flex; gap: 8px; }
  .write input, .multi-text { flex: 1; border-color: var(--brand); }
  .multi-text { margin-top: 6px; width: 100%; }
  .actions { flex: none; display: flex; flex-wrap: wrap; gap: 8px; padding: 0 16px 16px; }
  .actions:empty { display: none; }
  .body:has(+ .actions:not(:empty)) { padding-bottom: 12px; }
  .keys { margin: 0; font: 12px var(--font-mono); color: var(--muted); }
  button:disabled { opacity: 0.5; cursor: default; }
  /* Short screens, a keyboard up: two lines for the question, one per description. The full text stays for a screen reader. */
  @media (max-height: 560px) {
    h2:not(.peek), .description { flex: none; display: -webkit-box; -webkit-box-orient: vertical; overflow: hidden; }
    h2:not(.peek) { -webkit-line-clamp: 2; line-clamp: 2; }
    .description { -webkit-line-clamp: 1; line-clamp: 1; }
  }
  /* A phone keeps the same boxes as the desktop, and only drops the keyboard hint. */
  @media (max-width: 480px) {
    .keys { display: none; }
  }
  /* A phone's sheet (COI-4955): the whole screen, nothing cut short, Answer and Cancel pinned. */
  :global([data-sheet="true"]) .card { flex: 1 1 auto; margin: 0; border: 0; border-radius: 0; }
  :global([data-sheet="true"]) h2:not(.peek), :global([data-sheet="true"]) .description { display: block; overflow: visible; -webkit-line-clamp: unset; line-clamp: unset; }
  /* The way out stays on screen when the typed-in box scrolls the card. */
  :global([data-sheet="true"]) .asker { position: sticky; top: -14px; z-index: 1; margin-block: -14px -4px; padding-block: 8px 4px; background: var(--raised); }
  :global([data-sheet="true"]) .write { scroll-margin-block: 8px; }
  :global([data-sheet="true"]) .write input { scroll-margin-block: 8px; }
  .card { animation: lift-in 200ms var(--ease-arrive); }
  .note input, .preview { animation: fade-in 150ms var(--ease-arrive); }
</style>
