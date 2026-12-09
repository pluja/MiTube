<!--
  variant: grid | compact (small thumb left) | row (big thumb left)
  badge: a snippet given the video, shown on the thumbnail's top corner
  Omit `video` to render a loading skeleton of the same shape.
-->
<script>
  import Thumbnail from './Thumbnail.svelte';
  import Avatar from './Avatar.svelte';
  import { ago, people, views } from '../lib/format.js';
  import { watchUrl } from '../lib/router.svelte.js';

  let { video, variant = 'grid', href, badge } = $props();
  const when = $derived(video ? (video.views ? `${views(video.views)} · ` : '') + ago(video.date) : '');
</script>

{#if video}
  <a class="card {variant}" href={href ?? watchUrl(video.id)}>
    <Thumbnail {video} {badge} preview={variant !== 'compact'} radius={variant === 'compact' ? 'var(--r-sm)' : 'var(--r-md)'} />
    <div class="info">
      {#if variant === 'grid'}<Avatar name={video.people?.[0] ?? ''} />{/if}
      <div class="text">
        <h3 class="title">{video.title}</h3>
        {#if variant === 'row'}
          <p class="meta">{when}</p>
          <p class="meta who"><Avatar name={video.people?.[0] ?? ''} size={24} /> {people(video)}</p>
          {#if video.description}<p class="meta desc">{video.description}</p>{/if}
        {:else}
          <p class="meta names" title={video.people?.join(', ')}>{people(video)}</p>
          <p class="meta">{when}</p>
        {/if}
      </div>
    </div>
  </a>
{:else}
  <div class="card {variant} skeleton" aria-hidden="true">
    <div class="sk-thumb"></div>
    <div class="info">
      {#if variant === 'grid'}<div class="sk-avatar"></div>{/if}
      <div class="text"><div class="sk-line"></div><div class="sk-line short"></div></div>
    </div>
  </div>
{/if}

<style>
  .card { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  .info { display: flex; gap: var(--sp-3); min-width: 0; }
  .text { display: flex; flex-direction: column; gap: 2px; min-width: 0; flex: 1; }
  .title {
    font-size: var(--fs-md); font-weight: var(--fw-bold); line-height: 22px;
    display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;
  }
  .meta { color: var(--text-2); font-size: var(--fs-sm); }
  .names { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .card:hover .title { color: var(--text); }

  .compact { flex-direction: row; gap: var(--sp-2); }
  .compact > :global(.thumb), .compact .sk-thumb { width: 168px; flex: none; }
  .compact .title { font-size: var(--fs-sm); line-height: 20px; margin-bottom: 4px; }
  .compact .meta { font-size: var(--fs-xs); }

  .row { flex-direction: row; gap: var(--sp-4); }
  .row > :global(.thumb), .row .sk-thumb { width: min(500px, 45%); flex: none; }
  .row .title { font-size: 18px; line-height: 26px; font-weight: 400; }
  .row .meta { font-size: var(--fs-xs); }
  .row .who { display: flex; align-items: center; gap: var(--sp-2); margin: var(--sp-3) 0; }
  .row .desc { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  @media (max-width: 655px) {
    .row { flex-direction: column; }
    .row > :global(.thumb), .row .sk-thumb { width: 100%; }
  }

  .sk-thumb, .sk-avatar, .sk-line { background: var(--surface); animation: pulse 1.4s ease-in-out infinite; }
  .sk-thumb { aspect-ratio: 16 / 9; border-radius: var(--r-md); }
  .sk-avatar { width: 36px; height: 36px; border-radius: 50%; flex: none; }
  .sk-line { height: 18px; border-radius: 4px; margin-bottom: 8px; }
  .sk-line.short { width: 60%; }
  @keyframes pulse { 50% { opacity: 0.5; } }
</style>
