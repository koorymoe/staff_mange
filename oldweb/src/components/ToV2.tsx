import { useEffect, useState } from 'react'
import { useSession } from '../session'

// (دازاي 12-10 «هجين»): الشاشات الإدارية القليلة اللي نظامها بـv2 مختلف (الجي بي اس، الدوّار، التصميم، التدريب)
// تنفتح بصفحات v2 تحت /v2/ بنفس الدخول. صاحب صلاحية الإدارة يروح للوحة الإدارة، والباقي لصفحته هو.
export default function ToV2({ admin, me, perm }: { admin: string; me?: string; perm?: string }) {
  const { permissions, employee } = useSession()
  const owner = employee?.actualRole === 'OWNER' || employee?.role === 'OWNER'
  const target = !me || owner || (perm && permissions.includes(perm)) ? admin : me
  // الصلاحيات تنجلب بعد أول رسم — ننتظرها (أو ثانية ونص) حتى ما نروح للصفحة الغلط
  const [waited, setWaited] = useState(false)
  useEffect(() => { const t = setTimeout(() => setWaited(true), 1500); return () => clearTimeout(t) }, [])
  const ready = !!employee && (permissions.length > 0 || waited)
  useEffect(() => { if (ready) window.location.replace(`/v2/${target}`) }, [ready, target])
  return <div dir="rtl" className="p-6 text-center text-sm text-slate-500">ينفتح بالنظام الجديد…</div>
}

// المالك يبقى على الشاشة القديمة، والباقي يروح لصفحة v2 (مثلاً «الرواتب والتكاليف» للمحاسب = مجموع الرواتب بـv2).
export function OwnerElseV2({ admin, children }: { admin: string; children: React.ReactNode }) {
  const { employee } = useSession()
  if (!employee) return null
  const owner = employee.actualRole === 'OWNER' || employee.role === 'OWNER'
  return owner ? <>{children}</> : <ToV2 admin={admin} />
}
