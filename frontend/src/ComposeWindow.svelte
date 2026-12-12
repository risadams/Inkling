<script lang="ts">
  // A message being written, in a window of its own (internal/windows): the composer, and a
  // message held before it goes, with Undo, as the mailbox holds one. The window closes once
  // the message is sent, kept or discarded. One held when the window closes stays in Drafts.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import { Service as Windows } from '../bindings/github.com/risadams/inkling/internal/windows'
  import type { Composing } from '../bindings/github.com/risadams/inkling/internal/windows/models'
  import Compose from './Compose.svelte'
  import { reason } from './lib/accounts'

  let { token }: { token: string } = $props()

  let composing = $state<Composing | null>(null)
  let failed = $state('')
  // svelte-ignore state_referenced_locally
  Windows.Composing(token).then(
    (c) => {
      composing = c
      document.title = c.draft.subject.trim() || 'New message'
    },
    (error: unknown) => (failed = reason(error)),
  )

  const done = () => void Windows.Done(token)

  // The hold the user chose in the mailbox, kept on this computer.
  const kept = Number(localStorage.getItem('inkling.send.hold') ?? 10)
  const hold = [0, 5, 10, 20, 30].includes(kept) ? kept : 10

  let held = $state<{ draft: Draft; left: number } | null>(null)
  let problem = $state('')
  let timer: ReturnType<typeof setInterval> | undefined

  function sent(draft?: Draft) {
    if (!draft) return done()
    held = { draft, left: hold }
    timer = setInterval(() => {
      if (held && --held.left <= 0) void sendHeld()
    }, 1000)
  }
  async function sendHeld() {
    const h = held
    const c = composing
    if (!h || !c) return
    clearInterval(timer)
    held = null
    try {
      await Accounts.Send(c.account, h.draft)
    } catch (error) {
      reopen(h.draft, `Not sent: ${reason(error)}`)
      return
    }
    done()
  }
  function undo() {
    const h = held
    if (!h) return
    clearInterval(timer)
    held = null
    reopen(h.draft, '')
  }
  function reopen(draft: Draft, why: string) {
    if (composing) composing = { ...composing, draft }
    problem = why
  }
</script>

<main>
  {#if failed}
    <p class="problem" role="alert">The message can't be shown here: {failed}</p>
  {:else if held}
    <p class="held" role="status">
      Sending in {held.left} s. <button class="link" onclick={undo}>Undo</button>
      <button class="link" onclick={() => void sendHeld()}>Send now</button>
    </p>
  {:else if composing}
    {#key composing.draft}
      <Compose account={composing.account} draft={composing.draft} close={done} {sent} {hold} {problem} alone />
    {/key}
  {:else}
    <p class="meta held">Opening…</p>
  {/if}
</main>

<style>
  main {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  main :global(article) {
    border-left: none;
  }
  .held,
  .problem {
    margin: 24px;
  }
</style>
