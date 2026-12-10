import { useEffect, useState } from 'react'
import { api, errMsg, post, put } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead } from '../ui/kit'
import { toast } from '../ui/toast'

// ═══ ☀️ حاسبة الطاقة الشمسية — نقل «حاسبة الطاقة السريعة» و«اقتراح الأسعار حسب السعة» من النظام القديم ═══
// نفس المعادلات بالضبط كافتراضي، بس **كل رقم يدوي**: ساعات الشمس، اللوح، جهد البطارية، عمق التفريغ، أيام الشهر،
// وأسعار الكيلوواط والأمبير — وتگدر تكتب السعة والألواح والبطارية بإيدك فوگ المحسوب. الحساب بالسيرفر، وما ينحفظ شي.

type Params = { sunHours: number; panelW: number; batteryV: number; dod: number; daysInMonth: number; ironPerKW: number; programPerKW: number; installPerKW: number; ironPerAmp: number; programPerAmp: number; installPerAmp: number }
type Line = { label: string; qty: number; unit: string; price: number }
type Out = { params: Params; dailyKWh: number; kwCalc: number; kw: number; panelsCalc: number; panels: number; batteryAhCalc: number; batteryAh: number; arrayKWp: number; capNum: number; capUnit: string; sugIron: number; sugProgram: number; sugInstall: number; rows: Line[]; subtotal: number; discount: number; total: number; notes: string[] }

const P_LABEL: [keyof Params, string, string, number?][] = [
  ['sunHours', 'ساعات الشمس الفعّالة', 'ساعة/يوم', 0.1], ['panelW', 'قدرة اللوح', 'W'], ['batteryV', 'جهد البطارية', 'V'], ['dod', 'عمق التفريغ', '0–1', 0.05], ['daysInMonth', 'أيام الشهر', 'يوم'],
  ['ironPerKW', 'الحدادة لكل kW', 'د.ع'], ['programPerKW', 'البرمجة لكل kW', 'د.ع'], ['installPerKW', 'التنصيب لكل kW', 'د.ع'],
  ['ironPerAmp', 'الحدادة لكل أمبير', 'د.ع'], ['programPerAmp', 'البرمجة لكل أمبير', 'د.ع'], ['installPerAmp', 'التنصيب لكل أمبير', 'د.ع'],
]
const iqd = (v: number) => Math.round(v).toLocaleString('en-US') + ' د.ع'
const num = (s: string) => (s.trim() === '' ? 0 : Number(s.replace(/,/g, '')) || 0)

