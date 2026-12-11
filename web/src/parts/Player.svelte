<script>
  import { untrack } from 'svelte';
  import Button from '../ui/Button.svelte';
  import Icon from '../ui/Icon.svelte';
  import SeekBar from './SeekBar.svelte';
  import PlayerSettings from './PlayerSettings.svelte';
  import { player, closePlayer, registerVideo } from '../lib/player.svelte.js';
  import { api, videoSrc, subtitlesSrc, subtitlesLang } from '../lib/api.js';
  import { getProgress, setProgress } from '../lib/progress.svelte.js';
  import { navigate, query, watchUrl } from '../lib/router.svelte.js';
  import { people, languageName, chapters as chaptersOf, clock } from '../lib/format.js';
  import { qualities as qualitiesOf } from '../lib/quality.js';
  import { load, store } from '../lib/storage.js';

  const SPEEDS = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];
  const HIDE_CONTROLS_AFTER = 3000;
  const touchScreen = matchMedia('(pointer: coarse)').matches;
  const hasPictureInPicture = !!document.pictureInPictureEnabled;

  let el = $state();
  let frame = $state();
  let paused = $state(true);
  let length = $state(0);
  let buffered = $state(0);
  let waiting = $state(false);
  let volume = $state(load('volume', 1));
  let muted = $state(load('muted', false));
  let speed = $state(1);
  let captionsOn = $state(load('captions', false));
  let preferredQuality = $state(load('quality', 'full'));
  let settingsOpen = $state(false);
  let awake = $state(true); // the pointer moved lately
  let fullscreen = $state(false);
  let caption = $state('');

  let lastSaved = 0;
  let counted = null; // video id whose view was already counted
  let loadedId = null; // the video the element holds
  let resume = null; // where to carry on after the source changes
  let hideTimer;
  let touchTap = null; // a tap on the picture: whether the controls were showing before it

  $effect(() => registerVideo(el));

  const v = $derived(player.video);
  const mini = $derived(player.mode === 'mini');
  const qualities = $derived(v ? qualitiesOf(v) : []);
  const quality = $derived(qualities.some((q) => q.id === preferredQuality) ? preferredQuality : 'full');
  const src = $derived(v ? videoSrc(v.id, { web: v.web, quality }) : '');
  const total = $derived(length > 0 && Number.isFinite(length) ? length : (v?.duration ?? 0)); // length is NaN until loaded
  const chapters = $derived(v ? chaptersOf(v.description) : []);
  const language = $derived(v?.captions ? languageName(subtitlesLang(v)) : '');
  const chapter = $derived(chapters.findLast((c) => c.t <= player.time)?.title ?? '');
  const showControls = $derived(!mini && (paused || awake || settingsOpen));

  $effect(() => { player.paused = paused; });
  $effect(() => {
    store('volume', volume);
    store('muted', muted);
    store('captions', captionsOn);
    store('quality', preferredQuality);
  });
  $effect(() => {
    if (el) el.defaultPlaybackRate = el.playbackRate = speed; // a new source would start at normal speed
  });

  $effect(() => {
    if (!v || !('mediaSession' in navigator)) return;
    navigator.mediaSession.metadata = new MediaMetadata({
      title: v.title, artist: people(v), album: 'MiTube',
      artwork: v.thumb ? [{ src: v.thumb, sizes: '1280x720', type: 'image/jpeg' }] : [],
    });
  });

  // Changing the source (quality, or the web copy arriving) restarts the element:
  // note where it was before that happens.
  $effect.pre(() => {
    src;
    resume = el && loadedId === untrack(() => v?.id) ? { at: el.currentTime, play: !el.paused } : null;
  });

  // The captions are drawn here rather than by the browser, which would put them under the controls.
  $effect(() => {
    language;
    const track = el?.textTracks[0];
    if (!track) return;
    track.mode = captionsOn ? 'hidden' : 'disabled';
    // As the browser reads the cue: markup left out, "&amp;" as "&".
    const show = () => (caption = [...(track.activeCues ?? [])].map((cue) => cue.getCueAsHTML().textContent).join('\n'));
    track.addEventListener('cuechange', show);
    return () => {
      track.removeEventListener('cuechange', show);
      caption = '';
    };
  });

  // The seek bar moves smoothly while it is in view; timeupdate alone only comes four times a second.
  $effect(() => {
    if (paused || !showControls) return;
    let animation;
    const follow = () => {
      player.time = el.currentTime;
      animation = requestAnimationFrame(follow);
    };
    follow();
    return () => cancelAnimationFrame(animation);
  });

  function loaded() {
    loadedId = v.id;
    const start = resume?.at ?? (Number(query().get('t')) || getProgress(v.id));
    if (start) el.currentTime = start;
    if (!resume || resume.play) el.play().catch(() => {}); // autoplay can be refused; the play button still works
    resume = null;
  }

  function bufferedEnd() {
    for (let i = 0; i < el.buffered.length; i++) {
      if (el.buffered.start(i) <= el.currentTime && el.currentTime <= el.buffered.end(i)) return el.buffered.end(i);
    }
    return 0;
  }

  function timeupdate() {
    if (resume) return; // the element has just restarted at 0
    player.time = el.currentTime;
    buffered = bufferedEnd();
    if (Math.abs(el.currentTime - lastSaved) >= 3) save(false);
    // Count a view after 10 seconds (or half of a very short clip).
    if (counted !== v.id && el.currentTime >= Math.min(10, (el.duration || 20) / 2)) {
      counted = v.id;
      const id = v.id;
      api.view(id).then((r) => { player.views = { id, n: r.views }; }).catch(() => {});
    }
  }

  function save(sync = true) {
    lastSaved = el.currentTime;
    setProgress(v.id, el.currentTime, el.duration, sync);
  }

  function ended() {
    save();
    if (player.next && !mini) navigate(player.next);
  }

  const toggle = () => (el.paused ? el.play() : el.pause());
  const seekBy = (seconds) => seekTo(el.currentTime + seconds);
  const seekTo = (seconds) => {
    el.currentTime = Math.max(0, Math.min(el.duration || 0, seconds));
    player.time = el.currentTime;
  };
  const changeSpeed = (direction) => (speed = SPEEDS[Math.max(0, Math.min(SPEEDS.length - 1, SPEEDS.indexOf(speed) + direction))]);
  const changeVolume = (amount) => {
    muted = false;
    volume = Math.max(0, Math.min(1, volume + amount));
  };

  function toggleFullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else if (frame.requestFullscreen) frame.requestFullscreen();
    else el.webkitEnterFullscreen?.(); // iPhone: only the video itself can
  }

  const togglePictureInPicture = () =>
    (document.pictureInPictureElement ? document.exitPictureInPicture() : el.requestPictureInPicture()).catch(() => {});

  function wake() {
    awake = true;
    clearTimeout(hideTimer);
    hideTimer = setTimeout(() => (awake = false), HIDE_CONTROLS_AFTER);
  }

  function pressPicture(event) {
    touchTap = event.pointerType === 'touch' ? { wasShowing: showControls } : null;
  }

  // A tap on a phone shows or hides the controls; a click with a mouse plays or pauses.
  function clickPicture() {
    if (settingsOpen) return void (settingsOpen = false);
    if (!touchTap) return toggle();
    if (touchTap.wasShowing) awake = false;
    else wake();
  }

  // Double-tap the sides to skip, as on YouTube; the middle and the mouse go full screen.
  function doubleClickPicture(event) {
    const third = (event.offsetX / frame.clientWidth) * 3;
    if (touchTap && third < 1) seekBy(-10);
    else if (touchTap && third > 2) seekBy(10);
    else toggleFullscreen();
  }

  // The same keys as YouTube, but not while typing, or in a menu or dialog:
  // their arrows move between items, and the video is behind them.
  function onKey(e) {
    if (!v || e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.target.closest('input, textarea, select, [contenteditable], [role=menu], [role=combobox], dialog[open]')) return;
    if (!mini) wake();
    const full = !mini;
    const digit = /^\d$/.test(e.key) && full ? () => seekTo((total * Number(e.key)) / 10) : null;
    const actions = {
      k: toggle, j: () => seekBy(-10), l: () => seekBy(10), m: () => (muted = !muted),
      f: full && toggleFullscreen,
      c: language && (() => (captionsOn = !captionsOn)),
      '<': () => changeSpeed(-1), '>': () => changeSpeed(1),
      ' ': full && !e.target.closest('button, a') && toggle, // a focused button handles space itself
      arrowleft: full && (() => seekBy(-5)), arrowright: full && (() => seekBy(5)),
      arrowup: full && (() => changeVolume(0.05)), arrowdown: full && (() => changeVolume(-0.05)),
      home: full && (() => seekTo(0)),
    };
    const action = digit ?? actions[e.key.toLowerCase()];
    if (action) { e.preventDefault(); action(); }
  }

  const volumeIcon = $derived(muted || volume === 0 ? 'volume-off' : volume < 0.5 ? 'volume-low' : 'volume');
