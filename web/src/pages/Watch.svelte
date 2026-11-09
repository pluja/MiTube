<script>
  import { untrack } from 'svelte';
  import Button from '../ui/Button.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import VideoCard from '../ui/VideoCard.svelte';
  import ExpandableText from '../ui/ExpandableText.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import Comments from '../parts/Comments.svelte';
  import GuestLinkDialog from '../parts/GuestLinkDialog.svelte';
  import { isAdmin } from '../lib/session.svelte.js';
  import { copy } from '../lib/clipboard.js';
  import { api, originalSrc } from '../lib/api.js';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import { attachPlayer, detachPlayer, player } from '../lib/player.svelte.js';
  import { ago, fullDate, people, bytes, views } from '../lib/format.js';
  import { showToast } from '../lib/toast.svelte.js';

  let { id } = $props();
  let data = $state(null);
  let error = $state('');
  let slot = $state();

  $effect(() => {
    const want = id;
    data = null; error = '';
    api.video(want)
      .then((r) => { if (want === id) data = r; })
      .catch((e) => (error = e.message));
  });

  // Hand the shared player to this page; give it back to the mini dock on leave.
  // (untracked: the player's own state must not re-trigger this effect)
  $effect(() => {
    if (!slot || !data) return;
    const video = data.video;
    untrack(() => attachPlayer(slot, video));
    return () => untrack(detachPlayer);
  });

  // While a browser-friendly copy is being made, check on it; once ready,
  // hand the new version to the player (it resumes where you were).
  $effect(() => {
    if (!data?.video.transcode) return;
    const t = setInterval(async () => {
      const r = await api.video(id).catch(() => null);
      if (!r || r.video.id !== data?.video.id) return;
      data.video = r.video;
      if (r.video.web && player.video?.id === r.video.id) player.video = r.video;
    }, 4000);
    return () => clearInterval(t);
  });

  // The player reports the new count once this visit is counted as a view.
  $effect(() => {
    const pv = player.views;
    if (pv && untrack(() => data?.video.id) === pv.id) untrack(() => (data.social.views = pv.n));
  });

  $effect(() => { if (data) document.title = `${data.video.title} - MiTube`; });

  let guestOpen = $state(false);

  // Family link: only works for people with an account.
  function copyFamilyLink() {
    copy(location.origin + location.pathname, 'Link copied (family members only)');
  }

  async function toggleLike() {
    const s = data.social;
    const want = !s.liked;
    // Optimistic: update now, reconcile with the server's answer.
    data.social = { ...s, liked: want, likes: want ? [...s.likes, 'You'] : s.likes.slice(0, -1) };
    try {
      data.social = { ...data.social, ...(await api.like(data.video.id, want)) };
    } catch (e) {
      data.social = s;
      showToast(e.message);
    }
  }

  function likedBy(names) {
    if (!names.length) return 'Be the first to like this';
    if (names.length <= 3) return 'Liked by ' + names.join(', ');
    return `Liked by ${names.slice(0, 2).join(', ')} and ${names.length - 2} others`;
  }
</script>

{#if error}
  <EmptyState icon="search" title="This video isn't available">{error}</EmptyState>
{:else}
  <div class="watch">
    <div class="primary">
      <div class="slot" bind:this={slot}></div>
      {#if data}
        {@const v = data.video}
        <div class="details">
          {#if v.transcode}
            <div class="converting">
              <p>
                {#if v.transcode.state === 'failed'}This video couldn't be converted for this browser. Download it to watch, or try again from Edit.
                {:else}Preparing a version that plays on every device{v.transcode.state === 'working' ? ` (${Math.floor((v.transcode.progress ?? 0) * 100)}%)` : ''}. If it doesn't play here yet, it will in a few minutes.{/if}
              </p>
              {#if v.transcode.state === 'working'}<ProgressBar value={v.transcode.progress ?? 0} />{/if}
            </div>
          {/if}
          <h1>{v.title}</h1>
          <div class="row">
            <div class="who">
              <div class="avatars">
                {#each (v.people?.length ? v.people : ['']).slice(0, 3) as p}<Avatar name={p} size={40} />{/each}
              </div>
              <div>
                <div class="names">{people(v)}</div>
                <div class="sub">{fullDate(v.date)}</div>
              </div>
            </div>
            <div class="actions">
              <Button icon={data.social.liked ? 'heart' : 'heart-outline'} onclick={toggleLike}
              label={data.social.liked ? "Unlike" : "Like"} title={likedBy(data.social.likes)} pressed={data.social.liked}>
              {data.social.likes.length || 'Like'}
            </Button>
            {#if isAdmin()}
              <Menu>
                {#snippet trigger({ toggle })}<Button icon="share" onclick={toggle}>Share</Button>{/snippet}
                <MenuItem icon="link" onclick={copyFamilyLink}>Copy family link</MenuItem>
                <MenuItem icon="lock" onclick={() => (guestOpen = true)}>Create guest link…</MenuItem>
              </Menu>
            {:else}
              <Button icon="share" onclick={copyFamilyLink}>Share</Button>
            {/if}
              {#if isAdmin()}<Button icon="edit" href="/edit/{encodeURIComponent(v.id)}">Edit</Button>{/if}
            <Button icon="download" href={originalSrc(v.id)} download>Download</Button>
            </div>
          </div>
          <ExpandableText text={v.description || 'No description yet.'}>
            <p class="desc-head">
              {views(data.social.views)} · {ago(v.date)} · {fullDate(v.date)}
              {#each v.tags ?? [] as t}<a class="tag" href="/?tag={encodeURIComponent(t)}">#{t}</a>{/each}
            </p>
          </ExpandableText>
          <p class="file">
            {v.width && v.height ? `${v.width}×${v.height} · ` : ''}{bytes(v.size)} · <code>{v.path}/{v.video}</code>
          </p>
          {#if data.social.likes.length}<p class="liked-by">{likedBy(data.social.likes)}</p>{/if}
          <Comments videoId={v.id} />
        </div>
        <GuestLinkDialog bind:open={guestOpen} video={v} />
      {:else}
        <div class="sk-title"></div>
      {/if}
    </div>

    <aside class="secondary" aria-label="Up next">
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
  .sub { color: var(--text-2); font-size: var(--fs-xs); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); }

  .desc-head { font-weight: var(--fw-bold); margin-bottom: var(--sp-1); }
  .tag { color: var(--focus); margin-left: 6px; font-weight: var(--fw-medium); }
  .file { margin-top: var(--sp-3); color: var(--text-2); font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .file code { font-size: inherit; }
  .converting { display: flex; flex-direction: column; gap: var(--sp-2); margin-top: var(--sp-3); padding: var(--sp-3); border-radius: var(--r-sm); background: var(--surface); color: var(--text-2); font-size: var(--fs-sm); }
  .liked-by { margin-top: var(--sp-2); color: var(--text-2); font-size: var(--fs-xs); }

  .secondary { display: flex; flex-direction: column; gap: var(--sp-2); }
  .sk-title { height: 28px; width: 60%; margin-top: var(--sp-3); border-radius: 4px; background: var(--surface); }
</style>
