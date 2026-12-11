<!--
  One group of faces to name at once. Everything starts ticked: untick the
  faces that aren't them, type or confirm the name, press Enter.
  ondone(undo): after any decision, to move on; undo is { message, run }, and
  run's promise fails with what went wrong.
  last: the decision before this group, to undo here: a modal dialog keeps
  the toast behind it out of reach.
-->
<script>
  import { untrack } from 'svelte';
  import Dialog from '../ui/Dialog.svelte';
  import Button from '../ui/Button.svelte';
  import TextField from '../ui/TextField.svelte';
  import FaceTile from '../ui/FaceTile.svelte';
  import { api } from '../lib/api.js';
  import { faceKey as key, faceUrl, watchAtUrl } from '../lib/router.svelte.js';
  import { store, libraryChanged } from '../lib/store.svelte.js';
  import { plural, fullDate } from '../lib/format.js';

  let { group, title, last, onclose, onskip, ondone } = $props();
  let undone = $state(false);

  // The dialog is made for one group, and made again for the next.
  let name = $state(untrack(() => group.person || group.guess || ''));
  let choice = $state(''); // the name as Enter would take it: the highlighted suggestion, if any
  const who = $derived((choice || name).trim());
  let out = $state(new Set());
  let busy = $state(false);
  let error = $state(''); // said here: a toast would be behind the dialog
  // Faces like them from before their birthday: hidden, and unticked when shown.
  const early = $derived(group.early ?? []);
  let showEarly = $state(false);
  let earlyIn = $state(new Set());
  const chosen = $derived([
    ...group.faces.filter((f) => !out.has(key(f))),
    ...(showEarly ? early.filter((f) => earlyIn.has(key(f))) : []),
  ]);
  const left = $derived(group.faces.filter((f) => out.has(key(f))));
  const shown = $derived(group.faces.length + (showEarly ? early.length : 0));
  const names = $derived(store.people.map((p) => p.name));

  function toggle(f) {
    const next = new Set(out);
    next.has(key(f)) ? next.delete(key(f)) : next.add(key(f));
    out = next;
  }
  const all = (on) => (out = on ? new Set() : new Set(group.faces.map(key)));
  function toggleEarly(f) {
    const next = new Set(earlyIn);
    next.has(key(f)) ? next.delete(key(f)) : next.add(key(f));
    earlyIn = next;
  }

  const ref = ({ video, n, scan }) => ({ video, n, scan });

  // Each step answers with the faces' states before it: Undo restores them.
  async function act(steps, message) {
    busy = true;
    error = '';
    try {
      const before = [];
      for (const step of steps) before.push(...(await step()).before);
      libraryChanged();
      ondone({ message, run: () => api.restoreFaces(before).then(libraryChanged) });
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save(e) {
    e?.preventDefault();
    if (!who || !chosen.length || busy) return;
    // Unticked faces were offered as this person: they aren't, so stop asking.
    const rejected = group.person && who.toLowerCase() === group.person.toLowerCase() ? left : [];
    act([
      () => api.decideFaces('name', chosen.map(ref), who),
      ...(rejected.length ? [() => api.decideFaces('not', rejected.map(ref), group.person)] : []),
    ], `${plural(chosen.length, 'face')} named ${who}`);
  }

  async function undoLast() {
    undone = true;
    error = '';
    try {
      await last.run();
    } catch (e) {
      undone = false;
      error = e.message;
    }
  }

  const ignore = () => act([() => api.decideFaces('ignore', chosen.map(ref))], `${plural(chosen.length, 'face')} hidden`);

  const year = (d) => d?.slice(0, 4) ?? '';
</script>

<Dialog open size="wide" title={title ?? (group.person ? `Is this ${group.person}?` : 'Who’s this?')} {onclose}>
  {#if last && !undone}
    <p class="last">{last.message}. <button type="button" onclick={undoLast}>Undo</button></p>
  {/if}
  <form class="name" onsubmit={save}>
    <TextField label="Name" bind:value={name} bind:choice suggestions={names} autofocus placeholder="Type a name"
      hint={group.guess && !group.person ? `Most of these videos are tagged ${group.guess}.` : ''} />
  </form>

  {#if group.faces.length > 1}<div class="bar">
    <span>{chosen.length} of {plural(shown, 'video')} ticked. Click any face that isn’t them.</span>
    <Button variant="ghost" size="sm" onclick={() => all(left.length > 0)}>{left.length ? 'Tick all' : 'Untick all'}</Button>
  </div>{/if}

  <!-- In the grid, Space ticks a face and Enter saves, as in the name field. -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="grid" onkeydown={(e) => { if (e.key === 'Enter' && !e.target.closest('a')) { e.preventDefault(); save(); } }}>
    {#each group.faces as f (key(f))}
      <FaceTile src={faceUrl(f)} selected={!out.has(key(f))} onclick={() => toggle(f)}
        caption={year(f.date)} title={[f.title, f.date && fullDate(f.date)].filter(Boolean).join(" · ")} href={watchAtUrl(f.video, f.at)} />
    {/each}
  </div>

  {#if early.length}
    <div class="bar">
      <span>{showEarly ? `Filmed before ${group.person}’s birthday, so not suggested. Tick any that are them.` : ''}</span>
      <Button variant="ghost" size="sm" onclick={() => (showEarly = !showEarly)}>
        {showEarly ? 'Hide' : 'Show'} {plural(early.length, 'face')} from before {group.person}’s birthday
      </Button>
    </div>
    {#if showEarly}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="grid" onkeydown={(e) => { if (e.key === 'Enter' && !e.target.closest('a')) { e.preventDefault(); save(); } }}>
        {#each early as f (key(f))}
          <FaceTile src={faceUrl(f)} selected={earlyIn.has(key(f))} onclick={() => toggleEarly(f)}
            caption={year(f.date)} title={[f.title, f.date && fullDate(f.date)].filter(Boolean).join(" · ")} href={watchAtUrl(f.video, f.at)} />
        {/each}
      </div>
    {/if}
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#snippet actions()}
    <div class="left">
      <Button variant="ghost" disabled={busy || !chosen.length} onclick={ignore}
        title="Strangers, or things that aren't faces">{group.faces.length === 1 ? 'Hide' : `Hide ${chosen.length === group.faces.length ? 'all' : plural(chosen.length, 'face')}`}</Button>
    </div>
    {#if onskip}<Button variant="ghost" disabled={busy} onclick={onskip}>Skip</Button>{/if}
    <Button variant="filled" disabled={busy || !who || !chosen.length} onclick={save}>
      {busy ? 'Saving…' : who ? `This is ${who}` : 'Type a name'}
    </Button>
  {/snippet}
</Dialog>

<style>
  .name { max-width: 420px; }
  .last { margin-top: calc(var(--sp-2) * -1); color: var(--text-2); font-size: var(--fs-sm); }
  .last button { padding: 0; border: 0; background: none; color: var(--focus); font: inherit; font-weight: var(--fw-medium); cursor: pointer; }
  .bar { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); color: var(--text-2); font-size: var(--fs-sm); }
  .grid {
    display: grid; gap: var(--sp-3); grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
    max-height: 52dvh; overflow-y: auto; padding: 4px; margin: -4px;
  }
  .left { margin-right: auto; }
  .error { color: var(--brand); font-size: var(--fs-sm); }
</style>
