import { describe, expect, it } from 'vitest'
import { matchBigClient, normalizeArabicName, waNumber } from './siteAlerts'
import { siteAlertSpeech } from './utils/siteAlertSound'

// (ع 12-16) نفس حالات model.TestMatchBigClient بالخادم — الفرز لازم يطلع نفسه بالمكانين.
const KW = ['كلية', 'جامعة', 'مؤسسة', 'شركة', 'سوق']

describe('matchBigClient', () => {
  const cases: [string, string][] = [
    ['كلية المأمون الجامعة', 'كلية'],
    ['كليه بغداد للعلوم', 'كلية'],
    ['الجامعة المستنصرية', 'جامعة'],
    ['جامعه التكنولوجيا', 'جامعة'],
    ['مؤسسة الشهداء', 'مؤسسة'],
    ['موسسه الامل', 'مؤسسة'],
    ['شركة الأماني المتحدة', 'شركة'],
    ['شركه زين', 'شركة'],
    ['سوق الشورجة', 'سوق'],
    ['  السوق   المركزي ', 'سوق'],
    ['شركة', 'شركة'],
    ['شَرِكَة النور', 'شركة'],
    ['سوقي علي', ''],
    ['محمد علي حسين', ''],
    ['بيت ابو احمد', ''],
    ['ام كلية', ''],
    ['', ''],
    ['علي شركة', ''],
    ['الكليات الأهلية (فرع الكرخ)', ''],
  ]
  it.each(cases)('%s', (name, want) => expect(matchBigClient(name, KW)).toBe(want))
  it('الأطول يغلب', () => expect(matchBigClient('مستشفى الأهلي التخصصي', ['مستشفى', 'مستشفى الاهلي'])).toBe('مستشفى الاهلي'))
  it('بلا كلمات', () => expect(matchBigClient('شركة', [])).toBe(''))
  it('null', () => expect(matchBigClient(null, KW)).toBe(''))
})

describe('normalizeArabicName', () => {
  it('يوحّد', () => expect(normalizeArabicName('الجامعــة  المستنصريّة')).toBe('جامعه المستنصريه'))
})

describe('waNumber', () => {
  it('0770 ← 964770', () => expect(waNumber('0770 123 4567')).toBe('9647701234567'))
  it('يبقى', () => expect(waNumber('+964 770 1234567')).toBe('9647701234567'))
})

// (ع 12-18) «اريد اعرف الخدمه الي طالعين يشتغلوها كامرات شبكات طاقه شمسيه»
describe('siteAlertSpeech', () => {
  it('الخدمة تنحچى بلا عدد الأجهزة', () =>
    expect(siteAlertSpeech('ON_SITE', 'كاميرات مراقبة، شبكات · 8 أجهزة')).toContain('الخدمة: كاميرات مراقبة، شبكات.'))
  it('بلا خدمة', () => expect(siteAlertSpeech('ON_SITE', '')).not.toContain('الخدمة'))
  it('الجهة الكبيرة', () => expect(siteAlertSpeech('BIG_CLIENT', 'شبكات')).toBe('تنبيه من ماتركس. حجز جديد لجهة كبيرة.'))
})
