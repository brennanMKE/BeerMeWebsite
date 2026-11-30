import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// In development, Vite serves the app on :5173 and proxies data, feeds and
// images to the Go server on :8080. The production build is embedded in Go.
const backend = process.env.BACKEND ?? 'http://127.0.0.1:8090';

export default defineConfig({
  plugins: [svelte()],
  // Tests mount components in jsdom, so they need Svelte's browser build.
  resolve: process.env.VITEST ? { conditions: ['browser'] } : undefined,
  build: { outDir: 'dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: {
    proxy: {
      '/api': backend,
      '/media': backend,
      '^/[a-z0-9-]+/(ical|rss|atom|events|events\\.json|events/.*)$': backend,
    },
  },
  test: { environment: 'jsdom' },
});
