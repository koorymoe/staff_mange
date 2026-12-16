import { useEffect, useMemo, useState } from 'react'
import { api, type Employee, type ExtraTaskOrgOption, type ExtraTaskTarget } from '../api'
import { ROLE_LABELS } from '../roleLabels'
import { matches } from '../utils/search'

// ═══ نطاق موجّه المهام الإضافية — قرار (ع) 12-16 ═══
// «اريد انطي صلاحية لموظف ينطي مهام للموظفين … وايضا اريد احدد الموظفين الي
// ينطيهم». الصلاحية تقول «يكدر يوجّه»، وهنا «لمنو». الإدارة والوحدة والدور
// تتحدّث وحدها (الي ينضم يدخل، والي يطلع يطلع)، والاسم بالاسم.
// بلا تحديد = الشركة كلها — نفس السلوك قبل الميزة. السيرفر يرفض أي توجيه برّا النطاق.

type Kind = ExtraTaskTarget['kind']
const key = (kind: Kind, id: string) => `${kind}|${id}`

// ⚠️ الألوان بـstyle مو بأصناف Tailwind: شاشة الصلاحيات (PermissionsPage.css) تفرض
// `.access-page button` بخلفية وحدود، وتغلب أصناف Tailwind — فالمختار ما چان يبين.
const chipOn = { background: '#0369a1', borderColor: '#0369a1', color: '#fff' }
const chipBase = { padding: '5px 12px', borderRadius: 999, fontSize: 12, fontWeight: 700 }

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button type="button" aria-pressed={on} onClick={onClick} style={on ? { ...chipBase, ...chipOn } : chipBase}>
      {children}
    </button>
  )
}

