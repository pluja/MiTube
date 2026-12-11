<script>
  import { untrack } from 'svelte';
  import { MediaQuery } from 'svelte/reactivity';
  import Avatar from '../ui/Avatar.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import ExpandableText from '../ui/ExpandableText.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Button from '../ui/Button.svelte';
  import Comments from '../parts/Comments.svelte';
  import VideoActions from '../parts/VideoActions.svelte';
  import Chapters from '../parts/Chapters.svelte';
  import Cast from '../parts/Cast.svelte';
  import PlayQueue from '../parts/PlayQueue.svelte';
  import ConversionNotice from '../parts/ConversionNotice.svelte';
  import Transcript from '../parts/Transcript.svelte';
  import { api } from '../lib/api.js';
  import { watchVideo } from '../lib/live.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { filterUrl, personUrl, query, route, setTitle } from '../lib/router.svelte.js';
  import { byScreenTime } from '../lib/people.js';
  import { attachPlayer, detachPlayer, player, seekTo } from '../lib/player.svelte.js';
  import { ago, fullDate, bytes, views, likedBy } from '../lib/format.js';
  import { saved } from '../lib/offline.svelte.js';

  let { id } = $props();
  let data = $state(null);
  let error = $state('');
  let slot = $state();
  // Played on through: a playlist, or an event.
  const listId = $derived(query().get('list'));
  const eventId = $derived(query().get('event'));
  const queued = $derived(!!(listId || eventId));
  let castOpen = $state(false);
  let transcriptOpen = $state(false);
  let transcriptDraft = $state(null); // the lines an admin is fixing, kept when the layout changes
  let transcriptPanel = $state();
  // The same query as the layout's below: in one column, the queue comes
  // before the comments rather than after them.
  const twoColumns = new MediaQuery('min-width: 1017px');

  function showCast() {
    castOpen = true;
    document.getElementById('cast')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  $effect(() => {
    // The last video stays until this one arrives: clearing it would send the
    // player to the mini-player and back.
    const want = id;
    error = '';
    castOpen = false;
    transcriptOpen = false;
    transcriptDraft = null;
    api.video(want)
      .then((r) => { if (want === id) data = r; })
      .catch((e) => {
        if (want !== id) return;
        // Offline? Play the copy saved on this device, if there is one.
        const copy = untrack(() => saved[want]);
        if (copy) data = { video: copy.video, social: { views: 0, likes: [], liked: false, comments: 0 }, cast: [], related: [] };
        else error = e.message;
      });
  });

  // untracked: the player's own state must not re-trigger this effect, nor a newer copy of the
  // same video, which takeVideo hands the player itself.
  const shownId = $derived(data?.video.id);
  $effect(() => {
    if (!slot || !shownId) return;
    const video = untrack(() => data.video);
    untrack(() => attachPlayer(slot, video));
    return () => untrack(detachPlayer);
  });

  // Handing the player the web copy keeps the playback position. The transcript
  // follows the subtitles, which may be made again or fixed meanwhile.
  const converting = $derived(!!data?.video.transcode);
  $effect(() => { if (converting || transcriptOpen) return watchVideo(id, refreshVideo); });
  let failing = false; // told once, not at each step of the conversion
  async function refreshVideo() {
    try {
      const { video: v } = await api.video(id);
      failing = false;
      takeVideo(v);
    } catch (e) {
      if (!failing) showToast(e.message);
      failing = true;
    }
  }
  // Another video may have opened meanwhile, before a late answer or a saved transcript fix.
  function takeVideo(v) {
    if (v.id !== data?.video.id) return;
    data.video = v;
    if (player.video?.id === v.id && (v.web || v.subtitles !== player.video.subtitles)) player.video = v;
  }

  // The player reports the new count once this visit is counted as a view.
  $effect(() => {
    const pv = player.views;
    if (pv && untrack(() => data?.video.id) === pv.id) untrack(() => (data.social.views = pv.n));
  });

  $effect(() => { if (data) setTitle(data.video.title); });
</script>

{#if error}
  <EmptyState icon="search" title="This video isn't available">{error}</EmptyState>
{:else}
  <div class="watch">
    <div class="primary">
      <div class="slot" bind:this={slot}></div>
      {#if data}
        {@const v = data.video}
        {@const main = byScreenTime(v, data.cast).map((p) => p.name)}
        {@const named = main.length > 3 ? main.slice(0, 2) : main}
        <div class="details">
          {#if v.transcode}<ConversionNotice status={v.transcode} />{/if}
          <h1>{v.title}</h1>
          <div class="row">
            <div class="who">
              <div class="avatars">
                {#each (main.length ? main : ['']).slice(0, 3) as p}<Avatar name={p} size={40} />{/each}
              </div>
              <div>
                <div class="names">
                  {#each named as p, i}{i ? ', ' : ''}<a href={personUrl(p)}>{p}</a>{:else}Family{/each}
                  {#if main.length > named.length}<button type="button" class="more" onclick={showCast}>and {main.length - named.length} more</button>{/if}
                </div>
                <div class="sub">
                  {fullDate(v.date)}
                  {#if v.authors?.length}· Filmed by {#each v.authors as a, i}{i ? ', ' : ''}<a href={personUrl(a)}>{a}</a>{/each}{/if}
                </div>
              </div>
            </div>
            <VideoActions video={v} bind:social={data.social} />
          </div>
          <ExpandableText text={v.description || 'No description yet.'} onseek={seekTo}>
            <p class="desc-head">
              {views(data.social.views)} · {ago(v.date)} · {fullDate(v.date)}
              {#if v.place}· <a href={filterUrl('place', v.place)}>{v.place}</a>{/if}
              {#each v.tags ?? [] as t}<a class="tag" href={filterUrl('tag', t)}>#{t}</a>{/each}
            </p>
          </ExpandableText>
          <p class="file">
            {#if v.camera}<a href={filterUrl('camera', v.camera)}>{v.camera}</a> · {/if}
            {v.width && v.height ? `${v.width}×${v.height} · ` : ''}{bytes(v.size)} · <code>{v.source ? v.path : `${v.path}/${v.video}`}</code>
          </p>
          {#if v.captions}
            <div class="transcript-toggle">
              <Button size="sm" icon="captions" pressed={transcriptOpen} onclick={() => (transcriptOpen ? transcriptPanel.close() : (transcriptOpen = true))}>Transcript</Button>
            </div>
          {/if}
          <Chapters video={v} />
          <Cast video={v} cast={data.cast} bind:open={castOpen} />
          {#if data.social.likes.length}<p class="liked-by">{likedBy(data.social.likes)}</p>{/if}
          {#if transcriptOpen && v.captions && !twoColumns.current}
            <div class="panel">
              <Transcript bind:this={transcriptPanel} bind:draft={transcriptDraft} video={v} onclose={() => (transcriptOpen = false)} onsaved={takeVideo} />
            </div>
          {/if}
          {#if queued && !twoColumns.current}<div class="queue"><PlayQueue list={listId} event={eventId} currentId={id} /></div>{/if}
          <Comments videoId={v.id} count={data.social.comments} />
        </div>
      {:else}
        <div class="sk-title"></div>
      {/if}
    </div>

    <aside class="secondary" aria-label="Up next">
      {#if transcriptOpen && data?.video.captions && twoColumns.current}
        <div class="panel">
          <Transcript bind:this={transcriptPanel} bind:draft={transcriptDraft} video={data.video} onclose={() => (transcriptOpen = false)} onsaved={takeVideo} />
        </div>
      {/if}
      {#if queued && twoColumns.current}<PlayQueue list={listId} event={eventId} currentId={id} />{/if}
      {#if data}
        {#each data.related as r (r.id)}<VideoCard video={r} variant="compact" />{/each}
      {:else}
        {#each { length: 8 } as _}<VideoCard variant="compact" />{/each}
      {/if}
    </aside>
  </div>
{/if}

<style>
  .watch {
    display: grid; gap: var(--sp-5); max-width: 1754px; margin: 0 auto;
    padding: var(--sp-5) var(--gutter);
    grid-template-columns: minmax(0, 1fr);
  }
  @media (min-width: 1017px) { .watch { grid-template-columns: minmax(0, 1fr) 402px; } }
  @media (max-width: 655px) {
    .watch { padding: 0 0 var(--sp-5); }
    .details, .secondary { padding: 0 var(--gutter); }
  }

  .slot { aspect-ratio: 16 / 9; background: #000; border-radius: var(--r-md); }
  .slot:has(:global(.player)) { aspect-ratio: auto; background: none; }
  @media (max-width: 655px) { .slot { border-radius: 0; } }

  h1 { margin: var(--sp-3) 0 var(--sp-2); font-size: var(--fs-lg); font-weight: 700; line-height: 28px; }
  .row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--sp-3); margin-bottom: var(--sp-3); }
  .who { display: flex; align-items: center; gap: var(--sp-3); }
  .avatars { display: flex; }
  .avatars :global(.avatar + .avatar) { margin-left: -12px; box-shadow: 0 0 0 2px var(--bg); }
  .names { font-size: var(--fs-md); font-weight: var(--fw-bold); }
  .names a:hover { text-decoration: underline; }
  .more { padding: 0; border: 0; background: none; color: var(--text-2); font: inherit; cursor: pointer; }
  .more:hover { color: var(--text); text-decoration: underline; }
  .sub { color: var(--text-2); font-size: var(--fs-xs); }
  .sub a:hover { text-decoration: underline; }

  .desc-head { font-weight: var(--fw-bold); margin-bottom: var(--sp-1); }
  .tag { color: var(--focus); margin-left: 6px; font-weight: var(--fw-medium); }
  .file { margin-top: var(--sp-3); color: var(--text-2); font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .file code { font-size: inherit; }
  .file a:hover, .desc-head a:hover { text-decoration: underline; }
  .liked-by { margin-top: var(--sp-2); color: var(--text-2); font-size: var(--fs-xs); }
  .queue { margin-top: var(--sp-4); }
  .transcript-toggle { margin-top: var(--sp-3); }
  .details .panel { margin-top: var(--sp-4); }
  .secondary .panel { margin-bottom: var(--sp-2); }

  .secondary { display: flex; flex-direction: column; gap: var(--sp-2); }
  .sk-title { height: 28px; width: 60%; margin-top: var(--sp-3); border-radius: 4px; background: var(--surface); }
</style>
