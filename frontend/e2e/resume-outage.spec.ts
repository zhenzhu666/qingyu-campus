import { test, expect } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'

test('T05 test store outage, recovery and one row after reupload', async ({ page, baseURL }) => {
  test.skip(process.env.W7_VERIFY_OUTAGE !== '1', 'Run with verify-p3.ps1 on the isolated stack')
  test.setTimeout(120000)
  expect(baseURL).toBe('http://127.0.0.1:18081')
  const compose = (...args: string[]) =>
    execFileSync(
      'docker',
      ['compose', '-f', 'compose.yaml', '--env-file', 'scripts/verify.env', '-p', 'qingyu-verify', ...args],
      { cwd: '..', encoding: 'utf8', timeout: 50000 },
    ).trim()
  const email = randomUUID() + '@example.org'
  await page.goto('/register')
  await page.getByLabel('邮箱').fill(email)
  await page.getByLabel('密码', { exact: true }).fill(randomUUID())
  await page.getByRole('button', { name: '注册并登录' }).click()
  await page.getByRole('link', { name: '我的简历' }).click()
  const picker = page.locator('input[type=file]')
  const first = '../scripts/fixtures/resume.docx',
    second = '../scripts/fixtures/resume-alt.pdf'
  await picker.setInputFiles(first)
  await expect(page.getByLabel('姓名')).toHaveValue('林小禾')
  await page.getByRole('button', { name: '确认简历' }).click()
  await expect(page.getByText('已确认为正式版')).toBeVisible()
  const state = () =>
    compose(
      'exec',
      '-T',
      'db',
      'mysql',
      '--defaults-extra-file=/dev/shm/mysql-client.cnf',
      'jobportal_test',
      '-Nse',
      `SELECT count(*),max(revision),count(draft_key),count(confirmed_key) FROM resumes JOIN users ON resumes.student_id=users.id WHERE email='${email}'`,
    )
  expect(state()).toBe('1\t2\t0\t1')
  try {
    compose('stop', 'objects')
    const failure = page.waitForResponse((r) => r.url().endsWith('/me/resume/upload'))
    await picker.setInputFiles(second)
    expect((await failure).status()).toBe(503)
    await expect(page.getByRole('alert')).toContainText('重试')
    await expect(page.getByLabel('姓名')).toHaveValue('林小禾')
    expect(state()).toBe('1\t2\t0\t1')
  } finally {
    compose('up', '--no-build', '--no-deps', '-d', '--wait', '--wait-timeout', '40', 'objects')
  }
  await picker.setInputFiles(second)
  await expect(page.getByLabel('姓名')).toHaveValue('苏青')
  expect(state()).toBe('1\t3\t1\t1')
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: '下载正式版原件' }).click(),
  ])
  expect(readFileSync(await download.path()).equals(readFileSync(first))).toBe(true)
})
