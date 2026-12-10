import { describe, expect, it } from 'vitest'
import { splitSpeech } from './speak'

// 🗣️ (12-07) رد كمال يتقطّع جمل قصيرة بالترتيب — ولا كلمة تضيع
describe('splitSpeech', () => {
  it('ينظّف الرد القصير', () => {
    expect(splitSpeech('**هلا** سيدنا 🙂. شلونك؟')).toEqual(['هلا سيدنا. شلونك؟'])
  })
  it('يقطّع الطويل بلا ما يضيّع شي', () => {
    const long = Array.from({ length: 60 }, (_, i) => `- الحجز رقم ${i} انكمل اليوم والكادر رجع للشركة بسلامة.`).join('\n')
    const parts = splitSpeech(long)
    expect(parts.length).toBeGreaterThan(3)
    for (const p of parts) expect([...p].length).toBeLessThanOrEqual(400)
    expect(parts.join(' ').match(/انكمل/g)?.length).toBe(60)
  })
  it('الجملة الطويلة بلا نقاط تنقص على المسافات', () => {
    const parts = splitSpeech(Array(300).fill('كلمة').join(' '))
    expect(parts.every((p) => [...p].length <= 400)).toBe(true)
    expect(parts.join(' ').split(' ').filter((w) => w === 'كلمة').length).toBe(300)
  })
})
