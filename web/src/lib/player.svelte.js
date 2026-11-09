// One <video> element for the whole app. It is mounted once into a
// detached host node, and that node is *moved* between the watch page and
// the mini-player dock, so playback never stops while you browse.
import { mount } from 'svelte';
import Player from '../ui/Player.svelte';

// next: URL to go to when the video ends (set by a playlist).
export const player = $state({ video: null, mode: 'full', paused: true, time: 0, views: null, next: null });

let host, dock, videoEl;
let attached = false;

function ensureHost() {
  if (!host) {
    host = document.createElement('div');
    host.className = 'player-host';
    mount(Player, { target: host });
  }
  return host;
}

export function setDock(el) {
  dock = el;
}

/** Watch page: show `video` inline inside `slot`. */
export function attachPlayer(slot, video) {
  if (player.video?.id !== video.id) {
    player.video = video;
    player.time = 0;
  }
  player.mode = 'full';
  attached = true;
  slot.appendChild(ensureHost());
}

/** Leaving the watch page: keep playing in the mini-player, or close if nothing started. */
export function detachPlayer() {
  // The page's DOM may already be gone here; the move below happens in the
  // same task, so the browser never pauses the video.
  if (!attached) return;
  attached = false;
  if (player.paused && player.time < 1) return closePlayer();
  player.mode = 'mini';
  dock?.appendChild(host);
}

export function closePlayer() {
  player.video = null;
  player.mode = 'full';
  attached = false;
  host?.remove();
}

export function registerVideo(el) {
  videoEl = el;
}

/** Jump to a time (used by "2:15" links in comments). */
export function seekTo(seconds) {
  if (!videoEl) return;
  videoEl.currentTime = seconds;
  videoEl.play().catch(() => {});
  if (player.mode === 'full') scrollTo({ top: 0, behavior: 'smooth' });
}
