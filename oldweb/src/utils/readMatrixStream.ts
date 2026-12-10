import type { MatrixChatMessage } from '../api'
import { swallow } from './swallow'

// (12-08) كمال يرسل للبصمة status («وصلت البصمة…») وtranscript (النص أول ما يجهز)،
// ونبض «: ping» كل ١٠ث (تعليق SSE ينهمل). أي نوع ثاني ما نعرفه ينهمل بأمان.
export type AIStreamEvent<T> =
  | { type: 'thinking' | 'text' | 'status' | 'transcript'; text: string }
  | { type: 'tool'; name: string }
  | { type: 'done'; message: T }
export type MatrixStreamEvent = AIStreamEvent<MatrixChatMessage>

// AIStreamServerError الخادم نفسه گال «فشل» (حدث error) — مو انقطاع اتصال.
export class AIStreamServerError extends Error {}

// SSE boundaries can split across byte chunks, including inside Arabic UTF-8.
export async function readAIStream<T>(
  body: ReadableStream<Uint8Array>,
  emit: (event: AIStreamEvent<T>) => void,
  signal: AbortSignal,
  validMessage: (message: unknown) => boolean,
) {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let done = false
  const frame = (raw: string) => {
    const data = raw
      .split(/\r?\n/)
      .filter((line) => line.startsWith('data:'))
      .map((line) => line.slice(5).replace(/^ /, ''))
      .join('\n')
    if (!data) return
    const event = JSON.parse(data)
    if (!event || typeof event !== 'object') return
    if (event.type === 'error')
      throw new AIStreamServerError(event.text || 'تعذر إكمال الرد')
    if (event.type === 'done') {
      if (!validMessage(event.message))
        throw new Error('وصل جواب غير مكتمل من الخادم')
      done = true
      emit(event)
    } else if (
      (event.type === 'thinking' ||
        event.type === 'text' ||
        event.type === 'status' ||
        event.type === 'transcript') &&
      typeof event.text === 'string'
    )
      emit(event)
    else if (event.type === 'tool' && typeof event.name === 'string')
      emit(event)
  }
  try {
    while (!done) {
      if (signal.aborted) throw new DOMException('Aborted', 'AbortError')
      const chunk = await reader.read()
      buffer += decoder.decode(chunk.value, { stream: !chunk.done })
      let boundary: RegExpExecArray | null
      while (!done && (boundary = /\r?\n\r?\n/.exec(buffer))) {
        const raw = buffer.slice(0, boundary.index)
        buffer = buffer.slice(boundary.index + boundary[0].length)
        frame(raw)
      }
      if (chunk.done) {
        if (buffer.trim() && !done) frame(buffer)
        break
      }
    }
    if (!done) throw new Error('انقطع البث قبل حفظ الجواب. نصك رجع للخانة.')
  } finally {
    await reader.cancel().catch(swallow)
    reader.releaseLock()
  }
}

export function readMatrixStream(
  body: ReadableStream<Uint8Array>,
  emit: (event: MatrixStreamEvent) => void,
  signal: AbortSignal,
) {
  return readAIStream(body, emit, signal, (message) => {
    const value = message as MatrixChatMessage | null
    return Boolean(
      value?.id && value.role === 'ASSISTANT' && typeof value.text === 'string',
    )
  })
}
