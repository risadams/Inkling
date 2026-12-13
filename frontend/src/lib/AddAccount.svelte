<script lang="ts">
  // Adding an account, or signing one in again: the choice of Google, Microsoft, other mail or
  // calendars alone, then, for all but Google, its form. Signing in with Google waits on the browser, and the wait
  // can be stopped.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { CancellablePromise } from '@wailsio/runtime'
  import ImapForm from './ImapForm.svelte'
  import CalDAVForm from './CalDAVForm.svelte'
  import MicrosoftForm from './MicrosoftForm.svelte'
  import { reason } from './accounts'

  let {
    hasClient = true,
    microsoft = '',
    again = null,
    added,
    changed,
    cancel,
  }: {
    hasClient?: boolean
    microsoft?: string
    /** An account to sign in again, in place of adding one. */
    again?: { kind: string; email: string } | null
    added: (account: Status) => void
    changed: () => void
    /** Leaves without adding; none when there is nothing to leave to. */
    cancel?: () => void
  } = $props()

  let signing = $state<CancellablePromise<Status> | null>(null)
  let failed = $state('')
  let imapOpen = $state(false)
  let caldavOpen = $state(false)
  // A Microsoft account to add or sign in again: '' for none, its address, or '*' for any.
  let microsoftFor = $state('')

  async function signIn(hint = '') {
    failed = ''
    const call = Accounts.SignIn(hint)
    signing = call
    try {
      added(await call)
    } catch (error) {
      if (signing === call) failed = reason(error)
    } finally {
      if (signing === call) signing = null
      changed()
    }
  }

  function stop() {
    const call = signing
    signing = null
    void call?.cancel()
    if (again) cancel?.()
  }

  // Signing in again starts at once, in the account's own way.
  $effect.pre(() => {
    if (!again) return
    if (again.kind === 'microsoft') microsoftFor = again.email
    else void signIn(again.email)
  })

  function done(account: Status) {
    imapOpen = false
    caldavOpen = false
    microsoftFor = ''
    added(account)
    changed()
  }
</script>

<div class="add">
  {#if signing}
    <p class="small" role="status">Finish signing in in your browser. Inkling is waiting for it.</p>
    <button class="quiet" onclick={stop}>Stop waiting</button>
  {:else if imapOpen}
    <ImapForm added={done} cancel={() => ((imapOpen = false), cancel?.())} />
  {:else if caldavOpen}
    <CalDAVForm added={done} cancel={() => ((caldavOpen = false), cancel?.())} />
  {:else if microsoftFor}
    <MicrosoftForm
      registration={microsoft}
      hint={microsoftFor === '*' ? '' : microsoftFor}
      added={done}
      saved={changed}
      cancel={() => ((microsoftFor = ''), cancel?.())}
    />
  {:else if !again}
    <div class="choices">
      {#if hasClient}<button class="primary" onclick={() => void signIn()}>Sign in with Google</button>{/if}
      <button class="quiet" onclick={() => (microsoftFor = '*')}>Microsoft 365 or Outlook.com</button>
      <button class="quiet" onclick={() => (imapOpen = true)}>Other mail (IMAP)</button>
      <button class="quiet" onclick={() => (caldavOpen = true)}>Calendars only (CalDAV)</button>
      {#if cancel}<button class="link" onclick={cancel}>Cancel</button>{/if}
    </div>
  {:else if failed && cancel}
    <button class="link" onclick={cancel}>Close</button>
  {/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</div>

<style>
  .add {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
  .choices {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .choices .quiet {
    height: 36px;
  }
  .small {
    margin: 0;
    font-size: calc(13px * var(--ui));
    color: var(--ink-soft);
  }
</style>
