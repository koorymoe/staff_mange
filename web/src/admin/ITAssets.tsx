import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime, type Tone } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, DetailsButton, EditButton, SaveButton, WarnButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// أجهزة تقنية المعلومات (rules/IT-ASSETS.md — مسودة ت٦٤): الجرد، الماسك، وسجل العطل والتصليح.

type Log = { id: number; kind: string; note: string; cost?: number | null; by: string; at: string }
type Asset = {
  id: string; code: string; name: string; kind: string; status: 'active' | 'repair' | 'spare' | 'retired'; brand: string | null; model: string | null
  serial: string | null; ip: string | null; location: string | null; holderId: string | null; holder: string | null; purchaseDate: string | null
  warrantyUntil: string | null; notes: string | null; repairs90: number; cost90?: number | null; openFault: boolean; alerts: string[]; logs?: Log[]
}
type Opt = { id: string; label: string }

const KIND: Record<string, string> = { computer: '🖥️ حاسبة', laptop: '💻 لابتوب', server: '🗄️ مخدّم', network: '🌐 شبكة', printer: '🖨️ طابعة', camera: '📹 كاميرا', phone: '📱 هاتف', other: '📦 ثاني' }
const STATUS: Record<Asset['status'], [string, Tone | '']> = { active: ['مستعمل', 'ok'], repair: ['🔧 بالتصليح', 'warn'], spare: ['احتياط', 'primary'], retired: ['متقاعد', ''] }
const LOG: Record<string, string> = { note: '📝 ملاحظة', fault: '🛠️ عطل', repair: '🔧 تصليح', maintenance: '🧰 صيانة', move: '🔁 نقل', status: '🔄 حالة' }
const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'