export default function ExtraTaskAssignScope({ employeeId }: { employeeId: string }) {
  const [org, setOrg] = useState<ExtraTaskOrgOption[] | null>(null)
  const [picked, setPicked] = useState<Map<string, ExtraTaskTarget>>(new Map())
  const [savedKeys, setSavedKeys] = useState('')
  const [limited, setLimited] = useState(false)
  const [employees, setEmployees] = useState<Employee[]>([])
  const [search, setSearch] = useState('')
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState('')
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)

  useEffect(() => {
    let alive = true
    api
      .getExtraTaskTargets(employeeId)
      .then((r) => {
        if (!alive) return
        const m = new Map(r.targets.map((t) => [key(t.kind, t.targetId), t]))
        setOrg(r.org)
        setPicked(m)
        setSavedKeys([...m.keys()].sort().join(','))
        setLimited(m.size > 0)
        setError('')
      })
      .catch((e) => {
        if (alive) setError(e instanceof Error ? e.message : 'تعذر جلب النطاق')
      })
    return () => {
      alive = false
    }
  }, [employeeId, reload])
  useEffect(() => {
    let alive = true
    api
      .getEmployees()
      .then((rows) => {
        if (alive) setEmployees(rows.filter((e) => e.id !== employeeId && e.role !== 'ADMIN' && e.role !== 'OWNER'))
      })
      .catch(() => {
        if (alive) setEmployees([])
      })
    return () => {
      alive = false
    }
  }, [employeeId])

  const divisions = useMemo(() => (org ?? []).filter((o) => !o.unitId), [org])
  const roles = Object.keys(ROLE_LABELS).filter((r) => r !== 'ADMIN' && r !== 'OWNER')
  const named = [...picked.values()].filter((t) => t.kind === 'EMPLOYEE')
  const found = search.trim()
    ? employees.filter((e) => !picked.has(key('EMPLOYEE', e.id)) && matches([e.name, e.jobTitle], search)).slice(0, 8)
    : []

  const toggle = (kind: Kind, targetId: string, label: string) => {
    setMsg('')
    setPicked((cur) => {
      const next = new Map(cur)
      const k = key(kind, targetId)
      if (next.has(k)) next.delete(k)
      else next.set(k, { kind, targetId, label })
      return next
    })
  }
  const effective = limited ? picked : new Map<string, ExtraTaskTarget>()
  const dirty = [...effective.keys()].sort().join(',') !== savedKeys
  const save = async () => {
    if (limited && picked.size === 0) {
      setMsg('اختر بنداً واحداً على الأقل، أو أعِد النطاق إلى «الشركة كلها».')
      return
    }
    setSaving(true)
    setMsg('')
    try {
      const r = await api.setExtraTaskTargets(
        employeeId,
        [...effective.values()].map(({ kind, targetId }) => ({ kind, targetId })),
      )
      const m = new Map(r.targets.map((t) => [key(t.kind, t.targetId), t]))
      setPicked(m)
      setSavedKeys([...m.keys()].sort().join(','))
      setLimited(m.size > 0)
      setMsg('✓ حُفظ النطاق')
    } catch (e) {
      setMsg(e instanceof Error ? e.message : 'تعذر الحفظ')
    } finally {
      setSaving(false)
    }
  }

  if (error)
    return (
      <div className="access-error" role="alert">
        {error} <button type="button" className="underline" onClick={() => setReload((n) => n + 1)}>أعد المحاولة</button>
      </div>
    )
  if (!org) return null
  return (
    <section className="access-card" aria-label="نطاق توجيه المهام الإضافية">
      <span className="access-eyebrow">نطاق توجيه المهام الإضافية</span>
      <h3>🎯 الموظفون الذين يمكنه توجيه مهام إضافية إليهم</h3>
      <p className="mb-3 text-sm">
        لديه صلاحية توجيه المهام الإضافية. الإدارة والوحدة والدور تتحدّث تلقائياً: من ينضم إليها يدخل في النطاق، ومن يغادرها يخرج منه.
        ويرفض الخادم أي مهمة لموظف خارج النطاق.
      </p>
      <div className="mb-3 flex flex-wrap gap-4 text-sm">
        <label style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <input type="radio" name={`scope-${employeeId}`} checked={!limited} onChange={() => { setLimited(false); setMsg('') }} />
          الشركة كلها
        </label>
        <label style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <input type="radio" name={`scope-${employeeId}`} checked={limited} onChange={() => { setLimited(true); setMsg('') }} />
          موظفون محددون
        </label>
      </div>

      {limited && (
        <div className="space-y-4">
          <div>
            <p className="mb-1.5 text-sm font-bold">الإدارات والوحدات</p>
            {divisions.length === 0 && <p className="access-muted">لا يوجد هيكل تنظيمي بعد.</p>}
            <div className="space-y-2">
              {divisions.map((d) => (
                <div key={d.divisionId} className="flex flex-wrap items-center gap-1.5">
                  <Chip on={picked.has(key('DIVISION', d.divisionId))} onClick={() => toggle('DIVISION', d.divisionId, d.division)}>
                    🏛️ {d.division} (كلها)
                  </Chip>
                  {(org ?? [])
                    .filter((u) => u.unitId && u.divisionId === d.divisionId)
                    .map((u) => (
                      <Chip key={u.unitId} on={picked.has(key('UNIT', u.unitId!))} onClick={() => toggle('UNIT', u.unitId!, `${u.division} / ${u.unit}`)}>
                        {u.unit}
                      </Chip>
                    ))}
                </div>
              ))}
            </div>
          </div>
          <div>
            <p className="mb-1.5 text-sm font-bold">الأدوار الوظيفية</p>
            <div className="flex flex-wrap gap-1.5">
              {roles.map((r) => (
                <Chip key={r} on={picked.has(key('ROLE', r))} onClick={() => toggle('ROLE', r, r)}>
                  {ROLE_LABELS[r as keyof typeof ROLE_LABELS]}
                </Chip>
              ))}
            </div>
          </div>
          <div>
            <p className="mb-1.5 text-sm font-bold">موظفون بالاسم</p>
            <div className="mb-2 flex flex-wrap gap-1.5">
              {named.length === 0 && <span className="access-muted">لم يُضَف أحد بالاسم.</span>}
              {named.map((t) => (
                <Chip key={t.targetId} on onClick={() => toggle('EMPLOYEE', t.targetId, t.label)}>
                  {t.label} ✕
                </Chip>
              ))}
            </div>
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="ابحث عن موظف وأضفه…"
              style={{ maxWidth: 360 }}
            />
            {found.length > 0 && (
              <div className="mt-1.5 flex flex-wrap gap-1.5">
                {found.map((e) => (
                  <button
                    key={e.id}
                    type="button"
                    onClick={() => { toggle('EMPLOYEE', e.id, e.name); setSearch('') }}
                    style={chipBase}
                  >
                    ＋ {e.name}{e.jobTitle ? ` — ${e.jobTitle}` : ''}
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      <div className="mt-4 flex items-center gap-3">
        <button
          type="button"
          disabled={saving || !dirty}
          onClick={() => void save()}
          className="access-primary"
        >
          حفظ النطاق
        </button>
        {msg && <span className="text-sm font-bold" role="status">{msg}</span>}
      </div>
    </section>
  )
}
