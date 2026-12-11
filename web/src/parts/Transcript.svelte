<!--
  A video's subtitles, line by line with their times: a line plays the video from there. While it
  plays, the line being said is marked and kept in view, unless the list was scrolled in the last
  few seconds. Searching keeps the lines that say it.
  It loads again when the video's subtitles change. onclose: its close button.
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import { api } from '../lib/api.js';
  import { clock } from '../lib/format.js';
  import { player, seekTo } from '../lib/player.svelte.js';
  import { lineAt, searchLines } from '../lib/transcript.js';

  let { video, onclose } = $props();

  const LEFT_ALONE_FOR = 4000; // ms after someone scrolls the list before it follows the video again

  let transcript = $state(null); // { subtitles, lines: [{ start, end, text }] }
  let error = $state('');
  let query = $state('');
  let list = $state();
  let scrolledAt = 0;

  let asked = 0;
  async function load() {
    const mine = ++asked;
    try {
      const t = await api.transcript(video.id);
      if (mine === asked) [transcript, error] = [t, ''];
    } catch (e) {
      if (mine === asked) error = e.message;
    }
  }
  $effect(() => { video.id; video.subtitles; untrack(load); });

  const shown = $derived(transcript ? searchLines(transcript.lines, query) : []);
  const current = $derived(transcript && player.video?.id === video.id ? lineAt(transcript.lines, player.time) : -1);

  // Its rows are the lines in order while nothing is searched for. The list is
  // positioned, so a row's offsetTop counts from its top; scrolling the row
  // into view would scroll the page too.
  $effect(() => {
    const row = current >= 0 && !query ? list?.children[current] : null;
    if (!row || Date.now() - scrolledAt < LEFT_ALONE_FOR) return;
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
</script>

<section class="transcript" aria-label="Transcript">
  <header>
    <h2><Icon name="captions" size={20} /> Transcript</h2>
    <Button size="sm" variant="ghost" icon="close" label="Close the transcript" onclick={onclose} />
  </header>
  {#if error}
    <div class="note"><p class="err">{error}</p><Button size="sm" onclick={load}>Try again</Button></div>
  {:else if !transcript}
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
          <button type="button" onclick={() => seekTo(line.start)}>
            <span class="t">{clock(line.start)}</span>
            <span class="text">{#if range}{line.text.slice(0, range[0])}<mark>{line.text.slice(...range)}</mark>{line.text.slice(range[1])}{:else}{line.text}{/if}</span>
          </button>
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  .transcript { border: 1px solid var(--border); border-radius: var(--r-md); overflow: hidden; }
  header { display: flex; justify-content: space-between; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2) var(--sp-2) var(--sp-4); background: var(--surface); }
  h2 { display: flex; align-items: center; gap: var(--sp-2); font-size: var(--fs-md); }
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
</style>
