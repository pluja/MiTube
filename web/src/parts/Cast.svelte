<script>
  import Avatar from '../ui/Avatar.svelte';
  import { duration } from '../lib/format.js';
  import { withAge } from '../lib/people.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { player, seekTo } from '../lib/player.svelte.js';

  // cast: who the faces found, and when each is on screen
  let { video, cast = [] } = $props();

  const spansOf = (name) => cast.find((c) => c.name.toLowerCase() === name.toLowerCase())?.spans ?? [];
  const names = $derived([...new Set([...cast.map((c) => c.name), ...(video.people ?? [])])]);
  const length = $derived(video.duration || 0);
  const playing = $derived(player.video?.id === video.id);
  const at = (seconds) => `${Math.min(100, (seconds / length) * 100)}%`;
</script>

{#if names.length}
  <section class="cast" aria-label="Who is in this video">
    <h2>In this video</h2>
    <ul>
      {#each names as name (name)}
        {@const spans = length ? spansOf(name) : []}
        <li>
          <a class="who" href={personUrl(name)}>
            <Avatar {name} size={32} />
            <span>{withAge(name, video.date)}</span>
          </a>
          {#if spans.length}
            <div class="timeline" role="group" aria-label="When {name} is on screen">
              {#each spans as span}
                <button type="button" style:left={at(span.from)} style:width="max({at(span.to - span.from)}, 6px)"
                  aria-label="Jump to {duration(span.from) || '0:00'}" title="{duration(span.from) || '0:00'}"
                  onclick={() => seekTo(span.from)}></button>
              {/each}
              {#if playing}<i class="now" style:left={at(player.time)}></i>{/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .cast { margin-top: var(--sp-4); }
  h2 { font-size: var(--fs-md); margin-bottom: var(--sp-2); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  li { display: flex; align-items: center; gap: var(--sp-4); min-height: 40px; }
  .who { display: flex; align-items: center; gap: var(--sp-2); flex: none; width: 190px; min-width: 0; font-weight: var(--fw-medium); }
  .who span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .who:hover span { text-decoration: underline; }

  .timeline { position: relative; flex: 1; height: 8px; border-radius: 4px; background: var(--surface); }
  .timeline button {
    position: absolute; top: 0; height: 100%; padding: 0; border: 0; border-radius: 4px;
    background: var(--focus); cursor: pointer;
  }
  .timeline button:hover { filter: brightness(1.2); }
  .timeline button:focus-visible { outline: 2px solid var(--text); outline-offset: 2px; }
  .now { position: absolute; top: -3px; width: 2px; height: 14px; background: var(--text); pointer-events: none; }
  @media (max-width: 655px) { .who { width: 120px; } }
</style>
