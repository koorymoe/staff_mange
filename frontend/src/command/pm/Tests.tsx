import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad } from '../kitlib'
import type { Detail } from './types'

// ═══ 🔬 سجل الاختبارات والقياسات بالموقع (الموجة الثانية ٣٤) ═══
// القراءة تنقارن بالحدود والنتيجة يحسبها الخادم؛ جهاز القياس لازم معايرته سارية؛ الفاشل ينعاد باختبار مربوط.

type Test = {
  id: string; projectId: string; projectName: string; code: string; kind: string; subject: string; unit: string | null
  minValue: number | null; maxValue: number | null; measured: number | null; passed: boolean; testedOn: string; testedBy: string
  witness: string | null; instrument: string | null; calibratedUntil: string | null; retestOf: string | null; retestOfCode: string | null
  retestedBy: string | null; openFail: boolean; openDays: number | null; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null
}
type Summary = { total: number; passed: number; failed: number; openFails: number; oldFails: number; lastTested: string | null; byKind: { kind: string; total: number; failed: number }[] }
type Data = { tests: Test[]; summary: Summary }

// الأنواع ويا حدودها الشائعة كبداية (تتعدل حسب المواصفة).
const KINDS: { k: string; l: string; unit?: string; min?: string; max?: string; numeric: boolean }[] = [
  { k: 'insulation', l: 'مقاومة العزل', unit: 'MΩ', min: '1', numeric: true },
  { k: 'earth', l: 'مقاومة التأريض', unit: 'Ω', max: '5', numeric: true },
  { k: 'voc', l: 'جهد الدائرة المفتوحة للسلسلة', unit: 'V', numeric: true },
  { k: 'isc', l: 'تيار القصر للسلسلة', unit: 'A', numeric: true },
  { k: 'rcd', l: 'زمن فصل قاطع التسرب', unit: 'ms', max: '300', numeric: true },
  { k: 'continuity', l: 'الاستمرارية', unit: 'Ω', max: '1', numeric: true },
  { k: 'polarity', l: 'القطبية', numeric: false },
  { k: 'concrete', l: 'مقاومة مكعبات الخرسانة', unit: 'MPa', min: '25', numeric: true },
  { k: 'pressure', l: 'اختبار الضغط', unit: 'bar', numeric: true },
  { k: 'other', l: 'اختبار آخر', numeric: false },
]
const LABEL = Object.fromEntries(KINDS.map((x) => [x.k, x.l]))
const nul = (s: string) => (s.trim() ? s.trim() : null)
const num = (s: string) => (s.trim() === '' ? null : Number(s))
const fmt = (v: number | null) => (v == null ? '' : (Math.round(v * 1000) / 1000).toLocaleString('en-US'))

function limits(t: Pick<Test, 'minValue' | 'maxValue' | 'unit'>) {
  if (t.minValue == null && t.maxValue == null) return 'مطابق أو غير مطابق'
  const u = t.unit ? ' ' + t.unit : ''
  if (t.minValue != null && t.maxValue != null) return fmt(t.minValue) + ' إلى ' + fmt(t.maxValue) + u
  return (t.minValue != null ? 'لا يقل عن ' + fmt(t.minValue) : 'لا يزيد على ' + fmt(t.maxValue)) + u
}

type Row = { subject: string; measured: string; passed: '' | 'yes' | 'no' }

