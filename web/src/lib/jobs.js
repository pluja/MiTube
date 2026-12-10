// Background jobs on the server (subtitles, AI titles) report a status:
// { state: 'queued' | 'working' | 'failed' | 'done', error?, result? }.

export const working = (status) => status?.state === 'queued' || status?.state === 'working';
