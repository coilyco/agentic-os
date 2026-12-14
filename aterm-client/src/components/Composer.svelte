<script lang="ts">
  import Moss from "./Moss.svelte";
  import SeamVine from "./SeamVine.svelte";
  import { spotSeed } from "../lib/vine";
  import { backCloses } from "../lib/back.svelte";
  import { onMount, tick, untrack } from "svelte";
  import { restoreRefused } from "../lib/drafts";
  import { replyAge } from "../lib/last-reply";
  import { draftKey } from "../lib/draft-store";
  import { clearSends, jumpTo, newer, NOT_WALKING, older, onFirstLine, onLastLine, recentSends, recordSend, type Entry, type Walk } from "../lib/send-history";
  import { keepOnly, loadSendImages, saveSendImages } from "../lib/history-images";
  import { ESCAPE, HOLD_MS, INTERRUPT, showStop } from "../lib/stop";
  import { findMention, insertMention, mentionMatches } from "../lib/mentions";
  import { channelMatches, findChannel, withChannelRefs } from "../lib/channels";
  import { emojiMatches, findEmoji, type EmojiMatch } from "../lib/emoji";
  import type { DiscordChannel, HostConnection, LinkedSeat, MediaChannel, Session } from "../lib/protocol";
  import type { MediaItem } from "../lib/media";
  import { toBody } from "../lib/to-body";
  import MediaViewer from "./MediaViewer.svelte";
  import Unlock from "./Unlock.svelte";
  import BangHint from "./BangHint.svelte";
  import { seatHint, startsWithBang } from "../lib/bang";
  import type { Place } from "../lib/build";
  import { typingNotice, type Typing } from "../lib/typing";
  import { anchorAt, dictationAvailable, placeSpeech, startDictation, type Anchor, type Session as Dictation } from "../lib/dictation";
  import { isImageType, prepare, uploadAll, uploadLine, type Channels, type Progress } from "../lib/attach";
  import { attachNote, chipLabel, formatSize, isImagePath, pastedImages, pickerAccept } from "../lib/images";
  import { enterSends } from "../lib/enter-sends.svelte";
  import { deliver, rememberPicture } from "../lib/share-send";
  import { newSendId } from "../lib/compose";
