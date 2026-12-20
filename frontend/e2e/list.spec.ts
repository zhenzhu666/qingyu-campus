import { test, expect } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import path from 'node:path'
import { randomUUID } from 'node:crypto'
function setTitle(title: string) {
  execFileSync(
    'docker',
    [
      'compose',
      '--env-file',
      'scripts/verify.env',
      'exec',
      '-T',
      'db',
      'mysql',
      '--defaults-extra-file=/dev/shm/mysql-client.cnf',
      '--default-character-set=utf8mb4',
      'jobportal_test',
      '-Nse',
      "UPDATE jobs SET title='" +
        title +
        "' WHERE status='OPEN' AND hr_id=(SELECT id FROM users WHERE email='campus@example.invalid')",
    ],
    { cwd: path.resolve('..') },
  )
}
test('T03 open jobs reflect SQL updates', async ({ page }) => {
  const title = 'Go 后端开发实习生'
  const email = randomUUID() + '@example.org',
    password = randomUUID()
  await page.goto('/register')
  await page.getByLabel('邮箱').fill(email)
  await page.getByLabel('密码', { exact: true }).fill(password)
  await page.getByRole('button', { name: '注册并登录' }).click()
  await expect(page.locator('.job-card')).toHaveCount(1)
  await expect(page.getByRole('heading', { name: title })).toBeVisible()
  try {
    setTitle('P1 数据更新验证')
    await page.reload()
    await expect(page).toHaveURL(/\/login$/)
    await page.getByLabel('邮箱').fill(email)
    await page.getByLabel('密码', { exact: true }).fill(password)
    await page.getByRole('button', { name: '登录', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'P1 数据更新验证' })).toBeVisible()
  } finally {
    setTitle(title)
  }
})
