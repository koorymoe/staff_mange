import { describe, expect, it } from 'vitest'
import { detectServices } from './brochures'

const it_ = (productName: string, totalPrice = 100000, modelName = '') => ({ productName, modelName, quantity: 1, unitPrice: totalPrice, totalPrice, unit: 'قطعة' })

// (دازاي 12-01) عرض كاميرات كان يطلع بيه شبكات وطاقة — ملحقات الشبكة والتكاليف تروح للكاميرات
describe('detectServices', () => {
  it('عرض كاميرات بملحقاته = كاميرات بس', () => {
    const d = detectServices([
      it_('كاميرا مراقبة خارجية 4MP', 640000, 'HIKVISION DS-2CD1043'),
      it_('جهاز تسجيل NVR 8 قناة', 220000),
      it_('هارد 2TB', 120000),
      it_('كيبل HDMI TO HDMI 5M 8K SHIELD', 8000),
      it_('HIKVISION - POE HUB - DS-3E0109P-E/M(C)', 53000),
      it_('سويج 8 منفذ', 40000),
      it_('كيبل شبكة CAT6', 95000),
      it_('بطارية UPS للكاميرات', 60000),
      it_('منظومة كاميرات ذكية', 10000),
      it_('تكاليف تسليك وربط وبرمجة وتنصيب وتشغيل', 240000),
    ])
    expect(d.order).toEqual(['cctv'])
  })
  it('عرض شبكات = شبكات', () => {
    expect(detectServices([it_('سويج 24 منفذ PoE'), it_('اكسس بوينت سقفي', 175000, 'Omada EAP245'), it_('كيبل شبكة CAT6')]).order).toEqual(['network'])
  })
  it('ملحقات شبكة لحالها = شبكات', () => {
    expect(detectServices([it_('سويج 24 منفذ'), it_('كيبل شبكة CAT6')]).order).toEqual(['network'])
  })
  it('خدمتين حقيقيات', () => {
    const d = detectServices([it_('كاميرا 4MP', 500000), it_('لوح طاقة شمسية 590 واط', 4600000, 'LONGi'), it_('انفرتر هجين', 4200000, 'Deye')])
    expect(d.order.sort()).toEqual(['cctv', 'solar'])
  })
})
