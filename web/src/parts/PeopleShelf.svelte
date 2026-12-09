<!-- The family: birthdays in the next month first, then whoever appears most. -->
<script>
  import Shelf from './Shelf.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import Icon from '../ui/Icon.svelte';
  import { daysUntil, plural, untilDay } from '../lib/format.js';
  import { nextBirthday } from '../lib/people.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  const shown = 20;
  const people = $derived.by(() => {
    const all = store.people.filter((p) => p.videos > 0).map((p) => ({ ...p, next: nextBirthday(p.birthday) }));
    const soon = all.filter((p) => p.next && daysUntil(p.next.on) <= 30).sort((a, b) => a.next.on.localeCompare(b.next.on));
    return [...soon, ...all.filter((p) => !soon.includes(p))].slice(0, shown);
  });
</script>

{#if people.length}
  <Shelf title="People" more={{ href: '/people', label: 'All people' }} --item="120px" --item-phone="104px">
    {#each people as p (p.name)}
      {@const soon = p.next && daysUntil(p.next.on) <= 30}
      <a href={personUrl(p.name)}>
        <Avatar name={p.name} size={88} />
        <b>{p.name}</b>
        {#if soon}
          <span><Icon name="cake" size={12} />turns {p.next.turns} {untilDay(p.next.on)}</span>
        {:else}
          <span>{plural(p.videos, 'video')}</span>
        {/if}
      </a>
    {/each}
  </Shelf>
{/if}

<style>
  a {
    display: flex; flex-direction: column; align-items: center; gap: 6px; min-width: 0;
    padding: var(--sp-2) 0; border-radius: var(--r-md); text-align: center;
  }
  a:hover { background: var(--surface); }
  b { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: var(--fw-medium); }
  span { color: var(--text-2); font-size: var(--fs-xs); }
  span :global(svg) { display: inline; margin-right: 3px; vertical-align: -1px; }
</style>
