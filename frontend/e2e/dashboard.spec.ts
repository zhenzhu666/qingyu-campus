import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { setupAnalysis } from './analysis-fixture'
async function noOverflow(page: Page) {
  for (const width of [320, 390, 768, 960, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
      String(width),
    ).toBeLessThanOrEqual(width)
  }
}
test('P8 筛选在分页前生效，统计不随筛选或翻页减少', async ({ request, page }) => {
  const account = { email: randomUUID() + '@example.org', password: randomUUID() }
  const register = await request.post('/api/v1/auth/register', { data: { ...account, role: 'HR' } })
  const headers = { Authorization: 'Bearer ' + (await register.json()).token }
  const name = '后端工程师 ' + randomUUID().slice(0, 8)
  const opened: string[] = []
  try {
    for (let i = 0; i < 7; i++) {
      const r = await request.post('/api/v1/hr/jobs', {
        headers,
        data: {
          title: name + ' ' + i,
          city: i === 0 ? '杭州' : '成都',
          description: '预约系统',
          requirements: 'Go、MySQL ' + (i === 0 ? 'WebSocket Vue3' : 'HTTP'),
        },
      })
      expect(r.status()).toBe(201)
      const path = '/api/v1/hr/jobs/' + (await r.json()).id
      if (i < 6) {
        opened.push(path)
        expect((await request.patch(path, { headers, data: { status: 'OPEN' } })).ok()).toBeTruthy()
      }
    }
    await page.goto('/login')
    await page.getByLabel('邮箱').fill(account.email)
    await page.getByLabel('密码', { exact: true }).fill(account.password)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    const stats = page.locator('.stat strong')
    await expect(stats).toHaveText(['7', '6', '0', '0'])
    await expect(page.locator('.hr-row')).toHaveCount(5)
    await noOverflow(page)
    await page.getByRole('tab', { name: '招聘中' }).click()
    await page.getByLabel('搜索岗位', { exact: true }).fill(name + ' 0')
    await expect(page.locator('.hr-row')).toHaveCount(1)
    await expect(page.locator('.hr-row')).toContainText('杭州')
    await expect(stats).toHaveText(['7', '6', '0', '0'])
    await page.goto('/register')
    await page.getByLabel('邮箱').fill(randomUUID() + '@example.org')
    await page.getByLabel('密码', { exact: true }).fill(randomUUID())
    await page.getByRole('button', { name: '注册并登录' }).click()
    await expect(page.locator('.job-card').first()).toBeVisible()
    await noOverflow(page)
    await page.getByLabel('搜索岗位名称或技能').fill(name)
    await page.getByRole('button', { name: '搜索岗位' }).click()
    await expect(page.locator('.job-card')).toHaveCount(6)
    await page.getByLabel('排序').selectOption('old')
    await expect(page.locator('.job-card').first()).toContainText(name + ' 0')
    await page.getByLabel('城市').selectOption('杭州')
    await page.getByLabel('岗位类别').selectOption('后端')
    await page.getByLabel('搜索岗位名称或技能').fill('WebSocket')
    await page.getByRole('button', { name: '搜索岗位' }).click()
    await expect(page.locator('.job-card')).toHaveCount(1)
    await expect(page.locator('.job-card')).toContainText(name + ' 0')
    await expect(page.locator('.job-card .skill').last()).toHaveText('Vue3')
    await page.getByLabel('搜索岗位名称或技能').fill('Vue3')
    await page.getByRole('button', { name: '搜索岗位' }).click()
    await expect(page.locator('.job-card')).toContainText(name + ' 0')
    await page.locator('.job-card').click()
    await page.getByRole('link', { name: '返回岗位列表' }).click()
    await expect(page.locator('.job-card')).toHaveCount(1)
    await expect(page.getByLabel('搜索岗位名称或技能')).toHaveValue('Vue3')
    await page.getByLabel('岗位类别').selectOption('数据')
    await expect(page.getByText(/没有匹配的岗位/)).toBeVisible()
    await page.getByRole('button', { name: '清空筛选' }).click()
    await expect(page.locator('.job-card').first()).toBeVisible()
  } finally {
    for (const path of opened) await request.patch(path, { headers, data: { status: 'CLOSED' } })
  }
})

test('P8 HR 总收件箱归属、姓名状态筛选、跨页计数和已读同步', async ({ page, request }) => {
  const f = await setupAnalysis(
    request,
    ['甲', '乙'].map((name) => ({ name: '同学' + name, skills: 'Go', projects: '预约' })),
  )
  const path = '/api/v1/hr/applications'
  expect((await request.get(path, { headers: f.student })).status()).toBe(403)
  expect((await (await request.get(path, { headers: f.other })).json()).total).toBe(0)
  const get = async (url: string, headers = f.hr) =>
    (await request.get('/api/v1' + url, { headers })).json()
  expect((await get('/hr/jobs')).stats).toEqual({ total: 1, open: 0, received: 2, pending: 2 })
  expect((await get('/hr/applications?pageSize=1')).total).toBe(2)
  expect((await get('/me/applications', f.student)).viewed).toBe(0)
  await page.goto('/login')
  await page.getByLabel('邮箱').fill(f.login.email)
  await page.getByLabel('密码', { exact: true }).fill(f.login.password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await page.getByRole('navigation').getByRole('link', { name: '收到的投递' }).click()
  await expect(page.locator('.record')).toHaveCount(2)
  await noOverflow(page)
  await page.getByLabel('搜索姓名').fill('乙')
  await page.getByRole('button', { name: '搜索', exact: true }).click()
  await expect(page.locator('.record')).toHaveCount(1)
  await page.getByRole('button', { name: /同学乙/ }).click()
  await expect(page.getByRole('dialog')).toContainText('预约')
  await expect(page.getByRole('button', { name: '开始分析' })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByLabel('投递状态').selectOption('SUBMITTED')
  await expect(page.getByText(/没有符合条件的投递/)).toBeVisible()
  expect((await get('/hr/jobs')).stats.pending).toBe(1)
  expect((await get('/me/applications', f.student)).viewed).toBe(1)
})