export function ITAssets() {
  const list = useLoad(() => api<{ list: Asset[] }>('/it/assets'), [])
  const staff = useLoad(() => api<{ list: Opt[] }>('/it/staff'), [])
  const [tab, setTab] = useState<'alerts' | 'all' | 'retired'>('all')
  const [q, setQ] = useState('')
  const [edit, setEdit] = useState<Asset | 'new' | null>(null)
  const [open, setOpen] = useState<string | null>(null)
  const all = list.data?.list ?? []
  const alerts = all.filter((a) => a.status !== 'retired' && a.alerts.length > 0)
  const shown = (tab === 'alerts' ? alerts : all.filter((a) => (tab === 'retired') === (a.status === 'retired')))
    .filter((a) => !q || [a.code, a.name, a.serial, a.holder, a.location, a.ip].some((v) => v?.toLowerCase().includes(q.toLowerCase())))
  return (
    <>
      <PageHead title="🖥️ أجهزة تقنية المعلومات" sub="كل جهاز ومنو ماسكه، وسجل العطل والتصليح. الموظف يبلّغ عن عطل بجهازه من «أجهزتي».">
        <AddButton what="جهاز" onClick={() => setEdit('new')} />
      </PageHead>
      <Tabs label="الأجهزة" value={tab} onChange={setTab} items={[
        { key: 'all', label: 'الأجهزة', count: all.filter((a) => a.status !== 'retired').length },
        { key: 'alerts', label: '⚠️ تنبيهات', count: alerts.length },
        { key: 'retired', label: 'المتقاعدة' },
      ]} />
      <div className="filters">
        <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 الرقم، الاسم، التسلسلي، الماسك، المكان، IP" value={q} onChange={(e) => setQ(e.target.value)} /></label>
      </div>
      <ErrorBox error={list.error ?? staff.error} />
      {!list.data ? !list.error && <Loading /> : shown.length === 0 ? <Empty icon={tab === 'alerts' ? '✅' : undefined} title={tab === 'alerts' ? 'ماكو تنبيهات' : 'ماكو أجهزة'} reason={q ? 'ماكو جهاز يطابق البحث — امسحه وجرّب.' : tab === 'alerts' ? 'كل الأجهزة سليمة: ماكو عطل مفتوح ولا ضمان يخلص.' : tab === 'retired' ? 'ما تقاعد جهاز بعد.' : '«+ إضافة جهاز» يسجّل أول جهاز بالجرد.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الرقم</th><th>الجهاز</th><th>النوع</th><th>الحالة</th><th>الماسك</th><th>المكان</th><th>تنبيهات</th><th></th></tr></thead>
          <tbody>{shown.map((a) => (
            <tr key={a.id} onClick={() => setOpen(a.id)} style={{ cursor: 'pointer' }}>
              <td><code>{a.code}</code></td>
              <td><b>{a.name}</b>{(a.brand || a.model) && <div className="hint">{[a.brand, a.model].filter(Boolean).join(' ')}</div>}</td>
              <td>{KIND[a.kind]}</td>
              <td><Badge tone={STATUS[a.status][1]}>{STATUS[a.status][0]}</Badge></td>
              <td>{a.holder ?? '—'}</td>
              <td>{a.location ?? '—'}</td>
              <td>{a.alerts.map((x) => <div key={x} className="hint" style={{ color: 'var(--warn-ink)' }}>{x}</div>)}</td>
              <td><DetailsButton onClick={(e) => { e.stopPropagation(); setOpen(a.id) }} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {edit && staff.data && <AssetForm a={edit === 'new' ? null : edit} staff={staff.data.list} onClose={() => setEdit(null)} onDone={() => { setEdit(null); list.reload() }} />}
      {open && <AssetView id={open} onClose={() => { setOpen(null); list.reload() }} onEdit={(a) => { setOpen(null); setEdit(a) }} />}
    </>
  )
}

function AssetForm({ a, staff, onClose, onDone }: { a: Asset | null; staff: Opt[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({
    name: a?.name ?? '', kind: a?.kind ?? 'computer', brand: a?.brand ?? '', model: a?.model ?? '', serial: a?.serial ?? '', ip: a?.ip ?? '', location: a?.location ?? '',
    holderId: a?.holderId ?? '', purchaseDate: a?.purchaseDate ?? '', warrantyUntil: a?.warrantyUntil ?? '', notes: a?.notes ?? '', status: a?.status ?? 'active',
  })
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => setF({ ...f, [k]: e.target.value })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      if (a) await put('/it/assets/' + a.id, f)
      else await post('/it/assets', f)
      toast(a ? 'انحفظ' : 'انضاف الجهاز')
      onDone()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  return (
    <Modal title={a ? 'تعديل ' + a.code : 'جهاز جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الاسم"><input className="input" maxLength={120} placeholder="مثلاً: حاسبة الاستقبال" value={f.name} onChange={set('name')} autoFocus /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={set('kind')}>{Object.keys(KIND).map((k) => <option key={k} value={k}>{KIND[k]}</option>)}</select></Field>
        {a && <Field label="الحالة"><select className="input" value={f.status} onChange={set('status')}>{(['active', 'repair', 'spare'] as const).map((k) => <option key={k} value={k}>{STATUS[k][0]}</option>)}</select></Field>}
        <Field label="الماسك (بعهدته)"><select className="input" value={f.holderId} onChange={set('holderId')}><option value="">— بلا ماسك —</option>{staff.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}</select></Field>
        <Field label="الشركة والموديل"><div className="row"><input className="input" maxLength={80} placeholder="Dell" value={f.brand} onChange={set('brand')} /><input className="input" maxLength={80} placeholder="OptiPlex 7090" value={f.model} onChange={set('model')} /></div></Field>
        <Field label="الرقم التسلسلي"><input className="input" dir="ltr" maxLength={80} value={f.serial} onChange={set('serial')} /></Field>
        <Field label="IP والمكان"><div className="row"><input className="input" dir="ltr" placeholder="192.168.1.10" value={f.ip} onChange={set('ip')} /><input className="input" placeholder="المكتب الأمامي" value={f.location} onChange={set('location')} /></div></Field>
        <Field label="الشراء والضمان لغاية"><div className="row"><input className="input" type="date" value={f.purchaseDate} onChange={set('purchaseDate')} aria-label="تاريخ الشراء" /><input className="input" type="date" value={f.warrantyUntil} onChange={set('warrantyUntil')} aria-label="الضمان لغاية" /></div></Field>
        <Field label="ملاحظات"><textarea className="input" rows={2} maxLength={2000} value={f.notes} onChange={set('notes')} /></Field>
        <div className="actions"><SaveButton disabled={f.name.trim().length < 2} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function AssetView({ id, onClose, onEdit }: { id: string; onClose: () => void; onEdit: (a: Asset) => void }) {
  const d = useLoad(() => api<Asset>('/it/assets/' + id), [id])
  const [lf, setLf] = useState({ kind: 'repair', note: '', cost: '' })
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/it/assets/' + id + '/logs', { kind: lf.kind, note: lf.note, cost: lf.cost && lf.kind !== 'note' ? Number(lf.cost) : null })
      toast('انضاف للسجل')
      setLf({ ...lf, note: '', cost: '' })
      d.reload()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  const retire = async (reason?: string) => {
    if (!reason) return
    await post('/it/assets/' + id + '/retire', { reason })
    toast('تقاعد')
    onClose()
  }
  const a = d.data
  return (
    <Modal title={a ? a.code + ' — ' + a.name : 'الجهاز'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!a ? !d.error && <Loading /> : (
        <div className="stack">
          {a.alerts.length > 0 && <div className="alert warn" style={{ display: 'block' }}>{a.alerts.map((x) => <div key={x}>{x}</div>)}</div>}
          <dl className="facts">
            <dt>النوع</dt><dd>{KIND[a.kind]} · <Badge tone={STATUS[a.status][1]}>{STATUS[a.status][0]}</Badge></dd>
            <dt>الماسك</dt><dd>{a.holder ?? '—'}</dd>
            {(a.brand || a.model) && <><dt>الموديل</dt><dd>{[a.brand, a.model].filter(Boolean).join(' ')}</dd></>}
            {a.serial && <><dt>التسلسلي</dt><dd dir="ltr">{a.serial}</dd></>}
            {a.ip && <><dt>IP</dt><dd dir="ltr">{a.ip}</dd></>}
            {a.location && <><dt>المكان</dt><dd>{a.location}</dd></>}
            {a.purchaseDate && <><dt>الشراء</dt><dd>{fmtDate(a.purchaseDate)}</dd></>}
            {a.warrantyUntil && <><dt>الضمان لغاية</dt><dd>{fmtDate(a.warrantyUntil)}</dd></>}
            <dt>آخر 90 يوم</dt><dd>{a.repairs90} تصليح/صيانة{a.cost90 ? ' · ' + money(a.cost90) : ''}</dd>
            {a.notes && <><dt>ملاحظات</dt><dd>{a.notes}</dd></>}
          </dl>
          {a.status !== 'retired' && <div className="actions"><EditButton onClick={() => onEdit(a)}>✏️ تعديل / نقل</EditButton><DeleteButton label="⏹ تقاعد" ok="تقاعد" confirm="تقاعد الجهاز" reason="السبب (ينزل من العهدة وما يتعدل بعد)" onConfirm={retire} /></div>}
          {a.status !== 'retired' && (
            <form className="card stack mb-0" onSubmit={add}>
              <Tabs label="نوع القيد" value={lf.kind} onChange={(k) => setLf({ ...lf, kind: k })} items={(['repair', 'maintenance', 'note'] as const).map((k) => ({ key: k, label: LOG[k] }))} />
              <Field label="الوصف"><input className="input" placeholder="شنو صار؟" value={lf.note} onChange={(e) => setLf({ ...lf, note: e.target.value })} /></Field>
              {lf.kind !== 'note' && <Field label="الكلفة بالدينار (اختياري)"><input className="input" type="number" min={0} inputMode="numeric" value={lf.cost} onChange={(e) => setLf({ ...lf, cost: e.target.value })} /></Field>}
              <div className="actions"><SaveButton disabled={lf.note.trim().length < 3}>إضافة للسجل</SaveButton></div>
            </form>
          )}
          <h3 className="mt-2">السجل</h3>
          {a.logs?.length === 0 ? <Empty bare title="ماكو قيود" reason="العطل والتصليح والصيانة تنسجل هنا." /> : (
            <ul className="list-rows">{a.logs?.map((l) => (
              <li key={l.id}><b>{LOG[l.kind] ?? l.kind}</b> {l.note}{l.cost != null && <span className="hint"> · {money(l.cost)}</span>}<div className="hint">{l.by} · {fmtDateTime(l.at)}</div></li>
            ))}</ul>
          )}
        </div>
      )}
    </Modal>
  )
}

export function MyDevices() {
  const d = useLoad(() => api<{ list: Asset[] }>('/me/devices'), [])
  const fault = async (a: Asset) => {
    const note = await askInput('عطل بـ' + a.name, 'شنو العطل؟ (يوصل لتقنية المعلومات)', 5)
    if (!note) return
    try { await post('/me/devices/' + a.id + '/fault', { note }); toast('وصل البلاغ لتقنية المعلومات'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <PageHead title="💻 أجهزتي" sub="الأجهزة اللي بعهدتك. إذا خرب شي اضغط «بلّغ عن عطل» — يوصل لتقنية المعلومات فوراً." />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو أجهزة بعهدتك" reason="الجهاز يطلع هنا من تسجّله تقنية المعلومات باسمك." /> : (
        <div className="items">{d.data.list.map((a) => (
          <div key={a.id} className={'card mb-0 is-' + (a.openFault ? 'danger' : a.status === 'repair' ? 'warn' : 'ok')}>
            <div className="spread"><code>{a.code}</code><Badge tone={STATUS[a.status][1]}>{STATUS[a.status][0]}</Badge></div>
            <h3 style={{ margin: '8px 0 2px' }}>{KIND[a.kind]?.split(' ')[0]} {a.name}</h3>
            {(a.brand || a.model) && <div className="hint">{[a.brand, a.model].filter(Boolean).join(' ')}{a.serial && <span dir="ltr"> · {a.serial}</span>}</div>}
            {a.openFault && <div className="alert mt-2" style={{ display: 'block' }}>بلّغت عن عطل — تقنية المعلومات تتابعه</div>}
            {a.logs && a.logs.length > 0 && <ul className="list-rows mt-2">{a.logs.slice(0, 3).map((l) => <li key={l.id} className="hint">{LOG[l.kind] ?? l.kind} {l.note} · {fmtDate(l.at)}</li>)}</ul>}
            {!a.openFault && <div className="actions"><WarnButton onClick={() => fault(a)}>🛠️ بلّغ عن عطل</WarnButton></div>}
          </div>
        ))}</div>
      )}
    </>
  )
}
