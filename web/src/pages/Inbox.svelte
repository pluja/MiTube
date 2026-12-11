<script>
  import { untrack } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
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
  import { showToast, showUndo, showError } from '../lib/toast.svelte.js';
  import { appendUnseen } from '../lib/fetching.js';
  import { decidedText, inBatches } from '../lib/inbox.js';
  import { duration, plural } from '../lib/format.js';

  const pageSize = 60;
  const mostAtOnce = 1000; // the most the server sends at once
  let data = $state(null); // { loose, sources, items, total, hidden }
  let loadError = $state('');
  let showHidden = $state(false);
  let listedHidden = null; // which list data.items holds: another starts again at its first page
  const working = new SvelteSet(); // ids and folder paths being worked on: only theirs wait
  let decidingAll = $state(false);
  let editing = $state(null); // a source

  // The list from offset, unless a later ask or a change made here overtook it (then null).
  let asked = 0;
  async function fetchList(offset, limit) {
    const mine = ++asked;
    try {
      const r = await api.inbox({ hidden: showHidden ? 1 : '', offset, limit });
      return mine === asked ? r : null;
    } catch (e) {
      if (mine === asked) throw e;
      return null;
    }
  }

  // As many as are shown, so the list stays where it is while you work down it.
  async function refresh() {
    const hidden = showHidden;
    const limit = data && listedHidden === hidden ? Math.min(Math.max(pageSize, data.items.length), mostAtOnce) : pageSize;
    try {
      const r = await fetchList(0, limit);
      if (!r) return;
      data = r;
      listedHidden = hidden;
      loadError = '';
    } catch (e) {
      if (data) showError(e.message);
      else loadError = e.message;
    }
  }
  $effect(() => { store.version; showHidden; if (isAdmin()) untrack(refresh); });

  async function showMore() {
    try {
      const r = await fetchList(data.items.length, pageSize);
      if (r) data = { ...r, items: appendUnseen(data.items, r.items) };
    } catch (e) {
      showError(e.message);
    }
  }

  // After a change made here: what was asked before it is out of date.
  function changed() {
    asked++;
    libraryChanged();
  }

  async function workOn(key, action) {
    working.add(key);
    try {
      return await action();
    } finally {
      working.delete(key);
    }
  }

  // Answers where the first of them was, to put it back there.
  function takeOut(ids) {
    const at = data.items.findIndex((v) => ids.includes(v.id));
    const left = data.items.filter((v) => !ids.includes(v.id));
    data.total -= data.items.length - left.length;
    data.items = left;
    return at;
  }

  function putBack(v, at) {
    if (at < 0 || data.items.some((x) => x.id === v.id)) return;
    data.items.splice(Math.min(at, data.items.length), 0, v);
    data.total++;
  }

  const videos = (n) => plural(n, 'video');

  /** Takes the video off the list once decided; answers the undo, { message, run }. */
  async function decide(v, decision) {
    const before = v.decision ?? '';
    await workOn(v.id, () => api.decide({ ids: [v.id], decision }));
    const at = takeOut([v.id]);
    changed();
    return {
      message: decidedText(decision, { title: v.title }),
      run: async () => {
        await api.decide({ ids: [v.id], decision: before });
        if (showHidden === (before === 'hidden')) putBack(v, at);
        changed();
        showToast(decidedText(before, { title: v.title }));
      },
    };
  }
  const decideOnCard = (v, decision) => decide(v, decision).then((undo) => showUndo(undo.message, undo.run), (e) => showError(e.message));

  async function decideAll(decision) {
    decidingAll = true;
    try {
      const { ids, videos: count } = await api.decide({ all: true, decision });
      data.items = [];
      data.total = 0;
      changed();
      showUndo(decidedText(decision, { count }), async () => {
        try {
          await inBatches(ids, (some) => api.decide({ ids: some, decision: '' }));
        } finally {
          changed(); // some may be back even if a later part failed
        }
        showToast(decidedText('', { count }));
      });
    } catch (e) {
      showError(e.message);
    } finally {
      decidingAll = false;
    }
  }

  async function importVideo(v) {
    try {
      await workOn(v.id, () => api.importVideo(v.id));
      takeOut([v.id]);
      changed();
      showToast(`Copied "${v.title}" into the library`);
    } catch (e) {
      showError(e.message);
    }
  }

  async function split(f) {
    try {
      const r = await workOn(f.path, () => api.splitFolder(f.path));
      changed();
      showToast(`Added ${videos(r.videos)}`);
    } catch (e) {
      showError(e.message);
    }
  }

  async function saveSource(s, settings) {
    await api.setSource(s.name, settings);
    showToast(`Saved. ${s.name} was scanned again.`);
    changed();
  }

  // A video, played to decide about it, and the next in the list after it.
  // The last decision made there is undone there: a toast would be behind it.
  let preview = $state(null);
  let previewUndo = $state(null); // { message, run, video }
  let previewError = $state('');
  const previewNext = $derived.by(() => {
    const at = preview ? data.items.findIndex((v) => v.id === preview.id) : -1;
    return at < 0 ? null : (data.items[at + 1] ?? null);
  });
  const previewBusy = $derived(!!preview && working.has(preview.id));

  function openPreview(v) {
    preview = v;
    previewUndo = null;
    previewError = '';
  }

  function moveOn(next) {
    preview = next;
    previewError = '';
  }

  // Closed, or on to another video, while the server answered: the answer
  // goes to a toast, and the preview stays as the user left it.
  const isStillOn = (v) => preview === v;

  async function decideInPreview(decision) {
    const [v, next] = [preview, previewNext];
    previewError = '';
    try {
      const undo = await decide(v, decision);
      if (!isStillOn(v)) {
        showUndo(undo.message, undo.run);
        return;
      }
      previewUndo = { ...undo, video: v };
      moveOn(next); // none left closes it
    } catch (e) {
      if (isStillOn(v)) previewError = e.message;
      else showError(e.message);
    }
  }

  async function undoInPreview() {
    const { run, video } = previewUndo;
    const shown = preview;
    previewUndo = null;
    try {
      await run();
      if (isStillOn(shown)) moveOn(video);
    } catch (e) {
      if (isStillOn(shown)) previewError = e.message;
      else showError(e.message);
    }
  }

  function closePreview() {
    if (previewUndo) showUndo(previewUndo.message, previewUndo.run);
    preview = previewUndo = null;
    previewError = '';
  }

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
{:else if loadError}
  <EmptyState icon="warning" title="Couldn't load the Inbox">{loadError} <Button onclick={refresh}>Try again</Button></EmptyState>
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
              <Button disabled={decidingAll} onclick={() => decideAll('hidden')}>Hide all</Button>
              <Button variant="filled" disabled={decidingAll} onclick={() => decideAll('published')}>Publish all {data.total}</Button>
            </div>
          {/if}
        </header>
        {#if data.items.length}
          <div class="grid">
            {#each data.items as v (v.id)}
              <InboxCard video={v} hidden={showHidden} busy={decidingAll || working.has(v.id)} onpreview={openPreview} ondecide={decideOnCard} onimport={importVideo} />
            {/each}
          </div>
          {#if data.items.length < data.total}<Button variant="ghost" onclick={showMore}>Show more</Button>{/if}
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
              <Button variant="filled" disabled={working.has(f.path)} onclick={() => split(f)}>Split into {videos(f.videos)}</Button>
            </ListRow>
          {/each}
        </ul>
      </section>
    {/if}

    <SuggestionReview />
    <DuplicatesReview onpreview={openPreview} />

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

  <Dialog open={!!preview} size="wide" title={preview?.title} onclose={closePreview}>
    {#if preview}
      {#if previewUndo}
        <p class="last">{previewUndo.message}. <button type="button" onclick={undoInPreview}>Undo</button></p>
      {/if}
      <!-- svelte-ignore a11y_media_has_caption -->
      <video src={inboxVideoSrc(preview.id)} controls autoplay playsinline></video>
      <p class="muted">{preview.path}</p>
      {#if previewError}<p class="error" role="alert">{previewError}</p>{/if}
    {/if}
    {#snippet actions()}
      {#if preview}
        {#if previewNext}<Button variant="ghost" disabled={previewBusy} onclick={() => moveOn(previewNext)}>Skip</Button>{/if}
        {#if preview.decision === 'hidden'}
          <Button variant="filled" disabled={previewBusy} onclick={() => decideInPreview('')}>{previewNext ? 'Put back & next' : 'Put back'}</Button>
        {:else}
          <Button disabled={previewBusy} onclick={() => decideInPreview('hidden')}>{previewNext ? 'Hide & next' : 'Hide'}</Button>
          <Button variant="filled" disabled={previewBusy} onclick={() => decideInPreview('published')}>{previewNext ? 'Publish & next' : 'Publish'}</Button>
        {/if}
      {/if}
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
  video { width: 100%; max-height: 60dvh; border-radius: var(--r-sm); background: #000; }
  .last { color: var(--text-2); font-size: var(--fs-sm); }
  .last button { padding: 0; border: 0; background: none; color: var(--focus); font: inherit; font-weight: var(--fw-medium); cursor: pointer; }
  .error { color: var(--brand); font-size: var(--fs-sm); }
  @media (max-width: 655px) { header { flex-direction: column; align-items: stretch; } }
</style>
