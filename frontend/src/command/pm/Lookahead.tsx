import { Badge, Empty, ErrorBox, Loading, PageHead } from '../kit'
import { api, fmtDate, useLoad } from '../kitlib'

// ═══ 📅 خطة الأسابيع الثلاثة القادمة (الموجة الثانية ٢٧) — قراءة فقط ═══
// من الجدول الزمني: المتأخر، وما فات موعد بدايته، وما يعمل أو يبدأ خلال ثلاثة أسابيع، وما ينتظر مهمة سابقة.
// وتحتها المواعيد من الاجتماعات والمراسلات والرخص والموقع والاعتمادات في الفترة نفسها.

type Task = {
  projectId: string; projectName: string; code: string; name: string; plannedStart: string; plannedEnd: string; started: boolean; progress: number
  ownerName: string | null; predCode: string | null; predProgress: number | null; lateDays: number; startLate: number; weeks: [boolean, boolean, boolean]; blocked: boolean
}
type Due = { projectId: string; projectName: string; date: string; kind: string; label: string; owner: string | null; lateDays: number }
type Data = { from: string; to: string; weeks: [string, string, string]; tasks: Task[]; due: Due[] }

const KIND: Record<string, string> = { action: 'اجتماع', letter: 'مراسلة', permit: 'رخصة', site: 'الموقع', submittal: 'اعتماد' }

function state(t: Task) {
  if (t.lateDays > 0) return <Badge tone="danger">متأخرة {t.lateDays} يوماً</Badge>
  if (t.startLate > 0) return <Badge tone="warn">لم تبدأ، موعدها قبل {t.startLate} يوماً</Badge>
  if (t.blocked) return <Badge tone="warn">تنتظر {t.predCode} ({t.predProgress}%)</Badge>
  if (t.started) return <Badge tone="info">قيد التنفيذ</Badge>
  return <Badge>تبدأ {fmtDate(t.plannedStart)}</Badge>
}

function View({ d, withProject }: { d: Data; withProject?: boolean }) {
  const late = d.tasks.filter((t) => t.lateDays > 0).length
  const notStarted = d.tasks.filter((t) => t.startLate > 0).length
  const blocked = d.tasks.filter((t) => t.blocked).length
  return (
    <div className="stack">
      <p className="hint">
        من {fmtDate(d.from)} إلى {fmtDate(d.to)} · {d.tasks.length} مهمة
        {late ? ' · ' + late + ' متأخرة' : ''}{notStarted ? ' · ' + notStarted + ' لم تبدأ في موعدها' : ''}{blocked ? ' · ' + blocked + ' تنتظر مهمة سابقة' : ''}
      </p>
      {d.tasks.length === 0 ? <Empty icon="📅" title="لا مهام في الأسابيع الثلاثة القادمة" reason="تظهر هنا مهام الجدول الزمني غير المنجزة التي تعمل أو تبدأ خلال ثلاثة أسابيع، والمتأخرة منها." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr>
              {withProject && <th>المشروع</th>}<th>المهمة</th><th>المسؤول</th><th>المخطط</th><th>الإنجاز</th>
              {d.weeks.map((w, i) => <th key={w} style={{ textAlign: 'center' }}>الأسبوع {i + 1}<div className="hint">{fmtDate(w)}</div></th>)}
              <th>الحالة</th>
            </tr></thead>
            <tbody>{d.tasks.map((t) => (
              <tr key={t.projectId + t.code}>
                {withProject && <td>{t.projectName}</td>}
                <td><b>{t.code}</b> {t.name}</td>
                <td>{t.ownerName ?? <span className="hint">—</span>}</td>
                <td className="hint" style={{ whiteSpace: 'nowrap' }}>{fmtDate(t.plannedStart)}<div>{fmtDate(t.plannedEnd)}</div></td>
                <td>{t.progress}%</td>
                {t.weeks.map((on, i) => <td key={i} style={{ textAlign: 'center', fontSize: 18, color: on ? (t.lateDays > 0 ? '#e0245e' : '#22d3ee') : undefined }}>{on ? '●' : <span className="hint">·</span>}</td>)}
                <td>{state(t)}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      <h3 style={{ margin: '8px 0 0' }}>المواعيد في الفترة نفسها</h3>
      {d.due.length === 0 ? <p className="hint">لا مواعيد متأخرة أو مستحقة خلال الأسابيع الثلاثة.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الموعد</th>{withProject && <th>المشروع</th>}<th>البند</th><th>القسم</th><th>الجهة أو المسؤول</th></tr></thead>
            <tbody>{d.due.map((x, i) => (
              <tr key={i}>
                <td style={{ whiteSpace: 'nowrap' }}>{fmtDate(x.date)}{x.lateDays > 0 && <div><Badge tone="danger">فات {x.lateDays} يوماً</Badge></div>}</td>
                {withProject && <td>{x.projectName}</td>}
                <td>{x.label}</td>
                <td><span className="hint">{KIND[x.kind]}</span></td>
                <td>{x.owner ?? <span className="hint">—</span>}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}

/** تبويب «الأسابيع القادمة» بالمشروع. */
export function LookaheadSheet({ pid }: { pid: string }) {
  const d = useLoad(() => api<Data>('/pm/projects/' + pid + '/lookahead'), [pid])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  return <View d={d.data} />
}

/** صفحة «الأسابيع القادمة» لكل المشاريع الجارية. */
export function LookaheadPage() {
  const d = useLoad(() => api<Data>('/pm/lookahead'), [])
  return (
    <div className="edx stack">
      <PageHead title="الأسابيع الثلاثة القادمة" sub="كل المشاريع الجارية: المتأخر وما يبدأ أو يعمل خلال ثلاثة أسابيع، ومواعيد الاجتماعات والمراسلات والرخص والموقع" />
      {d.loading && !d.data ? <Loading /> : !d.data ? <ErrorBox error={d.error} /> : <View d={d.data} withProject />}
    </div>
  )
}
