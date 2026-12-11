<!-- A guest sees only what the link shares: no sidebar, search, people or comments. -->
<script>
  import Panel from '../ui/Panel.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import TextField from '../ui/TextField.svelte';
  import Button from '../ui/Button.svelte';
  import Logo from '../ui/Logo.svelte';
  import ExpandableText from '../ui/ExpandableText.svelte';
  import Icon from '../ui/Icon.svelte';
  import Thumbnail from '../ui/Thumbnail.svelte';
  import { api, videoSrc, originalSrc, guestSubtitlesSrc } from '../lib/api.js';
  import { fullDate, relTime, languageName } from '../lib/format.js';
  import { setTitle } from '../lib/router.svelte.js';

  let { token } = $props();

  let state = $state('loading'); // loading | pin | ready | invalid | failed (couldn't ask)
  let data = $state(null);
  let pin = $state('');
  let error = $state('');
  let busy = $state(false);
  let current = $state(0); // index into data.videos

  const v = $derived(data?.videos[current]);
  const isPlaylist = $derived(!!data?.title);

  async function open(withPin = '') {
    busy = true;
    error = '';
    try {
      data = await api.openGuest(token, withPin);
      state = 'ready';
      setTitle(data.title || data.videos[0].title);
    } catch (e) {
      if (e.data?.pinRequired) {
        state = 'pin';
        if (withPin) error = e.message;
      } else if (e.status === 429) {
        state = 'pin';
        error = e.message;
      } else if (e.status === 404) {
        state = 'invalid';
      } else {
        if (state !== 'pin') state = 'failed'; // a PIN being checked says it under its field
        error = e.message;
      }
    }
    busy = false;
  }

  function retry() {
    state = 'loading';
    open();
  }

  $effect(() => { open(); });

  function ended() {
    if (current < data.videos.length - 1) current++;
  }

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
      <Button variant="filled" size="lg" icon="lock" type="submit" disabled={busy}>{busy ? 'Checking…' : 'Unlock'}</Button>
    </form>
  </Panel>
{:else if state === 'invalid'}
  <Panel title="This link is no longer valid" subtitle="It may have expired or been switched off. Ask the person who shared it for a new link." />
{:else if state === 'failed'}
  <EmptyState icon="warning" title="Couldn't open this link">{error} <Button onclick={retry}>Try again</Button></EmptyState>
{:else if state === 'loading'}
  <header class="bar"><Logo href={null} /></header>
  <main class="guest" aria-busy="true">
    <div class="frame"></div>
    <div class="details"><div class="skeleton title"></div></div>
  </main>
{:else if state === 'ready'}
  <header class="bar"><Logo href={null} /></header>
  <main class="guest" class:playlist={isPlaylist}>
    <div class="frame">
      <!-- svelte-ignore a11y_media_has_caption -->
      <video src={videoSrc(v.id, { web: v.web })} poster={v.thumb || undefined} controls playsinline autoplay preload="metadata"
        controlslist={data.link.allowDownload ? undefined : 'nodownload'} onended={ended}>
        {#if v.subtitlesLanguage}
          <track kind="subtitles" src={guestSubtitlesSrc(v.id)} srclang={v.subtitlesLanguage} label={languageName(v.subtitlesLanguage)} />
        {/if}
      </video>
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
    {#if isPlaylist}
      <aside class="list" aria-label="Playlist">
        <h2>{data.title} <span>{current + 1} / {data.videos.length}</span></h2>
        {#each data.videos as item, i (item.id)}
          <button type="button" class:current={i === current} onclick={() => (current = i)}>
            <span class="thumb"><Thumbnail video={item} radius="var(--r-sm)" /></span>
            <span class="t">{item.title}</span>
          </button>
        {/each}
      </aside>
    {/if}
  </main>
{/if}

<style>
  .bar { height: var(--topbar-h); display: flex; align-items: center; padding: var(--safe-top) var(--sp-4) 0; }
  .guest { max-width: 1280px; margin: 0 auto; padding: 0 var(--gutter) var(--sp-6); }
  .guest.playlist { max-width: 1600px; display: grid; grid-template-columns: minmax(0, 1fr) 380px; gap: var(--sp-5); align-items: start; }
  .guest.playlist .frame { grid-column: 1; }
  .guest.playlist .details { grid-column: 1; }
  .guest.playlist .list { grid-column: 2; grid-row: 1 / span 2; }
  .list { display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-2); border: 1px solid var(--border); border-radius: var(--r-md); }
  .list h2 { display: flex; justify-content: space-between; padding: var(--sp-2); font-size: var(--fs-md); }
  .list h2 span { color: var(--text-2); font-size: var(--fs-xs); font-weight: 400; }
  .list button { display: flex; gap: var(--sp-3); align-items: center; padding: 6px; border: 0; border-radius: var(--r-sm); background: none; cursor: pointer; text-align: left; }
  .list button:hover { background: var(--surface); }
  .list button.current { background: var(--surface-hover); }
  .list .thumb { width: 120px; flex: none; }
  .list .t { font-size: var(--fs-sm); font-weight: var(--fw-medium); }
  @media (max-width: 1000px) {
    .guest.playlist { display: block; }
    .guest.playlist .list { margin-top: var(--sp-4); }
  }
  .frame { aspect-ratio: 16 / 9; background: #000; border-radius: var(--r-md); overflow: hidden; }
  video { width: 100%; height: 100%; }
  h1 { margin: var(--sp-3) 0 var(--sp-2); font-size: var(--fs-lg); font-weight: 700; }
  .title { width: min(420px, 70%); height: 1.4em; margin: var(--sp-3) 0 var(--sp-2); font-size: var(--fs-lg); }
  .row { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: var(--sp-3); margin-bottom: var(--sp-3); }
  .sub { color: var(--text-2); }
  .expiry { display: flex; align-items: center; gap: var(--sp-2); margin-top: var(--sp-4); color: var(--text-2); font-size: var(--fs-xs); }
  @media (max-width: 655px) {
    .guest { padding: 0 0 var(--sp-6); }
    .frame { border-radius: 0; }
    .details { padding: 0 var(--gutter); }
    .list { margin: var(--sp-4) var(--gutter) 0; }
  }
</style>
