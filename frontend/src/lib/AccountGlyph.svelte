<script lang="ts">
  // An account's glyph, as the rail and Settings draw it: its provider's, its initial, or a picture.
  import Icon from './Icon.svelte'
  import type { Glyph } from './accountLook'

  let { glyph, letter, size = 20 }: { glyph: Glyph; letter: string; size?: number } = $props()
</script>

{#if glyph === 'initial'}{letter}{:else}<Icon name={glyph} {size} />{/if}
