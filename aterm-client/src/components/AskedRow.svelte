<script lang="ts">
  import UtcText from "./UtcText.svelte";
  import type { AskDone } from "../lib/app.svelte";

  // A question that ended, left in the transcript where it was asked, and what was
  // picked (COI-5442).
  let { done, identity }: { done: AskDone; identity: string } = $props();
  const picked = $derived(done.picks.map((pick) => done.ask.options[pick]?.label).filter((label): label is string => !!label));
  const outcome = $derived.by(() => {
    if (done.outcome === "cancelled") return "Cancelled.";
    if (done.outcome === "timed_out") return "Timed out.";
    const said = [...picked, ...(done.text ? [`"${done.text}"`] : [])];
    return said.length ? `Answered: ${said.join(", ")}` : "Answered.";
  });
</script>

<div class="asked" data-ask={done.ask.id} data-outcome={done.outcome}>
  <p class="who">{identity} asked{#if done.ask.header}<span class="chip"><UtcText text={done.ask.header} at={done.at} /></span>{/if}</p>
  <p class="question"><UtcText text={done.ask.question} at={done.at} /></p>
  <p class="outcome"><UtcText text={outcome} at={done.at} /></p>
</div>

<style>
  .asked { margin: 8px 12px; padding: 8px 12px; border-radius: 10px; border: 1px solid var(--line); border-left: 4px solid var(--brand); background: var(--surface); color: var(--text); }
  p { margin: 0; }
  .who { display: flex; align-items: center; gap: 8px; font: 600 12px var(--font-body); letter-spacing: 0.08em; text-transform: uppercase; color: var(--brand-text); }
  .chip { padding: 0 8px; border-radius: 999px; border: 1px solid var(--control-line); color: var(--text-soft); letter-spacing: 0; text-transform: none; }
  .question { margin-top: 4px; font: 400 15px/1.5 var(--font-body); overflow-wrap: anywhere; white-space: pre-wrap; }
  .outcome { margin-top: 4px; font: 600 14px var(--font-body); color: var(--brand-text); overflow-wrap: anywhere; }
  [data-outcome="cancelled"] .outcome, [data-outcome="timed_out"] .outcome { color: var(--text-soft); }
</style>
