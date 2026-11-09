import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// In development, Vite serves the UI and forwards API/media calls to the
// Go server (run it with: bin/mitube -library dev-library).
// changeOrigin: false keeps the browser's Host header, so the server's
// same-origin (CSRF) check sees Origin and Host match, as in production.
const backend = { target: 'http://localhost:8080', changeOrigin: false };

export default defineConfig({
  plugins: [svelte()],
  server: {
    proxy: { '/api': backend, '/media': backend },
  },
  build: { emptyOutDir: true, target: 'es2022' },
});