import { flushHeld, later } from "../lib/send-outbox";
  import { inAndroidApp } from "../lib/open-external";
  import { takeBack } from "../lib/pending-sends.svelte";
  import { cacheKey } from "../lib/transcript-cache";

  // `sessions` is the list the sidebar holds, so `@` completion adds no daemon verb.
  // `offline` is the host not answering: the draft stays editable and Send waits, since a frame typed into a dead link is lost.
  // `draft` and `ondraft` keep the text outside this component, so a seat change or a remount does not take it. `onsent` says a send left.
  // `dialogOpen` is a dialog open on the seat: typed text would answer it or dismiss it, so Send waits and the message stays as a draft (COI-3322).
  // `reading` is a phone on its side, where height is scarce: the composer is one row (COI-3371).
  // `saveddraft` reads a newer copy of the words once, for a draft local storage lost (COI-3619).
  // `savedimages` reads the images kept for this draft once, and `onimages` hands over the chips each time they change (COI-3582).
  let { connection, session, sessions = [], refusedAt = 0, typing = { allowed: true }, offline = false, dialogOpen = false, enterOnly = false, reading = false, draft = "", ondraft, saveddraft, savedimages, onimages, onsent, onfocuschange, place, working = false, busy = false, pending, hostId = "" }: {
    connection: HostConnection;
    session: Session;
    sessions?: readonly Session[];
    typing?: Typing;
    /** When the daemon last answered this seat's input with its lock. The send comes back (COI-4409). */
    refusedAt?: number;
    offline?: boolean;
    dialogOpen?: boolean;
    /** The open dialog asks nothing and waits on Enter, so the note says Continue, not an answer (COI-3680). */
    enterOnly?: boolean;
    reading?: boolean;
    draft?: string;
    ondraft?: (text: string) => void;
    saveddraft?: () => Promise<string | undefined>;
    savedimages?: () => Promise<File[]>;
    onimages?: (files: File[]) => Promise<"kept" | "too_big" | "off">;
    onsent?: () => void;
    /** Whether the field has focus, for chrome that gives way to the keyboard. */
    onfocuschange?: (focused: boolean) => void;
    /** Where the page unlocks from, which changes what a locked device is told. */
    place?: Place | "reopen";
    /** The seat is busy, so an empty field offers Stop in Send's place. */
    working?: boolean;
    /** The seat's `state` is working, the value the sidebar's spinner reads. The field stays open to typing. */
    busy?: boolean;
    /** Where a send shows in the transcript before the harness writes it (COI-3690). */
    pending?: { note(session: string, text: string, images: number, paths: string[], sendId?: string): number; cancel(id: number): void };
    /** Keys this device's send history with the seat's, as drafts are (COI-3691). */
    hostId?: string;
  } = $props();

  let text = $state(untrack(() => draft));
  // Saving waits for the saved words, so an empty box at mount never clears their mirror (COI-3619).
  let wordsRead = $state(!untrack(() => saveddraft));
  $effect(() => {
    if (wordsRead) ondraft?.(text);
  });
  // Input has no reply, so a lock that follows a send moments later is that send refused, and its text comes back.
  let lastSent: { body: string; at: number } | null = null;
  // A refused send takes its images back with its text, since a screenshot may not be one to take twice.
  let lastImages: File[] = [];
  let lastPending: number | undefined;
  // Past sends for this seat, newest first. Recorded at press, so a swallowed send is still here.
  const historyKey = $derived(draftKey(hostId, session.id));
  let sends = $state<Entry[]>(untrack(() => recentSends(draftKey(hostId, session.id))));
  let walk = $state<Walk>(NOT_WALKING);
  let historyOpen = $state(false);
  // Chips hold the files until Send. Nothing goes to the host for an image that is never sent.
  let chips = $state<{ id: number; file: File; url: string }[]>([]);
  let nextChip = 0;
  const NOT_KEPT = "These images will not be kept if the page closes. They stay here until you send them.";
  // Saving waits for the read, so an empty box at mount never clears what is about to come back.
  let imagesRead = $state(false);
  onMount(() => {
    const first = text;
    void (saveddraft?.() ?? Promise.resolve(undefined)).then((back) => {
      if (back && text === first) text = back;
      wordsRead = true;
    });
    void (savedimages?.() ?? Promise.resolve<File[]>([])).then((files) => {
      if (files.length) {
        take(files);
        status = `${files.length === 1 ? "An image" : `${files.length} images`} from your draft came back. ${chips.length} waiting.`;
      }
      imagesRead = true;
    });
  });
  // Only pictures are kept with a draft, so a video never fills this device's storage.
  const pictures = (files: readonly File[]): File[] => files.filter((file) => isImageType(file.type));
  $effect(() => {
    const files = pictures(chips.map((chip) => chip.file));
    if (!imagesRead) return;
    void onimages?.(files).then((kept) => {
      if (kept !== "kept") imageInfo = NOT_KEPT;
      else if (imageInfo === NOT_KEPT) imageInfo = "";
    });
  });
  // The reason an image was left out or an upload failed. It stays on screen, since a refused paste is otherwise silent.
  let imageNote = $state("");
  // Said, not refused: an image was shrunk to fit, or the seat's harness will not attach one.
  let imageInfo = $state("");
  let resizing = $state(false);
  let uploading = $state.raw<Progress | null>(null);
  let cancel: AbortController | null = null;
  // Read at each use: a welcome can add a channel after the composer is up.
  const uploadChannels = (): Channels => ({ images: connection.images, files: connection.files });
  const takesFiles = $derived(connection.files !== undefined);
  let dropping = $state(false);
  let picker = $state<HTMLInputElement>();
  let kept = $state(false);
  let sentFlash = $state(false);
  let flashTimer: ReturnType<typeof setTimeout> | undefined;
  let status = $state("");
  let caret = $state(0);
  let active = $state(0);
  // The `@` whose menu Escape closed. Typing again opens it, so a dismissal is never a lockout.
  let dismissedAt = $state<number | null>(null);
  let field = $state<HTMLTextAreaElement>();
  // Words put back from a send the link dropped come in ahead of anything typed since (COI-3987).
  $effect(() => {
    const back = takeBack(cacheKey(hostId, session.id));
    if (back === undefined) return;
    untrack(() => {
      text = text ? `${back}\n${text}` : back;
      status = "Your message is back here. Send it again when the host is back.";
      field?.focus();
    });
  });
  // The lock lifting is news to say aloud, and the unlock button that held focus is gone.
  let unlocked = $state("");
  let wasLocked = false;
  // A lock that arrives with a redial is not a refusal: the words only come back when the
  // daemon answered that input with its lock, so a send the link outlived stays sent.
  let seenRefusal = untrack(() => refusedAt);
  $effect(() => {
    if (refusedAt === seenRefusal) return;
    seenRefusal = refusedAt;
    untrack(() => {
      const back = restoreRefused(text, lastSent, Date.now());
      if (!back.restored) return;
      text = back.draft;
      kept = true;
      // Its words are back in the field, so no entry should wait for it.
      if (lastPending !== undefined) pending?.cancel(lastPending);
      if (lastImages.length) take(lastImages);
      lastImages = [];
      lastSent = null;
      lastPending = undefined;
    });
  });
  // The link is back and may type: whatever fell due while it was away goes now.
  $effect(() => {
    if (typing.allowed && !offline) flushHeld();
  });
  $effect(() => {
    if (!typing.allowed) {
      wasLocked = true;
      unlocked = "";
    } else if (wasLocked) {
      kept = false;
      wasLocked = false;
      unlocked = "Unlocked. You can type again.";
      void tick().then(() => field?.focus());
    }
  });
  // The long hint wraps to four lines at 320px and, since the field sizes to its placeholder, takes the terminal's room. Its keys are no use on a touch screen.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px)").matches);
  // Touch is how a phone is told, not width: a narrow desktop window keeps Enter to send (COI-3514).
  let touch = $state(typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches);
  const returnSends = $derived(!touch || enterSends.on);
  onMount(() => {
    const query = matchMedia("(max-width: 720px)");
    const read = () => (narrow = query.matches);
    const coarse = matchMedia("(pointer: coarse)");
    const readTouch = () => (touch = coarse.matches);
    read();
    readTouch();
    query.addEventListener("change", read);
    coarse.addEventListener("change", readTouch);
    return () => {
      coarse.removeEventListener("change", readTouch);
      query.removeEventListener("change", read);
      onfocuschange?.(false);
      for (const chip of chips) URL.revokeObjectURL(chip.url);
    };
  });
  // The mic shows only where the app has a speech recognizer. Speech lands in the draft at the caret and stays editable until Send (COI-3460).
  let canDictate = $state(false);
  let dictating = $state(false);
  let dictation: Dictation | null = null;
  let dictAnchor: Anchor = { before: "", after: "" };
  // Typing mid-dictation takes the keyboard's side: the words so far stay and later speech is dropped.
  let dictDetached = false;
  void dictationAvailable().then((ready) => (canDictate = ready));
  onMount(() => () => void dictation?.cancel());

  function speech(words: string): void {
    if (dictDetached) return;
    const placed = placeSpeech(dictAnchor, words);
    text = placed.text;
    caret = placed.caret;
    void tick().then(() => field?.setSelectionRange(placed.caret, placed.caret));
  }

  async function toggleDictation(): Promise<void> {
    if (dictating) {
      status = "Finishing what you said.";
      await dictation?.stop();
      return;
    }
    const from = field?.selectionStart ?? text.length;
    dictAnchor = anchorAt(text, from, field?.selectionEnd ?? from);
    dictDetached = false;
    imageNote = "";
    status = "";
    try {
      dictating = true;
      dictation = await startDictation({
        onText: (words) => speech(words),
        onEnd: (note) => {
          dictating = false;
          dictation = null;
          status = note ?? "Dictation finished. Edit the text, then send.";
          if (note) imageNote = note;
          void tick().then(() => field?.focus());
        },
      });
      status = "Listening. Tap the mic again to stop.";
    } catch (error) {
      dictating = false;
      imageNote = error instanceof Error ? error.message : "Dictation would not start.";
    }
  }

  const HELD_NOTE = $derived(enterOnly ? "Not sent. The seat is waiting on Enter, and your message stays here until you press Continue." : "Not sent. A question is waiting for your answer, and your message stays here until you answer it.");

  const mention = $derived(findMention(text, caret));
  // Other hosts' seats, asked for as each `@` opens (COI-4787).
  let linked = $state.raw<{ from: unknown; seats: LinkedSeat[] } | null>(null);
  const mentionStart = $derived(mention?.start ?? null);
  $effect(() => {
    const from = connection;
    if (mentionStart === null) return;
    from?.linkedSeats?.().then((seats) => (linked = { from, seats }), () => {});
  });
  type Offer = { id: string; identity: string; role: string; host?: string };
  // This host's first, so a late answer never moves the highlighted row.
  const matches = $derived<Offer[]>(mention ? [...mentionMatches(sessions, mention.query), ...mentionMatches(linked?.from === connection ? linked.seats : [], mention.query)] : []);
  // `#channel`, asked for as each `#` opens and for a restored draft that holds one (COI-4508).
  const tag = $derived(mention ? null : findChannel(text, caret));
  let listed = $state.raw<{ from: unknown; channels: DiscordChannel[] } | null>(null);
  const tagStart = $derived(tag?.start ?? null);
  const hashed = $derived(text.includes("#"));
  $effect(() => {
    const from = connection;
    if (tagStart === null && !hashed) return;
    from?.discordChannels?.().then((channels) => (listed = { from, channels }), () => {});
  });
  const channels = $derived(listed?.from === connection ? listed.channels : []);
  const tagged = $derived(tag ? channelMatches(channels, tag.query) : []);
  // Which of two same-named channels was meant.
  const meantById = new Map<string, string>();
  // `:sparkles`, `#channel` and `@seat` share one list over the field and one set of keys (COI-4102).
  const shortcode = $derived(mention || tag ? null : findEmoji(text, caret));
  const emojis = $derived(shortcode ? emojiMatches(shortcode.query) : []);
  const token = $derived(mention ?? tag ?? shortcode);
  const count = $derived(mention ? matches.length : tag ? tagged.length : emojis.length);
  const open = $derived(token !== null && count > 0 && dismissedAt !== token.start);
  // Where a "!" draft runs, while it starts with one and no list is over the field (COI-3802).
  const bang = $derived(startsWithBang(text) && !open && !historyOpen ? seatHint(session.seat, session.identity) : "");
  const current = $derived(Math.min(active, Math.max(count - 1, 0)));
  // Every host's seats overflow the list, so it follows the arrow keys.
  $effect(() => {
    if (open) document.getElementById(`mention-${current}`)?.scrollIntoView?.({ block: "nearest" });
  });
  const note = $derived(
    !open
      ? status
      : mention
        ? `${count} live ${count === 1 ? "session matches" : "sessions match"}. Up and down choose, Tab or Enter inserts, Escape closes.`
        : tag
          ? `${count} ${count === 1 ? "channel matches" : "channels match"}. Up and down choose, Tab or Enter inserts, Escape closes.`
          : `${count} ${count === 1 ? "emoji matches" : "emoji match"}. Up and down choose, Tab or Enter inserts, Escape closes.`,
  );

  function take(files: File[]): void {
    for (const file of files) chips.push({ id: nextChip++, file, url: isImageType(file.type) ? URL.createObjectURL(file) : "" });
  }

  /** "an image", "2 images", or "a file" once anything else is among them. */
  function what(files: readonly File[]): string {
    const noun = files.every((file) => isImageType(file.type)) ? "image" : "file";
    return files.length === 1 ? `${noun === "image" ? "an" : "a"} ${noun}` : `${files.length} ${noun}s`;
  }

  async function addFiles(files: File[]): Promise<void> {
    if (files.length === 0) return;
    if (uploading || resizing) {
      imageNote = "Wait for the upload in progress, then add more.";
      return;
    }
    const limit = connection.images?.maxBytes;
    imageNote = "";
    imageInfo = "";
    resizing = limit !== undefined && files.some((file) => isImageType(file.type) && file.size > limit && file.type !== "image/gif");
    let prepared;
    try {
      prepared = await prepare(files, chips.length, uploadChannels());
    } finally {
      resizing = false;
    }
    const ready = prepared.ready as File[];
    take(ready);
    imageNote = prepared.refusal ?? "";
    const unkept = ready.some((file) => !isImageType(file.type)) ? "Files stay here until you send them, and are not kept if the page closes." : "";
    imageInfo = [prepared.info, unkept].filter(Boolean).join(" ");
    if (ready.length) status = `Added ${what(ready)}. ${chips.length} waiting.`;
  }

  // A pending image opens in the media viewer from this device's own file, and the chips stay as they are (COI-4009).
  let previewing = $state<string | null>(null);
  const previewItems = $derived<MediaItem[]>(chips.flatMap((chip, index) => (chip.url ? [{ id: String(chip.id), session: session.id, name: `Image ${index + 1}`, mime: chip.file.type, kind: "image" as const, size: chip.file.size }] : [])));
  const pendingFiles: MediaChannel = {
    read: async (item) => {
      const chip = chips.find((each) => String(each.id) === item.id);
      if (!chip) throw new Error("This image is no longer waiting to send.");
      return chip.file;
    },
  };

  function removeChip(id: number): void {
    if (uploading) return;
    const gone = chips.find((chip) => chip.id === id);
    if (gone) URL.revokeObjectURL(gone.url);
    chips = chips.filter((chip) => chip.id !== id);
    imageNote = "";
    imageInfo = "";
    status = `Removed ${gone ? what([gone.file]) : "an attachment"}. ${chips.length} waiting.`;
    void tick().then(() => field?.focus());
  }

  // The field is read only while images upload, so words pasted then wait and land after (COI-3461).
  let waiting = $state("");
  $effect(() => {
    if (uploading !== null || !waiting) return;
    untrack(() => {
      text += waiting;
      waiting = "";
    });
  });

  function pasted(event: ClipboardEvent): void {
    const images = pastedImages(event.clipboardData);
    const words = event.clipboardData?.getData("text/plain") ?? "";
    if (images.length > 0) {
      event.preventDefault();
      void addFiles(images);
    } else if (uploading !== null && words) {
      event.preventDefault();
      waiting += words;
      status = "Pasted words are waiting. They go in the box when the upload is done.";
    }
  }

  // A paste with nowhere to go, after a click on the transcript or a button moved focus, lands in
  // the message box rather than being dropped (COI-3461). Dictation tools type by pasting.
  async function strayPaste(event: ClipboardEvent): Promise<void> {
    if (!field || event.defaultPrevented) return;
    const target = event.target instanceof Element ? event.target : null;
    if (target?.closest("input, textarea, select, [contenteditable]:not([contenteditable='false']), .xterm")) return;
    if (document.querySelector("dialog[open], [aria-modal='true']")) return;
    const images = pastedImages(event.clipboardData);
    const words = (event.clipboardData?.getData("text/plain") ?? "").replace(/\r\n?/g, "\n");
    if (images.length === 0 && !words) return;
    event.preventDefault();
    if (images.length > 0 || uploading !== null) {
      pasted(event);
      field.focus();
      return;
    }
    const from = field.selectionStart;
    const to = field.selectionEnd;
    text = text.slice(0, from) + words + text.slice(to);
    status = "Pasted into the message box.";
    await tick();
    field.focus();
    field.setSelectionRange(from + words.length, from + words.length);
    typed();
  }

  function carriesFiles(event: DragEvent): boolean {
    return Array.from(event.dataTransfer?.types ?? []).includes("Files");
  }

  function dragOver(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    event.preventDefault();
    dropping = true;
  }

  function dragLeave(event: DragEvent): void {
    // Moving over a child fires a leave on the form too, so only leaving the form ends the cue.
    if (!(event.currentTarget as Node).contains(event.relatedTarget as Node | null)) dropping = false;
  }

  function dropped(event: DragEvent): void {
    if (!carriesFiles(event)) return;
    event.preventDefault();
    dropping = false;
    void addFiles(Array.from(event.dataTransfer?.files ?? []));
  }

  // A file let go beside the box would otherwise open in the browser, taking the page with it.
  function strayOver(event: DragEvent): void {
    if (event.defaultPrevented || !carriesFiles(event)) return;
    event.preventDefault();
    dropping = !document.querySelector("dialog[open], [aria-modal='true']");
  }

  function strayDrop(event: DragEvent): void {
    if (event.defaultPrevented || !carriesFiles(event)) return;
    event.preventDefault();
    dropping = false;
    if (document.querySelector("dialog[open], [aria-modal='true']")) return;
    void addFiles(Array.from(event.dataTransfer?.files ?? []));
  }

  function picked(): void {
    void addFiles(Array.from(picker?.files ?? []));
    if (picker) picker.value = "";
  }

  // A program in bracketed-paste mode takes the text as one paste, then the
  // Enter a beat later so it submits instead of landing as a newline.
  // Images upload first, one after another, and only then does anything reach the seat: a failed upload sends nothing and keeps the draft.
  // A press on a button takes focus from the field, the keyboard closes, the layout moves and the tap is lost (COI-3500).
  const keepFocus = (event: MouseEvent): void => event.preventDefault();

  async function send(): Promise<void> {
    const typed = text.trim();
    if (!typed && chips.length === 0) return;
    if (uploading || resizing) return;
    // The recall copy of the images, which the upload waits on so a reload never loses it (COI-3832).
    let kept: Promise<unknown> = Promise.resolve();
    // At the press and before any guard: whatever happens to the delivery, the words are kept.
    const files = pictures(chips.map((chip) => chip.file));
    if (typed || files.length > 0) {
      const seat = draftKey(hostId, session.id);
      const entry = recordSend(seat, typed, files);
      // The images sit beside the words, and any no entry points at is dropped.
      kept = entry.fresh && entry.id ? saveSendImages(seat, entry.id, files) : Promise.resolve();
      void kept.then(() => keepOnly(seat, recentSends(seat).flatMap((one) => (one.id ? [one.id] : []))));
      sends = recentSends(seat);
    }
    walk = NOT_WALKING;
    stashed = [];
    historyOpen = false;
    if (offline) {
      status = "Not sent. The host is reconnecting, and your message stays here.";
      return;
    }
    if (dialogOpen) {
      status = HELD_NOTE;
      return;
    }
    // Speech that lands after a send would bring the sent text back, so a send ends the session first.
    if (dictating) {
      dictDetached = true;
      void dictation?.cancel();
    }
    // The seat on screen may change while an upload is out, and this message still belongs to the one it was written for.
    const target = session;
    const sending = chips;
    const paths: string[] = [];
    if (sending.length > 0) {
      const to = uploadChannels();
      if (!to.images && !to.files) {
        imageNote = "Not sent. This host cannot take attachments. Remove them to send the text.";
        return;
      }
      imageNote = "";
      imageInfo = "";
      const abort = new AbortController();
      cancel = abort;
      try {
        uploading = { done: 0, total: sending.length, name: sending[0]!.file.name, sent: 0, bytes: sending[0]!.file.size };
        await kept;
        paths.push(...(await uploadAll(to, target.id, sending.map((chip) => chip.file), (at) => (uploading = at), rememberPicture, abort.signal)));
      } catch (error) {
        const why = error instanceof Error && error.message ? error.message : "The upload failed.";
        imageNote = `${abort.signal.aborted ? why : `Not sent. ${why}`} Your message and attachments stay here.`;
        return;
      } finally {
        uploading = null;
        cancel = null;
      }
      if (offline) {
        status = "Not sent. The host is reconnecting, and your message stays here.";
        return;
      }
      // A dialog may have opened while the images went up.
      if (dialogOpen) {
        status = HELD_NOTE;
        return;
      }
    }
    if (!typed && paths.length === 0) return;
    // The seat reads which channel each `#name` is. History keeps what was typed (COI-4508).
    const said = withChannelRefs(typed, channels, meantById);
    // Before the first byte leaves, so it shows in the transcript on the next frame.
    // A host with `compose` types it itself, so one frame is the whole send (COI-4414).
    const sendId = connection.canCompose && connection.compose ? newSendId() : undefined;
    lastPending = said || paths.length > 0 ? pending?.note(target.id, said, paths.length, paths, sendId) : undefined;
    const outboxKey = cacheKey(hostId, target.id);
    if (sendId) connection.compose?.(target.id, said, paths, sendId);
    else {
      deliver(
        {
          input: (id, data) => connection.input(id, data),
          later: (run, ms, final) => later(outboxKey, run, ms, () => connection.canType !== false, final),
        },
        target,
        said,
        paths,
        () => !dialogOpen,
      );
    }
    lastSent = { body: said, at: Date.now() };
    lastImages = sending.map((chip) => chip.file);
    for (const chip of sending) URL.revokeObjectURL(chip.url);
    chips = [];
    imageNote = "";
    imageInfo = (paths.some(isImagePath) && attachNote(target.seat)) || "";
    text = "";
    caret = 0;
    status = `Sent to ${target.identity}.`;
    sentFlash = true;
    clearTimeout(flashTimer);
    flashTimer = setTimeout(() => (sentFlash = false), 1500);
    onsent?.();
  }

  // A card waiting on a person or a host not answering is not the seat working, as the sidebar's row reads it.
  const ringing = $derived(busy && !dialogOpen && !offline);
  const stopping = $derived(showStop({ working, hasText: text.trim() !== "" || chips.length > 0, justSent: sentFlash, offline }));
  let holdTimer: ReturnType<typeof setTimeout> | undefined;
  let held = false;

  function press(key: string, name: string): void {
    connection.input(session.id, key);
    status = `Sent ${name} to ${session.identity}.`;
  }

  function holdStart(): void {
    held = false;
    clearTimeout(holdTimer);
    holdTimer = setTimeout(() => {
      held = true;
      press(INTERRUPT, "Control-C");
    }, HOLD_MS);
  }

  function holdEnd(): void {
    clearTimeout(holdTimer);
  }

  // A hold already sent Control-C, so the click that ends it sends nothing more.
  function tapStop(): void {
    if (held) held = false;
    else press(ESCAPE, "Escape");
  }

  function stopKey(event: KeyboardEvent): void {
    if (event.key !== "Enter" || !event.shiftKey) return;
    event.preventDefault();
    press(INTERRUPT, "Control-C");
  }

  function syncCaret(): void {
    caret = field?.selectionStart ?? text.length;
  }

  function typed(): void {
    if (dictating) {
      dictDetached = true;
      void dictation?.stop();
    }
    syncCaret();
    active = 0;
    dismissedAt = null;
  }

  // Escape and Android's Back both put the list away until the next keystroke.
  function closeList(): void {
    if (token) dismissedAt = token.start;
  }

  async function pick(chosen: Offer): Promise<void> {
    if (!mention) return;
    const next = insertMention(text, mention, chosen.id);
    text = next.text;
    caret = next.caret;
    active = 0;
    status = `Inserted ${chosen.id}.`;
    await tick();
    field?.focus();
    field?.setSelectionRange(next.caret, next.caret);
  }

  async function pickChannel(chosen: DiscordChannel): Promise<void> {
    if (!tag) return;
    meantById.set(chosen.name, chosen.id);
    const next = insertMention(text, tag, `#${chosen.name}`);
    text = next.text;
    caret = next.caret;
    active = 0;
    status = `Inserted channel ${chosen.name} on ${chosen.server}.`;
    await tick();
    field?.focus();
    field?.setSelectionRange(next.caret, next.caret);
  }

  async function pickEmoji(chosen: EmojiMatch): Promise<void> {
    if (!shortcode) return;
    const next = insertMention(text, shortcode, chosen.emoji);
    text = next.text;
    caret = next.caret;
    active = 0;
    status = `Inserted ${chosen.name.replaceAll("_", " ")} emoji.`;
    await tick();
    field?.focus();
    field?.setSelectionRange(next.caret, next.caret);
  }

  function choose(index: number): void {
    if (mention) {
      const chosen = matches[index];
      if (chosen) void pick(chosen);
      return;
    }
    if (tag) {
      const chosen = tagged[index];
      if (chosen) void pickChannel(chosen);
      return;
    }
    const chosen = emojis[index];
    if (chosen) void pickEmoji(chosen);
  }

  // Whether this logical line wraps in the field. The field's own height says nothing, since it never shrinks below three lines on a desktop.
  function wraps(line: string): boolean {
    if (!field) return false;
    const style = getComputedStyle(field);
    const room = field.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    const context = document.createElement("canvas").getContext("2d");
    if (!context) return line.length * 8 > room;
    context.font = style.font;
    return context.measureText(line).width > room;
  }

  // The draft's own images, set aside while a recalled send's images are in the field.
  let stashed: File[] = [];

  function releaseChips(): File[] {
    const files = chips.map((chip) => chip.file);
    for (const chip of chips) URL.revokeObjectURL(chip.url);
    chips = [];
    return files;
  }

  async function show(next: { text: string; walk: Walk; entry?: Entry }, note: string): Promise<void> {
    const leaving = walk.at === -1 && next.walk.at >= 0;
    const away = releaseChips();
    if (leaving) stashed = away;
    text = next.text;
    walk = next.walk;
    status = note;
    if (next.walk.at === -1) {
      take(stashed);
      stashed = [];
    } else if (next.entry?.images && next.entry.id) {
      const files = await loadSendImages(historyKey, next.entry.id);
      if (files.length) take(files);
      else status = `${note} Its ${next.entry.images === 1 ? "image is" : "images are"} no longer kept.`;
    }
    await tick();
    field?.setSelectionRange(text.length, text.length);
    syncCaret();
  }

  // Up from the first line recalls an older send, down from the last walks back, and past the newest the draft returns.
  function step(up: boolean): boolean {
    if (!field || uploading !== null) return false;
    const caret = field.selectionStart ?? 0;
    if (field.selectionEnd !== caret) return false;
    const next = up
      ? onFirstLine(text, caret, wraps(text.split("\n")[0] ?? "")) && older(sends, walk, text)
      : walk.at >= 0 && onLastLine(text, caret, wraps(text.split("\n").at(-1) ?? "")) && newer(sends, walk);
    if (!next) return false;
    void show(next, up ? "An earlier send. Down returns to your draft." : next.walk.at === -1 ? "Back to your draft." : "A later send.");
    return true;
  }

  const imageWords = (count: number): string => (count === 1 ? "1 image" : `${count} images`);

  async function recall(at: number): Promise<void> {
    const next = jumpTo(sends, walk, text, at);
    if (!next) return;
    historyOpen = false;
    await show(next, "An earlier send, in the field to edit and send again.");
    field?.focus();
  }

  async function backToDraft(): Promise<void> {
    const next = newer(sends, { ...walk, at: 0 });
    historyOpen = false;
    if (next) await show(next, "Back to your draft.");
    field?.focus();
  }

  function keydown(event: KeyboardEvent): void {
    if (event.isComposing) return;
    if (open && token) {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        active = (current + (event.key === "ArrowDown" ? 1 : count - 1)) % count;
        return;
      }
      if ((event.key === "Tab" && !event.shiftKey) || (event.key === "Enter" && !event.shiftKey)) {
        event.preventDefault();
        choose(current);
        return;
      }
      if (event.key === "Escape") {
        event.preventDefault();
        closeList();
        return;
      }
    }
    if ((event.key === "ArrowUp" || event.key === "ArrowDown") && !event.shiftKey && !event.altKey && !event.ctrlKey && !event.metaKey && step(event.key === "ArrowUp")) {
      event.preventDefault();
      return;
    }
    if (event.key === "Escape" && historyOpen) {
      event.preventDefault();
      historyOpen = false;
      return;
    }
    // On touch the return key is for a newline and the Send button sends, unless the device setting says otherwise.
    if (event.key === "Enter" && !event.shiftKey && returnSends) {
      event.preventDefault();
      void send();
    }
  }
