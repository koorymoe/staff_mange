import { apiRequest } from './api'

// ═══ 🧮 المعادلات (دازاي 12-13) ═══
// «المعادلات اريدها تكون ادخال يدوي من النظام… كل جزء من النظام يكون بمعادلة… تشمل اف وايلس».
// المالك يكتب المعادلة بالعربي (أو ماتركس يكتب مسودة ويعتمدها المالك)، تنجرّب على سجلات حقيقية،
// وكل تعديل نسخة. المعادلة تقرا بس — ما تغيّر شي بالقاعدة.

export type FormulaType = 'number' | 'money' | 'percent' | 'text' | 'yesno' | 'date' | 'color'
// اتجاه الأفضل (لمقاس الوحدات): up = الأعلى أفضل، down = الأقل أفضل
export type FormulaDirection = 'up' | 'down'
export type FormulaField = { name: string; type: FormulaType; desc: string }
export type FormulaModule = {
  key: string; label: string; icon: string; group: string; desc: string; link: string
  fields: FormulaField[]; count: number; enabled: number
}
export type FormulaFunc = { name: string; aliases: string[]; desc: string; example: string }
export type FormulaCatalog = { modules: FormulaModule[]; funcs: FormulaFunc[]; resultTypes: { key: FormulaType; label: string }[]; guide: string }

export type Formula = {
  id: string; module: string; name: string; description: string | null; expression: string
  resultType: FormulaType; enabled: boolean; notify: boolean; direction: FormulaDirection | null; version: number; sortOrder: number
  createdAt: string; updatedAt: string; updatedBy: string | null; uses: string[]; error?: string
}
export type FormulaVersion = {
  id: string; version: number; name: string; expression: string; resultType: FormulaType
  note: string | null; source: 'manual' | 'matrix' | 'restore'; byName: string | null; createdAt: string
}
export type FormulaInput = {
  module?: string; name: string; description: string; expression: string; resultType: FormulaType
  enabled?: boolean; notify: boolean; direction?: FormulaDirection | ''; note?: string
}
export type FormulaError = { pos: number; line: number; col: number; msg: string; unknown?: string; suggest?: string; nullField?: string }
export type FormulaResult = {
  formulaId?: string; name?: string; resultType: FormulaType
  value: number | string | boolean | null; display: string; error?: string; errorAt?: number
}
export type FormulaRecord = { id: string; title: string; code: string }
export type FormulaTestEntry = FormulaRecord & FormulaResult & { inputs: Record<string, string> }
export type FormulaTest = { ok: boolean; error?: FormulaError; uses: string[]; records: FormulaTestEntry[] }
export type FormulaSheet = { formulas: Formula[]; rows: (FormulaRecord & { results: FormulaResult[] })[] }
export type RecordResults = { module: string; record: FormulaRecord | null; results: FormulaResult[] }
export type FormulaAlert = { formulaId: string; name: string; module: string; recordId: string; since: string; title: string }
export type FormulaDraft = {
  id: string; module: string; request: string; formulaId: string | null; name: string | null; description: string | null
  expression: string | null; resultType: FormulaType | null; direction: FormulaDirection | null; reply: string | null
  status: 'proposed' | 'failed' | 'applied' | 'rejected'; appliedFormulaId: string | null
  createdAt: string; decidedAt: string | null; test?: FormulaTest
  /** منو كتبها (دازاي 12-16) */
  byName?: string | null
}

/** (دازاي 12-16) صاحب «كتابة المعادلات» بلا «اعتماد»: الحفظ يرجّع مسودة تنتظر الاعتماد بدل المعادلة */
export type FormulaSaved = Formula | { draft: FormulaDraft }

// ═══ 📏 مقاس الوحدات (دازاي 12-14) ═══
export type UnitMeasure = {
  formulaId: string; name: string; description: string | null; resultType: FormulaType; direction: FormulaDirection | null
  now: FormulaResult; prev: FormulaResult; score: number | null; trend: 'better' | 'worse' | 'same' | ''
}
export type UnitPending = { no: string; name: string; spec: string; missing?: string; draftId?: string }
export type UnitCard = {
  key: string; label: string; icon: string; desc: string; score: number | null; prevScore: number | null
  measures: UnitMeasure[]; pending: UnitPending[]
}
export type UnitMeasures = { month: string; prevMonth: string; units: UnitCard[] }

