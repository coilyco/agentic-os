<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import type { PasskeyInfo } from "../lib/accounts";
  import { accountsFailure, app, createPasskeyOnAccounts, listPasskeys, passkeyCodeForAnotherBrowser, removePasskey, renamePasskey } from "../lib/app.svelte";
  import { PROVIDER_ICONS } from "../lib/passkey-providers";

  // The passkeys on the account, one card each (COI-5249). Passkeys are made on accounts' own
  // page, since the relying party is its domain, so Create only sends the person there.
  let list = $state<PasskeyInfo[] | null>(null);
  let googleLinked = $state(false);
  let unread = $state("");
  // An accounts server without these routes answers 404: show nothing, not a broken list.
  let offered = $state(true);
  let busy = $state<"create" | "code" | "remove" | "rename" | null>(null);
  let shown = $state<{ code: string; origin: string; until: number } | null>(null);
  let now = $state(Date.now());
  let tick: ReturnType<typeof setInterval> | undefined;
  let asking = $state<PasskeyInfo | null>(null);
  let renaming = $state<{ id: string; text: string } | null>(null);
  let removed = $state<string | null>(null);
  let problem = $state("");
  let note = $state("");

  const SECURITY_KEY = ["usb", "nfc", "ble", "smart-card"];
  const day = (seconds: number) => new Date(seconds * 1000).toLocaleDateString(undefined, { dateStyle: "medium" });
  const iconFor = (each: PasskeyInfo) => PROVIDER_ICONS.find(([name]) => each.provider?.toLowerCase().startsWith(name.toLowerCase()))?.[1];
  const kind = (each: PasskeyInfo) => {
    if (each.transports.length === 0) return "";
    return each.transports.every((transport) => SECURITY_KEY.includes(transport)) ? "On a security key" : "On a device";
  };

  function words(error: unknown): string {
    const status = (error as { status?: number } | null)?.status;
    const code = (error as { code?: string } | null)?.code;
    if (status === 404 && busy === "rename") return "That passkey is no longer on this account.";
    if (code === "forbidden" && busy === "code") return "Accounts would not make a code. Sign in again, then try once more.";
    if (code === "forbidden") return "Accounts changes passkeys only from a sign-in made with a passkey. Sign out, sign in with a passkey, then try again.";
    return accountsFailure(error);
  }

  async function load(): Promise<void> {
    try {
      const held = await listPasskeys();
      list = held.passkeys;
      googleLinked = held.googleLinked;
      unread = "";
    } catch (error) {
      if ((error as { status?: number } | null)?.status === 404) offered = false;
      unread = words(error);
    }
  }

  async function create(): Promise<void> {
    busy = "create";
    problem = "";
    note = "";
    await createPasskeyOnAccounts();
    // A page that left for accounts never gets here. An app, or a failure, does.
    problem = app.accounts.error;
    busy = null;
  }

  async function showCode(mayLeave = true): Promise<void> {
    busy = "code";
    problem = "";
    note = "";
    try {
      const made = await passkeyCodeForAnotherBrowser(mayLeave);
      if (made.kind === "left") return;
      shown = { code: made.code, origin: made.origin, until: Date.now() + made.expiresIn * 1000 };
      now = Date.now();
      clearInterval(tick);
      tick = setInterval(() => {
        now = Date.now();
        if (shown && now >= shown.until) {
          shown = null;
          clearInterval(tick);
          note = "The code ran out. Make a new one to add a passkey in another browser.";
        }
      }, 1000);
    } catch (error) {
      problem = words(error);
    } finally {
      busy = null;
    }
  }

  function done(): void {
    clearInterval(tick);
    shown = null;
    void load();
  }

  const left = (until: number) => {
    const seconds = Math.max(0, Math.ceil((until - now) / 1000));
    return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
  };

  async function rename(each: PasskeyInfo): Promise<void> {
    const text = renaming?.text.trim();
    if (!text) return;
    busy = "rename";
    problem = "";
    try {
      await renamePasskey(each.id, text);
      renaming = null;
      await load();
    } catch (error) {
      problem = words(error);
    } finally {
      busy = null;
    }
  }

  async function remove(each: PasskeyInfo): Promise<void> {
    busy = "remove";
    problem = "";
    try {
      await removePasskey(each.id);
      asking = null;
      removed = each.label;
      await load();
    } catch (error) {
      problem = words(error);
    } finally {
      busy = null;
    }
  }

  onMount(() => {
    if (app.accounts.backFromAdd) {
      app.accounts.backFromAdd = false;
      note = "Back from the accounts page. The list below is up to date.";
    }
    void load();
    if (app.accounts.codeDue) {
      app.accounts.codeDue = false;
      void showCode(false);
    }
  });
  onDestroy(() => clearInterval(tick));
