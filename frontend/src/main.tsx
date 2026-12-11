import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import './fonts.css'
import './index.css'
import App from './App.tsx'
import ErrorBoundary from './components/ErrorBoundary.tsx'
import { installNetworkErrorTrap } from './netErrors.ts'
import { applyTheme, getTheme } from './utils/theme.ts'
import { installInAppAlert } from './utils/dialog.tsx'
import { startStageSync } from './utils/offlineStages.ts'
import { startUrduIfNeeded } from './i18n/translateDom.ts'
import { startFieldTracker } from './utils/fieldTracker.ts'
import { installStaleChunkReload } from './utils/staleReload.ts'
import { DialogHost } from './ui/DialogHost'
import { NotifyHost } from './ui/NotifyHost'
import { swallow } from './utils/swallow'
import { startInstallCapture } from './pwa'

// قبل الرندر: أي طلب يفشل بلا معالجة بالشاشة يوصل الموظف برسالة
// مفهومة بدل ما ينبلع بصمت.
installNetworkErrorTrap()
// alert() يطلع بشريط من النظام بدل نافذة المتصفح «staffmanage.cc says».
installInAppAlert()
// بعد كل رفع: ملف شاشة قديم ما ينلگه → تحديث تلقائي مرة وحدة بدل ما يعلگ التنقل
installStaleChunkReload()

// ⚠️ الوضع الليلي ينطبّق **قبل** أول رسم: لو انتظرنا React، الموظف
// يشوف ومضة بيضا بكل فتحة صفحة — وهاي بالليل تضرب العين فعلاً.
applyTheme(getTheme())

// Sentry (دازاي 11-05): يتحمّل بملف لحاله بس إذا الـ DSN موجود — بلاه ما يزيد ولا بايت بالصفحة
const sentryDsn = import.meta.env.VITE_SENTRY_DSN as string | undefined
if (sentryDsn) import('./sentry').then((m) => m.initSentry(sentryDsn, 'staff')).catch(swallow)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary>
      <BrowserRouter basename={import.meta.env.BASE_URL}>
        <App />
        <DialogHost />
        <NotifyHost />
      </BrowserRouter>
    </ErrorBoundary>
  </StrictMode>,
)

// (ع) 10-14: النظام يفتح بلا نت (مهامي)، والضغطات المحفوظة ترسل من يرجع النت
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => { navigator.serviceWorker.register(`${import.meta.env.BASE_URL}sw.js`).catch(swallow) })
}
startStageSync()
startInstallCapture() // (المرحلة ٤) زر «تثبيت التطبيق» يحتاج الحدث من أول التحميل
startUrduIfNeeded() // بلاغ #11: شاشات الفني بالأوردو
startFieldTracker()
