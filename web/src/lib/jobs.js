// Background jobs on the server (subtitles, AI titles) report a status:
// { state: 'queued' | 'working' | 'failed' | 'done', error?, result? }.

export const working = (status) => status?.state === 'queued' || status?.state === 'working';

/** Returns the cleanup, so it can be an $effect's return value. */
export function every(busy, check, ms = 3000) {
  if (!busy) return;
  const t = setInterval(() => Promise.resolve().then(check).catch(() => {}), ms); // offline: try again next time
  return () => clearInterval(t);
}
