// The sizes and fonts of the Look section: zoom, interface text, the font, and the size of a
// message's text. Kept as prefs (prefs.svelte.ts), in the settings file (settings.ts), and put
// on the page by look.svelte.ts.

/** Zoom, in percent: the whole app, scaled. */
export const ZOOM = { least: 80, most: 150, step: 5, start: 100 } as const

export function okZoom(n: number): boolean {
  return Number.isInteger(n) && n >= ZOOM.least && n <= ZOOM.most && n % ZOOM.step === 0
}

/** Interface text: how much the letters, and the rows they sit in, grow. Zoom scales everything. */
export const TEXT_SIZES = ['small', 'default', 'large', 'largest'] as const
export type TextSize = (typeof TEXT_SIZES)[number]
export const TEXT_SCALE: Record<TextSize, number> = { small: 0.93, default: 1, large: 1.14, largest: 1.28 }
export const TEXT_NAMES: Record<TextSize, string> = { small: 'Small', default: 'Default', large: 'Large', largest: 'Largest' }

/** Message text, in pixels: what a message's unsized text starts from. Go takes 10 to 32. */
export const MESSAGE_TEXT = { least: 12, most: 24, start: 16 } as const

export function okMessageText(n: number): boolean {
  return Number.isInteger(n) && n >= MESSAGE_TEXT.least && n <= MESSAGE_TEXT.most
}

/** The fonts offered, each with the families it asks for. 'theme' is each theme's own. */
export const FONTS: { id: string; name: string; family: string | null }[] = [
  { id: 'theme', name: "The theme's", family: null },
  { id: 'fraunces', name: 'Fraunces', family: "'Fraunces Variable', Georgia, serif" },
  { id: 'inter', name: 'Inter', family: "'Inter Variable', system-ui, sans-serif" },
  { id: 'atkinson', name: 'Atkinson Hyperlegible', family: "'Atkinson Hyperlegible Next Variable', system-ui, sans-serif" },
  { id: 'mono', name: 'JetBrains Mono', family: "'JetBrains Mono Variable', ui-monospace, monospace" },
  { id: 'system', name: "The system's", family: 'system-ui, sans-serif' },
]

/**
 * Whether a font is one Inkling can ask for: one of FONTS, or the name of another installed on
 * this computer. A name is letters, figures, spaces, dots, hyphens and underscores, so it can be
 * quoted in CSS as it is.
 */
export function okFont(font: string): boolean {
  return FONTS.some((f) => f.id === font) || isFontName(font)
}

export function isFontName(font: string): boolean {
  return /^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,63}$/u.test(font) && !FONTS.some((f) => f.id === font)
}

/** The families a font asks for, or null for the theme's own. */
export function fontFamily(font: string): string | null {
  const known = FONTS.find((f) => f.id === font)
  if (known) return known.family
  return isFontName(font) ? `'${font}', system-ui, sans-serif` : null
}

/** A font as the user would say it. */
export function fontName(font: string): string {
  return FONTS.find((f) => f.id === font)?.name ?? font
}
