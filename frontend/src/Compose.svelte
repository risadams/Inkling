<script lang="ts">
  // A message being written: new, a reply that Go started, or a draft opened again. Go checks
  // every address again, and sends only from an address the account sends as. What is written
  // is saved as a Gmail draft two seconds after typing stops; Close keeps it, Discard deletes
  // it.
  import AddressField from './lib/AddressField.svelte'
  import Icon from './lib/Icon.svelte'
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import { Service as Windows } from '../bindings/github.com/risadams/inkling/internal/windows'
  import type { Attached, Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import type { Sealing } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Identity } from '../bindings/github.com/risadams/inkling/internal/mail/models'
  import { untrack } from 'svelte'
  import { fileSize, reason } from './lib/accounts'
  import { readAddresses, writeAddresses } from './lib/addresses'
  import { resigned, signed } from './lib/signature'
  import RichEditor from './lib/RichEditor.svelte'
  import { htmlToText, resignedHTML, signedHTML, textToHTML } from './lib/rich'
  import { snoozeChoices, when as snoozeWhen } from './lib/snooze'
  import { loadTemplates, ownHTML, ownText, saveTemplates, startedHTML, startedText, withTemplate, type Template } from './lib/templates'

  // hold is how long the mailbox holds a message before it goes, in seconds: with any, Send
  // saves the draft and gives it to the mailbox to hold, where it can be taken back; with none,
  // it is sent here. problem is why it came back, when sending it failed.
  // alone is a composer in a window of its own, which has no Pop out.
  let {
    account,
    draft,
    close,
    sent,
    later = () => close(),
    hold = 0,
    problem = '',
    alone = false,
  }: {
    account: string
    draft: Draft
    close: () => void
    sent: (held?: Draft) => void
    // later is told the time a message is to be sent at, once it waits in Drafts for it.
    later?: (at: Date) => void
    hold?: number
    problem?: string
    alone?: boolean
  } = $props()

  const start = untrack(() => draft)
  let from = $state(start.from.email)
  let to = $state(writeAddresses(start.to))
  let cc = $state(writeAddresses(start.cc))
  let bcc = $state(writeAddresses(start.bcc))
  let showCopies = $state((start.cc?.length ?? 0) + (start.bcc?.length ?? 0) > 0)
  let subject = $state(start.subject)
  let text = $state(start.text)

  // Rich text, unless the user writes plain from this address: their choice, kept, and known
  // once the address is (a new message has it only when Gmail's addresses are read). A draft
  // opened again is as it was written.
  const PLAIN = 'inkling.compose.plain'
  const plainFrom = (): string[] => {
    try {
      const list: unknown = JSON.parse(localStorage.getItem(PLAIN) ?? '[]')
      return Array.isArray(list) ? list.filter((e): e is string => typeof e === 'string') : []
    } catch {
      return []
    }
  }
  const startRich = start.html ? true : start.draftId ? false : !plainFrom().includes(start.from.email)
  const startHTML = start.html || textToHTML(start.text)
  let rich = $state(startRich)
  let html = $state(startRich ? startHTML : '')
  function writeRich(on: boolean) {
    if (on === rich) return
    if (on) html = textToHTML(text)
    else text = htmlToText(html)
    rich = on
    const others = plainFrom().filter((e) => e !== from)
    localStorage.setItem(PLAIN, JSON.stringify(on ? others : [...others, from]))
  }
  let files = $state<Attached[]>(start.files ?? [])

  // Go asks for the files, and holds them: the page knows them by ID, name and size.
  async function attach() {
    failed = ''
    try {
      files = [...files, ...((await Accounts.PickFiles()) ?? [])]
    } catch (error) {
      failed = reason(error)
    }
  }
  const attachedSize = $derived(files.reduce((sum, f) => sum + f.size, 0))
  // Gmail takes 25 MB of files at most: past that Send is off, and from 20 MB the composer warns.
  const GMAIL_MOST = 25 * 1024 * 1024
  const tooMuch = $derived(attachedSize > GMAIL_MOST)
  const nearly = $derived(!tooMuch && attachedSize > 20 * 1024 * 1024)

  let draftId = $state(start.draftId)
  let saving = $state<'' | 'saving' | 'saved'>('')
  let saveFailed = $state('')

  let identities = $state<Identity[]>([])
  let failed = $state(untrack(() => problem))
  let sending = $state(false)

  $effect(() => {
    const name = account
    Accounts.Identities(name).then(
      (list) => {
        identities = list ?? []
        if (!from && identities.length > 0) from = identities[0].email
      },
      (error: unknown) => (failed = reason(error)),
    )
  })

  const fields = $derived({ to: readAddresses(to), cc: readAddresses(cc), bcc: readAddresses(bcc) })
  const wrong = $derived([...fields.to.wrong, ...fields.cc.wrong, ...fields.bcc.wrong])
  const nobody = $derived(fields.to.addresses.length + fields.cc.addresses.length + fields.bcc.addresses.length === 0)

  // OpenPGP or S/MIME (ADR 0017), once the account has a key or a certificate: encrypted to
  // every recipient's, and signed. A reply to encrypted mail starts encrypted, the same way; so
  // does one to people who all asked for OpenPGP mail, until the user says otherwise. An
  // account with both writes OpenPGP unless the user picks S/MIME.
  let encrypt = $state(start.encrypt ?? false)
  let sign = $state(start.sign ?? start.encrypt ?? false)
  let chose = start.encrypt ?? false
  let smime = $state(start.smime ?? false)
  let sealing = $state<Sealing | null>(null)
  let unlocks = $state(0)
  const recipients = $derived(JSON.stringify([...fields.to.addresses, ...fields.cc.addresses, ...fields.bcc.addresses].map((a) => a.email.toLowerCase())))
  $effect(() => {
    const list = JSON.parse(recipients) as string[]
    const name = account
    void unlocks
    const timer = setTimeout(() => {
      Accounts.PGPFor(name, list).then(
        (got) => {
          sealing = got
          if (!chose && got.key && got.mutual && !encrypt) encrypt = sign = true
        },
        () => (sealing = null),
      )
    }, 300)
    return () => clearTimeout(timer)
  })
  function setEncrypt(on: boolean) {
    chose = true
    encrypt = on
    if (on) sign = true
  }
  const canSeal = $derived(!!sealing?.key || !!sealing?.cert)
  const both = $derived(!!sealing?.key && !!sealing?.cert)
  const useSMIME = $derived(!!sealing?.cert && (!sealing.key || smime))
  const missing = $derived(encrypt ? ((useSMIME ? sealing?.certMissing : sealing?.missing) ?? []) : [])
  const needsUnlock = $derived(sign && !!sealing && (useSMIME ? !!sealing.cert && sealing.certLocked : !!sealing.key && sealing.locked))
  // S/MIME names every recipient's certificate in what each gets, so Bcc would show.
  const bccShows = $derived(useSMIME && encrypt && fields.bcc.addresses.length > 0)
  let passphrase = $state('')
  let unlockFailed = $state('')
  async function unlock() {
    if (!sealing || !passphrase) return
    unlockFailed = ''
    try {
      if (useSMIME) {
        await Accounts.UnlockSMIMECert(account, sealing.cert, passphrase)
        sealing = { ...sealing, certLocked: false }
      } else {
        await Accounts.UnlockPGPKey(account, sealing.key, passphrase)
        sealing = { ...sealing, locked: false }
      }
      passphrase = ''
      unlocks++
    } catch (error) {
      unlockFailed = reason(error)
    }
  }
  const sealBlocks = $derived(missing.length > 0 || needsUnlock || bccShows)
  // Their keys, looked up on keys.openpgp.org when the user asks: one address at a time.
  let lookingUp = $state(false)
  let lookedUp = $state('')
  async function lookUp() {
    lookingUp = true
    lookedUp = ''
    const found: string[] = []
    const notFound: string[] = []
    for (const address of missing) {
      try {
        await Accounts.LookUpPGPKey(account, address)
        found.push(address)
      } catch (error) {
        notFound.push(`${address} (${reason(error)})`)
      }
    }
    lookedUp = [found.length && `Found a key for ${found.join(', ')}.`, notFound.length && `None for ${notFound.join(', ')}.`].filter(Boolean).join(' ')
    lookingUp = false
    unlocks++
  }

  // The draft as it stands, with the addresses that read as addresses.
  function current(): Draft {
    const sender = identities.find((i) => i.email === from)
    return {
      ...start,
      draftId,
      from: { name: sender?.name ?? '', email: from },
      to: fields.to.addresses,
      cc: fields.cc.addresses,
      bcc: fields.bcc.addresses,
      subject,
      text: rich ? htmlToText(html) : text,
      html: rich ? html : '',
      files,
      encrypt,
      sign,
      smime: useSMIME,
    }
  }
  const written = $derived(JSON.stringify([from, to, cc, bcc, subject, rich ? html : text, rich, files.map((f) => f.id), encrypt, sign, useSMIME]))
  // What is written when nothing has been: a draft starts saving once it differs.
  let untouched = $state(untrack(() => written))
  let lastSaved = untrack(() => untouched)

  // Gmail's signature for the address it is from: put into a new message, a reply or a
  // forward, and swapped when the address changes. A draft opened again has its own. Putting
  // it in isn't writing: by itself it saves no draft.
  const signatureOf = (email: string) => identities.find((i) => i.email === email)?.signature ?? ''
  let signedAs: string | undefined
  $effect(() => {
    const now = from
    if (identities.length === 0 || signedAs === now) return
    untrack(() => {
      // The first time, the address has only just been filled in: that isn't writing either.
      const wasUntouched =
        signedAs === undefined
          ? (rich ? html === startHTML : text === start.text) && subject === start.subject && to === writeAddresses(start.to)
          : written === untouched
      if (signedAs === undefined) {
        if (!start.draftId && !start.html) {
          const plain = plainFrom().includes(now)
          if (plain === rich) {
            rich = !plain
            if (rich) html = textToHTML(text)
            else text = start.text
          }
        }
        if (!start.draftId) {
          if (rich) html = signedHTML(html, signatureOf(now))
          else text = signed(text, signatureOf(now))
        }
      } else if (rich) {
        html = resignedHTML(html, signatureOf(signedAs), signatureOf(now), start.draftId ? undefined : startHTML)
      } else {
        text = resigned(text, signatureOf(signedAs), signatureOf(now), start.draftId ? undefined : start.text)
      }
      signedAs = now
      if (wasUntouched) untouched = lastSaved = written
    })
  })
  let saves: Promise<void> = Promise.resolve()

  // Saves one at a time, so a draft is never made twice.
  function save(): Promise<void> {
    saves = saves.then(async () => {
      const now = untrack(() => written)
      if (now === lastSaved || !from || sending) return
      saving = 'saving'
      try {
        draftId = await Accounts.SaveDraft(account, untrack(current))
        lastSaved = now
        saving = 'saved'
        saveFailed = ''
      } catch (error) {
        saving = ''
        saveFailed = reason(error)
      }
    })
    return saves
  }
  $effect(() => {
    if (written === untouched) return
    const timer = setTimeout(() => void save(), 2000)
    return () => clearTimeout(timer)
  })

  async function keep() {
    await save()
    close()
  }
  // The message goes on in a window of its own: saved first if it was written in, or as it
  // started if not, so the new window signs it as this one did.
  async function popOut() {
    await save()
    const d = written === untouched && !draftId ? { ...start, from: current().from } : current()
    try {
      await Windows.Compose(account, d)
    } catch (error) {
      failed = reason(error)
      return
    }
    close()
  }
  // Templates, kept on this computer: one used goes first, above the signature, and gives
  // its subject to a message that has none.
  let templates = $state(loadTemplates())
  let templatesOpen = $state(false)
  let templateName = $state('')
  const own = () => (rich ? ownHTML(html) : ownText(text))
  function openTemplates() {
    templatesOpen = !templatesOpen
    templates = loadTemplates()
    templateName = subject.trim()
  }
  function useTemplate(t: Template) {
    if (subject.trim() === '') subject = t.subject
    if (rich) html = startedHTML(html, t.html || textToHTML(t.text))
    else text = startedText(text, t.text)
    templatesOpen = false
  }
  function keepTemplate() {
    const name = templateName.trim()
    const mine = own()
    if (!name || !mine) return
    const t: Template = rich ? { name, subject, html: mine, text: htmlToText(mine) } : { name, subject, text: mine, html: textToHTML(mine) }
    templates = withTemplate(loadTemplates(), t)
    saveTemplates(templates)
  }
  function dropTemplate(t: Template) {
    templates = loadTemplates().filter((o) => o.name !== t.name)
    saveTemplates(templates)
  }

  async function discard() {
    await saves
    try {
      await Accounts.DiscardDraft(account, draftId)
    } catch (error) {
      failed = reason(error)
      return
    }
    close()
  }

  // Sending later: the message waits in Drafts, and Inkling sends it at the time, while it
  // runs (internal/accounts).
  let choosingLater = $state(false)
  let laterDay = $state('')
  let laterTime = $state('08:00')
  const laterChoices = $derived(choosingLater ? snoozeChoices(new Date()) : [])
  async function sendLater(at: Date) {
    if (wrong.length > 0 || nobody || sending) return
    if (at.getTime() <= Date.now()) {
      failed = 'Choose a time still to come.'
      return
    }
    await saves
    sending = true
    failed = ''
    try {
      await Accounts.SendLater(account, current(), at.toISOString())
      choosingLater = false
      later(at)
    } catch (error) {
      failed = reason(error)
    } finally {
      sending = false
    }
  }
  // Enter in the day or time schedules it: in the form, it would otherwise send it now.
  function pickedKey(e: KeyboardEvent) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    sendAtPicked()
  }
  function sendAtPicked() {
    const [y, m, d] = laterDay.split('-').map(Number)
    const [h, min] = laterTime.split(':').map(Number)
    if ([y, m, d, h, min].some((n) => !Number.isInteger(n))) {
      failed = 'Give a day and a time.'
      return
    }
    void sendLater(new Date(y, m - 1, d, h, min))
  }

  async function send() {
    if (wrong.length > 0 || nobody || sending) return
    await saves
    if (hold > 0) {
      // Saved first, so a message held when Inkling closes is still in Drafts.
      await save()
      sending = true
      sent(current())
      return
    }
    sending = true
    failed = ''
    try {
      await Accounts.Send(account, current())
      sent()
    } catch (error) {
      failed = reason(error)
    } finally {
      sending = false
    }
  }
