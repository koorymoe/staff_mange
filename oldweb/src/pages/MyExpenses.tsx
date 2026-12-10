import { useEffect, useState } from 'react'
import { api, type Expense, type Booking } from '../api'
import { useSession } from '../session'
import BookingCodeChip from '../components/BookingCodeChip'
import { loadFailed } from '../netErrors'
import { swallow } from '../utils/swallow'
import { notify } from '../ui/notify'

const statusLabels: Record<string, string> = {
  PENDING: 'بانتظار الاعتماد',
  APPROVED: 'تم الاعتماد',
  REJECTED: 'مرفوض',
}

const statusColors: Record<string, string> = {
  PENDING: 'bg-amber-100 text-amber-700',
  APPROVED: 'bg-emerald-100 text-emerald-700',
  REJECTED: 'bg-red-100 text-red-700',
}

/** ═══ منو مسؤول عن مصاريف هذا الحجز؟ ═══
 *
 *  ⚠️ **دالة وحدة يستعملها المكانان**: النموذج يظهر لو اكو حجز
 *  واحد على الأقل، والقائمة تعرض نفس الحجوزات بالضبط. شرطان
 *  منفصلان يفترقان بأول تعديل، والنتيجة نموذج بلا خيارات.
 *
 *  ⚠️ والشرط هنا **مرآة لفحص الخادم** (`IsExpenseResponsible`) —
 *  واختلافهما يعني قائمة تعرض حجزاً يرفضه الخادم. */
function isResponsibleFor(b: Booking, employee: { id: string; isLeader?: boolean } | null): boolean {
  if (!employee) return false
  if (b.expenseResponsibleId === employee.id) return true
  if (b.projectSupervisor?.id === employee.id) return true
  if (!b.expenseResponsibleId && !b.projectSupervisor) {
    const alone = b.assignments.length === 1 && b.assignments[0].employee.id === employee.id
    if (alone) return true
    if (employee.isLeader && b.assignments.some((a) => a.employee.id === employee.id)) return true
  }
  return false
}

