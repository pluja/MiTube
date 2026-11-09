<!-- Handles invite links, password-reset links and the first-run setup link. -->
<script>
  import Panel from '../ui/Panel.svelte';
  import TextField from '../ui/TextField.svelte';
  import Button from '../ui/Button.svelte';
  import { api } from '../lib/api.js';
  import { signedIn } from '../lib/session.svelte.js';
  import { navigate } from '../lib/router.svelte.js';

  let { token, mode = 'invite' } = $props(); // mode: invite | setup

  let info = $state(null);
  let invalid = $state('');
  let name = $state('');
  let password = $state('');
  let confirm = $state('');
  let error = $state('');
  let busy = $state(false);

  $effect(() => {
    if (mode === 'setup') { info = { role: 'admin' }; return; }
    api.invite(token).then((r) => (info = r)).catch((e) => (invalid = e.message));
  });

  const reset = $derived(!!info?.resetFor);
  const title = $derived(mode === 'setup' ? 'Set up MiTube' : reset ? `New password for ${info.resetFor}` : 'Join the family');
  const subtitle = $derived(
    mode === 'setup' ? 'Create the admin account. You can invite everyone else afterwards.'
    : reset ? 'Choose a new password. Other devices will be signed out.'
    : info ? `${info.createdBy} invited you to watch the family videos.` : '');

  async function submit(e) {
    e.preventDefault();
    error = '';
    if (password !== confirm) { error = "Passwords don't match."; return; }
    busy = true;
    try {
      const r = mode === 'setup' ? await api.setup(token, name, password) : await api.join(token, name, password);
      signedIn(r.user);
      navigate('/', { replace: true });
    } catch (err) {
      error = err.message;
    }
    busy = false;
  }
</script>

{#if invalid}
  <Panel title="This link doesn't work" subtitle="It may have expired or already been used. Ask for a new one.">
    <Button href="/" variant="tonal">Go to sign in</Button>
  </Panel>
{:else if info}
  <Panel {title} {subtitle}>
    <form onsubmit={submit}>
      {#if !reset}
        <TextField label="Your name" bind:value={name} autocomplete="username" required maxlength="40"
          hint="This is how you'll appear next to comments and likes." autofocus />
      {/if}
      <TextField label="Password" type="password" bind:value={password} autocomplete="new-password" required minlength="8" hint="At least 8 characters." />
      <TextField label="Repeat password" type="password" bind:value={confirm} autocomplete="new-password" required error={error} />
      <Button variant="filled" type="submit" disabled={busy}>{busy ? 'One moment…' : reset ? 'Save password' : mode === 'setup' ? 'Create admin account' : 'Join'}</Button>
    </form>
  </Panel>
{/if}

<style>
  form { display: flex; flex-direction: column; gap: var(--sp-4); }
  form :global(.btn) { height: 44px; }
</style>
