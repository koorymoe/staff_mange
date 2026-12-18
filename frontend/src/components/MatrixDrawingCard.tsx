import { useEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { api, ensureFileToken, fileUrl, type MatrixDrawing, type MatrixDrawingFormat } from '../api'
import './MatrixDrawingCard.css'

// ═══ 📐 بطاقة رسمة ماتركس (ع 12-17) ═══
// ماتركس يرجّع رمز [[drawing:…]] والبطاقة تجيب الرسمة: أوراق A3 (SVG بخط تجوال وشعار الشركة مضمّنين)
// بتبويبات، تكبير بحجم كامل، تنزيل SVG و DXF (أوتوكاد)، وطباعة PDF A3 أفقي. والصورة التصورية تنعرض كصورة.
// (ع 12-18) «المصممة تريد الرسم بصيغ برامج التصميم»: صف صيغ — IFC (ريفت/أرشيكاد/سكتشاب)،
// OBJ (ثري دي ماكس/بلندر)، draw.io (يتعدّل، ومنه Visio) — حسب نوع الرسمة. نفس البطاقة تطلع بكمال.
// الـSVG ينعرض بـ<img> من Blob — المتصفح ما ينفّذ سكربت بصورة، فالعرض آمن حتى لو المحتوى غريب.

const KIND: Record<MatrixDrawing['kind'], { icon: string; label: string }> = {
  electrical: { icon: '⚡', label: 'مخطط كهرباء' },
  floorplan: { icon: '🏠', label: 'مخطط معماري' },
  network: { icon: '🌐', label: 'مخطط شبكة' },
  render: { icon: '🎨', label: 'صورة تصورية' },
}

const FORMATS: Record<MatrixDrawingFormat, { icon: string; label: string; apps: string; ext: string }> = {
  dxf: { icon: '📐', label: 'DXF', apps: 'أوتوكاد وكل برامج الكاد', ext: 'dxf' },
  ifc: { icon: '🏗️', label: 'IFC', apps: 'ريفت · أرشيكاد · سكتشاب', ext: 'ifc' },
  obj: { icon: '🧊', label: 'OBJ ثلاثي', apps: 'ثري دي ماكس · بلندر · لومين', ext: 'zip' },
  drawio: { icon: '🔗', label: 'draw.io', apps: 'يتعدّل · ومنه Visio', ext: 'drawio' },
}

function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  setTimeout(() => {
    a.remove()
    URL.revokeObjectURL(url)
  }, 4000)
}


