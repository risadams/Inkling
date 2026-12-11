<script lang="ts">
  // The Inkling mark: an envelope sealed with a drop of ink (the brand canvas, "sealed drop").
  let { size = 26 }: { size?: number } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 64 64" role="img" aria-label="Inkling">
  <rect x="4" y="12" width="56" height="42" rx="7" fill="var(--teal)" />
  <path d="M8.5 17.5 32 38l23.5-20.5" fill="none" stroke="var(--paper-warm)" stroke-width="5" stroke-linecap="round" stroke-linejoin="round" />
  <path d="M32 20C32 20 21.5 32 21.5 39.5a10.5 10.5 0 0 0 21 0C42.5 32 32 20 32 20Z" fill="var(--rose)" stroke="var(--paper-warm)" stroke-width="5.5" stroke-linejoin="round" paint-order="stroke" />
</svg>
