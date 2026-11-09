<script>
  import Panel from '../ui/Panel.svelte';
  import TextField from '../ui/TextField.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { signedIn } from '../lib/session.svelte.js';

  let name = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      signedIn((await api.login(name, password)).user);
    } catch (err) {
      error = err.message;
    }
    busy = false;
  }
</script>

<Panel title="Welcome back" subtitle="Sign in to see the family videos">
  <form onsubmit={submit}>
    <TextField label="Name" bind:value={name} autocomplete="username" required autofocus />
    <TextField label="Password" type="password" bind:value={password} autocomplete="current-password" required error={error} />
    <Button variant="filled" type="submit" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</Button>
  </form>
  <p class="note">No account? Ask whoever runs MiTube for an invite link.</p>
</Panel>

<style>
  form { display: flex; flex-direction: column; gap: var(--sp-4); }
  form :global(.btn) { height: 44px; }
  .note { color: var(--text-2); font-size: var(--fs-xs); text-align: center; }
</style>
