import Modal from '../ui/Modal'
import { useCallback, useEffect, useState } from 'react'
import { apiRequest, api, type Service } from '../api'
import { askConfirm } from '../ui/dialogs'
import { swallow } from '../utils/swallow'
import { BTN_DANGER_SOFT } from '../ui/classes'

// (DRY 11-02) چانت مكتوبة جوّا كل نموذج بهالملف
const inp = 'w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm'

// ═══ «📱 تطبيق الزبائن» — قرار (ع) 10-14 ═══
// المالك يدير الي يشوفه الزبون بالتطبيق: العروض وصور الأعمال (يدوي، أو
// ماتركس يقترح مسودة والمالك يوافق قبل النشر)، ويشوف حسابات الزبائن
// ومحادثاتهم ويّا ماتركس.

interface Promo { id: string; kind: 'offer' | 'work' | 'service'; title: string; body: string | null; hasImage: boolean; serviceId: string | null; active: boolean; ord: number; discountPercent: number | null; source: string; createdAt: string }
interface CAccount { id: string; username: string; name: string; phone: string; email: string; verified: boolean; messages: number; bookings: number; lastChatAt: string | null; createdAt: string }
interface CMsg { id: string; role: 'user' | 'matrix'; content: string; bookingCode?: string; createdAt: string }

const KIND: Record<Promo['kind'], string> = { offer: '🎁 عرض', work: '🏗️ من أعمالنا', service: '🛠️ خدمة مميزة' }
const empty = { kind: 'offer' as Promo['kind'], title: '', body: '', serviceId: '', active: true, ord: 0, discountPercent: '' }