/** نافذة تسجيل دفعة قياسات، أو إعادة قياس فاشل (retest). */
function TestModal({ pid, retest, onClose, onSaved }: { pid: string; retest?: Test; onClose: () => void; onSaved: () => void }) {
  const first = retest ? KINDS.find((x) => x.k === retest.kind)! : KINDS[0]
  const [f, setF] = useState({
    kind: first.k, unit: retest ? retest.unit ?? '' : first.unit ?? '',
    min: retest ? (retest.minValue == null ? '' : String(retest.minValue)) : first.min ?? '',
    max: retest ? (retest.maxValue == null ? '' : String(retest.maxValue)) : first.max ?? '',
    testedOn: today(), testedBy: '', witness: '', instrument: retest?.instrument ?? '', calibratedUntil: '', note: '',
  })
  const [rows, setRows] = useState<Row[]>([{ subject: retest ? retest.subject : '', measured: '', passed: '' }])
  const [err, setErr] = useState<string | null>(null)
  const numeric = f.min.trim() !== '' || f.max.trim() !== ''
  const setKind = (k: string) => {
    const d = KINDS.find((x) => x.k === k)!
    setF((o) => ({ ...o, kind: k, unit: d.unit ?? '', min: d.min ?? '', max: d.max ?? '' }))
  }
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const setRow = (i: number, k: keyof Row, v: string) => setRows((o) => o.map((r, j) => (j === i ? { ...r, [k]: v } : r)))
  const verdict = (r: Row) => {
    if (!numeric) return r.passed === '' ? null : r.passed === 'yes'
    const v = num(r.measured)
    if (v == null || Number.isNaN(v)) return null
    const lo = num(f.min), hi = num(f.max)
    return (lo == null || v >= lo) && (hi == null || v <= hi)
  }
  const save = async () => {
    try {
      await post('/pm/projects/' + pid + '/tests', {
        kind: f.kind, unit: nul(f.unit), minValue: num(f.min), maxValue: num(f.max), testedOn: f.testedOn, testedBy: f.testedBy,
        witness: nul(f.witness), instrument: nul(f.instrument), calibratedUntil: nul(f.calibratedUntil), note: nul(f.note),
        rows: rows.filter((r) => r.subject.trim() || r.measured.trim()).map((r) => ({
          subject: r.subject, measured: numeric ? num(r.measured) : null, passed: numeric || r.passed === '' ? null : r.passed === 'yes', retestOf: retest?.id ?? null,
        })),
      })
      toast(retest ? 'سُجّلت الإعادة' : 'سُجّلت القياسات'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal size="xl" title={retest ? 'إعادة ' + retest.code + ': ' + retest.subject : 'تسجيل قياسات'} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="نوع الاختبار"><select className="input" value={f.kind} disabled={!!retest} onChange={(e) => setKind(e.target.value)}>{KINDS.map((x) => <option key={x.k} value={x.k}>{x.l}</option>)}</select></Field>
        <Field label="الوحدة"><input className="input" value={f.unit} onChange={(e) => set('unit', e.target.value)} /></Field>
        <Field label="الحد الأدنى" hint="فارغ مع الأعلى = مطابق أو غير مطابق"><input className="input" type="number" step="any" value={f.min} onChange={(e) => set('min', e.target.value)} /></Field>
        <Field label="الحد الأعلى"><input className="input" type="number" step="any" value={f.max} onChange={(e) => set('max', e.target.value)} /></Field>
        <Field label="تاريخ الفحص"><input className="input" type="date" value={f.testedOn} max={today()} onChange={(e) => set('testedOn', e.target.value)} /></Field>
        <Field label="الفاحص"><input className="input" value={f.testedBy} onChange={(e) => set('testedBy', e.target.value)} /></Field>
        <Field label="الشاهد"><input className="input" value={f.witness} onChange={(e) => set('witness', e.target.value)} placeholder="مهندس الزبون أو الاستشاري" /></Field>
        <Field label="جهاز القياس"><input className="input" value={f.instrument} onChange={(e) => set('instrument', e.target.value)} /></Field>
        <Field label="معايرته سارية حتى"><input className="input" type="date" value={f.calibratedUntil} onChange={(e) => set('calibratedUntil', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
      <div className="table-wrap">
        <table className="table">
          <thead><tr><th>الموضع</th><th>{numeric ? 'القراءة' + (f.unit ? ' (' + f.unit + ')' : '') : 'النتيجة'}</th><th>الحكم</th></tr></thead>
          <tbody>{rows.map((r, i) => {
            const v = verdict(r)
            return (
              <tr key={i}>
                <td><input className="input" aria-label="الموضع" value={r.subject} disabled={!!retest} onChange={(e) => setRow(i, 'subject', e.target.value)} placeholder="السلسلة 1، لوحة التوزيع، القطب الأرضي" /></td>
                <td style={{ width: 160 }}>{numeric
                  ? <input className="input" type="number" step="any" aria-label="القراءة" value={r.measured} onChange={(e) => setRow(i, 'measured', e.target.value)} />
                  : <select className="input" aria-label="النتيجة" value={r.passed} onChange={(e) => setRow(i, 'passed', e.target.value)}><option value="">اختر</option><option value="yes">مطابق</option><option value="no">غير مطابق</option></select>}</td>
                <td style={{ width: 110 }}>{v == null ? <span className="hint">—</span> : <Badge tone={v ? 'ok' : 'danger'}>{v ? 'مطابق' : 'غير مطابق'}</Badge>}</td>
              </tr>
            )
          })}</tbody>
        </table>
      </div>
      {!retest && <button className="btn sm" onClick={() => setRows((o) => [...o, { subject: '', measured: '', passed: '' }])}>＋ موضع</button>}
    </Modal>
  )
}

function Board({ url, pid, onOpen, reload }: { url: string; pid?: string; onOpen?: (id: string) => void; reload?: () => void }) {
  const d = useLoad(() => api<Data>(url), [url])
  const [act, setAct] = useState<{ retest?: Test } | null>(null)
  const [kind, setKind] = useState('')
  const [showVoid, setShowVoid] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const done = () => { setAct(null); d.reload(); reload?.() }
  const voidIt = async (t: Test) => {
    const why = await askText('إلغاء ' + t.code + ' — السبب؟')
    if (!why) return
    try { await post('/pm/tests/' + t.id + '/void', { reason: why }); toast('أُلغي القياس'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const { tests, summary: s } = d.data
  const rows = tests.filter((t) => (showVoid || !t.voidedAt) && (!kind || t.kind === kind))
  const rate = s.total ? Math.round((s.passed / s.total) * 100) : null
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="قياسات مسجلة" v={s.total} h={s.lastTested ? 'آخرها ' + fmtDate(s.lastTested) : undefined} />
        <Kpi k="نسبة المطابقة" v={rate == null ? '—' : rate + '%'} tone={rate == null ? '' : rate >= 95 ? 'good' : 'warn'} />
        <Kpi k="غير مطابق بلا إعادة" v={s.openFails} h={s.oldFails ? s.oldFails + ' منها أكثر من 7 أيام' : undefined} tone={s.oldFails ? 'bad' : s.openFails ? 'warn' : ''} />
      </div>
      <div className="spread">
        <div className="row" style={{ gap: 8 }}>
          <select className="input" style={{ maxWidth: 240 }} aria-label="النوع" value={kind} onChange={(e) => setKind(e.target.value)}>
            <option value="">كل الأنواع</option>
            {s.byKind.map((k) => <option key={k.kind} value={k.kind}>{LABEL[k.kind] ?? k.kind} ({k.total}{k.failed ? '، ' + k.failed + ' غير مطابق' : ''})</option>)}
          </select>
          {pid && <label className="row" style={{ gap: 6, whiteSpace: 'nowrap' }}><input type="checkbox" checked={showVoid} onChange={(e) => setShowVoid(e.target.checked)} /> أظهر الملغى</label>}
        </div>
        {pid && <button className="btn sm primary" onClick={() => setAct({})}>＋ قياسات</button>}
      </div>
      {rows.length === 0 ? <Empty icon="🔬" title="لا قياسات" reason={pid ? 'سجّل قياسات العزل والتأريض والسلاسل قبل التشغيل والتسليم.' : 'تُسجَّل القياسات من تبويب «الاختبارات» داخل المشروع.'} /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الرقم</th>{!pid && <th>المشروع</th>}<th>الاختبار</th><th>الموضع</th><th>القراءة</th><th>الحدود</th><th>الحكم</th><th>التاريخ والفاحص</th><th /></tr></thead>
            <tbody>{rows.map((t) => (
              <tr key={t.id} style={{ opacity: t.voidedAt ? 0.5 : 1 }}>
                <td><b>{t.code}</b>{t.retestOfCode && <div className="hint">إعادة {t.retestOfCode}</div>}</td>
                {!pid && <td>{t.projectName}</td>}
                <td>{LABEL[t.kind] ?? t.kind}</td>
                <td>{t.subject}{t.note && <div className="hint">{t.note}</div>}{t.voidedAt && <div className="hint">ملغى: {t.voidReason}</div>}</td>
                <td>{t.measured == null ? '—' : fmt(t.measured) + (t.unit ? ' ' + t.unit : '')}</td>
                <td className="hint">{limits(t)}</td>
                <td>
                  <Badge tone={t.passed ? 'ok' : t.openFail ? 'danger' : 'warn'}>{t.passed ? 'مطابق' : 'غير مطابق'}</Badge>
                  {t.openFail && t.openDays != null && <div className="hint">بلا إعادة منذ {t.openDays} يوماً</div>}
                  {t.retestedBy && <div className="hint">أُعيد بـ{t.retestedBy}</div>}
                </td>
                <td className="hint">{fmtDate(t.testedOn)} · {t.testedBy}{t.witness ? ' · بحضور ' + t.witness : ''}{t.instrument ? ' · ' + t.instrument : ''}</td>
                <td>
                  <div className="row" style={{ gap: 4 }}>
                    {!pid && onOpen && <button className="btn sm ghost" onClick={() => onOpen(t.projectId)}>افتح المشروع</button>}
                    {pid && t.openFail && <button className="btn sm primary" onClick={() => setAct({ retest: t })}>إعادة</button>}
                    {pid && !t.voidedAt && !t.retestedBy && <button className="btn sm ghost" onClick={() => voidIt(t)}>إلغاء</button>}
                  </div>
                </td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {act && pid && <TestModal pid={pid} retest={act.retest} onClose={() => setAct(null)} onSaved={done} />}
    </div>
  )
}

/** تبويب «الاختبارات» داخل المشروع. */
export function TestsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  return <Board url={'/pm/projects/' + x.project.id + '/tests'} pid={x.project.id} reload={reload} />
}

/** صفحة «الاختبارات» لكل المشاريع. */
export function TestsPage({ onOpen }: { onOpen: (id: string) => void }) {
  return (
    <div className="edx stack">
      <PageHead title="الاختبارات والقياسات" sub="غير المطابق بلا إعادة أولاً، ثم قياسات آخر 30 يوماً بكل المشاريع — العزل والتأريض والسلاسل الشمسية وقواطع التسرب" />
      <Board url="/pm/tests" onOpen={onOpen} />
    </div>
  )
}
