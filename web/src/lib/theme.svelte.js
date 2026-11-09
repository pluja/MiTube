import { load, store } from './storage.js';

const system = matchMedia('(prefers-color-scheme: dark)');

const stored = () => load('theme');

export const theme = $state({ value: stored() ?? (system.matches ? 'dark' : 'light') });

export function applyTheme() {
  document.documentElement.dataset.theme = theme.value;
  document.querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', theme.value === 'dark' ? '#0f0f0f' : '#ffffff');
}

export function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark';
  store('theme', theme.value);
  applyTheme();
}

system.addEventListener('change', (e) => {
  if (!stored()) { theme.value = e.matches ? 'dark' : 'light'; applyTheme(); }
});