export const DIRECTION_LABELS: Record<FormulaDirection, string> = { up: '⬆️ الأعلى أفضل', down: '⬇️ الأقل أفضل' }

export const TYPE_LABELS: Record<FormulaType, string> = {
  number: 'رقم', money: 'مبلغ', percent: 'نسبة ٪', text: 'نص', yesno: 'صح/غلط', date: 'تاريخ', color: 'لون',
}
export const SOURCE_LABELS: Record<FormulaVersion['source'], string> = { manual: '✍️ يدوي', matrix: '🤖 ماتركس', restore: '↩️ رجوع' }
export const COLOR_CLASS: Record<string, string> = {
  red: 'bg-red-500', yellow: 'bg-amber-400', green: 'bg-emerald-500', blue: 'bg-sky-500', gray: 'bg-slate-400',
}

const post = (body: unknown) => ({ method: 'POST', body: JSON.stringify(body) })
const put = (body: unknown) => ({ method: 'PUT', body: JSON.stringify(body) })
const qs = (o: Record<string, string | number | undefined>) => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(o)) if (v !== undefined && v !== '') q.set(k, String(v))
  const s = q.toString()
  return s ? `?${s}` : ''
}

export const formulasApi = {
  catalog: () => apiRequest<FormulaCatalog>('/formulas/catalog'),
  list: (module: string) => apiRequest<Formula[]>('/formulas' + qs({ module })),
  get: (id: string) => apiRequest<{ formula: Formula; versions: FormulaVersion[] }>(`/formulas/${id}`),
  test: (module: string, expression: string, resultType: FormulaType, recordId = '') =>
    apiRequest<FormulaTest>('/formulas/test', post({ module, expression, resultType, recordId })),
  records: (module: string, q = '') => apiRequest<FormulaRecord[]>('/formulas/records' + qs({ module, q })),
  results: (module: string, id: string) => apiRequest<RecordResults>('/formulas/results' + qs({ module, id })),
  // مركز القيادة: توكنه ما يشتغل برّا /api/command/
  commandResults: (module: string, id: string) => apiRequest<RecordResults>('/command/formulas/results' + qs({ module, id })),
  sheet: (module: string, q = '') => apiRequest<FormulaSheet>('/formulas/sheet' + qs({ module, q })),
  alerts: () => apiRequest<FormulaAlert[]>('/formulas/alerts'),
  units: () => apiRequest<UnitMeasures>('/formulas/units'),
  create: (f: FormulaInput) => apiRequest<FormulaSaved>('/formulas', post(f)),
  update: (id: string, f: FormulaInput) => apiRequest<FormulaSaved>(`/formulas/${id}`, put(f)),
  setEnabled: (id: string, enabled: boolean) => apiRequest<Formula>(`/formulas/${id}/enabled`, post({ enabled })),
  archive: (id: string) => apiRequest<{ ok: boolean }>(`/formulas/${id}/archive`, post({})),
  restore: (id: string, version: number) => apiRequest<Formula>(`/formulas/${id}/restore`, post({ version })),
  drafts: (module = '') => apiRequest<FormulaDraft[]>('/formulas/drafts' + qs({ module })),
  draft: (id: string) => apiRequest<FormulaDraft>(`/formulas/drafts/${id}`),
  askMatrix: (module: string, request: string, formulaId = '') => apiRequest<FormulaDraft>('/formulas/drafts', post({ module, request, formulaId })),
  applyDraft: (id: string, f: Partial<FormulaInput>) => apiRequest<Formula>(`/formulas/drafts/${id}/apply`, post(f)),
  rejectDraft: (id: string) => apiRequest<{ ok: boolean }>(`/formulas/drafts/${id}/reject`, post({})),
}
