// Run from the project directory with Node 22+. The application handles all signed requests.
import { readFileSync } from 'node:fs'
import { randomUUID } from 'node:crypto'
import { execFileSync } from 'node:child_process'

const local = process.argv[2] === '--test-locally'
if (!local && process.argv[2] !== '--write-two-obs-fixtures') {
  console.error('Choose --test-locally or explicitly authorize --write-two-obs-fixtures.')
  process.exit(2)
}
const url = 'http://127.0.0.1:' + (local ? '18081' : '18082') + '/api/v1'
const endpoint = '/me/resume'
const email = 'test-' + randomUUID() + '@example.org'
const password = randomUUID()
const check = (ok, message) => {
  if (!ok) throw new Error(message)
}
let token
async function api(path, body, method = body ? 'POST' : 'GET') {
  const headers = token ? { Authorization: 'Bearer ' + token } : {}
  if (body && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(body)
  }
  const response = await fetch(url + path, {
    method,
    headers,
    body,
    redirect: 'error',
    signal: AbortSignal.timeout(65000),
  })
  check(response.ok, method + ' ' + path.split('?')[0] + ' HTTP ' + response.status)
  return path.includes('/file?') ? Buffer.from(await response.arrayBuffer()) : response.json()
}
function keys() {
  const command = local
    ? ['--env-file', 'scripts/verify.env', '-p', 'qingyu-verify']
    : ['-f', 'compose.yaml', '-f', 'compose.cloud.yaml', '-p', 'qingyu-obs']
  const row = execFileSync(
    'docker',
    [
      'compose',
      ...command,
      'exec',
      '-T',
      'db',
      'mysql',
      '--defaults-extra-file=/dev/shm/mysql-client.cnf',
      local ? 'jobportal_test' : 'jobportal',
      '-Nse',
      "SELECT revision,confirmed_key,draft_key FROM resumes JOIN users ON student_id=users.id WHERE email='" +
        email +
        "'",
    ],
    { encoding: 'utf8', env: { ...process.env, W7_CLOUD: 'obs' }, stdio: ['ignore', 'pipe', 'pipe'] },
  )
    .trim()
    .split('\t')
  check(
    row.length === 3 && row[0] === '4' && row[1] !== row[2],
    'expected one row with two distinct objects',
  )
  return row.slice(1)
}
async function verify() {
  const address = local
    ? 'http://127.0.0.1:19001/w7-resumes'
    : 'https://' + process.argv[3] + '.obs.cn-east-3.myhuaweicloud.com'
  check(
    local || /^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$/.test(process.argv[3] || ''),
    'pass the test bucket name for Shanghai 1',
  )
  const files = ['resume.pdf', 'resume-alt.docx'].map((name) => ({
    name,
    buffer: readFileSync('scripts/fixtures/' + name),
    expected: JSON.parse(readFileSync('scripts/fixtures/' + name.split('.')[0] + '.json', 'utf8')),
  }))
  token = (await api('/auth/register', { email, password, role: 'STUDENT' })).token
  const upload = async (file, rev) => {
    const data = new FormData()
    data.append('revision', String(rev))
    data.append('file', new Blob([file.buffer]), file.name)
    const r = await api(endpoint + '/upload', data)
    check(
      r.revision === rev + 1 &&
        Object.entries(file.expected).every(([k, v]) => r.draft.fields[k] === v),
      'field mismatch',
    )
    console.log(file.name, 'upload and 8 fields OK')
  }
  await upload(files[0], 0)
  const fields = { ...files[0].expected, projects: '自习室预约平台一期' }
  await api(endpoint + '/draft', { revision: 1, fields }, 'PUT')
  await api(endpoint + '/confirm', { revision: 2 })
  token = undefined
  token = (await api('/auth/login', { email, password })).token
  check(
    (await api(endpoint)).confirmed.fields.projects === fields.projects,
    'confirmed edit lost after login',
  )
  await upload(files[1], 3)
  check(
    (await api(endpoint)).confirmed.fields.projects === fields.projects,
    'confirmed edit lost after second upload',
  )
  const objects = keys()
  for (const [i, version] of ['confirmed', 'draft'].entries()) {
    check(/^resumes\/[A-Za-z0-9_-]+\.(pdf|docx)$/.test(objects[i]), 'invalid key')
    const actual = await api(endpoint + '/file?version=' + version + '&revision=4')
    check(files[i].buffer.equals(actual), 'readback mismatch')
    const anonymous = await fetch(address + '/' + objects[i], {
      redirect: 'manual',
      signal: AbortSignal.timeout(15000),
    })
    await anonymous.body?.cancel()
    check(anonymous.status === 403, 'anonymous HTTP ' + anonymous.status)
    console.log(version, actual.length, 'bytes identical, anonymous GET 403')
  }
  console.log(local ? 'LOCAL PASS' : 'OBS PASS', 'one row, two versions, edit persisted, revision 4')
}
verify().catch((e) => {
  console.error(
    /^(GET |POST |PUT |expected |field |confirmed |readback |anonymous |invalid key|pass the test)/.test(
      e.message,
    )
      ? e.message
      : 'Check local stack and network connectivity.',
  )
  process.exitCode = 1
})
