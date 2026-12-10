import { useEffect, useState } from 'react'
import type { NavItem } from '../components/navTree'
import './pc.css'

// ═══ ◆ مركز المشاريع (النظام الأحمر) — 12-10 طلب دازاي ═══
// «هذا نظام ثاني لإدارة المشاريع والمقاولات، مزول عن ذاك النظام، بس معلومات الموظفين موجودة»:
// نفس الحساب ونفس الصلاحيات ونفس الشاشات — بس قائمة ثانية وشكل أحمر. فكل حجز أو مشروع أو تصميم
// يبين منو أخذه من الموظفين. ينفتح من الستارة بشاشة الدخول (بالرمز العادي) أو من زر بالقائمة.
// ⚠️ هذا عرض بس، مو حماية: كل شاشة تبقى بحارسها بالخادم مثل نظام الشركة بالضبط.
// ⚠️ مركز القيادة (رمز القيادة — PPSK) يبقى مثل ما هو، منفصل عن هذا.

const KEY = 'alamani:pc'
const EVT = 'alamani:pc-change'

export const pcOn = () => localStorage.getItem(KEY) === '1'
export function setPc(on: boolean) {
  if (on) localStorage.setItem(KEY, '1')
  else localStorage.removeItem(KEY)
  window.dispatchEvent(new Event(EVT))
}
export function usePcMode() {
  const [on, setOn] = useState(pcOn)
  useEffect(() => {
    const f = () => setOn(pcOn())
    window.addEventListener(EVT, f)
    window.addEventListener('storage', f)
    return () => { window.removeEventListener(EVT, f); window.removeEventListener('storage', f) }
  }, [])
  return on
}

const ic = (d: string) => <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" dangerouslySetInnerHTML={{ __html: d }} />

// القائمة: نفس شروط الظهور مال نظام الشركة (navTree.isNavVisible)
export const PC_NAV: NavItem[] = [
  { to: '/pc', label: '◆ نظرة عامة', icon: ic('<path d="M12 2 2 12l10 10 10-10z"/>'), end: true },
  { to: '/projects', label: '🏗️ المشاريع', icon: ic('<path d="M3 21h18M5 21V8l7-5 7 5v13"/>'), anyPermission: ['project_management', 'project_create_only'], unlockPermission: 'project_management' },
  { to: '/quotations', label: '📄 عروض الأسعار والبروشور', icon: ic('<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/>'), anyPermission: ['quotation_create', 'quotation_edit_own', 'quotation_manage_all', 'quotation_system'] },
  { to: '/plan-sets', label: '📐 سيت المخططات', icon: ic('<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18M9 21V9"/>') },
  { to: '/elec-design', label: '⚡ تصميم الكهرباء', icon: ic('<path d="M13 2 3 14h9l-1 8 10-12h-9z"/>') },
  { to: '/design-sets', label: '🏗️ سيت التصاميم', icon: ic('<path d="M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>') },
  { to: '/solar-calc', label: '☀️ حاسبة الطاقة الشمسية', icon: ic('<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2"/>') },
]
