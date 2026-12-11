<!--
  A video's subtitles, line by line with their times: a line plays the video from there. While it
  plays, the line being said is marked and kept in view, unless the list was scrolled in the last
  few seconds. Searching keeps the lines that say it.
  Admins can fix the words of its lines; their times stay. draft holds the lines being fixed,
  { videoId, version, lines, texts }: bound, so the page keeps them when a change of layout mounts
  this again elsewhere; a draft for another video is left alone. Unsaved fixes ask before the page
  is left or the transcript closed.
  It loads again when the video's subtitles change. onclose: it was closed, by close() too.
  onsaved(video): the fixes were saved, which renamed the subtitles file.
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import { api } from '../lib/api.js';
  import { clock, plural } from '../lib/format.js';
  import { player, seekTo } from '../lib/player.svelte.js';
  import { askBeforeLeaving } from '../lib/router.svelte.js';
  import { isAdmin } from '../lib/session.svelte.js';
  import { confirmDialog } from '../lib/confirm.svelte.js';
  import { showToast, showUndo, showError } from '../lib/toast.svelte.js';
  import { MAX_LINE, changedLines, lineAt, searchLines } from '../lib/transcript.js';

  let { video, onclose, onsaved, draft = $bindable(null) } = $props();

  const LEFT_ALONE_FOR = 4000; // ms after someone scrolls the list before it follows the video again

  let transcript = $state(null); // { subtitles, version, lines: [{ start, end, text }] }
  let error = $state('');
  let query = $state('');
  let list = $state();
  let scrolledAt = 0;
  let saving = $state(false);

  let asked = 0;
  async function load() {
    const mine = ++asked;
    try {
      const t = await api.transcript(video.id);
      if (mine === asked) [transcript, error] = [t, ''];
    } catch (e) {
      if (mine !== asked) return;
      if (transcript) showError(e.message); // the one shown stays
      else error = e.message;
    }
  }
  // Loaded again for other subtitles only, not for each newer copy of the video the page gets
  // (at each step of making a web copy, say).
  const subtitles = $derived(`${video.id}/${video.subtitles}`);
  $effect(() => { subtitles; untrack(load); });

  const fixing = $derived(draft?.videoId === video.id ? draft : null);
  // While fixing, the lines are those the fixes started from, even if the subtitles change meanwhile.
  const lines = $derived(fixing?.lines ?? transcript?.lines ?? []);
  const shown = $derived(searchLines(lines, query));
  const current = $derived(player.video?.id === video.id ? lineAt(lines, player.time) : -1);
  const fixes = $derived(fixing ? changedLines(fixing.lines, fixing.texts) : []);

  // Its rows are the lines in order while nothing is searched for. The list is
  // positioned, so a row's offsetTop counts from its top; scrolling the row
  // into view would scroll the page too.
  $effect(() => {
    const row = current >= 0 && !query ? list?.children[current] : null;
    if (!row || Date.now() - scrolledAt < LEFT_ALONE_FOR) return;
    if (fixing && list.contains(document.activeElement) && document.activeElement.tagName === 'TEXTAREA') return;
    const top = row.offsetTop, bottom = top + row.offsetHeight;
    if (top < list.scrollTop || bottom > list.scrollTop + list.clientHeight) list.scrollTop = top - list.clientHeight / 3;
  });

  // Wheels, fingers, keys and the scroll bar: scrolling the list from here doesn't count.
  $effect(() => {
    if (!list) return;
    const byHand = (e) => { if (e.type !== 'pointerdown' || e.target === list) scrolledAt = Date.now(); };
    const kinds = ['wheel', 'touchmove', 'keydown', 'pointerdown'];
    for (const kind of kinds) list.addEventListener(kind, byHand, { passive: true });
    return () => { for (const kind of kinds) list.removeEventListener(kind, byHand); };
  });

  const startFixing = () => (draft = { videoId: video.id, version: transcript.version, lines: transcript.lines,
    texts: transcript.lines.map((line) => line.text) });

  const confirmDiscard = () => confirmDialog({ title: 'Discard your fixes?', message: "The lines you fixed in the transcript aren't saved yet.",
    confirmLabel: 'Discard', cancelLabel: 'Keep fixing', danger: true });
  $effect(() => askBeforeLeaving(() => !fixes.length || confirmDiscard()));
  $effect(() => {
    if (!fixes.length) return;
    const warn = (e) => e.preventDefault();
    addEventListener('beforeunload', warn);
    return () => removeEventListener('beforeunload', warn);
  });
  function saveByKey(e) {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== 's' || !fixing) return;
    e.preventDefault();
    if (fixes.length && !saving) save();
  }

  function cancel() {
    const discarded = fixing, count = fixes.length;
    draft = null;
    if (count) showUndo('Fixes discarded', () => (draft = discarded));
  }

  export async function close() {
    if (fixes.length && !(await confirmDiscard())) return;
    draft = null;
    onclose();
  }

  async function save() {
    saving = true;
    try {
      const saved = await api.fixTranscript(video.id, fixing.version, fixes);
      asked++; // a transcript still loading is older
      [transcript, error, draft] = [saved.transcript, '', null];
      onsaved(saved.video);
      showToast('Saved');
    } catch (e) {
      showError(e.message);
    }
    saving = false;
  }
</script>

