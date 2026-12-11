import { session } from './session.svelte.js';

class ApiError extends Error {
  constructor(status, data) {
    super(data?.error || `Request failed (${status})`);
    this.status = status;
    this.data = data;
  }
}

async function req(method, path, body) {
  const res = await fetch(path, {
    method,
    headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) throw failure(path, res.status, data);
  return data;
}

function failure(path, status, data) {
  // Session expired or revoked: drop back to the sign-in screen.
  if (status === 401 && !path.startsWith('/api/auth/') && !path.startsWith('/api/guest/')) session.user = null;
  return new ApiError(status, data);
}

const enc = encodeURIComponent;
// An array is sent as its key once for each of its values.
function qs(params) {
  const out = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    for (const one of [value].flat()) if (one != null && one !== '') out.append(key, one);
  }
  return out;
}

export const api = {
  me: () => req('GET', '/api/auth/me'),
  login: (name, password) => req('POST', '/api/auth/login', { name, password }),
  logout: () => req('POST', '/api/auth/logout'),
  setup: (token, name, password) => req('POST', '/api/auth/setup', { token, name, password }),
  invite: (token) => req('GET', `/api/auth/invite/${enc(token)}`),
  join: (token, name, password) => req('POST', '/api/auth/join', { token, name, password }),

  videos: (params = {}) => req('GET', `/api/videos?${qs(params)}`),
  video: (id) => req('GET', `/api/videos/${enc(id)}`),
  facets: (params = {}) => req('GET', `/api/facets?${qs(params)}`),
  faces: () => req('GET', '/api/admin/faces'),
  faceReview: () => req('GET', '/api/admin/faces/review'),
  videoFaces: (id) => req('GET', `/api/admin/videos/${enc(id)}/faces`),
  /** action: name | not | ignore; faces: [{ video, n, scan }]. Answers { before }: the states restoreFaces puts back. */
  decideFaces: (action, faces, name = '') => req('POST', '/api/admin/faces/decide', { action, faces, name }),
  restoreFaces: (states) => req('POST', '/api/admin/faces/decide', { action: 'restore', states }),
  /** shown: { picks, unwatched, events } ids of the random parts on screen, to keep them. */
  home: (date, shown) => req('GET', `/api/home?${qs({ date, pick: shown?.picks, unwatched: shown?.unwatched, event: shown?.events })}`),
  events: () => req('GET', '/api/events'),
  event: (id) => req('GET', `/api/events/${enc(id)}`),
  playlists: () => req('GET', '/api/playlists'),
  people: () => req('GET', '/api/people'),
  person: (name) => req('GET', `/api/people/${enc(name)}`),
  personComments: (name) => req('GET', `/api/people/${enc(name)}/comments`),
  setProfile: (name, profile) => req('PUT', `/api/people/${enc(name)}`, profile),
  setPhoto: (name, file) => send('PUT', `/api/people/${enc(name)}/photo`, file),
  linkPerson: (name, accountId) => req('PUT', `/api/admin/people/${enc(name)}/account`, { accountId }),
  /** Everywhere; onto someone else's name only with merge (else 409), which makes them one person. Answers the person. */
  renamePerson: (name, to, { merge = false } = {}) => req('POST', `/api/admin/people/${enc(name)}/rename`, { to, merge }),
  playlist: (id) => req('GET', `/api/playlists/${enc(id)}`),
  createPlaylist: (edit) => req('POST', '/api/playlists', edit),
  /** Replaces title, description, visibility and the whole video order. */
  updatePlaylist: (id, edit) => req('PUT', `/api/playlists/${enc(id)}`, edit),
  deletePlaylist: (id) => req('DELETE', `/api/playlists/${enc(id)}`),
  progress: () => req('GET', '/api/progress'),
  saveProgress: (id, t, d) => req('PUT', `/api/progress/${enc(id)}`, { t, d }),

  comments: (id) => req('GET', `/api/videos/${enc(id)}/comments`),
  addComment: (id, text, parent) => req('POST', `/api/videos/${enc(id)}/comments`, { text, parent }),
  editComment: (id, cid, text) => req('PATCH', `/api/videos/${enc(id)}/comments/${enc(cid)}`, { text }),
  deleteComment: (id, cid) => req('DELETE', `/api/videos/${enc(id)}/comments/${enc(cid)}`),
  like: (id, liked) => req('PUT', `/api/videos/${enc(id)}/like`, { liked }),
  view: (id) => req('POST', `/api/videos/${enc(id)}/view`),
  /** { subtitles: the file, version: of its contents, lines: [{ start, end, text }] }, times in seconds. */
  transcript: (id) => req('GET', `/api/videos/${enc(id)}/transcript`),

  openGuest: (token, pin) => req('POST', '/api/guest/open', { token, pin }),

  users: () => req('GET', '/api/admin/users'),
  removeUser: (id) => req('DELETE', `/api/admin/users/${enc(id)}`),
  invites: () => req('GET', '/api/admin/invites'),
  createInvite: (role, resetUserId) => req('POST', '/api/admin/invites', { role, resetUserId }),
  revokeInvite: (id) => req('DELETE', `/api/admin/invites/${enc(id)}`),
  guestLinks: () => req('GET', '/api/admin/guest-links'),
  createGuestLink: (link) => req('POST', '/api/admin/guest-links', link),
  revokeGuestLink: (id) => req('DELETE', `/api/admin/guest-links/${enc(id)}`),

  startUpload: (name, size) => req('POST', '/api/admin/uploads', { name, size }),
  uploadChunk: (id, offset, chunk, onprogress) => send('PUT', `/api/admin/uploads/${enc(id)}?offset=${offset}`, chunk, onprogress),
  cancelUpload: (id) => req('DELETE', `/api/admin/uploads/${enc(id)}`),
  finishUpload: (id, details) => req('POST', `/api/admin/uploads/${enc(id)}/finish`, details),
  editVideo: (id, details) => req('PATCH', `/api/admin/videos/${enc(id)}`, details),
  /** { changes }, newest first: { id, at, by: { kind: person | ai | mitube, name, model, runs }, field, old, new, restorable }. */
  history: (id) => req('GET', `/api/admin/videos/${enc(id)}/history`),
  /** Puts the field back as it was before the change; answers the video. */
  restoreChange: (id, changeId) => req('POST', `/api/admin/videos/${enc(id)}/history/${enc(changeId)}/restore`),
  /** Puts back what a finished task run changed; answers { restored, skipped: [{ id, title, reason }] }. */
  undoRun: (runId) => req('POST', `/api/admin/tasks/runs/${enc(runId)}/undo`),
  trashVideo: (id) => req('DELETE', `/api/admin/videos/${enc(id)}`),
  thumbFromFrame: (id, at) => req('POST', `/api/admin/videos/${enc(id)}/thumbnail`, { at }),
  thumbFromImage: (id, file) => send('PUT', `/api/admin/videos/${enc(id)}/thumbnail`, file),
  retryWebCopy: (id) => req('POST', `/api/admin/videos/${enc(id)}/web-copy`),
  /** { checksum: { sha256, size, taken } or null, status: { state, error, progress } or null }: the reading's job. */
  checksum: (id) => req('GET', `/api/admin/videos/${enc(id)}/checksum`),
  /** Forgets the original's fingerprint and queues a new one; answers as checksum does. */
  acceptFile: (id) => req('POST', `/api/admin/videos/${enc(id)}/checksum/accept`),
  subtitleStatus: (id) => req('GET', `/api/admin/videos/${enc(id)}/subtitles`),
  /** lines: [{ line, text }], the lines changed in the transcript of that version; answers { video, transcript }. */
  fixTranscript: (id, version, lines) => req('PATCH', `/api/admin/videos/${enc(id)}/transcript`, { version, lines }),
  /**
   * language: the one spoken in it, when the service got it wrong; empty lets it tell.
   * replace: the file of subtitles fixed by hand someone agreed to replace; fixed again since, they stay.
   */
  requestSubtitles: (id, language, { replace = '' } = {}) =>
    req('POST', `/api/admin/videos/${enc(id)}/subtitles`, { language, replace }),
  suggestion: (id) => req('GET', `/api/admin/videos/${enc(id)}/suggest`),
  requestSuggestion: (id) => req('POST', `/api/admin/videos/${enc(id)}/suggest`),
  /**
   * Task runs' suggestions waiting for review, oldest first: { suggestions: [{ id, video, title, description, tags,
   * model, at, changed }], total }. An empty title or description isn't the AI's to change; changed: what someone
   * changed since ('title', 'description'), which can't be accepted as the AI wrote it.
   */
  suggestions: (params = {}) => req('GET', `/api/admin/inbox/suggestions?${qs(params)}`),
  /** edits: { title, description, tags } the reviewer wrote instead, or none; answers the video. */
  acceptSuggestion: (id, edits) => req('POST', `/api/admin/inbox/suggestions/${enc(id)}/accept`, edits),
  /** Accepts each as the AI wrote it; answers { accepted, skipped: [{ id, title, reason }] }. */
  acceptSuggestions: (ids) => req('POST', '/api/admin/inbox/suggestions/accept', { ids }),
  rejectSuggestion: (id) => req('POST', `/api/admin/inbox/suggestions/${enc(id)}/reject`),
  tasks: () => req('GET', '/api/admin/tasks'),
  /** request: { kind, scope: { type, value }, onlyMissing, options }, as for startTask. */
  estimateTask: (request) => req('POST', '/api/admin/tasks/estimate', request),
  startTask: (request) => req('POST', '/api/admin/tasks', request),
  /** action: pause | resume | cancel | retry (its failed videos) */
  controlRun: (id, action) => req('POST', `/api/admin/tasks/runs/${enc(id)}/${action}`),
  /** action: pause | resume | cancel (what waits) | retry (what failed) */
  controlQueue: (name, action) => req('POST', `/api/admin/tasks/queues/${enc(name)}/${action}`),
  pauseAllTasks: () => req('POST', '/api/admin/tasks/pause'),
  resumeAllTasks: () => req('POST', '/api/admin/tasks/resume'),
  setTaskSettings: (settings) => req('PUT', '/api/admin/tasks/settings', settings),
  inbox: (params = {}) => req('GET', `/api/admin/inbox?${qs(params)}`),
  /** { ids, decision } or { all: true, decision }; decision: published | hidden | '' (put back). Answers { videos, ids }. */
  decide: (body) => req('POST', '/api/admin/inbox/decide', body),
  importVideo: (id) => req('POST', `/api/admin/videos/${enc(id)}/import`),
  setSource: (name, settings) => req('PUT', `/api/admin/sources/${enc(name)}`, settings),
  splitFolder: (path) => req('POST', '/api/admin/inbox/split', { path }),
  /** { groups: [{ sha256, videos: [{ id, title, path, size, source, decision, waiting, thumb }] }], total }, biggest first. */
  duplicates: (params = {}) => req('GET', `/api/admin/inbox/duplicates?${qs(params)}`),
};