export default function SolarCalc() {
  const s = useSession()
  const canCalc = s.can('elecdesign.calc')
  const canSet = s.can('elecdesign.settings')
  const def = useLoad(() => (canCalc ? api<{ defaults: Params; legacy: Params }>('/elec/solar-calc') : Promise.resolve(null)), [canCalc])
  const [monthly, setMonthly] = useState('500')
  const [daily, setDaily] = useState('')
  const [p, setP] = useState<Partial<Record<keyof Params, string>>>({})
  const [man, setMan] = useState({ kw: '', panels: '', batteryAh: '' })
  const [cap, setCap] = useState('')
  const [prices, setPrices] = useState({ panelPrice: '', inverterQty: '1', inverterPrice: '', batteryQty: '1', batteryPrice: '', boardPrice: '', warranty: '', discount: '' })
  const [costs, setCosts] = useState<{ iron: string; program: string; install: string }>({ iron: '', program: '', install: '' })
  const [lines, setLines] = useState<{ label: string; qty: string; unit: string; price: string }[]>([])
  const [out, setOut] = useState<Out | null>(null)
  const [err, setErr] = useState('')
  const [settings, setSettings] = useState(false)

  useEffect(() => {
    if (!canCalc) return
    const params: Partial<Params> = {}
    for (const [k] of P_LABEL) if ((p[k] ?? '').trim() !== '') params[k] = num(p[k]!)
    const opt = (v: string) => (v.trim() === '' ? null : num(v))
    const body = {
      monthlyKWh: num(monthly), dailyKWh: num(daily), params, kw: num(man.kw), panels: num(man.panels), batteryAh: num(man.batteryAh), capacity: cap,
      panelPrice: num(prices.panelPrice), inverterQty: num(prices.inverterQty), inverterPrice: num(prices.inverterPrice), batteryQty: num(prices.batteryQty), batteryPrice: num(prices.batteryPrice),
      boardPrice: num(prices.boardPrice), warranty: num(prices.warranty), discount: num(prices.discount),
      iron: opt(costs.iron), program: opt(costs.program), install: opt(costs.install),
      lines: lines.filter((l) => l.label.trim()).map((l) => ({ label: l.label, qty: num(l.qty), unit: l.unit, price: num(l.price) })),
    }
    const t = window.setTimeout(() => { post<Out>('/elec/solar-calc', body).then((o) => { setOut(o); setErr('') }).catch((e) => setErr(errMsg(e))) }, 250)
    return () => window.clearTimeout(t)
  }, [canCalc, monthly, daily, p, man, cap, prices, costs, lines])

  if (!canCalc) return <><PageHead title="☀️ حاسبة الطاقة الشمسية" /><Defaults onClose={() => undefined} inline /></>
  if (def.loading && !def.data) return <Loading />
  const d = def.data?.defaults
  return (
    <>
      <PageHead title="☀️ حاسبة الطاقة الشمسية" sub="نفس معادلات النظام القديم — وكل رقم يدوي: اكتب فوگ أي افتراضي، والفراغ = الافتراضي">
        {canSet && <button className="btn soft" onClick={() => setSettings(true)}>⚙️ الافتراضيات</button>}
      </PageHead>
      <ErrorBox error={err || def.error} />
      <div className="ed-grid">
        <div className="stack">
          <div className="card stack">
            <h3 style={{ margin: 0 }}>⚡ الاستهلاك</h3>
            <div className="ed-form">
              <NumIn label="الاستهلاك الشهري" unit="kWh" value={monthly} onChange={setMonthly} ph="مثال: 500" />
              <NumIn label="أو اليومي مباشرة" unit="kWh" value={daily} onChange={setDaily} ph="—" step={0.1} />
            </div>
          </div>
          <div className="card stack">
            <h3 style={{ margin: 0 }}>🔧 المعاملات (كلها يدوية)</h3>
            <div className="ed-form">
              {P_LABEL.slice(0, 5).map(([k, l, u, st]) => <NumIn key={k} label={l} unit={u} step={st} value={p[k] ?? ''} ph={d?.[k]} onChange={(v) => setP({ ...p, [k]: v })} />)}
            </div>
            <details><summary className="hint">أسعار الكيلوواط والأمبير (اقتراح الحدادة والبرمجة والتنصيب)</summary>
              <div className="ed-form" style={{ marginTop: 8 }}>
                {P_LABEL.slice(5).map(([k, l, u]) => <NumIn key={k} label={l} unit={u} value={p[k] ?? ''} ph={d?.[k]} onChange={(v) => setP({ ...p, [k]: v })} />)}
              </div>
            </details>
          </div>
          <div className="card stack">
            <h3 style={{ margin: 0 }}>💰 التسعير</h3>
            <div className="ed-form">
              <Field label="السعة للتسعير" hint="«5 kW» أو «40A» — فراغ = سعة المنظومة"><input className="input" value={cap} onChange={(e) => setCap(e.target.value)} placeholder={out ? out.kw + ' kW' : ''} /></Field>
              <NumIn label="سعر اللوح" unit="د.ع" value={prices.panelPrice} onChange={(v) => setPrices({ ...prices, panelPrice: v })} />
              <NumIn label="عدد الإنفرتر" value={prices.inverterQty} onChange={(v) => setPrices({ ...prices, inverterQty: v })} />
              <NumIn label="سعر الإنفرتر" unit="د.ع" value={prices.inverterPrice} onChange={(v) => setPrices({ ...prices, inverterPrice: v })} />
              <NumIn label="عدد البطاريات" value={prices.batteryQty} onChange={(v) => setPrices({ ...prices, batteryQty: v })} />
              <NumIn label="سعر البطارية" unit="د.ع" value={prices.batteryPrice} onChange={(v) => setPrices({ ...prices, batteryPrice: v })} />
              <NumIn label="البورد" unit="د.ع" value={prices.boardPrice} onChange={(v) => setPrices({ ...prices, boardPrice: v })} />
              <NumIn label="الحدادة" unit="د.ع" value={costs.iron} ph={out?.sugIron} onChange={(v) => setCosts({ ...costs, iron: v })} />
              <NumIn label="البرمجة" unit="د.ع" value={costs.program} ph={out?.sugProgram} onChange={(v) => setCosts({ ...costs, program: v })} />
              <NumIn label="التنصيب" unit="د.ع" value={costs.install} ph={out?.sugInstall} onChange={(v) => setCosts({ ...costs, install: v })} />
              <NumIn label="الضمان" unit="د.ع" value={prices.warranty} onChange={(v) => setPrices({ ...prices, warranty: v })} />
              <NumIn label="الخصم" unit="د.ع" value={prices.discount} onChange={(v) => setPrices({ ...prices, discount: v })} />
            </div>
            <p className="hint" style={{ margin: 0 }}>الحدادة والبرمجة والتنصيب: الفراغ = الاقتراح حسب السعة (الرقم الرمادي) — اكتب رقمك فوگه.</p>
            <div className="stack" style={{ gap: 6 }}>
              {lines.map((l, i) => (
                <div key={i} className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                  <input className="input" style={{ flex: 2, minWidth: 140 }} placeholder="تسليك، حديد، مواد…" value={l.label} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)))} />
                  <input className="input" style={{ width: 80 }} type="number" dir="ltr" placeholder="كمية" value={l.qty} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, qty: e.target.value } : x)))} />
                  <input className="input" style={{ width: 80 }} placeholder="الوحدة" value={l.unit} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, unit: e.target.value } : x)))} />
                  <input className="input" style={{ width: 120 }} type="number" dir="ltr" placeholder="السعر" value={l.price} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, price: e.target.value } : x)))} />
                  <button className="btn ghost sm" aria-label="شيل" onClick={() => setLines(lines.filter((_, j) => j !== i))}>✕</button>
                </div>
              ))}
              <button className="btn sm" style={{ alignSelf: 'start' }} onClick={() => setLines([...lines, { label: '', qty: '1', unit: 'متر', price: '' }])}>➕ سطر يدوي (تسليك، حديد…)</button>
            </div>
          </div>
        </div>
        <div className="stack">
          {out && (
            <>
              <div className="card">
                <h3 style={{ marginTop: 0 }}>☀️ المنظومة المقترحة</h3>
                <div className="ed-sum">
                  <div><span>الاستهلاك اليومي</span><b>{out.dailyKWh} kWh</b></div>
                  <div><span>السعة</span><b>{out.kw} kW</b><span>{man.kw ? 'يدوي ✍️ (المحسوب ' + out.kwCalc + ')' : '⌈اليومي ÷ ' + out.params.sunHours + '⌉'}</span></div>
                  <div><span>الألواح</span><b>{out.panels}</b><span>{man.panels ? 'يدوي ✍️ (المحسوب ' + out.panelsCalc + ')' : out.params.panelW + 'W · ' + out.arrayKWp + ' kWp'}</span></div>
                  <div><span>البطارية</span><b>{out.batteryAh} Ah</b><span>{man.batteryAh ? 'يدوي ✍️ (المحسوب ' + out.batteryAhCalc + ')' : 'على ' + out.params.batteryV + 'V · عمق ' + out.params.dod}</span></div>
                </div>
                <div className="ed-form">
                  <NumIn label="السعة يدوي" unit="kW" step={0.1} value={man.kw} ph={out.kwCalc} onChange={(v) => setMan({ ...man, kw: v })} />
                  <NumIn label="الألواح يدوي" value={man.panels} ph={out.panelsCalc} onChange={(v) => setMan({ ...man, panels: v })} />
                  <NumIn label="البطارية يدوي" unit="Ah" value={man.batteryAh} ph={out.batteryAhCalc} onChange={(v) => setMan({ ...man, batteryAh: v })} />
                </div>
                {out.notes.map((t) => <p key={t} className="hint">ℹ️ {t}</p>)}
              </div>
              <div className="card">
                <h3 style={{ marginTop: 0 }}>🧾 الكلفة</h3>
                {out.rows.length === 0 ? <p className="hint">اكتب أسعار المكوّنات حتى تطلع الكلفة</p> : (
                  <div className="table-wrap"><table className="table">
                    <thead><tr><th>البند</th><th>الكمية</th><th>السعر</th><th>المجموع</th></tr></thead>
                    <tbody>{out.rows.map((r, i) => <tr key={i}><td>{r.label}</td><td>{r.qty} {r.unit}</td><td>{iqd(r.price)}</td><td>{iqd(r.qty * r.price)}</td></tr>)}</tbody>
                  </table></div>
                )}
                <div className="ed-sum" style={{ marginTop: 10 }}>
                  <div><span>المجموع</span><b>{iqd(out.subtotal)}</b></div>
                  <div><span>الخصم</span><b>{iqd(out.discount)}</b></div>
                  <div><span>الصافي</span><b style={{ color: '#fb7185' }}>{iqd(out.total)}</b></div>
                </div>
              </div>
            </>
          )}
        </div>
      </div>
      {settings && d && <Defaults cur={d} legacy={def.data!.legacy} onClose={() => { setSettings(false); def.reload() }} />}
    </>
  )
}

