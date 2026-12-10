import ServiceRulesEditor from '../components/ServiceRulesEditor'
import { useEffect, useState } from 'react'
import { api, type Employee, type Service, type ServiceManager } from '../api'

import { notify } from '../ui/notify'
// مسؤول خدمة عام — تعميم فكرة "أبو الجي بي اس" لأي مجموعة خدمات: موظف واحد
// يمكن يكون مسؤول عن أكثر من خدمة سوا (مثال: GPS + منظومات الصوت + الحريق).
export default function ServiceManagersPage() {
  const [managers, setManagers] = useState<ServiceManager[]>([])
  const [employees, setEmployees] = useState<Employee[]>([])
  const [services, setServices] = useState<Service[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)

  const [selectedEmployeeId, setSelectedEmployeeId] = useState('')
  const [selectedServiceIds, setSelectedServiceIds] = useState<string[]>([])
  const [kindBusy, setKindBusy] = useState<string | null>(null)
  const [kindFilter, setKindFilter] = useState('')
  const [paperworkBusy, setPaperworkBusy] = useState<string | null>(null)

  const load = () => {
    Promise.all([api.getServiceManagers(), api.getEmployees(), api.getServices()])
      .then(([m, e, s]) => { setManagers(m); setEmployees(e); setServices(s) })
      .finally(() => setLoading(false))
  }
  useEffect(load, [])

  const grouped = employees
    .map(emp => ({ employee: emp, services: managers.filter(m => m.employee?.id === emp.id).map(m => m.service).filter(Boolean) as Service[] }))
    .filter(g => g.services.length > 0)

  const openEditor = (employeeId: string) => {
    setSelectedEmployeeId(employeeId)
    setSelectedServiceIds(managers.filter(m => m.employee?.id === employeeId).map(m => m.service?.id || ''))
  }

  const toggleService = (id: string) =>
    setSelectedServiceIds(prev => prev.includes(id) ? prev.filter(x => x !== id) : [...prev, id])

  const save = async () => {
    if (!selectedEmployeeId) return notify('اختر الموظف أول')
    setSaving(true)
    try {
      await api.setServiceManagers(selectedEmployeeId, selectedServiceIds)
      setSelectedEmployeeId(''); setSelectedServiceIds([])
      load()
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر الحفظ')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div>
      <h2 className="mb-2 text-2xl font-bold text-brand-900">مسؤولو الخدمات 🛠️</h2>
      <p className="mb-6 text-sm text-slate-500">
        امنح أي موظف مسؤولية خدمة أو مجموعة خدمات مع بعض (مثال: GPS + منظومات الصوت + الحريق) — يصير هو المسؤول الوحيد عن تفعيلها وجدولتها.
      </p>

      {/* ═══ الورق على مسؤول الخدمة ═══
          ⚠️ **هنا مو بشاشة الخدمات**: هذا الإعداد ما يعني شي بلا مسؤول
          معيّن — والقرار الاثنان سوا («منو المسؤول» و«شنو عليه»). فصلهما
          بشاشتين يخلّي واحداً ينضبط والثاني ينُسى، فيصير ورق ما إله
          مسؤول. */}
      <div className="mb-6 rounded-2xl border border-sky-200 bg-sky-50/60 p-5">
        <h3 className="mb-1 text-[15px] font-bold text-sky-900">📋 الورق على مسؤول الخدمة</h3>
        <p className="mb-3 text-[12.5px] leading-relaxed text-sky-800">
          توجد خدمات لا تستدعي فريقاً كاملاً — يذهب فني واحد ويُركّب (الجي بي اس، كاميرا السيارة).
          في هذه الخدمات <b>يكون التقرير والفاتورة على مسؤول الخدمة لا على الفني</b>، ويرى الفني
          سطراً يخبره بأن هذا ليس من عمله بدلاً من زر يفشل عند الضغط.
        </p>
        <div className="flex flex-wrap gap-2">
          {services.map((sv) => (
            <button
              key={sv.id}
              disabled={paperworkBusy === sv.id}
              onClick={async () => {
                setPaperworkBusy(sv.id)
                try {
                  const next = !sv.managerHandlesPaperwork
                  await api.setServiceManagerPaperwork(sv.id, next)
                  setServices((prev) => prev.map((x) => (x.id === sv.id ? { ...x, managerHandlesPaperwork: next } : x)))
                } finally { setPaperworkBusy(null) }
              }}
              className={`rounded-xl px-3 py-2 text-[12.5px] font-bold transition disabled:opacity-50 ${
                sv.managerHandlesPaperwork
                  ? 'bg-sky-600 text-white shadow'
                  : 'border border-slate-300 bg-white text-slate-600 hover:bg-slate-50'
              }`}
            >
              {sv.managerHandlesPaperwork ? '✓ ' : ''}{sv.name}
            </button>
          ))}
        </div>
        <p className="mt-3 text-[11.5px] text-sky-700">
          ⚠️ تبقى الخدمات غير المؤشَّرة كما هي تماماً — ويُنجز الفني أوراقه كما يفعل اليوم.
        </p>

        {/* ═══ نوع خدمة الفاتورة: جي بي اس ولا داش كام ═══
            🔴 ماكان أكو بالنظام **أي** شي يفرّق حجز الجي بي اس من
            حجز الداش كام — الاثنان مؤشَّران فوگ بنفس العلامة. فمنتقي
            الربط بفاتورة الخدمة ماكان يكدر يرشّح، وكان يعرض كل
            حجوزات الشركة.
            ⚠️ والتأشير هنا **بنفس الصف والتنسيق** مو شاشة جديدة —
            نفس المحل الي يأشّر بيه المالك «الورق على المسؤول». */}
        {/* 🔴 چان مشروطاً بـ`managerHandlesPaperwork` — يعني الخدمة
            الي ما انتأشّر ورقها **ما يطلعلها منتقي نوع**، فالمالك ما
            يكدر يأشّر الداش كام إطلاقاً، والقائمة تبقى فاضية وهو ما
            عنده طريق يصلّحها. صار يطلع دائماً ولكل الخدمات. */}
        {services.length > 0 && (
          <div className="mt-4 border-t border-sky-200 pt-3">
            <h4 className="mb-1 text-[13.5px] font-bold text-sky-900">🛰️ نوع الخدمة — أيّها جي بي اس وأيّها كاميرا سيارة</h4>
            <p className="mb-2 text-[12px] leading-relaxed text-sky-800">
              أشِّر أي خدمة هي <b>جي بي اس</b> وأيّها <b>كاميرا سيارة</b> — ضغطتان
              فقط، ولمرة واحدة. والتأشير يؤدي أمرين معاً:
              <b>① لا يُطلب من الفني فاتورة ولا تقرير</b> عندما يضغط «تم
              الإنجاز» — تذهب الأوراق إلى مسؤول الخدمة، ولا يُحاسَب الفني عليها.
              <b>② وقائمة الفاتورة</b> تعرض لصاحب صلاحية «فاتورة الجي بي اس»
              <b>حجوزات الجي بي اس فقط</b>، والأمر نفسه لكاميرا السيارة.
            </p>
            {/* 🔴 مربع بحث: (ع) «اكو هواي داش كام بس مكتوبه بالانلكيزي» —
                والقائمة ٣٠ خدمة، فالتأشير انكلب من ضغطة الى تفتيش.
                والبحث يلگي العربي والإنكليزي سوه. */}
            <input
              value={kindFilter}
              onChange={(e) => setKindFilter(e.target.value)}
              placeholder="🔍 دوّر على الخدمة بالاسم — عربي أو إنكليزي"
              className="mb-2 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-[12.5px] outline-none focus:border-sky-500"
            />
            <div className="space-y-2">
              {[...services]
                .filter((sv) => !kindFilter.trim() || sv.name.toLowerCase().includes(kindFilter.trim().toLowerCase()))
                .sort((a, b) => (a.serviceKind ? 0 : 1) - (b.serviceKind ? 0 : 1) || a.name.localeCompare(b.name, 'ar')).map((sv) => (
                <div key={sv.id} className="flex flex-wrap items-center gap-2">
                  <span className="min-w-[120px] text-[12.5px] font-bold text-slate-700">{sv.name}</span>
                  <select
                    value={sv.serviceKind ?? ''}
                    disabled={kindBusy === sv.id}
                    onChange={async (e) => {
                      const next = e.target.value as 'GPS' | 'DASHCAM' | ''
                      setKindBusy(sv.id)
                      try {
                        await api.setServiceKind(sv.id, next)
                        setServices((prev) => prev.map((x) => (x.id === sv.id ? { ...x, serviceKind: next || null } : x)))
                      } catch (err) {
                        notify(err instanceof Error ? err.message : 'تعذر حفظ نوع الخدمة')
                      } finally { setKindBusy(null) }
                    }}
                    className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-[12.5px] outline-none focus:border-sky-500 disabled:opacity-50"
                  >
                    <option value="">— ما انتأشّرت</option>
                    <option value="GPS">جي بي اس</option>
                    <option value="DASHCAM">داش كام</option>
                  </select>
                </div>
              ))}
            </div>
            <p className="mt-2 text-[11.5px] text-sky-700">
              ⚠️ الخدمة غير المؤشَّرة <b>لا تظهر في أي قائمة</b> — لأن «ظهورها
              في النوعين» كان يعني أن قائمة كاميرا السيارة تعرض حجوزات الصباغة
              والنجارة، والقائمة الخاطئة أسوأ من الفارغة.
              {services.some((sv) => sv.serviceKind === 'GPS') ? '' : ' 🔴 لا توجد خدمة مؤشَّرة جي بي اس.'}
              {services.some((sv) => sv.serviceKind === 'DASHCAM') ? '' : ' 🔴 لا توجد خدمة مؤشَّرة كاميرا سيارة.'}
            </p>
          </div>
        )}
      </div>

      <ServiceRulesEditor services={services} />

      {loading && <p className="py-16 text-center text-slate-400">جاري التحميل…</p>}

      {!loading && (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
          {/* Current assignments */}
          <div className="rounded-2xl bg-white p-6 shadow-sm">
            <h3 className="mb-4 text-lg font-bold text-brand-900">المسؤوليات الحالية</h3>
            {grouped.length === 0 && <p className="text-sm text-slate-400">لا يوجد مسؤولو خدمات بعد</p>}
            <div className="flex flex-col gap-3">
              {grouped.map(g => (
                <div key={g.employee.id} className="rounded-xl border border-slate-100 p-4">
                  <div className="mb-2 flex items-center justify-between">
                    <span className="font-bold text-slate-800">{g.employee.name}</span>
                    <button onClick={() => openEditor(g.employee.id)} className="text-xs font-bold text-brand-600 hover:underline">تعديل</button>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {g.services.map(s => (
                      <span key={s.id} className="rounded-full bg-brand-50 px-3 py-1 text-xs font-bold text-brand-700">{s.name}</span>
                    ))}
                  </div>
                </div>
              ))}
            </div>
          </div>

          {/* Editor */}
          <div className="rounded-2xl bg-white p-6 shadow-sm">
            <h3 className="mb-4 text-lg font-bold text-brand-900">تعيين / تعديل مسؤولية</h3>
            <label className="mb-1 block text-xs font-bold text-slate-500">الموظف</label>
            <select value={selectedEmployeeId} onChange={e => openEditor(e.target.value)}
              className="mb-4 w-full rounded-xl border border-slate-200 px-3 py-2.5 text-sm outline-none focus:border-brand-500">
              <option value="">— اختر موظف —</option>
              {employees.map(e => <option key={e.id} value={e.id}>{e.name} ({e.role})</option>)}
            </select>

            <label className="mb-1 block text-xs font-bold text-slate-500">الخدمات المسؤول عنها</label>
            <div className="grid max-h-64 grid-cols-2 gap-2 overflow-y-auto">
              {services.map(s => (
                <label key={s.id} className={`flex cursor-pointer items-center gap-2 rounded-xl border px-3 py-2 text-sm ${
                  selectedServiceIds.includes(s.id) ? 'border-brand-500 bg-brand-50 font-bold text-brand-700' : 'border-slate-200 text-slate-600'
                }`}>
                  <input type="checkbox" checked={selectedServiceIds.includes(s.id)} onChange={() => toggleService(s.id)} />
                  {s.name}
                </label>
              ))}
            </div>

            <button onClick={save} disabled={saving || !selectedEmployeeId}
              className="mt-5 w-full rounded-xl bg-brand-500 py-3 text-sm font-bold text-white hover:bg-[#1a3a6c] disabled:opacity-50">
              {saving ? 'جاري الحفظ...' : 'حفظ المسؤولية'}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
