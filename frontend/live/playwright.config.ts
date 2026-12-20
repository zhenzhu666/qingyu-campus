import { defineConfig } from '@playwright/test'
import config from '../playwright.config'
export default defineConfig({
  ...config,
  testDir: '.',
  testMatch: 'analysis.live.ts',
  workers: 1,
  retries: 0,
  repeatEach: 1,
  timeout: 200000,
})
