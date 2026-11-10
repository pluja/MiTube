<script>
  import Page from '../ui/Page.svelte';
  import Avatar from '../ui/Avatar.svelte';
  import TextField from '../ui/TextField.svelte';
  import Chip from '../ui/Chip.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import { store } from '../lib/store.svelte.js';
  import { personUrl } from '../lib/router.svelte.js';
  import { ageAt } from '../lib/people.js';
  import Button from '../ui/Button.svelte';
  import { isAdmin, session } from '../lib/session.svelte.js';
  import { isoDate } from '../lib/format.js';

  let filter = $state('');
  let sort = $state('videos'); // videos | name

  const list = $derived.by(() => {
    const f = filter.trim().toLowerCase();
    const shown = store.people.filter((p) => p.name.toLowerCase().includes(f));
    return sort === 'name' ? shown.toSorted((a, b) => a.name.localeCompare(b.name)) : shown;
  });
  const today = isoDate();
</script>

<Page title="People">
  {#snippet actions()}
    <Chip selected={sort === 'videos'} onclick={() => (sort = 'videos')}>Most videos</Chip>
    <Chip selected={sort === 'name'} onclick={() => (sort = 'name')}>A–Z</Chip>
    {#if isAdmin() && session.features.faces}<Button icon="person" href="/faces">Name faces</Button>{/if}
  {/snippet}
  <div class="filter"><TextField label="Find someone" bind:value={filter} placeholder="Name" type="search" /></div>

  {#if !store.people.length}
    <EmptyState icon="group" title="No one tagged yet">Add people to videos (Edit → People) and they'll appear here.</EmptyState>
  {:else}
    <ul class="grid">
      {#each list as p (p.name)}
        {@const age = ageAt(p.birthday, today)}
        <li>
          <a href={personUrl(p.name)}>
            <Avatar name={p.name} size={120} />
            <b>{p.name}</b>
            <span>{p.videos} {p.videos === 1 ? 'video' : 'videos'}{age != null ? ` · ${age} years old` : ''}</span>
          </a>
        </li>
      {/each}
    </ul>
  {/if}
</Page>

<style>
  .filter { max-width: 360px; }
  .grid { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-5); grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); }
  a { display: flex; flex-direction: column; align-items: center; gap: var(--sp-2); padding: var(--sp-4); border-radius: var(--r-md); text-align: center; }
  a:hover { background: var(--surface); }
  b { font-size: var(--fs-md); }
  span { color: var(--text-2); font-size: var(--fs-xs); }
</style>
