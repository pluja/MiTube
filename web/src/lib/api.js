import { session } from './session.svelte.js';

export class ApiError extends Error {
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
  if (!res.ok) {
    // Session expired or revoked: drop back to the sign-in screen.
    if (res.status === 401 && !path.startsWith('/api/auth/') && !path.startsWith('/api/guest/')) session.user = null;
    throw new ApiError(res.status, data);
  }
  return data;
}

const enc = encodeURIComponent;
const qs = (params) => new URLSearchParams(Object.entries(params).filter(([, v]) => v != null && v !== ''));

export const api = {
  // accounts
  me: () => req('GET', '/api/auth/me'),
  login: (name, password) => req('POST', '/api/auth/login', { name, password }),
  logout: () => req('POST', '/api/auth/logout'),
  setup: (token, name, password) => req('POST', '/api/auth/setup', { token, name, password }),
  invite: (token) => req('GET', `/api/auth/invite/${enc(token)}`),
  join: (token, name, password) => req('POST', '/api/auth/join', { token, name, password }),

  // library
  videos: (params = {}) => req('GET', `/api/videos?${qs(params)}`),
  video: (id) => req('GET', `/api/videos/${enc(id)}`),
  facets: () => req('GET', '/api/facets'),
  continueWatching: () => req('GET', '/api/continue'),
  progress: () => req('GET', '/api/progress'),
  saveProgress: (id, t, d) => req('PUT', `/api/progress/${enc(id)}`, { t, d }),

  // social
  comments: (id) => req('GET', `/api/videos/${enc(id)}/comments`),
  addComment: (id, text, parent) => req('POST', `/api/videos/${enc(id)}/comments`, { text, parent }),
  editComment: (id, cid, text) => req('PATCH', `/api/videos/${enc(id)}/comments/${enc(cid)}`, { text }),
  deleteComment: (id, cid) => req('DELETE', `/api/videos/${enc(id)}/comments/${enc(cid)}`),
  like: (id, liked) => req('PUT', `/api/videos/${enc(id)}/like`, { liked }),
  view: (id) => req('POST', `/api/videos/${enc(id)}/view`),

  // guests
  openGuest: (token, pin) => req('POST', '/api/guest/open', { token, pin }),

  // admin
  rescan: () => req('POST', '/api/rescan'),
  users: () => req('GET', '/api/admin/users'),
  removeUser: (id) => req('DELETE', `/api/admin/users/${enc(id)}`),
  invites: () => req('GET', '/api/admin/invites'),
  createInvite: (role, resetUserId) => req('POST', '/api/admin/invites', { role, resetUserId }),
  revokeInvite: (id) => req('DELETE', `/api/admin/invites/${enc(id)}`),
  guestLinks: () => req('GET', '/api/admin/guest-links'),
  createGuestLink: (link) => req('POST', '/api/admin/guest-links', link),
  revokeGuestLink: (id) => req('DELETE', `/api/admin/guest-links/${enc(id)}`),
};

export const videoSrc = (id) => `/media/${enc(id)}/video`;