// XHR rather than fetch: fetch can't report upload progress.
export function send(method, path, body, onprogress) {
  return new Promise((resolve, reject) => {
    const x = new XMLHttpRequest();
    x.open(method, path);
    x.upload.onprogress = (e) => onprogress?.(e.loaded);
    x.onload = () => {
      let data = null;
      try { data = JSON.parse(x.responseText); } catch {}
      if (x.status >= 200 && x.status < 300) resolve(data);
      else reject(failure(path, x.status, data));
    };
    x.onerror = () => reject(new ApiError(0, { error: 'Network error. Will retry.' }));
    x.send(body);
  });
}

/** A source video waiting in the Inbox is only reachable through its own route. */
export const inboxVideoSrc = (id) => `/media/inbox/${enc(id)}/video`;
/** web names the web copy, so the URL changes when it appears; quality "lite" asks for the small one. */
export function videoSrc(id, { web, quality } = {}) {
  const params = new URLSearchParams();
  if (web) params.set('web', web);
  if (quality === 'lite') params.set('quality', 'lite');
  return `/media/${enc(id)}/video${params.size ? `?${params}` : ''}`;
}
export const originalSrc = (id) => `/media/${enc(id)}/original`;
/** The file name changes when subtitles are redone, so it busts caches. */
export const subtitlesSrc = (v) => `/media/${enc(v.id)}/subtitles?f=${enc(v.subtitles)}`;
/** For guests, who aren't told the file's name; the server has the browser check it each time anyway. */
export const guestSubtitlesSrc = (id) => `/media/${enc(id)}/subtitles`;
export const subtitlesLang = (v) => v.subtitles?.match(/\.([a-z]{2,3})\.vtt$/)?.[1] ?? '';