function NumIn({ label, value, onChange, ph, unit, step }: { label: string; value: string; onChange: (v: string) => void; ph?: string | number; unit?: string; step?: number }) {
  return <Field label={label + (unit ? ' (' + unit + ')' : '')}><input className="input" type="number" dir="ltr" step={step ?? 1} value={value} placeholder={ph == null ? '' : String(ph)} onChange={(e) => onChange(e.target.value)} /></Field>
}

function Defaults({ cur, legacy, onClose, inline }: { cur?: Params; legacy?: Params; onClose: () => void; inline?: boolean }) {
  const [f, setF] = useState<Record<string, string>>(() => Object.fromEntries(P_LABEL.map(([k]) => [k, cur ? String(cur[k]) : ''])))
  const [err, setErr] = useState('')
  const save = async () => {
    try { await put('/elec/solar-settings', Object.fromEntries(P_LABEL.map(([k]) => [k, num(f[k] ?? '')]))); toast('انحفظت الافتراضيات'); onClose() } catch (e) { setErr(errMsg(e)) }
  }
  const body = (
    <div className="stack">
      <div className="ed-form">{P_LABEL.map(([k, l, u, st]) => <Field key={k} label={l + ' (' + u + ')'}><input className="input" type="number" dir="ltr" step={st ?? 1} value={f[k]} placeholder={legacy ? String(legacy[k]) : ''} onChange={(e) => setF({ ...f, [k]: e.target.value })} /></Field>)}</div>
      {legacy && <button className="btn sm" style={{ alignSelf: 'start' }} onClick={() => setF(Object.fromEntries(P_LABEL.map(([k]) => [k, String(legacy[k])])))}>↺ أرقام النظام القديم</button>}
      <ErrorBox error={err} />
    </div>
  )
  if (inline) return <div className="card stack"><p className="hint">افتراضيات الحاسبة (تشوفها الناس اللي عدها صلاحية الحاسبة):</p>{body}<button className="btn primary" style={{ alignSelf: 'start' }} onClick={save}>حفظ</button></div>
  return <Modal title="⚙️ افتراضيات الحاسبة" onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>{body}</Modal>
}
