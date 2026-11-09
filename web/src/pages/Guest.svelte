<!--
  What a guest sees: one video, nothing else. No sidebar, no search, no
  people or comments. The page works only while the link is valid.
-->
<script>
  import Panel from '../ui/Panel.svelte';
  import TextField from '../ui/TextField.svelte';
  import Button from '../ui/Button.svelte';
  import Logo from '../ui/Logo.svelte';
  import ExpandableText from '../ui/ExpandableText.svelte';
  import Icon from '../ui/Icon.svelte';
  import { api, videoSrc, originalSrc } from '../lib/api.js';
  import { fullDate, relTime } from '../lib/format.js';

  let { token } = $props();

  let state = $state('loading'); // loading | pin | ready | invalid
  let data = $state(null);
  let pin = $state('');
  let error = $state('');
  let busy = $state(false);

  async function open(withPin = '') {
    busy = true;
    error = '';
    try {
      data = await api.openGuest(token, withPin);
      state = 'ready';
      document.title = `${data.video.title} - MiTube`;
    } catch (e) {
      if (e.data?.pinRequired) {
        state = 'pin';
        if (withPin) error = e.message;
      } else if (e.status === 429) {
        state = 'pin';
        error = e.message;
      } else {
        state = 'invalid';
      }
    }
    busy = false;
  }

  $effect(() => { open(); });

  function submit(e) {
    e.preventDefault();
    open(pin.trim());
  }
</script>

{#if state === 'pin'}
  <Panel title="This video is protected" subtitle="Enter the PIN you were given to watch it.">
    <form onsubmit={submit}>
      <TextField label="PIN" bind:value={pin} inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]*"
        maxlength="8" required autofocus error={error} />
      <Button variant="filled" icon="lock" type="submit" disabled={busy}>{busy ? 'Checking…' : 'Unlock'}</Button>
    </form>
  </Panel>
{:else if state === 'invalid'}
  <Panel title="This link is no longer valid" subtitle="It may have expired or been switched off. Ask the person who shared it for a new link." />
{:else if state === 'ready'}
  {@const v = data.video}
  <header class="bar"><Logo href={null} /></header>
  <main class="guest">
    <div class="frame">
      <!-- svelte-ignore a11y_media_has_caption -->
      <video src={videoSrc(v.id, v.web)} poster={v.thumb || undefined} controls playsinline autoplay preload="metadata"
        controlslist={data.link.allowDownload ? undefined : 'nodownload'}></video>
    </div>
    <div class="details">
    <h1>{v.title}</h1>
    <div class="row">
      <p class="sub">Shared by {data.link.sharedBy} · {fullDate(v.date)}</p>
      {#if data.link.allowDownload}
        <Button icon="download" href={originalSrc(v.id)} download>Download</Button>
      {/if}
    </div>
    {#if v.description}<ExpandableText text={v.description} />{/if}
    <p class="expiry"><Icon name="schedule" size={18} /> This link stops working {relTime(data.link.expires)}.</p>
    </div>
  </main>
{/if}

<style>
  form { display: flex; flex-direction: column; gap: var(--sp-4); }
  form :global(.btn) { height: 44px; }
  .bar { height: var(--topbar-h); display: flex; align-items: center; padding: 0 var(--sp-4); }
  .guest { max-width: 1280px; margin: 0 auto; padding: 0 var(--gutter) var(--sp-6); }
  .frame { aspect-ratio: 16 / 9; background: #000; border-radius: var(--r-md); overflow: hidden; }
  video { width: 100%; height: 100%; }
  h1 { margin: var(--sp-3) 0 var(--sp-2); font-size: var(--fs-lg); font-weight: 700; }
  .row { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: var(--sp-3); margin-bottom: var(--sp-3); }
  .sub { color: var(--text-2); }
  .expiry { display: flex; align-items: center; gap: var(--sp-2); margin-top: var(--sp-4); color: var(--text-2); font-size: var(--fs-xs); }
  @media (max-width: 655px) {
    .guest { padding: 0 0 var(--sp-6); }
    .frame { border-radius: 0; }
    .details { padding: 0 var(--gutter); }
  }
</style>
