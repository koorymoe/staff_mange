import { useState } from 'react'
import { ErrorBox, Modal, Tabs } from '../kit'
import { errMsg, post, toast } from '../kitlib'
import { isoDate, num, parseRows } from './importParse'

// ═══ 📥 استيراد الجدول الزمني وجدول الكميات من Excel (الموجة الثانية ٣٩) ═══
// تنسخ الأعمدة من Excel وتلصقها هنا بنفس ترتيب القالب. الشاشة تقرأ الأعمدة وتحوّل التواريخ والأرقام فقط،
// والخادم يفحص كل سطر بنفس قواعد الإضافة اليدوية. «معاينة» تُظهر الأخطاء بسطورها، و«حفظ» يكتب الكل
// مرة واحدة أو لا شيء.

type Sheet = 'tasks' | 'boq'
type Result = { errors: { sheet: Sheet; row: number; error: string }[]; tasks: number; boq: number; saved: boolean }

const COLS: Record<Sheet, string[]> = {
  tasks: ['رقم المرحلة', 'اسم المرحلة', 'الوزن', 'بداية مخططة', 'نهاية مخططة', 'الإنجاز %', 'بداية فعلية', 'نهاية فعلية', 'رقم المرحلة السابقة'],
  boq: ['رقم البند', 'القسم', 'الوصف', 'الوحدة', 'الكمية', 'كلفة الوحدة', 'سعر الوحدة', 'الكمية المنجزة', 'رقم المرحلة'],
}

function toTasks(rows: string[][]) {
  return rows.map((r) => ({
    code: r[0] ?? '', name: r[1] ?? '', weight: num(r[2] ?? '') || 1, plannedStart: isoDate(r[3] ?? ''), plannedEnd: isoDate(r[4] ?? ''),
    progress: Math.round(num(r[5] ?? '')), actualStart: isoDate(r[6] ?? '') || null, actualEnd: isoDate(r[7] ?? '') || null, predecessorCode: r[8] ?? '',
  }))
}

function toBoq(rows: string[][]) {
  return rows.map((r) => ({
    code: r[0] ?? '', section: r[1] ?? '', description: r[2] ?? '', unit: r[3] ?? '', qty: num(r[4] ?? ''),
    unitCost: num(r[5] ?? ''), unitPrice: num(r[6] ?? ''), doneQty: num(r[7] ?? ''), taskCode: r[8] ?? '',
  }))
}