export default function MatrixDrawingCard({ id }: { id: string }) {
  const [d, setD] = useState<MatrixDrawing | null>(null)
  const [err, setErr] = useState('')
  const [sheet, setSheet] = useState(0)
  const [big, setBig] = useState(false)
  const [busy, setBusy] = useState('')
  const [, setTok] = useState('')
  const printRef = useRef<HTMLIFrameElement | null>(null)

  useEffect(() => {
    let alive = true
    api.getMatrixDrawing(id)
      .then(async (r) => {
        if (r.fileUrl) {
          const t = await ensureFileToken()
          if (alive) setTok(t)
        }
        if (alive) setD(r)
      })
      .catch((e: unknown) => { if (alive) setErr(e instanceof Error ? e.message : 'تعذر جلب الرسمة') })
    return () => { alive = false }
  }, [id])

  // روابط Blob للأوراق — تنمسح وية البطاقة
  const urls = useMemo(() => (d?.sheets ?? []).map((s) => URL.createObjectURL(new Blob([s], { type: 'image/svg+xml' }))), [d])
  useEffect(() => () => urls.forEach((u) => URL.revokeObjectURL(u)), [urls])
  useEffect(() => () => { printRef.current?.remove() }, [])

  if (err) return <div className="mxd-card mxd-card--err">📐 {err}</div>
  if (!d) return <div className="mxd-card mxd-card--wait"><span className="mxd-spin" /> يجهّز الرسمة…</div>

  const k = KIND[d.kind] ?? KIND.floorplan
  // اسم ملف لاتيني (AMU-…): أسماء الملفات العربية تنقلب «download» ببعض المتصفحات وتتعب الأوتوكاد
  const name = `AMU-${d.kind}-${d.id.slice(0, 8)}`
  const isRender = d.kind === 'render'
  const src = isRender ? fileUrl(d.fileUrl) : urls[Math.min(sheet, urls.length - 1)]

  const formats: MatrixDrawingFormat[] = d.formats ?? (d.hasDxf ? ['dxf'] : [])
  const download = async (f: MatrixDrawingFormat) => {
    setBusy(f)
    try {
      saveBlob(await api.downloadMatrixDrawing(d.id, f), `${name}${f === 'obj' ? '-3d' : ''}.${FORMATS[f].ext}`)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذر تنزيل الملف')
    } finally {
      setBusy('')
    }
  }
  const downloadSVG = () => {
    if (!d.sheets[sheet]) return
    saveBlob(new Blob([d.sheets[sheet]], { type: 'image/svg+xml' }), `${name}${d.sheets.length > 1 ? `-${sheet + 1}` : ''}.svg`)
  }
  const downloadImage = async () => {
    setBusy('img')
    try {
      const res = await fetch(src)
      const blob = await res.blob()
      saveBlob(blob, `${name}.${blob.type.includes('jpeg') ? 'jpg' : 'png'}`)
    } finally {
      setBusy('')
    }
  }
  // طباعة/PDF: كل الأوراق A3 أفقي، ورقة بصفحة
  const print = () => {
    printRef.current?.remove()
    const f = document.createElement('iframe')
    f.setAttribute('aria-hidden', 'true')
    f.style.cssText = 'position:fixed;width:0;height:0;border:0;inset-inline-start:-9999px'
    document.body.appendChild(f)
    printRef.current = f
    const doc = f.contentDocument
    if (!doc) return
    doc.open()
    doc.write(`<!doctype html><html><head><title>${name}</title><style>@page{size:A3 landscape;margin:0}html,body{margin:0}img{display:block;width:420mm;height:297mm;page-break-after:always;break-after:page}img:last-child{page-break-after:auto;break-after:auto}</style></head><body>${urls.map((u) => `<img src="${u}">`).join('')}</body></html>`)
    doc.close()
    const imgs = Array.from(doc.images)
    Promise.all(imgs.map((im) => (im.complete ? Promise.resolve() : new Promise((r) => { im.onload = im.onerror = r })))).then(() => {
      f.contentWindow?.focus()
      f.contentWindow?.print()
    })
  }

  return (
    <div className="mxd-card">
      <div className="mxd-head">
        <span className="mxd-kind">{k.icon} {k.label}</span>
        <b className="mxd-title">{d.title}</b>
      </div>
      {!isRender && d.sheets.length > 1 && (
        <div className="mxd-tabs" role="tablist">
          {d.sheets.map((_, i) => (
            <button key={i} type="button" role="tab" aria-selected={i === sheet} className={i === sheet ? 'is-on' : ''} onClick={() => setSheet(i)}>
              ورقة {i + 1}
            </button>
          ))}
        </div>
      )}
      <button type="button" className={`mxd-view ${isRender ? 'mxd-view--render' : ''}`} onClick={() => setBig(true)} title="فتح بحجم كامل">
        {src ? <img src={src} alt={d.title} loading="lazy" /> : <span className="mxd-spin" />}
      </button>
      {d.summary && <div className="mxd-sum">{d.summary.split('\n').map((l, i) => <p key={i}>{l}</p>)}</div>}
      {d.warnings.length > 0 && (
        <details className="mxd-warn">
          <summary>⚠️ تنبيهات المحرّك ({d.warnings.length})</summary>
          {d.warnings.map((w, i) => <p key={i}>{w}</p>)}
        </details>
      )}
      <div className="mxd-actions">
        <button type="button" onClick={() => setBig(true)}>🔍 تكبير</button>
        {isRender ? (
          <button type="button" onClick={downloadImage} disabled={busy === 'img'}>⬇️ تنزيل الصورة</button>
        ) : (
          <>
            <button type="button" onClick={print}>🖨️ طباعة / PDF</button>
            <button type="button" onClick={downloadSVG} title="إليستريتر · إنكسكيب · كورل">⬇️ SVG</button>
          </>
        )}
      </div>
      {!isRender && formats.length > 0 && (
        <div className="mxd-formats">
          <span>صيغ برامج التصميم:</span>
          {formats.map((f) => (
            <button key={f} type="button" onClick={() => void download(f)} disabled={busy === f} title={FORMATS[f].apps}>
              {busy === f ? '…' : `${FORMATS[f].icon} ${FORMATS[f].label}`}
              <small>{FORMATS[f].apps}</small>
            </button>
          ))}
        </div>
      )}
      {big && createPortal(
        <div className="mxd-full" dir="rtl" role="dialog" aria-modal="true" aria-label={d.title} onClick={() => setBig(false)}>
          <div className="mxd-full-bar" onClick={(e) => e.stopPropagation()}>
            <b>{d.title}</b>
            {!isRender && d.sheets.length > 1 && d.sheets.map((_, i) => (
              <button key={i} type="button" className={i === sheet ? 'is-on' : ''} onClick={() => setSheet(i)}>ورقة {i + 1}</button>
            ))}
            <button type="button" onClick={() => setBig(false)} aria-label="إغلاق">✕</button>
          </div>
          <div className="mxd-full-body" onClick={(e) => e.stopPropagation()}>
            <img src={src} alt={d.title} />
          </div>
        </div>,
        document.body,
      )}
    </div>
  )
}
