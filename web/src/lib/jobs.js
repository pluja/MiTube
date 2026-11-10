// Background jobs on the server (subtitles, AI titles) report a status:
// { state: 'queued' | 'working' | 'failed' | 'done', error?, result? }.

export const working = (status) => status?.state === 'queued' || status?.state === 'working';

/** For $effect: call check every few seconds while `busy` is true; returns the cleanup. */
export function every(busy, check, ms = 3000) {
  if (!busy) return;
  const t = setInterval(check, ms);
  return () => clearInterval(t);
}
