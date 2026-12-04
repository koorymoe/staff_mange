import { useEffect } from 'react'

// (الواجهات ٣) الجداول تصير بطاقات بالموبايل بالـCSS — كل خلية تحتاج اسم عمودها
// (data-label) حتى يطلع «الاسم: القيمة». بدل ما نعدّل 75 جدول بإيدنا، نقرا رأس كل جدول
// ونأشّر خلاياه. الجدول اللي ما يناسبه (مصفوفة، جدول مواعيد) ياخذ class="table keep".
export function labelTables(root: ParentNode) {
  root.querySelectorAll<HTMLTableElement>('table.table:not(.keep)').forEach((t) => {
    const head = t.tHead?.rows[t.tHead.rows.length - 1]
    if (!head) return
    const names: string[] = []
    for (const th of Array.from(head.cells)) for (let i = 0; i < th.colSpan; i++) names.push(th.textContent?.trim() ?? '')
    for (const body of Array.from(t.tBodies)) {
      for (const tr of Array.from(body.rows)) {
        let col = 0
        for (const td of Array.from(tr.cells)) {
          const name = names[col] ?? ''
          if (td.dataset.label !== name) {
            if (name) td.dataset.label = name
            else delete td.dataset.label
          }
          // خلية فاضية («—») ما تنعرض بالبطاقة — تطوّلها بلا فايدة
          const blank = ['', '—', '-'].includes(td.textContent?.trim() ?? '') && !td.querySelector('input,select,button,a,img')
          if (blank !== (td.dataset.blank === '1')) {
            if (blank) td.dataset.blank = '1'
            else delete td.dataset.blank
          }
          col += td.colSpan
        }
      }
    }
  })
}

export function useTableLabels(ref: React.RefObject<HTMLElement | null>) {
  useEffect(() => {
    const el = ref.current
    if (!el) return
    let queued = 0
    const run = () => {
      queued = 0
      labelTables(el)
    }
    run()
    const mo = new MutationObserver(() => {
      if (!queued) queued = requestAnimationFrame(run)
    })
    mo.observe(el, { childList: true, subtree: true })
    return () => {
      mo.disconnect()
      if (queued) cancelAnimationFrame(queued)
    }
  }, [ref])
}
