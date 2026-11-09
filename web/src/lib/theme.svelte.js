const KEY = 'mitube.theme';
const system = matchMedia('(prefers-color-scheme: dark)');

function stored() {
  try { return localStorage.getItem(KEY); } catch { return null; }
}

export const theme = $state({ value: stored() ?? (system.matches ? 'dark' : 'light') });

export function applyTheme() {
  document.documentElement.dataset.theme = theme.value;
  document.querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', theme.value === 'dark' ? '#0f0f0f' : '#ffffff');
}

export function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark';
  try { localStorage.setItem(KEY, theme.value); } catch {}
  applyTheme();
}

system.addEventListener('change', (e) => {
  if (!stored()) { theme.value = e.matches ? 'dark' : 'light'; applyTheme(); }
});
