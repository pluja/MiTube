<script>
  import Button from '../ui/Button.svelte';
  import Chip from '../ui/Chip.svelte';
  import ChipBar from '../ui/ChipBar.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Age from '../ui/Age.svelte';
  import VideoRow from '../parts/VideoRow.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import Shelf from '../parts/Shelf.svelte';
  import EventCard from '../parts/EventCard.svelte';
  import RandomMemory from '../parts/RandomMemory.svelte';
  import YearStrip from '../parts/YearStrip.svelte';
  import PeopleShelf from '../parts/PeopleShelf.svelte';
  import { isoDate, plural, untilDay } from '../lib/format.js';
  import { api } from '../lib/api.js';
  import { randomlyShown } from '../lib/home.js';
  import { pageData } from '../lib/pageData.svelte.js';
  import { setTitle, filterUrl, personUrl } from '../lib/router.svelte.js';
  import { store } from '../lib/store.svelte.js';

  const home = pageData('home', () => api.home(isoDate(), home.data && randomlyShown(home.data)));

  const chips = $derived([
    ...store.facets.years.map((y) => ({ key: 'year', value: y.value, label: y.value })),
    ...(store.facets.sources ?? []).map((s) => ({ key: 'source', value: s.value, label: `From ${s.value}` })),
    ...store.facets.tags.slice(0, 16).map((t) => ({ key: 'tag', value: t.value, label: `#${t.value}` })),
  ]);

  $effect(() => setTitle());
</script>

{#snippet age(video)}<Age name={home.data.birthday.name} date={video.date} />{/snippet}

<div class="home">
  <ChipBar>
    <Chip href="/" selected>All</Chip>
    {#each chips as c (c.key + c.value)}<Chip href={filterUrl(c.key, c.value)}>{c.label}</Chip>{/each}
  </ChipBar>

  <VideoGrid>
    {#if home.data}
      {@const { picks, birthday, unwatched, throughTheYears, onThisDay, events, added } = home.data}
      <RandomMemory {picks} />
      <VideoRow title="{throughTheYears.name} through the years" items={throughTheYears.items} />
      <VideoRow title={onThisDay.exact ? 'On this day' : 'This week, years ago'} items={onThisDay.items} />
      <YearStrip years={store.facets.years} />
      <PeopleShelf />
      {#if birthday}
        <VideoRow title="{birthday.name} through the years" hint="{birthday.name} turns {birthday.turns} {untilDay(birthday.on)}: a video from each year."
          more={{ href: personUrl(birthday.name), label: `All of ${birthday.name}` }} items={birthday.items} badge={age} />
      {/if}
      <VideoRow title="Nobody has watched these yet" hint="{plural(unwatched.total, 'video')} nobody has opened. A good place to start digging."
        items={unwatched.items} />
      {#if events.length}
        <Shelf title="Days worth reliving" hint="Birthdays, holidays and trips." more={{ href: '/events', label: 'All events' }}>
          {#each events as e (e.id)}<EventCard event={e} />{/each}
        </Shelf>
      {/if}
      <VideoRow title="Just added" hint="New to the archive, whenever they were filmed." items={added} />
    {:else if home.error}
      <EmptyState icon="warning" title="Couldn't load the highlights">{home.error.message} <Button onclick={home.retry}>Try again</Button></EmptyState>
    {:else}
      <RandomMemory />
      <VideoRow />
    {/if}
    <h2 class="all">Everything, newest first</h2>
    {#snippet empty()}
      <EmptyState title="Your library is empty">
        <p>Put each video in its own folder inside the library, then press <b>Rescan library</b> in the Inbox:</p>
          <pre>library/
  2026/
    2026-07-14_beach-day/
      video.mp4
      meta.json   (optional: created for you)</pre>
      </EmptyState>
    {/snippet}
  </VideoGrid>
</div>

<style>
  .home { padding: 0 var(--gutter) var(--sp-6); }
  .all { font-size: var(--fs-lg); margin-bottom: var(--sp-4); }
</style>