</script>

{#if offered}
<section class="passkeys" aria-labelledby="passkeys-label">
  <h3 id="passkeys-label">Passkeys</h3>
  <p class="plain">A passkey signs you in with your fingerprint, face, or screen lock. It is saved in your passkey manager, such as iCloud Keychain or Google Password Manager.</p>
  {#if list}
    <ul>
      {#each list as each (each.id)}
        {@const icon = iconFor(each)}
        <li class="card" aria-label={each.label}>
          <span class="icon" aria-hidden="true">
            {#if icon}
              <img src={icon} alt="" width="28" height="28" />
            {:else}
              <svg viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="9" cy="8" r="3.5" /><path d="M2.5 20c0-3.6 2.9-6 6.5-6 1.3 0 2.5.3 3.5.9" /><circle cx="17" cy="14" r="2.5" /><path d="M17 16.5V22m0-2h2m-2 2h2" /></svg>
            {/if}
          </span>
          <div class="body">
            {#if renaming?.id === each.id}
              <label class="rename">
                <span>Name for this passkey</span>
                <input type="text" maxlength="64" bind:value={renaming.text} autocomplete="off" />
              </label>
              <div class="row">
                <button type="button" disabled={busy !== null || !renaming.text.trim()} onclick={() => rename(each)}>{busy === "rename" ? "Saving" : "Save"}</button>
                <button type="button" disabled={busy !== null} onclick={() => (renaming = null)}>Cancel</button>
              </div>
            {:else}
              <div class="head">
                <span class="name">{each.label}</span>
                {#if each.current}<span class="badge">This device</span>{/if}
              </div>
              {#if kind(each)}<span class="meta">{kind(each)}</span>{/if}
              {#if each.created}<span class="meta">Created {day(each.created)}</span>{/if}
              {#if each.lastUsed}<span class="meta">Last used {day(each.lastUsed)}</span>{/if}
              <div class="row">
                <button type="button" disabled={busy !== null} aria-label="Rename {each.label}" onclick={() => (renaming = { id: each.id, text: each.label })}>Rename</button>
                {#if list.length > 1}
                  <button type="button" disabled={busy !== null} aria-label="Remove {each.label}" onclick={() => (asking = each)}>Remove</button>
                {/if}
              </div>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if list.length === 1}<p class="meta">This is your only passkey, so it cannot be removed. Create another one first.</p>{/if}
  {:else if unread}
    <p class="meta">Your passkeys could not be read. {unread}</p>
  {:else}
    <p class="meta">Reading your passkeys.</p>
  {/if}
  {#if asking}
    <div class="confirm" role="alertdialog" aria-modal="true" aria-label="Remove passkey?">
      <p class="title">Remove passkey?</p>
      <p>{asking.label} will no longer sign in to this account. Devices that are already signed in stay signed in.</p>
      <div class="row">
        <button type="button" disabled={busy !== null} onclick={() => remove(asking!)}>{busy === "remove" ? "Removing" : "Remove passkey"}</button>
        <button type="button" disabled={busy !== null} onclick={() => (asking = null)}>Cancel</button>
      </div>
    </div>
  {/if}
  {#if removed}
    <div class="confirm" role="status" aria-label="Passkey removed">
      <p class="title">Passkey removed</p>
      <p>{removed} can no longer be used with any device.</p>
      <p class="meta">Optional step: to stop your passkey manager offering it, remove it there too.</p>
      <div class="row"><button type="button" onclick={() => (removed = null)}>OK</button></div>
    </div>
  {/if}
  <div class="row">
    <button type="button" class="create" disabled={busy !== null} onclick={create}>{busy === "create" ? "Opening the accounts page" : "Create a passkey"}</button>
  </div>
  <p class="meta">This opens the accounts page, where you confirm with a passkey you already have, then create the new one. Your browser can also use a phone.</p>
  <div class="row">
    <button type="button" disabled={busy !== null} onclick={() => showCode()}>{busy === "code" ? "Getting a code" : "Add a passkey on another browser"}</button>
  </div>
  {#if shown}
    <div class="code" role="group" aria-label="Code for another browser">
      <p>In the other browser, open the accounts page below, choose Add this browser to my account, and type this code. It works once.</p>
      <p class="digits" aria-label="Code">{shown.code}</p>
      <p class="meta">Expires in {left(shown.until)}</p>
      <p class="meta">{shown.origin}</p>
      <div class="row"><button type="button" onclick={done}>Done</button></div>
    </div>
  {/if}
  {#if googleLinked}
    <p class="meta">Google is linked here, so any browser can also add a passkey from the accounts page with Continue with Google.</p>
  {/if}
  {#if note}<p class="note" role="status">{note}</p>{/if}
  {#if problem}<p role="alert" class="bad">{problem}</p>{/if}
</section>
{/if}

<style>
  .passkeys { display: flex; flex-direction: column; gap: 10px; margin-top: 8px; }
  h3 { margin: 0; font: 600 12px var(--font-body); letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .card { display: flex; gap: 12px; padding: 12px; border-radius: 10px; border: 1px solid var(--control-line); }
  .icon { flex: none; width: 36px; height: 36px; display: grid; place-items: center; border-radius: 8px; background: #fff; color: var(--brand); }
  .body { display: flex; flex-direction: column; gap: 3px; min-width: 0; flex: 1; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
  .name { color: var(--text); font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
  .badge { font: 600 11px var(--font-body); padding: 2px 8px; border-radius: 999px; border: 1px solid var(--brand); color: var(--brand); }
  .plain, .meta { color: var(--muted); font-size: 13px; line-height: 1.4; margin: 0; overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-top: 4px; }
  button { min-height: 44px; min-width: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 14px var(--font-body); }
  button.create { background: var(--brand); border-color: var(--brand); color: var(--brand-ink, #fff); }
  button:focus-visible, input:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  button:disabled { opacity: 0.5; cursor: progress; }
  .rename { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--muted); }
  input { min-height: 44px; padding: 0 10px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 15px var(--font-body); }
  .confirm { display: flex; flex-direction: column; gap: 8px; padding: 10px 12px; border-radius: 10px; border: 1px solid var(--warn-line); background: var(--warn-fill); }
  .confirm p { margin: 0; font-size: 14px; line-height: 1.4; color: var(--warn-text); }
  .confirm .title { font-weight: 600; }
  .code { display: flex; flex-direction: column; gap: 8px; padding: 12px; border-radius: 10px; border: 1px solid var(--control-line); }
  .code p { margin: 0; font-size: 14px; line-height: 1.4; color: var(--text); }
  .digits { font: 600 30px var(--font-mono, monospace); letter-spacing: 0.12em; user-select: all; }
  .note { margin: 0; color: var(--text); font-size: 14px; }
  .bad { margin: 0; color: var(--warn-text); font-size: 14px; }
</style>
