import { defineConfig } from 'vite';

// Output goes straight into the Go embed directory.
export default defineConfig({
  esbuild: { jsx: 'automatic', jsxImportSource: 'preact' },
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
    target: 'es2019', // Android TV WebViews
    assetsInlineLimit: 0,
  },
  server: { proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false } } },
});
