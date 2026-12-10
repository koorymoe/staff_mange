import { describe, expect, it } from 'vitest'
import {
  AIStreamServerError,
  readAIStream,
  type AIStreamEvent,
} from './readMatrixStream'

type Reply = { messageId: string }

// قطع متعمدة بنص السطر وبنص حرف عربي (UTF-8) — مثل الموبايل
function body(text: string, cuts = [7, 23, 41]) {
  const bytes = new TextEncoder().encode(text)
  const parts: Uint8Array[] = []
  let at = 0
  for (const c of cuts.filter((c) => c < bytes.length)) {
    parts.push(bytes.slice(at, c))
    at = c
  }
  parts.push(bytes.slice(at))
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const p of parts) controller.enqueue(p)
      controller.close()
    },
  })
}

const data = (v: unknown) => `data: ${JSON.stringify(v)}\n\n`

async function read(text: string) {
  const events: AIStreamEvent<Reply>[] = []
  await readAIStream<Reply>(
    body(text),
    (e) => events.push(e),
    new AbortController().signal,
    (m) => Boolean((m as Reply | null)?.messageId),
  )
  return events
}

describe('readAIStream (كمال 12-08)', () => {
  it('status ثم نبض ثم transcript ثم done — والنبض والأنواع المجهولة تنهمل', async () => {
    const events = await read(
      data({ type: 'status', text: 'وصلت البصمة — دا أسمعها…' }) +
        ': ping\n\n' +
        ': ping\n\n' +
        data({ type: 'transcript', text: 'شنو صار بحجز الكرادة' }) +
        data({ type: 'mystery', text: 'x' }) +
        data({ type: 'status' }) + // بلا نص = ينهمل
        data({ type: 'thinking', text: 'دا أفكر' }) +
        ': ping\n\n' +
        data({ type: 'text', text: 'تدلل' }) +
        data({ type: 'done', message: { messageId: 'm1' } }),
    )
    expect(events.map((e) => e.type)).toEqual([
      'status',
      'transcript',
      'thinking',
      'text',
      'done',
    ])
    expect(events[1]).toEqual({
      type: 'transcript',
      text: 'شنو صار بحجز الكرادة',
    })
  })

  it('حدث error من الخادم = AIStreamServerError بنفس الرسالة', async () => {
    const err = await read(
      data({ type: 'status', text: 'وصلت البصمة — دا أسمعها…' }) +
        ': ping\n\n' +
        data({ type: 'error', text: 'ما گدرت أفهم البصمة — عيدها أو اكتب' }),
    ).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(AIStreamServerError)
    expect((err as Error).message).toBe('ما گدرت أفهم البصمة — عيدها أو اكتب')
  })

  it('البث ينقطع بلا done = خطأ اتصال (مو خطأ خادم)', async () => {
    const err = await read(
      data({ type: 'status', text: 'وصلت البصمة — دا أسمعها…' }) + ': ping\n\n',
    ).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(Error)
    expect(err).not.toBeInstanceOf(AIStreamServerError)
  })
})
