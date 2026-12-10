import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, complaintTypeLabels, type Complaint, type QualityIssue, type Employee } from '../api'
import { useSaveGuard } from '../useSaveGuard'
import SaveError from '../components/SaveError'
import { loadFailed } from '../netErrors'

const STATUS_LABELS: Record<string, string> = {
  OPEN: 'مفتوحة',
  IN_PROGRESS: 'قيد المعالجة',
  RESOLVED: 'تم الحل',
}
const STATUS_COLORS: Record<string, string> = {
  OPEN: 'bg-red-100 text-red-700',
  IN_PROGRESS: 'bg-amber-100 text-amber-700',
  RESOLVED: 'bg-emerald-100 text-emerald-700',
}

export default function QualityPage() {
  // كل حفظ بهاي الشاشة يمر من هنا — الفشل ينعرض بدل ما ينبلع
  const guard = useSaveGuard()
  const [issues, setIssues] = useState<QualityIssue[]>([])
  const [employees, setEmployees] = useState<Employee[]>([])
  const [filter, setFilter] = useState<'ALL' | 'EXECUTION' | 'OVERSIGHT'>('ALL')

  const [category, setCategory] = useState<'EXECUTION' | 'OVERSIGHT'>('EXECUTION')
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [responsible, setResponsible] = useState('')

  // (ع) 10-19: «هنا الجودة للمالك والمدير المفروض تضهر الشكاوي والمشاكل…
  // شو فارغة تطلعلي بس اضيف شكوى». شكاوى الزبائن المفتوحة فوق، والإضافة تنطوي.
  const [complaints, setComplaints] = useState<Complaint[] | null>(null)
  const [showForm, setShowForm] = useState(false)
  useEffect(() => {
    let alive = true
    api.getComplaints({ open: true }).then((r) => { if (alive) setComplaints(r) }).catch(() => { if (alive) setComplaints(null) })
    return () => { alive = false }
  }, [])
  const openComplaints = (complaints ?? []).filter((c) => c.status === 'NEW' || c.status === 'IN_PROGRESS')

  const load = () => api.getQualityIssues(filter === 'ALL' ? undefined : filter).then(setIssues).catch(loadFailed)

  // `load` is redefined every render (not memoized) and already reflects `filter`
  // via closure; adding `load` itself as a dep would re-run this effect every render.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { load() }, [filter])
  useEffect(() => { api.getEmployees().then(setEmployees).catch(loadFailed) }, [])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!title.trim()) return
    if (!(await guard.run('تسجيل البلاغ', () => api.createQualityIssue({ category, title, description: description || undefined, responsibleEmployeeId: responsible || undefined })))) return
    setTitle(''); setDescription(''); setResponsible('')
    load()
  }

  const handleStatus = async (id: string, status: 'IN_PROGRESS' | 'RESOLVED') => {
    if (!(await guard.run('تحديث حالة البلاغ', () => api.updateQualityIssue(id, { status })))) return
    load()
  }

  return (
    <>
      <SaveError message={guard.error} onClose={guard.clear} />
    <div dir="rtl" className="space-y-6">
      <div>
        <h2 className="text-2xl font-bold text-brand-900">📝 مراجعة تقارير العمل</h2>
        <p className="mt-1 text-slate-500">مشاكل التنفيذ الميدانية، ومشاكل الرقابة الإدارية/القيادية والمسؤولين عنها</p>
      </div>

      {complaints && (
        <section className="rounded-xl border border-white bg-white p-5 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-extrabold text-brand-900">🎧 شكاوى الزبائن المفتوحة <span className="rounded-full bg-red-100 px-2 py-0.5 text-xs text-red-700">{openComplaints.length}</span></h3>
            <Link to="/complaints" className="rounded-lg bg-[#0f2040] px-3 py-1.5 text-xs font-bold text-white hover:brightness-110">افتح متابعة الشكاوى وعالجها ←</Link>
          </div>
          {openComplaints.length === 0 ? (
            <p className="text-sm text-emerald-700">لا توجد شكوى مفتوحة ✓</p>
          ) : (
            <div className="divide-y divide-slate-100">
              {openComplaints.slice(0, 10).map((c) => (
                <div key={c.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                  <div>
                    <b className="text-slate-800">{c.isVip ? '👑 ' : ''}{c.customer?.name ?? '—'}</b>
                    <span className="mr-2 text-xs text-slate-500">{complaintTypeLabels[c.type] ?? c.type}</span>
                    <p className="text-xs text-slate-500 line-clamp-1">{c.description}</p>
                  </div>
                  <div className="flex items-center gap-2 text-xs">
                    <span className="text-slate-500">{c.assignedToEmployee?.name ?? 'بلا مسؤول'}</span>
                    <span className={`rounded-full px-2 py-0.5 font-bold ${c.status === 'NEW' ? 'bg-red-100 text-red-700' : 'bg-amber-100 text-amber-700'}`}>{c.status === 'NEW' ? 'جديدة' : 'قيد المعالجة'}</span>
                    {!c.contactedAt && ((c.noAnswerCount ?? 0) > 0
                      ? <span className="rounded-full bg-amber-50 text-amber-800 ring-1 ring-amber-200 px-2 py-0.5 font-bold">📵 ما رد {c.noAnswerCount}/٣</span>
                      : <span className="rounded-full bg-slate-100 px-2 py-0.5 font-bold text-slate-600">ما تواصلنا</span>)}
                  </div>
                </div>
              ))}
              {openComplaints.length > 10 && <p className="pt-2 text-xs text-slate-500">و{openComplaints.length - 10} ثانية — بمتابعة الشكاوى.</p>}
            </div>
          )}
        </section>
      )}

      <div className="flex items-center justify-between">
        <h3 className="font-extrabold text-brand-900">🛠️ مشاكل الجودة الداخلية</h3>
        <button type="button" onClick={() => setShowForm((v) => !v)} className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-bold text-slate-700 hover:bg-slate-50">{showForm ? 'إخفاء' : '+ سجّل مشكلة'}</button>
      </div>

      {showForm && <form onSubmit={handleSubmit} className="grid grid-cols-1 gap-3 rounded-xl border border-white bg-white p-6 shadow-[0_4px_20px_rgba(15,32,64,0.06)] sm:grid-cols-2">
        <select value={category} onChange={(e) => setCategory(e.target.value as typeof category)} className="rounded-lg border border-slate-300 px-3 py-2">
          <option value="EXECUTION">مشكلة تنفيذية (ميدانية)</option>
          <option value="OVERSIGHT">مشكلة رقابية (إدارية/قيادية)</option>
        </select>
        <select value={responsible} onChange={(e) => setResponsible(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2">
          <option value="">-- المسؤول (اختياري) --</option>
          {employees.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
        </select>
        <input required placeholder="عنوان المشكلة" value={title} onChange={(e) => setTitle(e.target.value)} className="rounded-lg border border-slate-300 px-3 py-2 sm:col-span-2" />
        <textarea placeholder="تفاصيل إضافية (اختياري)" value={description} onChange={(e) => setDescription(e.target.value)} rows={2} className="rounded-lg border border-slate-300 px-3 py-2 sm:col-span-2" />
        <button type="submit" disabled={guard.busy} className="disabled:opacity-50 sm:col-span-2 rounded-lg bg-gradient-to-l from-brand-500 to-brand-800 px-5 py-2 font-medium text-white shadow-md">تسجيل المشكلة</button>
      </form>}

      <div className="flex gap-2">
        {([
          { key: 'ALL', label: 'الكل' },
          { key: 'EXECUTION', label: 'تنفيذية' },
          { key: 'OVERSIGHT', label: 'رقابية' },
        ] as const).map((t) => (
          <button
            key={t.key}
            onClick={() => setFilter(t.key)}
            className={`rounded-lg px-4 py-2 text-sm font-bold transition-colors ${filter === t.key ? 'bg-[#0f2040] text-white' : 'bg-white text-slate-600 border border-slate-200 hover:bg-slate-50'}`}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="space-y-3">
        {issues.map((issue) => (
          <div key={issue.id} className="rounded-xl border border-white bg-white p-5 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <div className="flex items-center justify-between">
              <span className={`rounded-full px-2 py-1 text-xs font-bold ${issue.category === 'EXECUTION' ? 'bg-blue-100 text-blue-700' : 'bg-purple-100 text-purple-700'}`}>
                {issue.category === 'EXECUTION' ? 'تنفيذية' : 'رقابية'}
              </span>
              <span className={`rounded-full px-2 py-1 text-xs font-bold ${STATUS_COLORS[issue.status]}`}>
                {STATUS_LABELS[issue.status]}
              </span>
            </div>
            <h3 className="mt-2 font-bold text-slate-800">{issue.title}</h3>
            {issue.description && <p className="mt-1 text-sm text-slate-600">{issue.description}</p>}
            <div className="mt-2 flex flex-wrap items-center gap-4 text-xs text-slate-500">
              <span>المسؤول: {issue.responsibleEmployee?.name || '-'}</span>
              <span>أُبلغ من: {issue.reportedBy?.name || '-'}</span>
              <span>{new Date(issue.createdAt).toLocaleDateString('ar-IQ')}</span>
            </div>
            {issue.status !== 'RESOLVED' && (
              <div className="mt-3 flex gap-2">
                {issue.status === 'OPEN' && (
                  <button onClick={() => handleStatus(issue.id, 'IN_PROGRESS')} className="rounded-lg bg-amber-50 px-3 py-1 text-xs font-bold text-amber-700 hover:bg-amber-100">
                    بدء المعالجة
                  </button>
                )}
                <button onClick={() => handleStatus(issue.id, 'RESOLVED')} className="rounded-lg bg-emerald-50 px-3 py-1 text-xs font-bold text-emerald-700 hover:bg-emerald-100">
                  تم الحل
                </button>
              </div>
            )}
          </div>
        ))}
        {issues.length === 0 && (
          <div className="rounded-xl border border-white bg-white p-10 text-center text-slate-400 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            لا توجد مشاكل مسجلة
          </div>
        )}
      </div>
    </div>
    </>
  )
}
