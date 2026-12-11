import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, post, put, toast, useLoad } from '../kitlib'
import { CHECK_RESULT, TRADE, type CheckResult, type Checklist, type ChecklistItem, type InspectionCheck, type Quality, type SiteItem } from './types'

// ═══ ✅ قوائم فحص الجودة (ITP) لكل اختصاص (الموجة الثانية ١٨) ═══
// القائمة قالب ببنود، و«نقطة التوقف» بند لازم يُفحص فعلاً. ربطها بطلب فحص ينسخ بنودها، فتعديل
// القالب بعد ذلك لا يغيّر فحصاً سابقاً. القواعد كلها بالخادم: الطلب لا يُقبل وفيه بند بلا نتيجة
// أو غير مطابق، والمرفوض يفتح عدم مطابقة بالبنود غير المطابقة.

const QC_TRADE: Record<string, string> = { ...TRADE, supplier: 'استلام المواد' }
const QC_TRADES = Object.keys(QC_TRADE)
const RES_TONE: Record<CheckResult, 'ok' | 'danger' | ''> = { pass: 'ok', fail: 'danger', na: '' }
const pct = (a: number, b: number) => (b > 0 ? Math.round((a / b) * 100) + '%' : '—')

type Row = { text: string; holdPoint: boolean }

function NewChecklistModal({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const [trade, setTrade] = useState('civil')
  const [title, setTitle] = useState('')
  const [note, setNote] = useState('')
  const [rows, setRows] = useState<Row[]>([{ text: '', holdPoint: false }])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const setRow = (i: number, r: Partial<Row>) => setRows((o) => o.map((x, j) => (j === i ? { ...x, ...r } : x)))
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/checklists', { trade, title, note: note.trim() || null, items: rows.filter((r) => r.text.trim()) })
      toast('سُجّلت القائمة'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title="قائمة فحص جديدة" size="xl" onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الاختصاص"><select className="input" value={trade} onChange={(e) => setTrade(e.target.value)}>{QC_TRADES.map((k) => <option key={k} value={k}>{QC_TRADE[k]}</option>)}</select></Field>
        <Field label="العنوان"><input className="input" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="صب سقف، تمديدات كهرباء، فحص ضغط…" /></Field>
        <Field label="ملاحظة" wide><input className="input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="متى تُستعمل، أو ما يُكتب بالملاحظات" /></Field>
      </div>
      <div className="stack" style={{ gap: 6, marginTop: 10 }}>
        <b>البنود</b>
        {rows.map((r, i) => (
          <div key={i} className="row" style={{ gap: 8 }}>
            <span className="hint" style={{ width: 22 }}>{i + 1}</span>
            <input className="input" style={{ flex: 1 }} value={r.text} onChange={(e) => setRow(i, { text: e.target.value })} placeholder="ما الذي يُفحص؟" />
            <label className="row" style={{ gap: 4, whiteSpace: 'nowrap' }} title="لا يكمل العمل قبل فحص هذا البند، ولا يقبل «لا ينطبق»">
              <input type="checkbox" checked={r.holdPoint} onChange={(e) => setRow(i, { holdPoint: e.target.checked })} /> نقطة توقف
            </label>
          </div>
        ))}
        <button className="btn sm" style={{ alignSelf: 'flex-start' }} onClick={() => setRows((o) => [...o, { text: '', holdPoint: false }])}>＋ بند</button>
      </div>
    </Modal>
  )
}

function ItemModal({ list, item, onClose, onSaved }: { list: Checklist; item?: ChecklistItem; onClose: () => void; onSaved: () => void }) {
  const [text, setText] = useState(item?.text ?? '')
  const [hold, setHold] = useState(item?.holdPoint ?? false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      if (item) await put('/pm/checklist-items/' + item.id, { text, holdPoint: hold })
      else await post('/pm/checklists/' + list.id + '/items', { text, holdPoint: hold })
      toast('حُفظ البند'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={(item ? 'تعديل البند ' + item.seq : 'بند جديد') + ' — ' + list.code} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <p className="hint">التعديل يسري على الفحوص القادمة فقط؛ الفحوص السابقة تبقى بنسختها.</p>
      <div className="form">
        <Field label="البند" wide><textarea className="input" value={text} onChange={(e) => setText(e.target.value)} /></Field>
        <Field label="نقطة توقف" wide hint="لا يكمل العمل قبل فحص هذا البند، ولا يقبل «لا ينطبق»">
          <span className="row" style={{ gap: 6 }}><input type="checkbox" checked={hold} onChange={(e) => setHold(e.target.checked)} /> نعم</span>
        </Field>
      </div>
    </Modal>
  )
}

function HeadModal({ list, onClose, onSaved }: { list: Checklist; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ trade: list.trade, title: list.title, note: list.note ?? '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try { await put('/pm/checklists/' + list.id, { trade: f.trade, title: f.title, note: f.note.trim() || null }); toast('حُفظت القائمة'); onSaved() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={'تعديل ' + list.code} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الاختصاص"><select className="input" value={f.trade} onChange={(e) => setF({ ...f, trade: e.target.value })}>{QC_TRADES.map((k) => <option key={k} value={k}>{QC_TRADE[k]}</option>)}</select></Field>
        <Field label="العنوان"><input className="input" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

/** صفحة «قوائم فحص الجودة» تحت المشاريع: القوالب لكل اختصاص، وأكثر البنود رفضاً بكل المشاريع. */
export function ChecklistsPage() {
  const d = useLoad(() => api<Checklist[]>('/pm/checklists'), [])
  const [trade, setTrade] = useState('all')
  const [showRetired, setShowRetired] = useState(false)
  const [adding, setAdding] = useState(false)
  const [head, setHead] = useState<Checklist | null>(null)
  const [item, setItem] = useState<{ list: Checklist; item?: ChecklistItem } | null>(null)
  const [busy, setBusy] = useState(false)
  const [editing, setEditing] = useState<string | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const all = d.data
  const live = all.filter((c) => !c.retiredAt)
  const rows = all.filter((c) => (showRetired || !c.retiredAt) && (trade === 'all' || c.trade === trade))
  const used = live.reduce((a, c) => a + c.uses, 0)
  const passed = live.reduce((a, c) => a + c.passed, 0)
  const failed = live.reduce((a, c) => a + c.failed, 0)
  const starter = async () => {
    setBusy(true)
    try {
      const r = await post<{ added: number }>('/pm/checklists/starter', {})
      toast(r.added ? 'أُضيفت ' + r.added + ' قائمة من مكتبة البداية' : 'كل قوائم مكتبة البداية موجودة'); d.reload()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const retireList = async (c: Checklist) => {
    const r = await askText('إيقاف ' + c.code + ' — السبب؟')
    if (!r) return
    try { await post('/pm/checklists/' + c.id + '/retire', { reason: r }); toast('أُوقفت القائمة'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const retireItem = async (i: ChecklistItem) => {
    const r = await askText('إيقاف البند ' + i.seq + ' — السبب؟')
    if (!r) return
    try { await post('/pm/checklist-items/' + i.id + '/retire', { reason: r }); toast('أُوقف البند'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const trades = QC_TRADES.filter((k) => all.some((c) => c.trade === k))

  return (
    <div className="edx stack">
      <PageHead title="قوائم فحص الجودة" sub="قائمة لكل نوع عمل؛ تُربط بطلب الفحص في سجل الموقع ويُفحص كل بند فيها">
        <button className="btn" disabled={busy} onClick={starter}>استيراد مكتبة البداية</button>
        <button className="btn primary" onClick={() => setAdding(true)}>＋ قائمة</button>
      </PageHead>
      <div className="pm-kpis">
        <Kpi k="قوائم فعّالة" v={live.length} h={trades.length + ' اختصاص'} />
        <Kpi k="فحوص استعملتها" v={used} />
        <Kpi k="نسبة القبول" v={pct(passed, passed + failed)} h={passed + ' مقبول · ' + failed + ' مرفوض'} tone={failed > passed ? 'bad' : ''} />
      </div>
      {all.length === 0 ? (
        <Empty icon="✅" title="لا توجد قوائم فحص بعد" reason="ابدأ بمكتبة البداية (قوائم شائعة لكل اختصاص) ثم عدّلها حسب مواصفاتكم، أو أنشئ قائمة جديدة." />
      ) : <>
        <div className="spread">
          <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
            <button className={'btn sm' + (trade === 'all' ? ' primary' : '')} onClick={() => setTrade('all')}>الكل</button>
            {trades.map((k) => <button key={k} className={'btn sm' + (trade === k ? ' primary' : '')} onClick={() => setTrade(k)}>{QC_TRADE[k]}</button>)}
          </div>
          <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showRetired} onChange={(e) => setShowRetired(e.target.checked)} /> أظهر الموقوفة</label>
        </div>
        <div className="pm-cards">
          {rows.map((c) => {
            const items = c.items.filter((i) => !i.retired)
            return (
              <div key={c.id} className="pm-card" style={{ cursor: 'default', opacity: c.retiredAt ? 0.6 : 1 }}>
                <div className="top">
                  <div><h4>{c.title}</h4><div className="meta">{c.code} · {QC_TRADE[c.trade]}{c.note && ' · ' + c.note}</div></div>
                  {c.retiredAt ? <Badge>موقوفة</Badge> : <Badge tone="info">{items.length} بند</Badge>}
                </div>
                <ol style={{ margin: 0, paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 4, fontSize: 13 }}>
                  {items.map((i) => (
                    <li key={i.id}>
                      <span>{i.text}</span>{' '}
                      {i.holdPoint && <Badge tone="warn">نقطة توقف</Badge>}{' '}
                      {i.fails > 0 && <span className="hint" style={{ color: '#e0245e' }}>رُفض {i.fails} من {i.checked}</span>}
                      {editing === c.id && <span className="row" style={{ gap: 2, display: 'inline-flex', marginInlineStart: 6 }}>
                        <button className="btn sm ghost" onClick={() => setItem({ list: c, item: i })}>تعديل</button>
                        <button className="btn sm ghost" onClick={() => retireItem(i)}>إيقاف</button>
                      </span>}
                    </li>
                  ))}
                </ol>
                <div className="nums">
                  <div>استُعملت<b>{c.uses}</b></div>
                  <div>مقبول<b>{c.passed}</b></div>
                  <div>مرفوض<b>{c.failed}</b></div>
                </div>
                {c.retiredAt ? <div className="hint">أُوقفت: {c.retireReason}</div> : (
                  <div className="row" style={{ gap: 4 }}>
                    <button className={'btn sm' + (editing === c.id ? ' primary' : '')} onClick={() => setEditing(editing === c.id ? null : c.id)}>{editing === c.id ? 'إنهاء التحرير' : 'تحرير البنود'}</button>
                    <button className="btn sm" onClick={() => setItem({ list: c })}>＋ بند</button>
                    <button className="btn sm ghost" onClick={() => setHead(c)}>تعديل</button>
                    <button className="btn sm ghost" onClick={() => retireList(c)}>إيقاف</button>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </>}
      {adding && <NewChecklistModal onClose={() => setAdding(false)} onSaved={() => { setAdding(false); d.reload() }} />}
      {head && <HeadModal list={head} onClose={() => setHead(null)} onSaved={() => { setHead(null); d.reload() }} />}
      {item && <ItemModal list={item.list} item={item.item} onClose={() => setItem(null)} onSaved={() => { setItem(null); d.reload() }} />}
    </div>
  )
}

/** اختيار قائمة فحص فعّالة (لطلب فحص جديد أو لربطها بطلب مفتوح). */
export function ChecklistSelect({ value, onChange, exclude = [] }: { value: string; onChange: (v: string) => void; exclude?: string[] }) {
  const d = useLoad(() => api<Checklist[]>('/pm/checklists'), [])
  const live = (d.data ?? []).filter((c) => !c.retiredAt && !exclude.includes(c.id))
  return (
    <select className="input" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{d.loading ? 'يُحمّل…' : live.length ? '— بلا قائمة —' : 'لا توجد قوائم (أضفها من «قوائم فحص الجودة»)'}</option>
      {QC_TRADES.map((k) => {
        const g = live.filter((c) => c.trade === k)
        return g.length ? <optgroup key={k} label={QC_TRADE[k]}>{g.map((c) => <option key={c.id} value={c.id}>{c.code} {c.title} ({c.items.filter((i) => !i.retired).length} بند)</option>)}</optgroup> : null
      })}
    </select>
  )
}

type Mark = { result: CheckResult | null; note: string }

/** بنود فحص الجودة لطلب فحص: تسجيل النتائج، وربط قائمة أخرى. */
export function ChecksModal({ item, onClose, onSaved }: { item: SiteItem; onClose: () => void; onSaved: () => void }) {
  const d = useLoad(() => api<InspectionCheck[]>('/pm/site/' + item.id + '/checks'), [item.id])
  const open = item.status === 'open' || item.status === 'in_progress'
  const [marks, setMarks] = useState<Record<string, Mark>>({})
  const [pick, setPick] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const checks = d.data ?? []
  const cur = (c: InspectionCheck): Mark => marks[c.id] ?? { result: c.result, note: c.note ?? '' }
  const setMark = (c: InspectionCheck, m: Partial<Mark>) => setMarks((o) => ({ ...o, [c.id]: { ...cur(c), ...m } }))
  const dirty = Object.keys(marks)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/site/' + item.id + '/checks', { checks: dirty.map((id) => ({ id, result: marks[id].result, note: marks[id].note.trim() || null })) })
      toast('حُفظت النتائج'); setMarks({}); d.reload(); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const apply = async () => {
    if (!pick) return
    setBusy(true); setErr(null)
    try { await post('/pm/site/' + item.id + '/checklist', { checklistId: pick }); toast('رُبطت القائمة'); setPick(''); d.reload(); onSaved() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const all = checks.map(cur)
  const done = all.filter((m) => m.result).length
  const fails = all.filter((m) => m.result === 'fail').length
  const lists = [...new Set(checks.map((c) => c.checklistId))]
  return (
    <Modal title={'بنود فحص الجودة — ' + item.code} size="xl" onClose={onClose}
      footer={<>{open && <button className="btn primary" disabled={busy || dirty.length === 0} onClick={save}>حفظ النتائج</button>}<button className="btn" onClick={onClose}>إغلاق</button></>}>
      <ErrorBox error={err ?? d.error} />
      <p><b>{item.title}</b></p>
      {d.loading && !d.data ? <Loading /> : <>
        {checks.length > 0 && (
          <p className="hint">فُحص {done} من {checks.length}{fails > 0 && <span style={{ color: '#e0245e' }}> · {fails} غير مطابق</span>} — الطلب لا يُقبل إلا وكل البنود مفحوصة ولا يوجد غير مطابق.</p>
        )}
        {checks.length === 0 && <p className="hint">لا توجد قائمة مربوطة بهذا الطلب.</p>}
        {checks.length > 0 && (
          <div className="card table-wrap" style={{ padding: 0 }}>
            <table className="table">
              <thead><tr><th>#</th><th>البند</th><th>النتيجة</th><th>ملاحظة</th></tr></thead>
              <tbody>{checks.map((c, idx) => {
                const m = cur(c)
                const head = idx === 0 || checks[idx - 1].checklistId !== c.checklistId
                return [
                  head && <tr key={'h' + c.id}><td colSpan={4} className="hint"><b>{c.listCode}</b> {c.listTitle}</td></tr>,
                  <tr key={c.id}>
                    <td>{c.seq}</td>
                    <td>{c.text}{c.holdPoint && <> <Badge tone="warn">نقطة توقف</Badge></>}
                      {c.checkedByName && !marks[c.id] && <div className="hint">{c.checkedByName} {c.checkedAt && fmtDateTime(c.checkedAt)}</div>}
                    </td>
                    <td>{open ? (
                      <div className="row" style={{ gap: 4 }}>
                        {(['pass', 'fail', 'na'] as CheckResult[]).filter((r) => r !== 'na' || !c.holdPoint).map((r) => (
                          <button key={r} className={'btn sm' + (m.result === r ? (r === 'fail' ? ' danger-soft' : ' primary') : '')}
                            onClick={() => setMark(c, { result: m.result === r ? null : r })}>{CHECK_RESULT[r]}</button>
                        ))}
                      </div>
                    ) : m.result ? <Badge tone={RES_TONE[m.result]}>{CHECK_RESULT[m.result]}</Badge> : '—'}</td>
                    <td>{open
                      ? <input className="input" value={m.note} onChange={(e) => setMark(c, { note: e.target.value })} placeholder={m.result === 'fail' ? 'مطلوبة: ما الخلل؟' : 'قراءة أو ملاحظة'} />
                      : m.note || '—'}</td>
                  </tr>,
                ]
              })}</tbody>
            </table>
          </div>
        )}
        {open && (
          <div className="row" style={{ gap: 8, marginTop: 10 }}>
            <div style={{ flex: 1 }}><ChecklistSelect value={pick} onChange={setPick} exclude={lists} /></div>
            <button className="btn" disabled={busy || !pick} onClick={apply}>ربط القائمة</button>
          </div>
        )}
      </>}
    </Modal>
  )
}

/** لوحة الجودة بالمشروع: نسبة القبول لكل اختصاص، وأكثر البنود رفضاً. */
export function QualityPanel({ projectId, stamp }: { projectId: string; stamp: number }) {
  const d = useLoad(() => api<Quality>('/pm/projects/' + projectId + '/quality'), [projectId, stamp])
  if (!d.data) return d.error ? <ErrorBox error={d.error} /> : null
  const q = d.data
  if (q.trades.length === 0) return null
  const passed = q.trades.reduce((a, t) => a + t.passed, 0)
  const failed = q.trades.reduce((a, t) => a + t.failed, 0)
  return (
    <div className="card stack">
      <div className="spread"><b>لوحة الجودة</b><span className="hint">نسبة القبول {pct(passed, passed + failed)} · {q.ncrOpen} عدم مطابقة مفتوحة</span></div>
      <div className="row" style={{ gap: 16, alignItems: 'flex-start', flexWrap: 'wrap' }}>
        <table className="table" style={{ flex: 1, minWidth: 280 }}>
          <thead><tr><th>الاختصاص</th><th>الطلبات</th><th>مفتوح</th><th>مقبول</th><th>مرفوض</th><th>القبول</th></tr></thead>
          <tbody>{q.trades.map((t) => (
            <tr key={t.trade}><td>{t.trade === 'none' ? 'بلا قائمة' : QC_TRADE[t.trade] ?? t.trade}</td><td>{t.total}</td><td>{t.open}</td><td>{t.passed}</td><td>{t.failed}</td><td>{pct(t.passed, t.passed + t.failed)}</td></tr>
          ))}</tbody>
        </table>
        {q.topFail.length > 0 && (
          <table className="table" style={{ flex: 1, minWidth: 280 }}>
            <thead><tr><th>أكثر البنود رفضاً</th><th>مرات</th><th>آخرها</th></tr></thead>
            <tbody>{q.topFail.map((f, i) => (
              <tr key={i}><td>{f.text}<div className="hint">{f.list}</div></td><td>{f.count}</td><td>{fmtDate(f.last)}</td></tr>
            ))}</tbody>
          </table>
        )}
      </div>
    </div>
  )
}
