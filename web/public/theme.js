// Set the theme before first paint to avoid a white flash in dark mode.
try {
  var t = localStorage.getItem('mitube.theme') ||
    (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  document.documentElement.dataset.theme = t;
} catch (e) {}
