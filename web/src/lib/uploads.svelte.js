// Upload manager. Lives outside any page, so uploads keep going while you
// browse. Files go up in 8 MB chunks; a failed chunk is retried with
// backoff, and the server tells us where to resume.
import { api, send } from './api.js';
import { loadFacets, store } from './store.svelte.js';

const CHUNK = 8 * 1024 * 1024;
let seq = 0;

export const uploads = $state([]);

const active = (u) => u.state === 'queued' || u.state === 'uploading' || u.state === 'publishing';
export const busy = () => uploads.some(active);

function titleFrom(name) {
  const base = name.replace(/\.[^.]+$/, '');
  // Camera names like IMG_1234 / VID_20240505 make poor titles: leave blank.
  if (/^(img|vid|mov|dsc|pxl|gopr|dji|mvi)[_-]?\d/i.test(base)) return '';
  return base.replace(/[_-]+/g, ' ').replace(/^\w/, (c) => c.toUpperCase());
}

const localDate = (ms) => {
  const d = new Date(ms);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

export function addFiles(files) {
  for (const file of files) {
    uploads.push({
      key: ++seq, file, name: file.name, size: file.size, preview: URL.createObjectURL(file),
      id: null, sent: 0, rate: 0, state: 'queued', error: '', publish: false, video: null,
      details: { title: titleFrom(file.name), description: '', date: localDate(file.lastModified), tags: [], people: [] },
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
    if (!u.id) u.id = (await api.startUpload(u.name, u.size)).id;
    let retries = 0;
    while (u.sent < u.size) {
      if (u.state !== 'uploading') return; // cancelled
      const start = u.sent, t0 = performance.now();
      try {
        const r = await send('PUT', `/api/admin/uploads/${u.id}?offset=${start}`, u.file.slice(start, start + CHUNK),
          (loaded) => (u.sent = start + loaded));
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
    loadFacets();
    store.version++;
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

export function remove(u) {
  if (u.id && u.state !== 'done') api.cancelUpload(u.id).catch(() => {});
  u.state = 'cancelled';
  URL.revokeObjectURL(u.preview);
  uploads.splice(uploads.indexOf(u), 1);
}

export function clearDone() {
  for (const u of uploads.filter((x) => x.state === 'done')) remove(u);
}

addEventListener('beforeunload', (e) => {
  if (busy() || uploads.some((u) => u.state === 'uploaded')) e.preventDefault();
});
