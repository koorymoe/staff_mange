import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { PAGES } from '../lib/pages'
import { ErrorBox, Loading, PageHead } from '../ui/kit'

type Action = { code: string; label: string; kind: string }
type App = { app: string; name: string; group: string; status: string; what: string; rules: string; later: string; tables: string[]; actions: Action[]; migrations: number }

const KIND: Record<string, [string, string]> = {
  owner: ['المالك بس', 'danger'], self: ['سجلاته هو', 'ok'], global: ['عام بالشركة', ''], company: ['الشركة كلها', ''],
  unit: ['بوحداته', 'warn'], public: ['عام', ''], login: ['أي داخل', ''], direct: ['منحة مباشرة', ''],
}

// «خريطة النظام» (PLAN ز١) — للمالك: كل تطبيق وشنو بيه، من الكود نفسه.
export default function SystemMap() {
  const d = useLoad(() => api<{ list: App[] }>('/system/map'), [])
  const [open, setOpen] = useState<string | null>(null)
  const [q, setQ] = useState('')
  const list = d.data?.list ?? []
  const groups: Record<string, App[]> = {}
  list.filter((a) => !q || (a.name + a.what + a.actions.map((x) => x.label).join(' ')).includes(q)).forEach((a) => { (groups[a.group] ??= []).push(a) })
  const pagesOf = (a: App) => PAGES.filter((p) => p.action.split('.')[0] === a.app)
  const totals = { apps: list.length, tables: list.reduce((t, a) => t + a.tables.length, 0), actions: list.reduce((t, a) => t + a.actions.length, 0), pages: PAGES.length }
  return (
    <>
      <PageHead title="خريطة النظام" sub="كل اللي انبنى بالنظام الجديد — من الكود نفسه، فما تتأخر عن الواقع. اضغط على أي تطبيق تطلع تفاصيله." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <>
        <div className="grid2" style={{ marginBottom: 8 }}>
          {[['التطبيقات', totals.apps], ['الجداول', totals.tables], ['الصلاحيات', totals.actions], ['الصفحات', totals.pages]].map(([k, v]) => (
            <div key={k} className="card"><div className="hint">{k}</div><div style={{ fontSize: 22, fontWeight: 700 }}>{v}</div></div>
          ))}
        </div>
        <input className="input" placeholder="ابحث (مثلاً: سلفة، تقييم، مخزن)" value={q} onChange={(e) => setQ(e.target.value)} aria-label="بحث" style={{ marginBottom: 8 }} />
        {Object.entries(groups).map(([g, apps]) => (
          <div key={g} className="stack" style={{ marginBottom: 12 }}>
            <h2>{g}</h2>
            {apps.map((a) => (
              <div key={a.app} className="card">
                <div className="spread" onClick={() => setOpen(open === a.app ? null : a.app)} style={{ cursor: 'pointer' }}>
                  <span><b>{a.name}</b> <code className="hint">{a.app}</code> <span className={'badge ' + (a.status === 'ready' ? 'ok' : 'warn')}>{a.status === 'ready' ? 'جاهز' : 'ينبني'}</span>
                    <div className="hint">{a.what}</div></span>
                  <span className="hint">{a.tables.length} جدول · {a.actions.length} صلاحية · {pagesOf(a).length} صفحة</span>
                </div>
                {a.later && <div className="hint">⏸️ بعدين: {a.later}</div>}
                {open === a.app && <div className="stack" style={{ marginTop: 8 }}>
                  {a.rules && <div>📜 القواعد: <code>docs/rules/{a.rules}</code></div>}
                  {pagesOf(a).length > 0 && <div><b>الصفحات</b><ul>{pagesOf(a).map((p) => <li key={p.path}>{p.icon} <a href={p.path}>{p.label}</a> <code className="hint">{p.path}</code></li>)}</ul></div>}
                  <div><b>الصلاحيات</b><ul>{a.actions.map((x) => <li key={x.code}><code>{x.code}</code> <span className={'badge ' + KIND[x.kind]?.[1]}>{KIND[x.kind]?.[0] ?? x.kind}</span> — {x.label}</li>)}</ul></div>
                  <details><summary className="hint">الجداول ({a.tables.length}) · {a.migrations} ترحيل</summary><div className="hint" dir="ltr">{a.tables.join(' · ')}</div></details>
                </div>}
              </div>
            ))}
          </div>
        ))}
      </>}
    </>
  )
}