</script>

<article class="compose" aria-labelledby="compose-heading">
  <header>
    <h2 id="compose-heading">{start.draftId ? 'Draft' : start.threadId ? 'Reply' : start.subject.startsWith('Fwd:') ? 'Forward' : 'New message'}</h2>
    <span class="meta" role="status">{saving === 'saving' ? 'Saving…' : saving === 'saved' ? 'Saved to Drafts' : ''}</span>
    {#if !alone}
      <button class="plain" title="Go on writing in a window of its own" onclick={() => void popOut()}>Pop out</button>
    {/if}
    <button class="quiet" onclick={keep}>Close</button>
    <button class="plain" onclick={discard}>Discard</button>
  </header>
  <form
    onsubmit={(e) => {
      e.preventDefault()
      void send()
    }}
  >
    <label>
      <span>From</span>
      <select bind:value={from} disabled={identities.length === 0}>
        {#each identities as i (i.email)}
          <option value={i.email}>{i.name ? `${i.name} <${i.email}>` : i.email}</option>
        {/each}
      </select>
    </label>
    <AddressField label="To" {account} bind:value={to} />
    {#if showCopies}
      <AddressField label="Cc" {account} bind:value={cc} />
      <AddressField label="Bcc" {account} bind:value={bcc} />
    {:else}
      <button type="button" class="link copies" onclick={() => (showCopies = true)}>Cc and Bcc</button>
    {/if}
    <label>
      <span>Subject</span>
      <input bind:value={subject} />
    </label>
    {#if rich}
      <RichEditor bind:html label="Message" />
    {:else}
      <textarea bind:value={text} aria-label="Message"></textarea>
    {/if}
    {#if files.length > 0}
      <ul class="files" aria-label="Attached files">
        {#each files as file (file.id)}
          <li>
            📎 {file.name} <span class="mono">{fileSize(file.size)}</span>
            <button
              type="button"
              class="link"
              aria-label="Remove {file.name}"
              onclick={() => (files = files.filter((f) => f.id !== file.id))}>Remove</button
            >
          </li>
        {/each}
      </ul>
    {/if}
    {#if tooMuch}
      <p class="problem" role="alert">The files come to {fileSize(attachedSize)}: Gmail takes at most 25 MB.</p>
    {:else if nearly}
      <p class="warn small" role="status">The files come to {fileSize(attachedSize)}, close to the 25 MB Gmail takes: {fileSize(GMAIL_MOST - attachedSize)} more fits.</p>
    {/if}
    {#if wrong.length > 0}
      <p class="problem" role="alert">Not an address: {wrong.join(', ')}</p>
    {/if}
    {#if canSeal && (encrypt || sign)}
      <div class="sealing" role="group" aria-label="Encryption">
        {#if encrypt}
          <p class="small">
            Encrypted to everyone it goes to, and to you{sign ? ', and signed' : ''}{useSMIME ? ', with S/MIME' : ''}. The subject isn't encrypted.
          </p>
        {:else}
          <p class="small">Signed with your {useSMIME ? 'certificate' : 'key'}, so they can tell it is from you. Not encrypted.</p>
        {/if}
        {#if missing.length > 0 && useSMIME}
          <p class="problem" role="alert">
            No certificate for {missing.join(', ')}: they couldn't read it. Their certificate comes with mail they sign with S/MIME; or send it without encrypting.
          </p>
        {:else if missing.length > 0}
          <p class="problem" role="alert">
            No key for {missing.join(', ')}: they couldn't read it. Look it up, import it in Settings, Encryption, or send it without encrypting.
          </p>
          <button type="button" class="quiet" disabled={lookingUp} onclick={() => void lookUp()}>{lookingUp ? 'Looking…' : 'Look up on keys.openpgp.org'}</button>
        {/if}
        {#if bccShows}
          <p class="problem" role="alert">S/MIME shows who an encrypted message goes to, Bcc too: send them a copy of their own, or don't encrypt.</p>
        {/if}
        {#if lookedUp}<p class="small" role="status">{lookedUp}</p>
        {/if}
        {#if needsUnlock}
          <span class="unlock">
            <input
              type="password"
              aria-label={useSMIME ? "Your certificate's password" : "Your key's passphrase"}
              placeholder={useSMIME ? "Your certificate's password, to sign" : "Your key's passphrase, to sign"}
              autocomplete="off"
              bind:value={passphrase}
              onkeydown={(e) => {
                // Enter unlocks the key: it would send the message otherwise.
                if (e.key === 'Enter') {
                  e.preventDefault()
                  void unlock()
                }
              }}
            />
            <button type="button" class="quiet" disabled={!passphrase} onclick={() => void unlock()}>Unlock</button>
          </span>
          {#if unlockFailed}<p class="problem" role="alert">{unlockFailed}</p>{/if}
        {/if}
      </div>
    {/if}
    {#if failed}<p class="problem" role="alert">{failed}</p>{/if}
    {#if saveFailed}<p class="problem" role="alert">Not saved: {saveFailed}</p>{/if}
    {#if templatesOpen}
      <div class="templates" role="group" aria-label="Templates">
        {#if templates.length === 0}
          <p class="small">No templates yet. What you write here, above the signature, can be one.</p>
        {:else}
          <ul>
            {#each templates as t (t.name)}
              <li>
                <button type="button" class="quiet" title={t.subject || t.text.slice(0, 80)} onclick={() => useTemplate(t)}>{t.name}</button>
                <button type="button" class="link" aria-label="Delete the template {t.name}" onclick={() => dropTemplate(t)}>Delete</button>
              </li>
            {/each}
          </ul>
        {/if}
        <div class="keep">
          <input
            aria-label="Template name"
            placeholder="Name"
            bind:value={templateName}
            onkeydown={(e) => {
              // Enter keeps the template: it would send the message otherwise.
              if (e.key === 'Enter') {
                e.preventDefault()
                keepTemplate()
              }
            }}
          />
          <button type="button" class="quiet" disabled={templateName.trim() === ''} onclick={keepTemplate}>Save as template</button>
        </div>
      </div>
    {/if}
    {#if choosingLater}
      <div class="later" role="group" aria-label="Send at">
        {#each laterChoices as c (c.label)}
          <button type="button" class="quiet" disabled={sending} onclick={() => void sendLater(c.at)}>{c.label} <span class="meta">{snoozeWhen(c.at)}</span></button>
        {/each}
        <span class="pick">
          <input type="date" aria-label="Day to send" bind:value={laterDay} onkeydown={pickedKey} />
          <input type="time" aria-label="Time to send" bind:value={laterTime} onkeydown={pickedKey} />
          <button type="button" class="quiet" disabled={sending} onclick={sendAtPicked}>Send then</button>
        </span>
        <p class="meta">It waits in Drafts, and goes at that time while Inkling is open. If Inkling is closed then, it asks when it next opens.</p>
      </div>
    {/if}
    <div class="buttons">
      <button type="submit" class="primary" disabled={sending || nobody || wrong.length > 0 || !from || tooMuch || sealBlocks}
        >{sending ? 'Sending…' : 'Send'}</button
      >
      <button
        type="button"
        class="quiet"
        aria-expanded={choosingLater}
        disabled={sending || nobody || wrong.length > 0 || !from || tooMuch || sealBlocks}
        onclick={() => (choosingLater = !choosingLater)}
        >Send later</button
      >
      <button type="button" class="plain" onclick={attach}><Icon name="clip" size={14} />Attach files</button>
      <button type="button" class="plain" aria-expanded={templatesOpen} onclick={openTemplates}>Templates</button>
      {#if canSeal}
        <button
          type="button"
          class="plain seal"
          aria-pressed={encrypt}
          title={useSMIME ? "Encrypt it to its recipients' certificates" : "Encrypt it to its recipients' keys"}
          onclick={() => setEncrypt(!encrypt)}><Icon name="lock" size={14} />Encrypt</button
        >
        <button type="button" class="plain seal" aria-pressed={sign} title={useSMIME ? 'Sign it with your certificate' : 'Sign it with your key'} onclick={() => (sign = !sign)}
          >Sign</button
        >
        {#if both && (encrypt || sign)}
          <button type="button" class="plain seal" aria-pressed={smime} title="Use S/MIME and your certificate, not OpenPGP and your key" onclick={() => (smime = !smime)}
            >S/MIME</button
          >
        {/if}
      {/if}
      <button type="button" class="plain text-switch" aria-pressed={!rich} title={rich ? 'Write plain text, from this address from now on' : 'Write rich text'} onclick={() => writeRich(!rich)}
        >Plain text</button
      >
    </div>
  </form>
</article>

<style>
  .sealing {
    padding: 8px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
  }
  .sealing p {
    margin: 0 0 6px;
  }
  .sealing .unlock {
    display: flex;
    gap: 6px;
  }
  .sealing .unlock input {
    width: 18em;
    max-width: 100%;
  }
  .later {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    margin: 0 16px 8px;
    padding: 8px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
  }
  .later .pick {
    display: flex;
    gap: 6px;
  }
  .later p {
    flex-basis: 100%;
    margin: 0;
  }
  article {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--paper-edge);
    background: var(--paper);
  }
  header {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 16px 16px 12px;
  }
  h2 {
    flex: 1;
    margin: 0;
    font-size: calc(20px * var(--ui));
    font-weight: 500;
  }
  form {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 0 16px 16px;
  }
  label {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  label span {
    flex: none;
    width: 60px;
    color: var(--ink-mute);
    font-size: calc(13px * var(--ui));
  }
  label input,
  label select {
    flex: 1;
    min-width: 0;
  }
  .warn {
    margin: 0;
    color: var(--warning);
  }
  .copies {
    align-self: flex-start;
    margin-left: 68px;
  }
  textarea {
    flex: 1;
    min-height: 200px;
    resize: none;
    font: inherit;
    line-height: 1.5;
  }
  .files {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .buttons button {
    white-space: nowrap;
  }
  .templates {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
  }
  .templates ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 14px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .templates li {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .templates .small {
    margin: 0;
    font-size: calc(13px * var(--ui));
  }
  .keep {
    display: flex;
    gap: 8px;
  }
  .keep input {
    flex: 1;
    max-width: 280px;
  }
  .text-switch {
    margin-left: auto;
  }
  .seal[aria-pressed='true'] {
    color: var(--accent);
    text-decoration: underline;
  }
  .text-switch[aria-pressed='true'] {
    text-decoration: underline;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font-style: italic;
  }
  .link:hover {
    color: var(--link-hover);
  }
</style>
