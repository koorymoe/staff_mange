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
/* (دازاي 12-02) «الدزاين كله يصير نفس دزاين البروشور»: خلفية فاتحة، عناوين كحلي ثگيلة وكلمة بمربع أزرق ملكي،
   النجمة الزرقاء، بطاقات زرقاء فاتحة مدوّرة، ومربعات كحلي للأرقام — مثل سلايدات بروشور الكاميرات. صفحات 4:3. */
.qb{direction:rtl;font-family:'Noto Kufi Arabic','Cairo',sans-serif;color:#1d2a4d}
.qb *{box-sizing:border-box;margin:0;padding:0}
.qb .pg{width:338.67mm;height:254mm;position:relative;overflow:hidden;background:linear-gradient(160deg,#f7faff 0%,#e9f0fb 100%);margin:0 auto 10mm;page-break-after:always;display:flex;flex-direction:column;padding:0 17mm}
.qb .pg:last-child{page-break-after:auto}
.qb .bar{position:absolute;top:0;left:0;right:0;height:2.4mm;background:#1238d8}
.qb .hd{display:flex;justify-content:space-between;align-items:center;padding:8mm 0 4mm;border-bottom:.5mm solid #0b1a4a;font-size:14pt;font-weight:700;color:#0b1a4a}
.qb .hd .en{font-family:'Noto Sans',sans-serif;font-size:12pt;color:#1238d8;letter-spacing:.3px}
.qb .sec{display:flex;align-items:center;gap:3mm;color:#1238d8;font-size:14pt;font-weight:700;margin-top:6mm}
.qb .sec svg{width:11mm;height:11mm;flex:none}
.qb h2{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:34pt;font-weight:900;margin:2mm 0 2mm;line-height:1.45;color:#0b1a4a}
.qb h2 em{font-style:normal;background:#1238d8;color:#fff;border-radius:4mm;padding:0 5mm 1.5mm;margin-right:2mm;display:inline-block;line-height:1.35}
.qb .sub{font-size:15pt;color:#3c4b72;margin-bottom:6mm}
.qb .ft{margin-top:auto;display:flex;justify-content:space-between;align-items:center;border-top:.5mm solid #0b1a4a;padding:4mm 0 7mm;font-size:12.5pt;color:#0b1a4a;font-weight:700;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .ft .mid{color:#3c4b72;font-weight:400;font-size:12pt}
.qb .info{display:grid;grid-template-columns:repeat(4,1fr);gap:4mm;margin:1mm 0 5mm}
.qb .info div{background:#dbe7fb;border-radius:4mm;padding:3mm 5mm}
.qb .info small{display:block;color:#1238d8;font-size:11.5pt;font-weight:700}
.qb .info b{display:block;font-size:14.5pt;color:#0b1a4a}
.qb table{width:100%;border-collapse:separate;border-spacing:0 3mm;font-size:15pt;margin-top:-3mm}
.qb th{background:#0b1a4a;color:#fff;padding:3.5mm 4mm;font-weight:700;font-size:16pt}
.qb th:first-child{border-radius:0 4mm 4mm 0}
.qb th:last-child{border-radius:4mm 0 0 4mm}
.qb td{background:#fff;color:#1d2a4d;padding:3.5mm 6mm;vertical-align:middle;box-shadow:0 .6mm 2mm rgba(11,26,74,.08)}
.qb td:first-child{border-radius:0 4mm 4mm 0}
.qb td:last-child{border-radius:4mm 0 0 4mm}
.qb td.s{text-align:center;font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-weight:800;color:#0b1a4a;font-size:17pt;line-height:1.6}
.qb td.b{text-align:center;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif;font-weight:700;color:#1238d8;font-size:18pt}
.qb .tot{background:#0b1a4a;border-radius:5mm;padding:5mm 10mm;margin-top:2mm;display:flex;justify-content:space-between;align-items:center;position:relative}
.qb .tot:after{content:'';position:absolute;bottom:2.4mm;right:10mm;width:22mm;height:1.2mm;border-radius:1mm;background:#3d8bfd}
.qb .tot span{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:22pt;font-weight:800;color:#fff}
.qb .tot b{font-size:32pt;font-weight:800;color:#fff;font-family:'Noto Sans','Noto Kufi Arabic',sans-serif}
.qb .feats{display:grid;grid-template-columns:1fr 1fr;gap:6mm}
.qb .feat{background:#dbe7fb;border-radius:5mm;padding:8mm 8mm;min-height:52mm}
.qb .feat h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:20pt;font-weight:800;margin-bottom:3mm;color:#0b1a4a}
.qb .feat p{font-size:14.5pt;color:#1d2a4d;line-height:1.9}
.qb .wh{display:flex;align-items:center;gap:3mm;font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:20pt;font-weight:900;color:#0b1a4a;margin:5mm 0 3mm}
.qb .wh svg{width:9mm;height:9mm}
.qb .feats.row{grid-template-columns:repeat(4,1fr);gap:4mm}
.qb .feats.row .feat{padding:5mm 6mm;min-height:0}
.qb .feats.row .feat h3{font-size:16pt;margin-bottom:1.5mm;color:#1238d8}
.qb .feats.row .feat p{font-size:12.3pt;line-height:1.75}
.qb .val{background:#fff;border-radius:5mm;padding:6mm 8mm;margin-bottom:6mm;box-shadow:0 .6mm 2mm rgba(11,26,74,.08);border-right:2mm solid #1238d8}
.qb .val h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:21pt;font-weight:900;margin-bottom:1mm;color:#0b1a4a}
.qb .val .pitch{display:inline-block;background:#1238d8;color:#fff;border-radius:3mm;font-size:14.5pt;font-weight:700;padding:1mm 4mm 1.6mm;margin:1mm 0 3mm}
.qb .val ul{list-style:none}
.qb .val li b{color:#1238d8}
.qb .val li{font-size:14pt;color:#1d2a4d;line-height:1.85;padding-right:6mm;position:relative;break-inside:avoid;margin-bottom:1.2mm}
.qb .val li:before{content:'';position:absolute;right:0;top:4.2mm;width:2.6mm;height:2.6mm;background:#1238d8;border-radius:.6mm;transform:rotate(45deg)}
.qb .dur{background:#0b1a4a;border-radius:5mm;padding:6mm 10mm;display:flex;justify-content:space-between;align-items:center}
.qb .dur span{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:19pt;color:#fff;font-weight:800}
.qb .dur b{font-size:30pt;color:#fff}
.qb .contact .box{background:#fff;border-radius:5mm;padding:7mm 9mm;box-shadow:0 .6mm 2mm rgba(11,26,74,.08)}
.qb .contact h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:25pt;font-weight:900;margin-bottom:4mm;color:#0b1a4a}
.qb .contact .ln{display:flex;justify-content:space-between;align-items:center;border-top:.4mm solid #c9d8f2;padding:5.5mm 0;font-size:19pt;color:#0b1a4a;font-weight:700}
.qb .contact .ln b{font-family:'Noto Sans',sans-serif;font-size:20pt;color:#fff;background:#1238d8;border-radius:3mm;padding:1mm 5mm}
.qb .muted{color:#3c4b72}
.qb .card{background:#fff;border-radius:5mm;display:flex;flex-direction:column;overflow:hidden;box-shadow:0 .6mm 2mm rgba(11,26,74,.08)}
.qb .card img{width:100%;height:70mm;object-fit:cover;display:block}
.qb .card .b{padding:6mm 7mm}
.qb .card h3{font-family:'Alexandria','Noto Kufi Arabic',sans-serif;font-size:20pt;font-weight:900;color:#0b1a4a;margin-bottom:2mm}
.qb .card p,.qb .card li{font-size:14pt;color:#1d2a4d;line-height:1.9}
/* سلايدات البروشور: المصممة بقياس الصفحة (full)، والقديمة العريضة ثنين ثنين (pair) */
.qb .pg.full,.qb .pg.pair{padding:0;background:#eef3fb;justify-content:center}
.qb .pg.full img{width:100%;height:100%;object-fit:cover;display:block}
.qb .pg.pair img{width:100%;height:50%;object-fit:contain;display:block}
@media print{.qb .pg{margin:0}}
`

// نجمة البروشور الزرقاء (٨ أذرع مفرّغة) — رسم بدل صورة حتى تبقى حادة بالطباعة
const Star = () => <svg viewBox="0 0 100 100" aria-hidden="true">
  {[0, 45, 90, 135].map((r) => <line key={r} x1="50" y1="8" x2="50" y2="92" transform={`rotate(${r} 50 50)`} stroke="#1238d8" strokeWidth="17" strokeLinecap="round" />)}
  {[0, 45, 90, 135].map((r) => <line key={`w${r}`} x1="50" y1="8" x2="50" y2="92" transform={`rotate(${r} 50 50)`} stroke="#f4f7fd" strokeWidth="7" strokeLinecap="round" />)}
</svg>

const FONT_LINK = 'https://fonts.googleapis.com/css2?family=Alexandria:wght@700;800;900&family=Noto+Kufi+Arabic:wght@400;700;800&family=Noto+Sans:wght@400;700&display=swap'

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
  // ١. الغلاف (دازاي 12-02): تصميم الشركة نفسه (الشعار، «قسم المشاريع الهندسية»، 6007 والـQR) — بلا
  // «قسم الحلول الأمنية». الصورة مرتّبة بـ٤:٣ بقياس صفحات البروفايل: public/brochures/v3/cover.jpg.
  // بيانات العرض (العميل، المشروع، الرقم، الصلاحية) بصفحة السعر.
  pageNo += 1
  pages.push(<div key="cover" className="pg full"><img src={brochureAsset('v3/cover.jpg')} alt="شركة الأماني — قسم المشاريع الهندسية" /></div>)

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
    <div className="sec"><Star />01 / الخدمة</div>
    <h2>{part.length === 1 ? <em>{part[0].title}</em> : <>الخدمات <em>المشمولة بالعرض</em></>}</h2>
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

  // ٤. السعر والضمان (دازاي 12-02): «المكونات كلها احذفها، خليلي فقط السعر الإجمالي» — الخدمة وماركاتها
  // والإجمالي — و«سلايد الضمان يصعد ويا سلايد السعر، يصيرن سلايد واحد»: الضمان وما بعد البيع تحت الإجمالي.
  const wLines = services.filter((s) => warranty(s.key)).map((s) => `${s.title}: ${warranty(s.key)}`)
  const sumPages = chunk(svcGroups, 3)
  sumPages.forEach((part, pi) => push(true, <>
    <div className="sec"><Star />02 / السعر والضمان</div>
    <h2>عرض السعر <em>الأولي</em></h2>
    {info}
    <table>
      <thead><tr><th style={{ width: '45%' }}>الخدمة</th><th>العلامات التجارية</th></tr></thead>
      <tbody>{part.map((g) => <tr key={g.key}>
        <td className="s">{g.title}</td>
        <td className="b">{g.brands.join(' • ') || '—'}</td>
      </tr>)}</tbody>
    </table>
    {pi === sumPages.length - 1 && <>
      <div className="tot"><span>السعر الإجمالي{q.taxPercent ? ' (شامل الضريبة)' : ''}</span><b dir="ltr">{fmt(q.netTotal)} د.ع</b></div>
      <div className="wh"><Star />الضمان وخدمات ما بعد البيع</div>
      <div className="feats row">
        <div className="feat"><h3>الضمان</h3><p>{wLines.length ? wLines.join(' • ') : 'مدة الضمان لكل جهاز حسب شروط الشركة المصنعة.'}</p></div>
        <div className="feat"><h3>الدعم الفني</h3><p>استقبال طلبات الدعم عبر خدمة الزبائن 6007 وفق المدد المتفق عليها.</p></div>
        <div className="feat"><h3>الصيانة الدورية</h3><p>زيارات وفحوص حسب الخطة أو الاشتراك المختار.</p></div>
        <div className="feat"><h3>قطع الغيار والاستبدال</h3><p>حسب شروط الضمان وتوفر القطع ونطاق العقد.</p></div>
      </div>
    </>}
  </>))
  withPages.forEach((sv) => { if (!BROCHURE_PAGES[sv.key].designed) pushImg(BROCHURE_PAGES[sv.key].after) })

  // ٦. شنو راح تقدملك هاي الخدمة
  const valPages = chunk(services, 2)
  valPages.forEach((part, pi) => push(true, <>
    <div className="sec"><Star />03 / القيمة المقدمة</div>
    <h2>ماذا ستقدم لك <em>{total === 1 ? 'هذه المنظومة؟' : 'هذه المنظومات؟'}</em></h2>
    <div className="sub">حلول مصممة لتمنحك الأمان والراحة والقيمة لسنوات.</div>
    {/* (دازاي 12-02) «عبارات تسويقية حسب كل خدمة»: جملة للخدمة، وكل نقطة تبدي بعبارة بارزة */}
    {part.map((s) => <div key={s.key} className="val"><h3>{s.title}</h3>
      {s.pitch && <div className="pitch">{s.pitch}</div>}
      <ul>{(s.benefits ?? [s.value]).map((b) => { const [lead, ...rest] = b.split(' — '); return <li key={b}>{rest.length ? <><b>{lead}</b> — {rest.join(' — ')}</> : b}</li> })}</ul></div>)}
    {pi === valPages.length - 1 && q.duration && <div className="dur"><span>مدة التنفيذ</span><b>{q.duration}</b></div>}
  </>))

  // ٧. تواصل معنا / احجز الآن
  push(true, <>
    <div className="sec"><Star />04 / تواصل معنا</div>
    <h2>احجز الآن — <em>لنبدأ مشروعك معاً</em></h2>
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
