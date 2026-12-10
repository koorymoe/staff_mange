// (المرحلة ٤ — 12-10) تطبيق الموبايل: النظام يتثبّت على الشاشة الرئيسية (PWA).
//
// حدث «beforeinstallprompt» يطلع مرة وحدة بأول التحميل، فنمسكه هنا من main.tsx قبل ما
// تنرسم أي شاشة، وزر «تثبيت التطبيق» يستعمله بعدين. آيفون ما يدعمه: هناك نعرض الخطوات.

type InstallEvent = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }> }

let deferred: InstallEvent | null = null
const listeners = new Set<() => void>()
const emit = () => listeners.forEach((f) => f())

export function startInstallCapture(): void {
  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    deferred = e as InstallEvent
    emit()
  })
  window.addEventListener('appinstalled', () => {
    deferred = null
    emit()
  })
}

export const onInstallChange = (f: () => void) => {
  listeners.add(f)
  return () => listeners.delete(f)
}

export const isStandalone = (): boolean =>
  window.matchMedia?.('(display-mode: standalone)').matches || (navigator as Navigator & { standalone?: boolean }).standalone === true

export const isIOS = (): boolean => /iPhone|iPad|iPod/.test(navigator.userAgent) && !isStandalone()

/** يقدر يتثبّت بضغطة (أندرويد والحاسبة). */
export const canPromptInstall = (): boolean => !!deferred && !isStandalone()

export async function promptInstall(): Promise<boolean> {
  if (!deferred) return false
  const ev = deferred
  deferred = null
  emit()
  await ev.prompt()
  return (await ev.userChoice).outcome === 'accepted'
}
