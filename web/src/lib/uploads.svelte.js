// Module state, not page state, so uploads keep going while you browse.
// A failed chunk is retried; the server says where to resume.
import { api } from './api.js';
import { libraryChanged } from './store.svelte.js';
import { showUndoWindow } from './toast.svelte.js';
import { isoDate } from './format.js';

const CHUNK = 8 * 1024 * 1024;
let seq = 0;

export const uploads = $state([]);

const active = (u) => u.state === 'queued' || u.state === 'uploading' || u.state === 'publishing';
const busy = () => uploads.some(active);

function titleFrom(name) {
  const base = name.replace(/\.[^.]+$/, '');
  // Camera names like IMG_1234 / VID_20240505 make poor titles: leave it
  // blank, and the server makes one from the date and place.
  if (/^(img|vid|mov|dsc|pxl|gopr|dji|mvi)[_-]?\d/i.test(base)) return '';
  return base.replace(/[_-]+/g, ' ').replace(/^\w/, (c) => c.toUpperCase());
}

export function addFiles(files) {
  for (const file of files) {
    uploads.push({
      key: ++seq, file, name: file.name, size: file.size, preview: URL.createObjectURL(file),
      id: null, sent: 0, rate: 0, state: 'queued', error: '', publish: false, video: null,
      details: { title: titleFrom(file.name), description: '', date: isoDate(new Date(file.lastModified)), tags: [], people: [], authors: [], downloadable: false },
      dateAuto: true, // use the camera's recorded date if the file has one
    });
  }
  pump();
}

let pumping = false;
async function pump() {
  if (pumping) return;
  pumping = true;
  let u;
  while ((u = uploads.find((x) => x.state === 'queued'))) await upload(u);
  pumping = false;
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function upload(u) {
  u.state = 'uploading';
  u.error = '';
  try {
    if (!u.id) {
      u.id = (await api.startUpload(u.name, u.size)).id;
      if (u.state === 'cancelled') return remove(u); // removed while it was starting: the server has a part to clean up
      if (u.state !== 'uploading') return; // discarded, and Undo still offered
    }
    let retries = 0;
    while (u.sent < u.size) {
      if (u.state !== 'uploading') return; // cancelled
      const start = u.sent, t0 = performance.now();
      try {
        const r = await api.uploadChunk(u.id, start, u.file.slice(start, start + CHUNK), (loaded) => (u.sent = start + loaded));
        u.sent = r.offset;
        u.rate = (u.sent - start) / ((performance.now() - t0) / 1000);
        retries = 0;
      } catch (e) {
        if (e.status === 409 && e.data?.offset != null) { u.sent = e.data.offset; continue; }
        if (e.status === 400 || e.status === 403 || e.status === 404 || ++retries > 6) throw e;
        u.sent = start;
        u.error = `Connection problem, retrying (${retries}/6)…`;
        await sleep(1000 * 2 ** retries);
        u.error = '';
      }
    }
    if (u.state !== 'uploading') return; // discarded while its last part was on its way
    u.state = 'uploaded';
    if (u.publish) await finish(u);
  } catch (e) {
    if (u.state === 'uploading') { u.state = 'failed'; u.error = e.message; }
  }
}

async function finish(u) {
  u.state = 'publishing';
  try {
    u.video = await api.finishUpload(u.id, { ...u.details, dateAuto: u.dateAuto });
    u.state = 'done';
    libraryChanged();
  } catch (e) {
    u.state = 'uploaded';
    u.publish = false;
    u.error = e.message;
  }
}

/** Publish now, or as soon as the upload finishes. */
export function publish(u) {
  u.publish = true;
  u.error = '';
  if (u.state === 'uploaded') finish(u);
}

export function retry(u) {
  u.state = 'queued';
  pump();
}

/**
 * Takes it off the list at once, but only stops sending it: it's dropped for
 * good once the chance to undo has passed, and Undo carries on where it was.
 */
export function discard(u) {
  const at = uploads.indexOf(u);
  if (at < 0) return;
  const was = u.state;
  uploads.splice(at, 1);
  u.state = 'discarded';
  showUndoWindow(`${was === 'queued' || was === 'uploading' ? 'Cancelled' : 'Discarded'} "${u.name}"`, {
    undo: () => {
      u.state = was === 'uploading' ? 'queued' : was;
      uploads.splice(Math.min(at, uploads.length), 0, u);
      pump();
    },
    commit: () => remove(u),
  });
}

export function remove(u) {
  if (u.id && u.state !== 'done') api.cancelUpload(u.id).catch(() => {});
  u.state = 'cancelled';
  URL.revokeObjectURL(u.preview);
  const i = uploads.indexOf(u);
  if (i >= 0) uploads.splice(i, 1);
}

export function clearDone() {
  for (const u of uploads.filter((x) => x.state === 'done')) remove(u);
}

addEventListener('beforeunload', (e) => {
  if (busy() || uploads.some((u) => u.state === 'uploaded')) e.preventDefault();
});
