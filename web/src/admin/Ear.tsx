import { useEffect, useRef, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { PageHead } from '../ui/kit'
import './Ear.css'

// ═══ «👂 قاموس الأذن» — نقل VoiceTermsPage القديم بنفس شكله (دازاي 12-09) ═══
// الكلمات اللي الأذن لازم تكتبها صح، وتصحيحات «انسمعت غلط هيچ». الفرق عن القديم: «حذف» صار «شيل» بسبب
// (ماكو حذف بالنظام الجديد — يبقى بالسجل)، و«اسحب كلمات النظام» زر بدل الشغل المخفي، وبلا أسماء الموظفين.

type Source = 'SEED' | 'SYSTEM' | 'OWNER'
type Term = { id: string; term: string; meaning: string; category: string; source: Source }
type Fix = { id: string; wrong: string; right: string; source: Source }
type Lexicon = { terms: Term[]; fixes: Fix[]; total: number }
const SOURCES: Record<Source, [string, string]> = { OWNER: ['علّمتها انت', 'gold'], SYSTEM: ['من النظام', 'blue'], SEED: ['الورقة', 'gray'] }
const Badge = ({ source }: { source: Source }) => <span className={'ear-source ' + (SOURCES[source]?.[1] ?? 'gray')}>{SOURCES[source]?.[0] ?? source}</span>

export default function Ear() {
  const [term, setTerm] = useState('')
  const [heardAs, setHeardAs] = useState('')
  const [meaning, setMeaning] = useState('')
  const [tab, setTab] = useState<'terms' | 'fixes'>('terms')
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [source, setSource] = useState<'' | Source>('')
  const [data, setData] = useState<Lexicon | null>(null)
  const [loadError, setLoadError] = useState('')
  const [reload, setReload] = useState(0)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [actionError, setActionError] = useState('')
  const [removal, setRemoval] = useState<{ kind: 'term' | 'fix'; id: string; value: string } | null>(null)
  const [reason, setReason] = useState('')
  const termInput = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const t = setTimeout(() => setQuery(search.trim()), 300)
    return () => clearTimeout(t)
  }, [search])
  useEffect(() => {
    let alive = true
    api<Lexicon>('/ear?' + new URLSearchParams({ q: query, source }))
      .then((d) => { if (alive) { setData(d); setLoadError('') } })
      .catch((e) => { if (alive) setLoadError(errMsg(e)) })
    return () => { alive = false }
  }, [query, source, reload])
  const refresh = () => setReload((n) => n + 1)

  const run = async (fn: () => Promise<unknown>, ok: string) => {
    setBusy(true); setActionError(''); setNotice('')
    try { await fn(); setNotice(ok); refresh(); return true } catch (e) { setActionError(errMsg(e)); return false } finally { setBusy(false) }
  }
  const save = async () => {
    if (!term.trim()) return
    if (await run(() => post('/ear/terms', { term: term.trim(), meaning: meaning.trim(), heardAs: heardAs.trim() }), 'انحفظت الكلمة. إذا الفلتر يخفيها، اختار «الكل» حتى تشوفها.')) {
      setTerm(''); setMeaning(''); setHeardAs(''); termInput.current?.focus()
    }
  }
  const remove = async () => {
    if (!removal) return
    if (await run(() => post('/ear/' + removal.kind + 's/stop', { id: removal.id, reason }), removal.kind === 'term' ? 'انشالت الكلمة (تبقى بالسجل). التصحيحات المرتبطة تبقى لحد ما تشيلها.' : 'انشال التصحيح. الكلمة تبقى بالقاموس.')) {
      setRemoval(null); setReason('')
    }
  }
  const harvest = () => run(async () => { const r = await post<{ added: number }>('/ear/harvest'); return r }, 'انسحبت كلمات النظام (الخدمات، المنتجات، العُدد، السيارات، الأقسام) — بلا أسماء موظفين.')

  const rows: (Term | Fix)[] = tab === 'terms' ? data?.terms ?? [] : data?.fixes ?? []
  return (
    <main className="voice-terms" dir="rtl">
      <header className="ear-hero">
        <div>
          <span className="ear-eyebrow">كمال · ذاكرة الصوت</span>
          <PageHead icon={false} title="👂 قاموس الأذن" sub="كمال يكتب هالكلمات صح، ويتعلم من تصحيحاتك" />
        </div>
        <div className="ear-count" aria-live="polite">الأذن تعرف <strong>{data ? data.total.toLocaleString('ar-IQ') : '—'}</strong> كلمة</div>
      </header>

      <section className="ear-panel" aria-labelledby="ear-teach-title">
        <h2 id="ear-teach-title">علّم الأذن كلمة</h2>
        <p className="ear-muted">اكتب الكلمة الصح، وإذا انسمعت غلط ضيف شكلها حتى ما تتكرر.</p>
        <form onSubmit={(e) => { e.preventDefault(); void save() }}>
          <label>الكلمة الصح<input ref={termInput} value={term} onChange={(e) => setTerm(e.target.value)} required minLength={2} disabled={busy || !!removal} placeholder="مثلاً: داش كام" /></label>
          <label>انكتبت غلط هيچ (اختياري)<input value={heardAs} onChange={(e) => setHeardAs(e.target.value)} minLength={2} disabled={busy || !!removal} placeholder="مثلاً: دش كاب" /></label>
          <label>معناها<input value={meaning} onChange={(e) => setMeaning(e.target.value)} disabled={busy || !!removal} placeholder="اشرحها بكلمتين…" /></label>
          <button className="ear-primary" disabled={busy || !!removal || !term.trim()} type="submit">{busy && !removal ? 'دا أحفظ…' : 'حفظ الكلمة ↵'}</button>
        </form>
      </section>
      {notice && <p className="ear-notice" role="status">✓ {notice}</p>}
      {actionError && !removal && <p className="ear-error" role="alert">{actionError}</p>}

      <section className="ear-panel" aria-label="محتوى القاموس">
        <div className="ear-tabs" role="group" aria-label="أقسام القاموس">
          <button aria-pressed={tab === 'terms'} disabled={busy || !!removal} onClick={() => setTab('terms')}>الكلمات</button>
          <button aria-pressed={tab === 'fixes'} disabled={busy || !!removal} onClick={() => setTab('fixes')}>التصحيحات</button>
          <button disabled={busy || !!removal} onClick={() => void harvest()} title="يضيف أسماء الخدمات والمنتجات والعُدد والسيارات والأقسام اللي بعدها مو بالقاموس">↻ اسحب كلمات النظام</button>
        </div>
        <label className="ear-search">دوّر بالقاموس
          <input type="search" value={search} disabled={busy || !!removal} onChange={(e) => setSearch(e.target.value)} placeholder={tab === 'terms' ? 'ابحث بالكلمة أو معناها…' : 'ابحث بالخطأ أو تصحيحه…'} />
        </label>
        <div className="ear-chips" role="group" aria-label="مصدر الكلمات">
          {([['', 'الكل'], ['OWNER', 'علّمتها انت'], ['SYSTEM', 'النظام'], ['SEED', 'الورقة']] as const).map(([k, label]) => (
            <button key={k} aria-pressed={source === k} disabled={busy || !!removal} onClick={() => setSource(k)}>{label}</button>
          ))}
        </div>
        {tab === 'terms' && <p className="ear-muted ear-limit">يعرض أول ٣٠٠ كلمة مطابقة كحد أقصى. ضيّق البحث إذا ما لگيت كلمتك.</p>}
        {loadError ? (
          <p role="alert" className="ear-error">{loadError} <button onClick={refresh}>أعد المحاولة</button></p>
        ) : !data ? (
          <p role="status" className="ear-blank">دا أجيب القاموس…</p>
        ) : rows.length === 0 ? (
          <div className="ear-blank">
            <span>🎧</span>
            <h3>{search || source ? 'ما لگينا شي بهالبحث' : 'الأذن جاهزة تتعلم منك'}</h3>
            <p>{search || source ? 'جرّب كلمة ثانية أو غيّر المصدر.' : 'ضيف أول كلمة من فوق، وكل تصحيح يساعد كمال يسمعك أحسن.'}</p>
          </div>
        ) : (
          <ul className="ear-list" aria-label={tab === 'terms' ? 'كلمات القاموس' : 'تصحيحات الأذن'}>
            {rows.map((row) => {
              const isTerm = 'term' in row
              const value = isTerm ? row.term : row.wrong
              const active = removal?.id === row.id
              return (
                <li key={row.id}>
                  <div className="ear-row">
                    <div className="ear-word">
                      {isTerm ? (<><h3>{row.term}</h3><p>{row.meaning || 'بعد ما مضاف معنى'}</p>{row.category && <small>{row.category}</small>}</>) : (
                        <div className="ear-fix"><del>{row.wrong}</del><span aria-hidden="true">←</span><strong>{row.right}</strong></div>
                      )}
                    </div>
                    <div className="ear-row-actions">
                      <Badge source={row.source} />
                      <button className="ear-delete" disabled={busy || !!removal} aria-label={`شيل ${isTerm ? 'الكلمة' : 'التصحيح'} ${value}`}
                        onClick={() => { setRemoval({ kind: isTerm ? 'term' : 'fix', id: row.id, value }); setReason(''); setActionError(''); setNotice('') }}>شيل</button>
                    </div>
                  </div>
                  {active && (
                    <div className="ear-confirm" role="group" aria-label="تأكيد الشيل" onKeyDown={(e) => { if (e.key === 'Escape' && !busy) setRemoval(null) }}>
                      <p>تشيل {isTerm ? 'الكلمة' : 'التصحيح'} «{value}»؟ {isTerm ? 'هذا ما يشيل تصحيحاتها.' : 'هذا ما يشيل الكلمة الصح من القاموس.'}</p>
                      <input autoFocus value={reason} onChange={(e) => setReason(e.target.value)} placeholder="ليش؟ (السبب ينكتب بالسجل)" aria-label="سبب الشيل" />
                      {actionError && <p className="ear-error" role="alert">{actionError}</p>}
                      <button disabled={busy} onClick={() => setRemoval(null)}>لا، خلّيها</button>
                      <button className="ear-delete" disabled={busy || reason.trim().length < 3} onClick={() => void remove()}>{busy ? 'دا أشيل…' : 'إي، شيلها'}</button>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        )}
      </section>
    </main>
  )
}
