import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime } from '../ui/kit'
import { CancelButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// الإعلام (rules/MEDIA.md — مسودة ت٦٨): المشاريع المحوّلة للتصوير — موعد ← صوّرنا ← نشرنا ويا الرابط.

export type Brief = {
  id: string; projectId: string; projectCode: string; project: string; customer: string; stage: number; engineerId: string; engineer: string; engineerPhone: string | null
  notes: string | null; status: 'new' | 'scheduled' | 'shot' | 'published' | 'cancelled'; shootAt: string | null; media: string | null; publishedUrl: string | null
  mediaNotes: string | null; cancelReason: string | null; createdAt: string
}
export const MEDIA_STATUS: Record<Brief['status'], [string, string]> = { new: ['جديد', 'warn'], scheduled: ['📅 انحدد التصوير', 'primary'], shot: ['📸 تصوّر', 'primary'], published: ['✅ نشرناه', 'ok'], cancelled: ['انلغى', ''] }

export default function Media() {
  const d = useLoad(() => api<{ list: Brief[] }>('/media/briefs'), [])
  const [open, setOpen] = useState(true)
  const [scheduling, setScheduling] = useState<Brief | null>(null)
  const step = async (b: Brief, body: Record<string, string>, ok: string) => {
    try { await post('/media/briefs/' + b.id + '/step', body); toast(ok); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const publish = async (b: Brief) => {
    const url = await askInput('رابط المنشور — ' + b.projectCode, 'الرابط (https://…)', 10)
    if (url) step(b, { step: 'publish', url }, 'نشرناه — المهندس تبلّغ')
  }
  const cancel = async (b: Brief) => {
    const note = await askInput('إلغاء التصوير — ' + b.projectCode, 'السبب (يوصل للمهندس)')
    if (note) step(b, { step: 'cancel', note }, 'انلغى')
  }
  const isOpen = (b: Brief) => b.status === 'new' || b.status === 'scheduled' || b.status === 'shot'
  const list = d.data?.list.filter((b) => isOpen(b) === open) ?? []
  return (
    <>
      <PageHead title="📸 الإعلام" sub="المشاريع اللي تحوّلت للتصوير. حدد الموعد ويا المهندس، صوّر، وانشر ويا الرابط — المهندس يتبلّغ بكل خطوة." />
      <Tabs label="التصوير" value={open ? 'open' : 'done'} onChange={(k) => setOpen(k === 'open')} items={[{ key: 'open', label: 'المفتوحة', count: d.data?.list.filter(isOpen).length ?? 0 }, { key: 'done', label: 'المنشورة والملغية' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <Empty icon={open ? '✅' : undefined} title={open ? 'ماكو مشاريع تنتظر تصوير' : 'ماكو منشور ولا ملغي بعد'} reason={open ? 'المشروع يوصل هنا لحاله من يحوّله المهندس للتصوير.' : 'من تنشر أو تلغي تصوير يطلع هنا.'} /> : (
        <div className="items">{list.map((b) => (
          <div key={b.id} className={'card mb-0 is-' + (b.status === 'published' ? 'ok' : b.status === 'cancelled' ? 'muted' : b.status === 'new' ? 'warn' : 'info')}>
            <div className="spread"><code>{b.projectCode}</code><span className={'badge ' + MEDIA_STATUS[b.status][1]}>{MEDIA_STATUS[b.status][0]}</span></div>
            <h3 style={{ margin: '8px 0 2px' }}>{b.project}</h3>
            <div className="hint">{b.customer}</div>
            <dl className="facts mt-2">
              <dt>المهندس</dt><dd>{b.engineer}{b.engineerPhone && <> · <a href={'tel:' + b.engineerPhone} dir="ltr">{b.engineerPhone}</a></>}</dd>
              {b.notes && <><dt>التفاصيل</dt><dd style={{ whiteSpace: 'pre-wrap' }}>{b.notes}</dd></>}
              {b.shootAt && <><dt>التصوير</dt><dd>{fmtDateTime(b.shootAt)}{b.media && ' · ' + b.media}</dd></>}
              {b.publishedUrl && <><dt>المنشور</dt><dd><a href={b.publishedUrl} target="_blank" rel="noreferrer" dir="ltr">{b.publishedUrl}</a></dd></>}
              {b.mediaNotes && <><dt>ملاحظاتنا</dt><dd>{b.mediaNotes}</dd></>}
              {b.cancelReason && <><dt>سبب الإلغاء</dt><dd>{b.cancelReason}</dd></>}
              <dt>تحوّل</dt><dd>{fmtDate(b.createdAt)}</dd>
            </dl>
            {isOpen(b) && (
              <div className="actions">
                {b.status !== 'shot' && <button className={'btn' + (b.status === 'new' ? ' primary' : '')} onClick={() => setScheduling(b)}>📅 {b.status === 'new' ? 'حدد موعد التصوير' : 'غيّر الموعد'}</button>}
                {b.status === 'scheduled' && <button className="btn primary" onClick={() => step(b, { step: 'shot' }, 'انسجل — صوّرنا')}>📸 صوّرنا</button>}
                {b.status === 'shot' && <button className="btn primary" onClick={() => publish(b)}>✅ نشرنا</button>}
                <RejectButton sm onClick={() => cancel(b)}>✕ إلغاء التصوير</RejectButton>
              </div>
            )}
          </div>
        ))}</div>
      )}
      {scheduling && <ScheduleForm b={scheduling} onClose={() => setScheduling(null)} onDone={() => { setScheduling(null); d.reload() }} />}
    </>
  )
}

function ScheduleForm({ b, onClose, onDone }: { b: Brief; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ shootAt: '', note: '' })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/media/briefs/' + b.id + '/step', { step: 'schedule', shootAt: f.shootAt, note: f.note }); toast('انحدد — المهندس تبلّغ'); onDone() } catch (er) { toast(errMsg(er), true) }
  }
  return (
    <Modal title={'موعد تصوير ' + b.projectCode} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الموعد" hint="اتفق ويا المهندس قبل"><input className="input" type="datetime-local" value={f.shootAt} onChange={(e) => setF({ ...f, shootAt: e.target.value })} /></Field>
        <Field label="ملاحظة (اختياري)"><input className="input" maxLength={2000} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <div className="actions"><SaveButton disabled={!f.shootAt} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
