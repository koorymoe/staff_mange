import { useEffect, useState } from 'react'
import { api, apiRequest, type AIUsageReport } from '../../api'
import { KmIcon } from './KamalArt'
import { AreaHead } from './KamalAreas'

// ═══ 💵 الصرف (ع 12-18 «لازم نشوف شكد صرفنا ونحدد شكد نريد نصرف») ═══
// كلفة Claude من سجل الاستهلاك (AiUsage): اليوم والشهر وآخر ٣٠ يوماً وكل يوم بيومه وكل ميزة.
// السقف اليومي سقف «الدماغ»: كمال وماتركس يتشاركون الداخلي، ووكلاء الزبائن الخارجي — والمالك وحده يغيّره
// (PUT /api/ai/budgets/{brain} قاعدته OwnerOnly؛ المدير يشوف الأرقام بس حتى ما ينادي مساراً ممنوعاً).

type Brain = 'internal' | 'external'
const BRAINS: { key: Brain; title: string; sub: string }[] = [
  { key: 'internal', title: 'كمال وماتركس', sub: 'سقف يومي مشترك: إذا وصلاه يتوقفان حتى اليوم التالي' },
  { key: 'external', title: 'وكلاء الزبائن', sub: 'الجودة والحجوزات والاستقبال' },
]
const PRESETS = [1, 2, 3, 5, 10]
const AGENT_AR: Record<string, string> = { IRIS: 'كمال', MATRIX: 'ماتركس', QUALITY: 'وكيل الجودة', BOOKING: 'وكيل الحجوزات' }

const usd = (v: number | undefined | null, d = 2) => (typeof v === 'number' && Number.isFinite(v) ? `${v.toFixed(d)}$` : '—')
const shortDay = (d: string) => d.slice(5).replace('-', '/')

