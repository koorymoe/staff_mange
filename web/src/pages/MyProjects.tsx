import { useState } from 'react'
import { api } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead } from '../ui/kit'
import { ProjectDetail, ProjectTable, type Project } from '../admin/Projects'

// «مشاريعي» (قواعد المشاريع ٢.١): المشاريع اللي صاحبها أو موجّهة إله، وزيارات الكادر، والمتصعّد لمدير الهندسية — يشوفها ويرفع صور وتقارير.
// روابط تبليغات المشاريع كلها هنا (?id=) — تفتح لأي واحد يوصل المشروع، بلا شرط صلاحية المشاريع.
export default function MyProjects() {
  const s = useSession()
  const d = useLoad(() => api<{ list: Project[] }>('/me/projects'), [])
  const [open, setOpen] = useState<string | null>(() => new URLSearchParams(location.search).get('id'))
  return (
    <>
      <PageHead title="مشاريعي" sub="المشاريع اللي إلك أو موجّهة إلك أو عندك بيها زيارة: صور المتابعة بأي مرحلة، وتقارير الزيارة والكشف." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <ProjectTable list={d.data.list} onOpen={setOpen} empty="ماكو مشروع إلك أو موجّه إلك هسه — من ينطيك المدير مشروع أو زيارة يطلع هنا." />}
      {open && <ProjectDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} all={s.can('projects.all')} />}
    </>
  )
}
