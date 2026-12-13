// The look of the whole window, put on the page's root as classes that style.css reads: the
// theme (none for Ink) and m-dark when it is dark. Dark follows this computer while the mode is
// "system", and changes when the computer does.
//
// The sizes go on the root too: zoom scales the whole page; --ui is how much the interface's
// letters grow (style.css and the components size their text by it); a font chosen stands in for
// the theme's own --font.

import { prefs, type Mode, type Theme } from './prefs.svelte'
import { TEXT_SCALE, fontFamily } from './type'

/** The root's classes for a theme and a mode, given whether this computer is dark. */
export function lookClasses(theme: Theme, mode: Mode, systemDark: boolean): string[] {
  const classes = theme === 'ink' ? [] : [`t-${theme}`]
  if (mode === 'dark' || (mode === 'system' && systemDark)) classes.push('m-dark')
  return classes
}

const ALL = ['t-corporate', 't-phosphor', 't-contrast', 'm-dark']

/** Puts the look on the root now, and keeps it there as the settings and the computer change. */
export function startLook(root: HTMLElement = document.documentElement) {
  const media = window.matchMedia('(prefers-color-scheme: dark)')
  let systemDark = $state(media.matches)
  media.addEventListener('change', (e) => (systemDark = e.matches))
  $effect.root(() => {
    $effect(() => {
      root.classList.remove(...ALL)
      root.classList.add(...lookClasses(prefs.theme, prefs.mode, systemDark))
    })
    $effect(() => {
      root.style.zoom = prefs.zoom === 100 ? '' : String(prefs.zoom / 100)
    })
    $effect(() => {
      root.style.setProperty('--ui', String(TEXT_SCALE[prefs.text]))
    })
    $effect(() => {
      const family = fontFamily(prefs.font)
      if (family) root.style.setProperty('--font', family)
      else root.style.removeProperty('--font')
    })
  })
}
