import { describe, expect, it } from 'vitest'
import { isoDate, parseRows } from './importParse'

describe('استيراد Excel', () => {
  it('يحوّل التواريخ إلى سنة-شهر-يوم', () => {
    expect(isoDate('2027-01-05')).toBe('2027-01-05')
    expect(isoDate('5/1/2027')).toBe('2027-01-05') // يوم/شهر/سنة
    expect(isoDate('٠٥/٠١/٢٠٢٧')).toBe('2027-01-05')
    expect(isoDate('46392')).toBe('2027-01-05') // رقم Excel التسلسلي
    expect(isoDate('')).toBe('')
    expect(isoDate('غلط')).toBe('غلط')
  })
  it('يقرأ الأعمدة المفصولة بـTab ويتخطى العناوين', () => {
    const rows = parseRows('رقم\tاسم\n1\tحفر\n\n2\tصب\r\n', true)
    expect(rows).toEqual([['1', 'حفر'], ['2', 'صب']])
    expect(parseRows('A1,"م³",10', false)).toEqual([['A1', 'م³', '10']])
  })
})
