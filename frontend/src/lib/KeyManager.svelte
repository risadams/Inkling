<script lang="ts">
  // An account's OpenPGP keys (ADR 0017): its own, made here or imported, each under its own
  // passphrase; and the keys it holds for other people, imported, or seen in their signed mail.
  // A private key is saved to a file only after asking, and losing it loses the mail encrypted
  // to it, so making one offers to save it at once.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { OwnPGPKey, PGPKeys, TheirPGPKey } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import { reason } from './accounts'
  import { shortKey } from './protection'

  let { account, email }: { account: string; email: string } = $props()

  let keys = $state<PGPKeys>({ own: [], theirs: [] })
  const own = $derived(keys.own ?? [])
  const theirs = $derived(keys.theirs ?? [])
  let busy = $state(false)
  let failed = $state('')
  let told = $state('')

  async function load() {
    try {
      keys = await Accounts.PGPKeys(account)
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

  // A key's fingerprint, whole, in groups of four, to read out and compare.
  const whole = (fp: string) => fp.replace(/(.{4})(?=.)/g, '$1 ')
  const made = (k: OwnPGPKey) => new Date(k.created).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
  const ownLine = (k: OwnPGPKey) => [`Made ${made(k)}`, k.chosen && 'signs your mail', k.unlocked ? 'unlocked' : 'locked'].filter(Boolean).join(' · ')

  // Making a key.
  let making = $state(false)
  let who = $state('')
  let passphrase = $state('')
  let again = $state('')
  let justMade = $state('')
  const make = () =>
    act(async () => {
      const k = await Accounts.MakePGPKey(account, who, passphrase)
      passphrase = again = ''
      making = false
      justMade = k.fingerprint
    })

  // Saving a key to a file: a private one only once asked.
  let savingPrivate = $state('')
  const save = (fp: string, secret: boolean) =>
    act(async () => {
      const path = await Accounts.SavePGPKey(account, fp, secret)
      if (path) {
        told = `Saved to ${path}.`
        savingPrivate = ''
        if (secret && fp === justMade) justMade = ''
      }
    })

  // Unlocking, choosing and removing one of the account's own.
  let unlocking = $state('')
  let unlockWith = $state('')
  const unlock = (fp: string) =>
    act(async () => {
      await Accounts.UnlockPGPKey(account, fp, unlockWith)
      unlockWith = ''
      unlocking = ''
    })
  let removing = $state('')
  const remove = (fp: string) =>
    act(async () => {
      await Accounts.RemovePGPKey(account, fp)
      removing = ''
    })

  // Importing keys someone pasted.
  let pasted = $state('')
  const importKeys = () =>
    act(async () => {
      const n = await Accounts.ImportPGPKeys(account, pasted)
      pasted = ''
      const parts = [n.own && `${n.own} of your own`, n.theirs && `${n.theirs} for other people`].filter(Boolean)
      told = parts.length ? `Imported ${parts.join(' and ')}.` : 'There was no key in it to import.'
    })

  // Looking someone's key up on keys.openpgp.org: asked for one address at a time, and only
  // then, as the request tells keys.openpgp.org whom the user writes to (ADR 0017).
  let lookFor = $state('')
  const lookUp = () =>
    act(async () => {
      const k = await Accounts.LookUpPGPKey(account, lookFor)
      lookFor = ''
      told = `Found ${shortKey(k.fingerprint)} for ${k.address} on keys.openpgp.org, and kept it. Compare its fingerprint with them to verify it.`
    })

  // Someone else's key: verified once compared, or forgotten.
  let verifying = $state('')
  const id = (k: TheirPGPKey) => `${k.address} ${k.fingerprint}`
  const trust: Record<string, string> = {
    verified: 'Verified',
    imported: 'Imported',
    seen: 'Seen in their signed mail',
  }
  const theirLine = (k: TheirPGPKey) => [trust[k.trust] ?? k.trust, k.mutual && 'asks for encrypted mail'].filter(Boolean).join(' · ')
</script>

<div class="keys" role="group" aria-label="Encryption keys of {email}">
  <h3 class="meta">Your keys</h3>
  {#if own.length === 0}
    <p class="small">No key yet. With one, people can encrypt mail to you, and you can sign what you send.</p>
  {:else}
    <ul aria-label="Your keys">
      {#each own as k (k.fingerprint)}
        <li>
          <span class="mono" title={whole(k.fingerprint)}>{shortKey(k.fingerprint)}</span>
          <span class="small">{ownLine(k)}</span>
          {#if !k.usable}<span class="small warn">Expired or revoked</span>{/if}
          <span class="acts">
            {#if !k.chosen}<button class="link" disabled={busy} onclick={() => void act(() => Accounts.ChoosePGPKey(account, k.fingerprint))}>Sign with it</button>{/if}
            {#if !k.unlocked}<button class="link" onclick={() => ((unlocking = k.fingerprint), (removing = savingPrivate = ''))}>Unlock</button>{/if}
            <button class="link" disabled={busy} onclick={() => void save(k.fingerprint, false)}>Save public key</button>
            <button class="link" onclick={() => ((savingPrivate = k.fingerprint), (removing = unlocking = ''))}>Save private key</button>
            <button class="link" onclick={() => ((removing = k.fingerprint), (unlocking = savingPrivate = ''))}>Remove</button>
          </span>
          {#if justMade === k.fingerprint}
            <p class="small ask">
              Save a copy of it now: if this computer is lost, so is the mail encrypted to it.
              <button class="quiet" disabled={busy} onclick={() => void save(k.fingerprint, true)}>Save private key</button>
              <button class="link" onclick={() => (justMade = '')}>Not now</button>
            </p>
          {/if}
          {#if unlocking === k.fingerprint}
            <form
              class="ask"
              onsubmit={(e) => {
                e.preventDefault()
                void unlock(k.fingerprint)
              }}
            >
              <input type="password" autocomplete="off" aria-label="Passphrase for key {shortKey(k.fingerprint)}" placeholder="Passphrase" bind:value={unlockWith} disabled={busy} />
              <button class="quiet" disabled={busy || unlockWith === ''}>Unlock</button>
              <button type="button" class="link" onclick={() => ((unlocking = ''), (unlockWith = ''))}>Cancel</button>
            </form>
          {/if}
          {#if savingPrivate === k.fingerprint}
            <p class="small ask">
              The file holds your private key, still under its passphrase. Anyone with both can read your encrypted mail and sign as you.
              <button class="quiet" disabled={busy} onclick={() => void save(k.fingerprint, true)}>Save it</button>
              <button class="link" onclick={() => (savingPrivate = '')}>Cancel</button>
            </p>
          {/if}
          {#if removing === k.fingerprint}
            <p class="small ask">
              Remove this key? Mail encrypted to it can't be read here once it's gone, unless you saved a copy.
              <button class="quiet" disabled={busy} onclick={() => void remove(k.fingerprint)}>Remove</button>
              <button class="link" onclick={() => (removing = '')}>Keep</button>
            </p>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if making}
    <form
      class="make"
      aria-label="Make a key"
      onsubmit={(e) => {
        e.preventDefault()
        void make()
      }}
    >
      <p class="small">A key for {email}, under a passphrase you give it. Inkling asks for the passphrase once a session, when the key is first used.</p>
      <input aria-label="Your name, on the key" placeholder="Your name, on the key" bind:value={who} disabled={busy} />
      <input type="password" autocomplete="new-password" aria-label="Passphrase" placeholder="Passphrase" bind:value={passphrase} disabled={busy} />
      <input type="password" autocomplete="new-password" aria-label="The passphrase again" placeholder="The passphrase again" bind:value={again} disabled={busy} />
      {#if again && again !== passphrase}<p class="small warn" role="status">The two passphrases differ.</p>{/if}
      <span class="acts">
        <button class="quiet" disabled={busy || passphrase.trim() === '' || again !== passphrase}>Make the key</button>
        <button type="button" class="link" onclick={() => ((making = false), (passphrase = again = ''))}>Cancel</button>
      </span>
    </form>
  {:else}
    <button class="quiet" onclick={() => (making = true)}>Make a key</button>
  {/if}

  <h3 class="meta">Other people's keys</h3>
  {#if theirs.length === 0}
    <p class="small">None yet. Keys come from signed mail that carries one, or from keys you import.</p>
  {:else}
    <ul aria-label="Other people's keys">
      {#each theirs as k (id(k))}
        <li>
          <span class="name" title={k.address}>{k.address}</span>
          <span class="mono" title={whole(k.fingerprint)}>{shortKey(k.fingerprint)}</span>
          <span class="small">{theirLine(k)}</span>
          {#if !k.usable}<span class="small warn">Expired or revoked</span>{/if}
          <span class="acts">
            {#if k.trust !== 'verified'}<button class="link" onclick={() => (verifying = verifying === id(k) ? '' : id(k))}>Verify</button>{/if}
            <button class="link" disabled={busy} onclick={() => void save(k.fingerprint, false)}>Save</button>
            <button class="link" disabled={busy} onclick={() => void act(() => Accounts.ForgetPGPKey(account, k.address, k.fingerprint))}>Forget</button>
          </span>
          {#if verifying === id(k)}
            <div class="small ask">
              <p>Ask {k.address} to read out their key's fingerprint, in person or on a call, and compare it with this:</p>
              <p class="mono fingerprint">{whole(k.fingerprint)}</p>
              <button
                class="quiet"
                disabled={busy}
                onclick={() =>
                  void act(async () => {
                    await Accounts.VerifyPGPKey(account, k.address, k.fingerprint)
                    verifying = ''
                  })}>They match</button
              >
              <button class="link" onclick={() => (verifying = '')}>Cancel</button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  <form
    class="import"
    onsubmit={(e) => {
      e.preventDefault()
      void lookUp()
    }}
  >
    <input type="email" aria-label="Address to look up" placeholder="Someone's address, to look their key up on keys.openpgp.org" bind:value={lookFor} disabled={busy} />
    <button class="quiet" disabled={busy || !lookFor.includes('@')}>Look up</button>
  </form>
  <form
    class="import"
    onsubmit={(e) => {
      e.preventDefault()
      void importKeys()
    }}
  >
    <textarea aria-label="Keys to import" placeholder="Paste keys to import: yours, or other people's" rows="3" bind:value={pasted} disabled={busy}></textarea>
    <button class="quiet" disabled={busy || pasted.trim() === ''}>Import</button>
  </form>
  {#if told}<p class="small" role="status">{told}</p>{/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</div>

<style>
  .keys {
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
  .ask p {
    flex-basis: 100%;
  }
  .fingerprint {
    font-size: 1.05em;
    letter-spacing: 0.02em;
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
  .make,
  .import input {
    flex: 1;
    min-width: 0;
    max-width: 520px;
  }
  .import {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    align-self: stretch;
  }
  .make p {
    flex-basis: 100%;
  }
  .make input {
    flex: 1;
    min-width: 160px;
    max-width: 260px;
  }
  textarea {
    flex: 1;
    min-width: 0;
    max-width: 520px;
    font: inherit;
  }
</style>
