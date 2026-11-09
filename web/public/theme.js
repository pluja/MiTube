// Set the theme before first paint to avoid a white flash in dark mode.
// Reads the same setting as src/lib/theme.svelte.js (JSON via lib/storage.js).
try {
  var saved = localStorage.getItem('mitube.theme');
  try { saved = JSON.parse(saved); } catch (e) {} // older versions stored it unquoted
  document.documentElement.dataset.theme = saved ||
    (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
} catch (e) {}
