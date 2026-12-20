import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'

const unique = () => randomUUID() + '@example.org'
async function register(p: Page, email: string, hr = false, password = randomUUID()) {
  await p.goto('/register')
  if (hr) await p.getByRole('radio', { name: 'HR' }).check()
  await p.getByLabel('邮箱').fill(email)
  await p.getByLabel('密码', { exact: true }).fill(password)
  await p.getByRole('button', { name: '注册并登录' }).click()
  await expect(p).toHaveURL(new RegExp(hr ? '/hr/jobs$' : '/jobs$'))
}

test('T04b login, role guard and expired session', async ({ page }) => {
  const addr = unique(),
    password = randomUUID()
  await register(page, addr, false, password)
  await page.evaluate(() => {
    history.pushState({}, '', '/hr/jobs')
    window.dispatchEvent(new PopStateEvent('popstate'))
  })
  await expect(page).toHaveURL('http://127.0.0.1:18081/jobs')
  await expect(page.getByRole('heading', { name: '校园岗位' })).toBeVisible()
  await page.getByRole('button', { name: '账号菜单' }).click()
  await page.getByRole('button', { name: '退出登录' }).click()
  await page.getByLabel('邮箱').fill(addr)
  await page.getByLabel('密码', { exact: true }).fill(password)
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.locator('.job-card').first()).toBeVisible()
  await page.route('**/api/v1/jobs/*', (r) =>
    r.fulfill({ status: 401, json: { code: 'UNAUTHENTICATED', message: '请重新登录' } }),
  )
  await page.locator('.job-card').first().click()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByText('登录已失效，请重新登录')).toBeVisible()
})

test('T04c HR publishes and edits, student sees detail, closure and deletion', async ({
  browser,
}) => {
  const hr = await browser.newPage()
  const student = await browser.newPage({ viewport: { width: 390, height: 844 } })
  try {
    await register(hr, unique(), true)
    await hr.getByRole('button', { name: '新建岗位' }).click()
    const inputs = ['前端开发实习生', '武汉', '维护活动页面', '熟悉 Vue']
    for (const [i, label] of ['岗位名称', '工作城市', '岗位职责', '任职要求'].entries())
      await hr.getByLabel(label).fill(inputs[i])
    await hr.getByRole('button', { name: '保存草稿' }).click()
    await expect(hr.getByText('前端开发实习生')).toBeVisible()
    await hr.getByRole('button', { name: '编辑' }).click()
    await hr.getByLabel('岗位名称').fill('前端开发助理')
    await hr.getByRole('button', { name: '保存修改' }).click()
    await expect(hr.getByText('前端开发助理')).toBeVisible()
    await hr.getByRole('button', { name: '上架' }).click()
    await expect(hr.getByRole('button', { name: '下架' })).toBeVisible()
    await register(student, unique())
    await student.getByRole('link', { name: /前端开发助理/ }).click()
    await expect(student.getByText('熟悉 Vue')).toBeVisible()
    expect(
      await student.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    ).toBeTruthy()
    await hr.getByRole('button', { name: '下架' }).click()
    await expect(hr.getByRole('button', { name: '上架' })).toBeVisible()
    await student.getByRole('link', { name: '返回岗位列表' }).click()
    await expect(student.locator('.job-card')).toHaveCount(1)
    await expect(student.getByText('前端开发助理')).toHaveCount(0)
    await hr.getByRole('button', { name: '更多操作' }).click()
    await hr.getByRole('button', { name: '删除', exact: true }).click()
    await hr.getByRole('button', { name: '确认删除' }).click()
    await expect(hr.getByText('还没有岗位')).toBeVisible()
  } finally {
    await student.close()
    await hr.close()
  }
})

test('student jobs recover from empty data and service outages', async ({ page }) => {
  let calls = 0
  await page.route('**/api/v1/jobs?*', (route) => {
    calls++
    if (calls === 1) return route.fulfill({ status: 503, json: { message: '服务暂时不可用' } })
    return route.fulfill({ json: { items: [], page: 1, pageSize: 20, total: 0 } })
  })
  await register(page, unique())
  await expect(page.getByRole('alert')).toContainText('服务暂时不可用')
  await page.getByRole('button', { name: '重试' }).click()
  await expect(page.getByText('目前没有开放岗位，稍后再来看看。')).toBeVisible()
})
