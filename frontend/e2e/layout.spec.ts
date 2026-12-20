import { test, expect } from '@playwright/test'

test('auth forms fit narrow and desktop viewports', async ({ page }) => {
  for (const width of [320, 390, 768, 820, 1366]) {
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/register')
    await expect(page.getByRole('button', { name: '注册并登录' })).toBeVisible()
    const dimensions = await page.evaluate(() => {
      const form = document.querySelector('form')!.getBoundingClientRect()
      return { viewport: innerWidth, scroll: document.documentElement.scrollWidth, right: form.right }
    })
    expect(dimensions.viewport).toEqual(width)
    expect(dimensions.scroll).toBeLessThanOrEqual(width)
    expect(dimensions.right).toBeLessThan(width)
  }
})
