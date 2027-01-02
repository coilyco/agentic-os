<script lang="ts">
  import { onMount, tick } from "svelte";
  import PlanUsage from "./PlanUsage.svelte";
  import WidgetTile from "./WidgetTile.svelte";
  import { app, removeWidget } from "../lib/app.svelte";
  import { homeScreen, pinToHome } from "../lib/home-widgets";
  import { isPlanUsage } from "../lib/plan-usage";
  import { decodeWidgets } from "../lib/widgets";

  // The pinned tiles. With no widgets there is no section at all.
  // A read-only device reads them too, and only Remove needs typing.
  let now = $state(Date.now());
  let heading = $state<HTMLElement>();
  // The daemon's plan usage draws as bars above the tiles, never as a tile too (COI-6552).
  const usage = $derived(app.widgets.find(isPlanUsage));
  const widgets = $derived(app.widgets.filter((widget) => widget !== usage));
  const onHome = homeScreen() !== null;

  const from = (session: string) => app.sessions.find((each) => each.id === session)?.identity ?? session;

  onMount(() => {
    // Dev server only, `?widgets=fixtures`, until a daemon sends widgets.
    if (import.meta.env.DEV && new URLSearchParams(location.search).get("widgets") === "fixtures") {
      void import("../testing/widget-frames").then(({ usageFrame, widgetFrames }) => {
        app.widgets = decodeWidgets([usageFrame(Date.now()), ...widgetFrames(Date.now())]);
      });
    }
    const timer = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(timer);
  });

  async function remove(id: string): Promise<void> {
    removeWidget(id);
    await tick();
    heading?.focus();
  }
</script>

{#if usage}
  <PlanUsage widget={usage} {now} onpin={onHome ? () => pinToHome(app.attachedHostId ?? "", usage.id) : undefined} />
{/if}

{#if widgets.length}
  <section class="widgets" aria-labelledby="overview-widgets">
    <h2 id="overview-widgets" tabindex="-1" bind:this={heading}>Widgets <span class="n">{widgets.length}</span></h2>
    <div class="grid">
      {#each widgets as widget (widget.id)}
        <WidgetTile {widget} {now} from={from(widget.session)} onremove={app.typing.allowed ? () => remove(widget.id) : undefined} onpin={onHome ? () => pinToHome(app.attachedHostId ?? "", widget.id) : undefined} />
      {/each}
    </div>
  </section>
{/if}

<style>
  .widgets { display: flex; flex-direction: column; gap: 12px; }
  h2 { margin: 0 4px; font-family: var(--font-display); font-size: 13px; font-weight: 600; letter-spacing: 0.12em; text-transform: uppercase; color: var(--muted); }
  .n { margin-left: 4px; font-weight: 400; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(240px, 100%), 1fr)); gap: 12px; }
</style>
