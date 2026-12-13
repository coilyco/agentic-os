<script lang="ts">
  import { onMount } from "svelte";
  import { app } from "../lib/app.svelte";
  import { openExternal } from "../lib/open-external";
  import { loginOver, shownLogins, type OperatorLogin } from "../lib/operator-logins";
  import { cancelLogin, operatorLogins, putOffLogin, refreshOperatorLogins, seenLogins, sendLoginCode, takeLogins } from "../lib/operator-logins.svelte";

  // AWS and gcloud sign-ins the host is running (COI-4701). Not a dialog: it sits at the top,
  // clear of the unlock at the bottom, which a locked phone needs before it gets the link.
  const shown = $derived(shownLogins(operatorLogins.list, seenLogins, operatorLogins.putOff));
  // Locked, they fold into one short card, so the page's own unlock words stay in view.
  const locked = $derived(app.typing.allowed ? [] : shown.filter((each) => !loginOver(each)));
  let codes = $state<Record<string, string>>({});
  let notes = $state<Record<string, string>>({});

  $effect(() => {
    const connection = app.connection;
    operatorLogins.list = [];
    if (!connection) return;
    return connection.subscribe((event) => {
      if (event.type === "operator_logins") takeLogins(event.logins);
      else if (event.type === "features") void refreshOperatorLogins();
    });
  });

  // A locked device is listed no link, so ask again the moment it may type.
  $effect(() => {
    if (app.typing.allowed) void refreshOperatorLogins();
  });

  onMount(() => {
    const back = () => document.visibilityState === "visible" && void refreshOperatorLogins();
    document.addEventListener("visibilitychange", back);
    return () => document.removeEventListener("visibilitychange", back);
  });

  async function open(login: OperatorLogin): Promise<void> {
    const opened = await openExternal(login.url);
    notes[login.id] = opened.ok ? "" : opened.message;
  }

  function submit(event: SubmitEvent, id: string): void {
    event.preventDefault();
    const code = (codes[id] ?? "").trim();
    if (!code) return;
    codes[id] = "";
    void sendLoginCode(id, code);
  }
</script>

{#if shown.length}
  <aside class="logins" aria-label="Sign-ins the host is asking for">
    {#if locked.length}
      <section class="card" aria-labelledby="login-locked">
        <h2 id="login-locked">{locked.map((each) => each.title).join(" and ")} sign-in</h2>
        <p class="foot"><span role="status">Unlock this device for the link.</span><button type="button" class="quiet" onclick={() => locked.forEach((each) => putOffLogin(each.id))}>Not now</button></p>
      </section>
    {/if}
    {#each shown.filter((each) => !locked.includes(each)) as login (login.id)}
      <section class="card" aria-labelledby="login-{login.id}">
        <h2 id="login-{login.id}">{login.state === "done" ? `${login.title} is signed in` : login.state === "failed" ? `${login.title} sign-in stopped` : `${login.title} sign-in`}</h2>
        {#if login.state === "failed"}
          <p role="alert">{login.error}</p>
        {:else if login.state === "starting"}
          <p role="status">Asking {login.title} for a sign-in page.</p>
        {:else if login.state === "finishing"}
          <p role="status">Finishing the sign-in.</p>
        {:else if login.state === "waiting"}
          {#if login.url}
            <button type="button" class="button primary" onclick={() => open(login)}>Open sign-in page</button>
            {#if login.userCode}<p>The page should show the code <code>{login.userCode}</code>. If it shows another, do not approve.</p>{/if}
            {#if login.needsCode}
              <form onsubmit={(event) => submit(event, login.id)}>
                <label for="code-{login.id}">Code from the sign-in page</label>
                <input id="code-{login.id}" bind:value={codes[login.id]} placeholder="Paste the code" autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" enterkeyhint="go" />
                <button type="submit" class="button primary" disabled={!(codes[login.id] ?? "").trim()}>Finish</button>
              </form>
            {/if}
          {/if}
        {/if}
        {#if notes[login.id]}<p role="alert">{notes[login.id]}</p>{/if}
        {#if operatorLogins.errors[login.id]}<p role="alert">{operatorLogins.errors[login.id]}</p>{/if}
        <p class="foot">
          {#if !loginOver(login)}<button type="button" class="quiet" onclick={() => cancelLogin(login.id)}>Stop this sign-in</button>{/if}
          <button type="button" class="quiet" onclick={() => putOffLogin(login.id)}>{loginOver(login) ? "Close" : "Not now"}</button>
        </p>
      </section>
    {/each}
  </aside>
{/if}

<style>
  .logins { position: fixed; top: calc(var(--top-clear) + 8px); left: max(8px, var(--safe-left)); right: max(8px, var(--safe-right)); z-index: 70; display: grid; justify-items: center; gap: 8px; max-height: 80dvh; overflow-y: auto; pointer-events: none; }
  .card { pointer-events: auto; width: min(100%, 440px); display: flex; flex-direction: column; gap: 8px; padding: 14px 16px; background: var(--ground); color: var(--text); border: 1px solid var(--line); border-radius: 12px; box-shadow: 0 8px 24px rgb(0 0 0 / 0.35); }
  h2 { margin: 0; font-size: 1rem; }
  p { margin: 0; overflow-wrap: anywhere; }
  code { white-space: nowrap; }
  .button:disabled { opacity: 0.45; }
  form { display: flex; flex-direction: column; gap: 6px; }
  input { font: inherit; min-height: 44px; padding: 8px 10px; background: transparent; color: inherit; border: 1px solid var(--line); border-radius: 8px; }
  .foot { display: flex; justify-content: flex-end; align-items: center; gap: 12px; }
  .foot span { flex: 1; }
  .quiet { font: inherit; min-height: 44px; background: none; border: 0; padding: 0 4px; color: inherit; text-decoration: underline; cursor: pointer; }
</style>