</script>

<svelte:window onpaste={strayPaste} ondragover={strayOver} ondrop={strayDrop} ondragleave={(event) => { if (!event.relatedTarget) dropping = false; }} />

<p class="visually-hidden" role="status">{unlocked}</p>
{#if !typing.allowed}
  <div class="composer locked">
    <SeamVine seed={spotSeed(10)} edge="top" sides="end" reach={7} />
    <p role="status"><strong>Read only.</strong> {typingNotice(typing, place)}</p>
    {#if kept}
      <p class="kept" role="status"><strong>That message was not sent.</strong> It is kept as your draft and comes back here once typing is allowed again.</p>
    {/if}
    {#if text}<pre class="draft">{text}</pre>{/if}
    <Unlock />
  </div>
{:else}
<form
  class="composer"
  data-held={offline || (dialogOpen && (text.trim() !== "" || chips.length > 0)) ? "true" : undefined}
  class:dropping
  data-reading={reading}
  onsubmit={(event) => { event.preventDefault(); void send(); }}
  ondragover={dragOver}
  ondragleave={dragLeave}
  ondrop={dropped}
>
  <Moss seed={spotSeed(10)} />
  {#if uploading || resizing || imageNote || imageInfo || chips.length}
    <div class="attachments">
      {#if uploading}
        <div class="uploading">
          <p class="image-note" role="status">{uploadLine(uploading)} Nothing is sent until it is all up.</p>
          <button class="button" type="button" onmousedown={keepFocus} onclick={() => cancel?.abort()}>Cancel</button>
          {#if uploading.bytes > 0}<progress max={uploading.bytes} value={uploading.sent} aria-label={`Uploading ${uploading.name}`}></progress>{/if}
        </div>
      {:else if resizing}
        <p class="image-note" role="status">Shrinking the image to fit the host's {formatSize(connection.images?.maxBytes ?? 0)} limit.</p>
      {:else if imageNote}
        <p class="image-note warn" role="alert">{imageNote}</p>
      {:else if imageInfo}
        <p class="image-note" role="status">{imageInfo}</p>
      {/if}
      {#if chips.length}
        <ul class="chips" aria-label="Attachments to send">
          {#each chips as chip, index (chip.id)}
            <li class="chip" class:named={!chip.url}>
              {#if chip.url}
                <button class="chip-open" type="button" aria-label={`Preview image ${index + 1}`} onclick={() => (previewing = String(chip.id))}>
                  <img src={chip.url} alt="" />
                  <span class="chip-label">{chipLabel(index, chip.file.size)}</span>
                </button>
              {:else}
                <span class="chip-file">
                  <span class="chip-name">{chip.file.name}</span>
                  <span class="chip-size">{formatSize(chip.file.size)}</span>
                </span>
              {/if}
              <button class="chip-remove" type="button" aria-label={chip.url ? `Remove image ${index + 1}` : `Remove ${chip.file.name}`} disabled={uploading !== null} onmousedown={keepFocus} onclick={() => removeChip(chip.id)}>
                <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false"><path d="M6 6l12 12M18 6L6 18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
  {#if previewing !== null}
    <div {@attach toBody}>
      <MediaViewer channel={pendingFiles} items={previewItems} startId={previewing} seat="you" label="Image waiting to send" onclose={() => (previewing = null)} onseen={() => {}} />
    </div>
  {/if}
  {#if dialogOpen && (text.trim() || chips.length)}
    <p class="hold" role="status">{enterOnly ? "The seat is waiting on Enter. Press Continue, then send. Your message stays here." : "A question is waiting. Answer it, then send. Your message stays here."}</p>
  {/if}
  {#if canDictate}
    <!-- Same box as Add image. The field keeps focus on a press, so the keyboard stays and the layout holds still. -->
    <button class="add-image mic" class:listening={dictating} type="button" aria-label={dictating ? "Stop dictating" : "Dictate"} aria-pressed={dictating} title={dictating ? "Stop dictating" : "Dictate"} disabled={offline || uploading !== null} onmousedown={keepFocus} onclick={() => void toggleDictation()}>
      <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false"><rect x="9" y="3.5" width="6" height="11" rx="3" fill="none" stroke="currentColor" stroke-width="1.8" /><path d="M5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v2.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" /></svg>
    </button>
  {/if}
  {#if connection.images || takesFiles}
    <!-- The button is the way a phone attaches, and the way to one with no clipboard image. -->
    <input bind:this={picker} hidden type="file" accept={takesFiles ? undefined : pickerAccept(inAndroidApp())} multiple onchange={picked} />
    <button class="add-image" type="button" aria-label={takesFiles ? "Attach file" : "Add image"} title={takesFiles ? "Attach file" : "Add image"} disabled={uploading !== null || resizing || offline} onmousedown={keepFocus} onclick={() => picker?.click()}>
      {#if takesFiles}
        <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false"><path d="M19.5 11.5l-7.8 7.8a5 5 0 0 1-7-7l8.3-8.3a3.3 3.3 0 0 1 4.7 4.7l-8.3 8.3a1.7 1.7 0 0 1-2.4-2.4l7.6-7.6" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" /></svg>
      {:else}
        <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false"><rect x="3.5" y="4.5" width="17" height="15" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.8" /><circle cx="9" cy="10" r="1.6" fill="currentColor" /><path d="M4.5 17.5l4.5-4.5 3.5 3.5 3-3 4 4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" /></svg>
      {/if}
    </button>
  {/if}
  {#if historyOpen && sends.length > 0}
    <ul class="mentions history" id="composer-history" use:backCloses={() => (historyOpen = false)} aria-label="Recent sends">
      {#if walk.at >= 0}
        <li><button type="button" class="pick back" onmousedown={keepFocus} onclick={() => void backToDraft()}>Back to your draft</button></li>
      {/if}
      {#each sends as entry, index (entry.at)}
        <li><button type="button" class="pick" onmousedown={keepFocus} onclick={() => void recall(index)}><span class="words">{entry.text || imageWords(entry.images ?? 0)}{#if entry.text && entry.images} <span class="role">// {imageWords(entry.images)}</span>{/if}</span><span class="role">{replyAge(entry.at, Date.now())}</span></button></li>
      {/each}
      <li><button type="button" class="pick clear" onmousedown={keepFocus} onclick={() => { clearSends(historyKey); void keepOnly(historyKey, []); sends = []; walk = NOT_WALKING; historyOpen = false; status = "Cleared this seat's recent sends."; }}>Clear recent sends</button></li>
    </ul>
  {/if}
  {#if touch && sends.length > 0}
    <!-- A phone has no arrow keys. Same box as Add image, and the field keeps focus on a press so the keyboard stays. -->
    <button class="add-image" type="button" aria-label="Recent sends" aria-expanded={historyOpen} aria-controls="composer-history" title="Recent sends" onmousedown={keepFocus} onclick={() => (historyOpen = !historyOpen)}>
      <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true" focusable="false"><path d="M4.5 12a7.5 7.5 0 1 0 2.2-5.3M4.5 4.5v3.7h3.7M12 8v4.3l2.8 1.7" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" /></svg>
    </button>
  {/if}
  <div class="field" data-working={ringing}>
    <BangHint id="composer-bang" text={bang} />
    {#if open && !mention && !tag}
      <ul class="mentions" id="composer-mentions" role="listbox" aria-label="Emoji" use:backCloses={closeList}>
        {#each emojis as match, index (match.emoji)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            id={`mention-${index}`}
            class="mention emoji"
            class:active={index === current}
            role="option"
            aria-selected={index === current}
            onmousedown={(event) => { event.preventDefault(); void pickEmoji(match); }}
          >
            <span class="glyph" aria-hidden="true">{match.emoji}</span>
            <code class="shortcode">:{#each match.name.split("_") as part, at (at)}{#if at}_<wbr />{/if}{part}{/each}:</code>
          </li>
        {/each}
      </ul>
    {:else if open && tag}
      <ul class="mentions" id="composer-mentions" role="listbox" aria-label="Discord channels" use:backCloses={closeList}>
        {#each tagged as channel, index (channel.id)}
          <!-- The textarea keeps focus and the keyboard drives the list, so the options take no key events. -->
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            id={`mention-${index}`}
            class="mention"
            class:active={index === current}
            role="option"
            aria-selected={index === current}
            onmousedown={(event) => { event.preventDefault(); void pickChannel(channel); }}
          >
            <span class="who">#{channel.name}</span>
            <span class="host">{channel.server}</span>
          </li>
        {/each}
      </ul>
    {:else if open}
      <ul class="mentions" id="composer-mentions" role="listbox" aria-label="Live sessions" use:backCloses={closeList}>
        {#each matches as match, index (match.id)}
          <!-- The textarea keeps focus and the keyboard drives the list, so the options take no key events. -->
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li
            id={`mention-${index}`}
            class="mention"
            class:active={index === current}
            role="option"
            aria-selected={index === current}
            onmousedown={(event) => { event.preventDefault(); void pick(match); }}
          >
            <span class="who">{match.identity}</span>
            <span class="role">{match.role}</span>
            {#if match.host}<span class="host">on {match.host}</span>{/if}
            <code class="name">{match.id}</code>
          </li>
        {/each}
      </ul>
    {/if}
    <label for="composer-input" class="visually-hidden">Message {session.identity}</label>
    <!-- No combobox role: a dictation tool wants a plain text area (COI-3254). The list is aria-controls and activedescendant. -->
    <textarea
      id="composer-input"
      bind:this={field}
      bind:value={text}
      onkeydown={keydown}
      oninput={typed}
      onkeyup={syncCaret}
      onpaste={pasted}
      readonly={uploading !== null}
      onclick={syncCaret}
      onfocus={() => {
        syncCaret();
        onfocuschange?.(true);
      }}
      onblur={() => onfocuschange?.(false)}
      enterkeyhint={returnSends ? "send" : "enter"}
      aria-autocomplete="list"
      aria-controls={open ? "composer-mentions" : undefined}
      aria-describedby={[ringing && "composer-working", bang && "composer-bang"].filter(Boolean).join(" ") || undefined}
      aria-activedescendant={open ? `mention-${current}` : undefined}
      rows="1"
      placeholder={narrow || reading ? `Message ${session.identity}` : `Type or dictate to ${session.identity}. Enter sends, Shift+Enter for a new line, @ names a session, :name adds an emoji.${takesFiles ? " Paste a picture or drop any file to attach it." : connection.images ? " Paste or drop an image to attach it." : ""}`}
      autocomplete="off"
      spellcheck="true"
    ></textarea>
    <!-- Read with the field, never announced: the state flips with every burst of output. -->
    {#if ringing}<span id="composer-working" class="visually-hidden">{session.identity} is working. You can still type.</span>{/if}
  </div>
  {#if stopping}
    <!-- Focus stays in the field: a blur closes the keyboard, the layout moves, and the first tap on Stop is lost. -->
    <button
      class="button stop"
      type="button"
      aria-label={`Stop ${session.identity}. Sends Escape. Touch and hold, or Shift and Enter, sends Control-C.`}
      aria-keyshortcuts="Shift+Enter"
      onmousedown={(event) => event.preventDefault()}
      onpointerdown={holdStart}
      onpointerup={holdEnd}
      onpointerleave={holdEnd}
      onpointercancel={holdEnd}
      oncontextmenu={(event) => event.preventDefault()}
      onclick={tapStop}
      onkeydown={stopKey}
    >Stop</button>
  {:else}
    <button class="button primary" type="submit" onmousedown={keepFocus} disabled={(!text.trim() && chips.length === 0) || offline || dialogOpen || uploading !== null || resizing}>{offline ? "Waits for host" : dialogOpen && (text.trim() || chips.length) ? "Waits for answer" : uploading ? "Uploading" : sentFlash && !text.trim() && chips.length === 0 ? "Sent" : "Send"}</button>
  {/if}
  <p class="visually-hidden" role="status">{note}</p>
</form>
{/if}

<style>
  .composer { position: relative; display: flex; flex-wrap: wrap; gap: 10px; align-items: center; padding: 10px 12px; border-top: 1px solid var(--line); background: var(--ground); }
  /* Above the terminal, which overflows its row when the layout is squeezed. */
  .composer.locked { display: block; position: relative; z-index: 1; }
  .locked p { margin: 0; color: var(--text-soft); }
  .locked p + p { margin-top: 8px; }
  .kept { color: var(--warn-text); }
  .draft { margin: 8px 0 0; padding: 8px 10px; max-height: 6.5em; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; border: 1px solid var(--control-line); border-radius: 8px; background: var(--terminal); color: var(--text-soft); font: 14px/1.4 var(--font-body); }
  .field { position: relative; flex: 1; min-width: 96px; display: flex; flex-direction: column; }
  .composer.dropping { outline: 2px dashed var(--brand); outline-offset: -4px; }
  .add-image { flex: none; width: 44px; height: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: 1px solid var(--control-line); border-radius: 10px; background: var(--terminal); color: var(--text-soft); cursor: pointer; }
  .add-image:hover:not(:disabled) { color: var(--text); border-color: var(--brand); }
  .add-image.listening, .add-image.listening:hover:not(:disabled) { color: var(--brand-ink); background: var(--brand); border-color: var(--brand); }
  .add-image:focus-visible, .chip-remove:focus-visible, .chip-open:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .chip-open { min-width: 0; display: flex; align-items: center; gap: 8px; padding: 0; border: 0; border-radius: 6px; background: none; color: inherit; font: inherit; text-align: left; cursor: zoom-in; }
  .attachments { flex: 0 0 100%; min-width: 0; }
  .hold { flex: 0 0 100%; margin: 0; font-size: 14px; line-height: 1.4; color: var(--warn-text); }
  .image-note { margin: 0 0 8px; font-size: 14px; line-height: 1.4; color: var(--text-soft); }
  .image-note.warn { color: var(--warn-text); }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; margin: 0; padding: 0; list-style: none; }
  .chip { display: flex; align-items: center; gap: 8px; max-width: 100%; padding: 4px 4px 4px 4px; border: 1px solid var(--control-line); border-radius: 10px; background: var(--surface); }
  .chip-file { min-width: 0; display: flex; flex-direction: column; gap: 2px; padding: 4px 0 4px 8px; }
  .chip-name { max-width: 180px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
  .chip-size { font-size: 12px; color: var(--muted); }
  .uploading { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .uploading .image-note { flex: 1; min-width: 160px; }
  .uploading progress { width: 100%; height: 6px; accent-color: var(--brand); }
  .chip img { flex: none; width: 44px; height: 44px; object-fit: cover; border-radius: 6px; background: var(--terminal); }
  .chip-label { font-size: 13px; color: var(--text-soft); white-space: nowrap; }
  .chip-remove { flex: none; width: 44px; height: 44px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border: 0; border-radius: 8px; background: transparent; color: var(--text-soft); cursor: pointer; }
  .chip-remove:hover:not(:disabled) { color: var(--text); }
  textarea {
    flex: 1; min-width: 0; min-height: 44px; max-height: 40vh; field-sizing: content; resize: none;
    padding: 11px 14px; border-radius: 10px; border: 1px solid var(--control-line);
    background: var(--terminal); color: var(--text); font: 15px/1.4 var(--font-body);
  }
  textarea:focus-visible { border-color: var(--brand); }
  /* A narrow field clips its hint to one line, since the field sizes to its content and a wrapped hint made it three lines tall. */
  textarea::placeholder { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  /* The sidebar avatar's spinner, drawn round the field: same seat mark, same gradient, same 1.4s turn. It sits in the composer's padding, so nothing moves. */
  @property --spin { syntax: "<angle>"; inherits: false; initial-value: 0deg; }
  @keyframes working-spin { to { --spin: 360deg; } }
  .field[data-working="true"]::before {
    content: ""; position: absolute; inset: -3px; border-radius: 13px; z-index: 0; pointer-events: none;
    background: conic-gradient(from var(--spin, 0deg), var(--seat-mark), transparent 40%, transparent 60%, var(--seat-mark));
    animation: working-spin 1.4s linear infinite;
  }
  .field[data-working="true"] textarea { position: relative; z-index: 1; }
  @media (prefers-reduced-motion: reduce) {
    .field[data-working="true"]::before { animation: none; background: var(--seat-mark); opacity: 0.6; }
  }
  button:disabled { opacity: 0.5; cursor: default; }
  .composer :global(.button) { min-width: 76px; justify-content: center; }
  .stop { border-color: var(--warn); background: var(--warn-fill); color: var(--warn-text); font-weight: 600; touch-action: manipulation; user-select: none; -webkit-touch-callout: none; }
  .mentions {
    position: absolute; left: 0; right: 0; bottom: calc(100% + 6px); z-index: 5; margin: 0; padding: 4px; list-style: none;
    max-height: 40vh; overflow-y: auto; border: 1px solid var(--control-line); border-radius: 10px; background: var(--surface);
  }
  .mention { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 10px; padding: 8px 10px; border-radius: 8px; cursor: pointer; color: var(--text-soft); }
  .mention.active { background: var(--brand); color: var(--brand-ink); }
  .who { font-weight: 600; }
  .history { padding: 4px; }
  .pick { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; width: 100%; min-height: 44px; padding: 8px 10px; border: 0; border-radius: 8px; background: none; color: var(--text-soft); font: 14px/1.35 var(--font-body); text-align: left; cursor: pointer; }
  .pick:hover, .pick:focus-visible { background: var(--hover); color: var(--text); outline: none; }
  .pick .words { flex: 1; min-width: 0; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; overflow-wrap: anywhere; white-space: pre-wrap; }
  .pick .role { flex: none; }
  .pick.back { color: var(--brand); font-weight: 600; }
  .pick.clear { color: var(--muted); font-size: 13px; }
  .role { font-size: 13px; color: var(--muted); }
  .name { flex-basis: 100%; font: 13px/1.3 var(--font-mono); overflow-wrap: anywhere; }
  .host { font-size: 13px; }
  .mention.active .host { color: var(--brand-ink); }
  .mention.active .role { color: var(--brand-ink); }
  .mention.emoji { flex-wrap: nowrap; align-items: center; min-height: 44px; padding: 4px 10px; }
  .glyph { flex: none; width: 1.6em; font-size: 22px; line-height: 1; text-align: center; }
  .shortcode { min-width: 0; font: 14px/1.3 var(--font-mono); }
  /* The one input on a desktop window is also the one Kai types in, so it opens at three lines. */
  @media (min-width: 721px) {
    .composer { padding: 12px 16px; }
    textarea { min-height: 96px; max-height: 50vh; font-size: 16px; }
  }
  /* A phone gives the seat's text the screen. Four lines is the most this field takes. */
  @media (max-width: 720px) {
    .composer { gap: 8px; padding: 6px 8px; }
    /* One row that scrolls sideways, so ten images never push the seat off screen. Padding keeps the corner × unclipped. */
    .chips { flex-wrap: nowrap; overflow-x: auto; gap: 10px; padding: 10px 10px 4px 4px; scroll-padding-inline: 40px; }
    .chip { flex: none; }
    .chip { position: relative; padding: 0; border: 0; background: none; }
    .chip.named { min-height: 56px; padding: 0 18px 0 4px; border: 1px solid var(--control-line); background: var(--surface); }
    .chip img { width: 56px; height: 56px; }
    .chip-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    /* Out at the corner, so its 44px hit area stops short of the thumbnail's middle, which opens the preview (COI-4009). */
    .chip-remove { position: absolute; top: -10px; right: -10px; width: 28px; height: 28px; border: 1px solid var(--control-line); border-radius: 50%; background: var(--surface); color: var(--text); }
    .chip-remove::after { content: ""; position: absolute; inset: -8px; }
    textarea { padding: 9px 12px; max-height: 112px; }
    /* "Waits for answer" beside the field left it a sliver, so a held Send takes its own row (COI-4857). */
    form.composer[data-held] > :global(.button.primary) { flex-basis: 100%; }
  }
  /* A phone on its side is wider than 720px, so the rules above miss it. Add, field and Send share one 44px row, and the field grows only while it holds text. */
  .composer[data-reading="true"] { gap: 8px; padding: 4px max(8px, var(--safe-right)) 4px max(8px, var(--safe-left)); }
  /* Three line heights in all, padding included: 2 to 3 rows on Kai's Pixel, since a scrolled field shows its padding as text (COI-3371). */
  .composer[data-reading="true"] textarea { min-height: 44px; max-height: min(calc(3lh + 2px), 40vh); padding: 9px 12px; font-size: 15px; }
  /* Moss (COI-4120): the top padding holds its ragged edge, which sits on the seat's own ground. */
  form.composer { z-index: 1; border-top: 0; padding-top: 30px; background: var(--terminal); }
  /* z 1 traps the lists under the transcript's z 4, so an open one lifts the strip (COI-4787). */
  form.composer:has(.mentions) { z-index: 5; }
  @media (max-width: 720px) { form.composer { padding-top: 24px; } }
  form.composer[data-reading="true"] { padding-top: 14px; }
  /* A sideways phone or a raised keyboard has no height to give the rise. */
  @media (max-height: 560px) { form.composer { padding-top: 10px; } }
  /* A narrow window keeps a clear strip under this row, and the moss grows down into it. */
  @media (max-width: 1000px) { form.composer > :global(.moss) { bottom: calc(-1 * var(--strip, 0px)); } }
  /* A slight green in the field and its buttons, lifted off the moss. */
  form.composer textarea, form.composer .add-image:not(.listening) { background: color-mix(in srgb, #6f9a34 10%, var(--terminal)); box-shadow: 0 1px 8px rgb(0 0 0 / 0.35); }
  /* The brand green is lost on moss, so focus is drawn in the text colour. */
  form.composer textarea:focus-visible, form.composer .add-image:focus-visible, form.composer > :global(.button:focus-visible) { outline: 2px solid var(--text); outline-offset: 1px; }
  form.composer > :global(.button) { box-shadow: 0 1px 8px rgb(0 0 0 / 0.35); }
  /* See-through would leave the word on the moss. */
  form.composer > :global(.button:disabled) { opacity: 1; background: var(--surface); border-color: var(--control-line); color: var(--muted); }
  form.composer button.add-image:disabled { opacity: 1; color: var(--muted); }
  form.composer .attachments, form.composer .hold { padding: 6px 10px; border-radius: 8px; background: var(--surface); }
  .chip { animation: chip-in 150ms var(--ease-arrive); }
  .history { animation: rise-in 150ms var(--ease-arrive); }
  @keyframes chip-in { from { opacity: 0; scale: 0.85; } }
</style>
