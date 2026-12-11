<script>
  import { untrack } from 'svelte';
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import ProgressBar from '../ui/ProgressBar.svelte';
  import FaceReview from '../parts/FaceReview.svelte';
  import { api } from '../lib/api.js';
  import { faceKey, faceUrl, tasksUrl } from '../lib/router.svelte.js';
  import { plural } from '../lib/format.js';
  import { showUndo, showError } from '../lib/toast.svelte.js';
  import { isAdmin, session } from '../lib/session.svelte.js';
  import { store } from '../lib/store.svelte.js';
  import { live } from '../lib/live.svelte.js';

  let status = $state(null); // { videos, scanned, pending, faces, named }
  let review = $state(null); // { groups, more }
  let open = $state(null); // the group being named
  let skipped = $state(new Set()); // keys of groups put off for now
  let last = $state(null); // the latest decision, to undo

  let loadError = $state(''); // the first load's: once there's a page, a toast says it
  function failed(e) {
    if (status && review) showError(e.message);
    else loadError = e.message;
  }
  const loadStatus = () => api.faces().then((r) => (status = r), failed);
  const loadReview = () => api.faceReview().then((r) => (review = r), failed);
  function retry() {
    loadError = '';
    loadStatus();
    loadReview();
  }
  $effect(() => { store.version; if (isAdmin() && session.features.faces) { loadStatus(); loadReview(); } });
  // Each video the scan finishes may bring new faces; the list refreshes only between groups.
  const scanQueue = $derived(live.tasks?.queues.find((q) => q.name === 'faces'));
  const scanStep = $derived(scanQueue && `${scanQueue.working?.id}/${scanQueue.waiting}`);
  $effect(() => { if (scanStep) untrack(() => { loadStatus(); if (!open) loadReview(); }); });

  const groups = $derived(review?.groups ?? []);
  const likes = $derived(groups.filter((g) => g.person));
  const recurring = $derived(groups.filter((g) => !g.person && g.videos > 1));
  const once = $derived(groups.filter((g) => !g.person && g.videos === 1));
  let allOnce = $state(false);

  async function next(undo) {
    last = undo;
    await loadReview();
    loadStatus();
    open = groups.find((g) => !skipped.has(g.key)) ?? null;
    if (!open) showUndo(undo.message, undo.run);
  }
  function skip() {
    skipped = new Set([...skipped, open.key]);
    open = groups.find((g) => !skipped.has(g.key)) ?? null;
  }
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can name faces" />
{:else if !session.features.faces}
  <Page title="Faces" width="narrow">
    <EmptyState icon="person" title="Face recognition isn't set up">
      <p>MiTube can find the people in every video and learn who's who, with Immich's machine-learning
        service, on your own server. Set <code>MITUBE_FACES_ENDPOINT</code> to an Immich install's
        <code>immich-machine-learning</code> (port 3003), or run one next to MiTube. See the README.</p>
    </EmptyState>
  </Page>
{:else if loadError}
  <EmptyState icon="warning" title="Couldn't load the faces">{loadError} <Button onclick={retry}>Try again</Button></EmptyState>
{:else}
  <Page title="Faces" width="wide">
    {#snippet subtitle()}
      {#if status}
        <p class="lead">
          {#if status.pending}Looking for faces: {status.scanned} of {plural(status.videos, 'video')} done.
          {:else}{status.scanned} of {plural(status.videos, 'video')} scanned.{/if}
          {plural(status.faces, 'face')} found, {status.named} named. Frames are read by <b>{session.features.facesHost}</b>.
        </p>
      {/if}
    {/snippet}
    {#snippet actions()}
      {#if groups.length}<Button variant="filled" onclick={() => (open = groups.find((g) => !skipped.has(g.key)) ?? groups[0])}>Start naming</Button>{/if}
    {/snippet}

    {#if status?.pending}<ProgressBar value={status.scanned / Math.max(1, status.videos)} label="Videos scanned" />{/if}

    {#if review && !groups.length}
      {#if status?.pending || status?.scanned < status?.videos}
        <EmptyState icon="person" title="Looking for faces…">
          Groups appear here as videos are scanned. It runs in the background: you can close this page.
          {#if !status?.pending}<Button href={tasksUrl('faces.scan')}>Find faces on the Tasks page</Button>{/if}
        </EmptyState>
      {:else}
        <EmptyState icon="check" title="Everyone's named">New videos are scanned as they arrive.</EmptyState>
      {/if}
    {/if}

    {#snippet cards(list)}
      <ul class="cards">
        {#each list as g (g.key)}
          <li>
            <button type="button" class:skipped={skipped.has(g.key)} onclick={() => (open = g)}>
              <span class="faces">
                {#each g.faces.slice(0, 3) as f, i (faceKey(f))}
                  <img src={faceUrl(f)} alt="" loading="lazy" class="f{i}" />
                {/each}
              </span>
              <b>{g.person ? `${g.person}?` : g.guess ? `${g.guess}?` : 'Who’s this?'}</b>
              <span class="meta">{plural(g.videos, 'video')}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/snippet}

    {#if likes.length}
      <section>
        <h2>Is this them?</h2>
        <p class="muted">Faces like someone you've named. Confirm in one go, and untick the odd one out.</p>
        {@render cards(likes)}
      </section>
    {/if}
    {#if recurring.length}
      <section>
        <h2>Who's this?</h2>
        <p class="muted">The same face in different videos, most often seen first. Name each person once; their other videos follow.</p>
        {@render cards(recurring)}
      </section>
    {/if}
    {#if once.length}
      <section>
        <h2>Seen in one video</h2>
        <p class="muted">Often guests and passers-by: name the ones you know, hide the rest, or leave them.</p>
        {@render cards(allOnce ? once : once.slice(0, 12))}
        {#if once.length > 12 && !allOnce}<p><Button onclick={() => (allOnce = true)}>Show all {once.length}</Button></p>{/if}
      </section>
    {/if}
    {#if review?.more}<p class="muted">{plural(review.more, 'more group')} will follow as you name these.</p>{/if}
  </Page>

  {#if open}
    {#key open.key}
      <FaceReview group={open} {last} onclose={() => (open = null)} onskip={skip} ondone={next} />
    {/key}
  {/if}
{/if}

<style>
  .lead { color: var(--text-2); margin-top: var(--sp-1); }
  section { display: flex; flex-direction: column; gap: var(--sp-3); }
  h2 { font-size: var(--fs-lg); }
  .muted { color: var(--text-2); font-size: var(--fs-sm); }
  .cards { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-4); grid-template-columns: repeat(auto-fill, minmax(168px, 1fr)); }
  .cards button {
    display: flex; flex-direction: column; align-items: center; gap: var(--sp-1); width: 100%;
    padding: var(--sp-4) var(--sp-2); border: 0; border-radius: var(--r-md); background: none; cursor: pointer; text-align: center;
  }
  .cards button:hover { background: var(--surface); }
  .cards button.skipped { opacity: 0.5; }
  .faces { position: relative; width: 132px; height: 112px; margin-bottom: var(--sp-2); }
  .faces img { position: absolute; border-radius: 50%; object-fit: cover; border: 3px solid var(--bg); background: var(--surface); }
  .f0 { left: 18px; top: 0; z-index: 3; width: 96px; height: 96px; }
  .f1 { left: 0; top: 40px; z-index: 2; width: 56px; height: 56px; }
  .f2 { right: 0; top: 48px; z-index: 1; width: 48px; height: 48px; }
  b { font-size: var(--fs-md); }
  .meta { color: var(--text-2); font-size: var(--fs-xs); }
</style>
