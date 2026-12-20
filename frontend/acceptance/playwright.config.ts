import { defineConfig } from '@playwright/test'
import base from '../playwright.config'

const source = process.env.W7_FINAL === 'source'
export default defineConfig({
  ...base,
  testDir: '.',
  testMatch: 'final.spec.ts',
  workers: 1,
  retries: 0,
  repeatEach: 1,
  timeout: 160000,
  use: { ...base.use, baseURL: 'http://127.0.0.1:' + (source ? '5173' : '18087') },
  webServer: source
    ? [
        {
          command: 'go run ./logic-service/cmd/logic',
          cwd: '../..',
          port: 50051,
          reuseExistingServer: false,
          timeout: 90000,
        },
        {
          command: 'go run ./web/cmd/web',
          cwd: '../..',
          url: 'http://127.0.0.1:8080/healthz',
          reuseExistingServer: false,
          timeout: 90000,
        },
        {
          command: 'npm.cmd --prefix frontend run dev -- --strictPort',
          cwd: '../..',
          url: 'http://127.0.0.1:5173/',
          reuseExistingServer: false,
          timeout: 60000,
        },
      ]
    : undefined,
})
