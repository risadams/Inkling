<script lang="ts">
  // A conversation being read, in a window of its own (internal/windows). A reply is written in
  // a window of its own too. The window closes once the conversation leaves where it was:
  // archived, binned, snoozed, marked unread, or out of spam or the bin.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Folder } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import { Service as Windows } from '../bindings/github.com/risadams/inkling/internal/windows'
  import type { Reading } from '../bindings/github.com/risadams/inkling/internal/windows/models'
  import Reader from './Reader.svelte'
  import { reason } from './lib/accounts'

  let { token }: { token: string } = $props()

  let reading = $state<Reading | null>(null)
  let labels = $state<Folder[]>([])
  let failed = $state('')
  // svelte-ignore state_referenced_locally
  Windows.Reading(token).then(
    (r) => {
      reading = r
      document.title = r.subject
      Accounts.Folders(r.account).then(
        (all) => (labels = (all ?? []).filter((f) => !f.system)),
        () => {}, // the conversation reads without them
      )
    },
    (error: unknown) => (failed = reason(error)),
  )

  const done = () => void Windows.Done(token)
  async function reply(draft: Draft) {
    if (!reading) return
    try {
      await Windows.Compose(reading.account, draft)
    } catch (error) {
      failed = reason(error)
    }
  }
</script>

<main class="window">
  {#if reading}
    <Reader account={reading.account} threadID={reading.threadId} folder={reading.folder} {labels} view={reading.view}
      close={done} opened={() => {}} {reply}
      acted={(action) => {
        if (['archive', 'trash', 'unread', 'notspam', 'untrash', 'snooze'].includes(action)) done()
      }} />
  {/if}
  {#if failed}<p class="problem" role="alert">{failed}</p>{/if}
</main>

<style>
  .window {
    display: flex;
    flex-direction: column;
    height: 100vh;
    overflow: hidden;
    background: var(--paper);
  }
  .problem {
    margin: 12px 24px;
    color: var(--rose-deep);
  }
</style>
