import { useEffect, useState } from 'react'
import Modal from '../ui/Modal'
import { notify } from '../ui/notify'
import { bookingStatusLabel } from '../bookingStatus'
import { photoRequestText, siteAlertsApi, timeOf, waNumber, type SiteAlert, type SitePhoto } from '../siteAlerts'

// ═══ 📸 بطاقة تنبيه ماتركس (ع 12-16) ═══
// «يبلغ الموظف المعني انو هذا الكادر حاليا طالع يشتغل… الان هوه بالموقع اطلب منهم صور… حته
// الموظف المعني يتواصل وي الكادر ويطلب منهم صور للشغل مالتهم». البطاقة نفسها بالتنبيه البارز
// وبشاشة «📸 الكادر بالموقع»: منو الكادر، وين، أزرار اتصال وواتساب برسالة جاهزة، والصور الي وصلت.

export default function SiteAlertCard({ a, onHandled, compact = false }: {
  a: SiteAlert
  onHandled?: () => void
  compact?: boolean
}) {
  const [busy, setBusy] = useState(false)
  const [photosOpen, setPhotosOpen] = useState(false)
  const onSite = a.kind === 'ON_SITE'
  const done = !!a.handledAt

  const handle = async () => {
    setBusy(true)
    try {
      await siteAlertsApi.handled(a.id)
      notify(onSite ? '✅ تمام — انسجّل إنك طلبت الصور' : '✅ تمام — انسجّل إنك اطّلعت', 'success')
      onHandled?.()
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر الحفظ')
      onHandled?.()
    } finally { setBusy(false) }
  }

  const contacts = a.crewContacts.filter((c) => c.phone)

  return (
    <div className={`rounded-2xl border-2 bg-white p-4 shadow-sm ${done ? 'border-slate-200 opacity-80' : onSite ? 'border-amber-300' : 'border-violet-300'}`}>
      <div className="flex flex-wrap items-center gap-2">
        <span className={`rounded-full px-2.5 py-0.5 text-xs font-black ${onSite ? 'bg-amber-100 text-amber-800' : 'bg-violet-100 text-violet-800'}`}>
          {onSite ? '📍 الكادر بالموقع' : '🏢 حجز جهة كبيرة'}
        </span>
        {onSite && a.keyword && <span className="rounded-full bg-violet-100 px-2 py-0.5 text-xs font-bold text-violet-800">🏢 جهة كبيرة · {a.keyword}</span>}
        <span className="font-mono text-sm font-bold text-brand-700">{a.code}</span>
        <span className="text-xs text-slate-500">{bookingStatusLabel(a.status)}</span>
        <span className="ms-auto text-xs text-slate-400">
          {onSite ? `وصلوا ${timeOf(a.signalAt ?? a.createdAt)}` : `انفرز ${timeOf(a.createdAt)}`}
        </span>
      </div>

      <p className="mt-2 text-base font-bold text-slate-800">
        {onSite ? <>👷 {a.crew || 'الكادر'} <span className="font-normal text-slate-500">هسه بموقع</span> </> : null}
        {a.customer || 'زبون'}
      </p>
      {!compact && a.address && <p className="mt-0.5 text-sm text-slate-500">📍 {a.address}</p>}
      {!onSite && a.keyword && <p className="mt-0.5 text-sm text-violet-700">انفرز بكلمة «{a.keyword}»{a.scheduledAt ? ` · موعده ${new Date(a.scheduledAt).toLocaleString('ar-IQ', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Asia/Baghdad' })}` : ''}</p>}

      {onSite && !done && (
        <p className="mt-2 rounded-xl bg-amber-50 px-3 py-2 text-sm font-bold text-amber-900">
          📸 تواصل ويا الكادر واطلب منهم صور الشغل
        </p>
      )}

      {onSite && contacts.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-2">
          {contacts.map((c) => (
            <span key={c.id} className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-slate-50 px-2 py-1 text-sm">
              <span className="font-bold text-slate-700">{c.isLeader ? '⭐ ' : ''}{c.name}</span>
              <a href={`tel:${c.phone}`} className="rounded-lg bg-sky-600 px-2 py-0.5 text-xs font-bold text-white hover:bg-sky-700" title="اتصال">📞 اتصل</a>
              <a href={`https://wa.me/${waNumber(c.phone!)}?text=${encodeURIComponent(photoRequestText(a))}`} target="_blank" rel="noreferrer"
                className="rounded-lg bg-emerald-600 px-2 py-0.5 text-xs font-bold text-white hover:bg-emerald-700" title="واتساب برسالة طلب الصور جاهزة">💬 واتساب</a>
            </span>
          ))}
        </div>
      )}
      {onSite && contacts.length === 0 && a.crewContacts.length > 0 && (
        <p className="mt-2 text-xs text-slate-500">ماكو رقم مسجّل للكادر — تواصل وياهم من مجموعة الشغل</p>
      )}

      <div className="mt-3 flex flex-wrap items-center gap-2">
        {a.photosTotal > 0 ? (
          <button onClick={() => setPhotosOpen(true)} className="rounded-xl bg-emerald-50 px-3 py-1.5 text-sm font-bold text-emerald-800 ring-1 ring-emerald-200 hover:bg-emerald-100">
            📷 {a.photosToday > 0 ? `وصلت ${a.photosToday} صورة اليوم` : `${a.photosTotal} صورة`} — شوفها
          </button>
        ) : onSite ? (
          <span className="rounded-xl bg-slate-50 px-3 py-1.5 text-sm text-slate-500 ring-1 ring-slate-200">📷 بعد ما وصلت صور</span>
        ) : null}
        {done ? (
          <span className="text-sm text-emerald-700">
            ✅ {onSite ? 'انطلبت الصور' : 'انشاف'}{a.handledByName ? ` — ${a.handledByName}` : ''} {timeOf(a.handledAt)}
            {a.handledNote ? ` · ${a.handledNote}` : ''}
          </span>
        ) : (
          <button onClick={() => void handle()} disabled={busy}
            className="ms-auto rounded-xl bg-brand-600 px-4 py-1.5 text-sm font-black text-white hover:bg-brand-700 disabled:opacity-50">
            {busy ? '…' : onSite ? '✅ طلبت الصور' : '✅ اطّلعت'}
          </button>
        )}
      </div>
      {photosOpen && <PhotosModal a={a} onClose={() => setPhotosOpen(false)} />}
    </div>
  )
}

