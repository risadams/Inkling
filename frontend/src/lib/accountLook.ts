// Each account's name and icon in the rail, as Settings sets them. Both are kept on this
// computer alone, by the account's own name for itself (Account.name), as accounts are: a
// settings file carries neither. With no name, an account shows its address; with no icon, its
// provider's.

/** What an account is called and shown as. Each is left out while it is the start. */
export interface AccountLook {
  name?: string
  icon?: IconChoice
}

/** The icons an account can wear: its provider's, its initial, or one of six pictures. */
export const ICON_CHOICES = ['provider', 'initial', 'briefcase', 'home', 'person', 'building', 'book', 'star'] as const
export type IconChoice = (typeof ICON_CHOICES)[number]
export const ICON_NAMES: Record<Exclude<IconChoice, 'provider'>, string> = {
  initial: 'Its initial',
  briefcase: 'Briefcase',
  home: 'Home',
  person: 'Person',
  building: 'Building',
  book: 'Book',
  star: 'Star',
}

/** A glyph as the rail draws it: an icon's name, or 'initial' for a letter. */
export type Glyph = 'gmail' | 'microsoft' | 'at' | 'calendar' | Exclude<IconChoice, 'provider'>

/** The longest name an account takes. */
export const NAME_LENGTH = 40

/** Each provider's own glyph, its name for the picker, and how the account is reached. */
export function provider(kind: string): { glyph: Glyph; own: string; reached: string } {
  switch (kind) {
    case 'google':
      return { glyph: 'gmail', own: "Gmail's own", reached: 'Gmail, signed in with Google' }
    case 'microsoft':
      return { glyph: 'microsoft', own: "Microsoft's own", reached: 'Microsoft 365 or Outlook.com, signed in with Microsoft' }
    case 'caldav':
      return { glyph: 'calendar', own: "Calendars' own", reached: 'Calendars alone, over CalDAV with an app password' }
    default:
      return { glyph: 'at', own: "Other mail's own", reached: 'IMAP and SMTP, with an app password' }
  }
}

/** What an account is called: its name, or its address while it has none. */
export function labelOf(look: AccountLook | undefined, email: string): string {
  return look?.name?.trim() || email
}

/** The glyph an account wears in the rail. */
export function glyphOf(look: AccountLook | undefined, kind: string): Glyph {
  const icon = look?.icon ?? 'provider'
  return icon === 'provider' ? provider(kind).glyph : icon
}

/** The letter an account's initial shows. */
export function letterOf(label: string): string {
  return label.trim().charAt(0).toUpperCase() || '?'
}

/** Looks as kept, keeping only what Inkling could have written. */
export function readLooks(kept: string | null): Record<string, AccountLook> {
  let parsed: unknown
  try {
    parsed = JSON.parse(kept ?? '{}')
  } catch {
    return {}
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return {}
  const looks: Record<string, AccountLook> = {}
  for (const [account, value] of Object.entries(parsed as Record<string, unknown>)) {
    if (typeof value !== 'object' || value === null) continue
    const { name, icon } = value as Record<string, unknown>
    const look: AccountLook = {}
    if (typeof name === 'string' && name.trim() && name.length <= NAME_LENGTH) look.name = name
    if (typeof icon === 'string' && (ICON_CHOICES as readonly string[]).includes(icon) && icon !== 'provider') look.icon = icon as IconChoice
    if (look.name !== undefined || look.icon !== undefined) looks[account] = look
  }
  return looks
}

/** Looks with one account's changed, leaving out what is back at its start. */
export function withLook(looks: Record<string, AccountLook>, account: string, patch: AccountLook): Record<string, AccountLook> {
  const look: AccountLook = { ...looks[account], ...patch }
  if (!look.name?.trim()) delete look.name
  if (look.icon === 'provider') delete look.icon
  const next = { ...looks }
  if (look.name === undefined && look.icon === undefined) delete next[account]
  else next[account] = look
  return next
}
