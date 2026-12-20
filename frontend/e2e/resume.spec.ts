import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
const fixture = (name: string) => '../scripts/fixtures/' + name
test('T06b edit, confirm, new login, reupload, stale tab recovery and narrow screen', async ({
  page,
  context,
}) => {
  const email = randomUUID() + '@example.org',
    password = randomUUID()
  async function visit(p: Page, register = false) {
    await p.goto(register ? '/register' : '/login')
    await p.getByLabel('邮箱').fill(email)
    await p.getByLabel('密码', { exact: true }).fill(password)
    await p.getByRole('button', { name: register ? '注册并登录' : '登录', exact: true }).click()
    await p.getByRole('link', { name: '我的简历' }).click()
    await expect(p.getByRole('heading', { name: '我的简历' })).toBeVisible()
  }
  await visit(page, true)
  const upload = page.locator('input[type=file]')
  await upload.setInputFiles(fixture('resume.pdf'))
  await expect(page.getByLabel('姓名')).toHaveValue('林小禾')
  await page.getByLabel('项目经历').fill('自习室预约平台')
  await page.getByRole('button', { name: '保存草稿' }).click()
  await expect(page.getByText('草稿已保存', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '确认简历' }).click()
  await expect(page.getByText('已确认为正式版', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '账号菜单' }).click()
  await page.getByRole('button', { name: '退出登录' }).click()
  await visit(page)
  await expect(page.getByLabel('项目经历')).toHaveValue('自习室预约平台')
  const stale = await context.newPage()
  await visit(stale)
  await expect(stale.getByLabel('姓名')).toHaveValue('林小禾')
  await upload.setInputFiles(fixture('resume-alt.docx'))
  await expect(page.getByLabel('姓名')).toHaveValue('苏青')
  const preview = page.locator('details')
  await expect(preview.locator('summary')).toBeVisible()
  await preview.locator('summary').click()
  await expect(preview).toContainText('自习室预约平台')
  await preview.locator('summary').click()
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: '下载正式版原件' }).click(),
  ])
  expect(readFileSync(await download.path()).equals(readFileSync(fixture('resume.pdf')))).toBe(true)
  await stale.getByLabel('姓名').fill('我在旧页面的修改')
  await stale.getByRole('button', { name: '保存草稿' }).click()
  await expect(stale.getByRole('alert')).toContainText('其他页面更新')
  await expect(stale.getByLabel('姓名')).toHaveValue('我在旧页面的修改')
  stale.once('dialog', (d) => d.accept())
  await stale.getByRole('button', { name: '重新加载' }).click()
  await expect(stale.getByLabel('姓名')).toHaveValue('苏青')
  await stale.close()
  await page.setViewportSize({ width: 375, height: 812 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375)
  await upload.setInputFiles({
    name: 'fake.pdf',
    mimeType: 'application/pdf',
    buffer: Buffer.from('broken'),
  })
  await expect(page.getByRole('alert')).toContainText('未加密')
  await expect(page.getByLabel('姓名')).toHaveValue('苏青')
  await upload.setInputFiles(fixture('scan.pdf'))
  await expect(page.getByText(/未提取到文字/)).toBeVisible()
  await page.getByRole('button', { name: '确认简历' }).click()
  await expect(page.getByRole('alert')).toContainText('姓名')
  await page.getByLabel('姓名').fill('补录学生')
  await page.getByLabel('邮箱').fill('student@example.org')
  await page.getByRole('button', { name: '确认简历' }).click()
  await expect(page.getByText('已确认为正式版', { exact: true })).toBeVisible()
})
