// (دازاي 11-30) «بروشور عرض السعر الأولي» — ملف مرافق لعرض السعر بنفس ترتيب نموذج دازاي (9 صفحات):
// الغلاف ← الخدمات المختارة ← ماذا ستقدم لك ← التجهيزات والماركات ← ملخص السعر ←
// الضمان وما بعد البيع ← منهجية التنفيذ ← أعمال مماثلة ← تواصل معنا.
// الخدمات تنأخذ من بنود العرض (أو يختارها المستخدم ويرتبها)، وكل قسم يجمع الخدمات بلا تكرار.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { api, fileUrl, type Quotation } from '../api'
import { numIQ as fmt } from '../utils/format'
import { notify } from '../ui/notify'
import {
  BROCHURES, BROCHURE_BY_KEY, BROCHURE_PAGES, COMPANY_PAGES, pageImg, brandOfItem, detectServices, type BrochureProfile, type BrochureService,
} from '../utils/brochures'

const CONTACT = [
  ['خدمة الزبائن', '6007'],
  ['القسم الهندسي', '0782 666 9994'],
  ['قسم الحلول الأمنية', '0782 666 7773'],
  ['الموقع الإلكتروني', 'ALAMANI.IQ'],
]

const chunk = <T,>(xs: T[], n: number): T[][] => {
  const out: T[][] = []
  for (let i = 0; i < xs.length; i += n) out.push(xs.slice(i, i + n))
  return out.length ? out : [[]]
}

