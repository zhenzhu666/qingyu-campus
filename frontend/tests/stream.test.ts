import { expect, test } from 'vitest'
import { readAnalysis } from '../src/api/stream'

const progress = 'event: progress\r\ndata: {"stage":"请求模型"}\r\n\r\n'
const result =
  'event: result\ndata: {"state":"SUCCEEDED","result":{"score":0,"highlights":[],"gaps":[],"questions":["问题"]}}\n\n'
const failure = 'event: error\ndata: {"state":"FAILED","errorCode":"TIMEOUT"}\n\n'
function split(s: string) {
  return new ReadableStream<Uint8Array>({
    start(c) {
      for (const byte of new TextEncoder().encode(s)) c.enqueue(Uint8Array.of(byte))
      c.close()
    },
  })
}
test('UTF-8 and CRLF across chunks, score zero and exactly one terminal', async () => {
  const seen: string[] = []
  const r = await readAnalysis(split(progress + result), (s) => seen.push(s))
  expect(seen).toEqual(['请求模型'])
  expect(r.result?.score).toBe(0)
  expect(r.result?.questions).toEqual(['问题'])
  expect((await readAnalysis(split(failure), () => {})).errorCode).toBe('TIMEOUT')
})
test('reject interrupted, malformed and repeated terminals', async () => {
  for (const s of [progress, result + failure, 'event: result\ndata: {}\n\n', failure + progress]) {
    await expect(readAnalysis(split(s), () => {})).rejects.toThrow()
  }
})