<svelte:window onkeydown={saveByKey} />

<section class="transcript" aria-label="Transcript">
  <header>
    <h2><Icon name="captions" size={20} /> {fixing ? 'Fixing the transcript' : 'Transcript'}</h2>
    <div class="tools">
      {#if transcript && !fixing && isAdmin()}<Button size="sm" variant="ghost" icon="edit" onclick={startFixing}>Edit</Button>{/if}
      <Button size="sm" variant="ghost" icon="close" label="Close the transcript" onclick={close} />
    </div>
  </header>
  {#if !fixing && error}
    <div class="note"><p class="err">{error}</p><Button size="sm" onclick={load}>Try again</Button></div>
  {:else if !transcript && !fixing}
    <p class="note">Loading…</p>
  {:else}
    <label class="find">
      <Icon name="search" size={20} />
      <input type="search" bind:value={query} placeholder="Search the transcript" aria-label="Search the transcript" />
    </label>
    {#if query.trim() && !shown.length}<p class="note">No line says “{query.trim()}”.</p>{/if}
    <ol class="lines" bind:this={list}>
      {#each shown as { line, index, range } (index)}
        <li class:current={index === current} aria-current={index === current ? 'true' : undefined}>
          {#if fixing}
            <div class="fix">
              <button type="button" class="t" title="Play from here" onclick={() => seekTo(line.start)}>{clock(line.start)}</button>
              <textarea bind:value={fixing.texts[index]} rows="1" maxlength={MAX_LINE} placeholder="Taken out when you save"
                readonly={saving} aria-label="The line at {clock(line.start)}"></textarea>
            </div>
          {:else}
            <button type="button" onclick={() => seekTo(line.start)}>
              <span class="t">{clock(line.start)}</span>
              <span class="text">{#if range}{line.text.slice(0, range[0])}<mark>{line.text.slice(...range)}</mark>{line.text.slice(range[1])}{:else}{line.text}{/if}</span>
            </button>
          {/if}
        </li>
      {/each}
    </ol>
    {#if fixing}
      <footer>
        <p>{fixes.length ? `${plural(fixes.length, 'line')} fixed` : 'The times stay as they are.'}</p>
        <Button size="sm" variant="ghost" onclick={cancel} disabled={saving}>Cancel</Button>
        <Button size="sm" variant="filled" onclick={save} disabled={!fixes.length || saving}>{saving ? 'Saving…' : 'Save'}</Button>
      </footer>
    {/if}
  {/if}
</section>

<style>
  .transcript { border: 1px solid var(--border); border-radius: var(--r-md); overflow: hidden; }
  header { display: flex; justify-content: space-between; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2) var(--sp-2) var(--sp-4); background: var(--surface); }
  h2 { display: flex; align-items: center; gap: var(--sp-2); font-size: var(--fs-md); }
  .tools { display: flex; align-items: center; gap: var(--sp-1); }
  .note { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-3) var(--sp-4); color: var(--text-2); font-size: var(--fs-sm); }
  .err { color: var(--brand); }
  .find {
    display: flex; align-items: center; gap: var(--sp-2); margin: var(--sp-3) var(--sp-3) var(--sp-1); padding: 0 var(--sp-3);
    height: 36px; border: 1px solid var(--border-strong); border-radius: var(--r-pill); color: var(--text-2);
  }
  .find:focus-within { border-color: var(--focus); }
  .find input { flex: 1; min-width: 0; border: 0; outline: 0; background: transparent; color: var(--text); font-size: var(--fs-sm); }
  .lines { position: relative; max-height: 420px; overflow-y: auto; margin: 0; padding: var(--sp-2); list-style: none; }
  li { border-radius: var(--r-sm); }
  li.current { background: var(--surface-hover); }
  li > button {
    display: flex; gap: var(--sp-3); width: 100%; padding: 6px var(--sp-2); border: 0; border-radius: inherit;
    background: none; color: inherit; cursor: pointer; text-align: left; font-size: var(--fs-sm); line-height: 1.4;
  }
  li:not(.current) > button:hover { background: var(--surface); }
  .t { flex: none; min-width: 3.5em; color: var(--focus); font-size: var(--fs-xs); font-weight: var(--fw-medium); font-variant-numeric: tabular-nums; line-height: 20px; }
  .text { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  mark { background: none; color: inherit; font-weight: var(--fw-bold); }
  .fix { display: flex; align-items: flex-start; gap: var(--sp-2); padding: 4px var(--sp-2) 4px 0; }
  button.t { padding: 6px var(--sp-2); border: 0; border-radius: var(--r-sm); background: none; cursor: pointer; text-align: left; }
  button.t:hover { background: var(--surface); }
  textarea {
    flex: 1; min-width: 0; padding: 5px var(--sp-2); resize: none; field-sizing: content; max-height: 12em;
    border: 1px solid var(--border); border-radius: var(--r-sm); background: transparent; color: var(--text);
    font: inherit; font-size: var(--fs-sm); line-height: 1.4;
  }
  textarea:focus { outline: none; border-color: var(--focus); box-shadow: 0 0 0 1px var(--focus); }
  footer {
    display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2) var(--sp-2) var(--sp-4);
    border-top: 1px solid var(--border); background: var(--surface);
  }
  footer p { flex: 1; color: var(--text-2); font-size: var(--fs-sm); }
</style>
