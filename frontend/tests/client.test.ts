import { afterEach, expect, it, vi } from 'vitest'
import { request, setSession } from '../src/api/client'

afterEach(() => {
  setSession('', () => {})
  vi.unstubAllGlobals()
})
it('translates gateway errors without exposing gateway markup', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response('<html>internal proxy detail</html>', { status: 502 })),
  )
  await expect(request('/jobs')).rejects.toMatchObject({
    status: 502,
    message: '服务暂时不可用，请稍后重试',
  })
})
it('does not expire a newer session when a previous request fails', async () => {
  const expire = vi.fn()
  setSession('old', expire)
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => {
      setSession('new', expire)
      return Response.json({ message: 'expired' }, { status: 401 })
    }),
  )
  await expect(request('/jobs')).rejects.toMatchObject({ status: 401 })
  expect(expire).not.toHaveBeenCalled()
})
it('keeps the user signed in on permission errors, expires on 401', async () => {
  const expire = vi.fn()
  setSession('student', expire)
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(Response.json({ message: 'forbidden' }, { status: 403 }))
    .mockResolvedValueOnce(Response.json({ message: 'expired' }, { status: 401 }))
  vi.stubGlobal('fetch', fetch)
  await expect(request('/hr/jobs')).rejects.toMatchObject({ status: 403 })
  expect(expire).not.toHaveBeenCalled()
  await expect(request('/jobs')).rejects.toMatchObject({ status: 401 })
  expect(expire).toHaveBeenCalledOnce()
})
it('never sends a bearer token on login and register requests', async () => {
  setSession('old', () => {})
  const fetch = vi.fn().mockImplementation(async () => Response.json({ ok: true }))
  vi.stubGlobal('fetch', fetch)
  await request('/auth/login', 'POST', {})
  await request('/auth/register', 'POST', {})
  for (const [, options] of fetch.mock.calls) expect(options.headers.Authorization).toBeUndefined()
})
