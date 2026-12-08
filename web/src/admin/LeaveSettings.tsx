import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { AddButton, CancelButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import type { Balance, LeaveType } from '../ui/leaves'

type Path = { code: string; nameAr: string }
type Rule = { id: string; key: string; label: string; value: number; from: string; to: string | null; reason: string }
type Setup = { types: LeaveType[]; paths: Path[]; ruleKeys: Record<string, string> }

// إعدادات الإجازات (مثل الجامعة): الأنواع وخصائصها ومسار كل نوع، وقواعد كل نوع بتاريخ سريان، والأرصدة يدوياً.
export default function LeaveSettings() {
  const setup = useLoad(() => api<Setup>('/leaves/types'), [])
  const [edit, setEdit] = useState<LeaveType | 'new' | null>(null)
  const [rules, setRules] = useState<LeaveType | null>(null)
  const toggle = async (t: LeaveType) => {
    let reason = ''
    if (t.active) {
      const r = await askInput('إيقاف «' + t.nameAr + '»', 'السبب')
      if (!r) return
      reason = r
    }
    try {
      await post('/leaves/types/' + t.id + '/active', { active: !t.active, reason })
      setup.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const pathName = (c: string | null) => (c ? setup.data?.paths.find((p) => p.code === c)?.nameAr ?? c : 'السلسلة التلقائية')
  return (
    <>
      <PageHead title="إعدادات الإجازات" sub="كل شي هنا يندخل من الصفحة، مو بالكود. القاعدة والرصيد ما يتعدلون: قاعدة جديدة من تاريخ، وتصحيح الرصيد بحركة تعديل.">
        <AddButton what="نوع إجازة" onClick={() => setEdit('new')} disabled={!setup.data} />
      </PageHead>
      <ErrorBox error={setup.error} />
      {!setup.data ? !setup.error && <Loading /> : (
        <div className="table-wrap mb-4">
          <table className="table">
            <thead><tr><th>النوع</th><th>الوحدة</th><th>خصائص</th><th>مسار الموافقة</th><th /></tr></thead>
            <tbody>{setup.data.types.map((t) => (
              <tr key={t.id} className={t.active ? '' : 'inactive'}>
                <td>{t.nameAr} <code>{t.code}</code></td>
                <td>{t.unit === 'hour' ? 'ساعات' : 'أيام'}</td>
                <td className="hint">{[t.hasBalance && 'إله رصيد', t.unpaid && 'بلا راتب', t.allowsPast && 'يقبل أثر رجعي'].filter(Boolean).join(' · ') || '—'}</td>
                <td>{pathName(t.pathCode)}</td>
                <td><div className="row">
                  <EditButton onClick={() => setEdit(t)} />
                  <button className="btn soft sm" onClick={() => setRules(t)}>📏 القواعد</button>
                  <button className={t.active ? 'btn del' : 'btn sm soft'} onClick={() => toggle(t)}>{t.active ? '⏹ إيقاف' : '▶ تشغيل'}</button>
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      <Balances types={setup.data?.types.filter((t) => t.hasBalance && t.active) ?? []} />
      {edit && setup.data && <TypeEditor t={edit === 'new' ? null : edit} paths={setup.data.paths} onClose={() => setEdit(null)} onDone={setup.reload} />}
      {rules && setup.data && <Rules t={rules} keys={setup.data.ruleKeys} onClose={() => setRules(null)} />}
    </>
  )
}

function TypeEditor({ t, paths, onClose, onDone }: { t: LeaveType | null; paths: Path[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ code: t?.code ?? '', nameAr: t?.nameAr ?? '', unit: t?.unit ?? 'day', hasBalance: t?.hasBalance ?? false, unpaid: t?.unpaid ?? false, allowsPast: t?.allowsPast ?? false, pathCode: t?.pathCode ?? (paths[0]?.code ?? ''), sortOrder: t?.sortOrder ?? 50 })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      if (t) await put('/leaves/types/' + t.id, f)
      else await post('/leaves/types', f)
      toast('انحفظ')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  const check = (k: 'hasBalance' | 'unpaid' | 'allowsPast', label: string) => (
    <label className="check"><input type="checkbox" checked={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.checked })} /><span>{label}</span></label>
  )
  return (
    <Modal title={t ? 'تعديل ' + t.nameAr : 'نوع إجازة جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div className="grid2">
          <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
          {!t && <Field label="الرمز (ثابت)"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} placeholder="marriage" /></Field>}
          {!t && <Field label="الوحدة (ثابتة)"><select className="input" value={f.unit} onChange={(e) => setF({ ...f, unit: e.target.value as 'day' | 'hour' })}><option value="day">أيام</option><option value="hour">ساعات</option></select></Field>}
          <Field label="مسار الموافقة" hint="يرسمه الأدمن من «مسارات الموافقة»"><select className="input" value={f.pathCode} onChange={(e) => setF({ ...f, pathCode: e.target.value })}>
            <option value="">السلسلة التلقائية</option>
            {paths.map((p) => <option key={p.code} value={p.code}>{p.nameAr}</option>)}
          </select></Field>
          <Field label="الترتيب"><input className="input" type="number" value={f.sortOrder} onChange={(e) => setF({ ...f, sortOrder: Number(e.target.value) })} /></Field>
        </div>
        {check('hasBalance', 'إله رصيد (يندخل يدوياً، والطلب يحجز منه)')}
        {check('unpaid', 'بلا راتب')}
        {check('allowsPast', 'يقبل طلب بأثر رجعي')}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Rules({ t, keys, onClose }: { t: LeaveType; keys: Record<string, string>; onClose: () => void }) {
  const list = useLoad(() => api<Rule[]>('/leaves/types/' + t.id + '/rules'), [t.id])
  const [f, setF] = useState({ key: Object.keys(keys)[0], value: 0, from: today(), reason: '' })
  const [err, setErr] = useState('')
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/leaves/types/' + t.id + '/rules', f)
      toast('انحطت — اللي قبلها لنفس البند تسكّرت')
      setErr('')
      list.reload()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  const stop = async (r: Rule) => {
    const reason = await askInput('إيقاف القاعدة', 'السبب')
    if (!reason) return
    try {
      await post('/leaves/rules/' + r.id + '/stop', { reason })
      list.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <Modal title={'قواعد ' + t.nameAr} onClose={onClose}>
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : list.data.length === 0 ? <Empty bare title="ماكو قواعد" reason="هالنوع بلا حدود — ضيف قاعدة من جوّا إذا تريد حد." /> : (
        <div className="stack">{list.data.map((r) => (
          <div key={r.id} className={'row' + (r.to && r.to < today() ? ' inactive' : '')}>
            <b>{r.label}: {r.value}</b> <span className="hint">{r.from} ← {r.to ?? 'لهسه'} · {r.reason}</span>
            {(!r.to || r.to >= today()) && <button className="btn del" onClick={() => stop(r)}>⏹ إيقاف</button>}
          </div>
        ))}</div>
      )}
      <form className="card stack mt-3" onSubmit={add}>
        <div className="grid2">
          <Field label="البند"><select className="input" value={f.key} onChange={(e) => setF({ ...f, key: e.target.value })}>
            {Object.entries(keys).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
          </select></Field>
          <Field label="القيمة"><input className="input" type="number" min={0} step="0.5" value={f.value} onChange={(e) => setF({ ...f, value: Number(e.target.value) })} /></Field>
          <Field label="يسري من"><input className="input" type="date" min={today()} value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} /></Field>
          <Field label="السند/السبب"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        </div>
        <ErrorBox error={err} />
        <div className="actions"><AddButton type="submit" what="قاعدة" /></div>
      </form>
    </Modal>
  )
}

function Balances({ types }: { types: LeaveType[] }) {
  const s = useSession()
  const [year, setYear] = useState(Number(today().slice(0, 4)))
  const list = useLoad(() => api<Balance[]>('/leaves/balances?year=' + year), [year])
  const staff = useLoad(() => (s.can('accounts.list') ? api<{ id: string; displayName: string; kind: string }[]>('/accounts') : Promise.resolve([])), [])
  const [f, setF] = useState({ typeId: '', kind: 'opening', amount: 21, note: '', all: true, account: '' })
  // قبول 12-08: جدول الأرصدة (كل موظف × كل نوع) چان صفحة وحدة طويلة — فلتر بالنوع والاسم
  const [show, setShow] = useState({ type: '', q: '' })
  const rows = (list.data ?? []).filter((b) => (!show.type || b.typeId === show.type) && (!show.q.trim() || (b.name ?? '').includes(show.q.trim())))
  const [err, setErr] = useState('')
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const r = await post<{ rows: number }>('/leaves/balances', { typeId: f.typeId || types[0]?.id, year, kind: f.kind, amount: f.amount, note: f.note, all: f.all, accounts: f.all ? [] : [f.account] })
      toast('انضاف لـ' + r.rows + ' موظف' + (f.kind === 'opening' ? ' (اللي عنده رصيد سنة ما يتغير — صحّحه بتعديل)' : ''))
      setErr('')
      list.reload()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <div className="card stack">
      <div className="spread">
        <strong>الأرصدة</strong>
        <div className="row"><button className="btn sm" onClick={() => setYear(year - 1)} aria-label="السنة اللي قبل">→</button><b>{year}</b><button className="btn sm" onClick={() => setYear(year + 1)} aria-label="السنة الجاية">←</button></div>
      </div>
      {types.length === 0 ? <Empty bare title="ماكو نوع إله رصيد" reason="فعّل «إله رصيد» بنوع إجازة أول (✏️ تعديل بالجدول فوگ)." /> : (
        <form className="stack" onSubmit={add}>
          <div className="grid2">
            <Field label="النوع"><select className="input" value={f.typeId || types[0].id} onChange={(e) => setF({ ...f, typeId: e.target.value })}>
              {types.map((t) => <option key={t.id} value={t.id}>{t.nameAr}</option>)}
            </select></Field>
            <Field label="الحركة"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
              <option value="opening">رصيد السنة (مرة وحدة)</option><option value="adjust">تعديل (+ أو −)</option>
            </select></Field>
            <Field label="الكمية"><input className="input" type="number" step="0.5" value={f.amount} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
            <Field label="السبب/المرجع"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
            <Field label="لمنو"><select className="input" value={f.all ? '' : f.account} onChange={(e) => setF({ ...f, all: e.target.value === '', account: e.target.value })}>
              <option value="">كل الموظفين</option>
              {(staff.data ?? []).filter((a) => a.kind === 'staff').map((a) => <option key={a.id} value={a.id}>{a.displayName}</option>)}
            </select></Field>
          </div>
          <ErrorBox error={err} />
          <div className="actions"><SaveButton>إضافة الرصيد</SaveButton></div>
        </form>
      )}
      <ErrorBox error={list.error} />
      {list.data && list.data.length > 0 && (
        <div className="row">
          <input className="input" type="search" placeholder="🔍 اسم الموظف" aria-label="بحث باسم الموظف" value={show.q} onChange={(e) => setShow({ ...show, q: e.target.value })} />
          {types.length > 1 && <select className="input" aria-label="النوع" value={show.type} onChange={(e) => setShow({ ...show, type: e.target.value })}>
            <option value="">كل الأنواع</option>
            {types.map((t) => <option key={t.id} value={t.id}>{t.nameAr}</option>)}
          </select>}
          <span className="hint">{rows.length} من {list.data.length}</span>
        </div>
      )}
      {list.data && list.data.length > 0 && (rows.length === 0 ? <Empty bare icon="🔍" title="ماكو رصيد يطابق البحث" reason="غيّر الاسم أو النوع." /> :
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الموظف</th><th>النوع</th><th>الرصيد</th><th>المعتمد</th><th>المحجوز</th><th>المتاح</th></tr></thead>
            <tbody>{rows.map((b) => (
              <tr key={b.accountId + b.typeId}><td>{b.name}</td><td>{b.typeName}</td><td>{b.entitlement}</td><td>{b.used}</td><td>{b.pending}</td><td><b>{b.available}</b></td></tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}
