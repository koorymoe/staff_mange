import { Badge, Empty, ErrorBox, Kpi, Loading, PageHead } from '../kit'
import { api, fmtDate, money, short, useLoad } from '../kitlib'

// ═══ 🛡 ما بعد التسليم (الموجة الثانية ٢٦) — قراءة فقط ═══
// المشاريع المسلَّمة بفترة ضمانها وعيوبها ومحتجزها، وضمانات المصنّع من ملفات التسليم بالأقرب انتهاءً.

type Proj = {
  id: string; code: string; name: string; clientName: string; kind: string; status: string; handoverDate: string; dlpEnd: string; dlpLeft: number
  openDefects: number; closedDefects: number; subsHeld: number; retentionPct: number; retentionAsked: boolean; docsMissing: number
}
type Warr = { projectId: string; projectName: string; code: string; title: string; source: string | null; serials: string | null; until: string; left: number }
type Data = {
  projects: Proj[]; warranties: Warr[]
  summary: { inDlp: number; endingSoon: number; ended: number; openDefects: number; subsHeld: number; warranties: number; warrantySoon: number }
}

function dlp(p: Proj) {
  if (p.dlpLeft < 0) return <><Badge tone="info">خلصت فترة الضمان</Badge><div className="hint">منذ {-p.dlpLeft} يوماً ({fmtDate(p.dlpEnd)})</div></>
  return <><Badge tone={p.dlpLeft <= 30 ? 'warn' : 'ok'}>باقٍ {p.dlpLeft} يوماً</Badge><div className="hint">حتى {fmtDate(p.dlpEnd)}</div></>
}

function todo(p: Proj): string[] {
  const out: string[] = []
  if (p.openDefects) out.push(p.openDefects + ' عيب ضمان مفتوح' + (p.dlpLeft >= 0 && p.dlpLeft <= 30 ? ' والفترة توشك أن تنتهي' : ''))
  if (p.docsMissing) out.push(p.docsMissing + ' من بنود ملف التسليم لم تصل الزبون')
  if (p.dlpLeft < 0 && p.subsHeld > 0) out.push('محتجز الباطن ' + money(p.subsHeld) + ' ينتظر قرار الإطلاق')
  if (p.dlpLeft < 0 && p.retentionPct > 0 && !p.retentionAsked) out.push('اطلب من الزبون إطلاق محتجزنا (' + p.retentionPct + '%)')
  if (p.dlpLeft < 0 && !p.openDefects) out.push('لا عيوب مفتوحة — يمكن إغلاق المشروع')
  return out
}

/** صفحة «ما بعد التسليم» لكل المشاريع المسلَّمة. */
export function AftercarePage({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<Data>('/pm/aftercare'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { projects, warranties, summary: s } = d.data
  return (
    <div className="edx stack">
      <PageHead title="ما بعد التسليم" sub="المشاريع المسلَّمة بفترة ضمانها وعيوبها ومحتجزها، وضمانات المصنّع من ملفات التسليم بالأقرب انتهاءً" />
      <div className="pm-kpis">
        <Kpi k="بفترة الضمان" v={s.inDlp} h={s.endingSoon ? s.endingSoon + ' تنتهي خلال 30 يوماً' : undefined} tone={s.endingSoon ? 'warn' : ''} />
        <Kpi k="خلصت ولم تُغلق" v={s.ended} />
        <Kpi k="عيوب ضمان مفتوحة" v={s.openDefects} tone={s.openDefects ? 'bad' : ''} />
        <Kpi k="محتجز الباطن غير المطلق" v={short(s.subsHeld)} />
        <Kpi k="ضمانات مصنّع سارية" v={s.warranties} h={s.warrantySoon ? s.warrantySoon + ' تنتهي خلال 60 يوماً' : undefined} tone={s.warrantySoon ? 'warn' : ''} />
      </div>
      {projects.length === 0 ? <Empty icon="🛡" title="لا توجد مشاريع مسلَّمة مفتوحة" reason="يظهر المشروع هنا من يوم تسليمه للزبون حتى إغلاقه." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>المشروع</th><th>التسليم</th><th>فترة الضمان</th><th>العيوب</th><th>المطلوب</th><th /></tr></thead>
            <tbody>{projects.map((p) => {
              const list = todo(p)
              return (
                <tr key={p.id}>
                  <td><b>{p.code}</b> {p.name}<div className="hint">{p.clientName}</div></td>
                  <td>{fmtDate(p.handoverDate)}</td>
                  <td>{dlp(p)}</td>
                  <td>{p.openDefects ? <Badge tone="danger">{p.openDefects} مفتوح</Badge> : <span className="hint">لا مفتوح</span>}{p.closedDefects > 0 && <div className="hint">{p.closedDefects} عولج</div>}</td>
                  <td>{list.length === 0 ? <span className="hint">—</span> : <ul style={{ margin: 0, paddingInlineStart: 16 }}>{list.map((x) => <li key={x} className="hint">{x}</li>)}</ul>}</td>
                  <td><button className="btn sm" onClick={() => onOpen(p.id)}>افتح</button></td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      <h3 style={{ margin: '8px 0 0' }}>ضمانات المصنّع</h3>
      {warranties.length === 0 ? <p className="hint">لا توجد ضمانات مصنّع مسجلة. تُسجَّل من تبويب «ملف التسليم» داخل المشروع.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الضمان</th><th>المشروع</th><th>الأرقام التسلسلية</th><th>ينتهي</th></tr></thead>
            <tbody>{warranties.map((w) => (
              <tr key={w.projectId + w.code} style={{ opacity: w.left < 0 ? 0.6 : 1 }}>
                <td><b>{w.code}</b> {w.title}{w.source && <div className="hint">من {w.source}</div>}</td>
                <td><button className="btn sm ghost" onClick={() => onOpen(w.projectId)}>{w.projectName}</button></td>
                <td className="hint" style={{ whiteSpace: 'pre-line' }}>{w.serials ?? '—'}</td>
                <td style={{ whiteSpace: 'nowrap' }}>{fmtDate(w.until)}<div><Badge tone={w.left < 0 ? '' : w.left <= 60 ? 'warn' : 'ok'}>{w.left < 0 ? 'انتهى' : 'باقٍ ' + w.left + ' يوماً'}</Badge></div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}
