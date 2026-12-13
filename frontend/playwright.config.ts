import { defineConfig } from '@playwright/test'
import { API, CAMERA, OUT, SITE } from './e2e/settings.ts'

// Runs the real backend and the built site, on ports of their own so a dev server can stay up. See e2e/server.ts for
// what the backend runs against. Files end in .e2e.ts so vitest leaves them alone.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '*.e2e.ts',
  outputDir: `${OUT}/results`,
  workers: 1,
  forbidOnly: !!process.env.CI,
  use: {
    baseURL: SITE,
    trace: 'retain-on-failure',
    permissions: ['camera'],
    launchOptions: {
      args: ['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream', `--use-file-for-fake-video-capture=${CAMERA}`],
    },
  },
  webServer: [
    { command: 'node e2e/server.ts', url: `${API}/health`, timeout: 180_000 },
    {
      command: `npx vite build --outDir ${OUT}/site --emptyOutDir && npx vite preview --outDir ${OUT}/site --port ${new URL(SITE).port} --strictPort`,
      url: SITE,
      timeout: 120_000,
      env: { API_URL: API, NODE_ENV: 'production' },
    },
  ],
})
