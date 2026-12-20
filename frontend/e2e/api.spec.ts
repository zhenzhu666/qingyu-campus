import { test, expect } from '@playwright/test'
import { randomUUID } from 'node:crypto'

test('T04a/c two HRs, auth errors and job permissions', async ({ request }) => {
  const password = randomUUID()
  const account = async (role: string) => {
    const email = randomUUID() + '@example.org'
    const response = await request.post('/api/v1/auth/register', {
      data: { email: email.toUpperCase(), password, role },
    })
    expect(response.status()).toBe(201)
    const { token, user } = await response.json()
    expect(user.email).toBe(email)
    expect(user.role).toBe(role)
    return { email, headers: { Authorization: 'Bearer ' + token } }
  }
  const a = await account('HR'),
    b = await account('HR'),
    s = await account('STUDENT')
  const call = async (
    method: string,
    path: string,
    who: typeof a | undefined,
    code: number,
    data?: unknown,
  ) => {
    const r = await request.fetch('/api/v1' + path, { method, headers: who?.headers, data })
    expect(r.status(), method + ' ' + path).toBe(code)
    if (code >= 400) {
      expect((await r.json()).requestId).toBeTruthy()
    }
    return code === 204 ? null : r.json()
  }
  await call('POST', '/auth/register', undefined, 409, {
    email: ' ' + a.email + ' ',
    password,
    role: 'STUDENT',
  })
  await call('POST', '/auth/register', undefined, 400, { email: b.email, password, role: 'ADMIN' })
  await call('POST', '/auth/login', undefined, 401, { email: s.email, password: randomUUID() })
  await call('POST', '/auth/login', undefined, 200, { email: a.email, password })
  await call('GET', '/jobs', undefined, 401)
  await call('GET', '/hr/jobs', s, 403)
  await call('GET', '/jobs', a, 403)
  const body = { title: '数据分析师', city: '武汉', description: '分析', requirements: 'SQL' }
  await call('POST', '/hr/jobs', a, 400, { ...body, hrId: '1' })
  await call('POST', '/hr/jobs', a, 400, { ...body, city: ' ' })
  const j = await call('POST', '/hr/jobs', a, 201, body)
  expect(j.status).toBe('DRAFT')
  expect(typeof j.id).toBe('string')
  const path = '/hr/jobs/' + j.id,
    detail = '/jobs/' + j.id
  await call('GET', detail, s, 404)
  await call('PATCH', path, b, 404, { title: '禁止修改' })
  await call('DELETE', path, b, 404)
  expect((await call('GET', '/hr/jobs', b, 200)).total).toBe(0)
  await call('PATCH', path, a, 400, { hrId: '2' })
  await call('PATCH', path, a, 409, { status: 'CLOSED' })
  await call('PATCH', path, a, 200, { title: '分析助理', status: 'OPEN' })
  expect((await call('GET', detail, s, 200)).title).toBe('分析助理')
  expect((await call('GET', '/jobs?pageSize=1', s, 200)).items).toHaveLength(1)
  await call('PATCH', path, a, 200, { status: 'CLOSED' })
  await call('GET', detail, s, 404)
  await call('PATCH', path, a, 200, { status: 'OPEN' })
  await call('DELETE', path, a, 204)
  await call('GET', detail, s, 404)
  const draft = await call('POST', '/hr/jobs', a, 201, body)
  await call('DELETE', '/hr/jobs/' + draft.id, a, 204)
})