export default function CustomerAppAdminPage() {
  const [tab, setTab] = useState<'content' | 'services' | 'branches' | 'ratings' | 'accounts' | 'partners'>('content')
  const [promos, setPromos] = useState<Promo[] | null>(null)
  const [services, setServices] = useState<Service[]>([])
  const [edit, setEdit] = useState<(typeof empty & { id?: string }) | null>(null)
  const [file, setFile] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const [accounts, setAccounts] = useState<CAccount[] | null>(null)
  const [chatOf, setChatOf] = useState<CAccount | null>(null)
  const [chat, setChat] = useState<CMsg[] | null>(null)

  const load = useCallback(() => {
    apiRequest<Promo[]>('/customer-app/promos').then(setPromos).catch((e) => { setMsg(e.message); setPromos([]) })
  }, [])
  useEffect(() => { load(); api.getServices().then(setServices).catch(swallow) }, [load])
  useEffect(() => { if (tab === 'accounts' && !accounts) apiRequest<CAccount[]>('/customer-app/accounts').then(setAccounts).catch(() => setAccounts([])) }, [tab, accounts])
  useEffect(() => { if (chatOf) apiRequest<CMsg[]>(`/customer-app/accounts/${chatOf.id}/chat`).then(setChat).catch(() => setChat([])) }, [chatOf])

  const save = async () => {
    if (!edit) return
    setBusy(true); setMsg('')
    try {
      const body = JSON.stringify({ ...edit, serviceId: edit.serviceId || null, body: edit.body || null, discountPercent: Number(edit.discountPercent) > 0 ? Math.min(90, Number(edit.discountPercent)) : null })
      let id = edit.id
      if (id) await apiRequest(`/customer-app/promos/${id}`, { method: 'PUT', body })
      else id = (await apiRequest<{ id: string }>('/customer-app/promos', { method: 'POST', body })).id
      if (file && id) {
        await api.uploadCustomerPromoImage(id, file)
      }
      setEdit(null); setFile(null); load()
    } catch (e) { setMsg(e instanceof Error ? e.message : 'خطأ') } finally { setBusy(false) }
  }
  const toggle = async (p: Promo) => {
    await apiRequest(`/customer-app/promos/${p.id}`, { method: 'PUT', body: JSON.stringify({ ...p, active: !p.active }) }).catch((e) => setMsg(e.message))
    load()
  }
  const remove = async (p: Promo) => {
    if (!(await askConfirm(`تحذف «${p.title}» من التطبيق؟`))) return
    await apiRequest(`/customer-app/promos/${p.id}`, { method: 'DELETE' }).catch((e) => setMsg(e.message))
    load()
  }
  const suggest = async () => {
    setBusy(true); setMsg('')
    try { await apiRequest('/customer-app/promos/suggest', { method: 'POST' }); load(); setMsg('ماتركس كتب مسودة عرض — راجعها وانشرها إذا تعجبك ✓') }
    catch (e) { setMsg(e instanceof Error ? e.message : 'خطأ') } finally { setBusy(false) }
  }

  const live = (promos ?? []).filter((p) => p.active).length
  const drafts = (promos ?? []).filter((p) => !p.active).length
  return (
    <div dir="rtl" className="w-full space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-sky-100 bg-gradient-to-l from-sky-50 to-white p-5 shadow-sm">
        <div>
          <h1 className="text-2xl font-black text-[#0f2040]">📱 تطبيق الزبائن</h1>
          <p className="text-sm text-slate-500">ما يراه الزبون في التطبيق: العروض وصور أعمالنا — وماتركس هو الذي يرد عليه ويسجّل حجوزاته.</p>
        </div>
        <div className="flex gap-2 text-center text-xs">
          <span className="rounded-xl bg-emerald-50 px-3 py-2 text-emerald-700"><b className="block text-lg">{live}</b>منشور</span>
          <span className="rounded-xl bg-amber-50 px-3 py-2 text-amber-700"><b className="block text-lg">{drafts}</b>مسودة</span>
        </div>
      </div>

      <MailStatus />

      <div className="inline-flex gap-1.5 rounded-2xl border border-slate-200 bg-white p-1.5 shadow-sm">
        {([['content', '🎁 العروض والأعمال'], ['services', '🛠️ الخدمات بالتطبيق'], ['branches', '🏢 الفروع'], ['ratings', '⭐ التقييمات'], ['accounts', '👥 الزبائن ومحادثاتهم'], ['partners', '📰 شركاء البروشور']] as const).map(([k, l]) => (
          <button key={k} onClick={() => setTab(k)} className={`rounded-xl px-4 py-2 text-xs font-extrabold ${tab === k ? 'bg-[#0f2040] text-white' : 'text-slate-600'}`}>{l}</button>
        ))}
      </div>
      {msg && <p className="rounded-xl bg-sky-50 px-3 py-2 text-sm text-sky-800">{msg}</p>}

      {tab === 'content' && (
        <>
          <div className="flex flex-wrap gap-2">
            <button onClick={() => { setEdit({ ...empty }); setFile(null) }} className="rounded-xl bg-emerald-700 px-4 py-2 text-sm font-bold text-white">+ عرض / عمل جديد</button>
            <button disabled={busy} onClick={suggest} className="rounded-xl border border-violet-300 bg-violet-50 px-4 py-2 text-sm font-bold text-violet-700 disabled:opacity-50">👁️ ماتركس يقترح عرض</button>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {promos === null && <div className="h-40 animate-pulse rounded-2xl bg-slate-100" />}
            {promos?.length === 0 && <p className="rounded-2xl bg-white p-6 text-center text-slate-400 shadow-sm sm:col-span-2 xl:col-span-3">لا يوجد محتوى بعد — أضف أول عرض، أو دع ماتركس يقترح.</p>}
            {promos?.map((p) => (
              <article key={p.id} className={`overflow-hidden rounded-2xl border bg-white shadow-sm ${p.active ? 'border-emerald-200' : 'border-amber-200'}`}>
                {p.hasImage ? <img src={api.customerPromoImageUrl(p.id)} alt="" className="h-36 w-full object-cover" /> : <div className="grid h-24 place-items-center bg-slate-50 text-3xl">{p.kind === 'work' ? '🏗️' : '🎁'}</div>}
                <div className="p-3">
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                    <span className="rounded-md bg-slate-100 px-2 py-0.5">{KIND[p.kind]}</span>
                    <span className={`rounded-md px-2 py-0.5 font-bold ${p.active ? 'bg-emerald-50 text-emerald-700' : 'bg-amber-50 text-amber-700'}`}>{p.active ? 'منشور' : 'مسودة'}</span>
                    {p.discountPercent ? <span className="rounded-md bg-amber-100 px-2 py-0.5 font-bold text-amber-800">{p.discountPercent}% خصم</span> : null}
                    {p.source === 'matrix' && <span className="rounded-md bg-violet-50 px-2 py-0.5 text-violet-700">👁️ اقتراح ماتركس</span>}
                  </div>
                  <p className="mt-1.5 font-extrabold text-[#0f2040]">{p.title}</p>
                  {p.body && <p className="mt-0.5 line-clamp-3 text-xs text-slate-500">{p.body}</p>}
                  <div className="mt-2 flex gap-1.5">
                    <button onClick={() => toggle(p)} className={`rounded-lg px-3 py-1 text-xs font-bold ${p.active ? 'border border-slate-300 text-slate-600' : 'bg-emerald-700 text-white'}`}>{p.active ? 'إخفاء' : 'نشر'}</button>
                    <button onClick={() => { setEdit({ id: p.id, kind: p.kind, title: p.title, body: p.body ?? '', serviceId: p.serviceId ?? '', active: p.active, ord: p.ord, discountPercent: p.discountPercent ? String(p.discountPercent) : '' }); setFile(null) }} className="rounded-lg border border-slate-300 px-3 py-1 text-xs text-[#2c5aad]">تعديل</button>
                    <button onClick={() => remove(p)} className={BTN_DANGER_SOFT}>حذف</button>
                  </div>
                </div>
              </article>
            ))}
          </div>
        </>
      )}

      {tab === 'services' && <ServicesTab />}
      {tab === 'branches' && <BranchesTab />}
      {tab === 'ratings' && <RatingsTab />}
      {tab === 'partners' && <PartnersTab />}

      {tab === 'accounts' && (
        <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white shadow-sm">
          <table className="w-full min-w-[760px] text-sm">
            <thead className="bg-slate-50 text-xs text-slate-500"><tr>{['الزبون', 'اسم المستخدم', 'الهاتف', 'الإيميل', 'رسائل', 'حجوزات من التطبيق', 'سجّل', ''].map((h, i) => <th key={i} className="p-3 text-right">{h}</th>)}</tr></thead>
            <tbody>
              {accounts === null && <tr><td colSpan={8} className="p-6 text-center text-slate-400">جاري التحميل…</td></tr>}
              {accounts?.length === 0 && <tr><td colSpan={8} className="p-6 text-center text-slate-400">لم يسجّل أي زبون في التطبيق بعد.</td></tr>}
              {accounts?.map((a) => (
                <tr key={a.id} className="border-t border-slate-100">
                  <td className="p-3 font-bold text-[#0f2040]">{a.name}{!a.verified && <span className="mr-1 text-[10px] text-amber-600">(ما أكّد إيميله)</span>}</td>
                  <td className="p-3 text-xs" dir="ltr">@{a.username}</td>
                  <td className="p-3 text-xs" dir="ltr">{a.phone}</td>
                  <td className="p-3 text-xs" dir="ltr">{a.email}</td>
                  <td className="p-3 tabular-nums">{a.messages}</td>
                  <td className="p-3 tabular-nums">{a.bookings}</td>
                  <td className="p-3 text-xs text-slate-500">{new Date(a.createdAt).toLocaleDateString('ar-IQ')}</td>
                  <td className="p-3">{a.messages > 0 && <button onClick={() => { setChat(null); setChatOf(a) }} className="rounded-lg border border-slate-300 px-2.5 py-1 text-xs font-bold text-[#2c5aad]">💬 المحادثة</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {edit && (
        <Modal title={<>{edit.id ? 'تعديل' : 'إضافة'} للتطبيق</>} onClose={() => setEdit(null)} size="md" busy={busy} bodyClassName="space-y-3 p-5">
            <label className="block text-xs text-slate-500">النوع
              <select className={`${inp} mt-1`} value={edit.kind} onChange={(e) => setEdit({ ...edit, kind: e.target.value as Promo['kind'] })}>
                <option value="offer">🎁 عرض (بالبانر المتحرك)</option><option value="work">🏗️ من أعمالنا (صورة عمل منجز)</option><option value="service">🛠️ خدمة مميزة</option>
              </select>
            </label>
            <label className="block text-xs text-slate-500">العنوان<input className={`${inp} mt-1`} value={edit.title} onChange={(e) => setEdit({ ...edit, title: e.target.value })} /></label>
            <label className="block text-xs text-slate-500">الوصف<textarea rows={3} className={`${inp} mt-1`} value={edit.body} onChange={(e) => setEdit({ ...edit, body: e.target.value })} /></label>
            <label className="block text-xs text-slate-500">الخدمة المرتبطة (اختياري)
              <select className={`${inp} mt-1`} value={edit.serviceId} onChange={(e) => setEdit({ ...edit, serviceId: e.target.value })}>
                <option value="">—</option>{services.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
              </select>
            </label>
            <label className="block text-xs text-slate-500">الصورة {edit.id && '(اتركها إذا ما تريد تغيّرها)'}<input type="file" accept="image/jpeg,image/png,image/webp" className="mt-1 block text-sm" onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></label>
            <div className="flex items-center gap-4">
              <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={edit.active} onChange={(e) => setEdit({ ...edit, active: e.target.checked })} /> منشور بالتطبيق</label>
              <label className="flex items-center gap-2 text-xs text-slate-500">خصم %<input type="number" min={0} max={90} className="w-16 rounded-lg border border-slate-300 px-2 py-1" value={edit.discountPercent} onChange={(e) => setEdit({ ...edit, discountPercent: e.target.value })} /></label>
              <label className="flex items-center gap-2 text-xs text-slate-500">الترتيب<input type="number" className="w-16 rounded-lg border border-slate-300 px-2 py-1" value={edit.ord} onChange={(e) => setEdit({ ...edit, ord: Number(e.target.value) || 0 })} /></label>
            </div>
            <div className="flex gap-2 pt-1">
              <button disabled={busy || !edit.title.trim()} onClick={save} className="flex-1 rounded-xl bg-[#0f2040] py-2.5 font-bold text-white disabled:opacity-50">{busy ? '…' : 'حفظ'}</button>
              <button onClick={() => setEdit(null)} className="rounded-xl border border-slate-300 px-4">إلغاء</button>
            </div>
        </Modal>
      )}

      {chatOf && (
        <Modal title={<>💬 {chatOf.name} ويّا ماتركس</>} onClose={() => setChatOf(null)} size="lg" bodyClassName="bg-slate-50 p-4">
            <div className="max-h-[70vh] space-y-2 overflow-y-auto">
              {chat === null && <p className="text-center text-slate-400">…</p>}
              {chat?.map((m) => (
                <div key={m.id} className={`flex ${m.role === 'user' ? 'justify-start' : 'justify-end'}`}>
                  <div className={`max-w-[85%] rounded-2xl px-3 py-2 text-sm whitespace-pre-wrap ${m.role === 'user' ? 'bg-[#0f2040] text-white' : 'bg-white text-slate-800 shadow-sm'}`}>
                    {m.content}{m.bookingCode && <span className="mt-1 block text-xs font-bold text-emerald-600">✅ حجز {m.bookingCode}</span>}
                    <span className="mt-0.5 block text-[10px] opacity-60">{new Date(m.createdAt).toLocaleString('ar-IQ')}</span>
                  </div>
                </div>
              ))}
            </div>
        </Modal>
      )}
    </div>
  )
}

// ═══ بطاقة كل خدمة بالتطبيق: صورة، وصف، مميزات، «يبدأ من»، ظاهرة ═══
interface SCard { id: string; name: string; description: string | null; features: { icon: string; text: string }[]; priceFrom: number | null; hasImage: boolean; visible: boolean; ord: number; rating: number | null; ratingCount: number }

function ServicesTab() {
  const [rows, setRows] = useState<SCard[] | null>(null)
  const [edit, setEdit] = useState<(SCard & { priceText: string }) | null>(null)
  const [file, setFile] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const [ver, setVer] = useState(0)
  const load = useCallback(() => { apiRequest<SCard[]>('/customer-app/services').then(setRows).catch((e) => { setMsg(e.message); setRows([]) }) }, [])
  useEffect(load, [load])
  const save = async () => {
    if (!edit) return
    setBusy(true); setMsg('')
    try {
      await apiRequest(`/customer-app/services/${edit.id}`, { method: 'PUT', body: JSON.stringify({
        description: edit.description || null, features: edit.features.filter((f) => f.text.trim()),
        priceFrom: Number(edit.priceText.replace(/,/g, '')) > 0 ? Number(edit.priceText.replace(/,/g, '')) : null, visible: edit.visible, ord: edit.ord, color: null,
      }) })
      if (file) await api.uploadCustomerServiceImage(edit.id, file)
      setEdit(null); setFile(null); setVer((v) => v + 1); load()
    } catch (e) { setMsg(e instanceof Error ? e.message : 'خطأ') } finally { setBusy(false) }
  }
  return (
    <div className="space-y-3">
      <p className="text-sm text-slate-500">تظهر كل خدمة في التطبيق بصورتها ووصفها ومميزاتها. ولا يظهر «يبدأ من» إلا إذا كتبته. ويأتي التقييم من تقييمات الزبائن الحقيقية.</p>
      {msg && <p className="rounded-xl bg-rose-50 px-3 py-2 text-sm text-rose-700">{msg}</p>}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        {rows === null && <div className="h-40 animate-pulse rounded-2xl bg-slate-100" />}
        {rows?.map((s) => (
          <button key={s.id} onClick={() => { setEdit({ ...s, features: [...s.features, ...Array(Math.max(0, 4 - s.features.length)).fill(null).map(() => ({ icon: '', text: '' }))], priceText: s.priceFrom ? String(s.priceFrom) : '' }); setFile(null) }}
            className={`overflow-hidden rounded-2xl border bg-white text-right shadow-sm ${s.visible ? 'border-slate-200' : 'border-dashed border-slate-300 opacity-60'}`}>
            {s.hasImage ? <img src={`${api.customerServiceImageUrl(s.id)}?v=${ver}`} alt="" className="h-28 w-full object-cover" /> : <div className="grid h-28 place-items-center bg-slate-50 text-xs text-slate-400">بلا صورة — اضغط وارفع صورة</div>}
            <div className="p-3">
              <p className="font-extrabold text-[#0f2040]">{s.name}</p>
              <p className="mt-0.5 text-[11px] text-slate-500">{s.visible ? 'ظاهرة' : 'مخفية'} · {s.features.length} مميزات{s.priceFrom ? ` · يبدأ من ${s.priceFrom.toLocaleString('en-US')}` : ''}{s.ratingCount ? ` · ⭐ ${s.rating} (${s.ratingCount})` : ''}</p>
            </div>
          </button>
        ))}
      </div>
      {edit && (
        <Modal title={<>🛠️ {edit.name} بالتطبيق</>} onClose={() => setEdit(null)} size="md" busy={busy} bodyClassName="space-y-3 p-5">
            <label className="block text-xs text-slate-500">الصورة<input type="file" accept="image/jpeg,image/png,image/webp" className="mt-1 block text-sm" onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></label>
            <label className="block text-xs text-slate-500">الوصف<textarea rows={3} className={`${inp} mt-1`} value={edit.description ?? ''} onChange={(e) => setEdit({ ...edit, description: e.target.value })} placeholder="نوفر أحدث أنظمة … مع تركيب احترافي وضمان شامل" /></label>
            <div className="text-xs text-slate-500">المميزات (أيقونة + نص)
              {edit.features.map((f, i) => (
                <div key={i} className="mt-1 flex gap-1.5">
                  <input className="w-14 rounded-xl border border-slate-300 px-2 py-2 text-center text-sm" placeholder="🛡️" value={f.icon} onChange={(e) => setEdit({ ...edit, features: edit.features.map((x, j) => (j === i ? { ...x, icon: e.target.value } : x)) })} />
                  <input className={inp} placeholder="مثلاً: ضمان معتمد" value={f.text} onChange={(e) => setEdit({ ...edit, features: edit.features.map((x, j) => (j === i ? { ...x, text: e.target.value } : x)) })} />
                </div>
              ))}
            </div>
            <label className="block text-xs text-slate-500">تبدأ الأسعار من (دينار — اتركه فارغ إذا ما تريد يطلع سعر)<input inputMode="numeric" dir="ltr" className={`${inp} mt-1`} value={edit.priceText} onChange={(e) => setEdit({ ...edit, priceText: e.target.value.replace(/[^\d,]/g, '') })} /></label>
            <div className="flex items-center gap-4">
              <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={edit.visible} onChange={(e) => setEdit({ ...edit, visible: e.target.checked })} /> ظاهرة بالتطبيق</label>
              <label className="flex items-center gap-2 text-xs text-slate-500">الترتيب<input type="number" className="w-16 rounded-lg border border-slate-300 px-2 py-1" value={edit.ord} onChange={(e) => setEdit({ ...edit, ord: Number(e.target.value) || 0 })} /></label>
            </div>
            <div className="flex gap-2 pt-1">
              <button disabled={busy} onClick={save} className="flex-1 rounded-xl bg-[#0f2040] py-2.5 font-bold text-white disabled:opacity-50">{busy ? '…' : 'حفظ'}</button>
              <button onClick={() => setEdit(null)} className="rounded-xl border border-slate-300 px-4">إلغاء</button>
            </div>
        </Modal>
      )}
    </div>
  )
}

interface Branch { id: string; name: string; address: string | null; phone: string | null; mapUrl: string | null; ord: number }
function BranchesTab() {
  const [rows, setRows] = useState<Branch[] | null>(null)
  const [edit, setEdit] = useState<Partial<Branch> | null>(null)
  const [msg, setMsg] = useState('')
  const [busy, setBusy] = useState(false) // (دازاي 11-15) قفل الحفظ المزدوج — الزر ينقفل لحد ما يرجع الجواب
  const load = useCallback(() => { apiRequest<Branch[]>('/customer-app/branches').then(setRows).catch(() => setRows([])) }, [])
  useEffect(load, [load])
  const save = async () => {
    if (!edit?.name?.trim() || busy) return
    setBusy(true)
    try {
      await apiRequest(edit.id ? `/customer-app/branches/${edit.id}` : '/customer-app/branches', { method: edit.id ? 'PUT' : 'POST', body: JSON.stringify({ ord: 0, ...edit }) })
      setEdit(null); load()
    } catch (e) { setMsg(e instanceof Error ? e.message : 'خطأ') } finally { setBusy(false) }
  }
  const del = async (b: Branch) => { if ((await askConfirm(`تحذف فرع «${b.name}» من التطبيق؟`))) { await apiRequest(`/customer-app/branches/${b.id}`, { method: 'DELETE' }).catch(swallow); load() } }
  return (
    <div className="space-y-3">
      <button onClick={() => setEdit({})} className="rounded-xl bg-emerald-700 px-4 py-2 text-sm font-bold text-white">+ فرع</button>
      {msg && <p className="text-sm text-rose-700">{msg}</p>}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {rows?.length === 0 && <p className="text-sm text-slate-400">لا توجد فروع — أضفها لتظهر للزبون في «فروعنا».</p>}
        {rows?.map((b) => (
          <div key={b.id} className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
            <p className="font-extrabold text-[#0f2040]">📍 {b.name}</p>
            {b.address && <p className="text-xs text-slate-500">{b.address}</p>}
            {b.phone && <p className="text-xs text-slate-500" dir="ltr">{b.phone}</p>}
            <div className="mt-2 flex gap-1.5"><button onClick={() => setEdit(b)} className="rounded-lg border border-slate-300 px-3 py-1 text-xs text-[#2c5aad]">تعديل</button><button onClick={() => del(b)} className={BTN_DANGER_SOFT}>حذف</button></div>
          </div>
        ))}
      </div>
      {edit && (
        <Modal title={<>{edit.id ? 'تعديل فرع' : 'فرع جديد'}</>} onClose={() => setEdit(null)} size="md" busy={busy} bodyClassName="space-y-3 p-5">
            {(['name', 'address', 'phone', 'mapUrl'] as const).map((k) => (
              <label key={k} className="block text-xs text-slate-500">{{ name: 'اسم الفرع', address: 'العنوان', phone: 'الهاتف', mapUrl: 'رابط الخريطة (كوكل ماب)' }[k]}
                <input className={`${inp} mt-1`} dir={k === 'name' || k === 'address' ? 'rtl' : 'ltr'} value={(edit[k] as string) ?? ''} onChange={(e) => setEdit({ ...edit, [k]: e.target.value })} /></label>
            ))}
            <div className="flex gap-2"><button onClick={save} disabled={busy} className="flex-1 rounded-xl bg-[#0f2040] py-2.5 font-bold text-white disabled:opacity-50">حفظ</button><button onClick={() => setEdit(null)} className="rounded-xl border border-slate-300 px-4">إلغاء</button></div>
        </Modal>
      )}
    </div>
  )
}

interface Rating { code: string; customer: string; service: string; tech: string | null; stars: number; comment: string | null; createdAt: string }
function RatingsTab() {
  const [rows, setRows] = useState<Rating[] | null>(null)
  useEffect(() => { apiRequest<Rating[]>('/customer-app/ratings').then(setRows).catch(() => setRows([])) }, [])
  const avg = rows?.length ? rows.reduce((a, r) => a + r.stars, 0) / rows.length : 0
  return (
    <div className="space-y-3">
      {rows && rows.length > 0 && <p className="text-sm text-slate-600">المعدّل العام <b className="text-amber-600">⭐ {avg.toFixed(1)}</b> من {rows.length} تقييم</p>}
      <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white shadow-sm">
        <table className="w-full min-w-[720px] text-sm">
          <thead className="bg-slate-50 text-xs text-slate-500"><tr>{['الحجز', 'الزبون', 'الخدمة', 'الفني', 'التقييم', 'الملاحظة', 'التاريخ'].map((h) => <th key={h} className="p-3 text-right">{h}</th>)}</tr></thead>
          <tbody>
            {rows?.length === 0 && <tr><td colSpan={7} className="p-6 text-center text-slate-400">لا توجد تقييمات بعد — يقيّم الزبون بعد انتهاء حجزه.</td></tr>}
            {rows?.map((r) => (
              <tr key={r.code + r.createdAt} className="border-t border-slate-100">
                <td className="p-3 font-mono text-xs">{r.code}</td><td className="p-3 font-bold">{r.customer}</td><td className="p-3 text-xs">{r.service}</td>
                <td className="p-3 text-xs">{r.tech ?? '—'}</td><td className="p-3 text-amber-500">{'★'.repeat(r.stars)}<span className="text-slate-200">{'★'.repeat(5 - r.stars)}</span></td>
                <td className="p-3 text-xs text-slate-600">{r.comment ?? '—'}</td><td className="p-3 text-xs text-slate-500">{new Date(r.createdAt).toLocaleDateString('ar-IQ')}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

// ═══ حالة إرسال رموز التأكيد (Gmail) + إيميل تجربة ═══
function MailStatus() {
  const [st, setSt] = useState<{ configured: boolean; from: string } | null>(null)
  const [to, setTo] = useState('')
  const [busy, setBusy] = useState(false)
  const [res, setRes] = useState<{ ok: boolean; msg: string } | null>(null)
  useEffect(() => { apiRequest<{ configured: boolean; from: string }>('/customer-app/mail-status').then(setSt).catch(swallow) }, [])
  const test = async () => {
    setBusy(true); setRes(null)
    try { await apiRequest('/customer-app/mail-test', { method: 'POST', body: JSON.stringify({ to }) }); setRes({ ok: true, msg: `أُرسل ✓ — راجع بريد ${to} الوارد (أو مجلد الرسائل غير المرغوبة)` }) }
    catch (e) { setRes({ ok: false, msg: e instanceof Error ? e.message : 'فشل' }) } finally { setBusy(false) }
  }
  if (!st) return null
  return (
    <div className={`rounded-2xl border p-4 text-sm ${st.configured ? 'border-emerald-200 bg-emerald-50/60' : 'border-amber-300 bg-amber-50'}`}>
      {st.configured
        ? <p className="font-bold text-emerald-800">✅ إرسال رموز التأكيد شغّال من <span dir="ltr">{st.from}</span></p>
        : <div className="text-amber-900"><p className="font-bold">⚠️ إرسال رموز التأكيد متوقف — ناقص إعدادات Gmail بملف .env على السيرفر</p>
            <p className="mt-1 text-xs">SMTP_HOST=smtp.gmail.com · SMTP_PORT=587 · SMTP_USER · SMTP_PASS (كلمة سر التطبيق) · MAIL_FROM — بعدها: docker compose up -d backend</p></div>}
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <input dir="ltr" value={to} onChange={(e) => setTo(e.target.value)} placeholder="email@example.com" className="rounded-xl border border-slate-300 bg-white px-3 py-1.5 text-sm" />
        <button disabled={busy || !to.includes('@')} onClick={test} className="rounded-xl bg-[#0f2040] px-4 py-1.5 text-sm font-bold text-white disabled:opacity-50">{busy ? '…' : '✉️ إرسال إيميل تجربة'}</button>
        {res && <span className={`text-xs font-bold ${res.ok ? 'text-emerald-700' : 'text-rose-700'}`}>{res.msg}</span>}
      </div>
    </div>
  )
}

// ═══ (دازاي 12-01) شركاء البروشور: مفتاح لكل شريك يرسل حجوزات «بانتظار التثبيت» ═══
interface Partner { id: string; name: string; keyHint: string; active: boolean; bookings: number; createdAt: string; lastUsedAt: string | null }
function PartnersTab() {
  const [rows, setRows] = useState<Partner[] | null>(null)
  const [name, setName] = useState('')
  const [newKey, setNewKey] = useState<string | null>(null)
  const [msg, setMsg] = useState('')
  const load = useCallback(() => { apiRequest<Partner[]>('/customer-app/partners').then(setRows).catch((e) => { setMsg(e.message); setRows([]) }) }, [])
  useEffect(() => { load() }, [load])
  const create = async () => {
    if (!name.trim()) return
    try {
      const r = await apiRequest<{ key: string }>('/customer-app/partners', { method: 'POST', body: JSON.stringify({ name }) })
      setNewKey(r.key); setName(''); load()
    } catch (e) { setMsg(e instanceof Error ? e.message : 'خطأ') }
  }
  const toggle = async (p: Partner) => {
    if (p.active && !(await askConfirm(`أتوقف مفتاح «${p.name}»؟ سيتوقف البروشور الخاص به عن إرسال الحجوزات (ويمكنك إعادته).`))) return
    await apiRequest(`/customer-app/partners/${p.id}`, { method: 'PUT', body: JSON.stringify({ active: !p.active }) }).catch((e) => setMsg(e.message))
    load()
  }
  return (
    <div className="space-y-4">
      <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
        <p className="text-sm text-slate-600">يأخذ كل شريك مفتاحاً. يرسل البروشور الخاص به الحجز فيصلنا في «بانتظار التثبيت» باسم المصدر «📰 بروشور». ولا يقرأ المفتاح أي بيانات من النظام — بل يسجّل الحجز ويرى أسماء الخدمات فقط. والشرح الكامل للمبرمج في الملف docs/partner-booking-api.md.</p>
        <div className="mt-3 flex gap-2">
          <input className={inp} placeholder="اسم الشريك (مثلاً: بروشور أحمد)" value={name} onChange={(e) => setName(e.target.value)} />
          <button onClick={create} className="shrink-0 rounded-xl bg-slate-900 px-4 py-2 text-sm font-bold text-white">+ مفتاح جديد</button>
        </div>
        {msg && <p className="mt-2 text-sm text-rose-600">{msg}</p>}
        {newKey && (
          <div className="mt-3 rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm">
            <p className="font-bold text-amber-800">⚠️ انسخ المفتاح الآن — لن يُعرض مرة أخرى:</p>
            <code dir="ltr" className="mt-2 block break-all rounded bg-white p-2 text-xs">{newKey}</code>
            <button onClick={() => { navigator.clipboard.writeText(newKey).catch(swallow) }} className="mt-2 rounded-lg border border-amber-400 px-3 py-1 text-xs font-bold">📋 نسخ</button>
          </div>
        )}
      </div>
      <div className="overflow-x-auto rounded-2xl border border-slate-200 bg-white shadow-sm">
        <table className="w-full min-w-[600px] text-sm">
          <thead className="bg-slate-50 text-xs text-slate-500"><tr>{['الشريك', 'المفتاح', 'حجوزات', 'آخر استعمال', 'الحالة', ''].map((h, i) => <th key={i} className="p-3 text-right">{h}</th>)}</tr></thead>
          <tbody>
            {rows === null ? <tr><td colSpan={6} className="p-4 text-center text-slate-400">جاري التحميل…</td></tr>
              : rows.length === 0 ? <tr><td colSpan={6} className="p-4 text-center text-slate-400">لا يوجد شركاء بعد</td></tr>
              : rows.map((p) => (
                <tr key={p.id} className="border-t border-slate-100">
                  <td className="p-3 font-bold">{p.name}</td>
                  <td className="p-3" dir="ltr"><code className="text-xs">bp_{p.keyHint}</code></td>
                  <td className="p-3">{p.bookings}</td>
                  <td className="p-3 text-slate-500">{p.lastUsedAt ? new Date(p.lastUsedAt).toLocaleString('ar-IQ') : '—'}</td>
                  <td className="p-3">{p.active ? <span className="text-emerald-700">✅ شغّال</span> : <span className="text-slate-400">⏸️ موقوف</span>}</td>
                  <td className="p-3"><button onClick={() => toggle(p)} className={p.active ? BTN_DANGER_SOFT : 'rounded-lg border px-3 py-1 text-xs'}>{p.active ? 'إيقاف' : 'تشغيل'}</button></td>
                </tr>
              ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
