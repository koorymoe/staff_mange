// (دازاي 11-30) «بروشور عرض السعر الأولي» — ملف مرافق لعرض السعر بنفس ترتيب نموذج دازاي (9 صفحات):
// الغلاف ← الخدمات المختارة ← ماذا ستقدم لك ← التجهيزات والماركات ← ملخص السعر ←
// الضمان وما بعد البيع ← منهجية التنفيذ ← أعمال مماثلة ← تواصل معنا.
// الخدمات تنأخذ من بنود العرض (أو يختارها المستخدم ويرتبها)، وكل قسم يجمع الخدمات بلا تكرار.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { api, type Quotation } from '../api'
import { numIQ as fmt } from '../utils/format'
import { notify } from '../ui/notify'
import {
  BROCHURES, BROCHURE_BY_KEY, BROCHURE_PAGES, OPTIONAL_PAGES, pageImg, brochureAsset, brandOfItem, detectServices, type BrochureProfile, type BrochureService,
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
/* (دازاي 12-01) قالب دازاي: صفحات 4:3 (960×720 نقطة)، كحلي، عناوين فاتحة، أزرق للتمييز */
.qb{direction:rtl;font-family:'Noto Kufi Arabic','Cairo',sans-serif;color:#eaf6f0}
.qb *{box-sizing:border-box;margin:0;padding:0}
.qb .pg{width:338.67mm;height:254mm;position:relative;overflow:hidden;background:#0b1730;margin:0 auto 10mm;page-break-after:always;display:flex;flex-direction:column;padding:0 17mm}
.qb .pg:last-child{page-break-after:auto}
.qb .bar{position:absolute;top:0;left:0;right:0;height:2.8mm;background:#3d8bfd}
.qb .hd{display:flex;justify-content:space-between;align-items:center;padding:9mm 0 4mm;border-bottom:1px solid #2a4a78;font-size:15pt;font-weight:700}
.qb .hd .en{font-family:'Noto Sans',sans-serif;font-size:13pt;color:#9fc3e8;letter-spacing:.3px}
.qb .sec{color:#9fc3e8;font-size:15pt;font-weight:700;margin-top:9mm}
.qb h2{font-size:39pt;font-weight:800;margin:4mm 0 2mm;line-height:1.35;color:#f3fbf6}
.qb .sub{font-size:15.6pt;color:#c9e3d6;margin-bottom:9mm}
.qb .ft{margin-top:auto;display:flex;justify-content:space-between;align-items:center;border-top:1px solid #2a4a78;padding:4mm 0 7mm;font-size:13pt;color:#9fc3e8;font-weight:700;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .ft .mid{color:#9fc3e8;font-weight:400;font-size:12.3pt}
.qb .info{display:grid;grid-template-columns:repeat(4,1fr);background:#10294f;margin:2mm 0 8mm}
.qb .info div{padding:2.5mm 5mm;border-left:1px solid #2a4a78}
.qb .info div:last-child{border-left:none}
.qb .info small{display:block;color:#9fc3e8;font-size:11.7pt}
.qb .info b{display:block;font-size:14.3pt;color:#d6f3e3}
.qb table{width:100%;border-collapse:collapse;font-size:15pt}
.qb th{background:#3d8bfd;color:#f3fbf6;padding:5mm 4mm;font-weight:700;font-size:16.2pt;border:1px solid #2a4a78}
.qb td{background:#10294f;color:#c9f0da;padding:4mm 6mm;border:1px solid #2a4a78;vertical-align:middle}
.qb td.s{text-align:center;font-weight:800;color:#e3f6ec;font-size:18.2pt;line-height:1.9}
.qb td.b{text-align:center;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif;font-weight:700;color:#9fc3e8;font-size:18.2pt}
.qb td .it{padding:3.4mm 0;border-bottom:1px solid #2a4a78}
.qb td .it:last-child{border-bottom:none}
.qb .tot{background:#3d8bfd;padding:7mm 9mm;margin-top:7mm;display:flex;justify-content:space-between;align-items:center}
.qb .tot span{font-size:22.1pt;font-weight:800;color:#f3fbf6}
.qb .tot b{font-size:32.5pt;font-weight:800;color:#f3fbf6;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .feats{display:grid;grid-template-columns:1fr 1fr;gap:8mm 9mm}
.qb .feat{background:#10294f;padding:9mm 8mm;border-right:1.6mm solid #3d8bfd;min-height:58mm}
.qb .feat h3{font-size:20.8pt;margin-bottom:4mm;color:#f3fbf6}
.qb .feat p{font-size:15pt;color:#c9e3d6;line-height:2}
.qb .val{background:#10294f;padding:7mm 8mm;border-right:1.6mm solid #3d8bfd;margin-bottom:7mm}
.qb .val h3{font-size:20.8pt;margin-bottom:3mm;color:#f3fbf6}
.qb .val ul{list-style:none}
.qb .val li{font-size:14.3pt;color:#c9e3d6;line-height:1.9;padding-right:5mm;position:relative;break-inside:avoid;margin-bottom:1.5mm}
.qb .val li:before{content:'';position:absolute;right:0;top:4.4mm;width:2.4mm;height:2.4mm;background:#3d8bfd;border-radius:50%}
.qb .dur{background:#10294f;padding:6mm 9mm;border-right:1.6mm solid #3d8bfd;display:flex;justify-content:space-between;align-items:center}
.qb .dur span{font-size:19.5pt;color:#9fc3e8;font-weight:700}
.qb .dur b{font-size:31.2pt;color:#f3fbf6}
.qb .cover{flex-direction:row;padding:0}
.qb .cover .ph{width:50%;border-left:2mm solid #3d8bfd;overflow:hidden}
.qb .cover .ph img{width:100%;height:100%;object-fit:cover;display:block}
.qb .cover .tx{flex:1;padding:22mm 17mm 14mm;display:flex;flex-direction:column}
.qb .cover .co{font-size:34pt;font-weight:800;color:#f3fbf6;line-height:1.3}
.qb .cover .tl{color:#f0a63a;font-size:14pt;font-weight:700}
.qb .cover .en{font-family:'Noto Sans',sans-serif;font-size:10.5pt;color:#9fc3e8;font-weight:700;margin-top:1mm}
.qb .cover h1{font-size:34pt;font-weight:800;line-height:1.6;margin:16mm 0 4mm;color:#f3fbf6}
.qb .cover .tg{color:#9fc3e8;font-size:16pt;font-weight:700;padding-bottom:9mm;border-bottom:1px solid #2a4a78}
.qb .cover dl{display:grid;grid-template-columns:auto 1fr;gap:6mm 14mm;margin-top:9mm;font-size:13pt}
.qb .cover dt{color:#c9e3d6;font-weight:700}
.qb .cover dd{color:#b9f0cf}
.qb .cover .dt{font-family:'Noto Sans',sans-serif;font-size:10.5pt;color:#9fc3e8;font-weight:700;margin-top:auto}
.qb .contact .box{background:#10294f;padding:8mm 9mm;border-right:1.6mm solid #3d8bfd}
.qb .contact h3{font-size:26pt;margin-bottom:5mm;color:#f3fbf6}
.qb .contact .ln{display:flex;justify-content:space-between;border-top:1px solid #2a4a78;padding:6mm 0;font-size:19.5pt;color:#e3f6ec}
.qb .contact .ln b{font-family:'Noto Sans',sans-serif;font-size:20.8pt;color:#9fc3e8}
.qb .muted{color:#9fc3e8}
.qb .card{background:#10294f;border-right:1.6mm solid #3d8bfd;display:flex;flex-direction:column;overflow:hidden}
.qb .card img{width:100%;height:70mm;object-fit:cover;display:block}
.qb .card .b{padding:6mm 7mm}
.qb .card h3{font-size:20.8pt;color:#f3fbf6;margin-bottom:2mm}
.qb .card p,.qb .card li{font-size:14.3pt;color:#c9e3d6;line-height:1.9}
/* سلايدات البروشور: المصممة بقياس الصفحة (full)، والقديمة العريضة ثنين ثنين (pair) */
.qb .pg.full,.qb .pg.pair{padding:0;background:#0b1730;justify-content:center}
.qb .pg.full img{width:100%;height:100%;object-fit:cover;display:block}
.qb .pg.pair img{width:100%;height:50%;object-fit:contain;display:block}
@media print{.qb .pg{margin:0}}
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

  const total = services.length
  const validity = q.validUntil ? q.validUntil.slice(0, 10).split('-').reverse().join('/') : '—'
  let pageNo = 0
  const pages: ReactNode[] = []
  const Head = () => <div className="hd"><span>شركة الأماني &nbsp;|&nbsp; بروشور عرض السعر الأولي</span><span className="en">AL AMANI / PROJECT PROPOSAL</span></div>
  const Foot = ({ n }: { n: number }) => <div className="ft"><span>ALAMANI.IQ</span><span className="mid">عرض رقم {q.quotationNumber}</span><span style={{ direction: 'ltr' }}>{String(n).padStart(2, '0')} / {String(pageNo).padStart(2, '0')}</span></div>
  const push = (_dark: boolean, body: ReactNode) => {
    flushImgs()
    pageNo += 1
    const n = pageNo
    pages.push(<div key={n} className="pg"><div className="bar" /><Head />{body}<Foot n={n} /></div>)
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
  // (دازاي 12-01) «كل ثنين من هذن الزغار يصيرن سلايد واحد»: صفحات البروشور تنجمع ثنين ثنين بصفحة وحدة
  let pending: number[] = []
  const flushImgs = () => {
    if (pending.length % 2 === 1) {
      // «ميصير يضل فراغ»: العدد فردي ← تنشال أقل صفحة أهمية (أو الوحيدة إذا بس وحدة ما تنشال)
      const drop = OPTIONAL_PAGES.find((n) => pending.includes(n))
      if (drop !== undefined) pending = pending.filter((n) => n !== drop)
    }
    for (let i = 0; i < pending.length; i += 2) {
      const pair = pending.slice(i, i + 2)
      pageNo += 1
      pages.push(<div key={`p${pair.join('-')}`} className="pg pair">{pair.map((n) => <img key={n} src={pageImg(n)} alt="" />)}</div>)
    }
    pending = []
  }
  const pushImg = (nums: number[] | undefined) => (nums ?? []).forEach((num) => {
    if (shownPages.has(num)) return
    shownPages.add(num)
    pending.push(num)
  })
  const withPages = services.filter((s) => BROCHURE_PAGES[s.key])

  // (دازاي 12-01) الترتيب النهائي: غلاف الملف نفسه (ص١ بتصميمه) ← جزء بروشور الخدمة الي يشرح شغلها
  // (بلا تعريف الشركة ولا «قيمنا») ← البراندات ← السعر ← الضمان وما بعد الخدمة ← شنو تقدملك ← تواصل/احجز الآن.
  // ١. الغلاف (دازاي 12-01): لوحة كحلي بلوگو الأماني وبيانات العرض، وصورة الخدمة الي بيها فلوس أكثر —
  // صورها من بروشورات الخدمات (public/brochures/<خدمة>-cover.jpg).
  const amountBy = new Map<string, number>()
  q.items.forEach((it, i) => { const k = detected.byItem[i]; if (k && keys.includes(k)) amountBy.set(k, (amountBy.get(k) ?? 0) + (it.totalPrice || 0)) })
  const mainSvc = [...services].sort((a, b) => (amountBy.get(b.key) ?? 0) - (amountBy.get(a.key) ?? 0))[0]
  pageNo += 1
  pages.push(
    <div key="cover" className="pg cover">
      <div className="ph">{mainSvc && <img src={brochureAsset(`${mainSvc.key}-cover.jpg`)} alt="" />}</div>
      <div className="tx">
        <div className="co">شركة الأماني</div>
        <div className="tl">جودة · ضمان · سعر مميز</div>
        <div className="en">AL AMANI / ENGINEERING SOLUTIONS</div>
        <h1>بروشور عرض السعر الأولي</h1>
        <div className="tg">{total === 1 ? `حلول ${services[0].title} لمشروعك` : `حلول ${services.map((x) => x.title).join(' و')} لمشروعك`}</div>
        <dl>
          <dt>العميل</dt><dd>{q.customerName}</dd>
          <dt>المشروع</dt><dd>{q.projectName || '—'}</dd>
          <dt>رقم العرض</dt><dd><bdi dir="ltr">{q.quotationNumber}</bdi></dd>
          <dt>صلاحية العرض</dt><dd><bdi dir="ltr">{validity}</bdi></dd>
        </dl>
        <div className="dt">PRELIMINARY PROPOSAL / {new Date().toISOString().slice(0, 10)}</div>
      </div>
    </div>,
  )

  // ٢. جزء البروشور الي يشرح شغل كل خدمة (التعريف بالخدمة والأنظمة والأعمال)
  // الخدمة الي إلها سلايدات مصممة بقياس البروفايل تنعرض هي (كل وحدة صفحة)، وغيرها من الملف القديم ثنين ثنين
  withPages.forEach((sv) => {
    const bp = BROCHURE_PAGES[sv.key]
    if (bp.designed?.length) {
      flushImgs()
      bp.designed.forEach((src) => { pageNo += 1; pages.push(<div key={src} className="pg full"><img src={brochureAsset(src)} alt="" /></div>) })
      return
    }
    pushImg(bp.intro)
    pushImg(bp.works)
    pushImg(bp.brands)
  })
  // خدمة ماإلها صفحات بالملف (مثل الشبكات): بطاقة تعريف بشغلها بس
  const noPages = services.filter((sv) => !BROCHURE_PAGES[sv.key])
  if (noPages.length) chunk(noPages, 2).forEach((part) => push(true, <>
    <div className="sec">01 / الخدمة</div>
    <h2>{part.length === 1 ? part[0].title : 'الخدمات المشمولة بالعرض'}</h2>
    <div className="sub">تصميم وتجهيز وتنفيذ ودعم فني حسب نطاق المشروع.</div>
    <div style={{ display: 'grid', gridTemplateColumns: `repeat(${part.length}, 1fr)`, gap: '8mm' }}>
      {part.map((s) => <div key={s.key} className="card">
        {(() => { const src = once(s.work); return src ? <img src={src} alt="" /> : null })()}
        <div className="b"><h3>{s.title}</h3><p>{s.short}</p>
          <ul style={{ listStyle: 'none', marginTop: '2mm', columns: 2 }}>{s.products.map((x) => <li key={x}>• {x}</li>)}</ul></div>
      </div>)}
    </div>
  </>))

  // ٣. البراندات: صفحات ماركات البروشور + الأجهزة والماركات من بنود العرض
  const svcGroups = groups.map((g) => {
    const brands = Array.from(new Set(g.items.map((it) => brandOfItem(it)).filter(Boolean))) as string[]
    return { ...g, brands: brands.length ? brands : (g.key !== 'other' ? BROCHURE_BY_KEY[g.key].brands.slice(0, 3) : []) }
  })
  const info = <div className="info">
    <div><small>العميل</small><b>{q.customerName}</b></div>
    <div><small>المشروع</small><b>{q.projectName || '—'}</b></div>
    <div><small>رقم العرض</small><b><bdi dir="ltr">{q.quotationNumber}</bdi></b></div>
    <div><small>صالح لغاية</small><b><bdi dir="ltr">{validity}</bdi></b></div>
  </div>

  // ٤. السعر — الأجهزة والماركات لكل خدمة، والسعر الإجمالي بس من عرض السعر
  const sumPages = chunk(svcGroups, 2)
  const perRow = (n: number) => (n > 1 ? 3 : 4)
  sumPages.forEach((part, pi) => push(true, <>
    <div className="sec">02 / العلامات التجارية والسعر</div>
    <h2>عرض السعر الأولي</h2>
    {info}
    <table>
      <thead><tr><th style={{ width: '22%' }}>الخدمة</th><th>الأجهزة والمواصفات</th><th style={{ width: '22%' }}>العلامات التجارية</th></tr></thead>
      <tbody>{part.map((g) => <tr key={g.key}>
        <td className="s">{g.title}</td>
        <td>{g.items.slice(0, perRow(part.length)).map((it, i) => <div key={i} className="it">{it.productName}{it.modelName ? ` — ${it.modelName}` : ''}{it.quantity > 1 ? ` (×${it.quantity})` : ''}</div>)}
          {g.items.length > perRow(part.length) && <div className="it muted">+ {g.items.length - perRow(part.length)} بند آخر</div>}</td>
        <td className="b">{g.brands.join(' • ') || '—'}</td>
      </tr>)}</tbody>
    </table>
    {pi === sumPages.length - 1 && <div className="tot"><span>السعر الإجمالي{q.taxPercent ? ' (شامل الضريبة)' : ''}</span><b dir="ltr">{fmt(q.netTotal)} د.ع</b></div>}
  </>))

  // ٥. الضمانات وشنو نقدم بعد الخدمة
  const wLines = services.filter((s) => warranty(s.key)).map((s) => `${s.title}: ${warranty(s.key)}`)
  push(true, <>
    <div className="sec">03 / الضمان وخدمات ما بعد البيع</div>
    <h2>التزام يستمر بعد التسليم</h2>
    <div className="sub">الضمان والدعم وفق شروط كل منتج وعقد الخدمة، ولا تُدرج خدمات غير مشمولة بالعرض.</div>
    <div className="feats">
      <div className="feat"><h3>الضمان</h3><p>{wLines.length ? wLines.join(' • ') : 'مدة الضمان لكل جهاز حسب شروط الشركة المصنعة.'}</p></div>
      <div className="feat"><h3>الدعم الفني</h3><p>استقبال طلبات الدعم عبر خدمة الزبائن 6007 وفق المدد المتفق عليها.</p></div>
      <div className="feat"><h3>الصيانة الدورية</h3><p>زيارات وفحوص حسب الخطة أو الاشتراك المختار.</p></div>
      <div className="feat"><h3>قطع الغيار والاستبدال</h3><p>حسب شروط الضمان وتوفر القطع ونطاق العقد.</p></div>
    </div>
  </>)
  withPages.forEach((sv) => { if (!BROCHURE_PAGES[sv.key].designed) pushImg(BROCHURE_PAGES[sv.key].after) })

  // ٦. شنو راح تقدملك هاي الخدمة
  const valPages = chunk(services, 2)
  valPages.forEach((part, pi) => push(true, <>
    <div className="sec">04 / القيمة المقدمة</div>
    <h2>{total === 1 ? 'ماذا ستقدم لك هذه المنظومة؟' : 'ماذا ستقدم لك هذه المنظومات؟'}</h2>
    <div className="sub">تُشتق المخرجات من الأجهزة والبنود المدرجة فعلياً في العرض.</div>
    {part.map((s) => <div key={s.key} className="val"><h3>{s.title}</h3>
      <ul>{(s.benefits ?? [s.value]).map((b) => <li key={b}>{b}</li>)}</ul></div>)}
    {pi === valPages.length - 1 && q.duration && <div className="dur"><span>مدة التنفيذ</span><b>{q.duration}</b></div>}
  </>))

  // ٧. تواصل معنا / احجز الآن
  push(true, <>
    <div className="sec">05 / تواصل معنا</div>
    <h2>احجز الآن — لنبدأ مشروعك معاً</h2>
    <div className="sub">شركة الأماني للتجارة العامة | كربلاء المقدسة — هذا العرض صالح لغاية <bdi dir="ltr">{validity}</bdi></div>
    <div className="contact">
      <div className="box"><h3>للحجز والاستفسار</h3>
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
<link href="${FONT_LINK}" rel="stylesheet"><style>@page{size:338.67mm 254mm;margin:0}body{margin:0;-webkit-print-color-adjust:exact;print-color-adjust:exact}${CSS}</style></head>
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
