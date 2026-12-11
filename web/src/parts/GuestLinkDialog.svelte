<!--
  The link and PIN are shown once; the server keeps only hashes.
  target: { videoId | playlistId, title }
-->
<script>
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import TextField from '../ui/TextField.svelte';
  import SelectField from '../ui/SelectField.svelte';
  import Checkbox from '../ui/Checkbox.svelte';
  import Icon from '../ui/Icon.svelte';
  import { api } from '../lib/api.js';
  import { copyText } from '../lib/clipboard.js';
  import { fullDate } from '../lib/format.js';

  let { open = $bindable(false), target } = $props();
  const what = $derived(target.playlistId ? 'the videos in' : '');

  const expiries = [
    { value: 1, label: '1 day' }, { value: 7, label: '1 week' }, { value: 30, label: '1 month' },
    { value: 90, label: '3 months' }, { value: 365, label: '1 year' },
  ];

  let label = $state('');
  let days = $state(7);
  let usePin = $state(true);
  let pin = $state(randomPin());
  let allowDownload = $state(false);
  let error = $state('');
  let busy = $state(false);
  let result = $state(null);
  let copied = $state(''); // said here: a toast would be behind the dialog

  function randomPin() {
    const n = crypto.getRandomValues(new Uint32Array(1))[0] % 1_000_000;
    return String(n).padStart(6, '0');
  }

  $effect(() => {
    if (open) { label = ''; days = 7; usePin = true; pin = randomPin(); allowDownload = false; error = ''; result = null; copied = ''; }
  });

  async function create() {
    error = '';
    if (usePin && !/^\d{4,8}$/.test(pin)) { error = 'The PIN must be 4 to 8 digits.'; return; }
    busy = true;
    try {
      const r = await api.createGuestLink({ videoId: target.videoId, playlistId: target.playlistId,
        label, pin: usePin ? pin : '', allowDownload, days: +days });
      result = { url: `${location.origin}/g/${r.token}`, pin: usePin ? pin : '', expires: r.link.expires };
    } catch (e) {
      error = e.message;
    }
    busy = false;
  }

  async function copyOut(text, what) {
    copied = (await copyText(text)) ? `${what} copied` : '';
  }
</script>

<Dialog bind:open title={result ? 'Guest link ready' : 'Share with a guest'}>
  {#if !result}
    <p class="intro">Guests can watch {what} <b>{target.title}</b> and nothing else. No account needed.</p>
    <TextField label="Who is it for? (optional)" bind:value={label} placeholder="e.g. Aunt Sue" maxlength="80" />
    <SelectField label="Link expires after" bind:value={days} options={expiries} />
    <Checkbox label="Protect with a PIN" bind:checked={usePin} hint="Send the PIN separately from the link, e.g. by phone." />
    {#if usePin}
      <TextField label="PIN" bind:value={pin} inputmode="numeric" maxlength="8" pattern="[0-9]*" error={error} />
    {:else if error}
      <p class="error">{error}</p>
    {/if}
    <Checkbox label={target.playlistId ? 'Allow downloading the videos' : 'Allow downloading the video'} bind:checked={allowDownload} />
  {:else}
    <TextField label="Link" value={result.url} readonly onfocus={(e) => e.target.select()} />
    {#if result.pin}
      <div class="pin"><Icon name="lock" /><span>PIN <b>{result.pin}</b></span></div>
      <p class="note">Send the PIN in a different message (or say it on the phone). Anyone with both can watch.</p>
    {/if}
    <p class="note">Works until {fullDate(result.expires.slice(0, 10))}. You can switch it off anytime in <a href="/admin">Family &amp; sharing</a>. This is the only time the link is shown.</p>
  {/if}

  {#snippet actions()}
    {#if !result}
      <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
      <Button variant="filled" icon="link" onclick={create} disabled={busy}>{busy ? 'Creating…' : 'Create link'}</Button>
    {:else}
      <p class="copied" role="status">{copied}</p>
      {#if result.pin}<Button icon="copy" onclick={() => copyOut(result.pin, 'PIN')}>Copy PIN</Button>{/if}
      <Button variant="filled" icon="copy" onclick={() => copyOut(result.url, 'Link')}>Copy link</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .intro { color: var(--text-2); }
  .intro b { color: var(--text); }
  .pin { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-3); border-radius: var(--r-sm); background: var(--surface); font-size: var(--fs-md); }
  .pin b { letter-spacing: 3px; font-size: var(--fs-lg); }
  .note { color: var(--text-2); font-size: var(--fs-xs); }
  .note a { text-decoration: underline; }
  .error { color: var(--brand); font-size: var(--fs-xs); }
  .copied { margin-right: auto; align-self: center; color: var(--text-2); font-size: var(--fs-sm); }
</style>
