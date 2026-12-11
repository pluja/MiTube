<script>
  import { untrack } from 'svelte';
  import Page from '../ui/Page.svelte';
  import Button from '../ui/Button.svelte';
  import EmptyState from '../ui/EmptyState.svelte';
  import ListRow from '../ui/ListRow.svelte';
  import RunRow from '../parts/RunRow.svelte';
  import QueueRow from '../parts/QueueRow.svelte';
  import HistoryRow from '../parts/HistoryRow.svelte';
  import TaskDialog from '../parts/TaskDialog.svelte';
  import TaskSettings from '../parts/TaskSettings.svelte';
  import { api } from '../lib/api.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { navigate, query } from '../lib/router.svelte.js';
  import { showToast, showError } from '../lib/toast.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';
  import { busyQueues, groupCatalog, outcome, startsAtOnce } from '../lib/tasks.js';

  let overview = $state(null); // { catalog, runs, queues, paused, history, settings }
  let loadError = $state(''); // the first load's: once there's a page, a toast says it
  let starting = $state(null); // the kind whose form is open

  // Runs and queues change all the time: the live stream has them as they are now.
  const now = $derived(live.tasks ?? overview);
  const queues = $derived(now ? busyQueues(now.queues) : []);
  const groups = $derived(overview ? groupCatalog(overview.catalog) : []);
  const quiet = $derived(overview?.settings.quietHours);
  const groupIcons = { Library: 'library', Faces: 'person', Subtitles: 'captions', Titles: 'edit', Search: 'search' };
  const kindOf = (run) => overview.catalog.find((k) => k.id === run.kind);

  // The overview fetched, shown unless a later ask overtook it; null if it failed.
  let asked = 0;
  async function load() {
    const mine = ++asked;
    try {
      const answer = await api.tasks();
      if (mine === asked) [overview, loadError] = [answer, ''];
      return answer;
    } catch (e) {
      if (mine !== asked) return null;
      if (overview) showError(e.message);
      else loadError = e.message;
      return null;
    }
  }
  $effect(() => { if (isAdmin()) load(); });

  // A finished run moves to the history, which the stream doesn't carry:
  // once a run known to be unfinished is gone from the stream, fetch again.
  const unfinished = new Set();
  function noticeFinished() {
    const running = new Set((live.tasks?.runs ?? []).map((r) => r.id));
    for (const id of running) unfinished.add(id);
    const gone = [...unfinished].filter((id) => !running.has(id));
    if (gone.length) tellFinished(gone);
  }
  $effect(() => { live.tasks; untrack(noticeFinished); });
  async function tellFinished(ids) {
    for (const id of ids) unfinished.delete(id); // told once, however often the stream ticks before the answer
    const answer = await load();
    if (!answer) return;
    // One the stream hasn't shown yet is still unfinished: keep watching for it.
    for (const id of ids) if (answer.runs.some((r) => r.id === id)) unfinished.add(id);
    const runs = answer.history.filter((r) => ids.includes(r.id));
    if (runs.length === 1) showToast(`${runs[0].title}: ${outcome(runs[0]).text}`);
    else if (runs.length) showToast(`${runs.length} tasks finished`);
  }

  // /tasks?start=<kind> opens that task's form.
  $effect(() => {
    const wanted = query().get('start');
    if (!wanted || !overview) return;
    untrack(() => {
      const kind = overview.catalog.find((k) => k.id === wanted);
      if (kind?.available && !startsAtOnce(kind)) starting = kind;
      navigate('/tasks', { replace: true });
    });
  });

  async function start(kind) {
    if (!startsAtOnce(kind)) {
      starting = kind;
      return;
    }
    try {
      started(await api.startTask({ kind: kind.id }));
    } catch (e) {
      showError(e.message);
    }
  }
  function started(run) {
    showToast(`Started: ${run.title}`);
    watchFor(run);
  }

  // A quick run may be over before the stream ever shows it running.
  function watchFor(run) {
    unfinished.add(run.id);
    noticeFinished();
  }

  async function controlRun(run, action) {
    const question = { title: `Cancel "${run.title}"?`, message: "What's done stays done.", confirmLabel: 'Cancel the task', cancelLabel: 'Keep it', danger: true };
    if (action === 'cancel' && !(await confirmDialog(question))) return;
    try {
      await api.controlRun(run.id, action);
    } catch (e) {
      showError(e.message);
      return;
    }
    watchFor(run);
    if (action === 'retry') load(); // it leaves the history
  }

  // These answer with runs and queues as they are now.
  async function update(call) {
    try {
      live.tasks = await call();
    } catch (e) {
      showError(e.message);
    }
  }
  async function controlQueue(queue, action) {
    const question = { title: `Take the ${queue.waiting} waiting out of "${queue.title}"?`, message: 'Tasks waiting there are cancelled.',
      confirmLabel: 'Take them out', cancelLabel: 'Keep them', danger: true };
    if (action === 'cancel' && !(await confirmDialog(question))) return;
    update(() => api.controlQueue(queue.name, action));
  }
  const pauseAll = () => update(api.pauseAllTasks);
  const resumeAll = () => update(api.resumeAllTasks);

  async function saveSettings(settings) {
    overview.settings = await api.setTaskSettings(settings);
    showToast('Settings saved');
  }
