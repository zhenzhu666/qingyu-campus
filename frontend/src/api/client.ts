export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}
let token = ''
let onExpired = () => {}
export function setSession(value: string, expire: () => void) {
  token = value
  onExpired = expire
}
export async function request<T>(
  path: string,
  method = 'GET',
  body?: unknown,
  asFile = false,
): Promise<T> {
  const current = path.startsWith('/auth/') ? '' : token
  let res: Response
  try {
    res = await fetch('/api/v1' + path, {
      method,
      headers: {
        ...(body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
        ...(current ? { Authorization: 'Bearer ' + current } : {}),
      },
      body: body instanceof FormData ? body : JSON.stringify(body),
      signal: AbortSignal.timeout(body instanceof FormData || asFile ? 65000 : 12000),
    })
  } catch {
    throw new ApiError(0, '网络连接失败，请稍后重试')
  }
  if (res.status === 204) return undefined as T
  if (asFile && res.ok) {
    try {
      return (await res.blob()) as T
    } catch {
      throw new ApiError(0, '下载中断，请重试')
    }
  }
  const data = await res.json().catch(() => null)
  if (res.status === 401 && current && current === token) onExpired()
  if (!res.ok || !data)
    throw new ApiError(res.status, data?.message || '服务暂时不可用，请稍后重试')
  return data as T
}

export async function openAnalysis(path: string, signal: AbortSignal) {
  const current = token
  const res = await fetch('/api/v1' + path, {
    method: 'POST',
    headers: { Authorization: 'Bearer ' + current, Accept: 'text/event-stream' },
    signal,
  })
  if (res.status === 401 && current && token === current) onExpired()
  if (!res.ok) {
    const error = await res.json().catch(() => null)
    throw new ApiError(res.status, error?.message || '分析请求失败，请查询当前状态')
  }
  if (!res.body || !res.headers.get('content-type')?.startsWith('text/event-stream'))
    throw new Error('响应中断')
  return res.body
}
