// The look of the whole window, put on the page's root as classes that style.css reads: the
// theme (none for Ink) and m-dark when it is dark. Dark follows this computer while the mode is
// "system", and changes when the computer does.

import { prefs, type Mode, type Theme } from './prefs.svelte'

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
  })
}
