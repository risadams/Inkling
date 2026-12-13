<script lang="ts">
  // An account's S/MIME certificates (ADR 0017): its own, imported from a .p12 file and opened
  // with its password once a session; and the certificates it holds for other people, from
  // their signed mail. A certificate is saved alone, never with its key.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { OwnSMIMECert, SMIMECerts } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import { reason } from './accounts'
  import { shortKey } from './protection'

  let { account, email }: { account: string; email: string } = $props()

  let certs = $state<SMIMECerts>({ own: [], theirs: [] })
  const own = $derived(certs.own ?? [])
  const theirs = $derived(certs.theirs ?? [])
  let busy = $state(false)
  let failed = $state('')
  let told = $state('')

  async function load() {
    try {
      certs = await Accounts.SMIMECerts(account)
    } catch (error) {
      failed = reason(error)
    }
  }
  $effect(() => {
    void account
    void load()
  })

  async function act(change: () => Promise<void>) {
    busy = true
    failed = ''
    told = ''
    try {
      await change()
    } catch (error) {
      failed = reason(error)
    } finally {
      busy = false
      await load()
    }
  }

  const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
  const ownLine = (c: OwnSMIMECert) =>
    [`From ${c.issuer}`, `until ${day(c.expires)}`, c.chosen && 'signs your mail', c.unlocked ? 'unlocked' : 'locked'].filter(Boolean).join(' · ')

  // Importing: the password is given first, and the file asked for after.
  let importing = $state(false)
  let password = $state('')
  const importCert = () =>
    act(async () => {
      const c = await Accounts.ImportSMIMECert(account, password)
      if (!c.fingerprint) return
      password = ''
      importing = false
      told = `Imported the certificate for ${(c.addresses ?? []).join(', ') || 'no address'}.`
    })

  let unlocking = $state('')
  let unlockWith = $state('')
  const unlock = (fp: string) =>
    act(async () => {
      await Accounts.UnlockSMIMECert(account, fp, unlockWith)
      unlocking = unlockWith = ''
    })

  let removing = $state('')
  const remove = (fp: string) =>
    act(async () => {
      await Accounts.RemoveSMIMECert(account, fp)
      removing = ''
    })

  const save = (fp: string) =>
    act(async () => {
      const path = await Accounts.SaveSMIMECert(account, fp)
      if (path) told = `Saved to ${path}.`
    })
</script>

<div class="certs" role="group" aria-label="S/MIME certificates of {email}">
  <h3 class="meta">Your certificates</h3>
  {#if own.length === 0}
    <p class="small">None yet. S/MIME certificates come from a certificate authority, often through work, as a .p12 or .pfx file.</p>
  {:else}
    <ul aria-label="Your certificates">
      {#each own as c (c.fingerprint)}
        <li>
          <span class="mono" title={c.fingerprint}>{shortKey(c.fingerprint)}</span>
          <span class="small">{ownLine(c)}</span>
          {#if !c.usable}<span class="small warn">Expired, or not for mail</span>{/if}
          <span class="acts">
            {#if !c.chosen}<button class="link" disabled={busy} onclick={() => void act(() => Accounts.ChooseSMIMECert(account, c.fingerprint))}>Sign with it</button>{/if}
            {#if !c.unlocked}<button class="link" onclick={() => ((unlocking = c.fingerprint), (removing = ''))}>Unlock</button>{/if}
            <button class="link" disabled={busy} onclick={() => void save(c.fingerprint)}>Save certificate</button>
            <button class="link" onclick={() => ((removing = c.fingerprint), (unlocking = ''))}>Remove</button>
          </span>
          {#if unlocking === c.fingerprint}
            <form
              class="ask"
              onsubmit={(e) => {
                e.preventDefault()
                void unlock(c.fingerprint)
              }}
            >
              <input type="password" autocomplete="off" aria-label="Password for certificate {shortKey(c.fingerprint)}" placeholder="The .p12 file's password" bind:value={unlockWith} disabled={busy} />
              <button class="quiet" disabled={busy || unlockWith === ''}>Unlock</button>
              <button type="button" class="link" onclick={() => ((unlocking = ''), (unlockWith = ''))}>Cancel</button>
            </form>
          {/if}
          {#if removing === c.fingerprint}
            <p class="small ask">
              Remove this certificate? Mail encrypted to it can't be read here once it's gone, unless you import its file again.
              <button class="quiet" disabled={busy} onclick={() => void remove(c.fingerprint)}>Remove</button>
              <button class="link" onclick={() => (removing = '')}>Keep</button>
            </p>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if importing}
    <form
      class="ask"
      onsubmit={(e) => {
        e.preventDefault()
        void importCert()
      }}
    >
      <input type="password" autocomplete="off" aria-label="The certificate file's password" placeholder="The .p12 file's password" bind:value={password} disabled={busy} />
      <button class="quiet" disabled={busy}>Choose the file</button>
      <button type="button" class="link" onclick={() => ((importing = false), (password = ''))}>Cancel</button>
    </form>
  {:else}
    <button class="quiet" onclick={() => (importing = true)}>Import a certificate</button>
  {/if}

  <h3 class="meta">Other people's certificates</h3>
  {#if theirs.length === 0}
    <p class="small">None yet. A certificate comes with each message someone signs with S/MIME.</p>
  {:else}
    <ul aria-label="Other people's certificates">
      {#each theirs as c (c.address + c.fingerprint)}
        <li>
          <span class="name">{c.address}</span>
          <span class="mono" title={c.fingerprint}>{shortKey(c.fingerprint)}</span>
          <span class="small">From {c.issuer} · until {day(c.expires)}</span>
          {#if !c.usable}<span class="small warn">Expired, or not for mail</span>{/if}
          <span class="acts">
            <button class="link" disabled={busy} onclick={() => void save(c.fingerprint)}>Save</button>
            <button class="link" disabled={busy} onclick={() => void act(() => Accounts.ForgetSMIMECert(account, c.address, c.fingerprint))}>Forget</button>
          </span>
        </li>
      {/each}
    </ul>
  {/if}
  {#if told}<p class="small" role="status">{told}</p>{/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</div>

<style>
  .certs {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
  h3 {
    margin: 8px 0 0;
    font-size: inherit;
  }
  p {
    margin: 0;
  }
  ul {
    align-self: stretch;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding: 6px 0;
    border-bottom: 1px solid var(--paper-edge);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-left: auto;
  }
  .ask {
    flex-basis: 100%;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .ask input {
    flex: 1;
    min-width: 160px;
    max-width: 300px;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .warn {
    color: var(--accent);
  }
</style>
