import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, EditButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'

type Config = { validityDays: number; discountLimitPct: number; taxPct: number; companyName: string }
type Terms = { id: string; name: string; body: string; isDefault: boolean; active: boolean; reason?: string | null }

// إعدادات العروض: الصلاحية (٣.٣)، حد الخصم (٢.٣)، الضريبة (٢.٤)، اسم الشركة الرسمي (٥.٢)، وقوالب الشروط (٥.١).
export default function QuotationSettings() {
  const d = useLoad(() => api<{ config: Config; terms: Terms[] }>('/quotations/settings'), [])
  const [cfg, setCfg] = useState<Config | null>(null)
  const [edit, setEdit] = useState<Terms | 'new' | null>(null)
  const c = cfg ?? d.data?.config
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  return (
    <>
      <PageHead title="إعدادات العروض" sub="التغيير يمشي على العروض الجاية بس — المُصدَرة لقطة ما تتغير." />
      <ErrorBox error={d.error} />
      {!d.data || !c ? <Loading /> : (
        <>
          <form className="card grid2 mb-4" onSubmit={(e) => { e.preventDefault(); run(put('/quotations/settings', c), 'انحفظ').then((ok) => ok && setCfg(null)) }}>
            <Field label="اسم الشركة الرسمي (بالمطبوع)"><input className="input" value={c.companyName} onChange={(e) => setCfg({ ...c, companyName: e.target.value })} /></Field>
            <Field label="صلاحية العرض (أيام)"><input className="input" type="number" min={1} max={365} value={c.validityDays} onChange={(e) => setCfg({ ...c, validityDays: Number(e.target.value) })} /></Field>
            <Field label="حد الخصم بلا موافقة (٪)"><input className="input" type="number" min={0} max={100} step="0.5" value={c.discountLimitPct} onChange={(e) => setCfg({ ...c, discountLimitPct: Number(e.target.value) })} /></Field>
            <Field label="الضريبة (٪)" hint="على المبلغ بعد الخصم"><input className="input" type="number" min={0} max={100} step="0.5" value={c.taxPct} onChange={(e) => setCfg({ ...c, taxPct: Number(e.target.value) })} /></Field>
            <div className="actions"><SaveButton disabled={!cfg} /></div>
          </form>
          <div className="spread"><h2>قوالب الشروط</h2><AddButton what="قالب" onClick={() => setEdit('new')} /></div>
          {d.data.terms.length === 0 ? <Empty icon="📜" title="ماكو قوالب شروط" reason="العرض الجديد يطلع بلا شروط — «+ إضافة قالب» يسوي واحد." /> : (
            <div className="stack">{d.data.terms.map((t) => (
              <div key={t.id} className={'card' + (t.active ? '' : ' inactive')}>
                <div className="spread">
                  <b>{t.name} {t.isDefault && <Badge tone="ok">افتراضي</Badge>}{!t.active && <Badge tone="danger" title={t.reason ?? ''}>موقوف</Badge>}</b>
                  {t.active && <div className="row">
                    <EditButton onClick={() => setEdit(t)} />
                    <DeleteButton label="⏹ إيقاف" ok="إيقاف" confirm={'إيقاف «' + t.name + '»'} reason="السبب" onConfirm={(reason) => reason && run(post('/quotations/settings/terms/' + t.id + '/stop', { reason }), 'انوقف')} />
                  </div>}
                </div>
                <div className="hint" style={{ whiteSpace: 'pre-wrap' }}>{t.body}</div>
              </div>
            ))}</div>
          )}
          {edit && <TermsForm t={edit === 'new' ? null : edit} onClose={() => setEdit(null)}
            onSave={async (b) => (await run(edit === 'new' ? post('/quotations/settings/terms', b) : put('/quotations/settings/terms/' + edit.id, b), 'انحفظ')) && setEdit(null)} />}
        </>
      )}
    </>
  )
}

function TermsForm({ t, onClose, onSave }: { t: Terms | null; onClose: () => void; onSave: (b: object) => void }) {
  const [f, setF] = useState({ name: t?.name ?? '', body: t?.body ?? '', isDefault: t?.isDefault ?? false })
  return (
    <Modal title={t ? 'تعديل القالب' : 'قالب شروط جديد'} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave(f) }}>
        <Field label="الاسم"><input className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></Field>
        <Field label="نص الشروط"><textarea className="input" rows={8} value={f.body} onChange={(e) => setF({ ...f, body: e.target.value })} /></Field>
        <label className="check"><input type="checkbox" checked={f.isDefault} onChange={(e) => setF({ ...f, isDefault: e.target.checked })} /> افتراضي للعروض الجديدة</label>
        <div className="actions"><SaveButton disabled={f.name.trim().length < 2 || f.body.trim().length < 10} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
