import ts from 'typescript'
import { describe, expect, it } from 'vitest'
import { dialectHits } from './dialect'

// (المرحلة ٣ — 12-10) فحص آلي للفصحى بالواجهة: عدد الكلمات العامية بكل ملف لا يزيد عن خط
// الأساس (msa-baseline.json)، والملف الجديد صفر. كل ما ينصلح ملف ينزل رقمه:
//   MSA_UPDATE=1 npx vitest run src/msa  ← يكتب خط الأساس من جديد (ينزل بس، ما يصعد)
// الملفات نفسها عبر vite (بلا أنواع node بمشروع الواجهة)
const SOURCES = import.meta.glob(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../**/*.d.ts', '!../msa/**', '!../i18n/**'],
  { query: '?raw', import: 'default', eager: true }) as Record<string, string>
const BASE_RAW = Object.values(import.meta.glob('./msa-baseline.json', { query: '?raw', import: 'default', eager: true }))[0] as string

// نص الواجهة بس: النصوص الحرفية ونص JSX — لا التعليقات ولا أسماء المتغيرات
export function uiTexts(src: string, name: string): string[] {
  const sf = ts.createSourceFile(name, src, ts.ScriptTarget.Latest, true, name.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS)
  const out: string[] = []
  const visit = (n: ts.Node) => {
    if (ts.isImportDeclaration(n)) return
    if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) out.push(n.text)
    else if (ts.isTemplateExpression(n)) {
      out.push(n.head.text)
      n.templateSpans.forEach((s) => out.push(s.literal.text))
    } else if (ts.isJsxText(n)) out.push(n.getText())
    n.forEachChild(visit)
  }
  visit(sf)
  return out
}

function count(): Record<string, number> {
  const out: Record<string, number> = {}
  for (const [path, src] of Object.entries(SOURCES)) {
    const n = uiTexts(src, path).reduce((s, t) => s + dialectHits(t).length, 0)
    if (n) out[path.replace(/^\.\.\//, '')] = n
  }
  return out
}

describe('الفصحى بالواجهة', () => {
  it('المحلل يقرا النص ويتجاهل التعليقات', () => {
    const t = uiTexts("// شنو\nconst a = 'شنو هذا'\nconst b = <p>ماكو {x} بس</p>", 'x.tsx')
    expect(t.flatMap(dialectHits)).toEqual(['شنو', 'ماكو', 'بس'])
    expect(dialectHits('ماذا تريد؟ لا يوجد شيء فقط')).toEqual([])
    expect(dialectHits('وبس والي فشنو')).toEqual(['وبس', 'والي', 'فشنو'])
    // (12-11) التوسعة: المجهول العامي و«هال» — والفصيح القريب منها لا يُحسب
    expect(dialectHits('انحفظ الطلب هالشهر وتكدر تشيله')).toEqual(['انحفظ', 'هالشهر', 'وتكدر'])
    expect(dialectHits('نحسب الكلفة وانطبع العرض وانفتح الباب هالة')).toEqual([])
  })
  it('ما تزيد العامية بأي ملف عن خط الأساس', async () => {
    const now = count()
    const base = JSON.parse(BASE_RAW) as Record<string, number>
    if (import.meta.env.MSA_UPDATE) {
      const next: Record<string, number> = {}
      for (const [f, n] of Object.entries(now)) next[f] = Math.min(n, base[f] ?? n)
      const fs = (await import(/* @vite-ignore */ 'node:' + 'fs')) as { writeFileSync: (p: string, d: string) => void }
      fs.writeFileSync(new URL('./msa-baseline.json', import.meta.url).pathname, JSON.stringify(Object.fromEntries(Object.entries(next).sort()), null, 1) + '\n')
      return
    }
    const worse = Object.entries(now).filter(([f, n]) => n > (base[f] ?? 0)).map(([f, n]) => `${f}: ${n} (الأساس ${base[f] ?? 0})`)
    expect(worse, 'نص عامي جديد بالواجهة — اكتبه بالفصحى').toEqual([])
  })
})
