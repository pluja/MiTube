/** What the quality menu offers: the full video, and the small copy when there is one. */
export function qualities(video) {
  if (!video.lite) return [];
  const exact = !video.web && video.width && video.height ? `${Math.min(video.width, video.height)}p` : '';
  return [
    { id: 'full', label: 'Full quality', detail: exact },
    { id: 'lite', label: '720p', detail: 'Faster on slow connections' },
  ];
}
