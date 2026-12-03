import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead } from '../ui/kit'
import { ProjectDetail, ProjectTable, type Project } from '../admin/Projects'

// «مشاريعي» (قواعد المشاريع ٢.١): المشاريع اللي صاحبها أو موجّهة إله — يشوفها ويرفع صور وتقارير.
export default function MyProjects() {
  const d = useLoad(() => api<{ list: Project[] }>('/me/projects'), [])
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <PageHead title="مشاريعي" sub="المشاريع اللي إلك أو موجّهة إلك: صور المتابعة بأي مرحلة، وتقارير الزيارة والكشف." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <ProjectTable list={d.data.list} onOpen={setOpen} />}
      {open && <ProjectDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}
