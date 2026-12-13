<script lang="ts">
  import { MESSAGE_FRAME, isMessageAddress } from './messageFrame'
  import { prefs } from './prefs.svelte'
  import { MESSAGE_TEXT } from './type'

  /** address is what Go's frame.Show returned; title names the message for screen readers. */
  let { address, title }: { address: string; title: string } = $props()

  // Message text, from Look in Settings: Go sets it in the page it serves (internal/frame).
  const src = $derived(prefs.messageText === MESSAGE_TEXT.start ? address : `${address}?text=${String(prefs.messageText)}`)
</script>

{#if isMessageAddress(address)}
  <iframe {src} {title} {...MESSAGE_FRAME}></iframe>
{/if}

<style>
  iframe {
    border: 0;
    width: 100%;
    height: 100%;
  }
</style>
