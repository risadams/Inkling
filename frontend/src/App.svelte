<script lang="ts">
  import { Service as About } from '../bindings/github.com/risadams/inkling/internal/about'

  // Asked once, when the page starts. It proves the page and the Go backend are joined up.
  const version = About.Version()
</script>

<main>
  <h1>Inkling</h1>
  <p>Mail and calendar aren't built yet. This window is the app's skeleton: the shell, the page and the Go backend, joined up.</p>
  {#await version}
    <p>Asking the backend for its version…</p>
  {:then value}
    <p>Version {value}</p>
  {:catch}
    <p role="alert">The backend didn't answer.</p>
  {/await}
</main>
