import { useEffect, useState } from 'react'
import { canPromptInstall, isIOS, isStandalone, onInstallChange, promptInstall } from '../pwa'

// (المرحلة ٤ — 12-10) تثبيت التطبيق على الموبايل: زر بالقائمة، وشريط صغير بالموبايل
// يطلع مرة ويختفي لأسبوعين إذا اختار «ليس الآن». النصوص بالعربية الفصحى.

const DISMISS_KEY = 'alamani:install-dismissed'
const DAYS_14 = 14 * 24 * 3600 * 1000

function useInstallable() {
  const [, setTick] = useState(0)
  useEffect(() => {
    const off = onInstallChange(() => setTick((n) => n + 1))
    return () => {
      off()
    }
  }, [])
  return { prompt: canPromptInstall(), ios: isIOS(), installed: isStandalone() }
}

function IosSteps({ onClose }: { onClose: () => void }) {
  return (
    <div className="fixed inset-0 z-[60] flex items-end justify-center bg-black/50 p-3 sm:items-center" role="dialog" aria-modal="true" aria-label="تثبيت التطبيق على آيفون" onClick={onClose}>
      <div dir="rtl" className="w-full max-w-sm rounded-2xl bg-white p-5 text-slate-800 shadow-2xl" onClick={(e) => e.stopPropagation()}>
        <h2 className="text-lg font-extrabold">تثبيت التطبيق على آيفون</h2>
        <ol className="mt-3 list-decimal space-y-2 pr-5 text-sm">
          <li>افتح النظام من متصفح Safari.</li>
          <li>اضغط زر المشاركة ⬆️ أسفل الشاشة.</li>
          <li>اختر «إضافة إلى الشاشة الرئيسية» ثم «إضافة».</li>
        </ol>
        <p className="mt-3 text-xs text-slate-500">بعدها يفتح النظام من أيقونته مثل أي تطبيق، وتصلك الإشعارات بعد تفعيلها من الجرس.</p>
        <button className="mt-4 w-full rounded-xl bg-[#0f2040] px-3 py-2 text-sm font-bold text-white" onClick={onClose}>
          حسناً
        </button>
      </div>
    </div>
  )
}

/** زر بالقائمة الجانبية — يطلع بس إذا التثبيت ممكن وما مثبّت. */
export function InstallAppButton({ collapsed }: { collapsed: boolean }) {
  const s = useInstallable()
  const [steps, setSteps] = useState(false)
  if (s.installed || (!s.prompt && !s.ios)) return null
  return (
    <div className="mx-3 mt-1">
      <button
        onClick={() => (s.prompt ? void promptInstall() : setSteps(true))}
        className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-emerald-300/90 transition-colors hover:bg-white/5 hover:text-emerald-200"
      >
        {collapsed ? '📲' : '📲 تثبيت التطبيق على الهاتف'}
      </button>
      {steps && <IosSteps onClose={() => setSteps(false)} />}
    </div>
  )
}

/** شريط بالموبايل بس، مرة كل أسبوعين كحد أقصى. */
export function InstallBanner() {
  const s = useInstallable()
  const [steps, setSteps] = useState(false)
  const [hidden, setHidden] = useState(() => Date.now() - Number(localStorage.getItem(DISMISS_KEY) || 0) < DAYS_14)
  if (hidden || s.installed || (!s.prompt && !s.ios)) return null
  const dismiss = () => {
    localStorage.setItem(DISMISS_KEY, String(Date.now()))
    setHidden(true)
  }
  return (
    <div dir="rtl" className="mx-3 mt-3 flex items-center gap-3 rounded-2xl bg-[#0f2040] p-3 text-white shadow-lg lg:hidden" role="region" aria-label="تثبيت التطبيق">
      <img src={`${import.meta.env.BASE_URL}app-icon-192.png`} alt="" className="h-10 w-10 rounded-xl" />
      <p className="flex-1 text-xs leading-5">ثبّت تطبيق الأماني المتحدة على هاتفك للوصول السريع واستلام الإشعارات.</p>
      <button className="rounded-lg bg-white px-3 py-1.5 text-xs font-bold text-[#0f2040]" onClick={() => (s.prompt ? void promptInstall() : setSteps(true))}>
        تثبيت
      </button>
      <button className="text-xs text-white/60" onClick={dismiss} aria-label="إخفاء">
        ليس الآن
      </button>
      {steps && <IosSteps onClose={() => setSteps(false)} />}
    </div>
  )
}
