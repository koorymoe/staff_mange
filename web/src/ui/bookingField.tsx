import { fmtDateTime } from './kit'

// قواعد الحجوزات ٤–٥: عرض المراحل والصور والتقرير (للمكتب وللفني).
export type StageRow = { round: number; stage: string; at: string; receivedAt?: string; lateUpload?: boolean; distance: number | null; origin: string | null; by: string }
export type FieldInfo = {
  round: number; next: string; minPhotos: number; stages: StageRow[]; photos: { id: string; round: number; takenAt: string; receivedAt?: string; lateUpload?: boolean }[]
  report: { outcome: string; stopReason: string | null; problems: string | null; extraRequests: string | null; siteCleaned: boolean; customerInformed: boolean; by: string; at: string } | null
  timeline?: { arriveLateMin: number | null; travelMin: number | null; workMin: number | null; overrunMin: number | null; totalMin: number | null }
}

// ٤.٥ التأخيرات من المراحل — عرض بس بلا غرامة، والما ينطبق ما يطلع (مو صفر)
const mins = (m: number) => (Math.abs(m) >= 60 ? Math.floor(Math.abs(m) / 60) + ' س ' + (Math.abs(m) % 60 ? (Math.abs(m) % 60) + ' د' : '') : Math.abs(m) + ' د').trim()
function Timeline({ t }: { t: NonNullable<FieldInfo['timeline']> }) {
  const parts: [string, string, boolean][] = []
  if (t.arriveLateMin != null) parts.push(['الوصول', t.arriveLateMin > 0 ? 'متأخر ' + mins(t.arriveLateMin) : t.arriveLateMin < 0 ? 'قبل الموعد بـ' + mins(t.arriveLateMin) : 'بالموعد', t.arriveLateMin > 30])
  if (t.travelMin != null) parts.push(['الطريق', mins(t.travelMin), false])
  if (t.workMin != null) parts.push(['الشغل', mins(t.workMin) + (t.overrunMin != null && t.overrunMin > 0 ? ' (+' + mins(t.overrunMin) + ' عن المخطط)' : ''), (t.overrunMin ?? 0) > 30])
  if (t.totalMin != null) parts.push(['من الاستلام للإنجاز', mins(t.totalMin), false])
  if (!parts.length) return null
  return <div className="row" style={{ flexWrap: 'wrap', gap: 6 }}>{parts.map(([k, v, warn]) => <span key={k} className={'badge' + (warn ? ' warn' : '')}>{k}: {v}</span>)}</div>
}
export const STAGES = ['received', 'materials', 'departed', 'arrived', 'started', 'finished'] as const
export const STAGE_AR: Record<string, string> = { received: 'استلام', materials: 'المواد', departed: 'انطلاق', arrived: 'وصول', started: 'بدء', finished: 'إنجاز' }
export const ORIGIN_AR: Record<string, string> = { company: 'من الشركة', previous: 'من حجز سابق', outside: 'من خارج' }

// مراجعة الهجوم L38: الضغطة/الصورة وصلت للسيرفر بعد وقتها بهواية (بلا نت أو وقت مرجوع لورا) — تبين ويا وقت وصولها
function Late({ at, short }: { at?: string; short?: boolean }) {
  return <span className="badge warn" title={at ? 'وصلت ' + fmtDateTime(at) : ''}>رفع متأخر{at && !short ? ' · وصلت ' + fmtDateTime(at) : ''}</span>
}

export function FieldView({ f, photoBase }: { f: FieldInfo; photoBase: string }) {
  const round = f.photos.filter((p) => p.round === f.round).length
  return (
    <div className="stack">
      {f.round > 1 && <div className="badge warn">الجولة {f.round} (بعد إعادة فتح)</div>}
      {f.stages.length === 0 ? <div className="hint">ماكو مراحل بعد</div> : (
        <ol className="stack">{f.stages.map((s, i) => (
          <li key={i}>
            <b>{STAGE_AR[s.stage]}</b>{f.round > 1 && <span className="hint"> (ج{s.round})</span>} — {fmtDateTime(s.at)}
            {s.origin && <> · {ORIGIN_AR[s.origin]}</>}
            {s.distance != null && <> · {s.distance < 1000 ? s.distance + ' م' : (s.distance / 1000).toFixed(1) + ' كم'} عن الزبون</>}
            <span className="hint"> ({s.by})</span>
            {s.lateUpload && <> <Late at={s.receivedAt} /></>}
          </li>
        ))}</ol>
      )}
      {f.timeline && <Timeline t={f.timeline} />}
      <div className="hint">صور «بعد الشغل» بالجولة: {round} من {f.minPhotos}</div>
      {f.photos.length > 0 && (
        <div className="row">{f.photos.map((p) => (
          <a key={p.id} href={photoBase + p.id} target="_blank" rel="noreferrer" className="stack" style={{ gap: 2 }}>
            <img src={photoBase + p.id} alt={'صورة ' + fmtDateTime(p.takenAt)} style={{ width: 88, height: 88, objectFit: 'cover', borderRadius: 8 }} loading="lazy" />
            {p.lateUpload && <Late at={p.receivedAt} short />}
          </a>
        ))}</div>
      )}
      {f.report && (
        <div className="card" style={{ margin: 0 }}>
          <b>تقرير العمل:</b> {f.report.outcome === 'complete' ? 'مكتمل' : 'متوقف — ' + f.report.stopReason}
          {f.report.problems && <div>المشاكل: {f.report.problems}</div>}
          {f.report.extraRequests && <div>طلبات إضافية: {f.report.extraRequests}</div>}
          <div className="hint">{f.report.siteCleaned ? '✓ نظّفنا المكان' : '✗ ما نظّفنا المكان'} · {f.report.customerInformed ? '✓ عرّفنا الزبون' : '✗ ما عرّفنا الزبون'} · {f.report.by}</div>
        </div>
      )}
    </div>
  )
}