</script>

<svelte:window onkeydown={onKey} onclick={() => (settingsOpen = false)} />
<svelte:document onfullscreenchange={() => (fullscreen = document.fullscreenElement === frame)} />

{#if v}
  <div class="player" class:mini>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="frame" class:fullscreen class:idle={!showControls && !paused} bind:this={frame}
      onpointermove={mini ? null : wake} onpointerleave={() => !touchScreen && (awake = false)}>
      <!-- svelte-ignore a11y_media_has_caption -->
      <video
        bind:this={el}
        bind:paused
        bind:duration={length}
        bind:volume
        bind:muted
        {src}
        poster={v.thumb || undefined}
        playsinline
        preload="metadata"
        onloadedmetadata={loaded}
        ontimeupdate={timeupdate}
        onprogress={() => (buffered = bufferedEnd())}
        onwaiting={() => (waiting = true)}
        onplaying={() => (waiting = false)}
        oncanplay={() => (waiting = false)}
        onplay={wake}
        onpause={() => save()}
        onended={ended}
      >
        {#if language}<track kind="subtitles" src={subtitlesSrc(v)} srclang={subtitlesLang(v)} label={language} />{/if}
      </video>

      {#if mini}
        <button class="expand-area" type="button" aria-label="Expand player" onclick={() => navigate(watchUrl(v.id))}></button>
      {:else}
        <button class="picture" type="button" tabindex="-1" aria-label={paused ? 'Play' : 'Pause'}
          onpointerdown={pressPicture} onclick={clickPicture} ondblclick={doubleClickPicture}></button>
        {#if caption}<p class="caption" class:raised={showControls}><span>{caption}</span></p>{/if}
        {#if waiting && !paused}<div class="spinner" aria-label="Loading"></div>{/if}
        {#if paused && (touchScreen || player.time < 1)}
          <button class="big" type="button" aria-label="Play" onclick={toggle}><Icon name="play" size={40} /></button>
        {:else if touchScreen && showControls}
          <button class="big" type="button" aria-label="Pause" onclick={toggle}><Icon name="pause" size={40} /></button>
        {/if}

        {#if settingsOpen}
          <PlayerSettings bind:speed speeds={SPEEDS} bind:quality={preferredQuality} {qualities}
            bind:captionsOn {language} onclose={() => (settingsOpen = false)} />
        {/if}

        <div class="controls" class:shown={showControls}>
          <SeekBar time={player.time} length={total} {buffered} {chapters} storyboard={v?.storyboard} onseek={seekTo} />
          <div class="row">
            <button class="ctl" type="button" title="{paused ? 'Play' : 'Pause'} (k)" aria-label={paused ? 'Play' : 'Pause'} onclick={toggle}>
              <Icon name={paused ? 'play' : 'pause'} />
            </button>
            {#if player.next}
              <button class="ctl" type="button" title="Next" aria-label="Next video" onclick={() => navigate(player.next)}><Icon name="skip-next" /></button>
            {/if}
            <div class="volume">
              <button class="ctl" type="button" title="{muted ? 'Unmute' : 'Mute'} (m)" aria-label={muted ? 'Unmute' : 'Mute'} onclick={() => (muted = !muted)}>
                <Icon name={volumeIcon} />
              </button>
              <input type="range" min="0" max="1" step="0.05" aria-label="Volume" value={muted ? 0 : volume}
                oninput={(e) => { muted = false; volume = Number(e.currentTarget.value); }} />
            </div>
            <span class="time">{clock(player.time)} / {clock(total)}</span>
            {#if chapter}<span class="chapter">· {chapter}</span>{/if}
            <span class="gap"></span>
            {#if language}
              <button class="ctl" class:on={captionsOn} type="button" title="Subtitles (c)" aria-label="Subtitles" aria-pressed={captionsOn}
                onclick={() => (captionsOn = !captionsOn)}><Icon name="captions" /></button>
            {/if}
            <button class="ctl" type="button" title="Settings" aria-label="Settings" aria-expanded={settingsOpen}
              onclick={(e) => { e.stopPropagation(); settingsOpen = !settingsOpen; }}><Icon name="settings" /></button>
            {#if hasPictureInPicture}
              <button class="ctl pip" type="button" title="Picture in picture" aria-label="Picture in picture" onclick={togglePictureInPicture}>
                <Icon name="picture-in-picture" />
              </button>
            {/if}
            <button class="ctl" type="button" title="Full screen (f)" aria-label={fullscreen ? 'Exit full screen' : 'Full screen'} onclick={toggleFullscreen}>
              <Icon name={fullscreen ? 'fullscreen-exit' : 'fullscreen'} />
            </button>
          </div>
        </div>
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
  .frame { position: relative; aspect-ratio: 16 / 9; background: #000; overflow: hidden; border-radius: var(--r-md); color: #fff; }
  .frame.fullscreen { aspect-ratio: auto; border-radius: 0; }
  .frame.idle { cursor: none; }
  video { width: 100%; height: 100%; object-fit: contain; }
  @media (max-width: 655px) { .player:not(.mini) .frame { border-radius: 0; } }

  .picture { position: absolute; inset: 0; border: 0; padding: 0; background: transparent; cursor: pointer; }
  .big {
    position: absolute; inset: 50% auto auto 50%; z-index: 1; width: 72px; height: 72px; margin: -36px 0 0 -36px;
    display: grid; place-items: center; border: 0; border-radius: 50%; color: #fff; cursor: pointer;
    background: rgb(0 0 0 / 0.6);
  }
  .big:hover { background: rgb(0 0 0 / 0.8); }
  .spinner {
    position: absolute; inset: 50% auto auto 50%; width: 48px; height: 48px; margin: -24px 0 0 -24px; border-radius: 50%;
    border: 4px solid rgb(255 255 255 / 0.3); border-top-color: #fff; animation: spin 0.9s linear infinite; pointer-events: none;
  }
  @keyframes spin { to { transform: rotate(360deg); } }

  .caption {
    position: absolute; inset: auto 0 16px; margin: 0; padding: 0 var(--sp-5); text-align: center; pointer-events: none;
    transition: bottom 0.15s; font-size: clamp(14px, 2.2vw, 28px); line-height: 1.3;
  }
  .caption.raised { bottom: 72px; }
  .caption span { padding: 2px 8px; border-radius: 4px; background: rgb(8 8 8 / 0.75); white-space: pre-line; box-decoration-break: clone; -webkit-box-decoration-break: clone; }

  .controls {
    position: absolute; inset: auto 0 0; z-index: 2; padding: 32px 12px 4px;
    background: linear-gradient(transparent, rgb(0 0 0 / 0.7)); opacity: 0; pointer-events: none; transition: opacity 0.2s;
  }
  .controls.shown, .controls:focus-within { opacity: 1; pointer-events: auto; }
  .row { display: flex; align-items: center; gap: 2px; height: 44px; font-size: var(--fs-sm); }
  .ctl {
    display: grid; place-items: center; flex: none; width: 44px; height: 44px; padding: 0; border: 0; border-radius: 50%;
    background: none; color: #fff; cursor: pointer; opacity: 0.9;
  }
  .ctl:hover { opacity: 1; background: rgb(255 255 255 / 0.15); }
  .ctl:focus-visible { outline: 2px solid #fff; outline-offset: -2px; }
  .ctl.on { box-shadow: inset 0 -3px 0 var(--brand); border-radius: 8px 8px 0 0; }
  .time { white-space: nowrap; margin: 0 var(--sp-2); font-variant-numeric: tabular-nums; }
  .chapter { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; opacity: 0.85; min-width: 0; }
  .gap { flex: 1; }

  .volume { display: flex; align-items: center; }
  .volume input { width: 0; opacity: 0; transition: width 0.15s, opacity 0.15s; accent-color: #fff; cursor: pointer; }
  .volume:hover input, .volume:focus-within input { width: 72px; margin: 0 var(--sp-2); opacity: 1; }
  @media (max-width: 655px) { .volume input, .pip { display: none; } .chapter { display: none; } }

  .mini { display: flex; flex-direction: column; background: var(--bg); border-radius: var(--r-md); overflow: hidden; box-shadow: var(--shadow); }
  .mini .frame { border-radius: 0; }
  .expand-area { position: absolute; inset: 0; border: 0; background: transparent; cursor: pointer; }
  .expand-area:hover { background: linear-gradient(rgb(0 0 0 / 0.3), transparent 40%); }
  .mini-bar { display: flex; align-items: center; gap: var(--sp-1); padding: var(--sp-2) var(--sp-2) var(--sp-2) var(--sp-3); }
  .mini-info { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .mini-title { font-weight: var(--fw-medium); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mini-meta { color: var(--text-2); font-size: var(--fs-xs); }

  @media (max-width: 655px) {
    .mini { flex-direction: row; align-items: center; border-radius: 0; }
    .mini .frame { width: 120px; flex: none; }
    .mini-bar { flex: 1; min-width: 0; }
  }
</style>
