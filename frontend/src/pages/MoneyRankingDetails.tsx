import { useEffect, useState } from 'react'
import { apiRequest } from '../api'
import { dayBaghdad } from '../utils/format'
import BookingCodeChip from '../components/BookingCodeChip'

// ═══ 🧾 تفاصيل الشفتات ولكل موظف (دازاي 12-06) ═══
// «كون اضغط ع الشفت الصباحي ع الحجوزات اشوف الحجوزات الظاهرات عدي واشوف مجموع فلوسهن كلهن،
//  وايضا ادخل ع الشفت الصباحي ع اعمال داخل الشركة اشوف شكد مطلع منه فلوس… ولكل موظف».
// المجاميع من السيرفر: مجموع «الحجوزات» = «طلّع» الكارت بالضبط (نفس الفواتير).

const iqd = (v: number) => Math.round(v).toLocaleString('en-US')

type BookingRow = { invoiceId: string; bookingId: string; code: string; customer: string; adminId: string; admin: string; leader: string | null; at: string; amount: number; internal: boolean }
type InternalRow = { bookingId: string; code: string; completedAt: string | null; service: string; crew: string; adminId: string; admin: string; amount: number; collected: number; invoices: number; inTalla: number }
export type ShiftMoney = {
  shift: string; employeeId?: string; employee?: string
  bookings: BookingRow[]; internal: InternalRow[]
  bookingsTotal: number; bookingsCount: number; customerTotal: number; internalInvoices: number; internalTotal: number; internalInTalla: number
}
type MoneyItem = { kind: 'WORK' | 'FIX' | 'GPS'; bookingId: string | null; code: string | null; customer: string | null; role: string; at: string; total: number; amount: number }
type EmployeeMoney = { name: string; items: MoneyItem[]; total: number }

// useFetch جلب بسيط بمفتاح — النتيجة تنحفظ بالمفتاح فالرجوع لنفس الفلتر ما يعيد الطلب.
function useFetch<T>(url: string | null) {
  const [cache, setCache] = useState<Record<string, T | Error>>({})
  useEffect(() => {
    if (!url || cache[url]) return
    apiRequest<T>(url).then((v) => setCache((c) => ({ ...c, [url]: v }))).catch((e: Error) => setCache((c) => ({ ...c, [url]: e })))
  }, [url, cache])
  return url ? cache[url] : undefined
}

const th = 'p-1.5 text-start font-bold'
const td = 'p-1.5'

/** قائمة الشفت المفتوحة: «الحجوزات» أو «أعمال داخل الشركة»، ويا فلتر المنسّق إذا محدد. */
export function ShiftLists({ month, shift, view, admin, onClearAdmin }: {
  month: string; shift: string; view: 'bookings' | 'internal'
  admin: { id: string; name: string } | null; onClearAdmin: () => void
}) {
  const url = `/employee-stats/money-ranking/shift-details?month=${month}&shift=${shift}${admin ? `&employeeId=${encodeURIComponent(admin.id)}` : ''}`
  const d = useFetch<ShiftMoney>(url)
  return (
    <div className="mt-2 min-w-0 rounded-lg border border-slate-200 bg-slate-50/60 p-2" data-testid={`shift-${shift}-${view}`}>
      {admin && (
        <p className="mb-1.5 text-xs">
          <span className="inline-flex items-center gap-1 rounded-full bg-indigo-100 px-2 py-0.5 font-bold text-indigo-800">
            📌 ما ثبّته فقط: {admin.name}
            <button type="button" onClick={onClearAdmin} aria-label="أزل المرشّح" className="ms-1 rounded-full px-1 text-indigo-600 hover:bg-indigo-200">✕</button>
          </span>
        </p>
      )}
      {!d ? <p className="py-3 text-center text-xs text-slate-400">جاري التحميل…</p>
        : d instanceof Error ? <p role="alert" className="text-xs text-rose-700">{d.message}</p>
        : view === 'bookings' ? <BookingsTable d={d} filtered={!!admin} />
        : <InternalTable d={d} />}
    </div>
  )
}