export default function KamalSpend({ agentName, owner }: { agentName: string; owner: boolean }) {
  const [rep, setRep] = useState<AIUsageReport | null>(null)
  const [err, setErr] = useState('')
  const [reload, setReload] = useState(0)
  const [drafts, setDrafts] = useState<Partial<Record<Brain, string>>>({})
  const [saving, setSaving] = useState<Brain | null>(null)
  const [saved, setSaved] = useState('')
  const [hover, setHover] = useState<number | null>(null)
  const [allFeatures, setAllFeatures] = useState(false)

  useEffect(() => {
    let alive = true
    api
      .getAIUsage()
      .then((r) => {
        if (!alive) return
        setRep(r)
        setErr('')
      })
      .catch((e: Error) => alive && setErr(e.message))
    return () => {
      alive = false
    }
  }, [reload])

  const save = async (brain: Brain, value: number) => {
    if (!owner || saving) return
    if (!Number.isFinite(value) || value < 0.1 || value > 50) {
      setErr('السقف اليومي يجب أن يكون بين 0.1 و50 دولاراً.')
      return
    }
    setSaving(brain)
    setErr('')
    setSaved('')
    try {
      await apiRequest(`/ai/budgets/${brain}`, { method: 'PUT', body: JSON.stringify({ dailyUSD: value }) })
      setDrafts((d) => ({ ...d, [brain]: undefined }))
      setSaved(brain)
      setReload((n) => n + 1)
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setSaving(null)
    }
  }

  const days = rep ? [...rep.days].reverse() : [] // الأقدم أولاً — والصفحة RTL فالأحدث يسار
  const cap = rep?.brains?.internal?.dailyLimit ?? 0
  // سقف الرسم: أعلى يوم أو السقف + هامش حتى خط السقف وعنوانه ما ينقصّون
  const peak = Math.max(cap, ...days.map((d) => d.cost), 0.01) * 1.18
  const byAgent: Record<string, number> = {}
  for (const f of rep?.features ?? []) byAgent[f.agent ?? 'MATRIX'] = (byAgent[f.agent ?? 'MATRIX'] ?? 0) + f.costToday
  const feats = [...(rep?.features ?? [])].sort((a, b) => b.cost30 - a.cost30 || b.costToday - a.costToday)
  const shownFeats = allFeatures ? feats : feats.filter((f) => f.cost30 > 0.0005)
  const hd = hover !== null ? days[hover] : null

  return (
    <div className="kmc-area kmc-spend">
      <AreaHead icon="money" title="الصرف" sub={`كلفة الذكاء الاصطناعي: ${agentName} وماتركس وبقية الوكلاء`} onRefresh={() => setReload((n) => n + 1)} />
      {err && (
        <p className="kmc-err" role="alert">
          {err}
        </p>
      )}
      {!rep && !err && <p className="kmc-muted">جارٍ حساب الصرف…</p>}
      {rep && (
        <>
          <div className="kmc-spend-tiles">
            <div className="kmc-spend-tile is-main">
              <small>صرف اليوم</small>
              <b dir="ltr">{usd(rep.today)}</b>
              {cap > 0 && (
                <>
                  <div className="kmc-meter" role="progressbar" aria-label="صرف كمال وماتركس اليوم من السقف" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(Math.min(100, ((rep.brains?.internal.spentToday ?? 0) / cap) * 100))}>
                    <i style={{ width: `${Math.min(100, ((rep.brains?.internal.spentToday ?? 0) / cap) * 100)}%` }} />
                  </div>
                  <span>
                    كمال وماتركس: <b dir="ltr">{usd(rep.brains?.internal.spentToday)}</b> من سقف <b dir="ltr">{usd(cap)}</b>
                  </span>
                </>
              )}
            </div>
            <div className="kmc-spend-tile">
              <small>هذا الشهر</small>
              <b dir="ltr">{usd(rep.month)}</b>
              <span>حتى اليوم</span>
            </div>
            <div className="kmc-spend-tile">
              <small>آخر ٣٠ يوماً</small>
              <b dir="ltr">{usd(rep.last30)}</b>
              <span>كل الوكلاء</span>
            </div>
            <div className="kmc-spend-tile">
              <small>المتوقع للشهر</small>
              <b dir="ltr">{usd(rep.forecast)}</b>
              <span>بمعدل آخر ٧ أيام</span>
            </div>
          </div>

          <section className="kmc-spend-box">
            <h2>
              <KmIcon n="gavel" />
              السقف اليومي
            </h2>
            {BRAINS.map((b) => {
              const st = rep.brains?.[b.key]
              const draft = drafts[b.key] ?? (st ? String(st.dailyLimit) : '')
              const val = Number(draft)
              return (
                <div key={b.key} className="kmc-cap">
                  <div className="kmc-cap-head">
                    <b>{b.title}</b>
                    <small>{b.sub}</small>
                    <span>
                      اليوم <b dir="ltr">{usd(st?.spentToday)}</b> من <b dir="ltr">{usd(st?.dailyLimit)}</b>
                    </span>
                  </div>
                  {owner ? (
                    <div className="kmc-cap-edit">
                      <div className="kmc-seg" role="group" aria-label={`سقف ${b.title} السريع`}>
                        {PRESETS.map((p) => (
                          <button key={p} type="button" className={val === p ? 'is-on' : ''} onClick={() => setDrafts((d) => ({ ...d, [b.key]: String(p) }))}>
                            <span dir="ltr">{p}$</span>
                          </button>
                        ))}
                      </div>
                      <label className="kmc-field kmc-cap-input">
                        <span>دولار في اليوم</span>
                        <input type="number" inputMode="decimal" min={0.1} max={50} step={0.1} dir="ltr" value={draft}
                          onChange={(e) => setDrafts((d) => ({ ...d, [b.key]: e.target.value }))} />
                      </label>
                      <button type="button" className="kmc-btn kmc-btn--gold" disabled={saving !== null || !draft || val === st?.dailyLimit} onClick={() => void save(b.key, val)}>
                        {saving === b.key ? 'جارٍ الحفظ…' : 'احفظ السقف'}
                      </button>
                      <small className="kmc-cap-note">
                        {Number.isFinite(val) && val > 0 ? (
                          <>
                            أقصى صرف بالشهر بهذا السقف: <b dir="ltr">{usd(val * 30, 0)}</b> تقريباً. يُطبَّق فوراً.
                          </>
                        ) : null}
                        {saved === b.key && <span className="kmc-txt-ok"> ✓ حُفظ</span>}
                      </small>
                    </div>
                  ) : (
                    <small className="kmc-muted">المالك وحده يغيّر السقف.</small>
                  )}
                </div>
              )
            })}
          </section>

          <section className="kmc-spend-box">
            <h2>
              <KmIcon n="chart" />
              الصرف يوماً بيوم
            </h2>
            <p className="kmc-spend-hint" aria-live="polite">
              {hd ? (
                <>
                  {shortDay(hd.day)}: <b dir="ltr">{usd(hd.cost, 3)}</b>
                  {cap > 0 && hd.cost > cap ? ' — فوق السقف الحالي' : ''}
                </>
              ) : (
                'مرّر على أي يوم لترى صرفه.'
              )}
            </p>
            <div className="kmc-bars" role="group" aria-label={`صرف آخر ${days.length} يوماً — الأعلى ${usd(Math.max(...days.map((d) => d.cost), 0))}`} onMouseLeave={() => setHover(null)}>
              {cap > 0 && (
                <span className="kmc-bars-cap" style={{ bottom: `${(cap / peak) * 100}%` }}>
                  <em>السقف {usd(cap)}</em>
                </span>
              )}
              {days.map((d, i) => (
                <button key={d.day} type="button" className={`kmc-bar ${hover === i ? 'is-on' : ''}`} onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)}
                  aria-label={`${shortDay(d.day)}: ${usd(d.cost, 3)}`}>
                  <i style={{ height: `${Math.max(d.cost > 0 ? 2 : 0, (d.cost / peak) * 100)}%` }} />
                </button>
              ))}
            </div>
            {days.length > 0 && (
              <div className="kmc-bars-axis">
                <span>{shortDay(days[0].day)}</span>
                <span>اليوم</span>
              </div>
            )}
          </section>

          <section className="kmc-spend-box">
            <h2>
              <KmIcon n="list" />
              من صرف؟
            </h2>
            <div className="kmc-spend-agents">
              {Object.entries(byAgent)
                .sort((a, b) => b[1] - a[1])
                .map(([k, v]) => (
                  <span key={k}>
                    {AGENT_AR[k] ?? k} اليوم: <b dir="ltr">{usd(v, 3)}</b>
                  </span>
                ))}
            </div>
            <table className="kmc-spend-table">
              <thead>
                <tr>
                  <th>الميزة</th>
                  <th>اليوم</th>
                  <th>٣٠ يوماً</th>
                  <th>الطلبات</th>
                </tr>
              </thead>
              <tbody>
                {shownFeats.map((f) => (
                  <tr key={f.feature}>
                    <td>{f.label || 'ميزة أخرى'}</td>
                    <td dir="ltr">{usd(f.costToday, 3)}</td>
                    <td dir="ltr">{usd(f.cost30, 3)}</td>
                    <td>{f.calls}</td>
                  </tr>
                ))}
                {shownFeats.length === 0 && (
                  <tr>
                    <td colSpan={4} className="kmc-muted">لا صرف مسجّل بعد.</td>
                  </tr>
                )}
              </tbody>
            </table>
            {feats.length !== shownFeats.length || allFeatures ? (
              <button type="button" className="kmc-linkbtn" onClick={() => setAllFeatures((a) => !a)}>
                {allFeatures ? 'أخفِ الميزات بلا صرف' : 'أظهر كل الميزات'}
              </button>
            ) : null}
            <p className="kmc-muted kmc-small">
              هذه كلفة الذكاء الاصطناعي (Claude) فقط. صوت {agentName} (ElevenLabs) اشتراك شهري منفصل لا يُحسب هنا.
            </p>
          </section>
        </>
      )}
    </div>
  )
}
