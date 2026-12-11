<!--
  A random memory to start from. picks: random videos; "Another one" steps through them.
  Omit picks while they load: a placeholder of the same shape stands in.
-->
<script>
  import Thumbnail from '../ui/Thumbnail.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import Button from '../ui/Button.svelte';
  import { fullDate, people } from '../lib/format.js';
  import { watchUrl } from '../lib/router.svelte.js';
  import { keep, recall } from '../lib/pageMemory.js';

  let { picks } = $props();
  let shown = $state(recall('pick') ?? 0);
  keep('pick', () => shown);
  const video = $derived(picks?.[shown % picks.length]);
</script>

{#if !picks}
  <section class="memory" aria-hidden="true">
    <div class="skeleton thumb"></div>
    <div class="text">
      <div class="skeleton line kicker"></div>
      <div class="skeleton line heading"></div>
      <div class="skeleton line"></div>
    </div>
  </section>
{:else if video}
  <section class="memory" aria-label="A random memory">
    <a href={watchUrl(video.id)} tabindex="-1" aria-hidden="true"><Thumbnail {video} preview /></a>
    <div class="text">
      <span class="kicker">A random memory</span>
      <h2><a href={watchUrl(video.id)}>{video.title}</a></h2>
      <p class="when">{fullDate(video.date)}</p>
      {#if video.description}<p class="desc">{video.description}</p>{/if}
      {#if video.people?.length}
        <p class="who">
          <span class="faces">{#each video.people.slice(0, 4) as name (name)}<Avatar {name} size={28} />{/each}</span>
          {people(video)}
        </p>
      {/if}
      <div class="actions">
        <Button variant="filled" icon="play" href={watchUrl(video.id)}>Play</Button>
        {#if picks.length > 1}<Button icon="shuffle" onclick={() => shown++}>Another one</Button>{/if}
      </div>
    </div>
  </section>
{/if}

<style>
  .memory {
    display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr); gap: var(--sp-5); align-items: center;
    margin-bottom: var(--sp-6); padding: var(--sp-4); border-radius: calc(var(--r-md) + 4px); background: var(--surface);
  }
  .text { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  .kicker { color: var(--text-2); font-size: var(--fs-xs); font-weight: var(--fw-medium); text-transform: uppercase; letter-spacing: 0.06em; }
  h2 { font-size: var(--fs-xl); line-height: 1.25; }
  h2 a:hover { text-decoration: underline; }
  .when, .who { color: var(--text-2); font-size: var(--fs-sm); }
  .desc { display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; color: var(--text-2); }
  .who { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .faces { display: inline-flex; flex: none; }
  .faces :global(.avatar + .avatar) { margin-left: -6px; box-shadow: 0 0 0 2px var(--surface); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--sp-2); margin-top: var(--sp-2); }
  .actions :global(.btn.tonal) { background: var(--surface-hover); }
  .memory .skeleton { background: var(--surface-hover); }
  .thumb { aspect-ratio: 16 / 9; border-radius: var(--r-md); }
  .line { width: 70%; height: 1.4em; font-size: var(--fs-sm); }
  .kicker { width: 30%; font-size: var(--fs-xs); }
  .heading { width: 90%; font-size: var(--fs-xl); }
  @media (max-width: 760px) { .memory { grid-template-columns: 1fr; } }
</style>
