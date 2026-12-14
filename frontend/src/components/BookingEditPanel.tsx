import DecorPanel from './DecorPanel'
import { useEffect, useState } from 'react'
import MultiSelect from './MultiSelect'
import { onEnter } from '../utils/enterKey'
import { api, type Booking, type Service } from '../api'
import { useSession, isAdminOrOwner } from '../session'
import BookingChainView from './BookingChain'
import { validateCustomerName } from '../validation'
import { parseAmount } from '../utils/money'
import { askConfirm } from '../ui/dialogs'
import { swallow } from '../utils/swallow'

import { notify } from '../ui/notify'
import FormulaResultsCard from './FormulaResultsCard' // 🧮 (12-13)
// ═══ تعديل الحجز بمكان واحد ═══
//
// التعديل جان موزّع: السعر والعنوان بتنسيق الحجوزات، والموعد بمكان
// ثاني، والخدمة **ما بيها تعديل أصلاً** — يعني الزبون يغيّر طلبه
// (يزيد منظومة أو يشيل وحدة) والإداري لازم يلغي الحجز ويسوي غيره.
//
// هذا المكوّن يلمّ الثلاثة سوه ويستعمل بنفس الشكل بشاشة الحجوزات
// وبتنسيق الحجوزات — نفس الحقول ونفس السلوك بالمكانين.
export default function BookingEditPanel({
  booking,
  onSaved,
  onClose,
}: {
  booking: Booking
  onSaved: (b: Booking) => void
  onClose?: () => void
}) {
  // ── تغيير نوع الحجز (المالك ومدير النظام فقط) ──
  //
  // النوع ينتحدد وقت الإنشاء، بس بالواقع ينغلط: شغل داخلي ينسجّل حجز
  // عادي، أو صيانة تنسجّل عادي فما تنحسب بإحصاءات الصيانة. وبدون
  // تغيير، الحل الوحيد إلغاء الحجز وإعادة إنشائه — فيضيع تاريخه
  // وتكليفاته وتقاريره.
  //
  // ⚠️ role يتطبّع لـ'ADMIN' للمالك بالجلسة، فهذا الشرط يغطي الاثنين.
  const { employee, permissions } = useSession()
  const canChangeType = isAdminOrOwner(employee)
  const [bookingType, setBookingType] = useState(booking.bookingType)
  const [typeBusy, setTypeBusy] = useState(false)

  const BOOKING_TYPES: { value: 'REGULAR' | 'MAINTENANCE' | 'INTERNAL' | 'SOLAR' | 'SURVEY'; label: string }[] = [
    { value: 'REGULAR', label: '📋 حجز عادي' },
    { value: 'MAINTENANCE', label: '🔧 حجز صيانة' },
    { value: 'INTERNAL', label: '🏢 شغل داخل الشركة' },
    { value: 'SOLAR', label: '☀️ حجز طاقة شمسية' },
    { value: 'SURVEY', label: '🔍 كشف (معاينة بلا فاتورة)' },
  ]

  const changeType = async (value: string) => {
    if (value === booking.bookingType) return
    const label = BOOKING_TYPES.find((t) => t.value === value)?.label || value
    if (!(await askConfirm(`تحويل الحجز إلى «${label}»؟\n\nنوع الحجز يأثر على الإحصاءات والعمولات وحساب الصيانة، والتغيير ينتسجّل باسمك.`))) return
    setTypeBusy(true)
    try {
      const updated = await api.changeBookingType(booking.id, value as 'REGULAR')
      setBookingType(updated.bookingType)
      onSaved(updated)
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر تغيير نوع الحجز')
      setBookingType(booking.bookingType)
    } finally { setTypeBusy(false) }
  }

  // ── (12-06 بلاغ #73) «عمل داخلي للديكور» — نفس صلاحية تغيير النوع، ويا سبب ينكتب بسجل الحجز ──
  // ما يغيّر نوع الحجز ولا فواتيره: يحطه «داخل الشركة» ويطلع بقسم الديكور بالإحصائيات (تقدير).
  const [decorOn, setDecorOn] = useState(booking.inHouseDivision === 'DECOR')
  const [decorForm, setDecorForm] = useState(false)
  const [decorReason, setDecorReason] = useState('')
  const [decorBusy, setDecorBusy] = useState(false)
  const submitDecor = async () => {
    if (!decorReason.trim()) { notify('اكتب السبب'); return }
    setDecorBusy(true)
    try {
      const updated = await api.markInHouseDecor(booking.id, !decorOn, decorReason.trim())
      setDecorOn(updated.inHouseDivision === 'DECOR')
      setDecorForm(false)
      setDecorReason('')
      onSaved(updated)
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر التحويل')
    } finally { setDecorBusy(false) }
  }

  const [services, setServices] = useState<Service[]>([])
  const [serviceIds, setServiceIds] = useState<string[]>(
    (booking.services?.length ? booking.services : booking.service ? [booking.service] : []).map((s) => s.id),
  )
  // القائمة الأصلية — نقارن بيها حتى نعرف هل الموظف لمس الخدمات
  const originalServiceIds = (booking.services?.length ? booking.services : booking.service ? [booking.service] : []).map((sv) => sv.id)
  const [price, setPrice] = useState(booking.quotedPrice != null ? String(booking.quotedPrice) : '')
  // datetime-local يريد "YYYY-MM-DDTHH:mm" بتوقيت محلي
  const toLocalInput = (iso: string | null) => {
    if (!iso) return ''
    const d = new Date(iso)
    const pad = (n: number) => String(n).padStart(2, '0')
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
  }
  const [when, setWhen] = useState(toLocalInput(booking.scheduledAt))
  // ═══ الفترة: صباحي لو مسائي ═══
  //
  // 🔴 العمود موجود بجدول الحجز من أول النظام بس ماكان **ولا سطر**
  // يكتبه ولا يقرأه — حقل ميّت. وهو محتاج فعلاً: الساعة لحالها ما
  // تكفي لأن أغلب الحجوزات تنسجّل بلا موعد بالساعة، والكادر مقسوم
  // صباحي ومسائي — فالإداري لازم يعرف لأي فترة يوجّهه.
  //
  // و«غير محدَّدة» خيار حقيقي مو نقص: حجوزات قديمة بلا فترة، وما
  // نخمّن إلها وحدة.
  const [shift, setShift] = useState<'MORNING' | 'EVENING' | ''>(booking.shift ?? '')
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState<string | null>(null)

  useEffect(() => { api.getServices().then(setServices).catch(swallow) }, [])


  const save = async () => {
    // 🔴 الحارس كان يرفض أي حفظ لمّا القائمة فاضية — حتى لو الموظف
    // ما لمس الخدمات أصلاً. والنتيجة: حجز «بدون خدمة محددة» (وأكو
    // منه هواي) ما تنحفظ عليه **ولا** خانة — لا سعر ولا موعد ولا
    // فترة. مقيس: اخترت «صباحي» وضغطت حفظ، والقاعدة بقت «مسائي».
    //
    // وقصد الحارس محفوظ: يمنع **مسح** خدمات موجودة، مو يمنع الحفظ
    // على حجز ماكان إله خدمات من الأساس.
    const sameServices =
      serviceIds.length === originalServiceIds.length &&
      [...serviceIds].sort().join(',') === [...originalServiceIds].sort().join(',')
    if (!sameServices && serviceIds.length === 0) {
      setMsg('لا يمكن إزالة كل الخدمات — اختر خدمة واحدة على الأقل')
      return
    }
    setSaving(true)
    setMsg(null)
    try {
      let updated = await api.updateBookingDetails(booking.id, {
        // بلا تبديل ما ننرسلها: إرسال قائمة فاضية يمسح الخدمات
        ...(sameServices ? {} : { serviceIds }),
        quotedPrice: price.trim() === '' ? undefined : parseAmount(price),
        // ⚠️ ننرسلها بس إذا انتبدّلت: إرسالها دائماً يخلي أي حفظ
        // يكتب نفس القيمة، وإرسال '' بالغلط يمحي فترة محدَّدة.
        ...(shift !== (booking.shift ?? '') ? { shift } : {}),
      })
      // الموعد إله مسار مستقل لأنه ينسجّل بسجل تغييرات المواعيد
      if (when && when !== toLocalInput(booking.scheduledAt)) {
        updated = await api.scheduleBooking(booking.id, when)
      }
      onSaved(updated)
      setMsg('حُفظ ✓')
    } catch (e) {
      setMsg(e instanceof Error ? e.message : 'تعذر الحفظ')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="mt-3 rounded-xl border border-brand-200 bg-brand-50/40 p-4">
      <h4 className="mb-3 text-sm font-bold text-[#0f2040]">✏️ تعديل الحجز</h4>

      {/* بيانات الزبون مباشرة من الحجز — بلا ما ينسوّى حجز ثاني حتى «يتصحّح» الاسم.
          نفس حارس PUT /api/customers/{id}: manage_customers / sales_booking / coordinator. */}
      {booking.customer && (employee?.role === 'ADMIN' || ['manage_customers', 'sales_booking', 'coordinator'].some((p) => permissions.includes(p))) && (
        <CustomerQuickEdit customer={booking.customer} onSaved={(name, phone) => onSaved({ ...booking, customer: { ...booking.customer!, name, phone } })} />
      )}

      {/* نوع الحجز — للمالك ومدير النظام بس */}
      {canChangeType && (
        <div className="mb-3 rounded-lg border border-amber-300 bg-amber-50 p-3">
          <label className="mb-1 block text-xs font-bold text-amber-900">
            نوع الحجز <span className="font-normal text-amber-700">(المالك ومدير النظام فقط)</span>
          </label>
          <select
            value={bookingType}
            onChange={(e) => { setBookingType(e.target.value); void changeType(e.target.value) }}
            disabled={typeBusy}
            className="w-full rounded-lg border border-amber-300 bg-white px-3 py-2 text-sm outline-none focus:border-amber-500 disabled:opacity-50"
          >
            {BOOKING_TYPES.map((t) => (
              <option key={t.value} value={t.value}>{t.label}</option>
            ))}
          </select>
          <p className="mt-1 text-[11px] text-amber-800">
            يأثر على الإحصاءات والعمولات وحساب الصيانة — والتغيير ينتسجّل باسمك.
          </p>
          {/* (12-06 بلاغ #73) تحويل الحجز «عمل داخلي للديكور» */}
          <div className="mt-3 border-t border-amber-200 pt-2" data-testid="decor-transfer">
            {decorOn
              ? <p className="text-xs font-bold text-amber-900">🪚 محوّل عمل داخلي للديكور <span className="font-normal text-amber-700">(يطلع بقسم الديكور بـ«داخل الشركة»)</span></p>
              : <p className="text-xs text-amber-900">🪚 هذا شغل يسوّيه قسم الديكور داخل الشركة؟</p>}
            {!decorForm ? (
              <button type="button" onClick={() => setDecorForm(true)}
                className="mt-1 rounded-lg border border-amber-400 bg-white px-3 py-1 text-xs font-bold text-amber-900 hover:bg-amber-100">
                {decorOn ? '↩️ أعِده (ليس عمل ديكور داخلي)' : '🪚 حوّله عمل داخلي للديكور'}
              </button>
            ) : (
              <div className="mt-1 space-y-1">
                <textarea value={decorReason} onChange={(e) => setDecorReason(e.target.value)} rows={2} autoFocus
                  placeholder={decorOn ? 'لماذا تعيده؟' : 'السبب (مثلاً: قواطع جبس بورد لمكتب الاستقبال)'}
                  className="w-full rounded-lg border border-amber-300 bg-white px-2 py-1 text-xs outline-none focus:border-amber-500" />
                <div className="flex gap-2">
                  <button type="button" onClick={() => void submitDecor()} disabled={decorBusy || !decorReason.trim()}
                    className="rounded-lg bg-amber-600 px-3 py-1 text-xs font-bold text-white disabled:opacity-50">{decorBusy ? '…' : decorOn ? 'رجّعه' : 'حوّله'}</button>
                  <button type="button" onClick={() => { setDecorForm(false); setDecorReason('') }} className="rounded-lg px-3 py-1 text-xs text-amber-800">إلغاء</button>
                </div>
                <p className="text-[11px] text-amber-700">يوضع «داخل الشركة» ويظهر في قسم الديكور — قيمته تقديرية، لا تدخل الإيراد ولا تغيّر نوع الحجز. ويُكتب السبب في سجل الحجز باسمك.</p>
                {!decorOn && bookingType !== 'INTERNAL' && (
                  <p className="text-[11px] font-bold text-rose-700" data-testid="decor-transfer-warn">
                    ⚠️ هذا حجز زبون: لا يُحوَّل إلا إذا اكتمل ولم يكن فيه مال زبون (لا مستلم ولا فاتورة غير «شغل داخل الشركة»). وإن كان عملاً للشركة فغيّر نوعه إلى «داخل الشركة» أولاً.
                  </p>
                )}
              </div>
            )}
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div className="sm:col-span-2">
          <label className="mb-1 block text-xs font-medium text-slate-600">الخدمات المطلوبة</label>
          {/* ═══ قائمة منسدلة مو مربّعات مفتوحة ═══
              «هاي مال الخدمات المطلوبة — كتلك أريدها قائمة منسدلة، ما
              أريدها هيج تاخذ نص الشاشة».
              الخدمات صارن ٣٠+، فالمربّعات المفتوحة تدفن باقي خانات
              التعديل (السعر، الموعد، الملاحظات) تحتها — الإداري يفتح
              «تعديل الحجز» عشان يغيّر الموعد فيلگه جدار خدمات.
              ⚠️ نفس المكوّن الي بالحجز الجديد بالضبط — ما نسوي منتقي
              ثاني يفترق عنه أول تعديل. */}
          <MultiSelect
            options={services.map((sv) => ({ id: sv.id, name: sv.name }))}
            selected={serviceIds}
            onChange={setServiceIds}
            placeholder="اختر الخدمات المطلوبة"
            emptyText="لا توجد خدمات"
          />
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-slate-600">كلفة العمل التقديرية</label>
          <input
            inputMode="numeric"
            value={price}
            onChange={(e) => setPrice(e.target.value)}
            {...onEnter(save, { disabled: saving })}
            placeholder="غير محددة"
            className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm outline-none focus:border-brand-500"
          />
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-slate-600">الفترة</label>
          <select
            value={shift}
            onChange={(e) => setShift(e.target.value as 'MORNING' | 'EVENING' | '')}
            className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm outline-none focus:border-brand-500"
          >
            <option value="">— غير محدَّدة</option>
            <option value="MORNING">🌅 صباحي</option>
            <option value="EVENING">🌙 مسائي</option>
          </select>
        </div>

        <div>
          <label className="mb-1 block text-xs font-medium text-slate-600">
            الموعد (تُحسب النهاية بعده بساعة تلقائياً)
          </label>
          <input
            type="datetime-local"
            value={when}
            onChange={(e) => setWhen(e.target.value)}
            className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm outline-none focus:border-brand-500"
          />
        </div>
      </div>

      <div className="mt-3 flex items-center gap-2">
        <button
          onClick={save}
          disabled={saving}
          className="rounded-lg bg-gradient-to-l from-brand-500 to-brand-800 px-4 py-2 text-sm font-bold text-white disabled:opacity-50"
        >
          {saving ? 'جاري الحفظ...' : 'حفظ التعديل'}
        </button>
        {onClose && (
          <button onClick={onClose} className="rounded-lg border border-slate-300 px-3 py-2 text-sm font-bold text-slate-600">
            إغلاق
          </button>
        )}
        {msg && <span className={`text-xs font-bold ${msg.includes('✓') ? 'text-emerald-600' : 'text-red-600'}`}>{msg}</span>}
      </div>
      <DecorPanel booking={booking} />
      <FormulaResultsCard module="bookings" id={booking.id} className="mt-3" />
      {/* ماتركس ٢٠٥٠ — نفس حارس الخادم (requireMonitor): المدير والمراقب. */}
      {(employee?.role === 'ADMIN' || employee?.role === 'MONITOR' || permissions.includes('monitoring') || permissions.includes('auditing')) && (
        <details className="mt-3">
          <summary className="cursor-pointer text-xs font-bold text-brand-700">🔗 سلسلة الحجز بعين ماتركس</summary>
          <BookingChainView bookingId={booking.id} />
        </details>
      )}
    </div>
  )
}

// تعديل اسم الزبون (رباعي) وهاتفه — ينحفظ على سجل الزبون نفسه، فكل حجوزاته تتصحّح.
function CustomerQuickEdit({ customer, onSaved }: { customer: { id: string; name: string; phone: string }; onSaved: (name: string, phone: string) => void }) {
  const [name, setName] = useState(customer.name)
  const [phone, setPhone] = useState(customer.phone)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState<string | null>(null)
  const dirty = name.trim() !== customer.name || phone.trim() !== customer.phone
  const save = async () => {
    const err = validateCustomerName(name.trim())
    if (err) { setMsg(err); return }
    setBusy(true); setMsg(null)
    try {
      await api.updateCustomer(customer.id, { name: name.trim(), phone: phone.trim() })
      setMsg('✓ حُفظ على سجل الزبون — أصبحت كل حجوزاته بالاسم الجديد.')
      onSaved(name.trim(), phone.trim())
    } catch (e) {
      setMsg(e instanceof Error ? e.message : 'تعذّر الحفظ')
    } finally { setBusy(false) }
  }
  return (
    <div className="mb-3 rounded-lg border border-sky-200 bg-sky-50 p-3">
      <label className="mb-1 block text-xs font-bold text-sky-900">👤 بيانات الزبون <span className="font-normal text-sky-700">(الاسم رباعي — يُعدَّل هنا، ولا تُنشئ حجزاً آخر)</span></label>
      <div className="grid gap-2 sm:grid-cols-[1fr_160px_auto]">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="الاسم الرباعي" className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm" />
        <input value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="الهاتف" dir="ltr" className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm" />
        <button type="button" disabled={!dirty || busy} onClick={() => void save()} className="rounded-lg bg-sky-700 px-3 py-1.5 text-xs font-bold text-white disabled:opacity-40">{busy ? '…' : 'حفظ الزبون'}</button>
      </div>
      {msg && <p className={`mt-1 text-xs ${msg.startsWith('✓') ? 'text-emerald-700' : 'text-red-600'}`}>{msg}</p>}
    </div>
  )
}
