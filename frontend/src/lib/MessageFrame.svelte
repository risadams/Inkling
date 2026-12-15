<script lang="ts">
  import { MESSAGE_FRAME, isMessageAddress } from './messageFrame'
  import { prefs } from './prefs.svelte'
  import { MESSAGE_TEXT } from './type'

  /** address is what Go's frame.Show returned; title names the message for screen readers. */
  let { address, title }: { address: string; title: string } = $props()

  // Message text, from Look in Settings: Go sets it in the page it serves (internal/frame).
  const src = $derived(prefs.messageText === MESSAGE_TEXT.start ? address : `${address}?text=${String(prefs.messageText)}`)
</script>

<!-- A new address is a new frame, not the old one sent elsewhere: changing a frame's src while
     it loads can leave it blank, and each change would be a step in the window's history. -->
{#if isMessageAddress(address)}
  {#key src}
    <iframe {src} {title} {...MESSAGE_FRAME}></iframe>
  {/key}
{/if}

<style>
  iframe {
    border: 0;
    width: 100%;
    height: 100%;
  }
</style>
