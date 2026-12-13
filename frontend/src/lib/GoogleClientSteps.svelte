<script lang="ts">
  // The steps to make a Google OAuth client of one's own (ADR 0003), for people who have never
  // opened the Google Cloud console. Each link opens one of Google's pages, from Inkling's own
  // list in Go, in the user's browser.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import { reason } from './accounts'

  let failed = $state('')
  async function open(page: string) {
    failed = ''
    try {
      await Accounts.OpenGooglePage(page)
    } catch (error) {
      failed = reason(error)
    }
  }
</script>

<details class="steps">
  <summary>How to make one, step by step</summary>
  <p class="small">About ten minutes, once. It costs nothing: Inkling uses no part of Google Cloud that is billed.</p>
  <ol>
    <li>
      <strong>Make a project.</strong> Sign in to the Google Cloud console with the account you'll read mail from, and make a new project. Any name will do.
      <br /><button type="button" class="go" onclick={() => void open('project')}>New project</button>
    </li>
    <li>
      <strong>Turn on the APIs</strong> in that project: open each one's page and press <em>Enable</em>.
      <br /><span class="apis">
        <button type="button" class="go" onclick={() => void open('gmail')}>Gmail API</button>
        <button type="button" class="go" onclick={() => void open('calendar')}>Google Calendar API</button>
      </span>
      <br />If you want them, the People API gives addresses from Google Contacts and the People view, and the Tasks API gives Google Tasks:
      <br /><span class="apis">
        <button type="button" class="go" onclick={() => void open('people')}>People API</button>
        <button type="button" class="go" onclick={() => void open('tasks')}>Tasks API</button>
      </span>
    </li>
    <li>
      <strong>Set up the sign-in screen.</strong> Under <em>Google Auth Platform</em>, press <em>Get started</em>. Give the app a name you'll recognise, such as Inkling, and your own address
      where it asks for one.
      <br /><button type="button" class="go" onclick={() => void open('branding')}>Branding</button>
      <p>Then choose who may sign in. Google keeps the choice for good:</p>
      <ul>
        <li>
          <em>Personal mode</em> for a personal Gmail account: only the account that made the project can sign in, with no warning screen and no limit on how long it stays signed in.
          <br /><button type="button" class="go" onclick={() => void open('personal')}>Personal mode</button>
        </li>
        <li><em>Internal</em> for an account in a Google Workspace organisation: only its members can sign in. Your administrator may need to do this step.</li>
        <li>
          Not <em>External</em>: it is for apps other people use. They see a warning, and while it is being tested each sign-in lasts seven days.
          <br /><button type="button" class="go" onclick={() => void open('audiences')}>What Google says about each</button>
        </li>
      </ul>
      <p>
        Personal mode hasn't yet been tried with Inkling's Gmail permission. If Google refuses it when you sign in, make a new project and choose <em>External</em>, leave it in testing,
        and add your own address as its one test user. Google then ends the sign-in each week, and you sign in again.
      </p>
    </li>
    <li>
      <strong>Make the client.</strong> Under <em>Clients</em>, make a new client of the type <em>Desktop app</em>. Copy its client ID and its secret into the boxes below before you close
      Google's page: Google shows the secret only once.
      <br /><button type="button" class="go" onclick={() => void open('clients')}>Clients</button>
    </li>
    <li>
      <strong>Sign in.</strong> Inkling opens your browser at Google's own page. Google asks you to allow what Inkling needs: to read, send and file mail, and to see and change your
      calendars. Nothing passes through anyone else's project.
    </li>
  </ol>
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</details>

<style>
  .steps {
    border-top: 1px solid var(--paper-edge);
    padding-top: 0.5rem;
  }
  summary {
    cursor: pointer;
    font-size: calc(14px * var(--ui));
    color: var(--accent);
  }
  ol {
    margin: 0.5rem 0 0;
    padding-left: 1.25rem;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    font-size: calc(14px * var(--ui));
    line-height: 1.55;
    color: var(--ink-soft);
  }
  ul {
    margin: 0.25rem 0 0;
    padding-left: 1.1rem;
  }
  li p {
    margin: 0.25rem 0 0;
  }
  .apis {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 0 0.75rem;
  }
  .apis,
  .go {
    margin-top: 2px;
  }
  .go {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }
  .go::after {
    content: '↗' / '';
    font-size: 0.85em;
    text-decoration: none;
  }
  .go:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
</style>