const CSS = `
.qb{direction:rtl;font-family:'Noto Kufi Arabic','Cairo',sans-serif;color:#0f1f3d}
.qb *{box-sizing:border-box;margin:0;padding:0}
.qb .pg{width:297mm;height:210mm;position:relative;overflow:hidden;background:#f3f7fc;margin:0 auto 10mm;page-break-after:always;display:flex;flex-direction:column;padding:0 13mm}
.qb .pg:last-child{page-break-after:auto}
.qb .pg.dark{background:#071630;color:#fff}
.qb .bar{position:absolute;top:0;left:0;right:0;height:2.6mm;background:#3d8bfd}
.qb .hd{display:flex;justify-content:space-between;align-items:center;padding:7mm 0 3mm;border-bottom:1px solid #cfdcec;font-size:11pt;font-weight:700}
.qb .dark .hd{border-color:#24406b}
.qb .hd .en{font-family:'Noto Sans',sans-serif;font-size:9pt;color:#2d6cdf;letter-spacing:.3px}
.qb .dark .hd .en{color:#8db8ff}
.qb .sec{color:#2d6cdf;font-size:10pt;font-weight:700;margin-top:6mm}
.qb .dark .sec{color:#8db8ff}
.qb h2{font-size:25pt;font-weight:800;margin:2mm 0 2mm;line-height:1.35}
.qb .sub{font-size:10.5pt;color:#55657f;margin-bottom:7mm}
.qb .dark .sub{color:#b8c6dc}
.qb .ft{margin-top:auto;display:flex;justify-content:space-between;align-items:center;border-top:1px solid #cfdcec;padding:3mm 0 5mm;font-size:9pt;color:#2d6cdf;font-weight:700;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .dark .ft{border-color:#24406b;color:#8db8ff}
.qb .ft .mid{color:#6b7a92;font-weight:400;font-size:8pt}
.qb .grid{display:grid;gap:3mm;flex:1;max-height:118mm}
.qb .card{background:#fff;display:flex;flex-direction:column;overflow:hidden}
.qb .dark .card{background:#0f2a52}
.qb .card img{width:100%;object-fit:cover;display:block}
.qb .card .b{padding:4mm 5mm;border-top:1.4mm solid #3d8bfd;flex:1}
.qb .card .tag{font-family:'Noto Sans',sans-serif;font-size:8.5pt;color:#2d6cdf;font-weight:700;margin-bottom:2mm}
.qb .card h3{font-size:14pt;font-weight:800;margin-bottom:2.5mm}
.qb .card p{font-size:10pt;color:#55657f;line-height:1.9}
.qb .dark .card p{color:#c9d6ea}
.qb .row{display:flex;gap:4mm;background:#0f2a52;margin-bottom:3mm;height:36mm}
.qb .row .t{flex:1;padding:5mm 6mm;border-right:1.4mm solid #3d8bfd}
.qb .row .t h3{font-size:14pt;margin-bottom:3mm}
.qb .row .t p{font-size:10.5pt;color:#c9d6ea;line-height:1.8}
.qb .row img{width:62mm;height:100%;object-fit:cover}
.qb .spec{font-size:9.5pt;color:#55657f;line-height:2}
.qb .brand{font-family:'Noto Sans',sans-serif;color:#2d6cdf;font-weight:700;font-size:9.5pt;margin-bottom:2mm}
.qb table{width:100%;border-collapse:separate;border-spacing:0 1.4mm;font-size:10pt}
.qb th{background:#071630;color:#fff;padding:3.5mm 4mm;text-align:right;font-weight:700}
.qb td{background:#fff;padding:1.6mm 4mm;color:#33445f;line-height:1.5}
.qb tr:nth-child(even) td{background:#eaf2fd}
.qb td.s{font-weight:800;color:#0f1f3d}
.qb .tot{background:#071630;color:#fff;padding:5mm 6mm;margin-top:3mm}
.qb .tot .l1{font-size:10pt;color:#b8c6dc;border-bottom:1px solid #24406b;padding-bottom:3mm;margin-bottom:3mm}
.qb .tot .l2{display:flex;justify-content:space-between;align-items:center;font-size:17pt;font-weight:800}
.qb .tot .l2 b{color:#8db8ff;font-size:20pt}
.qb .feat{background:#fff;padding:5mm 6mm;border-right:1.4mm solid #3d8bfd}
.qb .feat h3{font-size:14pt;margin-bottom:3mm}
.qb .feat p{font-size:10pt;color:#55657f;line-height:1.9}
.qb .step{background:#0f2a52;padding:6mm 5mm}
.qb .step .n{font-family:'Noto Sans',sans-serif;color:#8db8ff;font-size:9pt;font-weight:700;margin-bottom:12mm}
.qb .step h3{font-size:15pt;margin-bottom:5mm}
.qb .step p{font-size:10pt;color:#c9d6ea;line-height:1.9}
.qb .hl{background:#16376a;padding:6mm 7mm;font-size:12pt;font-weight:800;margin-top:4mm}
.qb .cover{flex-direction:row;padding:0;background:#071630;color:#fff}
.qb .cover .ph{width:50.5%;display:grid;gap:0;border-left:2mm solid #3d8bfd}
.qb .cover .ph img{width:100%;height:100%;object-fit:cover;display:block}
.qb .cover .tx{flex:1;padding:10mm 13mm;display:flex;flex-direction:column}
.qb .cover .en{font-family:'Noto Sans',sans-serif;font-size:9.5pt;color:#8db8ff;font-weight:700}
.qb .cover .co{color:#8db8ff;font-size:15pt;font-weight:700;margin-top:14mm}
.qb .cover h1{font-size:34pt;font-weight:800;line-height:1.45;margin:6mm 0}
.qb .cover .tg{color:#8db8ff;font-size:15pt;font-weight:700;padding-bottom:7mm;border-bottom:1px solid #3a5a8a}
.qb .cover dl{display:grid;grid-template-columns:auto 1fr;gap:5mm 10mm;margin-top:8mm;font-size:12pt}
.qb .cover dt{color:#8db8ff;font-weight:700}
.qb .contact{display:flex;gap:6mm;flex:1;max-height:118mm}
.qb .contact img{width:44%;object-fit:cover}
.qb .contact .box{flex:1;background:#0f2a52;padding:8mm}
.qb .contact h3{font-size:18pt;margin-bottom:6mm}
.qb .contact .ln{display:flex;justify-content:space-between;border-top:1px solid #2c4c7c;padding:4.5mm 0;font-size:11pt}
.qb .contact .ln b{font-family:'Noto Sans',sans-serif;font-size:13pt}
.qb .muted{color:#9aa8bd}
/* (12-01) صفحات ملف البروشورات المعتمد — صورة كاملة بمقاسها العريض */
.qb .pg.wide{width:297mm;height:105mm;padding:0;background:#071630}
.qb .pg.wide img{width:100%;height:100%;object-fit:contain;display:block}
@media print{.qb .pg{margin:0}.qb .pg.wide{width:500mm;height:176.8mm;page:wide}}
`

