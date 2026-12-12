import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, useLoad } from '../kitlib'
import { KIND, type Detail } from './types'

// ═══ 🗓️ التقرير الأسبوعي للزبون (الموجة الثانية ٣٧) ═══
// الأسبوع يبدأ السبت. المسودة يحسبها الخادم من بيانات المشروع، ومدير المشروع يكتب الملخص والعوائق
// وخطة الأسبوع القادم. الإصدار يحفظ صورة ثابتة (WR-NNN) فلا تتغير لو تعدّلت البيانات بعده.
// بلا كلفة ولا ربح: الورقة للزبون.

type WTask = { id: string; code: string; name: string; plannedStart: string; plannedEnd: string; progress: number; prevProgress: number | null; actualEnd: string | null }
type WData = {
  project: { code: string; name: string; kind: string; client: string; site: string | null; endDate: string | null }
  weekStart: string; weekEnd: string; actualPct: number; plannedPct: number; prevPct: number | null; prevCode: string | null
  tasks: WTask[]; done: WTask[]; next: WTask[]
  daily: { logDays: number; manHours: number; peakCrew: number; stopHours: number; stoppages: { label: string; hours: number; count: number }[] }
  crewDays: number
  tests: { count: number; failed: number }
  safety: { events: number; injuries: number; talks: number; attendance: number; daysSinceLti: number | null }
  site: { opened: number; closed: number; open: number }
  materialIssues: number; generated: string
}
type WReport = { id: string; code: string; weekStart: string; actualPct: number; plannedPct: number; summary: string; issues: string | null; nextWeek: string | null; sentTo: string | null
  issuedOn: string; createdByName: string; voidedAt: string | null; voidReason: string | null; data?: WData }
type Weekly = { draft: WData | null; report: WReport | null; reports: WReport[]; today: string; canIssue: boolean }
type Words = { summary: string; issues: string; nextWeek: string; sentTo: string }

