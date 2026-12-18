import { useEffect, useState, type CSSProperties } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, apiRequest, type ExtraTask, type SecretaryToday } from '../../api'
import { askConfirm } from '../../ui/dialogs'
import { num, todayBaghdad } from '../../utils/format'
import { AGENDA_ACTIONS, TASK_ACTIONS, dayAfter, dayKey, localInput, showWhen, timeOnly, type KamalAction } from './kamalShared'
import { KmIcon } from './KamalArt'

// ═══ 🗂️ أقسام كمال (ع 12-18) — «يسوي مهام ويوجه موظفين» ═══
// كل قسم ينفتح **داخل** كمال (مثل أقسام ماتركس): أرقامه الحقيقية من النظام، قائمته، وبطاقات
// «اطلب من كمال» — الضغطة على عنصر تسأل كمال عنه بالمحادثة.

export type Reminder = {
  id: string
  kind: 'meeting' | 'guest' | 'delete_request' | 'leave'
  title: string
  who: string
  reason: string
  guestName: string | null
  preferredAt: string | null
  link: string | null
  createdAt: string
}
export type Reminders = { counts: Record<Reminder['kind'], number>; items: Reminder[] }
export type AgendaItem = {
  id: string
  kind: 'meeting' | 'guest' | 'mine'
  title: string
  who: string
  note: string
  at: string | null
  doneAt: string | null
}
type Diary = { id: string; kind: string; body: string; at: string | null; doneAt: string | null; createdAt: string }

export type Tile = { key: string; icon: string; value: number | null; label: string; hint?: string; tone: string; onClick?: () => void }


// ── قطع مشتركة ──
export function AreaHead({ icon, title, sub, onRefresh }: { icon: string; title: string; sub?: string; onRefresh?: () => void }) {
  return (
    <header className="kmc-area-head">
      <span className="kmc-area-ic">
        <KmIcon n={icon} />
      </span>
      <div>
        <h1>{title}</h1>
        {sub && <p>{sub}</p>}
      </div>
      {onRefresh && (
        <button type="button" className="kmc-iconbtn" onClick={onRefresh} aria-label="تحديث" title="تحديث">
          <KmIcon n="refresh" />
        </button>
      )}
    </header>
  )
}

export function Tiles({ tiles, locked }: { tiles: Tile[]; locked?: boolean }) {
  if (!tiles.length) return null
  return (
    <div className="kmc-tiles" style={{ '--n': Math.min(4, tiles.length) } as CSSProperties}>
      {tiles.map((t) => (
        <button key={t.key} type="button" className={`kmc-tile tone-${t.tone}`} onClick={t.onClick} disabled={!t.onClick || locked}>
          <KmIcon n={t.icon} />
          <span className="kmc-tile-v">{t.value === null ? '—' : num(t.value)}</span>
          <span className="kmc-tile-l">{t.label}</span>
          {t.hint && <span className="kmc-tile-h">{t.hint}</span>}
        </button>
      ))}
    </div>
  )
}

export function ActionCards({ actions, run, locked }: { actions: KamalAction[]; run: (a: KamalAction) => void; locked?: boolean }) {
  return (
    <div className="kmc-cards" style={{ '--n': Math.min(4, actions.length) } as CSSProperties}>
      {actions.map((a) => (
        <button key={a.key} type="button" className="kmc-card" onClick={() => run(a)} disabled={locked} title={a.prompt}>
          <KmIcon n={a.icon} />
          <b>{a.title}</b>
          <span>{a.sub}</span>
        </button>
      ))}
    </div>
  )
}

function Wait({ what }: { what: string }) {
  return (
    <p className="kmc-muted kmc-area-wait" role="status">
      جارٍ تحميل {what}…
    </p>
  )
}

type Common = { agentName: string; locked: boolean; run: (a: KamalAction) => void; ask: (prompt: string) => void; refresh: () => void }

// ═══ المهام والتوجيهات ═══

