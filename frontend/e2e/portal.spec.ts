import { test, expect, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'

const mode = process.env.W7_PORTAL_RUN
const live = mode === 'obs-deepseek-once'
const source = mode === 'source'
const button = (p: Page, name: string) => p.getByRole('button', { name, exact: true })
const link = (p: Page, name: string) => p.getByRole('link', { name, exact: true })
const account = () => ({ email: randomUUID() + '@example.org', password: randomUUID() })

async function sign(p: Page, user: ReturnType<typeof account>, hr: boolean, create: boolean) {
  await p.goto(create ? '/register' : '/login')
  if (create && hr) await p.getByRole('radio', { name: 'HR' }).check()
  await p.getByLabel('邮箱').fill(user.email)
  await p.getByLabel('密码', { exact: true }).fill(user.password)
  await button(p, create ? '注册并登录' : '登录').click()
  await expect(p).toHaveURL(new RegExp(hr ? '/hr/jobs$' : '/jobs$'))
}
function restart() {
  const project = live ? 'qingyu-obs' : 'qingyu-verify'
  const docker = (...args: string[]) =>
    execFileSync('docker', args, { encoding: 'utf8', timeout: 60000 }).trim()
  const services = ['logic', 'web', 'frontend']
  const ids = services.map((s) => {
    const id = docker(
      'ps',
      '--no-trunc',
      '--filter',
      'label=com.docker.compose.project=' + project,
      '--filter',
      'label=com.docker.compose.service=' + s,
      '--format',
      '{{.ID}}',
    )
    expect(id).toMatch(/^[a-f0-9]{64}$/)
    return id
  })
  const started = () => ids.map((id) => docker('inspect', '--format', '{{.State.StartedAt}}', id))
  const before = started()
  docker('restart', ...ids)
  for (const [index, t] of started().entries()) expect(t).not.toBe(before[index])
}

test('T14 two immutable applications, one analysis, restart and byte-for-byte recovery', async ({
  browser,
  baseURL,
  request,
}) => {
  test.skip(!mode, 'Run with the P6 verification script')
  test.setTimeout(180000)
  expect(['source', 'docker', 'obs-deepseek-once']).toContain(mode)
  expect(baseURL).toBe('http://127.0.0.1:' + (live ? '18082' : source ? '15173' : '18081'))
  const hr = await browser.newPage(),
    student = await browser.newPage()
  const employer = account(),
    applicant = account()
  const nonce = randomUUID().slice(0, 8)
  const materials = [
    {
      title: '后端实习 ' + nonce,
      requirements: '掌握 Go、MySQL，能够处理并发预约',
      file: 'resume.pdf',
      name: '林小禾',
      project: '校园自习室预约系统',
    },
    {
      title: '数据实习 ' + nonce,
      requirements: '熟悉 Python 数据处理',
      file: 'resume-alt.docx',
      name: '苏青',
      project: '校内活动看板',
    },
  ]
  const row = (title: string) => hr.locator('.hr-row').filter({ hasText: title })
  const panel = hr.getByRole('region', { name: 'AI 匹配分析' })
  const open = async (m: (typeof materials)[number]) => {
    await row(m.title)
      .getByRole('link', { name: /收到的投递/ })
      .click()
    await hr.getByRole('button', { name: new RegExp(m.name) }).click()
    const drawer = hr.getByRole('dialog')
    for (const content of [m.file, m.requirements, m.project])
      await expect(drawer).toContainText(content)
  }
  let calls = 0,
    uploads = 0
  await hr.route('**/applications/*/analysis', async (route) => {
    if (route.request().method() === 'POST' && ++calls > 1) return route.abort()
    return route.continue()
  })
  await student.route('**/me/resume/upload', async (route) => {
    if (++uploads > 2) return route.abort()
    return route.continue()
  })
  try {
    await sign(hr, employer, true, true)
    for (const m of materials) {
      await button(hr, '新建岗位').click()
      for (const [i, label] of ['岗位名称', '工作城市', '岗位职责', '任职要求'].entries())
        await hr.getByLabel(label).fill([m.title, '武汉', '校园软件开发', m.requirements][i])
      await button(hr, '保存草稿').click()
      await row(m.title).getByRole('button', { name: '上架', exact: true }).click()
      await expect(row(m.title)).toContainText('招聘中')
    }
    await sign(student, applicant, false, true)
    for (const m of materials) {
      await link(student, '我的简历').click()
      const picker = student.locator('input[type=file]')
      await expect(picker).toBeAttached()
      await expect(picker).toBeEnabled()
      if (m === materials[1])
        await expect(student.getByLabel('姓名')).toHaveValue(materials[0].name)
      await picker.setInputFiles('../scripts/fixtures/' + m.file)
      await expect(student.getByLabel('姓名')).toHaveValue(m.name, { timeout: 30000 })
      await expect(student.getByLabel('项目经历')).toHaveValue(new RegExp(m.project))
      await button(student, '确认简历').click()
      await expect(student.getByText('已确认为正式版', { exact: true })).toBeVisible()
      await link(student, '校园岗位').click()
      await student.getByRole('link', { name: new RegExp(m.title) }).click()
      await button(student, '投递简历').click()
      await expect(student.getByRole('dialog')).toContainText(m.file)
      await button(student, '确认投递').click()
      await expect(student.getByText('已投递', { exact: true })).toBeVisible()
    }
    await sign(hr, employer, true, false)
    const target = row(materials[0].title)
    await target.getByRole('button', { name: '编辑' }).click()
    await hr.getByLabel('任职要求').fill('岗位已修改')
    await button(hr, '保存修改').click()
    await expect(hr.getByRole('dialog')).toHaveCount(0)
    for (const m of materials) {
      await row(m.title).getByRole('button', { name: '下架' }).click()
      await expect(row(m.title).getByRole('button', { name: '上架', exact: true })).toBeVisible()
      await expect(row(m.title).getByRole('button', { name: '删除' })).toBeDisabled()
    }
    await open(materials[0])
    await expect(panel).toContainText(live ? 'deepseek-flash' : '模拟测试')
    const sent = hr.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith('/analysis'),
      { timeout: 60000 },
    )
    await button(hr, '开始分析').click()
    const res = await sent
    expect(res.status()).toBe(200)
    const stream = await res.text()
    expect(stream.match(/^event: .+$/gm)).toEqual([
      ...Array(4).fill('event: progress'),
      'event: result',
    ])
    const saved = JSON.parse(stream.split('event: result\ndata: ')[1].trim())
    expect(saved.state).toBe('SUCCEEDED')
    expect(saved.model).toBe(live ? 'deepseek-flash' : 'mock')
    expect(saved.result.questions.length).toBeGreaterThan(0)
    await expect(panel).toContainText(saved.result.questions[0])
    console.log(
      'P6 model=' +
        saved.model +
        ' score=' +
        saved.result.score +
        ' ms=' +
        saved.elapsedMs +
        ' input=' +
        saved.inputTokens +
        ' output=' +
        saved.outputTokens,
    )
    if (!source) {
      restart()
      await expect
        .poll(
          async () => {
            try {
              return (await request.get('/healthz', { timeout: 3000 })).status()
            } catch {
              return 0
            }
          },
          { timeout: 40000 },
        )
        .toBe(200)
    }
    await sign(hr, employer, true, false)
    for (const m of materials) {
      const read = hr.waitForResponse(
        (r) => r.request().method() === 'GET' && r.url().endsWith('/analysis'),
      )
      await open(m)
      const current = await (await read).json()
      if (m === materials[0]) {
        expect(current).toEqual(saved)
        await expect(panel).toContainText(saved.result.questions[0])
      } else expect(current.state).toBe('IDLE')
      const [file] = await Promise.all([
        hr.waitForEvent('download', { timeout: 30000 }),
        button(hr, '下载投递原件').click(),
      ])
      const original = readFileSync('../scripts/fixtures/' + m.file)
      expect(readFileSync(await file.path()).equals(original)).toBe(true)
      console.log('P6 ' + m.file + ' byte match: ' + original.length)
      await hr.keyboard.press('Escape')
      await link(hr, '返回岗位管理').click()
    }
    await sign(student, applicant, false, false)
    await link(student, '我的投递').click()
    await expect(student.getByText('已查看', { exact: true })).toHaveCount(2)
    for (const m of materials)
      await expect(student.getByRole('button', { name: new RegExp(m.title) })).toContainText(m.name)
    expect([calls, uploads]).toEqual([1, 2])
    console.log(
      'P6 ' + mode + ': 2 submissions, 1 analysis, both records VIEWED; restart=' + !source,
    )
  } finally {
    await student.close()
    await hr.close()
  }
})

