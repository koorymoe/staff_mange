import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { PAGES } from '../lib/pages'
import { Badge, Empty, ErrorBox, Loading, PageHead, Stat } from '../ui/kit'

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
        <div className="stats">
          <Stat tone="blue" icon="🧩" label="التطبيقات" value={totals.apps} />
          <Stat tone="slate" icon="🗄️" label="الجداول" value={totals.tables} />
          <Stat tone="violet" icon="🔐" label="الصلاحيات" value={totals.actions} />
          <Stat tone="green" icon="📄" label="الصفحات" value={totals.pages} />
        </div>
        <div className="filters">
          <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 مثلاً: سلفة، تقييم، مخزن" value={q} onChange={(e) => setQ(e.target.value)} /></label>
        </div>
        {Object.keys(groups).length === 0 && <Empty icon="🔍" title="ماكو تطبيق يطابق البحث" reason="جرّب كلمة ثانية أو امسح البحث." />}
        {Object.entries(groups).map(([g, apps]) => (
          <div key={g} className="stack mb-3">
            <h2>{g}</h2>
            {apps.map((a) => (
              <div key={a.app} className="card">
                <div className="spread" onClick={() => setOpen(open === a.app ? null : a.app)} style={{ cursor: 'pointer' }}>
                  <span><b>{a.name}</b> <code className="hint">{a.app}</code> <Badge tone={a.status === 'ready' ? 'ok' : 'warn'}>{a.status === 'ready' ? 'جاهز' : 'ينبني'}</Badge>
                    <div className="hint">{a.what}</div></span>
                  <span className="hint">{a.tables.length} جدول · {a.actions.length} صلاحية · {pagesOf(a).length} صفحة</span>
                </div>
                {a.later && <div className="hint">⏸️ بعدين: {a.later}</div>}
                {open === a.app && <div className="stack mt-2">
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