</script>

{#if !isAdmin()}
  <EmptyState icon="lock" title="Only admins can see tasks" />
{:else if loadError}
  <EmptyState icon="warning" title="Couldn't load the tasks">{loadError} <Button onclick={load}>Try again</Button></EmptyState>
{:else if overview}
  <Page title="Tasks" width="narrow">
    {#snippet subtitle()}<p class="lead">What MiTube is doing in the background, and work you can start for many videos at once.</p>{/snippet}

    <section>
      <header>
        <div>
          <h2>Running now</h2>
          <p>{now.paused ? "Everything is paused: what's being worked on finishes, and nothing new starts." : 'Tasks you started, and the queues all background work waits in.'}
            {#if quiet}Tasks only run between {quiet.from} and {quiet.to} (quiet hours).{/if}</p>
        </div>
        {#if now.paused}
          <Button variant="filled" icon="play" onclick={resumeAll}>Resume all</Button>
        {:else}
          <Button icon="pause" onclick={pauseAll}>Pause all</Button>
        {/if}
      </header>
      {#if now.runs.length}
        <ul class="rows">
          {#each now.runs as run (run.id)}<RunRow {run} oncontrol={controlRun} />{/each}
        </ul>
      {/if}
      {#if queues.length}
        <h3>Queues</h3>
        <ul class="rows">
          {#each queues as queue (queue.name)}<QueueRow {queue} oncontrol={controlQueue} />{/each}
        </ul>
      {/if}
      {#if !now.runs.length && !queues.length}<p class="muted">Nothing is running.</p>{/if}
    </section>

    <section>
      <header>
        <div>
          <h2>Start a task</h2>
          <p>Each video is done once, in the background, and you can pause or cancel at any time.</p>
        </div>
      </header>
      {#each groups as g (g.group)}
        <h3>{g.group}</h3>
        <ul class="rows">
          {#each g.kinds as kind (kind.id)}
            <ListRow icon={groupIcons[g.group] ?? 'settings'} dim={!kind.available}>
              {#snippet title()}{kind.title}{/snippet}
              {#snippet meta()}{kind.description}{#if !kind.available}<span class="why">{kind.unavailable}</span>{/if}{/snippet}
              <Button disabled={!kind.available} onclick={() => start(kind)}>{startsAtOnce(kind) ? 'Start' : 'Start…'}</Button>
            </ListRow>
          {/each}
        </ul>
      {/each}
    </section>

    <section>
      <header>
        <div>
          <h2>History</h2>
          <p>The last 100 tasks that finished, newest first.</p>
        </div>
      </header>
      {#if overview.history.length}
        <ul class="rows">
          {#each overview.history as run (run.id)}<HistoryRow {run} kind={kindOf(run)} onretry={(r) => controlRun(r, 'retry')} />{/each}
        </ul>
      {:else}
        <p class="muted">No task has finished yet.</p>
      {/if}
    </section>

    <section>
      <header>
        <div>
          <h2>Settings</h2>
          <p>Heavy jobs keep the processor busy: web copies, seek previews, finding faces and getting the sound
            ready for subtitles. More at once finish sooner, but slow down everything else on the server.</p>
        </div>
      </header>
      {#key JSON.stringify(overview.settings)}<TaskSettings settings={overview.settings} onsave={saveSettings} />{/key}
    </section>
  </Page>

  {#if starting}
    {#key starting.id}<TaskDialog kind={starting} onclose={() => (starting = null)} onstarted={started} />{/key}
  {/if}
{/if}

<style>
  .lead { color: var(--text-2); margin-top: var(--sp-1); }
  section { display: flex; flex-direction: column; gap: var(--sp-3); padding-top: var(--sp-5); border-top: 1px solid var(--border); }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--sp-4); margin-bottom: var(--sp-1); }
  h2 { font-size: var(--fs-lg); }
  h3 { font-size: var(--fs-md); margin-top: var(--sp-3); }
  header p { color: var(--text-2); margin-top: var(--sp-1); }
  .muted { color: var(--text-2); font-size: var(--fs-sm); }
  .why { display: block; color: var(--text); }
  @media (max-width: 655px) {
    header { flex-direction: column; }
  }
</style>
