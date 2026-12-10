import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead } from '../ui/kit'

type Run = {
  id: number; startedAt: string; finishedAt: string; ok: boolean; fileName: string | null; sizeBytes: number; tableCount: number
  encrypted: boolean; offsite: boolean; offsiteTarget: string | null; hasFiles: boolean; keptCount: number
  verified: boolean; verifyNote: string | null; warnings: string | null; error: string | null
}
type Overview = { lastOk: Run | null; last: Run | null; ok7: number; failed7: number; ageHours: number | null; stale: boolean; runs: Run[]; neverRuns: boolean }

const size = (b: number) => b >= 1 << 30 ? `${(b / (1 << 30)).toFixed(2)} GB` : b >= 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : `${Math.round(b / 1024)} KB`
const when = (s: string) => new Date(s).toLocaleString('ar-IQ', { dateStyle: 'medium', timeStyle: 'short' })
const yes = (v: boolean | undefined, ok: string, no: string) => v ? <b className="bk-ok">✅ {ok}</b> : <b className="bk-bad">⚠️ {no}</b>

// «النسخ الاحتياطية» القديمة (OwnerBackups، نقل 12-10) — للمالك وحده.
// السكربت scripts/backup/backup.sh على السيرفر يكتب صف لكل تشغيل؛ الصفحة تقرا بس.
export default function Backups() {
  const d = useLoad(() => api<Overview>('/owner/backups'), [])
  if (d.error) return <><PageHead title="النسخ الاحتياطية" /><ErrorBox error={d.error} /></>
  if (!d.data) return <Loading />
  const o = d.data, l = o.lastOk
  return (
    <>
      <PageHead title="النسخ الاحتياطية" sub="نسخة يومية من القاعدة والملفات. هنا تشوف آخر نسخة نجحت، ووين محفوظة، وهل تنقرا." />
      {o.neverRuns ? <Empty icon="🗄️" title="ماكو ولا نسخة مسجّلة" reason="السكربت ما اشتغل على السيرفر بعد. يتفعّل يوم النشر بسطر cron واحد (scripts/backup/backup.sh)." /> : <>
        {o.stale && <div className="bk-alert">🚨 ماكو نسخة ناجحة بآخر ٢٦ ساعة{o.last && !o.last.ok && o.last.error ? ` — آخر خطأ: ${o.last.error}` : ''}</div>}
        <div className="ps-grid">
          <div className={`ps-card ${o.stale ? 'warn' : 'ok'}`}><span>🕒 آخر نسخة ناجحة</span><b>{l ? when(l.finishedAt) : '—'}</b><small>{o.ageHours != null ? `قبل ${o.ageHours} ساعة` : ''}</small></div>
          <div className="ps-card ok"><span>✅ نجحت بآخر ٧ أيام</span><b>{o.ok7}</b></div>
          <div className={`ps-card ${o.failed7 ? 'warn' : ''}`}><span>❌ فشلت بآخر ٧ أيام</span><b>{o.failed7}</b></div>
          <div className="ps-card blue"><span>📦 حجم آخر نسخة</span><b>{l ? size(l.sizeBytes) : '—'}</b><small>{l ? `${l.tableCount} جدول · محفوظة ${l.keptCount} نسخة` : ''}</small></div>
        </div>
        {l && <div className="card bk-checks">
          <div><span>🔐 مشفّرة</span>{yes(l.encrypted, 'نعم', 'لا — حط BACKUP_PASSPHRASE')}</div>
          <div><span>☁️ خارج السيرفر</span>{yes(l.offsite, l.offsiteTarget ?? 'نعم', 'لا — بس على نفس السيرفر')}</div>
          <div><span>🖼️ الملفات والصور</span>{yes(l.hasFiles, 'محفوظة', 'ما انحفظت')}</div>
          <div><span>🧪 تجربة القراءة</span>{yes(l.verified, l.verifyNote ?? 'تنقرا', 'ما انجرّبت')}</div>
          {l.warnings && <p className="bk-warn">⚠️ {l.warnings}</p>}
        </div>}
        <h3 className="bk-h">سجل التشغيل</h3>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الوقت</th><th>النتيجة</th><th>الملف</th><th>الحجم</th><th>مشفّرة</th><th>برّا</th><th>ملاحظة</th></tr></thead>
          <tbody>{o.runs.map((r) => <tr key={r.id}>
            <td>{when(r.startedAt)}</td>
            <td>{r.ok ? '✅ نجحت' : '❌ فشلت'}</td>
            <td dir="ltr">{r.fileName ?? '—'}</td>
            <td>{r.ok ? size(r.sizeBytes) : '—'}</td>
            <td>{r.encrypted ? '🔐' : '—'}</td>
            <td>{r.offsite ? '☁️' : '—'}</td>
            <td className="bk-note">{r.error ?? r.warnings ?? ''}</td>
          </tr>)}</tbody>
        </table></div>
      </>}
    </>
  )
}
