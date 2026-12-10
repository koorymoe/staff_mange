import { useState } from 'react'
import { api, type MigrationManifest } from '../api'

// ═══ نقل البيانات للنظام الجديد — للمالك وحده (دازاي 12-06) ═══
//
// «تصدير اكسلات لكل البيانات… بدل ما اسوي باكاب». كل ملف CSV (UTF-8 ويا BOM
// حتى الإكسل يفتح العربي صح) يقابله ملف بالنظام الجديد، والحزمة ZIP بيها
// الكل + manifest.json + الصور. العقد: v2:docs/MIGRATION-CSV.md.
// المسارات بالباك إند 404 لأي أحد غير المالك، والرواتب ما تطلع إلا بطلبه.

const btn = 'rounded-xl border border-slate-200 px-3 py-1.5 text-sm font-bold text-[#0f2040] hover:bg-slate-50 disabled:opacity-50'

export default function MigrationExportCard() {
  const [salaries, setSalaries] = useState(true)
  const [binaries, setBinaries] = useState(true)
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [manifest, setManifest] = useState<MigrationManifest | null>(null)

  const run = async (key: string, fn: () => Promise<unknown>) => {
    setBusy(key)
    setError(null)
    try {
      await fn()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'تعذر التنزيل')
    } finally {
      setBusy(null)
    }
  }

  const loadCounts = () => run('counts', async () => setManifest(await api.getMigrationManifest(salaries)))
  const fmtBytes = (b: number) => (b >= 1024 * 1024 ? `${(b / 1024 / 1024).toFixed(1)} م.ب` : `${Math.max(1, Math.round(b / 1024))} ك.ب`)

  return (
    <div className="rounded-2xl bg-white p-5 shadow-[0_2px_12px_rgba(0,0,0,0.06)]">
      <h2 className="flex items-center gap-2 text-lg font-extrabold text-[#0f2040]">📦 نقل البيانات للنظام الجديد</h2>
      <p className="mt-1 text-sm text-slate-500">
        كل البيانات في ملفات CSV (تُفتح بالإكسل) — ملف لكل شيء: الموظفون، والحجوزات وتفاصيلها وتقاريرها، والزبائن، والمخزن، والسيارات…
        ترفعها في النظام الجديد من «📥 استيراد من النظام القديم» فيفحصها قبل أن يأخذ شيئاً.
        ولا تخرج كلمات السر والصلاحيات.
      </p>

      <div className="mt-3 flex flex-wrap items-center gap-4 text-sm text-slate-700">
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={salaries} onChange={(e) => { setSalaries(e.target.checked); setManifest(null) }} />
          🔒 مع الرواتب والتكاليف
        </label>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={binaries} onChange={(e) => setBinaries(e.target.checked)} />
          🖼️ مع الصور والعقود والإيصالات
        </label>
      </div>

      <div className="mt-3 flex flex-wrap gap-2">
        <button type="button" className={btn} disabled={busy !== null}
          onClick={() => run('zip', () => api.exportMigrationZip({ salaries, binaries }))}>
          {busy === 'zip' ? '⏳ جاري التصدير… (ممكن ياخذ دقايق)' : '⬇️ تصدير كل البيانات (ZIP)'}
        </button>
        <button type="button" className={btn} disabled={busy !== null} onClick={loadCounts}>
          {busy === 'counts' ? '⏳ جاري العد…' : '🔢 الملفات وأعدادها'}
        </button>
      </div>

      {error && <p className="mt-3 rounded-xl bg-red-50 p-3 text-sm text-red-700">{error}</p>}

      {manifest && (
        <div className="mt-4">
          <p className="text-xs text-slate-500">
            لقطة {manifest.cutover.as_of.slice(0, 16).replace('T', ' ')} · الحضور من {manifest.cutover.attendance_from} ·
            صور وملفات: {manifest.binaries.count}
            {!manifest.includes_salaries && ' · بلا رواتب'}
          </p>
          <div className="mt-2 overflow-x-auto">
            <table className="w-full text-right text-sm">
              <thead className="bg-slate-50 text-xs text-slate-500">
                <tr>
                  <th className="p-2">الملف</th>
                  <th className="p-2">الصفوف</th>
                  <th className="p-2">شغل مفتوح / أرشيف</th>
                  <th className="p-2">الحجم</th>
                  <th className="p-2" />
                </tr>
              </thead>
              <tbody>
                {manifest.files.map((f) => (
                  <tr key={f.name} className="border-t border-slate-100">
                    <td className="p-2">
                      <div className="font-bold text-[#0f2040]">{f.title}</div>
                      <div className="text-[11px] text-slate-400" dir="ltr">{f.name}</div>
                    </td>
                    <td className="p-2 text-slate-700">{f.rows.toLocaleString('en')}</td>
                    <td className="p-2 text-xs text-slate-500">{f.live != null ? `${f.live} / ${f.history ?? 0}` : '—'}</td>
                    <td className="p-2 text-xs text-slate-500">{f.bytes ? fmtBytes(f.bytes) : '—'}</td>
                    <td className="p-2">
                      <button type="button" className={btn} disabled={busy !== null}
                        onClick={() => run(f.name, () => api.exportMigrationFile(f.name))}>
                        {busy === f.name ? '⏳' : '⬇️ CSV'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
