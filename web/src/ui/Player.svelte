<script>
  import Button from './Button.svelte';
  import { player, closePlayer, registerVideo } from '../lib/player.svelte.js';
  import { api, videoSrc, subtitlesSrc, subtitlesLang } from '../lib/api.js';
  import { getProgress, setProgress } from '../lib/progress.svelte.js';
  import { navigate, watchUrl } from '../lib/router.svelte.js';
  import { people, languageName } from '../lib/format.js';

  let el = $state();
  let paused = $state(true);
  let lastSaved = 0;
  let counted = null; // video id whose view was already counted

  $effect(() => registerVideo(el));

  const v = $derived(player.video);
  const mini = $derived(player.mode === 'mini');

  $effect(() => { player.paused = paused; });

  // Lock-screen / headset controls on phones.
  $effect(() => {
    if (!v || !('mediaSession' in navigator)) return;
    navigator.mediaSession.metadata = new MediaMetadata({
      title: v.title, artist: people(v), album: 'MiTube',
      artwork: v.thumb ? [{ src: v.thumb, sizes: '1280x720', type: 'image/jpeg' }] : [],
    });
  });

  function loaded() {
    const t = getProgress(v.id);
    if (t) el.currentTime = t;
    el.play().catch(() => {}); // autoplay can be refused; the play button still works
  }

  function timeupdate() {
    player.time = el.currentTime;
    if (Math.abs(el.currentTime - lastSaved) >= 3) save(false);
    // Count a view after 10 seconds (or half of a very short clip).
    if (counted !== v.id && el.currentTime >= Math.min(10, (el.duration || 20) / 2)) {
      counted = v.id;
      const id = v.id;
      api.view(id).then((r) => (player.views = { id, n: r.views })).catch(() => {});
    }
  }

  function save(sync = true) {
    lastSaved = el.currentTime;
    setProgress(v.id, el.currentTime, el.duration, sync);
  }

  function ended() {
    save();
    if (player.next && !mini) navigate(player.next); // playlists play on
  }

  const toggle = () => (el.paused ? el.play() : el.pause());
  const seek = (d) => (el.currentTime = Math.max(0, Math.min(el.duration || 0, el.currentTime + d)));

  function fullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else (el.requestFullscreen?.() ?? el.webkitEnterFullscreen?.());
  }

  // YouTube keyboard shortcuts: k/space, j/l, ←/→, f, m.
  function onKey(e) {
    if (!v || e.metaKey || e.ctrlKey || e.altKey || e.target.closest('input, textarea, [contenteditable]')) return;
    const native = e.target === el; // native controls already handle space/arrows
    const full = !mini;
    const actions = {
      k: toggle, j: () => seek(-10), l: () => seek(10), m: () => (el.muted = !el.muted),
      f: full && fullscreen,
      ' ': full && !native && !e.target.closest('button, a') && toggle,
      arrowleft: full && !native && (() => seek(-5)),
      arrowright: full && !native && (() => seek(5)),
    };
    const fn = actions[e.key.toLowerCase()];
    if (fn) { e.preventDefault(); fn(); }
  }
</script>

<svelte:window onkeydown={onKey} />

{#if v}
  <div class="player" class:mini>
    <div class="frame">
      <!-- svelte-ignore a11y_media_has_caption -->
      <video
        bind:this={el}
        bind:paused
        src={videoSrc(v.id, v.web)}
        poster={v.thumb || undefined}
        controls={!mini}
        playsinline
        preload="metadata"
        onloadedmetadata={loaded}
        ontimeupdate={timeupdate}
        onpause={() => save()}
        onended={ended}
      >
        {#if v.captions}
          {@const lang = subtitlesLang(v)}
          <track kind="subtitles" src={subtitlesSrc(v)} srclang={lang} label={languageName(lang)} />
        {/if}
      </video>
      {#if mini}
        <button class="expand-area" type="button" aria-label="Expand player" onclick={() => navigate(watchUrl(v.id))}></button>
      {/if}
    </div>
    {#if mini}
      <div class="mini-bar">
        <a class="mini-info" href={watchUrl(v.id)}>
          <span class="mini-title">{v.title}</span>
          <span class="mini-meta">{people(v)}</span>
        </a>
        <Button variant="ghost" icon={paused ? 'play' : 'pause'} label={paused ? 'Play (k)' : 'Pause (k)'} onclick={toggle} />
        <Button variant="ghost" icon="close" label="Close player" onclick={closePlayer} />
      </div>
    {/if}
  </div>
{/if}

<style>
  .frame { position: relative; aspect-ratio: 16 / 9; background: #000; overflow: hidden; border-radius: var(--r-md); }
  video { width: 100%; height: 100%; object-fit: contain; }
  @media (max-width: 655px) { .player:not(.mini) .frame { border-radius: 0; } }

  .mini { display: flex; flex-direction: column; background: var(--bg); border-radius: var(--r-md); overflow: hidden; box-shadow: var(--shadow); }
  .mini .frame { border-radius: 0; }
  .expand-area { position: absolute; inset: 0; border: 0; background: transparent; cursor: pointer; }
  .expand-area:hover { background: linear-gradient(rgb(0 0 0 / 0.3), transparent 40%); }
  .mini-bar { display: flex; align-items: center; gap: var(--sp-1); padding: var(--sp-2) var(--sp-2) var(--sp-2) var(--sp-3); }
  .mini-info { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .mini-title { font-weight: var(--fw-medium); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mini-meta { color: var(--text-2); font-size: var(--fs-xs); }

  /* Phones: a slim bar pinned to the bottom, video on the left. */
  @media (max-width: 655px) {
    .mini { flex-direction: row; align-items: center; border-radius: 0; }
    .mini .frame { width: 120px; flex: none; }
    .mini-bar { flex: 1; min-width: 0; }
  }
</style>
