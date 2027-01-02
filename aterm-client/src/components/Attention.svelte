<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { app, openNotifications, openSeat } from "../lib/app.svelte";
  import { unlock } from "../lib/chime";
  import { mayAskNow } from "../lib/native-notify";
  import { pageId } from "../lib/page-link";
  import { seatOpenedNotices } from "../lib/notices.svelte";
  import { closeSeatNotifications } from "../lib/push";
  import { abandonSpot, currentSpot, restoreSpot, settleSpot, spot } from "../lib/spot.svelte";
  import { askNativeOnce, handleNotify, listenForNativeTaps, openPageFromNotification, openSeatFromNotification, pageWait, registerOnSignIn, retryRegistration, settlePage, settlePushTap, settleSeat, startAppPush, syncPush, takeLaunchRoute, takeLaunchSeat } from "../lib/push.svelte";

  // A seat that starts waiting makes no sound here, only the glow and list cues.
  // The coordinator's own ping arrives as a notify frame.

  // The coordinator seat's ping sounds and shows once per id.
  $effect(() => {
    const note = app.notify;
    if (note) void handleNotify(note);
  });

  // The switch reads the browser's subscription again whenever the host it belongs to changes.
  $effect(() => {
    void app.attachedHostId;
    void app.link.state;
    void app.webPush;
    void syncPush();
  });

  // A page link waits for sign-in, or for the machine that keeps it.
  $effect(() => {
    void app.accounts.status;
    void app.accounts.listed;
    void app.attachedHostId;
    for (const host of app.hosts) void host.status.kind;
    if (pageWait.page) void app.artifacts[pageWait.page];
    untrack(() => settlePage());
  });

  // A tapped notification names a seat, and the host may not have listed it yet.
  $effect(() => {
    void app.attachedHostId;
    void app.sessions;
    settleSeat();
  });

  // The app's push: each sign-in registers this launch's token, and a tapped push waits
  // for its machine to be listed.
  $effect(() => {
    // Only a sign-in sets this off. The switch itself already registered when it turned on.
    if (app.accounts.status === "signed-in") untrack(() => void registerOnSignIn());
  });
  $effect(() => {
    void app.hosts;
    settlePushTap();
  });
  // The token is put back at the broker when the app comes back on screen or its link
  // returns, and a registration that gave up tries again (COI-6377).
  $effect(() => {
    void app.link.state;
    if (app.pageVisible && app.accounts.status === "signed-in") untrack(retryRegistration);
  });

  // The seat is open, so its notification has done its work.
  $effect(() => {
    const open = openSeat();
    if (open && app.pageVisible) {
      void closeSeatNotifications(open);
      untrack(() => seatOpenedNotices(open));
    }
  });

  // The app asks the system for notifications once attached, while it is on screen.
  $effect(() => {
    const composerShown = app.selectedSession !== null || app.selectedRole !== null;
    if (mayAskNow({ attached: app.attachedHostId !== null, visible: app.pageVisible, composerShown })) void askNativeOnce();
  });

  // Every view change is saved, so a cold start can return to it (COI-6279).
  $effect(() => {
    const now = currentSpot();
    const gone = !pageWait.page;
    void spot.waiting;
    untrack(() => settleSpot(now, gone));
  });

  onMount(() => {
    if (takeLaunchSeat() || takeLaunchRoute()) abandonSpot();
    else restoreSpot();
    let stopTaps = () => {};
    let stopAppPush = () => {};
    void listenForNativeTaps().then((stop) => (stopTaps = stop));
    void startAppPush().then((stop) => (stopAppPush = stop));
    const tapped = (event: MessageEvent) => {
      const { type, session, page, note } = (event.data ?? {}) as { type?: unknown; session?: unknown; page?: unknown; note?: unknown };
      if (type === "aterm-open-note") openNotifications(typeof note === "string" && note ? note : null);
      if (type === "aterm-open-seat" && typeof session === "string" && session) openSeatFromNotification(session);
      if (type === "aterm-open-page" && pageId(page)) openPageFromNotification(pageId(page)!);
    };
    const worker = "serviceWorker" in navigator ? navigator.serviceWorker : undefined;
    worker?.addEventListener("message", tapped);
    // addEventListener does not start the message queue the way onmessage does.
    worker?.startMessages();
    const visibility = () => (app.pageVisible = document.visibilityState === "visible");
    // Audio stays shut until the first touch, so a page with Sound on wakes it once, then stops asking.
    let awake = false;
    const touch = () => {
      if (app.alerts.sound && !awake) void unlock().then((running) => (awake = running));
    };
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("pointerdown", touch);
    window.addEventListener("keydown", touch);
    return () => {
      stopTaps();
      stopAppPush();
      worker?.removeEventListener("message", tapped);
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("pointerdown", touch);
      window.removeEventListener("keydown", touch);
    };
  });
</script>
