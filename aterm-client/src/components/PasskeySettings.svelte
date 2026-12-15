<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import type { PasskeyInfo } from "../lib/accounts";
  import { accountsFailure, addPasskeyHere, listPasskeys, passkeyCodeForOtherBrowser, removePasskey } from "../lib/app.svelte";
  import QrCode from "./QrCode.svelte";

  // Passkeys on the account (COI-5249). A code for another browser shows only here, as text and a
  // QR, and never as a link: it lets one passkey be added for two minutes.
  let list = $state<PasskeyInfo[] | null>(null);
  let googleLinked = $state(false);
  let problem = $state("");
  let unread = $state("");
  // An accounts server without these routes answers 404: show nothing, not a broken list.
  let offered = $state(true);
  let busy = $state<"add" | "code" | "remove" | null>(null);
  let label = $state("");
  let note = $state("");
  let asking = $state<PasskeyInfo | null>(null);
  let shown = $state<{ code: string; address: string } | null>(null);
  let expiry: ReturnType<typeof setTimeout> | undefined;

  const dateOf = (each: PasskeyInfo) => (each.created ? `Added ${new Date(each.created * 1000).toLocaleDateString()}` : "Added before dates were kept");

  function words(error: unknown): string {
    const status = (error as { status?: number } | null)?.status;
    const code = (error as { code?: string } | null)?.code;
    if (code === "code_invalid") return "That code is used up or has run out. Make a new one.";
    if (code === "stale") return "That took too long. Try again.";
    if (code === "forbidden" && busy === "add") return "This account already has 10 passkeys. Remove one first.";
    if (code === "forbidden") return "Accounts removes a passkey only from a sign-in made with a passkey, and never the last one. Sign out, sign in with a passkey, then try again.";
    if (status === 401) return "Accounts did not accept that passkey. Try again.";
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

  async function add(): Promise<void> {
    busy = "add";
    note = "";
    problem = "";
    try {
      const made = await addPasskeyHere(label.trim() || undefined);
      note = `Added ${made.label}. It signs in on this device.`;
      label = "";
      await load();
    } catch (error) {
      problem = words(error);
    } finally {
      busy = null;
    }
  }

  async function other(): Promise<void> {
    busy = "code";
    note = "";
    problem = "";
    try {
      const made = await passkeyCodeForOtherBrowser();
      const name = label.trim();
      shown = { code: made.code, address: `${made.origin}/#add=${made.code}${name ? `&label=${encodeURIComponent(name)}` : ""}` };
      clearTimeout(expiry);
      expiry = setTimeout(() => {
        shown = null;
        note = "The code ran out. Make a new one to add a passkey in another browser.";
      }, made.expiresIn * 1000);
    } catch (error) {
      problem = words(error);
    } finally {
      busy = null;
    }
  }

  function done(): void {
    clearTimeout(expiry);
    shown = null;
    void load();
  }

  async function remove(each: PasskeyInfo): Promise<void> {
    busy = "remove";
    problem = "";
    try {
      await removePasskey(each.id);
      asking = null;
      note = `Removed ${each.label}.`;
      await load();
    } catch (error) {
      problem = words(error);
    } finally {
      busy = null;
    }
  }

  onMount(() => void load());
  onDestroy(() => clearTimeout(expiry));
</script>

{#if offered}
<section class="passkeys" aria-labelledby="passkeys-label">
  <h3 id="passkeys-label">Passkeys</h3>
  {#if list}
    <ul>
      {#each list as each (each.id)}
        <li>
          <span class="name">{each.label}</span>
          <span class="meta">{dateOf(each)}{each.backupState ? ", synced by its provider" : ""}</span>
          {#if list.length > 1}
            <button type="button" disabled={busy !== null} onclick={() => (asking = each)}>Remove {each.label}</button>
          {/if}
        </li>
      {/each}
    </ul>
  {:else if unread}
    <p class="meta">Your passkeys could not be read. {unread}</p>
  {:else}
    <p class="meta">Reading your passkeys.</p>
  {/if}
  {#if asking}
    <div class="confirm" role="group" aria-label="Remove {asking.label}?">
      <p>Remove {asking.label}? A device that holds only this passkey can no longer sign in. Sessions stay signed in.</p>
      <div class="row">
        <button type="button" disabled={busy !== null} onclick={() => remove(asking!)}>{busy === "remove" ? "Removing" : "Yes, remove it"}</button>
        <button type="button" disabled={busy !== null} onclick={() => (asking = null)}>Cancel</button>
      </div>
    </div>
  {/if}
  <label class="name-field">
    <span>Name for a new passkey, optional</span>
    <input type="text" maxlength="64" bind:value={label} placeholder="Chrome on this Mac" autocomplete="off" />
  </label>
  <div class="row">
    <button type="button" disabled={busy !== null} onclick={add}>{busy === "add" ? "Waiting for the passkey prompt" : "Add a passkey on this device"}</button>
    <button type="button" disabled={busy !== null} onclick={other}>{busy === "code" ? "Waiting for the passkey prompt" : "Add a passkey in another browser"}</button>
  </div>
  {#if googleLinked}
    <p class="meta">Google is linked here, so any browser can also add a passkey from the accounts page with Continue with Google.</p>
  {/if}
  {#if shown}
    <div class="code" role="group" aria-label="Code for another browser">
      <p>In the other browser, scan this or open the accounts page and type the code. It works once, for two minutes.</p>
      <QrCode text={shown.address} label="QR code that opens the accounts page with this code" />
      <p class="digits" aria-label="Code">{shown.code}</p>
      <p class="meta">{shown.address.split("/#")[0]}</p>
      <div class="row"><button type="button" onclick={done}>Done</button></div>
    </div>
  {/if}
  {#if note}<p class="note" role="status">{note}</p>{/if}
  {#if problem}<p role="alert" class="bad">{problem}</p>{/if}
</section>
{/if}

<style>
  .passkeys { display: flex; flex-direction: column; gap: 8px; margin-top: 8px; }
  h3 { margin: 0; font: 600 12px var(--font-body); letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; }
  .name { color: var(--text); font-size: 15px; overflow-wrap: anywhere; }
  .meta { color: var(--muted); font-size: 13px; margin: 0; overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  button { min-height: 44px; min-width: 44px; padding: 0 14px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 600 14px var(--font-body); }
  button:focus-visible, input:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px; }
  button:disabled { opacity: 0.5; cursor: progress; }
  .name-field { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--muted); }
  input { min-height: 44px; padding: 0 10px; border-radius: 8px; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: 15px var(--font-body); }
  .confirm, .code { display: flex; flex-direction: column; gap: 8px; padding: 10px 12px; border-radius: 10px; border: 1px solid var(--warn-line); background: var(--warn-fill); }
  .confirm p { margin: 0; font-size: 14px; line-height: 1.4; color: var(--warn-text); }
  .code p { margin: 0; font-size: 14px; line-height: 1.4; color: var(--text); }
  .digits { font: 600 24px var(--font-mono, monospace); letter-spacing: 0.12em; user-select: all; }
  .note { margin: 0; color: var(--text); font-size: 14px; }
  .bad { margin: 0; color: var(--warn-text); font-size: 14px; }
</style>
