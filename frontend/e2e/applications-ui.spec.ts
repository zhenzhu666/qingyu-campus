import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
test('T07–T10 students apply with a confirmed version and HR sees the submitted snapshot', async ({
  browser,
  request,
}) => {
  const hr = await browser.newPage()
  const student = await browser.newPage({ viewport: { width: 375, height: 812 } })
  const button = (p: Page, name: string) => p.getByRole('button', { name, exact: true })
  const link = (p: Page, name: string) => p.getByRole('link', { name })
  const account = { email: randomUUID() + '@example.org', password: randomUUID() }
  const registered = await request.post('/api/v1/auth/register', {
    data: { ...account, role: 'HR' },
  })
  const headers = { Authorization: 'Bearer ' + (await registered.json()).token }
  const title = '测试开发工程师 ' + randomUUID().slice(0, 6)
  const draft = await request.post('/api/v1/hr/jobs', {
    headers,
    data: { title, city: '武汉', description: '产品测试', requirements: '熟悉 Go' },
  })
  const path = '/api/v1/hr/jobs/' + (await draft.json()).id
  try {
    expect((await request.patch(path, { headers, data: { status: 'OPEN' } })).ok()).toBeTruthy()
    await student.goto('/register')
    await student.getByLabel('邮箱').fill(randomUUID() + '@example.org')
    await student.getByLabel('密码', { exact: true }).fill(randomUUID())
    await button(student, '注册并登录').click()
    await link(student, title).click()
    await expect(link(student, '去完善简历')).toBeVisible()
    await link(student, '去完善简历').click()
    await student.locator('input[type=file]').setInputFiles('../scripts/fixtures/resume.pdf')
    await expect(student.getByLabel('姓名')).toHaveValue('林小禾')
    await button(student, '确认简历').click()
    await expect(student.getByText('已确认为正式版')).toBeVisible()
    await student.locator('input[type=file]').setInputFiles('../scripts/fixtures/resume-alt.docx')
    await expect(student.getByLabel('姓名')).toHaveValue('苏青')
    await link(student, '校园岗位').click()
    await link(student, title).click()
    await expect(student.getByText(/草稿.*不会/)).toBeVisible()
    await button(student, '投递简历').click()
    const confirm = student.getByRole('dialog')
    await expect(confirm).toContainText('林小禾')
    await expect(confirm).toContainText('resume.pdf')
    await button(student, '取消').click()
    await expect(button(student, '投递简历')).toBeEnabled()
    await button(student, '投递简历').click()
    await button(student, '确认投递').click()
    await expect(student.getByText('已投递', { exact: true })).toBeVisible()
    await link(student, '我的投递').first().click()
    await expect(student.getByText('待查看', { exact: true })).toBeVisible()
    await student.getByRole('button', { name: new RegExp(title) }).click()
    await expect(student.getByRole('dialog')).toContainText('校园自习室预约系统')
    expect(
      await student.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    ).toBeTruthy()
    await student.keyboard.press('Escape')
    await hr.goto('/login')
    await hr.getByLabel('邮箱').fill(account.email)
    await hr.getByLabel('密码', { exact: true }).fill(account.password)
    await button(hr, '登录').click()
    await expect(button(hr, '删除')).toBeDisabled()
    await hr.setViewportSize({ width: 375, height: 812 })
    expect(await hr.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
    await hr
      .locator('.hr-row')
      .getByRole('link', { name: /收到的投递/ })
      .click()
    await expect(hr.locator('.record').getByText('待查看', { exact: true })).toBeVisible()
    await hr.getByRole('button', { name: /林小禾/ }).click()
    await expect(hr.getByRole('dialog')).toContainText('熟悉 Go')
    expect(await hr.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy()
    const [download] = await Promise.all([
      hr.waitForEvent('download'),
      button(hr, '下载投递原件').click(),
    ])
    expect(
      readFileSync(await download.path()).equals(readFileSync('../scripts/fixtures/resume.pdf')),
    ).toBeTruthy()
    await button(student, '刷新').click()
    await expect(student.getByText('已查看', { exact: true })).toBeVisible()
    await link(student, '校园岗位').click()
    await link(student, title).click()
    await expect(student.getByText('已投递', { exact: true })).toBeVisible()
    await expect(button(student, '投递简历')).toHaveCount(0)
  } finally {
    await request.patch(path, { headers, data: { status: 'CLOSED' } })
    await student.close()
    await hr.close()
  }
})