export function TasksPane({ tasks, error, ...c }: Common & { tasks: ExtraTask[] | null; error: string }) {
  const open = (tasks ?? []).filter((t) => t.status === 'NEW' || t.status === 'IN_PROGRESS')
  const today = todayBaghdad()
  const urgent = open.filter((t) => t.priority === 'URGENT')
  const overdue = open.filter((t) => t.overdue)
  const doneToday = (tasks ?? []).filter((t) => t.status === 'DONE' && t.doneAt && dayKey(t.doneAt) === today)
  const sorted = [...open].sort(
    (a, b) =>
      Number(b.overdue) - Number(a.overdue) ||
      Number(b.priority === 'URGENT') - Number(a.priority === 'URGENT') ||
      (a.dueAt ?? '9999').localeCompare(b.dueAt ?? '9999'),
  )
  return (
    <div className="kmc-area">
      <AreaHead icon="userTask" title="المهام والتوجيهات" sub={`وجّه موظفيك من هنا، و${c.agentName} يتابع معهم.`} onRefresh={c.refresh} />
      {error && <AreaError error={error} retry={c.refresh} />}
      {!tasks && !error && <Wait what="المهام" />}
      {tasks && (
        <Tiles
          locked={c.locked}
          tiles={[
            { key: 'open', icon: 'tasks', value: open.length, label: 'مهام مفتوحة', tone: 'gold' },
            { key: 'urgent', icon: 'alert', value: urgent.length, label: 'عاجلة', tone: 'red' },
            {
              key: 'late',
              icon: 'clock',
              value: overdue.length,
              label: 'فات موعدها',
              tone: 'amber',
              onClick: overdue.length ? () => c.ask('ما المهام التي فات موعدها؟ من المسؤول عن كل واحدة ولماذا تأخرت، وماذا تقترح؟') : undefined,
            },
            { key: 'done', icon: 'done', value: doneToday.length, label: 'أُنجزت اليوم', tone: 'green' },
          ]}
        />
      )}
      <h2 className="kmc-area-h2">اطلب من {c.agentName}</h2>
      <ActionCards actions={TASK_ACTIONS} run={c.run} locked={c.locked} />
      {tasks && (
        <section className="kmc-area-list">
          <h2>المهام المفتوحة</h2>
          {sorted.length === 0 ? (
            <p className="kmc-muted kmc-area-empty">لا توجد مهام مفتوحة الآن.</p>
          ) : (
            <ul>
              {sorted.slice(0, 40).map((t) => (
                <li key={t.id}>
                  <button
                    type="button"
                    className={`kmc-area-item tone-${t.overdue ? 'red' : t.priority === 'URGENT' ? 'amber' : 'gold'}`}
                    disabled={c.locked}
                    onClick={() => c.ask(`تابع لي مهمة «${t.title}» المسندة إلى ${t.assignedToName || 'الموظف'}: ما وضعها؟ وهل تحتاج تدخلاً مني؟`)}
                    title={`اسأل ${c.agentName} عنها`}
                  >
                    <span className="kmc-area-txt">
                      <b>{t.title}</b>
                      <small>
                        {t.assignedToName || '—'}
                        {t.dueAt ? ` · حتى ${showWhen(t.dueAt)}` : ' · بلا موعد'}
                        {t.status === 'IN_PROGRESS' ? ' · قيد التنفيذ' : t.seenAt ? ' · اطّلع عليها' : ' · لم يفتحها بعد'}
                      </small>
                    </span>
                    <span className="kmc-area-badge">{t.overdue ? 'متأخرة' : t.priority === 'URGENT' ? 'عاجلة' : 'عادية'}</span>
                    <KmIcon n="chev" />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
    </div>
  )
}

function AreaError({ error, retry }: { error: string; retry: () => void }) {
  return (
    <div className="kmc-area-err" role="alert">
      <p>{error}</p>
      <button type="button" className="kmc-btn" onClick={retry}>
        أعد المحاولة
      </button>
    </div>
  )
}

// ═══ جدول الأعمال ═══

export function AgendaPane({ agenda, today, error, onChanged, ...c }: Common & { agenda: AgendaItem[] | null; today: SecretaryToday | null; error: string; onChanged: () => void }) {
  const [adding, setAdding] = useState(false)
  const [body, setBody] = useState('')
  const [at, setAt] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const tKey = todayBaghdad()
  const tomorrow = dayAfter(tKey)
  const bucket = (v: string | null) => (!v ? 'دون موعد' : dayKey(v) <= tKey ? 'اليوم' : dayKey(v) === tomorrow ? 'غداً' : 'لاحقاً')
  const rows = agenda ?? []
  const todayCount = rows.filter((x) => x.at && dayKey(x.at) === tKey && !x.doneAt).length
  const save = async () => {
    if (!body.trim() || busy) return
    setBusy(true)
    setErr('')
    try {
      await apiRequest('/secretary/notes', { method: 'POST', body: JSON.stringify({ kind: 'AGENDA', body: body.trim(), ...(at ? { at } : {}) }) })
      setBody('')
      setAt('')
      setAdding(false)
      onChanged()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر الحفظ')
    } finally {
      setBusy(false)
    }
  }
  const change = async (id: string, done?: boolean) => {
    if (busy) return
    if (done === undefined && !(await askConfirm('هل تريد حذف هذا البند من جدولك؟', { danger: true, okLabel: 'احذف' }))) return
    setBusy(true)
    setErr('')
    try {
      await apiRequest(`/secretary/notes/${encodeURIComponent(id)}${done === undefined ? '' : '/done'}`, {
        method: done === undefined ? 'DELETE' : 'PUT',
        ...(done === undefined ? {} : { body: JSON.stringify({ done }) }),
      })
      onChanged()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر التحديث')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="kmc-area">
      <AreaHead icon="calendar" title="جدول الأعمال" sub="كل مواعيدك بتوقيت بغداد." onRefresh={c.refresh} />
      {error && <AreaError error={error} retry={c.refresh} />}
      {today && today.summary.lines.length > 0 && (
        <section className="kmc-pulse">
          <h2>
            <KmIcon n="wave" /> نبض اليوم
          </h2>
          {today.summary.lines.map((l, i) => (
            <p key={i}>{l}</p>
          ))}
        </section>
      )}
      <h2 className="kmc-area-h2">اطلب من {c.agentName}</h2>
      <ActionCards actions={AGENDA_ACTIONS} run={c.run} locked={c.locked} />
      <section className="kmc-area-list">
        <div className="kmc-list-head">
          <h2>
            مواعيدي {agenda && <span className="kmc-count">{todayCount} اليوم</span>}
          </h2>
          <button type="button" className="kmc-btn" onClick={() => setAdding((v) => !v)}>
            <KmIcon n="plus" /> أضف للجدول
          </button>
        </div>
        {adding && (
          <form
            className="kmc-form"
            onSubmit={(e) => {
              e.preventDefault()
              void save()
            }}
          >
            <label className="kmc-field">
              <span>ما الذي في جدولك؟</span>
              <textarea autoFocus required value={body} onChange={(e) => setBody(e.target.value)} rows={2} maxLength={1000} />
            </label>
            <label className="kmc-field">
              <span>الوقت · اختياري</span>
              <input type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />
            </label>
            <div className="kmc-form-acts">
              <button type="submit" className="kmc-btn kmc-btn--gold" disabled={busy || !body.trim()}>
                حفظ بالجدول
              </button>
              <button type="button" className="kmc-btn kmc-btn--ghost" onClick={() => setAdding(false)}>
                إلغاء
              </button>
            </div>
          </form>
        )}
        {err && (
          <p className="kmc-err" role="alert">
            {err}
          </p>
        )}
        {!agenda && !error && <Wait what="الجدول" />}
        {agenda &&
          ['اليوم', 'غداً', 'لاحقاً', 'دون موعد'].map((label) => {
            const items = rows.filter((x) => bucket(x.at) === label)
            if (!items.length) return null
            return (
              <div key={label} className="kmc-group">
                <h3>
                  {label} <span>{items.length}</span>
                </h3>
                <ul>
                  {items.map((it) => (
                    <li key={it.id} className={`kmc-row ${it.doneAt ? 'is-done' : ''}`}>
                      <span className="kmc-row-time">{it.at ? (label === 'اليوم' || label === 'غداً' ? timeOnly(it.at) : showWhen(it.at)) : '—'}</span>
                      <span className="kmc-area-txt">
                        <b>{it.title}</b>
                        <small>
                          {it.kind === 'mine' ? 'من جدولك' : it.kind === 'guest' ? 'ضيف' : 'مقابلة'}
                          {it.who ? ` · ${it.who}` : ''}
                          {it.note ? ` · ${it.note}` : ''}
                        </small>
                      </span>
                      {it.kind === 'mine' && (
                        <span className="kmc-row-acts">
                          <button type="button" disabled={busy} onClick={() => void change(it.id, !it.doneAt)} title={it.doneAt ? 'إرجاع للمعلّق' : 'تم'}>
                            <KmIcon n={it.doneAt ? 'refresh' : 'check'} />
                          </button>
                          <button type="button" disabled={busy} onClick={() => void change(it.id)} title="حذف" className="is-danger">
                            <KmIcon n="trash" />
                          </button>
                        </span>
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
        {agenda && rows.length === 0 && <p className="kmc-muted kmc-area-empty">جدولك فارغ.</p>}
      </section>
    </div>
  )
}

// ═══ ينتظر قرارك ═══
const KINDS: Record<Reminder['kind'], string> = { meeting: 'طلبات مقابلة', guest: 'ضيوف', leave: 'إجازات', delete_request: 'حذف حجوزات' }

export function DecisionsPane({
  reminders,
  today,
  error,
  onChanged,
  ...c
}: Common & { reminders: Reminders | null; today: SecretaryToday | null; error: string; onChanged: () => void }) {
  const navigate = useNavigate()
  const [sel, setSel] = useState<{ item: Reminder; decline: boolean } | null>(null)
  const [at, setAt] = useState('')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const items = reminders?.items ?? []
  const pending = today?.pending ?? []
  const open = (item: Reminder, decline: boolean) => {
    setSel({ item, decline })
    setAt(item.preferredAt ? localInput(item.preferredAt) : '')
    setNote('')
    setErr('')
  }
  const decide = async () => {
    if (!sel || busy) return
    const { item, decline } = sel
    const meeting = item.kind === 'meeting' || item.kind === 'guest'
    if (meeting && (decline ? !note.trim() : !at)) return
    if (item.kind === 'delete_request' && !decline && !(await askConfirm('الموافقة تحذف الحجز نهائياً. هل أنت متأكد؟', { danger: true, okLabel: 'وافق واحذف الحجز' }))) return
    setBusy(true)
    setErr('')
    try {
      if (meeting)
        await apiRequest(`/secretary/reminders/${encodeURIComponent(item.id)}/${decline ? 'decline' : 'schedule'}`, {
          method: 'POST',
          body: JSON.stringify(decline ? { reason: note.trim() } : { at, note }),
        })
      else {
        const id = item.id.substring(item.id.indexOf(':') + 1)
        if (item.kind === 'leave') await api.decideLeave(id, !decline, note)
        else await api.decideBookingDelete(id, !decline, note)
      }
      setSel(null)
      onChanged()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر حفظ القرار')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="kmc-area">
      <AreaHead icon="gavel" title="ينتظر قرارك" sub="راجع الطلب وخذ قرارك من هنا، أو اسأل عنه قبل ما تقرر." onRefresh={c.refresh} />
      {error && <AreaError error={error} retry={c.refresh} />}
      {reminders && (
        <Tiles
          tiles={(Object.keys(KINDS) as Reminder['kind'][]).map((k) => ({
            key: k,
            icon: k === 'leave' ? 'calendar' : k === 'delete_request' ? 'trash' : k === 'guest' ? 'users' : 'chat',
            value: items.filter((x) => x.kind === k).length,
            label: KINDS[k],
            tone: k === 'delete_request' ? 'red' : k === 'leave' ? 'green' : 'gold',
          }))}
        />
      )}
      {!reminders && !error && <Wait what="الطلبات" />}
      {reminders && items.length === 0 && pending.length === 0 && (
        <section className="kmc-area-list">
          <p className="kmc-muted kmc-area-empty">لا يوجد ما ينتظر قرارك الآن.</p>
        </section>
      )}
      {(Object.keys(KINDS) as Reminder['kind'][]).map((k) => {
        const rows = items.filter((x) => x.kind === k)
        if (!rows.length) return null
        return (
          <section key={k} className="kmc-area-list">
            <h2>
              {KINDS[k]} <span className="kmc-count">{rows.length}</span>
            </h2>
            <ul className="kmc-decide-list">
              {rows.map((it) => {
                const on = sel?.item.id === it.id
                const meeting = it.kind === 'meeting' || it.kind === 'guest'
                return (
                  <li key={it.id} className={`kmc-decide ${on ? 'is-open' : ''}`}>
                    <div className="kmc-decide-top">
                      <span className="kmc-area-txt">
                        <b>{it.title}</b>
                        <small>
                          {it.who}
                          {it.guestName ? ` · الضيف: ${it.guestName}` : ''}
                          {it.preferredAt ? ` · الوقت المقترح: ${showWhen(it.preferredAt)}` : ''}
                        </small>
                      </span>
                      {!on && (
                        <span className="kmc-decide-btns">
                          <button type="button" className="kmc-btn kmc-btn--ok" onClick={() => open(it, false)}>
                            {meeting ? 'حدّد موعداً' : 'وافق'}
                          </button>
                          <button type="button" className="kmc-btn kmc-btn--ghost kmc-btn--danger" onClick={() => open(it, true)}>
                            ارفض
                          </button>
                          <button type="button" className="kmc-btn kmc-btn--ghost" disabled={c.locked} onClick={() => c.ask(`اشرح لي هذا الطلب قبل ما أقرر: ${it.title} — ${it.who}. ${it.reason}`)}>
                            اسأل {c.agentName}
                          </button>
                        </span>
                      )}
                    </div>
                    {it.reason && <p className="kmc-decide-why">{it.reason}</p>}
                    {on && sel && (
                      <form
                        className="kmc-form"
                        onSubmit={(e) => {
                          e.preventDefault()
                          void decide()
                        }}
                      >
                        <b className={sel.decline ? 'kmc-txt-danger' : 'kmc-txt-ok'}>
                          {sel.decline ? 'رفض الطلب' : meeting ? 'تحديد موعد' : it.kind === 'delete_request' ? 'موافقة على حذف الحجز' : 'موافقة على الطلب'}
                        </b>
                        {!sel.decline && meeting && (
                          <label className="kmc-field">
                            <span>التاريخ والوقت · بغداد</span>
                            <input required type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />
                          </label>
                        )}
                        <label className="kmc-field">
                          <span>{sel.decline ? 'سبب الرفض' : 'ملاحظة · اختيارية'}</span>
                          <textarea required={sel.decline && meeting} value={note} onChange={(e) => setNote(e.target.value)} rows={2} maxLength={500} />
                        </label>
                        {err && (
                          <p className="kmc-err" role="alert">
                            {err}
                          </p>
                        )}
                        <div className="kmc-form-acts">
                          <button type="submit" className={`kmc-btn ${sel.decline || it.kind === 'delete_request' ? 'kmc-btn--warn' : 'kmc-btn--gold'}`} disabled={busy}>
                            {busy ? 'يحفظ…' : sel.decline ? 'تأكيد الرفض' : meeting ? 'تأكيد الموعد' : 'تأكيد الموافقة'}
                          </button>
                          <button type="button" className="kmc-btn kmc-btn--ghost" disabled={busy} onClick={() => setSel(null)}>
                            رجوع
                          </button>
                        </div>
                      </form>
                    )}
                  </li>
                )
              })}
            </ul>
          </section>
        )
      })}
      {pending.length > 0 && (
        <section className="kmc-area-list">
          <h2>
            يحتاج حكمك من النظام <span className="kmc-count">{pending.length}</span>
          </h2>
          <ul>
            {pending.map((p) => (
              <li key={p.id}>
                <div className="kmc-area-item tone-amber">
                  <span className="kmc-area-txt">
                    <b>{p.question}</b>
                    <small>{[p.why, p.impact].filter(Boolean).join(' · ')}</small>
                  </span>
                  <span className="kmc-row-acts">
                    <button type="button" disabled={c.locked} onClick={() => c.ask(`${p.question} — اشرح لي الخيارات وماذا تنصح.`)} title={`اسأل ${c.agentName}`}>
                      <KmIcon n="chat" />
                    </button>
                    {p.link && (
                      <button type="button" onClick={() => navigate(p.link)} title="افتح في النظام">
                        <KmIcon n="back" />
                      </button>
                    )}
                  </span>
                </div>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}

// ═══ المذكرات ═══
export function DiaryPane({ ...c }: Common) {
  const [rows, setRows] = useState<Diary[] | null>(null)
  const [error, setError] = useState('')
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [reload, setReload] = useState(0)
  const [body, setBody] = useState('')
  const [busy, setBusy] = useState(false)
  const [watch, setWatch] = useState<{ employee: string; summary: string; verdict: string } | null>(null)
  useEffect(() => {
    const t = window.setTimeout(() => setQuery(q.trim()), 300)
    return () => window.clearTimeout(t)
  }, [q])
  useEffect(() => {
    let alive = true
    apiRequest<Diary[]>(`/secretary/notes?kind=DIARY&q=${encodeURIComponent(query)}`)
      .then((x) => {
        if (alive) {
          setRows(x)
          setError('')
        }
      })
      .catch((e: unknown) => {
        if (alive) setError(e instanceof Error ? e.message : 'تعذّر جلب المذكرات')
      })
    return () => {
      alive = false
    }
  }, [query, reload])
  const save = async () => {
    if (!body.trim() || busy) return
    setBusy(true)
    setError('')
    setWatch(null)
    try {
      const r = await apiRequest<{ watch?: { employee: string; summary: string; verdict: string } }>('/secretary/notes', {
        method: 'POST',
        body: JSON.stringify({ kind: 'DIARY', body: body.trim() }),
      })
      setBody('')
      setWatch(r?.watch ?? null)
      setReload((n) => n + 1)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'تعذّر الحفظ')
    } finally {
      setBusy(false)
    }
  }
  const remove = async (id: string) => {
    if (!(await askConfirm('هل تريد حذف هذه المذكرة نهائياً؟', { danger: true, okLabel: 'احذف' }))) return
    try {
      await apiRequest(`/secretary/notes/${encodeURIComponent(id)}`, { method: 'DELETE' })
      setReload((n) => n + 1)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'تعذّر الحذف')
    }
  }
  const days = [...new Set((rows ?? []).map((x) => dayKey(x.createdAt)))].sort().reverse()
  return (
    <div className="kmc-area">
      <AreaHead
        icon="notebook"
        title="المذكرات"
        sub={`يرجع لها ${c.agentName} حين تسأله: «ماذا فعلت مع فلان؟»`}
        onRefresh={() => {
          c.refresh()
          setReload((n) => n + 1)
        }}
      />
      <form
        className="kmc-form kmc-form--card"
        onSubmit={(e) => {
          e.preventDefault()
          void save()
        }}
      >
        <label className="kmc-field">
          <span>ماذا حدث اليوم؟</span>
          <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={3} maxLength={4000} placeholder="اكتب ملاحظتك حتى ترجع لها…" />
        </label>
        <div className="kmc-form-acts">
          <button type="submit" className="kmc-btn kmc-btn--gold" disabled={busy || !body.trim()}>
            حفظ المذكرة
          </button>
        </div>
      </form>
      {watch && (
        <div className="kmc-pulse" role="status">
          <h2>
            <KmIcon n="search" /> متابعة {watch.employee}
          </h2>
          <p>{watch.summary}</p>
          <p>{watch.verdict}</p>
        </div>
      )}
      {error && <AreaError error={error} retry={() => setReload((n) => n + 1)} />}
      <section className="kmc-area-list">
        <div className="kmc-list-head">
          <h2>مذكراتي</h2>
          <label className="kmc-search kmc-search--sm">
            <KmIcon n="search" />
            <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="اسم، موضوع، أو كلمة…" aria-label="ابحث في المذكرات" maxLength={80} />
          </label>
        </div>
        {!rows && !error && <Wait what="المذكرات" />}
        {rows && rows.length === 0 && <p className="kmc-muted kmc-area-empty">{query ? 'لا توجد مذكرات تطابق البحث.' : 'لا توجد مذكرات بعد.'}</p>}
        {days.map((d) => (
          <div key={d} className="kmc-group">
            <h3>{new Date(`${d}T12:00:00Z`).toLocaleDateString('ar-IQ', { weekday: 'long', day: 'numeric', month: 'long', numberingSystem: 'latn' })}</h3>
            <ul>
              {(rows ?? [])
                .filter((x) => dayKey(x.createdAt) === d)
                .map((x) => (
                  <li key={x.id} className="kmc-row kmc-row--note">
                    <span className="kmc-row-time">{timeOnly(x.createdAt)}</span>
                    <p className="kmc-note-body">{x.body}</p>
                    <span className="kmc-row-acts">
                      <button type="button" onClick={() => void remove(x.id)} title="حذف" className="is-danger">
                        <KmIcon n="trash" />
                      </button>
                    </span>
                  </li>
                ))}
            </ul>
          </div>
        ))}
      </section>
    </div>
  )
}
