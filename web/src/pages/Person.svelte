<script>
  import Avatar from '../ui/Avatar.svelte';
  import Button from '../ui/Button.svelte';
  import Chip from '../ui/Chip.svelte';
  import ChipSelect from '../ui/ChipSelect.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import Menu from '../ui/Menu.svelte';
  import MenuItem from '../ui/MenuItem.svelte';
  import VideoGrid from '../parts/VideoGrid.svelte';
  import PersonDialog from '../parts/PersonDialog.svelte';
  import PersonNameDialog from '../parts/PersonNameDialog.svelte';
  import { api } from '../lib/api.js';
  import { pageData } from '../lib/pageData.svelte.js';
  import { keep, recall } from '../lib/pageMemory.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { setTitle, watchUrl, query, navigate, personUrl } from '../lib/router.svelte.js';
  import { ageAt, credits } from '../lib/people.js';
  import { fullDate, isoDate, relTime } from '../lib/format.js';

  let { name } = $props();
  const page = pageData('person', async () => {
    const [person, comments] = await Promise.all([api.person(name), api.personComments(name)]);
    return { person, comments };
  });
  const person = $derived(page.data?.person);
  const comments = $derived(page.data?.comments ?? []);
  let editing = $state(false);
  let naming = $state(false);
  let nameMode = $state('rename'); // rename | merge
  let chosen = $state(recall('chosen') ?? null); // person: videos they are in; author: videos they filmed
  keep('chosen', () => chosen);

  $effect(() => setTitle(name));

  const shown = $derived(chosen ?? (person && !person.videos && person.filmed ? 'author' : 'person'));
  const age = $derived(ageAt(person?.birthday, isoDate()));
  // In the address, so it stays when coming back from a video.
  const order = $derived(query().get('order') ?? '');
  const setOrder = (v) => navigate(personUrl(name) + (v ? `?order=${v}` : ''), { replace: true });

  function changeName(mode) {
    nameMode = mode;
    naming = true;
  }
</script>

<div class="person">
  <header>
    <Avatar {name} photo={person?.photo} size={120} />
    <div class="info">
      <h1>{name}</h1>
      <p class="meta">
        {#if person}{credits(person)}{/if}
        {#if age != null} · {age} years old (born {fullDate(person.birthday)}){/if}
        {#if person?.accountName} · signs in as {person.accountName}{/if}
      </p>
      {#if person?.bio}<p class="bio">{person.bio}</p>{/if}
      <div class="actions">
        {#if person?.canEdit}<Button size="sm" icon="edit" onclick={() => (editing = true)}>Edit profile</Button>{/if}
        {#if person && isAdmin()}
          <Menu align="left">
            {#snippet trigger({ toggle })}<Button size="sm" variant="ghost" icon="more" label="Rename or merge" onclick={toggle} />{/snippet}
            <MenuItem icon="edit" onclick={() => changeName('rename')}>Rename</MenuItem>
            <MenuItem icon="merge" onclick={() => changeName('merge')}>Merge into…</MenuItem>
          </Menu>
        {/if}
      </div>
    </div>
  </header>

  {#if comments.length}
    <section class="comments">
      <h2>Recent comments</h2>
      <ul>
        {#each comments.slice(0, 5) as c (c.id)}
          <li><a href={watchUrl(c.videoId)}><b>{c.videoTitle}</b></a> · <span>{relTime(c.created)}</span><p>{c.text}</p></li>
        {/each}
      </ul>
    </section>
  {/if}

  <div class="shown">
    {#if person?.filmed}
      <Chip selected={shown === 'person'} onclick={() => (chosen = 'person')}>With {name}</Chip>
      <Chip selected={shown === 'author'} onclick={() => (chosen = 'author')}>Filmed by {name}</Chip>
    {:else}
      <h2>Videos with {name}</h2>
    {/if}
    <ChipSelect label="Newest first" name="Sort order" any="Newest first" value={order}
      options={[{ value: 'oldest', label: 'Oldest first' }]} onchange={setOrder} />
  </div>
  {#if page.error}
    <EmptyState icon="warning" title="Couldn't load this page">{page.error.message} <Button onclick={page.retry}>Try again</Button></EmptyState>
  {:else if person}
    {#key shown}<VideoGrid filters={{ [shown]: name, ...(order && { order }) }} />{/key}
  {/if}
</div>

{#if person}<PersonDialog bind:open={editing} {person} onsaved={(p) => (page.data.person = p)} />{/if}
{#if person && isAdmin()}
  <PersonNameDialog bind:open={naming} {name} mode={nameMode} ondone={(p) => navigate(personUrl(p.name), { replace: true })} />
{/if}

<style>
  .person { padding: var(--sp-5) var(--gutter) var(--sp-6); max-width: 1800px; margin: 0 auto; }
  header { display: flex; align-items: center; gap: var(--sp-5); margin-bottom: var(--sp-6); }
  .info { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-2); min-width: 0; }
  h1 { font-size: var(--fs-2xl); }
  .meta { color: var(--text-2); }
  .bio { white-space: pre-wrap; max-width: 680px; }
  .actions { display: flex; align-items: center; gap: var(--sp-2); }
  h2 { font-size: var(--fs-lg); margin-bottom: var(--sp-4); }
  .shown { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-3); margin-bottom: var(--sp-4); }
  .shown h2 { margin: 0 var(--sp-2) 0 0; }
  .comments { margin-bottom: var(--sp-6); padding-bottom: var(--sp-5); border-bottom: 1px solid var(--border); }
  .comments ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-3); max-width: 760px; }
  .comments span { color: var(--text-2); font-size: var(--fs-xs); }
  .comments p { margin-top: 2px; }
  @media (max-width: 655px) { header { flex-direction: column; text-align: center; } .info { align-items: center; } }
</style>
