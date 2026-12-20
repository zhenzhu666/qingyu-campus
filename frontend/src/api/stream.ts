export interface Analysis {
  state: 'IDLE' | 'RUNNING' | 'SUCCEEDED' | 'FAILED'
  model: string
  result?: { score: number; highlights: string[]; gaps: string[]; questions: string[] }
  errorCode: string
  elapsedMs: number
}
export async function readAnalysis(
  body: ReadableStream<Uint8Array>,
  onProgress: (stage: string) => void,
): Promise<Analysis> {
  const reader = body.getReader()
  const decoder = new TextDecoder('utf-8', { fatal: true })
  let buffer = ''
  let terminal: Analysis | undefined
  try {
    while (true) {
      const { done, value } = await reader.read()
      buffer += decoder.decode(value, { stream: !done })
      if (buffer.length > 262144) throw new Error('分析消息过长')
      const frames = buffer.split(/\r?\n\r?\n/)
      buffer = frames.pop()!
      for (const frame of frames) {
        const lines = frame.split(/\r?\n/)
        const kind = lines
          .find((l) => l.startsWith('event:'))
          ?.slice(6)
          .trim()
        const data = lines
          .filter((l) => l.startsWith('data:'))
          .map((l) => l.slice(5).trimStart())
          .join('\n')
        if (!data) continue
        if (terminal) throw new Error('重复终态')
        const parsed = JSON.parse(data)
        if (kind === 'progress' && typeof parsed.stage === 'string') onProgress(parsed.stage)
        else if (
          kind === 'result' &&
          parsed.state === 'SUCCEEDED' &&
          Number.isInteger(parsed.result?.score)
        )
          terminal = parsed
        else if (kind === 'error' && parsed.state === 'FAILED' && parsed.errorCode)
          terminal = parsed
        else throw new Error('分析消息无效')
      }
      if (done) break
    }
    if (!terminal || buffer.trim()) throw new Error('分析连接中断')
    return terminal
  } finally {
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}