export default function MyExpenses() {
  const { employee } = useSession()
  const [expenses, setExpenses] = useState<Expense[]>([])
  const [amount, setAmount] = useState('')
  const [description, setDescription] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [activeBookings, setActiveBookings] = useState<Booking[]>([])
  const [canExpense, setCanExpense] = useState(false)
  const [bookingId, setBookingId] = useState('')
  // (ع) 10-15: شراء مواد — من أي مورد فنيين، وشنو المادة وسعرها (يدخل برقابة الأسعار)
  const [isPurchase, setIsPurchase] = useState(false)
  const [techSuppliers, setTechSuppliers] = useState<{ id: string; companyName: string }[]>([])
  const [pSupplier, setPSupplier] = useState('')
  const [pProduct, setPProduct] = useState('')
  const [pQty, setPQty] = useState('1')
  const [pPrice, setPPrice] = useState('')
  // سيرفر v2 (قرار دازاي): نوع المصروف وصورة الإيصال إجباريين
  const [types, setTypes] = useState<{ id: string; name: string }[]>([])
  const [typeId, setTypeId] = useState('')
  const [receipt, setReceipt] = useState('')
  useEffect(() => { api.getExpenseTypes().then(setTypes).catch(swallow) }, [])
  const pickReceipt = (f: File | undefined) => {
    if (!f) { setReceipt(''); return }
    const rd = new FileReader()
    rd.onload = () => setReceipt(typeof rd.result === 'string' ? rd.result : '')
    rd.readAsDataURL(f)
  }
  useEffect(() => {
    let alive = true
    // ⚠️ نسأل «مسموحلي؟» أول — نداء مرفوض (403) ينحسب مخالفة
    api.techSuppliersCan().then((c) => { if (c.can) return api.getMyTechSuppliers().then((r) => { if (alive) setTechSuppliers(r) }) }).catch(swallow)
    return () => { alive = false }
  }, [])

  const load = () => {
    if (!employee) return
    api.getExpenses(employee.id).then(setExpenses).catch(loadFailed)
    // حجوزاته الشغالة بس. جان يسحب كل أرشيف الشركة (بكل زبائنه
    // وتعييناته) ويفلتره بالمتصفح حتى يلكه حجوزاته — يعني كل ما كبر
    // الأرشيف صارت صفحة مصاريفه أبطأ، وهو أصلاً ما إله علاقة بالباقي.
    api.getBookings({ assignedTo: 'me' }).then(bookings => {
      const active = bookings.filter(b =>
        (b.status === 'CONFIRMED' || b.status === 'IN_PROGRESS') &&
        b.assignments.some(a => a.employee.id === employee.id)
      )
      setActiveBookings(active)

      // ⚠️⚠️ **شرط واحد للمسؤولية — چانوا اثنين متعارضين.** هذا
      // الشرط چان أوسع من الي يبني قائمة الحجوزات تحت، فيصير ليدر
      // يشوف النموذج **وقائمته فاضية**. وبعد ما صار اختيار الحجز
      // جزءاً من النموذج، التعارض يتحوّل من إزعاج لـ**نموذج ما
      // يگدر يرسله أبداً**.
      setCanExpense(active.some((b) => isResponsibleFor(b, employee)) || employee.isLeader)
    }).catch(loadFailed)
  }

  useEffect(load, [employee])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!employee) return
    setSubmitting(true)
    try {
      await api.createExpense({
        employeeId: employee.id,
        amount: isPurchase ? Number(pQty) * Number(pPrice) : Number(amount),
        description: (isPurchase ? `شراء ${pProduct} ×${pQty}${description ? ` — ${description}` : ''}` : description) || undefined,
        bookingId: bookingId || undefined,
        typeId: typeId || undefined,
        receiptImage: receipt || undefined,
        purchase: isPurchase ? { techSupplierId: pSupplier || undefined, productName: pProduct.trim(), quantity: Number(pQty), unitPrice: Number(pPrice) } : undefined,
      })
      setIsPurchase(false); setPProduct(''); setPQty('1'); setPPrice(''); setPSupplier('')
      setAmount('')
      setDescription('')
      setBookingId('')
      setReceipt('')
      load()
    } catch (err) {
      notify(err instanceof Error ? err.message : 'تعذر الإرسال')
    } finally {
      setSubmitting(false)
    }
  }

  const responsibleBookings = activeBookings.filter((b) => isResponsibleFor(b, employee))

  return (
    <div>
      <h2 className="text-2xl font-bold text-brand-900">مصاريفي</h2>
      <p className="mt-1 text-slate-500">
        سجل أي مبلغ صرفته من جيبك الخاص لإنجاز مهمة، ليتم اعتماده واسترجاعه من قبل المحاسب.
      </p>

      {responsibleBookings.length > 0 && (
        <div className="mt-4 rounded-xl border border-emerald-200 bg-emerald-50 p-4">
          <h3 className="text-sm font-bold text-emerald-800">أنت المسؤول عن المصاريف في:</h3>
          <ul className="mt-2 list-inside list-disc text-sm text-emerald-700">
            {responsibleBookings.map(b => (
              <li key={b.id}>
                <BookingCodeChip code={b.code} /> — {b.customer?.name} ({b.service?.name || 'بدون خدمة'})
              </li>
            ))}
          </ul>
        </div>
      )}

      {!canExpense && activeBookings.length > 0 && (
        <div className="mt-4 rounded-xl border border-amber-200 bg-amber-50 p-4">
          <p className="text-sm text-amber-800">
            أنت مكلف بحجوزات لكن المسؤول عن المصاريف شخص آخر (تيم ليدر). إذا تحتاج تصرف مبلغ، راجع التيم ليدر.
          </p>
        </div>
      )}

      {canExpense && (
        <form
          onSubmit={handleSubmit}
          className="mt-6 grid grid-cols-1 gap-4 rounded-xl border border-white bg-white p-6 shadow-[0_4px_20px_rgba(15,32,64,0.06)] sm:grid-cols-3"
        >
          <div className="sm:col-span-3">
            <label className="flex items-center gap-2 text-sm font-bold text-slate-700">
              <input type="checkbox" checked={isPurchase} onChange={(e) => setIsPurchase(e.target.checked)} />
              🛒 هذا شراء مواد من مورد
            </label>
            {isPurchase && (
              <div className="mt-2 grid grid-cols-1 gap-2 rounded-lg border border-amber-200 bg-amber-50 p-3 sm:grid-cols-4">
                <select value={pSupplier} onChange={(e) => setPSupplier(e.target.value)} className="rounded-lg border border-slate-300 bg-white px-2 py-2 text-sm">
                  <option value="">— مورد مو بالقائمة —</option>
                  {techSuppliers.map((t) => <option key={t.id} value={t.id}>{t.companyName}</option>)}
                </select>
                <input required value={pProduct} onChange={(e) => setPProduct(e.target.value)} placeholder="المادة" className="rounded-lg border border-slate-300 px-2 py-2 text-sm" />
                <input required type="number" min={1} value={pQty} onChange={(e) => setPQty(e.target.value)} placeholder="الكمية" className="rounded-lg border border-slate-300 px-2 py-2 text-sm" />
                <input required type="number" min={1} value={pPrice} onChange={(e) => setPPrice(e.target.value)} placeholder="سعر الوحدة" className="rounded-lg border border-slate-300 px-2 py-2 text-sm" />
                <p className="text-xs text-amber-800 sm:col-span-4">السعر ينقارن بالسعر الستاندرد للمادة — والمورد المو مسجّل ينبّه المدير.</p>
              </div>
            )}
          </div>
          <div>
            <label className="mb-1 block text-sm font-medium text-slate-600">المبلغ</label>
            <input
              required={!isPurchase}
              disabled={isPurchase}
              type="number"
              value={isPurchase ? String((Number(pQty) || 0) * (Number(pPrice) || 0)) : amount}
              onChange={(e) => setAmount(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 outline-none focus:border-brand-500"
            />
          </div>
          {/* ═══ على أي حجز؟ ═══
              ⚠️⚠️ **هذا الي يصلّح حساب المحاسب.** قبله، المصروف
              چان ينتنسب بالموظف — فمصروف واحد ينحسب على **كل حجوزات
              الليدر**، ويطلع «نقص» بحجوزات مبالغها سليمة.
              ⚠️ **واختياري عمداً**: اكو مصاريف عامة ما تخص حجزاً
              (وقود، أدوات ورشة)، وإجباره يخلّي الليدر يختار حجزاً
              عشوائياً حتى يرسل — ونرجع لأرقام غلط بطريقة ثانية. */}
          <div className="sm:col-span-2">
            <label className="mb-1 block text-sm font-medium text-slate-600">
              على أي حجز؟ <span className="text-xs font-normal text-slate-400">(اختياري — اتركه فاضياً للمصاريف العامة)</span>
            </label>
            <select
              value={bookingId}
              onChange={(e) => setBookingId(e.target.value)}
              className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 outline-none focus:border-brand-500"
            >
              <option value="">— مصروف عام بلا حجز —</option>
              {responsibleBookings.map((b) => (
                <option key={b.id} value={b.id}>
                  <BookingCodeChip code={b.code} /> — {b.customer?.name ?? 'بلا اسم'}
                </option>
              ))}
            </select>
            {responsibleBookings.length === 0 && (
              <p className="mt-1 text-[11px] text-amber-700">
                ماكو حجز نشط إنت مسؤول عن مصاريفه — تگدر تسجّل مصروفاً عاماً.
              </p>
            )}
          </div>
          <div>
            <label className="mb-1 block text-sm font-medium text-slate-600">نوع المصروف</label>
            <select required value={typeId} onChange={(e) => setTypeId(e.target.value)} className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 outline-none focus:border-brand-500">
              <option value="">— اختر —</option>
              {types.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
            </select>
          </div>
          <div className="sm:col-span-2">
            <label className="mb-1 block text-sm font-medium text-slate-600">صورة الإيصال</label>
            <input required type="file" accept="image/*" onChange={(e) => pickReceipt(e.target.files?.[0])} className="w-full text-sm" />
          </div>
          <div className="sm:col-span-3">
            <label className="mb-1 block text-sm font-medium text-slate-600">سبب الصرف</label>
            <input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="مثال: شراء قطعة غيار، وقود..."
              className="w-full rounded-lg border border-slate-300 px-3 py-2 outline-none focus:border-brand-500"
            />
          </div>
          <div className="sm:col-span-3">
            <button
              type="submit"
              disabled={submitting}
              className="rounded-lg bg-gradient-to-l from-brand-500 to-brand-800 px-6 py-2 font-medium text-white shadow-md shadow-brand-900/20 transition-all hover:shadow-lg hover:shadow-brand-900/30 disabled:opacity-50"
            >
              {submitting ? 'جاري الإرسال...' : 'إرسال للمحاسب'}
            </button>
          </div>
        </form>
      )}

      <div className="mt-6 overflow-hidden rounded-xl border border-white bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
        <div className="overflow-x-auto">
        <table className="w-full text-right">
          <thead className="bg-gradient-to-l from-brand-500 to-brand-800 text-white">
            <tr>
              <th className="px-4 py-3 text-sm font-semibold">المبلغ</th>
              <th className="px-4 py-3 text-sm font-semibold">السبب</th>
              <th className="px-4 py-3 text-sm font-semibold">التاريخ</th>
              <th className="px-4 py-3 text-sm font-semibold">الحالة</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {expenses.map((e) => (
              <tr key={e.id}>
                <td className="px-4 py-3 font-bold text-brand-800">{e.amount.toLocaleString()}</td>
                <td className="px-4 py-3 text-slate-600">{e.description || '-'}{e.reason && <span className="block text-xs text-amber-700">↩ {e.reason}</span>}</td>
                <td className="px-4 py-3 text-slate-500">
                  {new Date(e.createdAt).toLocaleDateString('ar-IQ')}
                </td>
                <td className="px-4 py-3">
                  <span className={`rounded-full px-2 py-1 text-xs font-bold ${statusColors[e.status]}`}>
                    {statusLabels[e.status]}
                  </span>
                </td>
              </tr>
            ))}
            {expenses.length === 0 && (
              <tr>
                <td colSpan={4} className="px-4 py-6 text-center text-slate-400">
                  لا توجد مصاريف مسجلة
                </td>
              </tr>
            )}
          </tbody>
        </table>
        </div>
      </div>
    </div>
  )
}
