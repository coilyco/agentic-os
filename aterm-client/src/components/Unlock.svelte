<script lang="ts">
  import { accountPathNow, app } from "../lib/app.svelte";
  import AccountUnlock from "./AccountUnlock.svelte";
  import DeviceKeyUnlock from "./DeviceKeyUnlock.svelte";
  import PasskeyUnlock from "./PasskeyUnlock.svelte";

  // The account leads where it can open this machine. The app's own key and the page's passkey follow.
  let { always = false }: { always?: boolean } = $props();
  const fallback = $derived(accountPathNow().kind === "reopen");
</script>

{#if app.brokered}
  <AccountUnlock />
{:else}
  <AccountUnlock />
  {#if app.deviceKeyAvailable}
    <DeviceKeyUnlock {always} {fallback} />
  {:else}
    <PasskeyUnlock {always} {fallback} />
  {/if}
{/if}
