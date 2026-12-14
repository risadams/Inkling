// The update check (internal/update): Go asks GitHub for the latest release, at start-up when
// the setting is on and whenever the user asks in Settings. The page only says what was found,
// and asks Go to open the release's page.

import { Service as Update } from '../../bindings/github.com/risadams/inkling/internal/update'
import { reason } from './accounts'

/** What the last check found: the newer release's version, or '' for none. */
export const update: { newer: string } = $state({ newer: '' })

/**
 * Asks GitHub once. Says, in a sentence, what came of it: for Settings to show when the user
 * asked. With no release yet, or none newer, that is all it says.
 */
export async function checkForUpdate(): Promise<string> {
  try {
    const answer = await Update.Check()
    update.newer = answer.newer ? answer.latest : ''
    if (answer.newer) return `Inkling ${answer.latest} is out.`
    if (answer.latest) return `This is the latest Inkling: ${answer.latest} is the newest release.`
    return 'There are no releases of Inkling yet.'
  } catch (error) {
    update.newer = ''
    return `Couldn't ask GitHub: ${reason(error)}`
  }
}

/** Opens the newer release's page in the browser. */
export function openUpdate() {
  void Update.Open().catch(() => (update.newer = ''))
}
