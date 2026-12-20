import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'

test('T07–T10 snapshot history, job ownership, role isolation and immutable original', async ({
  request,
}) => {
  type Headers = { Authorization: string }
  async function api(
    method: string,
    path: string,
    headers: Headers | undefined,
    expected = 200,
    data?: unknown,
  ) {
    const r = await request.fetch('/api/v1' + path, { method, headers, data })
    expect(r.status(), method + ' ' + path).toBe(expected)
    if (expected === 204) return
    const body = await r.json()
    if (expected >= 400) expect(body.requestId).toBeTruthy()
    return body
  }
  async function account(role: string): Promise<Headers> {
    const r = await api('POST', '/auth/register', undefined, 201, {
      email: randomUUID() + '@example.org',
      password: randomUUID(),
      role,
    })
    return { Authorization: 'Bearer ' + r.token }
  }
  const a = await account('HR'),
    b = await account('HR'),
    s = await account('STUDENT'),
    other = await account('STUDENT')
  const jobs: [string, Headers][] = []
  const job = async (headers: Headers, title: string) => {
    const { id } = await api('POST', '/hr/jobs', headers, 201, {
      title,
      city: '武汉',
      description: '校招',
      requirements: '原始要求',
    })
    jobs.push([id, headers])
    return id as string
  }
  const upload = async (revision: string, name: string) => {
    const buffer = readFileSync('../scripts/fixtures/' + name)
    const r = await request.post('/api/v1/me/resume/upload', {
      headers: s,
      multipart: { revision, file: { name, buffer, mimeType: 'application/octet-stream' } },
    })
    expect(r.status()).toBe(200)
    return (await r.json()).draft.fields
  }
  const submit = (id: string) => '/jobs/' + id + '/applications'
  const list = (id: string) => '/hr' + submit(id)
  const mine = '/me/applications'
  try {
    const j1 = await job(a, '后端实习生'),
      j2 = await job(a, '前端实习生'),
      j3 = await job(b, '数据分析实习生')
    expect((await api('POST', submit(j1), s, 409)).code).toBe('JOB_CLOSED')
    expect((await api('GET', list(j1), a)).items).toEqual([])
    for (const [id, hr] of jobs) await api('PATCH', '/hr/jobs/' + id, hr, 200, { status: 'OPEN' })
    await api('POST', submit(j1), undefined, 401)
    await api('POST', submit(j1), a, 403)
    await api('POST', submit(j1), s, 409)
    const fields = await upload('0', 'resume.pdf')
    expect((await api('POST', submit(j1), s, 409)).code).toBe('RESUME_REQUIRED')
    await api('PUT', '/me/resume/draft', s, 200, {
      revision: 1,
      fields: { ...fields, projects: '项目 A' },
    })
    await api('POST', '/me/resume/confirm', s, 200, { revision: 2 })
    expect((await api('POST', submit(j1), s, 409, { revision: 2 })).code).toBe('STALE_REVISION')
    await api('POST', submit(j1), s, 400, { studentId: 1 })
    const a1 = (await api('POST', submit(j1), s, 201, { revision: 3 })).id
    expect(typeof a1).toBe('string')
    expect((await api('POST', submit(j1), s, 409)).code).toBe('ALREADY_APPLIED')
    expect((await api('GET', '/jobs/' + j1, other)).applied).toBe(false)
    expect((await api('GET', '/jobs/' + j1, s)).applied).toBe(true)
    const next = await upload('3', 'resume-alt.docx')
    const a3 = (await api('POST', submit(j3), s, 201)).id
    await api('PUT', '/me/resume/draft', s, 200, {
      revision: 4,
      fields: { ...next, projects: '项目 B' },
    })
    await api('POST', '/me/resume/confirm', s, 200, { revision: 5 })
    const a2 = (await api('POST', submit(j2), s, 201)).id
    await api('PATCH', '/hr/jobs/' + j1, a, 200, {
      title: '新版标题',
      requirements: '新版要求',
      status: 'CLOSED',
    })
    expect((await api('POST', submit(j1), s, 409)).code).toBe('JOB_CLOSED')
    expect((await api('DELETE', '/hr/jobs/' + j1, a, 409)).code).toBe('JOB_HAS_APPLICATIONS')
    const history = await api('GET', mine + '?pageSize=2', s)
    expect(history.total).toBe(3)
    expect(history.items).toHaveLength(2)
    expect((await api('GET', mine + '?page=2&pageSize=2', s)).items[0].id).toBe(a1)
    expect((await api('GET', mine, other)).total).toBe(0)
    await api('GET', mine + '/' + a1, other, 404)
    await api('GET', mine, a, 403)
    await api('GET', list(j1), b, 404)
    await api('GET', list(j1), s, 403)
    await api('GET', list(j1) + '/' + a1 + '/file', s, 403)
    await api('GET', list(j1) + '/' + a1 + '/file', undefined, 401)
    await api('GET', list(j1) + '?page=0', a, 400)
    await api('GET', list(j1) + '/0', a, 400)
    for (const [j, id, who] of [
      [j1, a1, b],
      [j3, a1, b],
      [j1, a3, a],
      [j2, a1, a],
    ] as const) {
      for (const suffix of ['', '/file']) await api('GET', list(j) + '/' + id + suffix, who, 404)
    }
    const inbox = await api('GET', list(j1), a)
    expect(inbox.items[0]).toMatchObject({ status: 'SUBMITTED', title: '后端实习生' })
    expect(JSON.stringify(inbox)).not.toContain('lin.xiaohe@example.org')
    const original = await api('GET', mine + '/' + a1, s)
    expect(original.status).toBe('SUBMITTED')
    for (const [j, id, hr, project, filename] of [
      [j1, a1, a, '项目 A', 'resume.pdf'],
      [j2, a2, a, '项目 B', 'resume-alt.docx'],
      [j3, a3, b, '项目 A', 'resume.pdf'],
    ] as const) {
      const path = list(j) + '/' + id
      const detail = await api('GET', path, hr)
      expect(detail.resume.fields.projects).toBe(project)
      expect(detail.job.requirements).toBe('原始要求')
      expect(detail.status).toBe('VIEWED')
      expect(JSON.stringify(detail)).not.toContain('resumes/')
      expect(await api('GET', path, hr)).toEqual(detail)
      expect(await api('GET', mine + '/' + id, s)).toEqual(detail)
      const r = await request.get('/api/v1' + path + '/file', { headers: hr })
      expect(r.status()).toBe(200)
      expect((await r.body()).equals(readFileSync('../scripts/fixtures/' + filename))).toBeTruthy()
    }
    expect(
      (await api('GET', mine, s)).items.every((v: { status: string }) => v.status === 'VIEWED'),
    ).toBeTruthy()
  } finally {
    for (const [id, headers] of jobs)
      await request.patch('/api/v1/hr/jobs/' + id, { headers, data: { status: 'CLOSED' } })
  }
})
