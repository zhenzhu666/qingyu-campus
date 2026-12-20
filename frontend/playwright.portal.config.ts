import { defineConfig } from '@playwright/test'
import base from './playwright.config'
const mode = process.env.W7_PORTAL_RUN
const port = mode === 'source' ? 15173 : mode === 'obs-deepseek-once' ? 18082 : 18081
export default defineConfig({
  ...base,
  webServer:
    mode === 'source'
      ? [
          {
            command: '..\\.tools\\p6\\logic.exe',
            port: 50051,
            reuseExistingServer: false,
            env: {
              DB_ADDR: '127.0.0.1:13307',
              DB_NAME: 'jobportal_test',
              STORAGE_DRIVER: 's3',
              S3_ADDR: '127.0.0.1:19001',
              AI_MODE: 'mock',
              SECRET_DIR: '../.secrets',
              LOGIC_ADDR: '127.0.0.1:50051',
            },
          },
          {
            command: '..\\.tools\\p6\\web.exe',
            url: 'http://127.0.0.1:8080/healthz',
            reuseExistingServer: false,
            env: {
              SECRET_DIR: '../.secrets',
              WEB_ADDR: '127.0.0.1:8080',
              LOGIC_ADDR: '127.0.0.1:50051',
            },
          },
          {
            command:
              'node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 15173 --strictPort',
            url: 'http://127.0.0.1:15173/',
            reuseExistingServer: false,
          },
        ]
      : undefined,
  testMatch: 'portal.spec.ts',
  retries: 0,
  repeatEach: 1,
  workers: 1,
  use: { ...base.use, baseURL: 'http://127.0.0.1:' + port },
})
