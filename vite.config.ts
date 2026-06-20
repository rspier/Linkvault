import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import path from 'path';
import {defineConfig} from 'vite';
import { execSync } from 'child_process';

export default defineConfig(() => {
  let commitHash = 'unknown';
  let isDirty = false;
  const buildTimestamp = new Date().toISOString();

  try {
    commitHash = execSync('git rev-parse --short HEAD').toString().trim();
    const status = execSync('git status --porcelain -uno').toString().trim();
    isDirty = status.length > 0;
  } catch (e) {
    console.warn('Failed to get git info:', e);
  }

  return {
    base: './',
    plugins: [react(), tailwindcss()],
    define: {
      __COMMIT_HASH__: JSON.stringify(commitHash),
      __IS_DIRTY__: isDirty,
      __BUILD_TIMESTAMP__: JSON.stringify(buildTimestamp),
    },
    resolve: {
      alias: {
        '@': path.resolve(__dirname, '.'),
      },
    },
    server: {
      // HMR is disabled in AI Studio via DISABLE_HMR env var.
      // Do not modifyâ€”file watching is disabled to prevent flickering during agent edits.
      hmr: process.env.DISABLE_HMR !== 'true',
      // Disable file watching when DISABLE_HMR is true to save CPU during agent edits.
      watch: process.env.DISABLE_HMR === 'true' ? null : {},
      proxy: {
        '/api': {
          target: 'http://localhost:8080',
          changeOrigin: true
        }
      }
    },
  };
});
