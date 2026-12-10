<script>
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import Badge from '../ui/Badge.svelte';
  import Dialog from '../ui/Dialog.svelte';
  import ListRow from '../ui/ListRow.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import InboxCard from '../parts/InboxCard.svelte';
  import SourceDialog from '../parts/SourceDialog.svelte';
  import DuplicatesReview from '../parts/DuplicatesReview.svelte';
  import SuggestionReview from '../parts/SuggestionReview.svelte';
  import { api, inboxVideoSrc } from '../lib/api.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { store, libraryChanged } from '../lib/store.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { tasksUrl } from '../lib/router.svelte.js';
  import { showToast } from '../lib/toast.svelte.js';
  import { duration, plural } from '../lib/format.js';

  let data = $state(null); // { loose, sources, items, total, hidden }
  let showHidden = $state(false);
  let busy = $state(false);
  let preview = $state(null);
  let editing = $state(null); // a source

  async function load(more = false) {
    try {
      const r = await api.inbox({ hidden: showHidden ? 1 : '', offset: more ? data.items.length : 0 });
      data = more ? { ...r, items: [...data.items, ...r.items] } : r;
    } catch (e) {
      showToast(e.message);
    }
  }
  $effect(() => { store.version; showHidden; if (isAdmin()) load(); });

  /** Answers whether it worked, for a dialog that should stay open if not. */
  async function run(action, done) {
    busy = true;
    try {
      const r = await action();
      if (done) showToast(done(r));
      libraryChanged();
      return true;
    } catch (e) {
      showToast(e.message);
      return false;
    } finally {
      busy = false;
    }
  }

  const videos = (n) => plural(n, 'video');
  const decide = (v, decision) => run(() => api.decide({ ids: [v.id], decision }));
  const decideAll = (decision) => {
    if (decision === 'hidden' && !confirm(`Hide all ${videos(data.total)}? You can put them back later.`)) return;
    run(() => api.decide({ all: true, decision }), (r) => `${decision === 'published' ? 'Published' : 'Hid'} ${videos(r.videos)}`);
  };
  const importVideo = (v) => run(() => api.importVideo(v.id), () => `Copied "${v.title}" into the library`);
  const split = (f) => run(() => api.splitFolder(f.path), (r) => `Added ${videos(r.videos)}`);
  const saveSource = (s, settings) => run(() => api.setSource(s.name, settings), () => `Saved. ${s.name} was scanned again.`);

  // What's still to do for subtitles, titles and faces; counts of a service that isn't set up are 0.
  const counts = $derived(live.inbox);
  const making = (kind) => live.tasks?.runs.some((r) => r.kind === kind);

  const where = (path) => (path === '.' ? 'The library folder itself' : path);

  function describe(s) {
    const parts = [s.auto ? 'Shows new videos right away' : 'New videos wait here', `${videos(s.shown)} in the library`];
    if (s.minSeconds) parts.push(`skips under ${duration(s.minSeconds)}`);
    if (s.folders?.length) parts.push(`only ${s.folders.join(', ')}`);
    return parts.join(' · ');
  }
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can see the inbox" />
{:else if data}
  <Page title="Inbox">
    {#if data.total || showHidden}
      <section>
        <header>
          <div>
            <h2>{showHidden ? 'Hidden videos' : 'New from your sources'}</h2>
            <p>{showHidden ? 'Videos you hid. Put one back to review it again.' : 'Publish what belongs in the family feed. Import also copies the file into your library, so it is archived with the rest.'}</p>
          </div>
          {#if !showHidden && data.total > 1}
            <div class="bulk">
              <Button disabled={busy} onclick={() => decideAll('hidden')}>Hide all</Button>
              <Button variant="filled" disabled={busy} onclick={() => decideAll('published')}>Publish all {data.total}</Button>
            </div>
          {/if}
        </header>
        {#if data.items.length}
          <div class="grid">
            {#each data.items as v (v.id)}
              <InboxCard video={v} hidden={showHidden} {busy} onpreview={(x) => (preview = x)} ondecide={decide} onimport={importVideo} />
            {/each}
          </div>
          {#if data.items.length < data.total}<Button variant="ghost" onclick={() => load(true)}>Show more</Button>{/if}
        {:else}
          <p class="muted">No hidden videos.</p>
        {/if}
      </section>
    {:else if !data.loose.length && !counts?.suggestions && !counts?.duplicates}
      <EmptyState icon="inbox" title="Nothing waiting">New videos from your sources show up here.</EmptyState>
    {/if}
    {#if data.hidden || showHidden}
      <Button variant="ghost" size="sm" onclick={() => (showHidden = !showHidden)}>
        {showHidden ? 'Back to new videos' : `Show ${videos(data.hidden)} you hid`}
      </Button>
    {/if}

    {#if data.loose.length}
      <section>
        <header>
          <div>
            <h2>Folders with several videos</h2>
            <p>MiTube shows one video per folder. Splitting gives each video its own folder, named after the day it was
              filmed, inside the same folder, so nothing else moves. Files stay exactly as they are.</p>
          </div>
        </header>
        <ul class="rows">
          {#each data.loose as f (f.path)}
            <ListRow icon="folder">
              {#snippet title()}{where(f.path)}{/snippet}
              {#snippet meta()}{videos(f.videos)}, not shown yet{/snippet}
              <Button variant="filled" disabled={busy} onclick={() => split(f)}>Split into {videos(f.videos)}</Button>
            </ListRow>
          {/each}
        </ul>
      </section>
    {/if}

    <SuggestionReview />
    <DuplicatesReview onpreview={(v) => (preview = v)} />

    {#snippet toTasks(kind, todo)}
      {#if making(kind)}They're being done now: <a href={tasksUrl()}>see the Tasks page</a>.{:else}<a href={tasksUrl(kind)}>{todo} on the Tasks page</a>.{/if}
    {/snippet}

    {#if counts?.noSubtitles}
      <section>
        <header>
          <div>
            <h2>Subtitles</h2>
            <p>{videos(counts.noSubtitles)} with sound {counts.noSubtitles === 1 ? 'has' : 'have'} no subtitles yet. Subtitles make
              what's said searchable. {@render toTasks('subtitles.make', 'Make them')}</p>
          </div>
        </header>
      </section>
    {/if}

    {#if counts?.unwritten}
      <section>
        <header>
          <div>
            <h2>Titles and descriptions</h2>
            <p>{videos(counts.unwritten)} {counts.unwritten === 1 ? 'has' : 'have'} a title MiTube made up from a file name or the
              date, or no description. An AI model can write them. {@render toTasks('titles.untitled', 'Write them')}</p>
          </div>
        </header>
      </section>
    {/if}

    {#if counts?.unnamedFaces}
      <section>
        <header>
          <div>
            <h2>Faces</h2>
            <p>{plural(counts.unnamedFaces, 'face')} found {counts.unnamedFaces === 1 ? 'has' : 'have'} no name yet. Name each
              person once and MiTube finds them in the other videos.</p>
          </div>
          <Button variant="filled" href="/faces">Name faces</Button>
        </header>
      </section>
    {/if}

    <section>
      <header>
        <div>
          <h2>Sources</h2>
          <p>Folders MiTube reads but never changes: a NAS share, a USB disk, your editor's export folder. To add one,
            mount it inside the sources folder (in Docker: <code>-v /mnt/nas/videos:/sources/Old&nbsp;NAS:ro</code>)
            and <a href={tasksUrl()}>look for new files</a> on the Tasks page.</p>
        </div>
      </header>
      {#if data.sources.length}
        <ul class="rows">
          {#each data.sources as s (s.name)}
            <ListRow icon="folder">
              {#snippet title()}{s.name}{/snippet}
              {#snippet meta()}{describe(s)}{/snippet}
              {#if s.missing}<Badge tone="bad">Not found</Badge>{:else if s.waiting}<Badge tone="warn">{s.waiting} waiting</Badge>{/if}
              <Button variant="ghost" icon="edit" label="Settings for {s.name}" onclick={() => (editing = s)} />
            </ListRow>
          {/each}
        </ul>
      {:else}
        <p class="muted">No sources yet.</p>
      {/if}
    </section>
  </Page>

  <Dialog open={!!preview} title={preview?.title} onclose={() => (preview = null)}>
    {#if preview}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video src={inboxVideoSrc(preview.id)} controls autoplay playsinline></video>
      <p class="muted">{preview.path}</p>
    {/if}
    {#snippet actions()}
      <Button onclick={() => { decide(preview, 'hidden'); preview = null; }}>Hide</Button>
      <Button variant="filled" onclick={() => { decide(preview, 'published'); preview = null; }}>Publish</Button>
    {/snippet}
  </Dialog>
  {#if editing}
    {@const s = editing}
    <SourceDialog source={s} onclose={() => (editing = null)} onsave={(settings) => saveSource(s, settings)} />
  {/if}
{/if}

<style>
  section { display: flex; flex-direction: column; gap: var(--sp-4); }
  header { display: flex; justify-content: space-between; align-items: flex-end; gap: var(--sp-4); }
  h2 { font-size: var(--fs-lg); }
  header p { color: var(--text-2); margin-top: var(--sp-1); max-width: 720px; }
  header p a { color: var(--focus); font-weight: var(--fw-medium); }
  header p a:hover { text-decoration: underline; }
  .bulk { display: flex; gap: var(--sp-2); flex: none; }
  .grid { display: grid; gap: var(--sp-5) var(--sp-4); grid-template-columns: repeat(auto-fill, minmax(min(100%, 220px), 1fr)); }
  .muted { color: var(--text-2); font-size: var(--fs-sm); }
  video { width: 100%; border-radius: var(--r-sm); background: #000; }
  @media (max-width: 655px) { header { flex-direction: column; align-items: stretch; } }
</style>
