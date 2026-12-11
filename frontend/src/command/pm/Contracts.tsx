import { useEffect, useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, put, short, toast, today, useLoad } from '../kitlib'
import { PartyRatingsModal, Stars } from './Ratings'
import { BOND_DIR, BOND_KIND, CERT_ST, SUB_ST, TRADE, type Bond, type Certificate, type CertPreview, type Detail, type Party, type Subcontract } from './types'

// العقود والمستخلصات والضمانات (المرحلة ج): عقود الباطن على المشروع، والمستخلصات للزبون وللباطن،
// وخطابات الضمان. كل رقم يحسبه الخادم — الواجهة تعرض وتسأل بس.

const n = (s: string) => Number(String(s).replace(/,/g, '')) || 0
const nul = (s: string) => (s.trim() ? s.trim() : null)

function useSubmit(onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const run = async (fn: () => Promise<unknown>, msg = 'حُفظ') => {
    setBusy(true); setErr(null)
    try { await fn(); toast(msg); onDone() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return { busy, err, run }
}

async function act(path: string, body: unknown, ok: string, reload: () => void) {
  try { await post(path, body); toast(ok); reload() } catch (e) { toast(errMsg(e), true) }
}

// ═══ عقود الباطن ═══
export function SubcontractsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [open, setOpen] = useState<Subcontract | 'new' | null>(null)
  const tot = x.subcontracts.reduce((a, s) => ({ v: a.v + s.value, c: a.c + s.certified, p: a.p + s.paid, r: a.r + s.retentionHeld }), { v: 0, c: 0, p: 0, r: 0 })
  const release = async (s: Subcontract) => {
    const r = await askText('إطلاق محتجز ' + s.code + ' (' + money(s.retentionHeld) + ') — ملاحظة؟', 'انتهت فترة الضمان بلا عيوب')
    if (r) act('/pm/subcontracts/' + s.id + '/release', { reason: r }, 'أُطلق المحتجز وسُجّل كلفةً', reload)
  }
  const archive = async (s: Subcontract) => {
    const r = await askText('إزالة ' + s.code + ' — السبب؟')
    if (r) act('/pm/subcontracts/' + s.id + '/archive', { reason: r }, 'أُزيل', reload)
  }
  return (
    <div className="stack">
      <div className="spread">
        <div className="row" style={{ gap: 16 }}>
          <span>قيمة العقود <b className="num">{money(tot.v)}</b></span><span>المنجز المصدّق <b className="num">{money(tot.c)}</b></span>
          <span>المصروف <b className="num">{money(tot.p)}</b></span><span>المحتجز عدنا <b className="num">{money(tot.r)}</b></span>
        </div>
        <button className="btn primary" onClick={() => setOpen('new')}>＋ عقد باطن</button>
      </div>
      {x.subcontracts.length === 0 ? <Empty icon="📑" title="لا توجد عقود باطن" reason="أي مقاول ثانوي (حداد، صباغ، كهربائي…) يعمل على جزء من المشروع: أنشئ له عقداً هنا، فتسير مستخلصاته عليه وتُسجَّل كلفةً حين تُصرف." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>العقد</th><th>المقاول</th><th>القيمة</th><th>المصدّق</th><th>المصروف</th><th>المحتجز</th><th>الحالة</th><th /></tr></thead>
            <tbody>{x.subcontracts.map((s) => (
              <tr key={s.id}>
                <td><b>{s.code}</b> {s.title}{s.scope && <div className="hint">{s.scope}</div>}<div className="hint">{fmtDate(s.startDate)} ← {fmtDate(s.endDate)}</div></td>
                <td>{s.partyName}<div className="hint">{TRADE[s.partyTrade]}</div></td>
                <td className="num">{money(s.value, false)}<div className="hint">محتجز {s.retentionPct}% · مقدمة {short(s.advanceAmount)}</div></td>
                <td className="num">{money(s.certified, false)}<div className="hint">{s.value ? Math.round((s.certified / s.value) * 100) : 0}%</div></td>
                <td className="num">{money(s.paid, false)}</td>
                <td className="num">{money(s.retentionHeld, false)}{s.retentionReleased > 0 && <div className="hint">انطلق {short(s.retentionReleased)}</div>}</td>
                <td><Badge tone={s.status === 'active' ? 'ok' : s.status === 'completed' ? 'info' : 'danger'}>{SUB_ST[s.status]}</Badge></td>
                <td><div className="row" style={{ gap: 4 }}>
                  <button className="btn sm" onClick={() => setOpen(s)}>تعديل</button>
                  {s.status === 'completed' && s.retentionHeld > 0 && <button className="btn sm success" onClick={() => release(s)}>إطلاق المحتجز</button>}
                  {s.certified === 0 && <button className="btn sm ghost" onClick={() => archive(s)}>إزالة</button>}
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <SubModal x={x} sub={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
    </div>
  )
}

function SubModal({ x, sub, onClose, onSaved }: { x: Detail; sub?: Subcontract; onClose: () => void; onSaved: () => void }) {
  const parties = useLoad(() => api<Party[]>('/pm/parties'), [])
  const [f, setF] = useState({
    partyId: sub?.partyId ?? '', title: sub?.title ?? '', scope: sub?.scope ?? '', value: sub ? String(sub.value) : '', retentionPct: String(sub?.retentionPct ?? x.project.retentionPct),
    advanceAmount: String(sub?.advanceAmount ?? 0), startDate: sub?.startDate ?? '', endDate: sub?.endDate ?? '', status: sub?.status ?? 'active',
  })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [newParty, setNewParty] = useState(false)
  const s = useSubmit(onSaved)
  const locked = !!sub && sub.certified > 0
  const save = () => s.run(() => {
    const body = { partyId: f.partyId, title: f.title, scope: nul(f.scope), value: n(f.value), retentionPct: n(f.retentionPct), advanceAmount: n(f.advanceAmount), startDate: nul(f.startDate), endDate: nul(f.endDate), status: f.status }
    return sub ? put('/pm/subcontracts/' + sub.id, body) : post('/pm/projects/' + x.project.id + '/subcontracts', body)
  })
  return (
    <Modal title={sub ? 'عقد الباطن ' + sub.code : 'عقد باطن جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err ?? parties.error} />
      <div className="form">
        <Field label="المقاول" wide hint={locked ? 'العقد عليه مستخلصات — المقاول والمحتجز والمقدمة مقفولة' : undefined}>
          <div className="row" style={{ gap: 6 }}>
            <select className="input" value={f.partyId} disabled={locked} onChange={(e) => set('partyId', e.target.value)} style={{ flex: 1 }}>
              <option value="">— اختار من الدليل —</option>
              {(parties.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name} · {TRADE[p.trade]}</option>)}
            </select>
            {!locked && <button className="btn" onClick={() => setNewParty(true)}>＋ جديد</button>}
          </div>
        </Field>
        <Field label="العنوان" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="مثلاً: تنفيذ الهيكل الحديدي للألواح" /></Field>
        <Field label="نطاق الشغل" wide><textarea className="input" value={f.scope} onChange={(e) => set('scope', e.target.value)} /></Field>
        <Field label="القيمة (د.ع)"><input className="input num" inputMode="numeric" value={f.value} onChange={(e) => set('value', e.target.value)} /></Field>
        <Field label="المحتجز %" hint="يُحتجز من كل مستخلص حتى انتهاء العمل"><input className="input num" inputMode="decimal" disabled={locked} value={f.retentionPct} onChange={(e) => set('retentionPct', e.target.value)} /></Field>
        <Field label="المقدمة (د.ع)" hint="تنسترد من المستخلصات بنسبتها"><input className="input num" inputMode="numeric" disabled={locked} value={f.advanceAmount} onChange={(e) => set('advanceAmount', e.target.value)} /></Field>
        <Field label="البداية"><input className="input" type="date" value={f.startDate} onChange={(e) => set('startDate', e.target.value)} /></Field>
        <Field label="النهاية"><input className="input" type="date" value={f.endDate} onChange={(e) => set('endDate', e.target.value)} /></Field>
        <Field label="الحالة"><select className="input" value={f.status} onChange={(e) => set('status', e.target.value)}>{Object.entries(SUB_ST).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
      </div>
      {newParty && <PartyModal onClose={() => setNewParty(false)} onSaved={(id) => { setNewParty(false); parties.reload(); if (id) set('partyId', id) }} />}
    </Modal>
  )
}

export function PartyModal({ party, onClose, onSaved }: { party?: Party; onClose: () => void; onSaved: (id?: string) => void }) {
  const [f, setF] = useState({ name: party?.name ?? '', trade: party?.trade ?? 'general', phone: party?.phone ?? '', note: party?.note ?? '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    const body = { name: f.name, trade: f.trade, phone: nul(f.phone), note: nul(f.note) }
    try {
      if (party) { await put('/pm/parties/' + party.id, body); toast('حُفظ'); onSaved(party.id) } else { const r = await post<{ id: string }>('/pm/parties', body); toast('أُضيف إلى الدليل'); onSaved(r.id) }
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={party ? party.name : 'مقاول أو مورد جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الاسم" wide><input className="input" value={f.name} onChange={(e) => set('name', e.target.value)} autoFocus /></Field>
        <Field label="الاختصاص"><select className="input" value={f.trade} onChange={(e) => set('trade', e.target.value)}>{Object.entries(TRADE).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="الهاتف"><input className="input num" value={f.phone} onChange={(e) => set('phone', e.target.value)} /></Field>
        <Field label="ملاحظة" wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ المستخلصات ═══
export function CertificatesSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [add, setAdd] = useState<'client' | Subcontract | null>(null)
  const [who, setWho] = useState('')
  const [printing, setPrinting] = useState<Certificate | null>(null)
  const rows = x.certificates.filter((c) => !who || (who === 'client' ? !c.subcontractId : c.subcontractId === who))
  const approve = (id: string) => act('/pm/certificates/' + id + '/approve', {}, 'انعتمد', reload)
  const pay = async (id: string, left: number) => {
    const v = await askText('المبلغ المصروف للمقاول (الباقي ' + money(left) + ')', String(left))
    if (v) act('/pm/certificates/' + id + '/pay', { amount: n(v) }, 'صُرف وسُجّل كلفةً', reload)
  }
  const voidIt = async (id: string) => {
    const r = await askText('إلغاء المستخلص — السبب؟')
    if (r) act('/pm/certificates/' + id + '/void', { reason: r }, 'أُلغي', reload)
  }
  const active = x.subcontracts.filter((s) => s.status === 'active')
  return (
    <div className="stack">
      <div className="spread">
        <select className="input" style={{ width: 240 }} value={who} onChange={(e) => setWho(e.target.value)}>
          <option value="">كل المستخلصات</option><option value="client">مستخلصات الزبون</option>
          {x.subcontracts.map((s) => <option key={s.id} value={s.id}>{s.code} · {s.partyName}</option>)}
        </select>
        <div className="row" style={{ gap: 6 }}>
          <button className="btn primary" onClick={() => setAdd('client')}>＋ مستخلص للزبون</button>
          {active.length > 0 && (
            <select className="input" style={{ width: 200 }} value="" onChange={(e) => { const s = active.find((a) => a.id === e.target.value); if (s) setAdd(s) }}>
              <option value="">＋ مستخلص لمقاول باطن…</option>{active.map((s) => <option key={s.id} value={s.id}>{s.code} · {s.partyName}</option>)}
            </select>
          )}
        </div>
      </div>
      <p className="hint">المنجز التراكمي − السابق = منجز الفترة، ومنه يُحتجز المحتجز ويُسترد جزء المقدمة وتُطرح الخصومات. ومستخلص الزبون حين يُعتمد يصبح «دفعة زبون مفوترة»، ومستخلص الباطن حين يُصرف يصبح «كلفة فعلية». ومن يُعدّ المستخلص لا يعتمده بنفسه.</p>
      {rows.length === 0 ? <Empty icon="🧮" title="لا توجد مستخلصات" reason="أول مستخلص للزبون يأخذ المنجز من جدول الكميات تلقائياً (ويمكن تعديله)." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>المستخلص</th><th>الفترة</th><th>التراكمي</th><th>هذه الفترة</th><th>المحتجز</th><th>المقدمة</th><th>خصومات</th><th>الصافي</th><th>الحالة</th><th /></tr></thead>
            <tbody>{rows.map((c) => {
              const paid = c.subcontractId ? c.paidAmount : (c.billingPaid ?? 0)
              return (
                <tr key={c.id} style={{ opacity: c.voidedAt ? 0.45 : 1 }}>
                  <td><b>{c.subCode ? c.subCode + ' · ' + c.partyName : 'الزبون'}</b> رقم {c.seq}<div className="hint">أعدّه {c.createdByName}{c.approvedByName ? ' · اعتمده ' + c.approvedByName : ''}</div>
                    {c.note && <div className="hint">{c.note}</div>}{c.voidedAt && <div className="hint">ملغى: {c.voidReason}</div>}</td>
                  <td className="num">{fmtDate(c.periodEnd)}</td>
                  <td className="num">{money(c.grossToDate, false)}</td><td className="num">{money(c.thisGross, false)}</td>
                  <td className="num">{money(c.retention, false)}</td><td className="num">{money(c.advanceRecovery, false)}</td><td className="num">{money(c.deductions, false)}</td>
                  <td className="num"><b>{money(c.net, false)}</b>{paid > 0 && <div className="hint">{c.subcontractId ? 'مصروف' : 'مستلم'} {short(paid)}</div>}</td>
                  <td><Badge tone={c.status === 'draft' ? 'warn' : c.status === 'paid' ? 'ok' : 'info'}>{CERT_ST[c.status]}</Badge></td>
                  <td><div className="row" style={{ gap: 4 }}>
                    {!c.voidedAt && <button className="btn sm ghost" title="طباعة / PDF" onClick={() => setPrinting(c)}>🖨</button>}
                    {!c.voidedAt && c.status === 'draft' && <button className="btn sm success" onClick={() => approve(c.id)}>اعتماد</button>}
                    {!c.voidedAt && c.subcontractId && c.status === 'approved' && <button className="btn sm success" onClick={() => pay(c.id, c.net - c.paidAmount)}>صرف</button>}
                    {!c.voidedAt && paid === 0 && <button className="btn sm ghost" onClick={() => voidIt(c.id)}>إلغاء</button>}
                  </div></td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      {add && <CertModal x={x} sub={add === 'client' ? null : add} onClose={() => setAdd(null)} onSaved={() => { setAdd(null); reload() }} />}
      {printing && <CertPrint x={x} c={printing} onClose={() => setPrinting(null)} />}
    </div>
  )
}

// ورقة المستخلص للطباعة: نفس أرقام الخادم بالضبط، وخانات توقيع. المسودة تنطبع مكتوب عليها «مسودة».
function CertPrint({ x, c, onClose }: { x: Detail; c: Certificate; onClose: () => void }) {
  const p = x.project
  const sub = c.subcontractId ? x.subcontracts.find((s) => s.id === c.subcontractId) ?? null : null
  const retPct = sub ? sub.retentionPct : p.retentionPct
  const value = sub ? sub.value : x.metrics.revisedContract
  const print = () => { document.body.classList.add('edx-printing'); window.print(); document.body.classList.remove('edx-printing') }
  const row = (k: string, v: number, strong = false, sign = '') => (
    <tr><td>{strong ? <b>{k}</b> : k}</td><td className="num">{strong ? <b>{sign}{money(v)}</b> : sign + money(v)}</td></tr>
  )
  return (
    <Modal size="xl" title={'مستخلص رقم ' + c.seq + ' — ' + (sub ? sub.code + ' · ' + sub.partyName : 'الزبون')} onClose={onClose}
      footer={<><button className="btn primary" onClick={print}>🖨 طباعة / PDF</button><button className="btn" onClick={onClose}>إغلاق</button></>}>
      <div className="print-area one-page stack cert-sheet">
        <div className="spread">
          <div>
            <h2 style={{ margin: 0 }}>{sub ? 'مستخلص مقاول باطن' : 'مستخلص أعمال'} رقم {c.seq}</h2>
            <div className="muted">لغاية {fmtDate(c.periodEnd)}{c.status === 'draft' ? ' · مسودة — غير معتمد' : ''}</div>
          </div>
          <div style={{ textAlign: 'left' }}>
            <b>{p.name}</b>
            <div className="muted">{p.code}{p.siteAddress ? ' · ' + p.siteAddress : ''}</div>
          </div>
        </div>
        <table className="table"><tbody>
          {sub ? <>
            <tr><td>المقاول</td><td>{sub.partyName} ({TRADE[sub.partyTrade] ?? sub.partyTrade})</td></tr>
            <tr><td>العقد</td><td>{sub.code} · {sub.title}</td></tr>
          </> : <tr><td>الزبون</td><td>{p.clientName}</td></tr>}
          <tr><td>قيمة العقد{sub ? '' : ' بعد التغييرات'}</td><td className="num">{money(value)}</td></tr>
        </tbody></table>
        <table className="table"><tbody>
          {row('المنجز التراكمي لغاية الفترة', c.grossToDate)}
          {row('ناقص: المنجز بالمستخلصات السابقة', c.prevGross, false, '− ')}
          {row('منجز هذه الفترة', c.thisGross, true)}
          {row('ناقص: المحتجز (' + retPct + '%)', c.retention, false, '− ')}
          {row('ناقص: استرداد الدفعة المقدمة', c.advanceRecovery, false, '− ')}
          {row('ناقص: خصومات', c.deductions, false, '− ')}
          {row('الصافي المستحق', c.net, true, '= ')}
        </tbody></table>
        {c.note && <p className="muted">ملاحظة: {c.note}</p>}
        {sub && <p className="muted">المصدّق تراكمياً على العقد {money(sub.certified)} · المحتجز الباقي {money(sub.retentionHeld)} · المصروف {money(sub.paid)}</p>}
        <div className="cert-sign">
          <div><span>أعدّه</span><b>{c.createdByName}</b></div>
          <div><span>اعتمده</span><b>{c.approvedByName ?? '—'}</b>{c.approvedAt && <em>{fmtDate(c.approvedAt)}</em>}</div>
          <div><span>{sub ? 'استلمه المقاول' : 'وافق الزبون'}</span><b>&nbsp;</b></div>
        </div>
      </div>
    </Modal>
  )
}

function CertModal({ x, sub, onClose, onSaved }: { x: Detail; sub: Subcontract | null; onClose: () => void; onSaved: () => void }) {
  const base = '/pm/projects/' + x.project.id + '/certificates'
  const [f, setF] = useState({ periodEnd: today(), gross: '', deductions: '0', note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [pv, setPv] = useState<CertPreview | null>(null)
  const [pvErr, setPvErr] = useState<string | null>(null)
  const s = useSubmit(onSaved)
  const body = { subcontractId: sub?.id ?? null, periodEnd: f.periodEnd, grossToDate: n(f.gross), deductions: n(f.deductions), note: nul(f.note) }
  const key = JSON.stringify(body)
  useEffect(() => {
    let alive = true
    const t = setTimeout(() => {
      post<CertPreview>(base + '/preview', JSON.parse(key)).then((r) => { if (alive) { setPv(r); setPvErr(null) } }).catch((e) => { if (alive) setPvErr(errMsg(e)) })
    }, 250)
    return () => { alive = false; clearTimeout(t) }
  }, [base, key])
  const c = pv?.calc
  return (
    <Modal title={(sub ? 'مستخلص ' + sub.code + ' · ' + sub.partyName : 'مستخلص للزبون') + (pv ? ' — رقم ' + pv.seq : '')} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy || !c || c.thisGross <= 0} onClick={() => s.run(() => post(base, body), 'انعدّ المستخلص — ينتظر اعتماد')}>حفظ كمسودة</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err ?? pvErr} />
      {pv?.openDraft && <div className="pm-alert warn">⚠ يوجد مستخلص مسودة للعقد نفسه — اعتمده أو ألغه أولاً.</div>}
      {!pv && <Loading />}
      {pv && (
        <>
          <div className="row" style={{ gap: 16, flexWrap: 'wrap', marginBottom: 10 }}>
            <span className="muted">السابق <b className="num">{money(pv.prevGross)}</b></span>
            <span className="muted">سقف العقد <b className="num">{money(pv.cap)}</b></span>
            <span className="muted">المحتجز <b className="num">{pv.retentionPct}%</b></span>
            <span className="muted">الباقي من المقدمة <b className="num">{money(pv.advanceLeft)}</b></span>
          </div>
          <div className="form">
            <Field label="نهاية الفترة"><input className="input" type="date" value={f.periodEnd} onChange={(e) => set('periodEnd', e.target.value)} /></Field>
            <Field label="المنجز التراكمي حتى هذه الفترة (د.ع)" hint={pv.suggested > 0 ? <>المقترح {money(pv.suggested)} — {pv.suggestedFrom} <button className="btn sm ghost" onClick={() => set('gross', String(pv.suggested))}>استعمله</button></> : sub ? 'اكتب قيمة العمل المنجز من عقده حتى الآن' : 'لا يوجد منجز في جدول الكميات — اكتبه يدوياً'}>
              <input className="input num" inputMode="numeric" value={f.gross} onChange={(e) => set('gross', e.target.value)} autoFocus />
            </Field>
            {sub && (
              <Field label="أو نسبة الإنجاز من العقد %"><input className="input num" inputMode="decimal" placeholder="مثلاً 40" onChange={(e) => { const p = n(e.target.value); if (p > 0) set('gross', String(Math.round((sub.value * p) / 100))) }} /></Field>
            )}
            <Field label="خصومات (د.ع)" hint="مواد أو عمل مجهَّز من عندنا — لا غرامات"><input className="input num" inputMode="numeric" value={f.deductions} onChange={(e) => set('deductions', e.target.value)} /></Field>
            <Field label="ملاحظة" wide hint={n(f.deductions) > 0 ? 'سبب الخصم إجباري' : undefined}><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
          </div>
          {c && (
            <div className="card" style={{ marginTop: 12 }}>
              <table className="table"><tbody>
                <tr><td>منجز هذه الفترة</td><td className="num">{money(c.thisGross)}</td></tr>
                <tr><td>− المحتجز ({pv.retentionPct}%)</td><td className="num">{money(c.retention)}</td></tr>
                <tr><td>− استرداد المقدمة</td><td className="num">{money(c.advanceRecovery)}</td></tr>
                <tr><td>− الخصومات</td><td className="num">{money(c.deductions)}</td></tr>
                <tr><td><b>= الصافي المستحق</b></td><td className="num"><b style={{ color: c.net < 0 ? '#fb7185' : '#67e8f9' }}>{money(c.net)}</b></td></tr>
              </tbody></table>
            </div>
          )}
        </>
      )}
    </Modal>
  )
}

// ═══ الضمانات ═══
export function BondsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [open, setOpen] = useState<Bond | 'new' | null>(null)
  const release = async (b: Bond) => {
    const r = await askText('استرجاع ضمان ' + b.issuer + ' — ملاحظة؟')
    if (r) act('/pm/bonds/' + b.id + '/release', { reason: r }, 'سُجّل الاسترجاع', reload)
  }
  const activeGiven = x.bonds.filter((b) => b.status === 'active' && b.direction === 'given').reduce((a, b) => a + b.amount, 0)
  return (
    <div className="stack">
      <div className="spread">
        <span>ضمانات معطاة فعّالة <b className="num">{money(activeGiven)}</b></span>
        <button className="btn primary" onClick={() => setOpen('new')}>＋ خطاب ضمان</button>
      </div>
      {x.bonds.length === 0 ? <Empty icon="🛡" title="لا توجد ضمانات" reason="سجّل خطابات الضمان (حسن تنفيذ، دفعة مقدمة…) لينبّهك النظام قبل انتهائها بـ30 يوماً." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الضمان</th><th>الجهة</th><th>المبلغ</th><th>الانتهاء</th><th>الحالة</th><th /></tr></thead>
            <tbody>{x.bonds.map((b) => {
              const near = b.status === 'active' && b.daysLeft <= 30
              return (
                <tr key={b.id} style={{ opacity: b.status === 'released' ? 0.5 : 1 }}>
                  <td><b>{BOND_KIND[b.kind]}</b><div className="hint">{BOND_DIR[b.direction]}{b.subCode ? ' · ' + b.subCode : ''}</div>{b.note && <div className="hint">{b.note}</div>}</td>
                  <td>{b.issuer}{b.number && <div className="hint num">{b.number}</div>}</td>
                  <td className="num">{money(b.amount, false)}</td>
                  <td className="num" style={{ color: near ? '#fb7185' : undefined }}>{fmtDate(b.expiresOn)}{b.status === 'active' && <div className="hint">{b.daysLeft < 0 ? 'منتهي من ' + -b.daysLeft + ' يوم' : 'باقي ' + b.daysLeft + ' يوم'}</div>}</td>
                  <td><Badge tone={b.status === 'released' ? '' : near ? 'danger' : 'ok'}>{b.status === 'released' ? 'مسترجع' : 'فعّال'}</Badge>{b.releaseNote && <div className="hint">{b.releaseNote}</div>}</td>
                  <td>{b.status === 'active' && <div className="row" style={{ gap: 4 }}><button className="btn sm" onClick={() => setOpen(b)}>تمديد/تعديل</button><button className="btn sm ghost" onClick={() => release(b)}>استرجاع</button></div>}</td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      {open && <BondModal x={x} bond={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
    </div>
  )
}

function BondModal({ x, bond, onClose, onSaved }: { x: Detail; bond?: Bond; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({
    direction: bond?.direction ?? 'given', kind: bond?.kind ?? 'performance', subcontractId: bond?.subcontractId ?? '', issuer: bond?.issuer ?? '', number: bond?.number ?? '',
    amount: bond ? String(bond.amount) : '', issuedOn: bond?.issuedOn ?? '', expiresOn: bond?.expiresOn ?? '', note: bond?.note ?? '',
  })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const save = () => s.run(() => {
    const body = { direction: f.direction, kind: f.kind, subcontractId: f.direction === 'received' ? nul(f.subcontractId) : null, issuer: f.issuer, number: nul(f.number), amount: n(f.amount), issuedOn: nul(f.issuedOn), expiresOn: f.expiresOn, note: nul(f.note) }
    return bond ? put('/pm/bonds/' + bond.id, body) : post('/pm/projects/' + x.project.id + '/bonds', body)
  })
  return (
    <Modal title={bond ? 'خطاب ضمان — ' + bond.issuer : 'خطاب ضمان جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="الاتجاه"><select className="input" value={f.direction} onChange={(e) => set('direction', e.target.value)}>{Object.entries(BOND_DIR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(BOND_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        {f.direction === 'received' && (
          <Field label="من عقد الباطن"><select className="input" value={f.subcontractId} onChange={(e) => set('subcontractId', e.target.value)}><option value="">—</option>{x.subcontracts.map((s) => <option key={s.id} value={s.id}>{s.code} · {s.partyName}</option>)}</select></Field>
        )}
        <Field label="المصرف / الجهة"><input className="input" value={f.issuer} onChange={(e) => set('issuer', e.target.value)} /></Field>
        <Field label="رقم الخطاب"><input className="input num" value={f.number} onChange={(e) => set('number', e.target.value)} /></Field>
        <Field label="المبلغ (د.ع)"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value)} /></Field>
        <Field label="تاريخ الإصدار"><input className="input" type="date" value={f.issuedOn} onChange={(e) => set('issuedOn', e.target.value)} /></Field>
        <Field label="تاريخ الانتهاء" hint="ينبّه قبله بـ30 يوم"><input className="input" type="date" value={f.expiresOn} onChange={(e) => set('expiresOn', e.target.value)} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ دليل المقاولين والموردين (صفحة بقسم المشاريع) ═══
export function PartiesPage() {
  const d = useLoad(() => api<Party[]>('/pm/parties'), [])
  const [open, setOpen] = useState<Party | 'new' | null>(null)
  const [rate, setRate] = useState<Party | null>(null)
  const [q, setQ] = useState('')
  if (d.loading && !d.data) return <Loading />
  if (d.error && !d.data) return <ErrorBox error={d.error} />
  const ql = q.trim().toLowerCase()
  const rows = d.data!.filter((p) => !ql || (p.name + ' ' + (p.phone ?? '') + ' ' + TRADE[p.trade]).toLowerCase().includes(ql))
  const archive = async (p: Party) => {
    const r = await askText('إزالة ' + p.name + ' من الدليل — السبب؟')
    if (r) act('/pm/parties/' + p.id + '/archive', { reason: r }, 'أُزيل', d.reload)
  }
  return (
    <div className="edx stack">
      <PageHead title="المقاولين الثانويين والموردين" sub={d.data!.length + ' بالدليل — نفس الاسم يخدم كل المشاريع'}>
        <input className="input" style={{ width: 220 }} placeholder="بحث بالاسم أو الهاتف" value={q} onChange={(e) => setQ(e.target.value)} />
        <button className="btn primary" onClick={() => setOpen('new')}>＋ مقاول / مورد</button>
      </PageHead>
      {rows.length === 0 ? <Empty icon="🤝" title="الدليل فارغ" reason="أضف المقاولين الذين تعمل معهم، ثم أنشئ لهم عقود باطن من داخل المشروع." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الاسم</th><th>الاختصاص</th><th>الهاتف</th><th>التقييم</th><th>العقود</th><th>قيمتها</th><th>المصروف لهم</th><th /></tr></thead>
            <tbody>{rows.map((p) => (
              <tr key={p.id}>
                <td><b>{p.name}</b>{p.note && <div className="hint">{p.note}</div>}</td><td>{TRADE[p.trade]}</td><td className="num">{p.phone ?? '—'}</td>
                <td><Stars v={p.ratingAvg} />{p.ratingCount > 0 && <div className="hint">{p.ratingCount} تقييم</div>}</td>
                <td className="num">{p.contracts}{p.activeCount > 0 && <div className="hint">{p.activeCount} سارٍ</div>}</td>
                <td className="num">{money(p.totalValue, false)}</td><td className="num">{money(p.totalPaid, false)}</td>
                <td><div className="row" style={{ gap: 4 }}><button className="btn sm" onClick={() => setRate(p)}>التقييم</button><button className="btn sm ghost" onClick={() => setOpen(p)}>تعديل</button>{p.activeCount === 0 && <button className="btn sm ghost" onClick={() => archive(p)}>إزالة</button>}</div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <PartyModal party={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); d.reload() }} />}
      {rate && <PartyRatingsModal party={rate} onClose={() => setRate(null)} onChanged={d.reload} />}
    </div>
  )
}
