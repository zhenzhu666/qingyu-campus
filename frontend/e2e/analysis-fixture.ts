import { expect, type APIRequestContext, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
export async function setupAnalysis(
  request: APIRequestContext,
  samples: { name: string; skills: string; projects: string }[],
) {
  const credentials = () => ({ email: randomUUID() + '@example.org', password: randomUUID() })
  const login = credentials()
  type Headers = { Authorization: string }
  async function api(method: string, path: string, headers?: Headers, data?: unknown) {
    const r = await request.fetch('/api/v1' + path, { method, headers, data })
    expect(r.ok(), method + ' ' + path + ' ' + r.status()).toBeTruthy()
    return r.json()
  }
  async function register(role: string, account = credentials()) {
    const r = await api('POST', '/auth/register', undefined, { role, ...account })
    return { Authorization: 'Bearer ' + r.token }
  }
  const hr = await register('HR', login),
    other = await register('HR')
  const j = await api('POST', '/hr/jobs', hr, {
    title: '后端开发实习生',
    city: '武汉',
    description: '开发校园预约系统',
    requirements: '掌握 Go、MySQL，能够使用事务处理并发预约。',
  })
  const job = '/jobs/' + j.id
  await api('PATCH', '/hr' + job, hr, { status: 'OPEN' })
  const entries: { api: string; name: string }[] = []
  let student: Headers
  try {
    for (const sample of samples) {
      student = await register('STUDENT')
      const upload = await request.post('/api/v1/me/resume/upload', {
        headers: student,
        multipart: {
          revision: '0',
          file: {
            name: 'resume.pdf',
            buffer: readFileSync('../scripts/fixtures/resume.pdf'),
            mimeType: 'application/pdf',
          },
        },
      })
      expect(upload.ok()).toBeTruthy()
      const fields = {
        email: 'sample@example.org',
        education: '',
        phone: '',
        school: '',
        major: '',
        ...sample,
      }
      await api('PUT', '/me/resume/draft', student, { revision: 1, fields })
      await api('POST', '/me/resume/confirm', student, { revision: 2 })
      const a = await api('POST', job + '/applications', student, { revision: 3 })
      entries.push({
        api: '/api/v1/hr' + job + '/applications/' + a.id + '/analysis',
        name: sample.name,
      })
    }
  } finally {
    await api('PATCH', '/hr' + job, hr, { status: 'CLOSED', requirements: '已变更为其他要求' })
  }
  return { hr, other, student: student!, entries, login }
}
export async function openInbox(page: Page, f: Awaited<ReturnType<typeof setupAnalysis>>) {
  await page.goto('/login')
  await page.getByLabel('邮箱').fill(f.login.email)
  await page.getByLabel('密码', { exact: true }).fill(f.login.password)
  await page.getByRole('button', { name: '登录' }).click()
  await page
    .locator('.hr-row')
    .getByRole('link', { name: /收到的投递/ })
    .click()
}