const FONT_LINK = 'https://fonts.googleapis.com/css2?family=Noto+Kufi+Arabic:wght@400;700;800&family=Noto+Sans:wght@400;700&display=swap'

export default function QuotationProfilePage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const [q, setQ] = useState<Quotation | null>(null)
  const [profile, setProfile] = useState<BrochureProfile>({})
  const [saving, setSaving] = useState(false)
  const [printing, setPrinting] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!id) return
    api.getQuotation(id).then((x) => {
      setQ(x)
      const p = (x as Quotation & { profile?: BrochureProfile | null }).profile
      if (p) setProfile(p)
    }).catch((e) => notify(e.message, 'error'))
  }, [id])

  const detected = useMemo(() => detectServices(q?.items ?? []), [q])
  const services: BrochureService[] = useMemo(() => {
    const keys = profile.manual && profile.services?.length ? profile.services : detected.order
    return keys.map((k) => BROCHURE_BY_KEY[k]).filter(Boolean)
  }, [profile.manual, profile.services, detected.order])

  if (!q) return <div style={{ padding: 24 }}>جاري التحميل…</div>

  const keys = services.map((s) => s.key)
  const setKeys = (k: string[]) => setProfile({ ...profile, services: k, manual: true })
  const toggle = (k: string) => setKeys(keys.includes(k) ? keys.filter((x) => x !== k) : [...keys, k])
  const move = (i: number, d: number) => {
    const k = [...keys]; const j = i + d
    if (j < 0 || j >= k.length) return
    ;[k[i], k[j]] = [k[j], k[i]]; setKeys(k)
  }
  const warranty = (k: string) => profile.warranty?.[k] ?? ''
  const work = (k: string) => profile.works?.[k] ?? ''

  // البنود حسب الخدمة — البند الي ما تعرّف على خدمة يروح لـ«بنود أخرى»
  const groups: { key: string; title: string; items: Quotation['items'] }[] = []
  q.items.forEach((it, i) => {
    const k = detected.byItem[i] && keys.includes(detected.byItem[i]!) ? detected.byItem[i]! : 'other'
    let g = groups.find((x) => x.key === k)
    if (!g) { g = { key: k, title: k === 'other' ? 'بنود أخرى' : BROCHURE_BY_KEY[k].title, items: [] }; groups.push(g) }
    g.items.push(it)
  })
  groups.sort((a, b) => (a.key === 'other' ? 1 : b.key === 'other' ? -1 : keys.indexOf(a.key) - keys.indexOf(b.key)))

  const brandOf = (k: string) => {
    const its = q.items.filter((_, i) => detected.byItem[i] === k)
    const counts = new Map<string, number>()
    for (const it of its) { const b = brandOfItem(it); if (b) counts.set(b, (counts.get(b) ?? 0) + 1) }
    const top = [...counts.entries()].sort((a, b) => b[1] - a[1]).map(([b]) => b)
    return { brands: top.length ? top : BROCHURE_BY_KEY[k].brands.slice(0, 2), items: its }
  }

  const total = services.length
  const today = new Date().toISOString().slice(0, 10)
  const validity = q.validUntil ? q.validUntil.slice(0, 10).split('-').reverse().join('/') : '—'
  let pageNo = 0
  const pages: ReactNode[] = []
  const Head = () => <div className="hd"><span>شركة الأماني &nbsp;|&nbsp; بروشور عرض السعر الأولي</span><span className="en">AL AMANI / PROJECT PROPOSAL</span></div>
  const Foot = ({ n }: { n: number }) => <div className="ft"><span>ALAMANI.IQ</span><span className="mid">عرض رقم {q.quotationNumber}</span><span style={{ direction: 'ltr' }}>{String(n).padStart(2, '0')} / {String(pageNo).padStart(2, '0')}</span></div>
  const push = (dark: boolean, body: ReactNode) => {
    pageNo += 1
    const n = pageNo
    pages.push(<div key={n} className={`pg${dark ? ' dark' : ''}`}><div className="bar" /><Head />{body}<Foot n={n} /></div>)
  }
  // (دازاي 12-01) «الصور ماريدهن يتكررن ولا صور خدمة مو مشمولة»: كل صورة تطلع مرة وحدة بالبروفايل،
  // والثانية ترجع null فالبطاقة تطلع بلا صورة. وماكو صور عامة (الضمان والتواصل) من خدمة ثانية.
  const usedImgs = new Set<string>()
  const once = (src?: string | null) => {
    if (!src || usedImgs.has(src)) return null
    usedImgs.add(src)
    return src
  }
  // صفحة من ملف البروشورات المعتمد كما هي
  const shownPages = new Set<number>()
  const pushImg = (nums: number[] | undefined) => (nums ?? []).forEach((num) => {
    if (shownPages.has(num)) return
    shownPages.add(num)
    pageNo += 1
    pages.push(<div key={`p${num}`} className="pg wide"><img src={pageImg(num)} alt="" /></div>)
  })
  const withPages = services.filter((s) => BROCHURE_PAGES[s.key])
  let valuesDone = false

  // ١. الغلاف
  pageNo += 1
  // صور الغلاف: من الخدمات الي ماإلها صفحات بالملف (صفحاتها ما تتكرر)، وإذا ماكو — غلاف الشركة (ص١) بداله
  let coverImgs = services.filter((x) => !BROCHURE_PAGES[x.key]).slice(0, 3).map((x) => ({ key: x.key, cover: x.cover }))
  if (!coverImgs.length) {
    coverImgs = [{ key: 'company', cover: pageImg(COMPANY_PAGES[0]) }]
    shownPages.add(COMPANY_PAGES[0])
  }
  pages.push(
    <div key="cover" className="pg cover">
      <div className="ph" style={{ gridTemplateColumns: coverImgs.length >= 3 ? '1fr 1fr' : '1fr', gridTemplateRows: coverImgs.length >= 2 ? '1.6fr 1fr' : '1fr' }}>
        {coverImgs.map((s, i) => { const src = once(s.cover); return src ? <img key={s.key} src={src} alt="" style={i === 0 && coverImgs.length >= 3 ? { gridColumn: '1 / 3' } : undefined} /> : null })}
      </div>
      <div className="tx">
        <div className="en">AL AMANI / ENGINEERING SOLUTIONS</div>
        <div className="co">شركة الأماني</div>
        <h1>بروشور عرض<br />السعر الأولي</h1>
        <div className="tg">{total === 1 ? `حلول ${services[0].title} لمشروعك` : 'حلول هندسية متكاملة لمشروعك'}</div>
        <dl>
          <dt>العميل</dt><dd>{q.customerName}</dd>
          <dt>المشروع</dt><dd>{q.projectName || '—'}</dd>
          <dt>رقم العرض</dt><dd>{q.quotationNumber}</dd>
          <dt>صلاحية العرض</dt><dd>{validity}</dd>
        </dl>
        <div className="en" style={{ marginTop: 'auto' }}>PRELIMINARY PROPOSAL / {today}</div>
      </div>
    </div>,
  )

  // (دازاي 12-01) صفحات تعريف الشركة (ص١–٤) ما تطلع بالبروفايل — بس جزء البروشور الي يخص الخدمة
  // ٢. الخدمات المختارة
  chunk(services, 3).forEach((part) => push(false, <>
    <div className="sec">01 / الخدمات المختارة</div>
    <h2>حلول مصممة لاحتياجات مشروعك</h2>
    <div className="sub">الخدمات المشمولة في هذا العرض، كما وردت في بروشورات الخدمات المعتمدة.</div>
    <div className="grid" style={{ gridTemplateColumns: `repeat(${Math.max(part.length, 1)}, 1fr)` }}>
      {part.map((s) => <div key={s.key} className="card" style={{ background: '#eaf2fd' }}>
        {(() => { const src = once(BROCHURE_PAGES[s.key] ? null : s.gearImg); return src ? <img src={src} alt="" style={{ height: '62mm' }} /> : null })()}
        <div className="b"><div className="tag">{s.tag}</div><h3>{s.title}</h3><p>{s.short}</p></div>
      </div>)}
    </div>
  </>))

  // ٢ب. صفحات كل خدمة من البروشور بترتيب العرض — «قيمنا» مرة وحدة
  withPages.forEach((sv) => {
    const bp = BROCHURE_PAGES[sv.key]
    pushImg(bp.intro.slice(0, 1))
    if (!valuesDone && bp.values?.length) { pushImg(bp.values); valuesDone = true }
    pushImg(bp.intro.slice(1))
  })

  // ٣. ماذا ستقدم لك
  chunk(services, 3).forEach((part) => push(true, <>
    <div className="sec">02 / القيمة المقدمة</div>
    <h2>{total === 1 ? 'ماذا ستقدم لك هذه المنظومة؟' : 'ماذا ستقدم لك هذه المنظومات؟'}</h2>
    <div className="sub">تُشتق المخرجات من الأجهزة والبنود المدرجة فعلياً في العرض.</div>
    {part.map((s) => <div key={s.key} className="row"><div className="t"><h3>{s.title}</h3><p>{s.value}</p></div></div>)}
  </>))

  // ٣ب. الماركات والمنتجات من البروشور
  withPages.forEach((sv) => pushImg(BROCHURE_PAGES[sv.key].brands))

  // ٤. التجهيزات والماركات
  chunk(services, 3).forEach((part) => push(false, <>
    <div className="sec">03 / المنتجات والعلامات التجارية</div>
    <h2>تجهيزات مختارة بعناية</h2>
    <div className="sub">العلامة والموديل والكمية والضمان كما وردت في بنود العرض.</div>
    <div className="grid" style={{ gridTemplateColumns: `repeat(${Math.max(part.length, 1)}, 1fr)` }}>
      {part.map((s) => {
        const { brands, items } = brandOf(s.key)
        const shown = items.slice(0, 3)
        const imgSrc = items.find((it) => it.imageBase64)?.imageBase64
        return <div key={s.key} className="card" style={{ background: '#eaf2fd' }}>
          {(() => { const src = imgSrc ? fileUrl(imgSrc, 480) : once(BROCHURE_PAGES[s.key] ? null : s.gearImg); return src ? <img src={src} alt="" style={{ height: '50mm', background: '#fff', objectFit: imgSrc ? 'contain' : 'cover' }} /> : null })()}
          <div className="b">
            <h3>{s.gear}</h3>
            <div className="brand">{brands.join(' / ')}</div>
            <div className="spec">
              {shown.length ? shown.map((it, i) => <div key={i}>{it.modelName || it.productName} — الكمية: {it.quantity}</div>)
                : s.products.slice(0, 3).map((p) => <div key={p}>{p}</div>)}
              {items.length > 3 && <div className="muted">+ {items.length - 3} بنود أخرى في جدول العرض</div>}
              <div>الضمان: {warranty(s.key) || 'حسب شروط كل منتج'}</div>
            </div>
          </div>
        </div>
      })}
    </div>
  </>))

  // ٥. ملخص السعر — (دازاي 11-30) بلا سعر لكل قطعة: كل خدمة بأجهزتها ومواصفاتها وماركاتها،
  // والسعر الإجمالي بس (ينسحب تلقائياً من عرض السعر). 3 خدمات بالصفحة.
  const svcGroups = groups.map((g) => {
    const brands = Array.from(new Set(g.items.map((it) => brandOfItem(it)).filter(Boolean))) as string[]
    return { ...g, brands: brands.length ? brands : (g.key !== 'other' ? BROCHURE_BY_KEY[g.key].brands.slice(0, 3) : []) }
  })
  const sumPages = chunk(svcGroups, 3)
  sumPages.forEach((part, pi) => push(false, <>
    <div className="sec">04 / الاستثمار في المشروع</div>
    <h2>ملخص عرض السعر الأولي</h2>
    <div className="sub">الأجهزة والمواصفات والعلامات المعتمدة لكل خدمة، والسعر الإجمالي من عرض السعر.</div>
    <table>
      <thead><tr><th style={{ width: '22%' }}>الخدمة</th><th>الأجهزة والمواصفات</th><th style={{ width: '22%' }}>العلامات التجارية</th></tr></thead>
      <tbody>{part.map((g) => <tr key={g.key}>
        <td className="s">{g.title}</td>
        <td>{g.items.slice(0, 5).map((it, i) => <div key={i}>• {it.productName}{it.modelName ? ` — ${it.modelName}` : ''}{it.quantity > 1 ? ` (×${it.quantity})` : ''}</div>)}
          {g.items.length > 5 && <div className="muted">+ {g.items.length - 5} بنود أخرى</div>}</td>
        <td style={{ fontFamily: "'Noto Sans','Noto Kufi Arabic',sans-serif", fontWeight: 700, color: '#2d6cdf' }}>{g.brands.join(' • ') || '—'}</td>
      </tr>)}</tbody>
    </table>
    {pi === sumPages.length - 1 && <div className="tot">
      <div className="l2"><span>السعر الإجمالي{q.taxPercent ? ' (شامل الضريبة)' : ''}</span><b>{fmt(q.netTotal)} د.ع</b></div>
    </div>}
  </>))

  // ٦. الضمان وما بعد البيع
  const wLines = services.filter((s) => warranty(s.key)).map((s) => `${s.title}: ${warranty(s.key)}`)
  push(false, <>
    <div className="sec">05 / الضمان وخدمات ما بعد البيع</div>
    <h2>التزام يستمر بعد التسليم</h2>
    <div className="sub">الضمان والدعم وفق شروط كل منتج وعقد الخدمة، ولا تُدرج خدمات غير مشمولة بالعرض.</div>
    <div style={{ display: 'flex', gap: '6mm', flex: 1, maxHeight: '118mm' }}>
      <div style={{ flex: 1, display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '3mm' }}>
        <div className="feat"><h3>الضمان</h3><p>{wLines.length ? wLines.join(' • ') : 'مدة الضمان لكل جهاز حسب شروط الشركة المصنعة.'}</p></div>
        <div className="feat"><h3>الدعم الفني</h3><p>استقبال طلبات الدعم عبر خدمة الزبائن 6007 وفق المدد المتفق عليها.</p></div>
        <div className="feat"><h3>الصيانة الدورية</h3><p>زيارات وفحوص حسب الخطة أو الاشتراك المختار.</p></div>
        <div className="feat"><h3>قطع الغيار والاستبدال</h3><p>حسب شروط الضمان وتوفر القطع ونطاق العقد.</p></div>
      </div>
    </div>
  </>)

  // ٦ب. ما بعد البيع من البروشور (إذا بالخدمة)
  withPages.forEach((sv) => pushImg(BROCHURE_PAGES[sv.key].after))

  // ٧. منهجية التنفيذ
  push(true, <>
    <div className="sec">06 / منهجية التنفيذ</div>
    <h2>من دراسة الاحتياج إلى التسليم</h2>
    <div className="sub">خطوات واضحة، ومسؤوليات محددة، ومراجعة جودة حسب نطاق المشروع.</div>
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: '3mm' }}>
      {[['01', 'دراسة الموقع', 'تحديد احتياجات العميل والمتطلبات الفنية.'], ['02', 'التجهيز', 'اختيار الأجهزة والموديلات بعد اعتماد العرض.'],
        ['03', 'التنفيذ', 'تركيب وتجهيز الخدمة ضمن النطاق المتفق عليه.'], ['04', 'الفحص والتسليم', 'مراجعة التشغيل والتسليم حسب بنود المشروع.']]
        .map(([n, t, d]) => <div key={n} className="step"><div className="n">{n}</div><h3>{t}</h3><p>{d}</p></div>)}
    </div>
    <div className="hl">{profile.highlight || `ما يميز العرض: وضوح نطاق العمل • ملاءمة الحل للميزانية • قابلية التوسع حسب الاختيار • توثيق التسليم${q.duration ? ` • مدة التنفيذ: ${q.duration}` : ''}`}</div>
  </>)

  // ٨. أعمال مماثلة
  withPages.forEach((sv) => pushImg(BROCHURE_PAGES[sv.key].works))
  const noPages = services.filter((sv) => !BROCHURE_PAGES[sv.key])
  if (noPages.length) chunk(noPages, 3).forEach((part) => push(false, <>
    <div className="sec">07 / أعمال مماثلة</div>
    <h2>خبرات وتطبيقات ذات صلة</h2>
    <div className="sub">نماذج من أعمال الشركة في الخدمات المشمولة بهذا العرض.</div>
    <div className="grid" style={{ gridTemplateColumns: `repeat(${Math.max(part.length, 1)}, 1fr)` }}>
      {part.map((s) => <div key={s.key} className="card" style={{ background: '#eaf2fd' }}>
        {(() => { const src = once(s.work); return src ? <img src={src} alt="" style={{ height: '64mm' }} /> : null })()}
        <div className="b"><h3>{s.title}</h3><p>{s.workCaption}</p>{work(s.key) && <p style={{ color: '#2d6cdf', fontWeight: 700, marginTop: '3mm' }}>{work(s.key)}</p>}</div>
      </div>)}
    </div>
  </>))

  // ٩. تواصل معنا
  push(true, <>
    <div className="sec">08 / تواصل معنا</div>
    <h2>لنبدأ مشروعك معاً</h2>
    <div className="sub">شركة الأماني للتجارة العامة | كربلاء المقدسة</div>
    <div className="contact">
      <div className="box"><h3>يسرنا الإجابة عن استفساراتكم</h3>
        {CONTACT.map(([l, v]) => <div key={l} className="ln"><span>{l}</span><b dir="ltr">{v}</b></div>)}
      </div>
    </div>
  </>)

  const save = async () => {
    setSaving(true)
    try { await api.saveQuotationProfile(q.id, profile); notify('انحفظ البروشور ✅', 'success') }
    catch (e) { notify((e as Error).message, 'error') }
    finally { setSaving(false) }
  }
  // الطباعة بإطار مخفي — النافذة الجديدة چانت تعتمد على سكربت داخلي يمنعه أمان الموقع (CSP) فما تطبع
  const print = () => {
    const html = ref.current?.innerHTML ?? ''
    document.getElementById('qb-print')?.remove()
    const f = document.createElement('iframe')
    f.id = 'qb-print'
    f.style.cssText = 'position:fixed;width:0;height:0;border:0;right:0;bottom:0'
    document.body.appendChild(f)
    const d = f.contentDocument!
    d.open()
    d.write(`<!DOCTYPE html><html dir="rtl" lang="ar"><head><meta charset="UTF-8"><title>بروشور عرض السعر ${q.quotationNumber}</title><base href="${window.location.origin}/">
<link href="${FONT_LINK}" rel="stylesheet"><style>@page{size:A4 landscape;margin:0}@page wide{size:500mm 176.8mm;margin:0}body{margin:0;-webkit-print-color-adjust:exact;print-color-adjust:exact}${CSS}</style></head>
<body><div class="qb">${html}</div></body></html>`)
    d.close()
    setPrinting(true)
    const imgs = Array.from(d.images)
    void Promise.race([
      Promise.all([d.fonts?.ready, ...imgs.map((i) => i.complete ? 0 : new Promise((r) => { i.onload = i.onerror = r }))]),
      new Promise((r) => setTimeout(r, 6000)),
    ]).then(() => { setPrinting(false); f.contentWindow?.focus(); f.contentWindow?.print() })
  }

  return (
    <div style={{ padding: '16px' }}>
      <link href={FONT_LINK} rel="stylesheet" />
      <style>{CSS}</style>
      <div className="no-print" style={{ maxWidth: '297mm', margin: '0 auto 16px', background: 'var(--surface, #fff)', borderRadius: 12, padding: 16, border: '1px solid #d6dfec' }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap', marginBottom: 12 }}>
          <button type="button" onClick={() => navigate('/quotations')} style={{ padding: '8px 14px', borderRadius: 10, border: '1px solid #cfdcec', background: 'transparent', cursor: 'pointer' }}>→ رجوع</button>
          <b style={{ fontSize: 17 }}>بروشور عرض السعر الأولي — {q.quotationNumber}</b>
          <span style={{ flex: 1 }} />
          <button type="button" disabled={saving} onClick={save} style={{ padding: '10px 22px', borderRadius: 10, fontWeight: 800, fontSize: 15, cursor: 'pointer', border: 'none', background: '#16a34a', color: '#fff', opacity: saving ? 0.6 : 1 }}>{saving ? 'جاري الحفظ…' : '💾 حفظ'}</button>
          <button type="button" disabled={printing} onClick={print} style={{ padding: '10px 22px', borderRadius: 10, fontWeight: 800, fontSize: 15, cursor: 'pointer', border: 'none', background: 'linear-gradient(135deg,#1d4ed8,#3d8bfd)', color: '#fff', boxShadow: '0 4px 14px rgba(29,78,216,.35)', opacity: printing ? 0.7 : 1 }}>{printing ? 'جاري التجهيز…' : '🖨️ طباعة / حفظ PDF'}</button>
        </div>
        <div style={{ fontSize: 13, marginBottom: 6 }}>الخدمات {profile.manual ? '(اخترتها بإيدك)' : '(تلقائي من مواد العرض)'} — اضغط لإضافة أو شيل، والأسهم للترتيب
          {profile.manual && <button type="button" onClick={() => setProfile({ ...profile, services: [], manual: false })} style={{ marginInlineStart: 8, padding: '2px 10px', borderRadius: 999, border: '1px solid #3d8bfd', background: 'transparent', cursor: 'pointer' }}>↺ رجّع تلقائي</button>}
        </div>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', marginBottom: 10 }}>
          {BROCHURES.map((b) => <button key={b.key} type="button" onClick={() => toggle(b.key)}
            style={{ padding: '4px 10px', borderRadius: 999, border: '1px solid #3d8bfd', background: keys.includes(b.key) ? '#3d8bfd' : 'transparent', color: keys.includes(b.key) ? '#fff' : 'inherit', cursor: 'pointer' }}>{b.title}</button>)}
        </div>
        {services.map((s, i) => <div key={s.key} style={{ display: 'flex', gap: 6, alignItems: 'center', marginBottom: 6, flexWrap: 'wrap' }}>
          <button type="button" onClick={() => move(i, -1)} disabled={i === 0} aria-label="قبل">▲</button>
          <button type="button" onClick={() => move(i, 1)} disabled={i === services.length - 1} aria-label="بعد">▼</button>
          <b style={{ minWidth: 150 }}>{i + 1}. {s.title}</b>
          <input placeholder="الضمان (مثلاً: سنتان)" value={warranty(s.key)} style={{ flex: 1, minWidth: 160 }}
            onChange={(e) => setProfile({ ...profile, warranty: { ...profile.warranty, [s.key]: e.target.value } })} />
          <input placeholder="عمل مماثل (اسم المشروع / الموقع)" value={work(s.key)} style={{ flex: 1, minWidth: 200 }}
            onChange={(e) => setProfile({ ...profile, works: { ...profile.works, [s.key]: e.target.value } })} />
        </div>)}
        {!services.length && <div style={{ color: '#c0392b' }}>ما تعرّفت على خدمة من البنود — اختار الخدمات من فوق.</div>}
      </div>
      <div style={{ overflowX: 'auto' }}>
        <div className="qb" ref={ref}>{services.length ? pages : null}</div>
      </div>
    </div>
  )
}
