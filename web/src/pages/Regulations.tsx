import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// لائحة العمل (rules/REGULATIONS.md — ت٦٩ على قرار دازاي 10-30): النص الرسمي، والموافقة على النص الحالي بالضبط.

type Clause = { id: string; no: number; title: string; content: string; active: boolean }
type Article = { no: number; title: string; active: boolean; clauses: Clause[] }

function Text({ arts, edit }: { arts: Article[]; edit?: (a: Article, c?: Clause) => React.ReactNode }) {
  return (
    <div className="stack">{arts.map((a) => (
      <section key={a.no} className={'card' + (a.active ? '' : ' is-muted')} style={{ margin: 0 }}>
        <div className="spread"><h3 style={{ margin: 0 }}>المادة {a.no}: {a.title}</h3>{!a.active && <span className="badge">مطفية</span>}{edit?.(a)}</div>
        <ol className="list-rows" style={{ marginTop: 10 }}>{a.clauses.map((c) => (
          <li key={c.id} style={{ opacity: c.active ? 1 : 0.55 }}>
            <div className="spread"><b>ف{c.no} — {c.title}</b>{!c.active && <span className="badge">مطفية</span>}{edit?.(a, c)}</div>
            <div style={{ whiteSpace: 'pre-wrap', lineHeight: 1.8 }}>{c.content.replace(/^م\d+\/ف\d+ — [^:]+: /, '')}</div>
          </li>
        ))}</ol>
      </section>
    ))}</div>
  )
}

export function MyRegulations() {
  const d = useLoad(() => api<{ articles: Article[]; hash: string; accepted: boolean; acceptedAt: string | null }>('/me/regulations'), [])
  const [busy, setBusy] = useState(false)
  const accept = async () => {
    setBusy(true)
    try { await post('/me/regulations/accept', { hash: d.data!.hash }); toast('شكراً — انسجلت موافقتك'); d.reload() } catch (e) { toast(errMsg(e), true); d.reload() } finally { setBusy(false) }
  }
  return (
    <>
      <PageHead title="📜 لائحة العمل" sub="اللائحة الرسمية للشركة. اقراها، وإذا تغيّر نصها يطلب منك توافق من جديد." />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : <>
        {d.data.accepted ? <div className="alert ok" style={{ marginBottom: 12 }}>وافقت على النص الحالي{d.data.acceptedAt && ' · ' + fmtDateTime(d.data.acceptedAt)}</div>
          : <div className="alert warn" style={{ marginBottom: 12 }}>{d.data.acceptedAt ? 'النص تغيّر بعد آخر موافقة إلك — اقراه ووافق من جديد.' : 'ما وافقت على اللائحة بعد — اقراها ووافق بآخر الصفحة.'}</div>}
        <Text arts={d.data.articles} />
        {!d.data.accepted && <div className="actions" style={{ marginTop: 14 }}><button className="btn primary lg block" disabled={busy} onClick={accept}>✓ قريت اللائحة وأوافق عليها</button></div>}
      </>}
    </>
  )
}

export function RegulationsAdmin() {
  const d = useLoad(() => api<{ articles: Article[]; hash: string }>('/regulations'), [])
  const sg = useLoad(() => api<{ list: { name: string; acceptedAt: string | null }[] }>('/regulations/signers'), [])
  const [editing, setEditing] = useState<{ a: Article; c?: Clause } | null>(null)
  const reload = () => { d.reload(); sg.reload() }
  const toggle = async (kind: 'article' | 'clause', id: string, active: boolean, label: string) => {
    const reason = await askInput((active ? 'تشغيل ' : 'إطفاء ') + label, 'السبب (الكل راح يوافقون من جديد)')
    if (!reason) return
    try { await post('/regulations/' + kind + '/' + id + '/active', { active, reason }); toast(active ? 'اشتغلت' : 'انطفت'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const signed = sg.data?.list.filter((x) => x.acceptedAt).length ?? 0
  return (
    <>
      <PageHead title="📜 لائحة العمل — الإدارة" sub="أي تعديل أو إطفاء يغيّر النص، والكل يطلب منهم موافقة جديدة. كل تعديل بسبب وبالسجل." />
      <ErrorBox error={d.error ?? sg.error} />
      {sg.data && <details className="card" style={{ margin: '0 0 12px' }}>
        <summary><b>وافق على النص الحالي: {signed} من {sg.data.list.length}</b></summary>
        <ul className="list-rows" style={{ marginTop: 8 }}>{sg.data.list.map((x) => <li key={x.name} className="spread"><span>{x.name}</span>{x.acceptedAt ? <span className="badge ok">✓ {fmtDateTime(x.acceptedAt)}</span> : <span className="badge warn">بعد</span>}</li>)}</ul>
      </details>}
      {!d.data ? !d.error && <Loading /> : <Text arts={d.data.articles} edit={(a, c) => c
        ? <span className="row" style={{ gap: 4 }}><button className="btn sm soft" onClick={() => setEditing({ a, c })}>✏️ تعديل</button><button className="btn ghost sm" onClick={() => toggle('clause', c.id, !c.active, 'ف' + c.no)}>{c.active ? 'إطفاء' : 'تشغيل'}</button></span>
        : <span className="row" style={{ gap: 4 }}><button className="btn ghost sm" onClick={() => setEditing({ a })}>+ فقرة</button><button className="btn ghost sm" onClick={() => toggle('article', String(a.no), !a.active, 'المادة ' + a.no)}>{a.active ? 'إطفاء المادة' : 'تشغيل المادة'}</button></span>} />}
      {editing && <ClauseForm a={editing.a} c={editing.c} onClose={() => setEditing(null)} onDone={() => { setEditing(null); reload() }} />}
    </>
  )
}

function ClauseForm({ a, c, onClose, onDone }: { a: Article; c?: Clause; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ title: c?.title ?? '', content: c?.content ?? '', reason: '' })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      if (c) await put('/regulations/clauses/' + c.id, { ...f, articleNo: a.no })
      else await post('/regulations/clauses', { ...f, articleNo: a.no })
      toast('انحفظ — الكل راح يوافقون من جديد')
      onDone()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  return (
    <Modal title={(c ? 'تعديل ف' + c.no : 'فقرة جديدة') + ' — المادة ' + a.no} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="العنوان"><input className="input" maxLength={120} value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <Field label="النص"><textarea className="input" rows={6} maxLength={3000} value={f.content} onChange={(e) => setF({ ...f, content: e.target.value })} /></Field>
        <Field label="سبب التعديل"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        <div className="actions"><button className="btn primary" disabled={f.title.trim().length < 2 || f.content.trim().length < 10 || f.reason.trim().length < 3}>حفظ</button></div>
      </form>
    </Modal>
  )
}
