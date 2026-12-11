<script lang="ts">
  import { MESSAGE_FRAME, isMessageAddress } from './messageFrame'

  /** address is what Go's frame.Show returned; title names the message for screen readers. */
  let { address, title }: { address: string; title: string } = $props()
</script>

{#if isMessageAddress(address)}
  <iframe src={address} {title} {...MESSAGE_FRAME}></iframe>
{/if}

<style>
  iframe {
    border: 0;
    width: 100%;
    height: 100%;
  }
</style>
