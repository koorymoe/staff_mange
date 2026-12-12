import { Badge, Empty, ErrorBox, Loading, PageHead } from '../kit'
import { api, fmtDate, useLoad } from '../kitlib'
import type { Detail } from './types'
import type { TabKey } from './Workspace'

// ═══ 🏁 جاهزية التسليم (الموجة الثانية ٣٥) — قراءة فقط ═══
// تجمع من كل سجلات المشروع ما بقي قبل التسليم. «يمنع التسليم» = نفس شرط الخادم عند التسليم.

type Check = { key: string; label: string; tab: TabKey; level: 'block' | 'warn'; count: number; ok: boolean; done: string; hint?: string }
type Readiness = { projectId: string; checks: Check[]; ready: number; total: number; blocking: number; handoverDate: string | null }
type Row = { projectId: string; code: string; name: string; kind: string; status: string; endDate: string | null; daysLeft: number | null; ready: number; total: number; blocking: number; open: Check[] }
type Board = { projects: Row[]; today: string }

function Meter({ ready, total, blocking }: { ready: number; total: number; blocking: number }) {
  const pct = total ? Math.round((ready / total) * 100) : 0
  return (
    <div style={{ minWidth: 160 }}>
      <div className="spread"><b>{pct}%</b><span className="hint">{ready} من {total} جاهز</span></div>
      <div style={{ height: 6, borderRadius: 4, background: 'var(--cmd-surface)', overflow: 'hidden', marginTop: 4 }}>
        <div style={{ width: pct + '%', height: '100%', background: blocking ? 'var(--cmd-crimson)' : 'var(--cmd-cyan)' }} />
      </div>
    </div>
  )
}

/** تبويب «جاهزية التسليم» داخل المشروع: كل بند ينقل لتبويبه. */
export function ReadinessSheet({ x, onTab }: { x: Detail; onTab: (t: TabKey) => void }) {
  const d = useLoad(() => api<Readiness>('/pm/projects/' + x.project.id + '/readiness'), [x.project.id])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const r = d.data
  const open = r.checks.filter((c) => !c.ok)
  const ok = r.checks.filter((c) => c.ok)
  return (
    <div className="stack">
      <div className="card spread">
        <div>
          <b>{r.handoverDate ? 'سُلّم المشروع في ' + fmtDate(r.handoverDate) : r.blocking ? 'لا يمكن التسليم الآن' : open.length ? 'جاهز للتسليم مع ملاحظات' : 'جاهز للتسليم'}</b>
          <div className="hint">{r.blocking ? r.blocking + ' بند يمنع التسليم' : 'لا موانع للتسليم'}{open.length ? ' · ' + open.length + ' بند باقٍ' : ''}</div>
        </div>
        <Meter ready={r.ready} total={r.total} blocking={r.blocking} />
      </div>
      {open.length > 0 && (
        <div className="stack" style={{ gap: 6 }}>{open.map((c) => (
          <button key={c.key} className="card spread" style={{ textAlign: 'start', cursor: 'pointer' }} onClick={() => onTab(c.tab)}>
            <span>
              <Badge tone={c.level === 'block' ? 'danger' : 'warn'}>{c.level === 'block' ? 'يمنع التسليم' : 'باقٍ'}</Badge> <b>{c.label}</b>
              {c.hint && <span className="hint"> · {c.hint}</span>}
            </span>
            <span className="row" style={{ gap: 8 }}><b>{c.count}</b><span className="hint">افتح ←</span></span>
          </button>
        ))}</div>
      )}
      {ok.length > 0 && (
        <div className="card">
          <b>جاهز</b>
          <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginTop: 8 }}>{ok.map((c) => <Badge key={c.key} tone="ok">✓ {c.done}</Badge>)}</div>
        </div>
      )}
    </div>
  )
}

/** صفحة «جاهزية التسليم» لكل المشاريع القائمة. */
export function ReadinessPage({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<Board>('/pm/readiness'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const rows = d.data.projects
  return (
    <div className="edx stack">
      <PageHead title="جاهزية التسليم" sub="المشاريع القائمة التي لم تُسلَّم بعد، الأقرب موعداً أولاً: ما الذي بقي في كل مشروع قبل تسليمه للزبون" />
      {rows.length === 0 ? <Empty icon="🏁" title="لا مشاريع قائمة بانتظار التسليم" /> : (
        <div className="stack">{rows.map((p) => (
          <div key={p.projectId} className="card" style={{ cursor: 'pointer', borderInlineStart: p.blocking ? '3px solid var(--cmd-crimson)' : undefined }} onClick={() => onOpen(p.projectId)}>
            <div className="spread" style={{ alignItems: 'flex-start' }}>
              <div>
                <b>{p.name}</b> <span className="hint">{p.code}</span>{' '}
                {p.blocking > 0 && <Badge tone="danger">{p.blocking} يمنع التسليم</Badge>}
                <div className="hint">
                  {p.endDate ? 'موعد الانتهاء ' + fmtDate(p.endDate) : 'بلا موعد انتهاء'}
                  {p.daysLeft != null && (p.daysLeft < 0 ? ' · متأخر ' + -p.daysLeft + ' يوماً' : ' · بعد ' + p.daysLeft + ' يوماً')}
                </div>
              </div>
              <Meter ready={p.ready} total={p.total} blocking={p.blocking} />
            </div>
            {p.open.length > 0 && (
              <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginTop: 8 }}>{p.open.map((c) => (
                <Badge key={c.key} tone={c.level === 'block' ? 'danger' : 'warn'}>{c.label}{c.count > 1 || c.level === 'block' ? ': ' + c.count : ''}</Badge>
              ))}</div>
            )}
          </div>
        ))}</div>
      )}
    </div>
  )
}