function PhotosModal({ a, onClose }: { a: SiteAlert; onClose: () => void }) {
  const [photos, setPhotos] = useState<(SitePhoto & { url?: string })[] | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    let alive = true
    const urls: string[] = []
    siteAlertsApi.photos(a.bookingId)
      .then(async (list) => {
        if (!alive) return
        setPhotos(list)
        for (const p of list) {
          try {
            const url = await siteAlertsApi.photoUrl(a.bookingId, p.id)
            urls.push(url)
            if (!alive) return
            setPhotos((ps) => ps?.map((x) => (x.id === p.id ? { ...x, url } : x)) ?? null)
          } catch { /* صورة وحدة ما انفتحت — الباقي يكمل */ }
        }
      })
      .catch((e) => { if (alive) setErr(e instanceof Error ? e.message : 'تعذر جلب الصور') })
    return () => { alive = false; urls.forEach((u) => URL.revokeObjectURL(u)) }
  }, [a.bookingId])

  return (
    <Modal title={`📷 صور شغل الحجز ${a.code}`} onClose={onClose} size="lg">
      {err && <p className="text-red-600">{err}</p>}
      {!photos && !err && <p className="text-slate-400">جاري التحميل…</p>}
      {photos?.length === 0 && <p className="text-slate-500">ماكو صور بعد.</p>}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        {photos?.map((p) => (
          <figure key={p.id} className="overflow-hidden rounded-xl border border-slate-200 bg-slate-50">
            {p.url
              ? <a href={p.url} target="_blank" rel="noreferrer"><img src={p.url} alt="" className="h-40 w-full object-cover" /></a>
              : <div className="flex h-40 items-center justify-center text-slate-300">…</div>}
            <figcaption className="px-2 py-1 text-xs text-slate-600">
              {p.phase === 'BEFORE' ? 'قبل' : 'بعد'} · {new Date(p.createdAt).toLocaleString('ar-IQ', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Asia/Baghdad' })}
            </figcaption>
          </figure>
        ))}
      </div>
    </Modal>
  )
}
