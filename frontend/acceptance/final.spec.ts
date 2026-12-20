import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'

const mode = process.env.W7_FINAL
const live = mode === 'one-deepseek'
const source = mode === 'source'
test('T17 two HR accounts, one student, revisions, isolation and recovery', async ({
  page,
  request,
}) => {
  expect(process.env.COMPOSE_PROJECT_NAME).toBe('qingyu-final')
  expect(['source', 'offline', 'one-deepseek']).toContain(mode)
  const docker = (...args: string[]) =>
    execFileSync('docker', args, { encoding: 'utf8', timeout: 45000 }).trim()
  const ids = ['frontend', 'web', 'logic'].map((name) => {
    const id = docker(
      'ps',
      '--no-trunc',
      '--filter',
      'label=com.docker.compose.project=qingyu-final',
      '--filter',
      'label=com.docker.compose.service=' + name,
      '--format',
      '{{.ID}}',
    )
    expect(id).toMatch(/^[a-f0-9]{64}$/)
    return id
  })
  expect(docker('port', ids[0], '80')).toBe('127.0.0.1:18087')
  expect(docker('exec', ids[2], 'printenv', 'STORAGE_DRIVER')).toBe('s3')
  expect(docker('exec', ids[2], 'printenv', 'AI_MODE')).toBe(live ? 'deepseek' : 'off')
  type Auth = { Authorization: string }
  const api = async (
    method: string,
    path: string,
    headers?: Auth,
    expected = 200,
    data?: unknown,
  ) => {
    const r = await request.fetch('/api/v1' + path, { method, headers, data, maxRetries: 0 })
    expect(r.status(), method + ' ' + path).toBe(expected)
    return r.json()
  }
  const create = async (role: string) => {
    const account = { email: randomUUID() + '@example.org', password: randomUUID() }
    const r = await api('POST', '/auth/register', undefined, 201, { ...account, role })
    return { account, headers: { Authorization: 'Bearer ' + r.token } }
  }
  const hr = await create('HR'),
    other = await create('HR'),
    student = await create('STUDENT')
  const a = hr.headers,
    b = other.headers,
    s = student.headers
  const samples = [
    {
      title: '后端开发',
      requirements: '掌握 Go、MySQL，能处理并发预约',
      file: 'resume.pdf',
      name: '林小禾',
      marker: '版本 A',
    },
    {
      title: '数据分析',
      requirements: '使用 Python 清洗数据',
      file: 'resume-alt.docx',
      name: '苏青',
      marker: '版本 B',
    },
  ]
  const jobs: string[] = []
  for (const item of samples) {
    const job = await api('POST', '/hr/jobs', a, 201, {
      title: item.title,
      city: '武汉',
      description: '校招实习',
      requirements: item.requirements,
    })
    jobs.push('/jobs/' + job.id)
    await api('PATCH', '/hr/jobs/' + job.id, a, 200, { status: 'OPEN' })
    expect((await api('GET', '/jobs/' + job.id, s)).requirements).toBe(item.requirements)
  }
  const entries: string[] = []
  let revision = 0
  for (const [i, m] of samples.entries()) {
    const path = jobs[i] + '/applications'
    const r = await request.post('/api/v1/me/resume/upload', {
      headers: s,
      multipart: {
        revision: String(revision),
        file: {
          name: m.file,
          buffer: readFileSync('../scripts/fixtures/' + m.file),
          mimeType: 'application/octet-stream',
        },
      },
    })
    expect(r.status()).toBe(200)
    const draft = await r.json()
    expect(draft.draft.fields.name).toBe(m.name)
    if (i === 0) expect((await api('POST', path, s, 409)).code).toBe('RESUME_REQUIRED')
    const fields = {
      ...draft.draft.fields,
      projects: draft.draft.fields.projects + '（' + m.marker + '）',
    }
    const edit = await api('PUT', '/me/resume/draft', s, 200, { fields, revision: draft.revision })
    revision = (await api('POST', '/me/resume/confirm', s, 200, { revision: edit.revision }))
      .revision
    const record = await api('POST', path, s, 201, { revision })
    entries.push('/hr' + path + '/' + record.id)
    expect((await api('POST', path, s, 409, { revision })).code).toBe('ALREADY_APPLIED')
  }
  const path = entries[0] + '/analysis'
  await api('GET', entries[0], b, 404)
  await api('GET', path, b, 404)
  await api('POST', path, b, 404)
  await api('POST', path, s, 403)
  const initial = await api('GET', path, a)
  expect(initial.state).toBe('IDLE')
  expect(initial.model).toBe(live ? 'deepseek-flash' : '')
  console.log('T17 draft=409 duplicate=409 foreign HR=404 student AI=403 no prior analysis')
  await api('PATCH', '/hr' + jobs[0], a, 200, { requirements: '已更新的要求' })
  for (const [i, m] of samples.entries()) {
    const d = await api('GET', entries[i], a)
    expect(d.job.requirements).toBe(m.requirements)
    expect(d.resume.fields.projects).toContain(m.marker)
    expect(d.resume.filename).toBe(m.file)
  }
  const signIn = async () => {
    await page.goto('/login')
    await page.getByLabel('邮箱').fill(hr.account.email)
    await page.getByLabel('密码', { exact: true }).fill(hr.account.password)
    await page.getByRole('button', { name: '登录' }).click()
    await page
      .locator('.hr-row')
      .filter({ hasText: samples[0].title })
      .getByRole('link', { name: /收到的投递/ })
      .click()
    await page.getByRole('button', { name: /林小禾/ }).click()
    await expect(page.getByRole('dialog')).toContainText(samples[0].marker)
  }
  const panel = page.getByRole('region', { name: 'AI 匹配分析' })
  let posts = 0
  await page.route('**/applications/*/analysis', async (route) => {
    if (route.request().method() === 'POST' && (!live || ++posts > 1)) return route.abort()
    return route.continue()
  })
  await signIn()
  if (live) {
    await expect(panel).toContainText('deepseek-flash')
    const pending = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith(path),
      { timeout: 60000 },
    )
    await panel.getByRole('button', { name: '开始分析' }).click()
    const response = await pending
    expect(response.headers()['content-type']).toContain('text/event-stream')
    const frames = (await response.text()).trim().split(/\r?\n\r?\n/)
    expect(frames.map((f) => f.split('\n')[0])).toEqual([
      ...Array(4).fill('event: progress'),
      'event: result',
    ])
    const saved = JSON.parse(frames[4].split('data: ')[1])
    expect(saved.state).toBe('SUCCEEDED')
    expect(saved.result.score).toBeGreaterThanOrEqual(0)
    expect(saved.result.score).toBeLessThanOrEqual(100)
    expect(Array.isArray(saved.result.highlights) && Array.isArray(saved.result.gaps)).toBeTruthy()
    expect(saved.result.questions.length).toBeGreaterThan(0)
    await expect(panel).toContainText(saved.result.questions[0])
    expect(await api('GET', path, a)).toEqual(saved)
    console.log(
      'T17 saved model=' +
        saved.model +
        ' score=' +
        saved.result.score +
        ' ms=' +
        saved.elapsedMs +
        ' input=' +
        saved.inputTokens +
        ' output=' +
        saved.outputTokens +
        ' progress=4 result=1',
    )
  } else {
    await expect(panel).toContainText('当前未启用模型')
    expect((await api('POST', path, a, 503)).code).toBe('MODEL_NOT_CONFIGURED')
  }
  const before = await api('GET', path, a)
  for (const j of jobs) {
    expect((await api('DELETE', '/hr' + j, a, 409)).code).toBe('JOB_HAS_APPLICATIONS')
    await api('PATCH', '/hr' + j, a, 200, { status: 'CLOSED' })
    await api('GET', j, s, 404)
  }
  const open = await api('GET', '/jobs', s)
  expect(open.items.some((j: { id: string }) => jobs.includes('/jobs/' + j.id))).toBe(false)
  if (!source) {
    const started = () => ids.map((id) => docker('inspect', '--format', '{{.State.StartedAt}}', id))
    const old = started()
    docker('restart', ...ids)
    started().forEach((stamp, i) => expect(stamp).not.toBe(old[i]))
    await expect
      .poll(
        async () => {
          try {
            return (await request.get('/healthz', { timeout: 2000 })).status()
          } catch {
            return 0
          }
        },
        { timeout: 45000 },
      )
      .toBe(200)
  }
  await signIn()
  if (live) await expect(panel).toContainText(before.result.questions[0])
  else await expect(panel).toContainText('当前未启用模型')
  expect(await api('GET', path, a)).toEqual(before)
  expect(posts).toBe(live ? 1 : 0)
  const history = await api('GET', '/me/applications', s)
  expect(history.total).toBe(2)
  for (const [i, m] of samples.entries()) {
    const app = await api('GET', '/me/applications/' + entries[i].split('/').pop(), s)
    expect(app.status).toBe('VIEWED')
    expect(app.resume.fields.projects).toContain(m.marker)
    expect(app.job.requirements).toBe(m.requirements)
    const file = await request.get('/api/v1' + entries[i] + '/file', { headers: a })
    expect((await file.body()).equals(readFileSync('../scripts/fixtures/' + m.file))).toBeTruthy()
  }
  console.log(
    'T17 ' +
      mode +
      ' two original files match; protected deletion=409; closed jobs hidden; two histories VIEWED; restart=' +
      !source,
  )
})
