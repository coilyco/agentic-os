<script lang="ts">
  import { stalledAtStart } from "../lib/age";
  import Icon from "../components/Icon.svelte";
  import { tip } from "../lib/tip";
  import { onMount, tick, untrack } from "svelte";
  import Vine, { vineWaits } from "../components/Vine.svelte";
  import { spotSeed } from "../lib/vine";
  import AlsoWaiting from "../components/AlsoWaiting.svelte";
  import AskedRow from "../components/AskedRow.svelte";
  import ChoiceCard from "../components/ChoiceCard.svelte";
  import LoginCard from "../components/LoginCard.svelte";
  import MenuCard from "../components/MenuCard.svelte";
  import FormCard from "../components/FormCard.svelte";
  import { readScreenForm, type ScreenForm } from "../lib/screen-form";
  import CloseSheet from "../components/CloseSheet.svelte";
  import SeatSettings from "../components/SeatSettings.svelte";
  import NoticeStack from "../components/NoticeStack.svelte";
  import SeatDrafts from "../components/SeatDrafts.svelte";
  import LinkBanner from "../components/LinkBanner.svelte";
  import { terminalFor } from "../lib/terminals";
  import SideRail from "../components/SideRail.svelte";
  import Composer from "../components/Composer.svelte";
  import LastReply from "../components/LastReply.svelte";
  import MediaChip from "../components/MediaChip.svelte";
  import { chipPutAway, putChipAway } from "../lib/media-chip.svelte";
  import MediaViewer from "../components/MediaViewer.svelte";
  import RelayNotice from "../components/RelayNotice.svelte";
  import SidePanel from "../components/SidePanel.svelte";
  import SplitHandle from "../components/SplitHandle.svelte";
  import { viewChoice } from "../lib/view-choice.svelte";
  import { pageRef } from "../lib/page-ref.svelte";
  import { takeSeatHint } from "../lib/spot.svelte";
  import { focusSidebarButton, seatSidebar } from "../lib/seat-sidebar.svelte";
  import Terminal from "../components/Terminal.svelte";
  import Transcript from "../components/Transcript.svelte";
  import { answerAsk, app, viewsFor, asksOf, backToSeats, colorOf, setSigningIn, layout, markMediaSeen, mediaFocused, mediaOf, messagesFor, openPage, pageFocused, pageFocusFor, noticePlace, reconnecting, pointersOn, unseenMedia } from "../lib/app.svelte";
  import { readTabs, tabKeys, type TabReading } from "../lib/dialog-tabs";
  import type { TabBarCells } from "../lib/screen";
  import { askScope, cardMemo, forgetCardMemos, memoKey, screenScope, tickedRows } from "../lib/card-memo.svelte";
  import { fitsViewport } from "../lib/viewport-fit";
  import { menuFooterShowing } from "../lib/menu-footer";
  import { askAnswer, CANCEL, choiceFromAsk, choiceKey, detectChoice, keysFor, followReading, keysForPicks, keysToPreview, sameCard, stillAnswering, type Choice } from "../lib/choices";
  import { CONTINUE_KEYS, codeKeys, detectLogin, loginKey, methodKeys, RETRY_KEYS, type Login } from "../lib/login";
  import { openExternal } from "../lib/open-external";
  import { isBlank } from "../lib/screen";
  import { readPermission } from "../lib/permission";
  import { readScreenMenu, screenChoiceAllowed, type ScreenMenu } from "../lib/screen-menu";
  import type { Ask, Session } from "../lib/protocol";
  import type { Role } from "../lib/roster";
  import { choiceOf, loadPlain, loadView, loadViewDefault, storePlain, storeView, viewPicked, type ViewPick } from "../lib/seat-view";
  import { plainTerminal } from "../lib/plain-terminal.svelte";
  import { mayClear, refusalText, type Level } from "../lib/transcript";
  import { cacheKey } from "../lib/transcript-cache";
  import { cancelPending, notePending } from "../lib/pending-sends.svelte";
  import { needsPasskey } from "../lib/typing";
  import { loadOverrides, panelTabs, sideTabFor, storeOverride, type SideTab } from "../lib/side-tab";
  import { loadSide, loadSideOpen, storeSide, storeSideOpen } from "../lib/split";
  import { draftKey, loadDraft, loadDraftEntry, storeDraft } from "../lib/draft-store";
  import { clearedAt, loadMirroredDraft, mirrorDraft, newerWords, noteCleared } from "../lib/draft-words";
  import { loadDraftImages, saveDraftImages } from "../lib/draft-images";
  import { mark } from "../lib/tap-trace";
  import { wantsFind } from "../lib/terminal-extras";
  import { wantsTranscriptFind } from "../lib/transcript-search";
  import { searchJump } from "../lib/search-jump.svelte";
  import { featureOn } from "../lib/features.svelte";
  import ReadAloud from "../components/ReadAloud.svelte";
  import VoiceMode from "../components/VoiceMode.svelte";
  import SeatNotices from "../components/SeatNotices.svelte";

  let { role, session }: { role: Role; session: Session } = $props();
  // Every loading vine below this seat counts here, so the header's rule can echo them.
  const waits = vineWaits();
  // On a phone the switcher bar names the seat, so the header keeps only a heading for screen readers.
  let narrow = $state(typeof matchMedia === "function" && matchMedia("(max-width: 720px)").matches);
  // A phone on its side folds the header too: the rail names the seat, and the height goes to the terminal.
  const phone = $derived(narrow || layout.reading);
  // Above 1000px the side panel sits beside the seat, and a person opens it. Below, it is a sheet that starts put away.
  let split = $state(typeof matchMedia === "function" && matchMedia("(min-width: 1001px)").matches);
  // Kept per seat, so a panel closed for one seat stays closed for it across reloads (COI-3820).
  // A seat already asking opens with the panel up: a card that moved there later would drop the keyboard (COI-4420).
  let sideOpen = $state(untrack(() => (split && asksOf(session.id).length > 0) || loadSideOpen(session.id)));
  function toggleSide(): void {
    sideOpen = !sideOpen;
    storeSideOpen(session.id, sideOpen);
  }
  // The panel slides out from the rail when a person opens it, never when it was already open.
  let slide = $state(false);
  function closeSide(): void {
    slide = true;
    sideOpen = false;
    storeSideOpen(session.id, false);
    void tick().then(focusSidebarButton);
  }
  onMount(() => {
    const query = matchMedia("(max-width: 720px)");
    const wide = matchMedia("(min-width: 1001px)");
    const read = () => {
      narrow = query.matches;
      split = wide.matches;
    };
    read();
    query.addEventListener("change", read);
    wide.addEventListener("change", read);
    return () => {
      query.removeEventListener("change", read);
      wide.removeEventListener("change", read);
    };
  });
  // The soft keyboard is up when the composer has focus and the window is well short of the tallest it has been at
  // this width (interactive-widget=resizes-content). Focus alone is not it: Android's back key drops the keyboard and
  // keeps the focus, and the strip must clear the gesture bar again then.
  let tallest = $state({ width: 0, height: 0 });
  let height = $state(0);
  onMount(() => {
    const read = () => {
      height = innerHeight;
      tallest = innerWidth === tallest.width ? { width: innerWidth, height: Math.max(tallest.height, innerHeight) } : { width: innerWidth, height: innerHeight };
    };
    read();
    addEventListener("resize", read);
    return () => removeEventListener("resize", read);
  });
  const keyboard = $derived(app.composing && tallest.height - height > 150);
  $effect(() => {
    app.keyboardUp = keyboard;
    return () => (app.keyboardUp = false);
  });
  $effect(() => {
    app.noticeInBand = !phone;
    return () => (app.noticeInBand = false);
  });
  const messages = $derived(messagesFor(session));
  // The seat's own screen stays mounted under the transcript, so dialog cards still read from it.
  const transcripts = $derived(app.connection?.transcripts);
  // svelte-ignore state_referenced_locally
  let view = $state(loadView(session.id, narrow));
  // The reason the host gave for no transcript. The screen shows instead, and a new pick asks again.
  let fallback = $state<string | null>(null);
  // The first read of this panel may mark what is new. A later view switch may not.
  let hasRead = $state(false);
  // A seat on Auto shows its screen while Focus has nothing, and Focus once the first row lands (COI-4091).
  // svelte-ignore state_referenced_locally
  let auto = $state(!viewPicked(session.id) && loadViewDefault() === "auto");
  let rowCount = $state<number | null>(null);
  const emptyFocus = $derived(auto && !view.raw && rowCount === 0);
  // The plain terminal (COI-2839): the screen with no cards over it. A view that is not the screen puts it away.
  // svelte-ignore state_referenced_locally
  let plain = $state(loadPlain(session.id));
  const showRaw = $derived(!transcripts || view.raw || fallback !== null || emptyFocus || plain);
  // The raw view coming up in front of someone is a look at the seat (COI-4197). Seeing it from the start is not.
  let rawWas: boolean | undefined;
  $effect(() => {
    const now = showRaw;
    if (now && rawWas === false) untrack(() => seatTerminal?.looked());
    rawWas = now;
  });
  // A match picked in the every-seat search shows in the transcript, whatever view was kept.
  $effect(() => {
    if (transcripts && searchJump.next?.session === session.id && view.raw) untrack(() => (view = { level: view.level, raw: false }));
  });
  const RETRY_MS = 5000;
  // A refusal on open (a cold start races the unlock, a starting seat has no file yet) must not strand the seat on its screen (COI-3646).
  $effect(() => {
    const channel = transcripts;
    const reason = fallback;
    if (!channel || reason === null || !mayClear(reason)) return;
    const again = () => {
      if (document.visibilityState === "hidden") return;
      channel.read(session.id, { limit: 1 }).then(
        () => (fallback = null),
        () => {},
      );
    };
    if (reason === "passkey_required" && app.typing.allowed) again();
    const timer = setInterval(again, RETRY_MS);
    return () => clearInterval(timer);
  });
  // One of five views (COI-3757). A raw pick folds or unfolds the screen as the toolbar switch does.
  let wrapping = $state(false);
  function pickChoice(choice: ViewPick): void {
    const raw = choice === "raw-wrapped" || choice === "raw-unwrapped";
    if (!raw && plain) setPlain(false);
    view = raw ? { level: view.level, raw: true } : { level: choice, raw: false };
    fallback = null;
    auto = false;
    storeView(session.id, view);
    if (raw) seatTerminal?.wrap(choice === "raw-wrapped");
  }
  function setPlain(on: boolean): void {
    plain = on;
    storePlain(session.id, on);
  }
  $effect(() => {
    plainTerminal.on = plain;
    plainTerminal.set = setPlain;
    return () => {
      plainTerminal.set = null;
      plainTerminal.on = false;
    };
  });
  $effect(() => {
    viewChoice.current = choiceOf(view, showRaw, wrapping);
    viewChoice.pick = pickChoice;
    viewChoice.levels = !!transcripts;
    return () => {
      viewChoice.current = null;
      viewChoice.pick = null;
    };
  });
  // Files this seat shared. The chip says so and the viewer opens over the seat (COI-3458).
  const shared = $derived(app.connection?.media ? mediaOf(session.id) : []);
  let viewing = $state(false);
  // The item a transcript step opened the viewer on. The chip opens on the newest.
  let viewFrom = $state<string | undefined>();
  let seatTerminal = $state<{ openFind: () => void; wrap: (next: boolean) => void; looked: () => void }>();
  let seatTranscript = $state<{ openSearch: () => void }>();
  // While the transcript shows, Find searches all of it (COI-3797). The screen's find covers the raw views.
  // The row's Find and More, which the phone's view menu reaches through this.
  let seatSettings = $state<ReturnType<typeof SeatSettings>>();
  const find = () => (seatTranscript && !showRaw && transcripts?.search ? seatTranscript.openSearch() : seatTerminal?.openFind());
  const findChord = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform) ? "Cmd+F" : "Ctrl+Shift+F";
  // Cmd+F from the composer or the card finds in the seat's output, as it does from the terminal.
  function findKey(event: KeyboardEvent): void {
    if (event.defaultPrevented || !(seatTranscript && !showRaw ? wantsTranscriptFind(event) : wantsFind(event))) return;
    if (!(event.target instanceof Element) || !event.target.closest(".work")) return;
    event.preventDefault();
    find();
  }
  // Escape steps out to Seats (COI-3904), after everything nearer has had it.
  function escapeKey(event: KeyboardEvent): void {
    if (event.key !== "Escape" || event.defaultPrevented || event.isComposing || event.repeat) return;
    if (event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
    const target = event.target instanceof Element ? event.target : null;
    // In a terminal Escape is the seat's: it interrupts the agent.
    if (target?.closest(".xterm")) return;
    // A card, a dialog or a reader over the seat keeps its own Escape.
    if (target?.closest("section.card, dialog, [role='dialog'], [aria-modal='true']")) return;
    if (app.pageOpen !== null || app.hostedPages.open || document.querySelector("dialog[open], [aria-modal='true']")) return;
    event.preventDefault();
    // A screen card prints "Esc to cancel", so one press keeps that and a draft stays (COI-4419).
    const carded = choice && !login && !screenMenu && !(!split && raised);
    if (carded && choice?.cancellable && app.typing.allowed && !reconnecting()) return answer(CANCEL);
    // With a draft, the first Escape lets go of the composer and keeps the draft.
    if (target instanceof HTMLTextAreaElement && target.closest(".composer") && target.value.trim()) return target.blur();
    // A raised sheet on a phone closes before the seat is left.
    if (!split && raised) {
      raised = false;
      void tick().then(focusSidebarButton);
      return;
    }
    backToSeats();
  }
  // A structured ask beats a menu read off the screen: it is the seat's own words.
  // It is in the card only once Kai opens it. Until then it waits in the notice stack
  // and at the foot of the transcript, and the seat's view stays hers (COI-5442).
  const opened = $derived(asksOf(session.id).filter((each) => app.askOpen[each.id]));
  const ask = $derived(opened.find((each) => each.id === app.askShown[session.id]) ?? opened[0]);
  const waiting = $derived(asksOf(session.id).filter((each) => !app.askOpen[each.id]));
  const askedBefore = $derived(app.askDone.filter((done) => done.ask.session === session.id));
  // Workers' questions routed through this seat. A pointer is no dialog, so the composer stays free.
  const pointers = $derived(pointersOn(session.id));
  // Opens on what the role looks at beside its seat, unless Kai picked another tab for it before.
  // The panel is keyed by session, so the role it starts with is the role it keeps.
  // svelte-ignore state_referenced_locally
  // A browser nobody has opened a page in is an empty state, so it is not what a seat opens on.
  let side = $state<SideTab>(sideTabFor(role, loadOverrides(), { browser: !!app.connection?.browser && (app.browsers[session.id]?.state ?? "none") !== "none", views: viewsFor(session.id).length > 0 }));
  // Null is the panel's own width, which the browser widens to half.
  let sideWidth = $state<number | null>(loadSide());
  function resize(width: number | null): void {
    sideWidth = width;
    storeSide(width);
  }
  // Below 1000px the side panel is a bottom sheet over the seat's terminal, and starts put away.
  let raised = $state(false);
  // A seat the app reopens after the system discarded it opens its sheet as it was (COI-6279).
  untrack(() => {
    const hint = takeSeatHint(session.id);
    if (hint?.tab) side = hint.tab;
    if (hint?.sheet && !split) raised = true;
  });
  // A rail button opens its view, and the one already showing closes the panel (COI-4717).
  function railPick(tab: SideTab): void {
    if ((split ? sideOpen : raised) && side === tab) {
      if (split) return closeSide();
      raised = false;
      return;
    }
    slide = true;
    beforeFile = null;
    storeOverride(role.slug, tab);
    side = tab;
    if (!split) raised = true;
    else if (!sideOpen) toggleSide();
    // Into the panel's heading, where Escape closes it and the view is announced.
    void tick().then(() => document.getElementById("side-title")?.focus());
  }
  const rail = $derived(panelTabs({
    files: shared.length,
    docs: app.connection?.seatFiles !== undefined,
    unseen: unseenMedia(session.id),
    views: viewsFor(session.id).length,
    browserLive: app.browsers[session.id]?.state === "live",
    shellLive: terminalFor(app.terminals, session.id)?.exit === null,
    current: side,
  }));
  // A raised sheet reaches up to the seat bar: the view switch above it is noise while the sheet is read.
  let body = $state<HTMLDivElement>();
  let sheetTop = $state<number | null>(null);
  $effect(() => {
    const element = body;
    if (!element || typeof ResizeObserver === "undefined") return;
    const read = () => (sheetTop = Math.round(element.getBoundingClientRect().top));
    const observer = new ResizeObserver(read);
    observer.observe(element);
    read();
    return () => observer.disconnect();
  });
  // One button at the top right opens and closes the seat's sidebar, beside the seat or as a sheet over it (COI-4088).
  function toggleSidebar(): void {
    const opening = split ? !sideOpen : !raised;
    if (split) toggleSide();
    else raised = opening;
    if (opening) void tick().then(() => document.querySelector<HTMLElement>("aside.panel #side-switch")?.focus());
  }
  const sidebarOpen = $derived(split ? sideOpen : raised);
  $effect(() => {
    seatSidebar.open = sidebarOpen;
    seatSidebar.tab = side;
    seatSidebar.identity = session.identity;
    seatSidebar.toggle = toggleSidebar;
    return () => {
      seatSidebar.toggle = null;
      seatSidebar.open = false;
      seatSidebar.tab = null;
    };
  });
  // On a phone the sheet covers what Find and feedback open over, so those put it away first.
  function leaveSheet(): void {
    if (!split) raised = false;
  }
  // Backing out of a page lands on the transcript, not on the sheet it may have been opened from.
  let closes = untrack(() => pageRef.closes);
  $effect(() => {
    if (pageRef.closes === closes) return;
    closes = pageRef.closes;
    untrack(leaveSheet);
  });
  // A question waiting sits at the foot of the terminal, which a raised sheet would cover.
  $effect(() => {
    if (dialogOpen) raised = false;
  });
  // A click on a page card puts this seat's browser pane on screen, and the pane loads the page (COI-3258).
  $effect(() => {
    if (app.pageToShow?.sessionId !== session.id) return;
    side = "browser";
    sideOpen = true;
    raised = true;
  });
  // A file the seat asked to put in front of Kai opens the Files tab on it, beside the seat or as the sheet (COI-3895).
  // What the panel showed before a file came up, so closing the preview puts that back (COI-4718).
  let beforeFile: { tab: SideTab; open: boolean; from: Element | null } | null = null;
  function bringUpFiles(): void {
    const open = split ? sideOpen : raised;
    if (!(open && side === "files")) beforeFile = { tab: side, open, from: document.activeElement };
    side = "files";
    sideOpen = true;
  }
  function closePreview(): void {
    const back = beforeFile;
    beforeFile = null;
    if (back) side = back.tab;
    if (split) sideOpen = back?.open ?? false;
    // Opening a file raises the sheet too, so a window narrowed later must not find it up.
    raised = !split && (back?.open ?? false);
    void tick().then(() => {
      if (back?.from instanceof HTMLElement && back.from !== document.body && back.from.isConnected) back.from.focus();
      else focusSidebarButton();
    });
  }
  $effect(() => {
    if (!(split ? sideOpen : raised)) beforeFile = null;
  });
  // Below the split a question keeps the sheet down, so the file comes up above the card instead.
  let focusFile = $state<{ id: string; n: number } | null>(null);
  let glanceFor = $state<string | null>(null);
  $effect(() => {
    const wanted = app.mediaFocus[session.id];
    if (!wanted) return;
    untrack(() => {
      focusFile = wanted;
      glanceFor = null;
      bringUpFiles();
      if (!dialogOpen) raised = true;
      mediaFocused(session.id);
    });
  });
  // Focus goes to the message box only from the keyboard: on a phone a tap would raise the keys.
  let chipSaid = $state("");
  function hideChip(byKeyboard: boolean): void {
    putChipAway(session.id, shared);
    chipSaid = "Hidden until the next file. The files stay in Files.";
    if (byKeyboard) void tick().then(() => body?.querySelector<HTMLElement>("#composer-input")?.focus());
  }
  // Kai's own tap on a shared file opens it in the Files tab too, as she asked (COI-3896). Below the
  // split a question holds the sheet down, so there it opens full screen instead.
  function openFile(id?: string): void {
    const target = id ?? shared[shared.length - 1]?.id;
    if (!target) return;
    if (!split && dialogOpen) {
      viewFrom = target;
      viewing = true;
      return;
    }
    focusFile = { id: target, n: (focusFile?.n ?? 0) + 1 };
    glanceFor = "";
    bringUpFiles();
    raised = true;
    // Her own tap moves focus into the preview, so Escape closes it instead of leaving the seat (COI-4718).
    void tick().then(() => body?.querySelector<HTMLElement>(".panel .viewer .close")?.focus());
  }
  // A page the seat asked for opens docked in the Views tab, beside the seat or as the sheet (COI-3905).
  // Below the split a question keeps the sheet down, so a row above the card opens it instead.
  let focusPage = $state<{ id: string; n: number } | null>(null);
  let pageGlanceFor = $state<string | null>(null);
  $effect(() => {
    const wanted = pageFocusFor(session.id);
    if (!wanted) return;
    untrack(() => {
      focusPage = wanted;
      pageGlanceFor = null;
      side = "views";
      sideOpen = true;
      if (!dialogOpen) raised = true;
      pageFocused();
    });
  });
  $effect(() => {
    if (focusPage && ask && pageGlanceFor === null) pageGlanceFor = ask.id;
  });
  const glancePage = $derived(!split && !!ask && ask.id === pageGlanceFor && focusPage ? app.artifacts[focusPage.id] : undefined);
  // The glance belongs to the first question the seat asks with that file up, and goes with it.
  $effect(() => {
    if (focusFile && ask && glanceFor === null) glanceFor = ask.id;
  });
  const glance = $derived(!split && !!ask && ask.id === glanceFor && !!focusFile && shared.some((item) => item.id === focusFile?.id));
  // Beside the seat, a question opens the side panel it is pinned to, once per question (COI-3865).
  // Closed by Kai, the panel cannot hold it, so it goes back over the terminal.
  const askInPanel = $derived(split && sideOpen);
  let questionShown: string | null = null;
  $effect(() => {
    const id = split && ask ? ask.id : null;
    if (!id || id === questionShown) return;
    questionShown = id;
    untrack(() => (sideOpen = true));
  });
  // A command a seat staged for this seat brings its shell forward (COI-3306).
  $effect(() => {
    if (app.stageFocus?.seat !== session.id) return;
    side = "terminal";
    sideOpen = true;
    raised = true;
  });
  const page = $derived(app.browsers[session.id]);
  // The browser needs room to be read, so a page takes half the width. Its empty states do not.
  const wide = $derived(side === "browser" && page !== undefined && page.state !== "none");
  let choice = $state<Choice | null>(null);
  // A harness menu the daemon names and the choice reader misreads (COI-3788).
  let screenMenu = $state<ScreenMenu | null>(null);
  // A harness form no card reader knows, shown as its text with the keys its footer names (COI-6368).
  let screenForm = $state<ScreenForm | null>(null);
  let formTimer: ReturnType<typeof setTimeout> | undefined;
  // The last screen read, so a new daemon reading redraws the cards without waiting on output.
  let lastRead: { rows: string[]; tabBar: TabBarCells | null } | null = null;
  // A seat with no Claude login draws its own sign-in screens, and the card stands in for them (COI-3678, COI-3679).
  let login = $state<Login | null>(null);
  let loginShown = "";
  let loginTimer: ReturnType<typeof setTimeout> | undefined;
  let loginFolded = $state(false);
  let loginNote = $state("");
  // The sign-in button sets it and the link spends it, so one tap runs the whole hop to the browser.
  let openWhenLinked = $state(false);
  // The composer holds its send, and focus no longer hides the strip: leaving the field would bring it back and move the card under a tap.
  // The seat's own dialog on screen, which blocks it now. A daemon ask does not (COI-5008).
  const native = $derived(!plain && !!(choice || login || screenMenu || screenForm));
  const dialogOpen = $derived(!!ask || native);
  // A menu is on the screen, card or not. The composer never types into it (COI-3689).
  let menuUp = $state(false);
  // Voice mode speaks each reply itself, so the read-aloud toggle holds still meanwhile (COI-6045).
  let voiceOn = $state(false);
  let menuTimer: ReturnType<typeof setTimeout> | undefined;
  let shownKey = $state("");
  // A seat that is still starting has printed nothing, so the pane says so instead of sitting empty.
  let blank = $state(true);
  const startingUp = $derived(!!session.starting && blank);
  // A start held past its grace is parked at a screen, not working, so the composer stops ringing (COI-5394).
  let clock = $state(Date.now());
  $effect(() => {
    if (!session.starting) return;
    clock = Date.now();
    const timer = setInterval(() => (clock = Date.now()), 10_000);
    return () => clearInterval(timer);
  });
  const stalled = $derived(stalledAtStart(session, clock));
  // The pane has stopped asking for the screen, so its "has not arrived" takes over from "Starting".
  let overdue = $state(false);
  // Hidden once answered, until the screen shows a different menu.
  let answered = "";
  let pressed: Choice | null = null;
  // A redraw arrives in pieces, so one frame without the menu is not it closing.
  let hideTimer: ReturnType<typeof setTimeout> | undefined;
  // Whether the last screen read held a menu, so a trace notes only the change.
  let menuSeen = false;
  const HIDE_AFTER_MS = 400;
  // An answered menu still up this long after the last key went out did not take them, so its card returns.
  const ANSWER_RETURN_MS = 3000;
  let answeredAt = 0;
  let answerTimer: ReturnType<typeof setTimeout> | undefined;
  // The last menu read, for the card to come back with when no frame follows to read it again.
  let lastFound: Choice | null = null;
  const FORGET_AFTER_MS = 5000;
  let forgetTimer: ReturnType<typeof setTimeout> | undefined;

  const keyOf = choiceKey;

  // The tabs of a multi-question dialog, and which is current, as the screen shows them.
  let dialogTabs = $state<TabReading | null>(null);

  const isAnswered = (found: Choice): boolean => answered !== "" && (keyOf(found) === answered || (pressed !== null && stillAnswering(pressed, found)));

  // Counted from the last key out, so a slow timer does not spend the wait.
  function waitForAnswer(): void {
    answeredAt = performance.now();
    clearTimeout(answerTimer);
    answerTimer = setTimeout(() => {
      if (!lastFound || !isAnswered(lastFound)) return;
      answered = "";
      shownKey = keyOf(lastFound);
      choice = lastFound;
    }, ANSWER_RETURN_MS);
  }

  function goToTab(index: number): void {
    if (!dialogTabs) return;
    // The person asked to move, so the question they left may show again.
    answered = "";
    const chunks = tabKeys(dialogTabs.current, index, dialogTabs.tabs.length);
    // Read now: the seat may be gone from the roster by the time a key is due (COI-3524).
    const id = session.id;
    chunks.forEach((chunk, at) => setTimeout(() => app.connection?.input(id, chunk), at * KEY_GAP_MS));
  }

  function readScreen(rows: string[], tabBar: TabBarCells | null): void {
    const scope = screenScope(session.id);
    blank = isBlank(rows);
    lastRead = { rows, tabBar };
    readLogin(detectLogin(rows));
    screenMenu = readScreenMenu(session.tui, rows);
    const found = screenChoiceAllowed(session.tui, screenMenu) ? detectChoice(rows) : null;
    const laid = found && session.tui === "permission" ? readPermission(rows) : null;
    if (found && laid) found.permission = laid;
    lastFound = found;
    readForm(!found && !screenMenu && !detectLogin(rows) ? readScreenForm(session.tui, rows) : null);
    if (found || screenMenu || menuFooterShowing(rows)) {
      clearTimeout(menuTimer);
      menuTimer = undefined;
      menuUp = true;
    } else menuTimer ??= setTimeout(() => ((menuUp = false), (menuTimer = undefined)), HIDE_AFTER_MS);
    if ((found !== null) !== menuSeen) mark("screen", found ? "menu" : "no-menu");
    menuSeen = found !== null;
    dialogTabs = found && tabBar ? readTabs(tabBar.text, new Set(tabBar.highlighted)) : null;
    if (!found) {
      hideTimer ??= setTimeout(() => {
        choice = null;
        shownKey = "";
        answered = "";
        hideTimer = undefined;
        // A dialog that flickers away keeps its draft for a while. One that stays gone does not.
        forgetTimer = setTimeout(() => forgetCardMemos(scope), FORGET_AFTER_MS);
      }, HIDE_AFTER_MS);
      return;
    }
    clearTimeout(forgetTimer);
    clearTimeout(hideTimer);
    hideTimer = undefined;
    const key = keyOf(found);
    if (isAnswered(found)) {
      if (performance.now() < answeredAt + ANSWER_RETURN_MS) return;
      answered = "";
    }
    if (choice && key !== shownKey && sameCard(choice, found)) followReading(choice, found);
    else if (key !== shownKey) {
      shownKey = key;
      choice = found;
    } else if (choice) followReading(choice, found);
  }

  // The daemon's reading can change after the last output, so the cards follow it too.
  $effect(() => {
    void session.tui;
    untrack(() => {
      if (lastRead) readScreen(lastRead.rows, lastRead.tabBar);
    });
  });

  // Up, the sign-in card takes over this seat's own copy of its authorize page (COI-3803).
  $effect(() => {
    const id = session.id;
    const up = login !== null;
    untrack(() => setSigningIn(id, up));
    return () => untrack(() => setSigningIn(id, false));
  });

  // A redraw arrives in pieces, so one frame without the form is not it closing.
  function readForm(seen: ScreenForm | null): void {
    if (seen) {
      clearTimeout(formTimer);
      formTimer = undefined;
      screenForm = seen;
      return;
    }
    formTimer ??= setTimeout(() => ((screenForm = null), (formTimer = undefined)), HIDE_AFTER_MS);
  }

  // A redraw arrives in pieces, so a frame without the sign-in screen is not it closing.
  function readLogin(seen: Login | null): void {
    if (!seen) {
      loginTimer ??= setTimeout(() => {
        login = null;
        loginShown = "";
        loginNote = "";
        openWhenLinked = false;
        loginTimer = undefined;
      }, HIDE_AFTER_MS);
      return;
    }
    clearTimeout(loginTimer);
    loginTimer = undefined;
    const key = loginKey(seen);
    if (key !== loginShown) {
      loginShown = key;
      loginNote = "";
      login = seen;
    } else if (seen.kind === "method") {
      // Same card, but the highlight moved and the arrows are counted from it.
      login = seen;
    }
  }

  function press(chunks: string[]): void {
    const id = session.id;
    chunks.forEach((chunk, index) => setTimeout(() => app.connection?.input(id, chunk), index * KEY_GAP_MS));
  }

  async function openLink(url: string): Promise<void> {
    const opened = await openExternal(url);
    loginNote = opened.ok ? "" : opened.message;
  }

  $effect(() => {
    if (login?.kind !== "code" || !login.url || !openWhenLinked) return;
    const url = login.url;
    untrack(() => {
      openWhenLinked = false;
      void openLink(url);
    });
  });

  // On a phone a question takes the whole screen until it is minimized (COI-4955).
  const questionMemo = $derived.by(() => {
    if (!phone) return null;
    if (ask && !askInPanel && !native) return cardMemo(memoKey(askScope(ask.id), choiceFromAsk(ask).options), []);
    if (!plain && !login && !screenMenu && choice) return cardMemo(memoKey(screenScope(session.id), choice.options), tickedRows(choice.options));
    return null;
  });
  const sheet = $derived(questionMemo !== null && !questionMemo.collapsed);

  const KEY_GAP_MS = 150;

  function answer(chunks: string[]): void {
    if (!choice) return;
    mark("answer", "screen-card");
    answered = shownKey;
    pressed = choice;
    waitForAnswer();
    forgetCardMemos(screenScope(session.id));
    const id = session.id;
    chunks.forEach((chunk, index) =>
      setTimeout(() => {
        app.connection?.input(id, chunk);
        if (index === chunks.length - 1) waitForAnswer();
      }, index * KEY_GAP_MS),
    );
    choice = null;
    shownKey = "";
  }
</script>

<svelte:window onkeydown={(event) => { findKey(event); escapeKey(event); }} />

{#snippet alsoWaiting()}<AlsoWaiting sessionId={session.id} {sheet} />{/snippet}

<!-- One card for a seat's question: over the terminal below the split, pinned atop the side panel beside it (COI-3865). -->
{#snippet askCard(ask: Ask)}
  {@const asked = choiceFromAsk(ask)}
  {#key ask.id}
  <ChoiceCard
    {sheet}
    also={alsoWaiting}
    choice={asked}
    memo={cardMemo(memoKey(askScope(ask.id), asked.options), [])}
    identity={session.identity}
    focusToken={app.focusAsk === session.id ? app.focusCard : 0}
    onfocused={() => (app.focusAsk = null)}
    locked={!app.typing.allowed || reconnecting()}
    lockedLabel={reconnecting() ? "Reconnecting" : "Read only"}
    cancelLocked={needsPasskey(app.typing) || reconnecting()}
    onanswer={(picks, text) => {
      mark("answer", "daemon-card");
      const reply = askAnswer(ask, picks, text);
      forgetCardMemos(askScope(ask.id));
      answerAsk(ask, reply.picks, reply.text);
    }}
    oncancel={() => {
      forgetCardMemos(askScope(ask.id));
      app.connection?.cancelAsk(ask.id);
    }}
  />
  {/key}
{/snippet}

<!-- The same card in the transcript, for a question not yet opened (COI-5442). -->
{#snippet inlineAsk(each: Ask)}
  {@const asked = choiceFromAsk(each)}
  <div class="asking" data-card="inline">
    <ChoiceCard
      choice={asked}
      memo={cardMemo(memoKey(askScope(each.id), asked.options), [])}
      identity={session.identity}
      locked={!app.typing.allowed || reconnecting()}
      lockedLabel={reconnecting() ? "Reconnecting" : "Read only"}
      cancelLocked={needsPasskey(app.typing) || reconnecting()}
      onanswer={(picks, text) => {
        mark("answer", "daemon-inline");
        const reply = askAnswer(each, picks, text);
        forgetCardMemos(askScope(each.id));
        answerAsk(each, reply.picks, reply.text);
      }}
      oncancel={() => {
        forgetCardMemos(askScope(each.id));
        app.connection?.cancelAsk(each.id);
      }}
    />
  </div>
{/snippet}

<!-- Questions that ended, then those still waiting, each from the time it happened. -->
{#snippet transcriptExtra(from: number, to: number)}
  {#each askedBefore.filter((done) => done.at >= from && done.at < to) as done (done.ask.id)}
    <AskedRow {done} identity={session.identity} />
  {/each}
  {#if to === Infinity}
    {#each waiting as each (each.id)}{@render inlineAsk(each)}{/each}
  {/if}
{/snippet}

{#snippet menuRows(done: () => void)}
  <SeatSettings {session} {phone} inline sheet={!split} onleave={leaveSheet} ondone={done} />
{/snippet}

{#snippet seatActions()}
  <SeatSettings bind:this={seatSettings} {session} {phone} rail={!phone} sheet={!split} {findChord} onfind={find} onleave={leaveSheet} />
{/snippet}

{#snippet sideQuestion()}
  {#if ask}
    {#key ask.id}{@render askCard(ask)}{/key}
  {/if}
{/snippet}

<section class="session" style:--accent={role.color}>
  <div bind:this={body} class="body" class:wide class:away={split && !sideOpen} class:railed={!phone} data-reading={layout.reading && !split} data-keyboard={keyboard} style:--side={sideWidth ? `${sideWidth}px` : undefined} style:--sheet-top={sheetTop === null ? undefined : `${sheetTop}px`}>
    <div class="work" data-slides>
      <LinkBanner />
      {#if app.placement?.session === session.id}
        <!-- A seat started with no host picked names the host it landed on (COI-4101). -->
        <p class="placed" role="status">{app.placement.text}</p>
      {/if}
      <!-- The left sidebar says which seat this is, so the band is the canopy's, and the notices sit inside it (COI-5263). -->
      <header class:folded={phone} class:banded={!phone}>
        {#if !phone}<NoticeStack band />{/if}
        <h1 class="visually-hidden">{session.identity}</h1>
        <!-- A phone asks Close in a sheet, with Keep under the thumb (COI-3913). -->
        {#if phone}<CloseSheet {session} />{/if}
        {#if session.degraded.length}
          <p class="degraded">Started without {session.degraded.join(", ")}. agent-compose skipped these steps at launch, so this seat may be missing what they set up.</p>
        {/if}
      </header>
      <!-- Outside the band, which ask cards fill and cover, so Dismiss is never under one (COI-4116). -->
      <SeatNotices {session} />
      {#if app.connection}
        {#if featureOn("read-aloud")}<ReadAloud {session} connection={app.connection} paused={voiceOn} />{/if}
        {#if featureOn("voice-mode")}{#key session.id}<VoiceMode {session} connection={app.connection} blocked={native || menuUp} bind:on={voiceOn} />{/key}{/if}
      {/if}
      <!-- The rule under the header grows while anything in this seat's view is still loading (COI-4104). A phone folds the header away, so it has no rule. -->
      {#if !phone}<Vine seed={spotSeed(2)} shape="rule" sides="start" growing={waits.count > 0} counted={false} />{/if}
      {#if app.connection}
        {#key session.id}
          <!-- The card overlays the terminal so it never resizes it, which would make the harness redraw its menu. -->
          <div class="screen" data-link={app.link.state}>
            {#if transcripts && fallback}<p class="fallback" role="status">{refusalText(fallback)} Showing the screen.</p>{/if}
            <div class="stage">
              <div class="rawscreen" inert={!showRaw || sheet} aria-hidden={!showRaw}>
                <Terminal bind:this={seatTerminal} connection={app.connection} sessionId={session.id} label={session.identity} accent={role.color} {messages} {colorOf} onscreen={readScreen} hushed={startingUp} onoverdue={(next) => (overdue = next)} onwrap={(next) => (wrapping = next)} cropHarness covered={!!((ask && !askInPanel) || choice || login || screenMenu || screenForm)} locked={!app.typing.allowed || reconnecting()} />
              </div>
              {#if transcripts && (!showRaw || emptyFocus)}
                <!-- An empty Focus keeps reading out of sight, so the first row brings it back. -->
                <div class="transcript-slot" class:away={emptyFocus} class:under={sheet} inert={emptyFocus || sheet}>
                  <Transcript bind:this={seatTranscript} channel={transcripts} sessionId={session.id} hostId={app.selectedHostId ?? ""} restore={app.typing.allowed} level={view.level} marker={!hasRead} seat={{ role: role.slug, identity: session.identity, color: role.color }} {colorOf} onread={() => (hasRead = true)} onrefused={(reason) => (fallback = reason)} onmedia={openFile} onrows={(count) => (rowCount = count)} extra={transcriptExtra} extraCount={askedBefore.length + waiting.length} />
                </div>
              {/if}
            </div>
            {#if startingUp && !overdue}
              <div class="starting" role="status"><p>Starting {session.identity}{session.seat ? ` on ${session.seat}` : ""}. Its first screen shows here as soon as {session.seat || "it"} has opened.</p><Vine seed={4110} shape="sprig" growing /></div>
            {/if}
            {#if ask && !askInPanel && !native}
              {#key ask.id}
                <div class="overlay" data-card="daemon" data-glance={glance || !!glancePage} data-sheet={sheet} role={sheet ? "dialog" : undefined} aria-label={sheet ? `${session.identity} is asking` : undefined} use:fitsViewport={sheet}>
                  {#if glancePage}
                    <button type="button" class="page-glance" onclick={() => openPage(glancePage.id)}>
                      <span class="label">{session.identity} is asking about a page</span>
                      <span class="title">{glancePage.title}</span>
                      <span class="go">Open</span>
                    </button>
                  {/if}
                  {#if glance && app.connection?.media}
                    <div class="glance">
                      <MediaViewer docked bare channel={app.connection.media} items={shared} seat={session.identity} label={`${session.identity} is asking about this`} focus={focusFile} onclose={() => (glanceFor = "")} onseen={() => markMediaSeen(session.id)} onpopout={(id) => { viewFrom = id; viewing = true; }} />
                    </div>
                  {/if}
                  {@render askCard(ask)}
                </div>
              {/key}
            {:else if login && !plain}
              {@const current = login}
              {#key current.kind}
                <div class="overlay" data-card="login">
                  <LoginCard
                    login={current}
                    identity={session.identity}
                    folded={loginFolded}
                    onfold={() => (loginFolded = !loginFolded)}
                    note={loginNote}
                    locked={!app.typing.allowed || reconnecting()}
                    lockedLabel={reconnecting() ? "Reconnecting" : "Read only"}
                    onsignin={() => {
                      if (current.kind !== "method") return;
                      mark("answer", "login-method");
                      openWhenLinked = true;
                      press(methodKeys(current));
                    }}
                    onopen={(url) => void openLink(url)}
                    onsubmit={(text) => {
                      mark("answer", "login-code");
                      press(codeKeys(text));
                    }}
                    onretry={() => press(RETRY_KEYS)}
                    oncancel={() => press(CONTINUE_KEYS)}
                  />
                </div>
              {/key}
            {:else if screenMenu && !plain}
              {@const current = screenMenu}
              <div class="overlay" data-card="menu">
                <MenuCard menu={current} identity={session.identity} locked={!app.typing.allowed || reconnecting()} lockedLabel={reconnecting() ? "Reconnecting" : "Read only"} onkey={(key) => {
                  mark("answer", `menu-${current.kind}`);
                  app.connection?.input(session.id, key);
                }} />
              </div>
            {:else if screenForm && !choice && !plain}
              {@const current = screenForm}
              <div class="overlay" data-card="form">
                <FormCard form={current} identity={session.identity} locked={!app.typing.allowed || reconnecting()} lockedLabel={reconnecting() ? "Reconnecting" : "Read only"} onkey={(key) => {
                  mark("answer", "form");
                  app.connection?.input(session.id, key);
                }} />
              </div>
            {:else if choice && !plain}
              {@const current = choice}
              {#key shownKey}
                <div class="overlay" data-card="screen" data-sheet={sheet} role={sheet ? "dialog" : undefined} aria-label={sheet ? `${session.identity} is asking` : undefined} use:fitsViewport={sheet}>
                  <ChoiceCard {sheet} since={session.stateSince} also={alsoWaiting} choice={current} tabs={dialogTabs} ontab={goToTab} onmove={() => app.connection?.input(session.id, "\x1b[B")} onpreview={(index) => press(keysToPreview(current, index))} memo={cardMemo(memoKey(screenScope(session.id), current?.options ?? []), tickedRows(current?.options ?? []))} identity={session.identity} locked={!app.typing.allowed || reconnecting()} lockedLabel={reconnecting() ? "Reconnecting" : "Read only"} onanswer={(picks, text, note) => answer(current.multi ? keysForPicks(current, picks, text) : keysFor(current, picks[0] ?? 0, text, note))} oncancel={() => answer(CANCEL)} />
                </div>
              {/key}
            {/if}
          </div>
          {#if pointers.length}<RelayNotice {pointers} />{/if}
          {#if viewing && app.connection?.media}
            <MediaViewer channel={app.connection.media} items={shared} startId={viewFrom} seat={session.identity} onclose={() => (viewing = false)} onseen={() => markMediaSeen(session.id)} />
          {/if}
          <!-- Out of reach while a question has the screen. -->
          <div class="behind" inert={sheet}>
          {#if app.inputNotice}
            <p class="input-notice" role="alert">
              <span>{app.inputNotice}</span>
              <button type="button" class="icon-button outlined" aria-label="Dismiss" use:tip={"Dismiss"} onclick={() => (app.inputNotice = "")}><Icon name="close" /></button>
            </p>
          {/if}
          {#if shared.length > 0 && !chipPutAway(session.id, shared)}
            <div class="chip-row">
              <MediaChip seat={session.identity} items={shared} unseen={unseenMedia(session.id)} channel={app.typing.allowed ? app.connection?.media : undefined} onopen={() => openFile()} ondismiss={hideChip} />
            </div>
          {/if}
          <p class="visually-hidden" role="status">{chipSaid}</p>
          <SeatDrafts {session} />
          <Composer
            connection={app.connection}
            {session}
            sessions={app.sessions}
            typing={app.typing}
            refusedAt={app.inputLockedAt[session.id] ?? 0}
            offline={reconnecting()}
            dialogOpen={native || menuUp}
            enterOnly={!!choice?.waiting}
            reading={layout.reading}
            draft={app.drafts[session.id] ?? loadDraft(draftKey(app.selectedHostId ?? "", session.id))}
            ondraft={(text) => {
              const key = draftKey(app.selectedHostId ?? "", session.id);
              if (!text && session.id in app.drafts) noteCleared(key);
              if (text) app.drafts[session.id] = text;
              else delete app.drafts[session.id];
              storeDraft(key, text);
              void mirrorDraft(key, text);
            }}
            saveddraft={async () => {
              const key = draftKey(app.selectedHostId ?? "", session.id);
              // Words kept in memory this page life are the newest there are.
              return session.id in app.drafts ? undefined : newerWords(loadDraftEntry(key), await loadMirroredDraft(key), clearedAt(key));
            }}
            savedimages={() => loadDraftImages(draftKey(app.selectedHostId ?? "", session.id))}
            onimages={(files) => saveDraftImages(draftKey(app.selectedHostId ?? "", session.id), files)}
            onsent={() => (app.inputNotice = "")}
            onfocuschange={(focused) => (app.composing = focused)}
            place={noticePlace()}
            working={session.state === "working" && !blank && !stalled}
            busy={session.state === "working" && !stalled}
            hostId={app.selectedHostId ?? ""}
            pending={{ note: (id, text, images, paths, sendId, inputBase) => notePending(cacheKey(app.selectedHostId ?? "", id), text, Date.now(), images, paths, sendId, inputBase), cancel: cancelPending }}
          />
          <!-- Gives way to the keyboard, so the pin never takes the terminal's last lines. -->
          {#if narrow && !layout.reading && showRaw}<LastReply {session} connection={app.connection} hidden={app.composing} />{/if}
          </div>
        {/key}
      {/if}
    </div>
    {#if !split || sideOpen}
      <SplitHandle onchange={resize} onreset={() => resize(null)} />
      <SidePanel {session} accent={role.color} bind:tab={side} bind:open={raised} onpick={(tab) => { beforeFile = null; storeOverride(role.slug, tab); }} onclose={split ? closeSide : undefined} {focusFile} {focusPage} actions={phone ? seatActions : undefined} rail={!phone} {slide} onfind={() => seatSettings?.find()} seatRows={phone ? menuRows : undefined} question={askInPanel && ask ? sideQuestion : undefined} onpopout={(id) => { viewFrom = id; viewing = true; }} onclosepreview={closePreview} />
    {/if}
  </div>
  <!-- A phone has no width for a column of buttons: its one button in the seat bar raises the sheet. -->
  {#if !phone}
    <SideRail identity={session.identity} tabs={rail} current={side} open={sidebarOpen} onpick={railPick} onfind={() => seatSettings?.find()} onmore={() => seatSettings?.more()} actions={seatActions} />
  {/if}
</section>

<style>
  .session { flex: 1; display: flex; min-width: 0; min-height: 0; }
  header { flex: none; min-height: 64px; padding: 8px 24px; display: flex; align-items: center; gap: 8px 14px; flex-wrap: wrap; border-bottom: 1px solid var(--control-line); background: var(--ground); }
  .degraded { flex-basis: 100%; margin: 0; padding: 6px 10px; border-radius: 6px; border: 1px solid var(--warn); background: var(--warn-fill); color: var(--warn-text); font-size: 13px; }
  .placed { flex: none; margin: 0; padding: 6px clamp(12px, 3vw, 24px); color: var(--muted); font: 400 13px var(--font-body); }
  .work { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  .screen { position: relative; flex: 1 1 auto; display: flex; flex-direction: column; min-height: 0; }
  .stage { position: relative; flex: 1 1 auto; display: flex; flex-direction: column; min-height: 0; }
  /* Isolated, so the screen's own stripes (xterm decorations, z-index 6) stay under the transcript. */
  .rawscreen { flex: 1 1 auto; display: flex; flex-direction: column; min-height: 0; isolation: isolate; }
  .transcript-slot { display: contents; }
  .transcript-slot.away { display: none; }
  /* Not drawn under a sheet. It stays mounted, so minimizing lands where reading was. */
  .transcript-slot.under { visibility: hidden; }
  .behind { display: contents; }
  .fallback { margin: 0; padding: 6px 12px; border-bottom: 1px solid var(--warn-line); background: var(--warn-fill); color: var(--warn-text); font-size: 13px; }
  .screen[data-link="reconnecting"] :global(.xterm) { filter: grayscale(1); opacity: 0.7; }
  .input-notice { margin: 0; padding: 8px 12px; display: flex; align-items: center; justify-content: space-between; gap: 8px 12px; flex-wrap: wrap; border-top: 1px solid var(--danger); background: var(--danger-fill); color: var(--danger-text); font-size: 14px; }
  .input-notice button { border-color: var(--danger); color: var(--danger-text); }
  .starting { position: absolute; inset: 0; margin: 0; padding: 24px; display: grid; place-content: center; justify-items: center; gap: 10px; text-align: center; color: var(--muted); pointer-events: none; }
  .starting p { margin: 0; }
  /* Shared files, as a chip at the transcript's bottom right, under the cards (COI-3896). */
  .chip-row { flex: none; display: flex; justify-content: flex-end; padding: 6px calc(var(--safe-right) + 12px) 4px 12px; background: var(--terminal); }
  .asking { margin: 8px 0; }
  .overlay { position: absolute; z-index: 5; left: 0; right: 0; bottom: 0; max-height: 92%; display: flex; flex-direction: column; justify-content: flex-end; padding-bottom: 10px; background: linear-gradient(to top, var(--terminal) 70%, transparent); }
  /* The file a seat is asking about sits above its question, so both are on a phone's screen at once (COI-3895). */
  .overlay[data-glance="true"] { max-height: 100%; background: var(--terminal); }
  /* The question keeps its height and the file gives way, down to a picture still worth looking at. */
  .page-glance { flex: none; margin: 0 12px 8px; min-height: 56px; padding: 8px 12px; display: grid; grid-template-columns: 1fr auto; grid-template-rows: auto auto; column-gap: 12px; align-items: center; text-align: left; border-radius: 12px; border: 1px solid var(--control-line); background: var(--raised); color: var(--text); }
  .page-glance .label { grid-column: 1; font: 400 12px var(--font-body); color: var(--muted); }
  .page-glance .title { grid-column: 1; font: 600 15px var(--font-body); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .page-glance .go { grid-column: 2; grid-row: 1 / 3; min-height: 44px; padding: 0 14px; display: grid; place-items: center; border-radius: 10px; border: 1px solid var(--brand); font: 600 14px var(--font-body); }
  .page-glance:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  .glance { flex: 0 1 auto; height: clamp(140px, 38vh, 340px); min-height: 112px; display: flex; flex-direction: column; padding: 0 12px; }
  .overlay[data-glance="true"] > :global(:not(.glance)) { flex-shrink: 0; }
  /* Positioned, so a tablet's drawer opens from the rail's edge. */
  .body.railed { position: relative; }
  /* The sidebars run under the build stamp's row, and everything in them and between them clears it. */
  .body.railed .work, .body.railed :global(.panel) { padding-top: var(--top-clear); }
  .body { --side: 360px; --strip: var(--bottom-clear); flex: 1; min-width: 0; display: grid; grid-template-columns: minmax(0, 1fr) 12px var(--side); min-height: 0; }
  .body.wide { --side: minmax(360px, 50%); }
  .body.away { grid-template-columns: minmax(0, 1fr); }
  .body :global(.panel) { border-left: none; }
  header.banded { position: relative; }
  header.folded { min-height: 0; padding: 0; border-bottom-width: 2px; }
  /* A phone: the seat's name and state on one row, its role and context on the next, so the header does not cost the terminal a third of the screen. */
  @media (max-width: 720px) {
    /* The header gives its two rows back. A degraded start still says so. */
    header { min-height: 0; padding: 0; border-bottom-width: 2px; }
    .degraded { margin: 4px 8px; font-size: 12px; }
    /* The card leaves the seat's output a readable slice. While a text box is open the keyboard takes the rest, so it may use all of it. */
    .overlay { max-height: 58%; padding-bottom: 6px; }
    .overlay:has(:global([data-writing="true"])) { max-height: 100%; }
    /* Keyboard up, the terminal is a few hundred pixels: options matter more than the output behind them (COI-3482). */
    @media (max-height: 560px) { .overlay { max-height: 100%; } }
  }
  /* A phone held upright gives a card its whole width, inside the side insets the shell keeps (COI-3772). */
  @media (max-width: 480px) {
    .overlay > :global(.card) { margin-inline: 0; border-inline-width: 0; border-radius: 0; }
  }
  /* After the phone rules, whose heights it replaces. */
  .overlay[data-sheet="true"] { position: fixed; z-index: 50; top: 0; bottom: auto; height: 100%; max-height: none; justify-content: flex-start; padding: var(--top-clear) var(--safe-right) var(--bottom-clear) var(--safe-left); background: var(--raised); box-sizing: border-box; }
  /* With a file shown above it, the question still scrolls inside the screen. */
  .overlay[data-sheet="true"][data-glance] > :global(.card) { flex-shrink: 1; }
  @media (max-width: 1000px) {
    /* The sheet floats over this row, so the strip's height stays clear of the composer and the terminal never resizes as it rises. */
    .body, .body.wide { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(320px, 1fr); padding-bottom: var(--strip); min-height: calc(320px + var(--strip)); }
    /* A phone on its side has no strip to keep clear, and its height is too scarce to reserve any. */
    .body[data-reading="true"] { --strip: 0px; }
    /* Keyboard up, the window is shorter than the floor, so the floor would push the composer under the fixed strip. The seat's
       output gives way instead, and the strip drops its gesture-bar clearance, since the keyboard covers that bar. */
    .body[data-keyboard="true"] { --bottom-clear: 0px; grid-template-rows: minmax(0, 1fr); min-height: 0; }
  }
</style>
