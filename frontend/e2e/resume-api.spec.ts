import { test, expect, type APIRequestContext } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'

const me = '/api/v1/me/resume'
const fixture = (filename: string) => readFileSync('../scripts/fixtures/' + filename)
const pdf = fixture('resume.pdf')
const docx = fixture('resume-alt.docx')
async function account(request: APIRequestContext, role = 'STUDENT') {
  const data = { email: randomUUID() + '@example.org', password: randomUUID(), role }
  const response = await request.post('/api/v1/auth/register', { data })
  expect(response.status()).toBe(201)
  return { Authorization: 'Bearer ' + (await response.json()).token }
}
function uploader(request: APIRequestContext, headers: Record<string, string>) {
  return (revision: number, name: string, buffer: Buffer, extra = false) => {
    const file = { name, buffer, mimeType: 'application/octet-stream' }
    return request.post(me + '/upload', {
      headers,
      multipart: { revision: String(revision), file, ...(extra ? { other: file } : {}) },
    })
  }
}

test('T05 valid size boundary, invalid files, incomplete requests and private access', async ({
  request,
}) => {
  const headers = await account(request)
  const upload = uploader(request, headers)
  const first = await upload(0, '中文简历.PDF', pdf)
  expect(first.status()).toBe(200)
  const original = await first.json()
  expect(original.draft.fields).toEqual(JSON.parse(fixture('resume.json').toString()))
  expect(original.confirmed).toBeNull()
  expect(JSON.stringify(original)).not.toContain('resumes/')
  const saved = await request.post(me + '/confirm', { headers, data: { revision: 1 } })
  expect(saved.status()).toBe(200)
  const snapshot = await saved.json()
  expect(snapshot.confirmed.filename).toBe('中文简历.PDF')
  const max = 10 * 1024 * 1024
  const pos = pdf.lastIndexOf('startxref')
  expect(pos).toBeGreaterThan(0)
  const full = Buffer.concat([
    pdf.subarray(0, pos),
    Buffer.alloc(max - pdf.length, 32),
    pdf.subarray(pos),
  ])
  for (const [name, buffer, expected] of [
    ['empty.pdf', Buffer.alloc(0), 400],
    ['wrong.doc', pdf, 415],
    ['bad.pdf', docx, 415],
    ['bad.docx', pdf, 415],
    ['zip.docx', docx.subarray(0, 80), 415],
    ['bad.pdf', Buffer.from('%PDF-1.4'), 415],
    ['large.pdf', Buffer.concat([full, Buffer.from(' ')]), 413],
  ] as const) {
    expect((await upload(2, name, buffer)).status(), name).toBe(expected)
  }
  expect((await upload(2, 'two.pdf', pdf, true)).status()).toBe(400)
  const partial = Buffer.concat([
    Buffer.from(
      '--w7boundary\r\nContent-Disposition: form-data; name="revision"\r\n\r\n2\r\n--w7boundary\r\nContent-Disposition: form-data; name="file"; filename="test.pdf"\r\n\r\n',
    ),
    pdf,
  ])
  const cut = await request.post(me + '/upload', {
    headers: { ...headers, 'Content-Type': 'multipart/form-data; boundary=w7boundary' },
    data: partial,
  })
  expect(cut.status()).toBe(400)
  expect(await (await request.get(me, { headers })).json()).toEqual(snapshot)
  const limit = await upload(2, 'limit.pdf', full)
  expect(limit.status()).toBe(200)
  const result = await limit.json()
  expect(result.confirmed).toEqual(snapshot.confirmed)
  expect(result.draft.fields).toEqual(original.draft.fields)
  const path = me + '/file?version=draft&revision=3'
  expect((await (await request.get(path, { headers })).body()).equals(full)).toBe(true)
  const stranger = await account(request)
  expect(
    (await request.get(me + '/file?version=confirmed&revision=0', { headers: stranger })).status(),
  ).toBe(404)
  expect(await (await request.get(me, { headers: stranger })).json()).toEqual({
    revision: 0,
    draft: null,
    confirmed: null,
  })
  const hr = await account(request, 'HR')
  for (const url of [path, me]) {
    expect((await request.get(url)).status()).toBe(401)
    expect((await request.get(url, { headers: hr })).status()).toBe(403)
  }
  expect((await uploader(request, hr)(0, 'file.pdf', pdf)).status()).toBe(403)
})

test('T06 draft lifecycle, simultaneous writes, immutable original and scan fallback', async ({
  request,
}) => {
  const headers = await account(request)
  const upload = uploader(request, headers)
  const confirm = (revision: number) => request.post(me + '/confirm', { headers, data: { revision } })
  const save = (revision: number, fields: object) =>
    request.put(me + '/draft', { headers, data: { revision, fields } })
  const get = async () => (await request.get(me, { headers })).json()
  expect((await confirm(0)).status()).toBe(409)
  expect((await save(0, {})).status()).toBe(409)
  const first = await Promise.all([upload(0, 'A.docx', docx), upload(0, 'B.docx', docx)])
  expect(first.map((r) => r.status()).sort()).toEqual([200, 409])
  const state = await get()
  expect(state.draft.fields).toEqual(JSON.parse(fixture('resume-alt.json').toString()))
  const fields = {
    name: '林同学',
    school: '本地测试大学',
    major: '软件工程',
    phone: '00000000002',
    email: 'w7@example.org',
    education: '计算机本科',
    skills: 'Go',
    projects: '新项目',
  }
  const race = await Promise.all([save(1, fields), save(1, { ...fields, skills: 'Vue' })])
  expect(race.map((r) => r.status()).sort()).toEqual([200, 409])
  const updated = await get()
  expect(updated.draft.fields).toEqual({ ...fields, skills: race[0].ok() ? 'Go' : 'Vue' })
  expect((await confirm(1)).status()).toBe(409)
  expect((await confirm(2)).status()).toBe(200)
  const formal = (await get()).confirmed
  expect(formal.fields).toEqual(updated.draft.fields)
  expect((await save(3, { ...fields, name: '编辑正式版' })).status()).toBe(200)
  expect((await get()).confirmed).toEqual(formal)
  expect((await upload(3, 'stale.pdf', pdf)).status()).toBe(409)
  expect((await upload(4, 'scan.pdf', fixture('scan.pdf'))).status()).toBe(200)
  expect((await confirm(5)).status()).toBe(400)
  const scan = await get()
  expect(scan.draft.warnings.join('')).toContain('未提取到文字')
  expect(scan.confirmed).toEqual(formal)
  const old = await request.get(me + '/file?revision=5&version=confirmed', { headers })
  expect((await old.body()).equals(docx)).toBe(true)
  expect((await save(5, { name: '手工录入', email: 'bad' })).status()).toBe(200)
  expect((await confirm(6)).status()).toBe(400)
  expect((await save(6, { name: '手工录入', email: 'new@example.org' })).status()).toBe(200)
  expect((await confirm(7)).status()).toBe(200)
  const end = await get()
  expect(end.draft).toBeNull()
  expect(end.confirmed.fields.name).toBe('手工录入')
})
