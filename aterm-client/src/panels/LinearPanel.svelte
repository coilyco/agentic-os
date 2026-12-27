<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Icon from "../components/Icon.svelte";
  import LinearList from "../components/LinearList.svelte";
  import LinearRecord from "../components/LinearRecord.svelte";
  import { tip } from "../lib/tip";
  import { app, closeLinear, showHost } from "../lib/app.svelte";
  import { closeRecord, linear, loadList, resetLinear } from "../lib/linear.svelte";

  // The welcome's features arrive after the screen can open, and `arrived` is what says so.
  const channel = $derived(app.feedbackHost.arrived ? app.connection?.linear : undefined);
  const inRecord = $derived(linear.open !== null);

  // One ask when the host's channel is there, and one more each time a record is put away. The
  // ask reads and writes the list it fills, so it runs untracked or its own answer would re-run it.
  $effect(() => {
    if (channel && !linear.open) untrack(() => void loadList(channel));
  });

  // Another host's records never show here: leaving the screen drops every one.
  onMount(() => resetLinear);
</script>

<section class="linear" aria-labelledby="linear-title">
  <header>
    <button type="button" class="button square back" aria-label={inRecord ? "Back to the list" : "Back"} use:tip={inRecord ? "Back to the list" : "Back"} onclick={inRecord ? closeRecord : closeLinear}><Icon name="back" /></button>
    <h1 id="linear-title" class="th-heading">Linear</h1>
  </header>

  {#if !app.attachedHostId}
    <div class="th-empty">
      <p class="th-empty__title">No host is connected.</p>
      <p class="th-empty__body">Linear records come through a host. Pick one to see them.</p>
      <button type="button" class="button" onclick={showHost}>Pick a host</button>
    </div>
  {:else if !app.feedbackHost.arrived}
    <div class="th-empty" role="status"><p class="th-empty__title">Asking this host what it offers.</p></div>
  {:else if !channel}
    <div class="th-empty">
      <p class="th-empty__title">This host does not offer Linear.</p>
      <p class="th-empty__body">It needs a Linear sign-in in its own settings file. Another host may have one.</p>
    </div>
  {:else if inRecord}
    <LinearRecord {channel} />
  {:else}
    <p class="lede">What is waiting on you, newest activity first.</p>
    <LinearList {channel} />
  {/if}
</section>

<style>
  .linear { max-width: 720px; width: 100%; box-sizing: border-box; padding: 24px clamp(16px, 4vw, 48px) 40px; display: flex; flex-direction: column; gap: 18px; animation: side-in 200ms var(--ease-arrive); }
  header { display: flex; align-items: center; gap: 14px; }
  .lede { margin: 0; color: var(--muted); font-size: 15px; }
</style>
