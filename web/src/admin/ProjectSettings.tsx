import { useState } from 'react'
import { api, errMsg, put } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, PageHead } from '../ui/kit'
import { toast } from '../ui/toast'

// «إعدادات المشاريع» + «حدود مراحل المشروع» القديمة (StageLimitsEditor، قرار (ع) 10-10 — نقل 12-10).
// الحد يتعلّم من المشاريع (الوسيط × ١٫٥، أقل شي ٣، وبلا عينات ٧)، والإدارة تثبّت حد بإيدها.
type Limit = { stage: number; stageAr: string; samples: number; median: number | null; learned: number; manual: number | null; effective: number; floor: number; open: number; over: number }
type Config = { contractDays: number; stallDays: number }

export default function ProjectSettings() {
  const lim = useLoad(() => api<{ list: Limit[] }>('/projects/stage-limits'), [])
  const cfg = useLoad(() => api<Config>('/projects/settings'), [])
  const [draft, setDraft] = useState<Record<number, string>>({})
  const [c, setC] = useState<Config | null>(null)
  const [busy, setBusy] = useState(false)
  const conf = c ?? cfg.data
  const run = async (fn: () => Promise<unknown>, ok: string, after?: () => void) => {
    setBusy(true)
    try {
      await fn()
      toast(ok)
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  const setLimit = (stage: number, days: number | null) => run(() => put('/projects/stage-limits', { stage, days }), days == null ? 'رجع للمتعلَّم' : 'انحفظ الحد', () => { setDraft((d) => ({ ...d, [stage]: '' })); lim.reload() })
  return (
    <>
      <PageHead title="إعدادات المشاريع" sub="حد كل مرحلة، ومتى ينحسب المشروع واكف، ومهلة العرض والعقد." />
      <div className="card stack">
        <h3>⏱️ حدود مراحل المشروع</h3>
        <p className="hint">النظام يتعلّم الحد من المشاريع اللي عبرت المرحلة (الوسيط × ١٫٥، وأقل شي ٣ أيام؛ وبلا مشاريع بعد = ٧). إذا تريد تثبّت حد بإيدك اكتبه واحفظ. اللي يتجاوز الحد يكتب سبب، والمراقب يشوفه بـ«متابعة المشاريع». عرض السعر والعقد بإيد الزبون فحدهم ٣٠ يوم على الأقل.</p>
        {lim.error ? <ErrorBox error={lim.error} /> : !lim.data ? <Loading /> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>المرحلة</th><th>🤖 المتعلَّم</th><th>اليدوي</th><th>المعتمد</th><th>هسه بيها</th><th>تثبيت حد</th></tr></thead>
            <tbody>{lim.data.list.map((r) => (
              <tr key={r.stage}>
                <td><b>{r.stage}. {r.stageAr}</b></td>
                <td>{r.learned} يوم <div className="hint">{r.samples ? `الوسيط ${r.median} يوم من ${r.samples} مشروع` : 'ماكو عينات بعد'}</div></td>
                <td>{r.manual != null ? <b className="ps-manual">{r.manual} يوم</b> : '—'}</td>
                <td><b>{r.effective} يوم</b>{r.floor > 0 && r.effective === r.floor && (r.manual ?? r.learned) < r.floor && <div className="hint">أقل حد لمراحل الزبون</div>}</td>
                <td>{r.open} {r.over > 0 && <span className="badge danger">⚠️ {r.over} متجاوز</span>}</td>
                <td><div className="row">
                  <input className="input pjs-n" type="number" min={1} max={365} placeholder="أيام" value={draft[r.stage] ?? ''} aria-label={'حد يدوي لـ' + r.stageAr}
                    onChange={(e) => setDraft({ ...draft, [r.stage]: e.target.value })} />
                  <button className="btn primary sm" disabled={busy || !(Number(draft[r.stage]) >= 1)} onClick={() => setLimit(r.stage, Number(draft[r.stage]))}>احفظ</button>
                  {r.manual != null && <button className="btn ghost sm" disabled={busy} onClick={() => setLimit(r.stage, null)}>🤖 رجّع للمتعلَّم</button>}
                </div></td>
              </tr>
            ))}</tbody>
          </table></div>
        )}
      </div>
      <div className="card stack">
        <h3>⚙️ عامة</h3>
        {cfg.error ? <ErrorBox error={cfg.error} /> : !conf ? <Loading /> : <>
          <div className="pjs-grid">
            <Field label="مهلة العرض والعقد (يوم)" hint="عرض بلا قبول، أو مقبول بلا توقيع، بعد هالمدة ← تنبيه لصاحب المشروع ورئيسه">
              <input className="input" type="number" min={1} value={conf.contractDays} onChange={(e) => setC({ ...conf, contractDays: Number(e.target.value) })} /></Field>
            <Field label="أيام الواكف" hint="مشروع ماشي بلا أي حركة هالمدة ← ينحسب واكف">
              <input className="input" type="number" min={1} value={conf.stallDays} onChange={(e) => setC({ ...conf, stallDays: Number(e.target.value) })} /></Field>
          </div>
          <div><button className="btn primary" disabled={busy || !c} onClick={() => c && run(() => put('/projects/settings', c), 'انحفظت', () => { setC(null); cfg.reload() })}>💾 احفظ</button></div>
        </>}
      </div>
    </>
  )
}
