import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// عقود الموظفين (rules/EMPLOYMENT.md — مسودة ت٧١): البداية والنهاية والتجديد، والتنبيه قبل الانتهاء. بلا رواتب.

type Status = 'none' | 'upcoming' | 'expired' | 'expiring' | 'active'
type Kind = 'probation' | 'fixed' | 'open'
type Row = { accountId: string; name: string; contractId: string | null; kind: Kind | null; startsOn: string | null; endsOn: string | null; nextStarts: string | null; hiredOn: string | null; status: Status; daysLeft: number | null }
type Contract = { id: string; kind: Kind; startsOn: string; endsOn: string | null; note: string | null; by: string; at: string; voidedAt: string | null; voidedBy: string | null; voidReason: string | null }

const STATUS: Record<Status, [string, string]> = { none: ['بلا عقد', 'danger'], expired: ['❌ خلص عقده', 'danger'], expiring: ['⏳ ينتهي قريب', 'warn'], upcoming: ['يبدي بعدين', ''], active: ['✅ ساري', 'ok'] }
const KIND: Record<Kind, string> = { probation: 'تجربة', fixed: 'محدد المدة', open: 'مفتوح' }
const FILTERS: [string, (r: Row) => boolean][] = [['يحتاج متابعة', (r) => r.status !== 'active' && r.status !== 'upcoming'], ['الكل', () => true]]

function addDays(d: string, n: number) {
  const x = new Date(d + 'T00:00:00Z')
  x.setUTCDate(x.getUTCDate() + n)
  return x.toISOString().slice(0, 10)
}

function Person({ r, onClose }: { r: Row; onClose: () => void }) {
  const h = useLoad(() => api<{ list: Contract[] }>('/employment/' + r.accountId), [r.accountId])
  // التجديد يبدي اليوم اللي بعد النهاية — وإذا اكو تجديد مسجّل، يختار هو
  const start = r.nextStarts ? '' : r.endsOn ? addDays(r.endsOn, 1) : today()
  const [f, setF] = useState({ kind: 'fixed' as Kind, startsOn: start, endsOn: '', note: '' })
  const [busy, setBusy] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/employment/' + r.accountId, { ...f, endsOn: f.kind === 'open' ? '' : f.endsOn })
      toast('انسجل العقد')
      onClose()
    } catch (er) { toast(errMsg(er), true) } finally { setBusy(false) }
  }
  const voidIt = async (c: Contract) => {
    const why = await askInput('إلغاء عقد ' + fmtDate(c.startsOn), 'ليش؟ (انسجل غلط…) — يبقى بالسجل', 5)
    if (why == null) return
    try { await post('/employment/contracts/' + c.id + '/void', { reason: why }); toast('انلغى'); h.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <Modal title={'عقود ' + r.name} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div className="row" role="tablist">
          {(Object.keys(KIND) as Kind[]).map((k) => <button type="button" key={k} role="tab" aria-selected={f.kind === k} className={'btn' + (f.kind === k ? ' primary' : '')} onClick={() => setF({ ...f, kind: k })}>{KIND[k]}</button>)}
        </div>
        <div className="grid2">
          <Field label="يبدي"><input className="input" type="date" value={f.startsOn} onChange={(e) => setF({ ...f, startsOn: e.target.value })} /></Field>
          {f.kind !== 'open' && <Field label="ينتهي"><input className="input" type="date" min={f.startsOn} value={f.endsOn} onChange={(e) => setF({ ...f, endsOn: e.target.value })} /></Field>}
        </div>
        <Field label="ملاحظة (اختياري)"><input className="input" maxLength={500} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <div className="actions"><button className="btn primary" disabled={busy || !f.startsOn || (f.kind !== 'open' && !f.endsOn)}>{r.contractId ? 'تسجيل تجديد' : 'تسجيل العقد'}</button></div>
      </form>
      <h3 style={{ margin: '16px 0 8px' }}>السجل</h3>
      <ErrorBox error={h.error} />
      {!h.data ? !h.error && <Loading /> : h.data.list.length === 0 ? <div className="hint">ماكو عقود</div> : (
        <div className="stack" style={{ gap: 8 }}>{h.data.list.map((c) => (
          <div key={c.id} className={'card is-' + (c.voidedAt ? 'muted' : 'ok')} style={{ margin: 0 }}>
            <div className="spread"><b>{KIND[c.kind]} · {fmtDate(c.startsOn)} ← {c.endsOn ? fmtDate(c.endsOn) : 'بلا نهاية'}</b>{c.voidedAt ? <span className="badge">ملغى</span> : <button className="btn sm danger-soft" onClick={() => voidIt(c)}>✕ إلغاء</button>}</div>
            {c.note && <div className="muted">{c.note}</div>}
            <div className="hint">سجّله {c.by} · {fmtDateTime(c.at)}</div>
            {c.voidedAt && <div className="hint">ألغاه {c.voidedBy} · {c.voidReason}</div>}
          </div>
        ))}</div>
      )}
    </Modal>
  )
}

export function Employment() {
  const d = useLoad(() => api<{ list: Row[] }>('/employment'), [])
  const [fi, setFi] = useState(0)
  const [q, setQ] = useState('')
  const [open, setOpen] = useState<Row | null>(null)
  const list = (d.data?.list ?? []).filter(FILTERS[fi][1]).filter((r) => !q || r.name.includes(q.trim()))
  return (
    <>
      <PageHead title="📅 عقود الموظفين" sub="بداية ونهاية عقد كل موظف. التجديد عقد جديد يبدي اليوم اللي بعد النهاية. قبل الانتهاء بشهر يوصلك تنبيه." />
      <div className="row" role="tablist">
        {FILTERS.map(([l, fn], i) => <button key={l} role="tab" aria-selected={fi === i} className={'btn' + (fi === i ? ' primary' : '')} onClick={() => setFi(i)}>{l} ({d.data?.list.filter(fn).length ?? 0})</button>)}
      </div>
      <input className="input" placeholder="🔍 بحث بالاسم" value={q} onChange={(e) => setQ(e.target.value)} style={{ margin: '10px 0' }} />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <div className="card empty">{fi === 0 ? '✅ كل العقود سارية' : 'ماكو'}</div> : (
        <div className="items">{list.map((r) => (
          <div key={r.accountId} className={'card is-' + (STATUS[r.status][1] || 'muted')} style={{ margin: 0 }}>
            <div className="spread"><b>{r.name}</b><span className={'badge ' + STATUS[r.status][1]}>{STATUS[r.status][0]}{r.status === 'expiring' && r.daysLeft != null && ' — ' + r.daysLeft + ' يوم'}</span></div>
            <div className="hint">
              {r.kind ? KIND[r.kind] + ' · ' + fmtDate(r.startsOn) + ' ← ' + (r.endsOn ? fmtDate(r.endsOn) : 'بلا نهاية') : r.nextStarts ? 'العقد يبدي ' + fmtDate(r.nextStarts) : 'ما مسجّل إله عقد ساري'}
              {r.hiredOn && ' · أول عقد ' + fmtDate(r.hiredOn)}
            </div>
            <div className="actions"><button className={'btn' + (r.status === 'active' ? '' : ' primary')} onClick={() => setOpen(r)}>{r.status === 'expiring' ? 'تجديد' : r.status === 'active' ? 'العقود' : 'تسجيل عقد'}</button></div>
          </div>
        ))}</div>
      )}
      {open && <Person r={open} onClose={() => { setOpen(null); d.reload() }} />}
    </>
  )
}
