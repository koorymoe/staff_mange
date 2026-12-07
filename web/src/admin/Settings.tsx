import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead } from '../ui/kit'
import { AddButton, EditButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type List = { kind: string; app: string; label: string }
type Item = { id: string; code: string; nameAr: string; sortOrder: number; active: boolean; reason?: string | null }

// القوائم المرجعية: كل قائمة يسجلها تطبيقها بالكود. الرمز ثابت، والاسم والترتيب يتعدلون، وماكو حذف (إيقاف بسبب).
export default function Settings() {
  const lists = useLoad(() => api<List[]>('/settings/lists'), [])
  const [kind, setKind] = useState('')
  const items = useLoad(() => (kind ? api<Item[]>('/settings/manage/' + kind) : Promise.resolve([] as Item[])), [kind])
  const [f, setF] = useState({ code: '', nameAr: '', sortOrder: 0 })
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      items.reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    if (await run(post('/settings/manage/' + kind, f), 'انضاف')) setF({ code: '', nameAr: '', sortOrder: 0 })
  }
  const rename = async (it: Item) => {
    const name = await askInput('تعديل الاسم', 'الاسم الجديد', 2)
    if (name) run(put('/settings/manage/' + kind + '/' + it.id, { nameAr: name, sortOrder: it.sortOrder }), 'انعدل')
  }
  const toggle = async (it: Item) => {
    if (it.active) {
      const reason = await askInput('إيقاف «' + it.nameAr + '»', 'سبب الإيقاف')
      if (reason) run(post('/settings/manage/' + kind + '/' + it.id + '/active', { active: false, reason }), 'انوقف')
    } else run(post('/settings/manage/' + kind + '/' + it.id + '/active', { active: true }), 'رجع فعال')
  }
  return (
    <>
      <PageHead title="القوائم المرجعية" sub="الاختيارات الثابتة اللي تستعملها التطبيقات. الرمز ما يتغير، والموقوف يبقى بالسجلات القديمة." />
      <ErrorBox error={lists.error} />
      <div className="filters">
        <Field label="القائمة">
          <select className="input" value={kind} onChange={(e) => setKind(e.target.value)}>
            <option value="">— اختار —</option>
            {(lists.data ?? []).map((l) => <option key={l.kind} value={l.kind}>{l.label} ({l.app})</option>)}
          </select>
        </Field>
      </div>
      {lists.data && lists.data.length === 0 && <Empty icon="📋" title="ماكو قوائم بعد" reason="كل قائمة تنضاف ويا تطبيقها." />}
      {!kind && lists.data && lists.data.length > 0 && <Empty icon="📋" title="اختار قائمة" reason="اختار القائمة من فوگ حتى تشوف عناصرها وتضيف أو توقف." />}
      {kind && (
        <>
          <form className="card grid2 mb-4" onSubmit={add}>
            <Field label="الرمز (ثابت)" hint="إنكليزي صغير وأرقام و_"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
            <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
            <Field label="الترتيب"><input className="input" type="number" min={0} max={10000} value={f.sortOrder} onChange={(e) => setF({ ...f, sortOrder: Number(e.target.value) })} /></Field>
            <div className="actions"><AddButton type="submit" disabled={!f.code || !f.nameAr} /></div>
          </form>
          <ErrorBox error={items.error} />
          {!items.data ? <Loading /> : items.data.length === 0 ? <Empty title="القائمة فاضية" reason="ضيف أول عنصر من النموذج فوگ." /> : (
            <div className="table-wrap">
              <table className="table">
                <thead><tr><th>الاسم</th><th>الرمز</th><th>الترتيب</th><th>الحالة</th><th /></tr></thead>
                <tbody>{items.data.map((it) => (
                  <tr key={it.id} className={it.active ? '' : 'inactive'}>
                    <td>{it.nameAr}</td>
                    <td><code>{it.code}</code></td>
                    <td>{it.sortOrder}</td>
                    <td>{it.active ? <Badge tone="ok">فعال</Badge> : <Badge tone="danger" title={it.reason ?? ''}>موقوف</Badge>}</td>
                    <td><div className="row">
                      <EditButton onClick={() => rename(it)} />
                      <button className={it.active ? 'btn del' : 'btn sm soft'} onClick={() => toggle(it)}>{it.active ? '⏹ إيقاف' : '▶ إرجاع'}</button>
                    </div></td>
                  </tr>
                ))}</tbody>
              </table>
            </div>
          )}
        </>
      )}
    </>
  )
}