test('T15 real MySQL outage returns 503 and the same session recovers', async ({
  request,
  baseURL,
}) => {
  test.skip(mode !== 'docker', 'isolated local compose only')
  expect(baseURL).toBe('http://127.0.0.1:18081')
  test.setTimeout(100000)
  const compose = (...args: string[]) =>
    execFileSync(
      'docker',
      [
        'compose',
        '--env-file',
        'scripts/verify.env',
        '-f',
        'compose.yaml',
        '-p',
        'qingyu-verify',
        ...args,
      ],
      { cwd: '..', timeout: 55000, encoding: 'utf8' },
    )
  const reg = await request.post('/api/v1/auth/register', {
    data: { ...account(), role: 'STUDENT' },
  })
  expect(reg.status()).toBe(201)
  const headers = { Authorization: 'Bearer ' + (await reg.json()).token }
  const jobs = () => request.get('/api/v1/jobs', { headers })
  expect((await jobs()).status()).toBe(200)
  try {
    compose('stop', 'db')
    const failure = await jobs()
    expect(failure.status()).toBe(503)
    const json = await failure.json()
    expect(json.code).toBe('UNAVAILABLE')
    expect(json.requestId).toBeTruthy()
    expect(JSON.stringify(json)).not.toMatch(/mysql|3306|password|SELECT/i)
  } finally {
    compose('up', '--no-build', '--no-deps', '--wait', '--wait-timeout', '45', '-d', 'db')
  }
  await expect.poll(async () => (await jobs()).status(), { timeout: 20000 }).toBe(200)
})