function BookingsTable({ d, filtered }: { d: ShiftMoney; filtered: boolean }) {
  if (d.bookings.length === 0) return <p className="py-2 text-center text-xs text-slate-500">لا توجد حجوزات حقّقت أموالاً في هذه الفترة{filtered ? ' لهذا المنسّق' : ''}.</p>
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[560px] text-xs">
        <thead className="text-slate-500"><tr><th className={th}>الحجز</th><th className={th}>الزبون</th><th className={th}>ثبّته</th><th className={th}>الليدر</th><th className={th}>تاريخ الفاتورة</th><th className={`${th} text-end`}>المبلغ</th></tr></thead>
        <tbody>
          {d.bookings.map((r) => (
            <tr key={r.invoiceId} className="border-t border-slate-200">
              <td className={td}><BookingCodeChip code={r.code} className="font-mono font-bold" />{r.internal && <span className="ms-1 rounded bg-amber-100 px-1 text-[10px] font-bold text-amber-800" title="فاتورة «شغل داخل الشركة» — داخلة بـ«طلّع»">داخلي</span>}</td>
              <td className={td}>{r.customer}</td>
              <td className={td}>{r.admin}</td>
              <td className={td}>{r.leader || '—'}</td>
              <td className={td} dir="ltr">{dayBaghdad(r.at)}</td>
              <td className={`${td} text-end font-bold`} dir="ltr">{iqd(r.amount)}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="border-t-2 border-slate-300 bg-white">
            <td className={`${td} font-bold`} colSpan={5}>المجموع ({d.bookingsCount} حجز · {d.bookings.length} فاتورة){!filtered && <small className="ms-1 font-normal text-slate-500">= «طلّع» الكارت</small>}</td>
            <td className={`${td} text-end font-extrabold text-[#0f2040]`} dir="ltr">{iqd(d.bookingsTotal)}</td>
          </tr>
          {d.internalInvoices > 0 && (
            <tr><td className={`${td} text-[11px] text-slate-500`} colSpan={6}>منها حجوزات زبائن <b dir="ltr">{iqd(d.customerTotal)}</b> + فواتير شغل داخلي <b dir="ltr">{iqd(d.internalInvoices)}</b></td></tr>
          )}
        </tfoot>
      </table>
    </div>
  )
}

function InternalTable({ d }: { d: ShiftMoney }) {
  if (d.internal.length === 0) return <p className="py-2 text-center text-xs text-slate-500">لا يوجد عمل داخل الشركة انتهى في هذه الفترة لحجوزات هذا الشفت.</p>
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[600px] text-xs">
        <thead className="text-slate-500"><tr><th className={th}>الحجز</th><th className={th}>خلص</th><th className={th}>الخدمة</th><th className={th}>الكادر</th><th className={th}>ثبّته</th><th className={`${th} text-end`}>منها فاتورة داخلية</th><th className={`${th} text-end`}>القيمة (تقدير)</th></tr></thead>
        <tbody>
          {d.internal.map((r) => (
            <tr key={r.bookingId} className="border-t border-slate-200">
              <td className={td}><BookingCodeChip code={r.code} className="font-mono font-bold" /></td>
              <td className={td} dir="ltr">{r.completedAt ? dayBaghdad(r.completedAt) : '—'}</td>
              <td className={td}>{r.service}</td>
              <td className={td}>{r.crew || '—'}</td>
              <td className={td}>{r.admin}</td>
              <td className={`${td} text-end text-slate-500`} dir="ltr">{r.invoices ? iqd(r.invoices) : '—'}{r.inTalla > 0 && <span className="ms-1 rounded bg-amber-100 px-1 text-[10px] font-bold text-amber-800" dir="rtl" title="هذه الفاتورة داخلة أصلاً في «طلّع» المناوبة">بطلّع</span>}</td>
              <td className={`${td} text-end font-bold`} dir="ltr">{iqd(r.amount)}</td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="border-t-2 border-slate-300 bg-white">
            <td className={`${td} font-bold`} colSpan={6}>ما حقّقه منها (تقدير) — {d.internal.length} عمل</td>
            <td className={`${td} text-end font-extrabold text-[#0f2040]`} dir="ltr">{iqd(d.internalTotal)}</td>
          </tr>
          {/* (مراجعة 12-06) نفس الفلوس لا تنشاف بمجموعين بلا ما ننبّه */}
          {d.internalInTalla > 0 && (
            <tr data-testid="internal-in-talla"><td className={`${td} text-[11px] font-bold text-amber-800`} colSpan={7}>منها <b dir="ltr">{iqd(d.internalInTalla)}</b> فواتير «شغل داخل الشركة» داخلة أصلاً بـ«طلّع» (جزء «شغل داخلي» بالكارت) — لا تجمعها مرتين.</td></tr>
          )}
          <tr><td className={`${td} text-[11px] text-slate-500`} colSpan={7}>القيمة = المستلم + فاتورة «عمل داخل الشركة» (تقرير «الأعمال داخل الشركة» نفسه). تقدير — والباقي (غير الفواتير المحقّقة) لا يُضاف إلى «ما حقّقه» ولا يغيّر النسبة.</td></tr>
        </tfoot>
      </table>
    </div>
  )
}

const kindLabel: Record<MoneyItem['kind'], string> = { WORK: 'فاتورة حجز', FIX: 'تصحيح خطأ فني', GPS: 'تجديد GPS' }

/** «ولكل موظف»: الفلوس الي دخّلها هالفترة سطر سطر — نفس «دخّل لحد هسه». */
export function EmployeeMoneyList({ month, employeeId }: { month: string; employeeId: string }) {
  const d = useFetch<EmployeeMoney>(`/employee-stats/money-ranking/employee-details?month=${month}&employeeId=${encodeURIComponent(employeeId)}`)
  if (!d) return <p className="py-3 text-center text-xs text-slate-400">جاري التحميل…</p>
  if (d instanceof Error) return <p role="alert" className="text-xs text-rose-700">{d.message}</p>
  return (
    <div className="rounded-lg border border-slate-200 bg-slate-50/60 p-2 text-start" data-testid="employee-money">
      <p className="mb-1 text-xs font-bold text-[#0f2040]">💵 فلوس {d.name} في هذه الفترة</p>
      {d.items.length === 0 ? <p className="py-2 text-center text-xs text-slate-500">لا توجد أموال مسجّلة له في هذه الفترة.</p> : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[600px] text-xs">
            <thead className="text-slate-500"><tr><th className={th}>التاريخ</th><th className={th}>البند</th><th className={th}>الحجز</th><th className={th}>الزبون</th><th className={th}>دوره</th><th className={`${th} text-end`}>الفاتورة كاملة</th><th className={`${th} text-end`}>حصته</th></tr></thead>
            <tbody>
              {d.items.map((r, i) => (
                <tr key={i} className="border-t border-slate-200">
                  <td className={td} dir="ltr">{dayBaghdad(r.at)}</td>
                  <td className={td}>{kindLabel[r.kind]}</td>
                  <td className={td}>{r.code ? <BookingCodeChip code={r.code} className="font-mono font-bold" /> : '—'}</td>
                  <td className={td}>{r.customer || '—'}</td>
                  <td className={td}>{r.role}</td>
                  <td className={`${td} text-end text-slate-500`} dir="ltr">{r.kind === 'FIX' ? '—' : iqd(r.total)}</td>
                  <td className={`${td} text-end font-bold ${r.amount < 0 ? 'text-rose-700' : ''}`} dir="ltr">{r.amount < 0 ? '−' + iqd(-r.amount) : iqd(r.amount)}</td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr className="border-t-2 border-slate-300 bg-white">
                <td className={`${td} font-bold`} colSpan={6}>المجموع <small className="font-normal text-slate-500">= «ما أدخله حتى الآن»</small></td>
                <td className={`${td} text-end font-extrabold text-[#0f2040]`} dir="ltr">{iqd(d.total)}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
      <p className="mt-1 text-[11px] text-slate-400">حصته من كل فاتورة بحسب نسب «توزيع الأموال» (لليدر نسبته، والفنيون يتقاسمون نسبتهم)، مع تصحيحات الأخطاء الفنية وتجديدات الـGPS.</p>
    </div>
  )
}
