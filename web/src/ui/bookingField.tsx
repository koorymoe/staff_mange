import { fmtDateTime } from './kit'

// قواعد الحجوزات ٤–٥: عرض المراحل والصور والتقرير (للمكتب وللفني).
export type StageRow = { round: number; stage: string; at: string; distance: number | null; origin: string | null; by: string }
export type FieldInfo = {
  round: number; next: string; minPhotos: number; stages: StageRow[]; photos: { id: string; round: number; takenAt: string }[]
  report: { outcome: string; stopReason: string | null; problems: string | null; extraRequests: string | null; siteCleaned: boolean; customerInformed: boolean; by: string; at: string } | null
}
export const STAGES = ['received', 'materials', 'departed', 'arrived', 'started', 'finished'] as const
export const STAGE_AR: Record<string, string> = { received: 'استلام', materials: 'المواد', departed: 'انطلاق', arrived: 'وصول', started: 'بدء', finished: 'إنجاز' }
export const ORIGIN_AR: Record<string, string> = { company: 'من الشركة', previous: 'من حجز سابق', outside: 'من خارج' }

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
          </li>
        ))}</ol>
      )}
      <div className="hint">صور «بعد الشغل» بالجولة: {round} من {f.minPhotos}</div>
      {f.photos.length > 0 && (
        <div className="row">{f.photos.map((p) => (
          <a key={p.id} href={photoBase + p.id} target="_blank" rel="noreferrer">
            <img src={photoBase + p.id} alt={'صورة ' + fmtDateTime(p.takenAt)} style={{ width: 88, height: 88, objectFit: 'cover', borderRadius: 8 }} loading="lazy" />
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
