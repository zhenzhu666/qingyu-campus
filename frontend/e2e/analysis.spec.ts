import { test, expect } from '@playwright/test'
import { setupAnalysis, openInbox } from './analysis-fixture'

test('T11–12 HR ownership, proxied SSE, one terminal and persisted result', async ({
  request,
  page,
}) => {
  const f = await setupAnalysis(request, [{ name: '样本甲', skills: 'Go', projects: '预约事务' }])
  const path = f.entries[0].api
  for (const method of ['GET', 'POST']) {
    for (const [headers, code] of [
      [undefined, 401],
      [f.student, 403],
      [f.other, 404],
    ] as const) {
      const r = await request.fetch(path, { method, headers })
      expect(r.status()).toBe(code)
      expect(r.headers()['content-type']).toContain('application/json')
    }
  }
  const state = async () => (await request.get(path, { headers: f.hr })).json()
  expect(await state()).toMatchObject({ state: 'IDLE', model: 'mock' })
  await openInbox(page, f)
  await page.setViewportSize({ width: 375, height: 812 })
  await page.getByRole('button', { name: /样本甲/ }).click()
  const panel = page.getByRole('region', { name: 'AI 匹配分析' })
  await expect(panel).toContainText('模拟')
  const pending = page.waitForResponse(
    (r) => r.url().endsWith(path) && r.request().method() === 'POST',
  )
  await panel.getByRole('button', { name: '开始分析' }).click()
  await expect(panel).toContainText('正在请求模型', { timeout: 4000 })
  expect((await state()).state).toBe('RUNNING')
  expect((await request.post(path, { headers: f.hr })).status()).toBe(409)
  const stream = await pending
  expect(stream.headers()['content-type']).toContain('text/event-stream')
  const text = await stream.text()
  expect(text.match(/^event: .+$/gm)).toEqual([
    ...Array(4).fill('event: progress'),
    'event: result',
  ])
  await expect(panel).toContainText('建议面试问题')
  await expect(panel).toContainText('82')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
  const saved = await state()
  expect(saved.state).toBe('SUCCEEDED')
  const cached = await request.post(path, { headers: f.hr })
  expect((await cached.text()).match(/^event: .+$/gm)).toEqual(['event: result'])
  await page.reload()
  await openInbox(page, f)
  await page.getByRole('button', { name: /样本甲/ }).click()
  await expect(panel).toContainText('82')
  expect(await state()).toEqual(saved)
})

test('T12a failed model leaves the resume readable, explicit retry recovers a lost result', async ({
  page,
  request,
}) => {
  const f = await setupAnalysis(request, [{ name: '样本丁', skills: 'Go', projects: '并发预约' }])
  const path = f.entries[0].api
  expect((await (await request.get(path, { headers: f.hr })).json()).model).toBe('mock')
  let calls = 0
  await page.route('**' + path, async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    calls++
    if (calls === 1)
      return route.fulfill({
        contentType: 'text/event-stream',
        body: 'event: error\ndata: {"state":"FAILED","model":"mock","errorCode":"RATE_LIMIT"}\n\n',
      })
    const real = await route.fetch()
    expect((await real.text()).includes('event: result')).toBeTruthy()
    await route.fulfill({
      contentType: 'text/event-stream',
      body: 'event: progress\ndata: {"stage":"request"}\n\n',
    })
  })
  await openInbox(page, f)
  await page.getByRole('button', { name: /样本丁/ }).click()
  const panel = page.getByRole('region', { name: 'AI 匹配分析' })
  await panel.getByRole('button', { name: '开始分析' }).click()
  await expect(panel).toContainText('模型请求过于频繁')
  await expect(page.getByRole('dialog')).toContainText('并发预约')
  expect(calls).toBe(1)
  await panel.getByRole('button', { name: '重试分析' }).click()
  await expect(panel).toContainText('建议面试问题', { timeout: 8000 })
  expect(calls).toBe(2)
})
