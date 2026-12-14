<script lang="ts">
  import Creature from "../components/Creature.svelte";
  import { app, failedLaunchOf, noticePlace, reconnecting, openByPerson, startAnywhere } from "../lib/app.svelte";
  import type { Role } from "../lib/roster";
  import { sessionCode } from "../lib/sessions";
  import Unlock from "../components/Unlock.svelte";
  import { typingNotice } from "../lib/typing";

  let { role }: { role: Role } = $props();
  const session = $derived(failedLaunchOf(role.slug));
  const launch = $derived(app.launches[role.slug]);
  // A role runs as many instances as you start, so only an open request holds the buttons.
  const starting = $derived(launch?.state === "starting");
  const place = $derived(app.placement?.role === role.slug ? app.placement : null);
  const placing = $derived(place?.state === "placing");
  const attachedLabel = $derived(app.hosts.find((host) => host.id === app.attachedHostId)?.label ?? "this host");
  const running = $derived(app.sessions.filter((each) => each.role === role.slug && each.state !== "failed"));
</script>

<section class="panel" style:--accent={role.color}>
  <div class="title">
    <Creature role={role.slug} color={role.color} size={96} />
    <div>
      <h1>{role.identity}</h1>
      <p class="role">{role.displayName}</p>
    </div>
  </div>
  <p class="purpose">{role.purpose}</p>
  {#if session?.state === "failed"}
    <p class="failure" role="alert"><strong>The last launch failed.</strong> {session.failure}</p>
  {/if}
  {#if running.length}
    <div class="running">
      <p>Running now, and a launch opens another beside {running.length === 1 ? "it" : "them"}:</p>
      <ul>
        {#each running as each (each.id)}
          <li><button class="link" onclick={() => openByPerson(each.id)}>{each.identity} on {each.seat}{!each.given && sessionCode(each) ? ` // ${sessionCode(each)}` : ""}</button></li>
        {/each}
      </ul>
    </div>
  {/if}
  <div class="seats" role="group" aria-label="Start on any host">
    {#each role.seats as seat, index (seat.key)}
      <button class="button" class:primary={index === 0 && session?.state !== "failed"} disabled={placing || starting} onclick={() => startAnywhere(role.slug, seat.key)}>
        Start on {seat.key}, any host
      </button>
    {/each}
  </div>
  <p class="launch-state" data-state={place?.state ?? "idle"} role="status">{place?.text ?? "Placement picks a host that is up. The seat names where it landed."}</p>
  {#if app.connection?.canLaunch}
    <p class="pin">Or only on {attachedLabel}:</p>
    <div class="seats" role="group" aria-label="Launch on a harness">
      {#each role.seats as seat (seat.key)}
        <button class="button" disabled={starting || placing || !app.typing.allowed || reconnecting()} onclick={() => app.connection?.launch(role.slug, seat.key)}>
          Launch on {seat.key}
        </button>
      {/each}
    </div>
    <p class="launch-state" data-state={launch?.state ?? "idle"} role="status">{app.typing.allowed ? (place ? "" : (launch?.text ?? "")) : `Read only. ${typingNotice(app.typing, noticePlace())}`}</p>
    <Unlock />
  {:else if app.connection}
    <p class="howto">Not running. Launching from this window is not wired to the daemon yet, so start it on the host:</p>
    <pre class="mono">treehouse {role.slug}</pre>
  {/if}
</section>

<style>
  .panel { max-width: 760px; padding: 40px clamp(16px, 4vw, 48px); display: flex; flex-direction: column; gap: 18px; }
  .title { display: flex; gap: 14px; align-items: center; }
  h1 { margin: 0; font-family: var(--font-display); font-weight: 600; font-size: clamp(30px, 6vw, 40px); }
  .role { margin: 0; color: color-mix(in srgb, var(--accent) 55%, white); }
  .purpose { margin: 0; color: var(--text-soft); font-size: 17px; }
  .failure { margin: 0; padding: 12px 16px; border: 1px solid var(--danger); border-radius: 10px; background: var(--danger-fill); color: var(--danger-text); }
  .seats { display: flex; gap: 10px; flex-wrap: wrap; }
  .howto { margin: 0; color: var(--muted); }
  .pin { margin: 0; color: var(--muted); }
  .running p { margin: 0 0 6px; color: var(--muted); }
  .running ul { margin: 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: 8px; }
  .link { min-height: 44px; padding: 8px 12px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--text); font: inherit; }
  .link:hover { border-color: var(--brand); }
  .launch-state { margin: 0; min-height: 1.4em; color: var(--muted); }
  .launch-state[data-state="failed"] { color: var(--danger-text); }
  button:disabled { opacity: 0.6; cursor: progress; }
  pre { margin: 0; padding: 12px 16px; border-radius: 8px; background: var(--terminal); border: 1px solid var(--line); color: var(--text); overflow-x: auto; }
</style>
