// Settings' sections, and the settings in each by name, for the list down the side and for its
// search box.

export type SectionId = 'look' | 'accounts' | 'mail' | 'sending' | 'encryption' | 'labels' | 'calendar' | 'people' | 'tasks' | 'keyboard' | 'computer'

export interface Section {
  id: SectionId
  label: string
  /** Where what is set here is kept, said under the heading. */
  kept: string
}

export const SECTIONS: Section[] = [
  { id: 'look', label: 'Look', kept: 'Kept on this computer and in your settings file' },
  { id: 'accounts', label: 'Accounts', kept: 'Their sign-ins stay on this computer' },
  { id: 'mail', label: 'Mail', kept: 'Kept on this computer and in your settings file' },
  { id: 'sending', label: 'Sending', kept: 'Kept on this computer and in your settings file' },
  { id: 'encryption', label: 'Encryption', kept: "Kept in each account's store, on this computer" },
  { id: 'labels', label: 'Labels and filters', kept: 'Kept by Gmail, for each account' },
  { id: 'calendar', label: 'Calendar', kept: 'Kept on this computer and in your settings file' },
  { id: 'people', label: 'People', kept: 'Read from Google as you look · nothing kept' },
  { id: 'tasks', label: 'Tasks', kept: 'Read from Google as you look · nothing kept' },
  { id: 'keyboard', label: 'Keyboard', kept: 'The same on every computer' },
  { id: 'computer', label: 'This computer', kept: 'Kept on this computer alone' },
]

/** One setting, as the search box finds it: by its name, or the words that say what it does. */
export interface Entry {
  section: SectionId
  /** The id of the row it is in, to go to. */
  row: string
  name: string
  hint: string
}

export const ENTRIES: Entry[] = [
  { section: 'look', row: 'set-theme', name: 'Theme', hint: 'Ink, Corporate, Phosphor or High Contrast: colours, font and shapes' },
  { section: 'look', row: 'set-mode', name: 'Light or dark', hint: 'Dark mode, or as this computer is set' },
  { section: 'look', row: 'set-zoom', name: 'Zoom', hint: 'Scale the whole app' },
  { section: 'look', row: 'set-text', name: 'Interface text', hint: 'Larger or smaller letters in menus, lists and the side pane' },
  { section: 'look', row: 'set-text', name: 'Font', hint: "The theme's, another offered, or one on this computer" },
  { section: 'look', row: 'set-message', name: 'Message text', hint: 'The size of mail as you read it' },
  { section: 'accounts', row: 'set-add', name: 'Add an account', hint: 'Gmail, Microsoft 365, Outlook.com or other mail over IMAP' },
  { section: 'accounts', row: 'set-accounts', name: 'Contacts and the directory', hint: 'Suggest addresses from Google, for each account' },
  { section: 'accounts', row: 'set-accounts', name: 'Google Tasks', hint: 'Turn on tasks for each account' },
  { section: 'accounts', row: 'set-accounts', name: 'Colour labels of events', hint: 'For each account' },
  { section: 'accounts', row: 'set-accounts', name: 'Gmail filters', hint: 'Let Inkling see and make them, for each account' },
  { section: 'accounts', row: 'set-accounts', name: 'Remove an account', hint: 'Sign it out and delete its mail from this computer' },
  { section: 'accounts', row: 'set-accounts', name: 'Check access', hint: 'What Google lets the sign-in do' },
  { section: 'mail', row: 'set-tabs', name: "Split the inbox into Gmail's tabs", hint: 'Primary, Social, Promotions, Updates and Forums' },
  { section: 'mail', row: 'set-threads', name: 'Group mail into conversations', hint: 'Or each message a row of its own' },
  { section: 'sending', row: 'set-hold', name: 'Hold a message before it goes', hint: 'Undo send' },
  { section: 'sending', row: 'set-templates', name: 'Templates', hint: 'Messages you write often' },
  { section: 'sending', row: 'set-plain', name: 'Addresses that write plain text', hint: 'Mail to them goes without formatting' },
  { section: 'encryption', row: 'set-pgp', name: 'Make a key', hint: 'OpenPGP, to be sent encrypted mail and to sign yours' },
  { section: 'encryption', row: 'set-pgp', name: 'Import keys', hint: "Your own OpenPGP keys, or other people's" },
  { section: 'encryption', row: 'set-pgp', name: 'Verify a key', hint: "Compare someone's fingerprint with them" },
  { section: 'encryption', row: 'set-pgp', name: 'Import a certificate', hint: 'S/MIME, from a .p12 or .pfx file' },
  { section: 'encryption', row: 'set-lock', name: 'Lock keys', hint: 'Forget the passphrases given this session' },
  { section: 'labels', row: 'set-labels', name: 'Labels', hint: "Make, rename, nest and delete an account's labels" },
  { section: 'labels', row: 'set-labels', name: 'Filters', hint: "Gmail's own filters" },
  { section: 'calendar', row: 'set-view', name: 'Opens on', hint: 'Day, week, month or agenda' },
  { section: 'calendar', row: 'set-zone', name: 'A second time zone beside the hours', hint: 'In the week and the day' },
  { section: 'people', row: 'set-people', name: 'Suggest addresses as you type', hint: 'From your mail, Google Contacts and the directory' },
  { section: 'tasks', row: 'set-tasks', name: 'Google Tasks', hint: 'For each account with them turned on in Accounts' },
  { section: 'keyboard', row: 'set-keys', name: 'Keyboard shortcuts', hint: 'Every command, with its keys' },
  { section: 'computer', row: 'set-default', name: 'Default mail app', hint: 'An email link anywhere opens a new message here' },
  { section: 'computer', row: 'set-client', name: 'Google client', hint: 'Inkling signs in to Google through a client of your own' },
  { section: 'computer', row: 'set-updates', name: 'Updates', hint: 'Ask GitHub for a newer Inkling as it starts, or now' },
  { section: 'computer', row: 'set-file', name: 'Settings file', hint: 'Save these settings, or load them on another computer' },
]

const fold = (s: string) => s.toLocaleLowerCase().normalize('NFD').replace(/\p{M}/gu, '')

/**
 * The settings whose name, section or hint has every word typed in it, those found by their
 * name first. Nothing typed finds nothing.
 */
export function find(typed: string, entries: Entry[] = ENTRIES): Entry[] {
  const words = fold(typed).split(/\s+/).filter(Boolean)
  if (words.length === 0) return []
  const label = (e: Entry) => SECTIONS.find((s) => s.id === e.section)?.label ?? ''
  const has = (text: string) => words.every((w) => fold(text).includes(w))
  const byName = entries.filter((e) => has(e.name))
  const byMore = entries.filter((e) => !byName.includes(e) && has(`${e.name} ${label(e)} ${e.hint}`))
  return [...byName, ...byMore]
}
