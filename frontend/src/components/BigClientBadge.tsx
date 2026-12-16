import { useSession, isAdminOrOwner } from '../session'
import { SITE_ALERTS_PERM, matchBigClient, useBigClientKeywords } from '../siteAlerts'

// 🏢 (ع 12-16) «اشياء جبيرة وليست منازل او اسماء زبائن عاديه لازم يفرزهن النظام»: علامة جنب اسم
// الزبون بقوائم الحجوزات — لصاحب «تنبيهات الميدان» والمالك والمدير (غيرهم ما ينادي مسار الكلمات).
export default function BigClientBadge({ name }: { name?: string | null }) {
  const { employee, permissions } = useSession()
  const kws = useBigClientKeywords(isAdminOrOwner(employee) || permissions.includes(SITE_ALERTS_PERM))
  const kw = matchBigClient(name, kws)
  if (!kw) return null
  return (
    <span className="ms-1.5 inline-block whitespace-nowrap rounded-full bg-violet-100 px-2 py-0.5 align-middle text-[11px] font-bold text-violet-800"
      title={`جهة كبيرة — انفرز بكلمة «${kw}»`}>🏢 جهة كبيرة</span>
  )
}
