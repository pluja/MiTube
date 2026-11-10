// One <video> element for the whole app. It is mounted once into a
// detached host node, and that node is *moved* between the watch page and
// the mini-player dock, so playback never stops while you browse.
import { mount } from 'svelte';
import Player from '../parts/Player.svelte';

// next: URL to go to when the video ends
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

export function attachPlayer(slot, video) {
  if (player.video?.id !== video.id) {
    player.video = video;
    player.time = 0;
  }
  player.mode = 'full';
  attached = true;
  slot.appendChild(ensureHost());
}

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

export function seekTo(seconds) {
  if (!videoEl) return;
  videoEl.currentTime = seconds;
  videoEl.play().catch(() => {});
  if (player.mode === 'full') scrollTo({ top: 0, behavior: 'smooth' });
}
