<script lang="ts">
  import { app, brokeredHostOf, signIn, signInThroughBrowser } from "../lib/app.svelte";
  import { pageWait, stopPageWait } from "../lib/push.svelte";
  import { PAGE_REMOVED } from "../lib/treehouse-pages";

  // What a page link shows until its page can: never a blank app.
  const host = $derived(
    !app.hostedPages.configured
      ? app.hosts.find((each) => each.id === "local")
      : pageWait.host
        ? brokeredHostOf(pageWait.host)
        : pageWait.found
          ? app.hosts.find((each) => each.id === pageWait.found)
          : undefined,
  );
  const needsSignIn = $derived(app.hostedPages.configured && app.accounts.status === "signed-out" && !app.accounts.checking);
  const attached = $derived(host !== undefined && app.attachedHostId === host.id);

  // A machine sends its pages at once, so one still missing after this was removed.
  const MISSING_MS = 8000;
  let missing = $state(false);
  $effect(() => {
    void pageWait.page;
    missing = false;
    if (!attached) return;
    const timer = setTimeout(() => (missing = true), MISSING_MS);
    return () => clearTimeout(timer);
  });

  const words = $derived.by(() => {
    if (needsSignIn) return "Sign in to open the page this link names.";
    if (app.accounts.status === "signing-in") return "Waiting for your passkey.";
    if (app.accounts.checking) return "Checking your sign-in.";
    if (!host && pageWait.host) {
      return app.hostedPages.configured && app.accounts.listed ? "The machine that keeps this page is not on your account." : "Looking for the machine that keeps this page.";
    }
    if (!host) {
      if (pageWait.missing === null) return "Looking for this page.";
      // A machine or the pages server saw it go, so a silent machine changes nothing.
      if (pageWait.removed) return PAGE_REMOVED;
      if (pageWait.missing.length) return `This page did not open. ${pageWait.missing.join(", ")} could not say whether it keeps it.`;
      return app.hostedPages.openError || PAGE_REMOVED;
    }
    if (host.status.kind === "unreachable") return `${host.label} is not answering, so the page cannot open yet.`;
    if (missing) return PAGE_REMOVED;
    return `Opening the page from ${host.label}.`;
  });

  // A page a restart reopens that has since gone leaves the app home, with nothing said.
  $effect(() => {
    if (pageWait.page && pageWait.quiet && words === PAGE_REMOVED) stopPageWait();
  });
</script>

{#if pageWait.page}
  <div class="wait">
    <p role="status">{words}</p>
    {#if app.accounts.error && needsSignIn}<p class="failure" role="alert">{app.accounts.error}</p>{/if}
    <div class="row">
      {#if needsSignIn}
        <button type="button" class="button primary" onclick={() => (app.accounts.hop ? signInThroughBrowser() : signIn())}>Sign in with a passkey</button>
      {/if}
      <button type="button" class="button" onclick={stopPageWait}>Not now</button>
    </div>
  </div>
{/if}

<style>
  .wait {
    position: fixed; z-index: 60; left: 50%; bottom: calc(var(--bottom-clear) + 16px); transform: translateX(-50%); box-sizing: border-box; width: min(420px, calc(100vw - 24px));
    display: flex; flex-direction: column; gap: 10px; padding: 16px; border-radius: 12px; background: var(--surface); border: 1px solid var(--control-line); color: var(--text);
  }
  p { margin: 0; font-size: 15px; }
  .failure { color: var(--danger-text); font-size: 13px; }
  .row { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
