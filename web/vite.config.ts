/// <reference types="vitest/config" />
import fs from 'fs'
import path from 'path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import { playwright } from '@vitest/browser-playwright'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
    {
      name: 'fdsync-keep-placeholder',
      closeBundle() {
        fs.writeFileSync(path.resolve(__dirname, '../internal/panel/dist/.keep'), '')
      },
    },
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  // The build is embedded into fdsync-server.exe (internal/panel).
  build: {
    outDir: '../internal/panel/dist',
    emptyOutDir: true,
    // Two pages: the panel, and the sticky note windows (note.html), each
    // with its scripts' hashed names filled in by the build.
    rollupOptions: {
      input: {
        main: path.resolve(__dirname, 'index.html'),
        note: path.resolve(__dirname, 'note.html'),
      },
    },
    chunkSizeWarningLimit: 4096, // Monaco is one big, local chunk
  },
  // Pre-bundled up front so a browser test that first imports one of these
  // doesn't trigger a re-optimize mid-run (two copies of React).
  optimizeDeps: {
    include: ['@tanstack/react-virtual', '@tanstack/react-query'],
  },
  // `pnpm dev`: the API comes from a running fdsync-server (panel address).
  server: {
    proxy: { '/api': process.env.FDSYNC_PANEL ?? 'http://127.0.0.1:7444' },
  },
  test: {
    silent: 'passed-only',
    setupFiles: ['src/test-utils/setup.ts'],
    unstubEnvs: true,
    browser: {
      enabled: true,
      provider: playwright(),
      instances: [{ browser: 'chromium' }],
    },
    coverage: {
      // include: ['src/**/*.{js,jsx,ts,tsx}'], // Uncomment to expand the report to all src/**/* so untested modules appear as 0% coverage.
      exclude: [
        'src/components/ui/**',
        'src/assets/**',
        'src/tanstack-table.d.ts',
        'src/routeTree.gen.ts',
        'src/test-utils/**',
        'src/routes/**',
      ],
    },
  },
})