function template(sheet: Sheet) {
  const ex = sheet === 'tasks'
    ? ['1', 'الأعمال التحضيرية', '5', '01/01/2027', '15/01/2027', '0', '', '', '']
    : ['A1', 'أعمال مدنية', 'حفر وتسوية', 'م³', '120', '9000', '12000', '0', '1']
  const csv = '﻿' + [COLS[sheet], ex].map((r) => r.join(',')).join('\n')
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
  a.download = sheet === 'tasks' ? 'قالب-المراحل.csv' : 'قالب-جدول-الكميات.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}

export function ImportModal({ pid, onClose, onSaved }: { pid: string; onClose: () => void; onSaved: () => void }) {
  const [sheet, setSheet] = useState<Sheet>('tasks')
  const [text, setText] = useState<Record<Sheet, string>>({ tasks: '', boq: '' })
  const [header, setHeader] = useState(true)
  const [res, setRes] = useState<Result | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const rows = { tasks: parseRows(text.tasks, header), boq: parseRows(text.boq, header) }
  const run = async (dryRun: boolean) => {
    setBusy(true); setErr(null)
    try {
      const r = await post<Result>('/pm/projects/' + pid + '/import', { tasks: toTasks(rows.tasks), boq: toBoq(rows.boq), dryRun })
      setRes(r)
      if (r.saved) { toast('استُورد ' + r.tasks + ' مرحلة و' + r.boq + ' بند'); onSaved() }
    } catch (e) { setErr(errMsg(e)); setRes(null) } finally { setBusy(false) }
  }
  const errsOf = (s: Sheet) => res?.errors.filter((e) => e.sheet === s) ?? []
  const shown = rows[sheet]
  const rowErr = new Map(errsOf(sheet).map((e) => [e.row, e.error]))
  const clean = res != null && res.errors.length === 0 && !res.saved
  return (
    <Modal size="xl" title="استيراد من Excel" onClose={onClose}
      footer={<>
        <button className="btn" disabled={busy || rows.tasks.length + rows.boq.length === 0} onClick={() => run(true)}>معاينة وفحص</button>
        <button className="btn primary" disabled={busy || !clean} onClick={() => run(false)}>حفظ الكل</button>
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={header} onChange={(e) => { setHeader(e.target.checked); setRes(null) }} /> السطر الأول عناوين</label>
        <button className="btn" onClick={onClose}>إغلاق</button>
      </>}>
      <div className="stack">
        <p className="hint" style={{ margin: 0 }}>
          انسخ الأعمدة من Excel بنفس ترتيب القالب والصقها هنا. التواريخ تُقبل بصيغة يوم/شهر/سنة أو سنة-شهر-يوم. لا يُحفظ شيء إلا بعد أن تنجح المعاينة، ثم يُحفظ الكل مرة واحدة.
        </p>
        <Tabs<Sheet> value={sheet} onChange={setSheet} items={[
          { key: 'tasks', label: 'مراحل الجدول الزمني', count: rows.tasks.length || null },
          { key: 'boq', label: 'جدول الكميات', count: rows.boq.length || null },
        ]} />
        <div className="spread">
          <span className="hint">الأعمدة: {COLS[sheet].join(' · ')}</span>
          <button className="btn sm ghost" onClick={() => template(sheet)}>⬇ قالب CSV</button>
        </div>
        <textarea className="input" rows={7} dir="auto" style={{ fontFamily: 'monospace' }} value={text[sheet]} aria-label={sheet === 'tasks' ? 'لصق المراحل' : 'لصق جدول الكميات'}
          onChange={(e) => { const v = e.target.value; setText((o) => ({ ...o, [sheet]: v })); setRes(null) }} placeholder={COLS[sheet].join('\t')} />
        {err && <ErrorBox error={err} />}
        {res && (
          <div className="card" style={{ borderColor: res.errors.length ? 'var(--cmd-crimson)' : 'var(--cmd-cyan)' }}>
            {res.saved ? <b>تم الحفظ: {res.tasks} مرحلة و{res.boq} بند.</b>
              : res.errors.length ? <b>{res.errors.length} خطأ — صحّحها في Excel والصق من جديد (المراحل {errsOf('tasks').length} · البنود {errsOf('boq').length})</b>
                : <b>الملف سليم: {res.tasks} مرحلة و{res.boq} بند جاهزة للحفظ.</b>}
          </div>
        )}
        {shown.length > 0 && (
          <div style={{ maxHeight: 320, overflow: 'auto' }}>
            <table className="table">
              <thead><tr><th>#</th>{COLS[sheet].map((c) => <th key={c}>{c}</th>)}<th>الفحص</th></tr></thead>
              <tbody>{shown.slice(0, 300).map((r, i) => {
                const e = rowErr.get(i + 1)
                return (
                  <tr key={i}>
                    <td className="num">{i + 1}</td>
                    {COLS[sheet].map((_, j) => {
                      const date = sheet === 'tasks' && [3, 4, 6, 7].includes(j)
                      return <td key={j} style={date ? { whiteSpace: 'nowrap' } : undefined}>{date ? isoDate(r[j] ?? '') : r[j] ?? ''}</td>
                    })}
                    <td style={e ? { color: 'var(--cmd-crimson)' } : undefined}>{e ?? (res && !res.errors.length ? '✓' : '')}</td>
                  </tr>
                )
              })}</tbody>
            </table>
            {shown.length > 300 && <p className="hint">يُعرض أول 300 سطر من {shown.length}.</p>}
          </div>
        )}
      </div>
    </Modal>
  )
}