// بعزل اتجاه حتى ما تنقلب «%» والإشارة وسط النص العربي.
const p1 = (v: number, signed = false) => '\u2066' + (signed && v > 0 ? '+' : '') + (Math.round(v * 10) / 10).toFixed(1) + '%\u2069'
const shift = (iso: string, days: number) => {
  const d = new Date(iso + 'T00:00:00Z')
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

/** ورقة A4 للزبون: من المسودة أو من صورة التقرير الصادر. */
function Paper({ d, w, code, issuedOn, by }: { d: WData; w: Words; code?: string; issuedOn?: string; by?: string }) {
  const delta = d.prevPct != null ? d.actualPct - d.prevPct : null
  const gap = d.actualPct - d.plannedPct
  const moved = d.tasks.filter((t) => t.progress > 0 || (t.prevProgress ?? 0) > 0).slice(0, 14)
  const kv = (k: string, v: string) => <tr key={k}><td>{k}</td><td className="num">{v}</td></tr>
  const para = (title: string, text: string) => text.trim() ? <div><b>{title}</b><p style={{ margin: '4px 0 0', whiteSpace: 'pre-wrap' }}>{text}</p></div> : null
  return (
    <div className="print-area one-page stack cert-sheet">
      <div className="spread">
        <div>
          <h2 style={{ margin: 0 }}>التقرير الأسبوعي — {d.project.name}</h2>
          <div className="muted">{d.project.code} · {KIND[d.project.kind] ?? d.project.kind} · {d.project.client}{d.project.site ? ' · ' + d.project.site : ''}</div>
        </div>
        <div style={{ textAlign: 'left' }}>
          <b>{code ?? 'مسودة'}</b>
          <div className="muted">من السبت {fmtDate(d.weekStart)} إلى الجمعة {fmtDate(d.weekEnd)}</div>
          {issuedOn && <div className="muted">صدر في {fmtDate(issuedOn)}{w.sentTo ? ' · إلى ' + w.sentTo : ''}</div>}
        </div>
      </div>
      <div className="grid2">
        <table className="table"><tbody>
          {kv('الإنجاز الفعلي حتى ' + fmtDate(d.generated), p1(d.actualPct))}
          {kv('المخطط حتى التاريخ نفسه', p1(d.plannedPct))}
          {kv('الفرق عن الخطة', (gap >= 0 ? 'متقدم ' : 'متأخر ') + p1(Math.abs(gap)))}
          {delta != null && kv('التقدم منذ ' + d.prevCode, p1(delta, true))}
          {kv('النهاية التعاقدية', fmtDate(d.project.endDate))}
        </tbody></table>
        <table className="table"><tbody>
          {kv('أيام مسجّلة في يومية الموقع', String(d.daily.logDays))}
          {kv('ساعات العمل', String(Math.round(d.daily.manHours)))}
          {kv('أعلى عدد عمال في يوم', String(d.daily.peakCrew))}
          {kv('أيام عمل الفرق المخططة', String(d.crewDays))}
          {kv('ساعات التوقف', String(Math.round(d.daily.stopHours * 10) / 10))}
        </tbody></table>
      </div>
      {para('ملخص الأسبوع', w.summary)}
      {moved.length > 0 && (
        <table className="table">
          <thead><tr><th>المرحلة</th><th>{d.prevCode ? 'في ' + d.prevCode : 'سابقاً'}</th><th>الآن</th><th>النهاية المخططة</th></tr></thead>
          <tbody>{moved.map((t) => (
            <tr key={t.id}><td>{t.code} {t.name}{t.actualEnd && t.actualEnd >= d.weekStart && t.actualEnd <= d.weekEnd ? ' ✓' : ''}</td>
              <td className="num">{t.prevProgress != null ? t.prevProgress + '%' : '—'}</td><td className="num">{t.progress}%</td><td className="num">{fmtDate(t.plannedEnd)}</td></tr>
          ))}</tbody>
        </table>
      )}
      {d.done.length > 0 && <p style={{ margin: 0 }}><b>أُنجز هذا الأسبوع: </b>{d.done.map((t) => t.code + ' ' + t.name).join('، ')}</p>}
      <div className="grid2">
        <table className="table"><tbody>
          {kv('السلامة: أحداث مسجّلة', String(d.safety.events) + (d.safety.injuries ? ' (منها ' + d.safety.injuries + ' إصابة أو ضرر)' : ''))}
          {kv('أحاديث التوعية', d.safety.talks + (d.safety.talks ? ' (حضور ' + d.safety.attendance + ')' : ''))}
          {d.safety.daysSinceLti != null && kv('أيام بلا إصابة مضيّعة للوقت', String(d.safety.daysSinceLti))}
        </tbody></table>
        <table className="table"><tbody>
          {kv('الاختبارات والقياسات', d.tests.count + (d.tests.failed ? ' (لم ينجح ' + d.tests.failed + ')' : ''))}
          {kv('ملاحظات الموقع: فُتحت / أُغلقت', d.site.opened + ' / ' + d.site.closed)}
          {kv('ملاحظات مفتوحة حالياً', String(d.site.open))}
          {kv('دفعات مواد وصلت الموقع', String(d.materialIssues))}
        </tbody></table>
      </div>
      {d.daily.stoppages.length > 0 && <p className="muted" style={{ margin: 0 }}>أسباب التوقف: {d.daily.stoppages.slice(0, 5).map((s) => s.label + ' ' + Math.round(s.hours * 10) / 10 + ' ساعة').join(' · ')}</p>}
      {para('العوائق وما نحتاجه من الزبون', w.issues)}
      {(d.next.length > 0 || w.nextWeek.trim()) && (
        <div>
          <b>الأسبوع القادم</b>
          {d.next.length > 0 && <ul style={{ margin: '4px 0 0' }}>{d.next.slice(0, 8).map((t) => <li key={t.id}>{t.code} {t.name} — {t.progress}% · تنتهي {fmtDate(t.plannedEnd)}</li>)}</ul>}
          {w.nextWeek.trim() && <p style={{ margin: '4px 0 0', whiteSpace: 'pre-wrap' }}>{w.nextWeek}</p>}
        </div>
      )}
      <div className="cert-sign">
        <div><span>مدير المشروع</span><b>{by ?? ' '}</b></div>
        <div><span>اطّلع الزبون</span><b>&nbsp;</b></div>
      </div>
    </div>
  )
}

function PaperModal({ d, w, code, issuedOn, by, onClose }: { d: WData; w: Words; code?: string; issuedOn?: string; by?: string; onClose: () => void }) {
  const print = () => { document.body.classList.add('edx-printing'); window.print(); document.body.classList.remove('edx-printing') }
  return (
    <Modal size="xl" title={(code ?? 'مسودة') + ' · أسبوع ' + fmtDate(d.weekStart)} onClose={onClose}
      footer={<><button className="btn primary" onClick={print}>🖨 طباعة / PDF</button><button className="btn" onClick={onClose}>إغلاق</button></>}>
      <Paper d={d} w={w} code={code} issuedOn={issuedOn} by={by} />
    </Modal>
  )
}

const words = (r: WReport): Words => ({ summary: r.summary, issues: r.issues ?? '', nextWeek: r.nextWeek ?? '', sentTo: r.sentTo ?? '' })

/** تبويب «التقرير الأسبوعي» داخل المشروع. */
export function WeeklySheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [week, setWeek] = useState('')
  const d = useLoad(() => api<Weekly>('/pm/projects/' + x.project.id + '/weekly' + (week ? '?week=' + week : '')), [x.project.id, week])
  const [w, setW] = useState<Words>({ summary: '', issues: '', nextWeek: '', sentTo: '' })
  const [show, setShow] = useState<null | { d: WData; w: Words; code?: string; issuedOn?: string; by?: string }>(null)
  const [busy, setBusy] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const v = d.data
  const cur = v.report?.data ?? v.draft
  const start = v.report?.weekStart ?? v.draft?.weekStart ?? ''
  const thisWeek = start !== '' && shift(start, 7) > v.today
  const set = (k: keyof Words) => (e: { target: { value: string } }) => setW((o) => ({ ...o, [k]: e.target.value }))
  const issue = async () => {
    if (!v.draft) return
    setBusy(true)
    try {
      await post('/pm/projects/' + x.project.id + '/weekly', { weekStart: v.draft.weekStart, summary: w.summary, issues: w.issues || null, nextWeek: w.nextWeek || null, sentTo: w.sentTo || null })
      toast('صدر التقرير الأسبوعي')
      setW({ summary: '', issues: '', nextWeek: '', sentTo: '' })
      d.reload(); reload()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const voidIt = async (r: WReport) => {
    const why = await askText('إلغاء ' + r.code + ' (أسبوع ' + fmtDate(r.weekStart) + ') — السبب؟')
    if (!why) return
    try { await post('/pm/weekly-reports/' + r.id + '/void', { reason: why }); toast('أُلغي ' + r.code); d.reload(); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const open = async (r: WReport) => {
    try {
      const full = await api<WReport>('/pm/weekly-reports/' + r.id)
      if (full.data) setShow({ d: full.data, w: words(full), code: full.code, issuedOn: full.issuedOn, by: full.createdByName })
    } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <div className="card spread">
        <div className="row" style={{ gap: 8 }}>
          <button className="btn" onClick={() => setWeek(shift(start, -7))} disabled={!start}>‹ الأسبوع السابق</button>
          <div>
            <b>من السبت {fmtDate(start)} إلى الجمعة {fmtDate(start && shift(start, 6))}</b>
            <div className="hint">{v.report ? v.report.code + ' صدر في ' + fmtDate(v.report.issuedOn) : thisWeek ? 'الأسبوع الحالي — الأرقام حتى اليوم' : 'لم يصدر تقرير لهذا الأسبوع'}</div>
          </div>
          <button className="btn" onClick={() => setWeek(shift(start, 7))} disabled={!start || thisWeek}>الأسبوع التالي ›</button>
        </div>
        {cur && <button className="btn" onClick={() => setShow(v.report ? { d: cur, w: words(v.report), code: v.report.code, issuedOn: v.report.issuedOn, by: v.report.createdByName } : { d: cur, w })}>🖨 معاينة وطباعة</button>}
      </div>

      {cur && (
        <div className="pm-kpis">
          <Kpi k="الإنجاز الفعلي" v={p1(cur.actualPct)} h={'المخطط ' + p1(cur.plannedPct)} tone={cur.actualPct + 5 < cur.plannedPct ? 'bad' : 'good'} />
          <Kpi k={cur.prevCode ? 'التقدم منذ ' + cur.prevCode : 'التقدم منذ آخر تقرير'} v={cur.prevPct != null ? p1(cur.actualPct - cur.prevPct, true) : '—'} />
          <Kpi k="ساعات العمل" v={String(Math.round(cur.daily.manHours))} />
          <Kpi k="أحداث سلامة" v={String(cur.safety.events)} tone={cur.safety.injuries ? 'bad' : undefined} />
          <Kpi k="مراحل الأسبوع القادم" v={String(cur.next.length)} />
        </div>
      )}

      {v.report ? (
        <div className="card stack">
          <div className="spread"><b>{v.report.code} · كلمة مدير المشروع</b><button className="btn danger-soft" onClick={() => voidIt(v.report!)}>إلغاء التقرير</button></div>
          <p style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{v.report.summary}</p>
          {v.report.issues && <p className="muted" style={{ margin: 0, whiteSpace: 'pre-wrap' }}>العوائق: {v.report.issues}</p>}
          <div className="hint">الأرقام محفوظة كما كانت يوم الإصدار. لتعديلها: ألغِ التقرير بسبب ثم أصدره من جديد.</div>
        </div>
      ) : v.draft && (
        <div className="card stack">
          <b>كلمة مدير المشروع</b>
          <div className="form">
            <Field label="ملخص الأسبوع" hint="10 أحرف على الأقل — ما تم وما تغيّر" wide><textarea className="input" rows={3} value={w.summary} onChange={set('summary')} maxLength={3000} /></Field>
            <Field label="العوائق وما نحتاجه من الزبون" wide><textarea className="input" rows={2} value={w.issues} onChange={set('issues')} maxLength={3000} /></Field>
            <Field label="خطة الأسبوع القادم" hint="تُضاف إلى المراحل المجدولة تلقائياً" wide><textarea className="input" rows={2} value={w.nextWeek} onChange={set('nextWeek')} maxLength={3000} /></Field>
            <Field label="أُرسل إلى"><input className="input" value={w.sentTo} onChange={set('sentTo')} maxLength={160} placeholder="مثلاً: مهندس الزبون" /></Field>
          </div>
          <div className="row" style={{ gap: 8 }}>
            <button className="btn primary" disabled={busy || !v.canIssue || w.summary.trim().length < 10} onClick={issue}>إصدار التقرير</button>
            <span className="hint">{v.canIssue ? 'الإصدار يحفظ صورة من الأرقام الحالية ويضيف التقرير إلى سجل المشروع.' : 'يصدر التقرير للأسبوع الحالي أو الماضي فقط، لأن نسب الإنجاز تُحسب حتى اليوم.'}</span>
          </div>
        </div>
      )}

      <div className="card">
        <b>التقارير الصادرة</b>
        {v.reports.length === 0 ? <Empty title="لم يصدر تقرير أسبوعي لهذا المشروع بعد" reason="اكتب ملخص الأسبوع في الأعلى ثم اضغط «إصدار التقرير»." /> : (
          <table className="table">
            <thead><tr><th>الرقم</th><th>الأسبوع</th><th>الإنجاز</th><th>صدر</th><th>بواسطة</th><th>الحالة</th><th></th></tr></thead>
            <tbody>{v.reports.map((r) => (
              <tr key={r.id} style={r.voidedAt ? { opacity: 0.55 } : undefined}>
                <td>{r.code}</td>
                <td><button className="btn link" onClick={() => setWeek(r.weekStart)}>{fmtDate(r.weekStart)}</button></td>
                <td className="num">{p1(r.actualPct)}</td><td className="num">{fmtDate(r.issuedOn)}</td><td>{r.createdByName}</td>
                <td>{r.voidedAt ? <Badge tone="danger">ملغى{r.voidReason ? ': ' + r.voidReason : ''}</Badge> : <Badge tone="ok">صادر</Badge>}</td>
                <td><button className="btn sm" onClick={() => open(r)}>عرض</button></td>
              </tr>
            ))}</tbody>
          </table>
        )}
      </div>

      {show && <PaperModal {...show} onClose={() => setShow(null)} />}
    </div>
  )
}
