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
.qb{direction:rtl;font-family:'Noto Kufi Arabic','Cairo',sans-serif;color:#0f1f3d}
.qb *{box-sizing:border-box;margin:0;padding:0}
/* (دازاي 12-01) كل الصفحات A4 بالعرض — وسلايدات البروشور العريضة كل ثنين بصفحة وحدة */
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
.qb .cover .ph{width:48%;border-left:2mm solid #3d8bfd;overflow:hidden}
.qb .cover .ph img{width:100%;height:100%;object-fit:cover;display:block}
.qb .cover .tx{flex:1;padding:10mm 13mm;display:flex;flex-direction:column}
.qb .cover .logo{height:20mm;width:auto;align-self:flex-start;object-fit:contain;margin-bottom:3mm}
.qb .cover .en{font-family:'Noto Sans',sans-serif;font-size:9.5pt;color:#8db8ff;font-weight:700}
.qb .cover .co{color:#8db8ff;font-size:15pt;font-weight:700;margin-top:8mm}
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
.qb .info{display:flex;flex-wrap:wrap;gap:3mm 8mm;background:#eaf2fd;padding:3mm 5mm;margin-bottom:4mm;font-size:10.5pt}
.qb .info b{color:#2d6cdf}
/* (12-01) صفحات ملف البروشورات المعتمد — صورة كاملة بمقاسها العريض */
.qb .pg.wide{width:297mm;height:105mm;padding:0;background:#071630}
.qb .pg.pair img{width:100%;height:50%;object-fit:contain;display:block}
.qb .pg.pair img + img{border-top:1.5mm solid #071630}

/* ═══ (دازاي 12-01) نموذج «ألوان البروشور ونسقه»: رمادي فاتح، أزرق ملكي، عنوان بمربع أزرق، شريط جانبي باسم الخدمة ═══ */
.qb .tab{display:none}
.qb.t-brochure .pg{background:#dedfe1;color:#1b1f5e;padding-right:24mm}
.qb.t-brochure .pg.dark{background:#dedfe1;color:#1b1f5e}
.qb.t-brochure .pg.pair{padding:0;background:#fff}
.qb.t-brochure .bar{display:none}
.qb.t-brochure .tab{display:flex;position:absolute;top:0;right:0;width:15mm;height:62mm;background:#f2f2f3;border-bottom-left-radius:9mm;flex-direction:column;align-items:center;justify-content:space-between;padding:5mm 0}
.qb.t-brochure .tab span{writing-mode:vertical-rl;color:#2433d1;font-weight:800;font-size:11pt}
.qb.t-brochure .tab i{width:8mm;height:8mm;border-radius:50%;background:#0a0183;display:block}
.qb.t-brochure .hd,.qb.t-brochure .dark .hd{border-color:#c4c6cc;color:#1b1f5e}
.qb.t-brochure .hd .en,.qb.t-brochure .dark .hd .en{color:#2433d1}
.qb.t-brochure .sec,.qb.t-brochure .dark .sec{color:#2433d1}
.qb.t-brochure h2{align-self:flex-start;background:#2433d1;color:#fff;padding:0 5mm;font-size:23pt}
.qb.t-brochure .sub,.qb.t-brochure .dark .sub{color:#3d4470}
.qb.t-brochure .ft,.qb.t-brochure .dark .ft{border-color:#c4c6cc;color:#2433d1}
.qb.t-brochure .card,.qb.t-brochure .feat{background:#fff !important;border-right:1.4mm solid #2433d1}
.qb.t-brochure .card .b{border-top-color:#2433d1}
.qb.t-brochure .card h3,.qb.t-brochure .feat h3{color:#2433d1}
.qb.t-brochure .row{background:#2433d1}
.qb.t-brochure .row .t{border-right-color:#0a0183}
.qb.t-brochure .row .t p{color:#e8eaff}
.qb.t-brochure th{background:#2433d1}
.qb.t-brochure tr:nth-child(even) td{background:#eef0ff}
.qb.t-brochure .tot{background:#0a0183}
.qb.t-brochure .tot .l2 b{color:#fff}
.qb.t-brochure .info{background:#fff}
.qb.t-brochure .info b{color:#2433d1}
.qb.t-brochure .contact .box{background:#2433d1}
.qb.t-brochure .contact .ln{border-color:#5a64e0}
.qb.t-brochure .cover{background:#dedfe1;color:#1b1f5e}
.qb.t-brochure .cover .ph{border-left-color:#2433d1}
.qb.t-brochure .cover .en,.qb.t-brochure .cover .tg,.qb.t-brochure .cover dt{color:#2433d1}
.qb.t-brochure .cover h1{background:#2433d1;color:#fff;padding:1mm 5mm;align-self:flex-start}
.qb.t-brochure .cover .tg{border-color:#b9bcc6}
.qb .cover .logo.c{display:none}
.qb.t-brochure .cover .logo.d{display:none}
.qb.t-brochure .cover .logo.c{display:block}

/* (دازاي 12-01) كل الصفحات المولّدة بألوان الغلاف الكحلي */
.qb .dark .card{background:#0f2a52 !important}
.qb .dark .card h3,.qb .dark .feat h3{color:#fff}
.qb .dark .card .tag{color:#8db8ff}
.qb .dark .spec{color:#c9d6ea}
.qb .dark .feat{background:#0f2a52}
.qb .dark .feat p{color:#c9d6ea}
.qb .dark td{background:#0f2a52;color:#e3ebf7}
.qb .dark tr:nth-child(even) td{background:#13325f}
.qb .dark td.s{color:#fff}
.qb .dark th{background:#3d8bfd}
.qb .dark .info{background:#0f2a52;color:#e3ebf7}
.qb .dark .info b{color:#8db8ff}
.qb .dark .tot{background:#3d8bfd}
.qb .dark .tot .l2 b{color:#fff}
.qb .dark .muted{color:#8da2c4}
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
  const theme = profile.theme ?? 'classic'
  const tabTitle = total === 1 ? services[0].title : 'عرض السعر'
  const validity = q.validUntil ? q.validUntil.slice(0, 10).split('-').reverse().join('/') : '—'
  let pageNo = 0
  const pages: ReactNode[] = []
  const Head = () => <div className="hd"><span>شركة الأماني &nbsp;|&nbsp; بروشور عرض السعر الأولي</span><span className="en">AL AMANI / PROJECT PROPOSAL</span></div>
  const Foot = ({ n }: { n: number }) => <div className="ft"><span>ALAMANI.IQ</span><span className="mid">عرض رقم {q.quotationNumber}</span><span style={{ direction: 'ltr' }}>{String(n).padStart(2, '0')} / {String(pageNo).padStart(2, '0')}</span></div>
  const push = (dark: boolean, body: ReactNode) => {
    flushImgs()
    pageNo += 1
    const n = pageNo
    pages.push(<div key={n} className={`pg${dark ? ' dark' : ''}`}><div className="bar" /><div className="tab"><span>{tabTitle}</span><i /></div><Head />{body}<Foot n={n} /></div>)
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
        <img className="logo d" src={brochureAsset('logo-dark.png')} alt="شركة الأماني" />
        <img className="logo c" src={brochureAsset('logo-color.svg')} alt="شركة الأماني" />
        <div className="en">AL AMANI / ENGINEERING SOLUTIONS</div>
        <h1>بروشور عرض السعر الأولي</h1>
        <div className="tg">{total === 1 ? `حلول ${services[0].title} لمشروعك` : `حلول ${services.map((x) => x.title).join(' و')} لمشروعك`}</div>
        <dl>
          <dt>العميل</dt><dd>{q.customerName}</dd>
          <dt>المشروع</dt><dd>{q.projectName || '—'}</dd>
          <dt>رقم العرض</dt><dd><bdi dir="ltr">{q.quotationNumber}</bdi></dd>
          <dt>صلاحية العرض</dt><dd><bdi dir="ltr">{validity}</bdi></dd>
        </dl>
        <div className="en" style={{ marginTop: 'auto' }}>PRELIMINARY PROPOSAL / {new Date().toISOString().slice(0, 10)}</div>
      </div>
    </div>,
  )

  // ٢. جزء البروشور الي يشرح شغل كل خدمة (التعريف بالخدمة والأنظمة والأعمال)
  withPages.forEach((sv) => {
    const bp = BROCHURE_PAGES[sv.key]
    pushImg(bp.intro)
    pushImg(bp.works)
  })
  // ماركات البروشور ويا نفس الدفعة — حتى السلايدات تنجمع ثنين ثنين بلا فراغ
  withPages.forEach((sv) => pushImg(BROCHURE_PAGES[sv.key].brands))
  // خدمة ماإلها صفحات بالملف (مثل الشبكات): بطاقة تعريف بشغلها بس
  const noPages = services.filter((sv) => !BROCHURE_PAGES[sv.key])
  if (noPages.length) chunk(noPages, 3).forEach((part) => push(true, <>
    <div className="sec">01 / الخدمة</div>
    <h2>{part.length === 1 ? part[0].title : 'الخدمات المشمولة بالعرض'}</h2>
    <div className="sub">تصميم وتجهيز وتنفيذ ودعم فني حسب نطاق المشروع.</div>
    <div className="grid" style={{ gridTemplateColumns: `repeat(${Math.max(part.length, 1)}, 1fr)` }}>
      {part.map((s) => <div key={s.key} className="card" style={{ background: '#eaf2fd' }}>
        {(() => { const src = once(s.work); return src ? <img src={src} alt="" style={{ height: '62mm' }} /> : null })()}
        <div className="b"><div className="tag">{s.tag}</div><h3>{s.title}</h3><p>{s.short}</p>
          <div className="spec" style={{ marginTop: '1mm', columns: 2 }}>{s.products.map((x) => <div key={x}>• {x}</div>)}</div></div>
      </div>)}
    </div>
  </>))

  // ٣. البراندات: صفحات ماركات البروشور + الأجهزة والماركات من بنود العرض
  const svcGroups = groups.map((g) => {
    const brands = Array.from(new Set(g.items.map((it) => brandOfItem(it)).filter(Boolean))) as string[]
    return { ...g, brands: brands.length ? brands : (g.key !== 'other' ? BROCHURE_BY_KEY[g.key].brands.slice(0, 3) : []) }
  })
  const info = <div className="info">
    <span><b>العميل:</b> {q.customerName}</span>
    {q.projectName && <span><b>المشروع:</b> {q.projectName}</span>}
    <span><b>رقم العرض:</b> <bdi dir="ltr">{q.quotationNumber}</bdi></span>
    <span><b>صالح لغاية:</b> <bdi dir="ltr">{validity}</bdi></span>
  </div>

  // ٤. السعر — الأجهزة والماركات لكل خدمة، والسعر الإجمالي بس من عرض السعر
  const sumPages = chunk(svcGroups, 3)
  sumPages.forEach((part, pi) => push(true, <>
    <div className="sec">02 / البراندات والسعر</div>
    <h2>عرض السعر الأولي</h2>
    {info}
    <table>
      <thead><tr><th style={{ width: '22%' }}>الخدمة</th><th>الأجهزة والمواصفات</th><th style={{ width: '22%' }}>العلامات التجارية</th></tr></thead>
      <tbody>{part.map((g) => <tr key={g.key}>
        <td className="s">{g.title}</td>
        <td>{g.items.slice(0, 4).map((it, i) => <div key={i}>• {it.productName}{it.modelName ? ` — ${it.modelName}` : ''}{it.quantity > 1 ? ` (×${it.quantity})` : ''}</div>)}
          {g.items.length > 4 && <div className="muted">+ {g.items.length - 4} بنود أخرى</div>}</td>
        <td style={{ fontFamily: "'Noto Sans','Noto Kufi Arabic',sans-serif", fontWeight: 700, color: '#2d6cdf' }}>{g.brands.join(' • ') || '—'}</td>
      </tr>)}</tbody>
    </table>
    {pi === sumPages.length - 1 && <div className="tot">
      <div className="l2"><span>السعر الإجمالي{q.taxPercent ? ' (شامل الضريبة)' : ''}</span><b dir="ltr">{fmt(q.netTotal)} د.ع</b></div>
    </div>}
  </>))

  // ٥. الضمانات وشنو نقدم بعد الخدمة
  const wLines = services.filter((s) => warranty(s.key)).map((s) => `${s.title}: ${warranty(s.key)}`)
  push(true, <>
    <div className="sec">03 / الضمان وخدمات ما بعد البيع</div>
    <h2>التزام يستمر بعد التسليم</h2>
    <div className="sub">الضمان والدعم وفق شروط كل منتج وعقد الخدمة، ولا تُدرج خدمات غير مشمولة بالعرض.</div>
    <div style={{ flex: 1, display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '3mm', maxHeight: '118mm' }}>
      <div className="feat"><h3>الضمان</h3><p>{wLines.length ? wLines.join(' • ') : 'مدة الضمان لكل جهاز حسب شروط الشركة المصنعة.'}</p></div>
      <div className="feat"><h3>الدعم الفني</h3><p>استقبال طلبات الدعم عبر خدمة الزبائن 6007 وفق المدد المتفق عليها.</p></div>
      <div className="feat"><h3>الصيانة الدورية</h3><p>زيارات وفحوص حسب الخطة أو الاشتراك المختار.</p></div>
      <div className="feat"><h3>قطع الغيار والاستبدال</h3><p>حسب شروط الضمان وتوفر القطع ونطاق العقد.</p></div>
    </div>
  </>)
  withPages.forEach((sv) => pushImg(BROCHURE_PAGES[sv.key].after))

  // ٦. شنو راح تقدملك هاي الخدمة
  chunk(services, 3).forEach((part) => push(true, <>
    <div className="sec">04 / القيمة المقدمة</div>
    <h2>{total === 1 ? 'ماذا ستقدم لك هذه المنظومة؟' : 'ماذا ستقدم لك هذه المنظومات؟'}</h2>
    <div className="sub">تُشتق المخرجات من الأجهزة والبنود المدرجة فعلياً في العرض{q.duration ? ` — مدة التنفيذ: ${q.duration}` : ''}.</div>
    {part.map((s) => <div key={s.key} className="row"><div className="t"><h3>{s.title}</h3><p>{s.value}</p></div></div>)}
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
<link href="${FONT_LINK}" rel="stylesheet"><style>@page{size:A4 landscape;margin:0}body{margin:0;-webkit-print-color-adjust:exact;print-color-adjust:exact}${CSS}</style></head>
<body><div class="qb${theme === 'brochure' ? ' t-brochure' : ''}">${html}</div></body></html>`)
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
        <div className={`qb${theme === 'brochure' ? ' t-brochure' : ''}`} ref={ref}>{services.length ? pages : null}</div>
      </div>
    </div>
  )
}
