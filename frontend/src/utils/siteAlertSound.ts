import { sharedAudioCtx } from './speak'

// ═══ 🔊 صوت ماتركس لتنبيهات الميدان (ع 12-16) ═══
// «لازم ماتركس يدز اشعارات صوتيه»: نغمة تنبيه ثلاث نبضات، وبعدها ماتركس يحچي الجملة
// بصوت المتصفح العربي. ⚠️ الجملة بلا أسماء ولا أرقام: صوت المتصفح ممكن يمر بخدمة خارجية
// (أصوات «Google» بكروم)، وأسماء الزبائن والكادر ما تطلع برّا النظام — الأسماء على البطاقة بس.

const MUTE_KEY = 'siteAlertsMuted'

export const isSiteSoundMuted = () => localStorage.getItem(MUTE_KEY) === '1'
export const setSiteSoundMuted = (on: boolean) => {
  if (on) localStorage.setItem(MUTE_KEY, '1')
  else localStorage.removeItem(MUTE_KEY)
}

/** نغمة واضحة (أعلى من صوت الجرس العادي) — ثلاث نبضات صاعدة */
export function siteChime(): Promise<void> {
  return new Promise((resolve) => {
    try {
      const ctx = sharedAudioCtx()
      void ctx.resume()
      const t0 = ctx.currentTime + 0.02
      ;[660, 880, 1175].forEach((f, i) => {
        const osc = ctx.createOscillator()
        const gain = ctx.createGain()
        osc.type = 'triangle'
        osc.frequency.value = f
        osc.connect(gain); gain.connect(ctx.destination)
        const s = t0 + i * 0.22
        gain.gain.setValueAtTime(0.0001, s)
        gain.gain.exponentialRampToValueAtTime(0.22, s + 0.03)
        gain.gain.exponentialRampToValueAtTime(0.0001, s + 0.2)
        osc.start(s)
        osc.stop(s + 0.21)
      })
      window.setTimeout(resolve, 750)
    } catch { resolve() /* بلا WebAudio — نكمل بالكلام */ }
  })
}

/** صوت عربي: المحلي (على الجهاز) أول، وإذا ماكو فأي صوت عربي */
function arabicVoice(): SpeechSynthesisVoice | null {
  if (!('speechSynthesis' in window)) return null
  const voices = window.speechSynthesis.getVoices().filter((v) => v.lang?.toLowerCase().startsWith('ar'))
  return voices.find((v) => v.localService) ?? voices[0] ?? null
}

export function sayArabic(text: string) {
  try {
    if (!('speechSynthesis' in window)) return
    const v = arabicVoice()
    if (!v) return // ماكو صوت عربي — النغمة تكفي، والبطاقة قدّامه
    const u = new SpeechSynthesisUtterance(text)
    u.voice = v
    u.lang = v.lang
    u.rate = 0.95
    window.speechSynthesis.cancel()
    window.speechSynthesis.speak(u)
  } catch { /* الصوت ترف — فشله ما يوقف التنبيه */ }
}

/** جملة ماتركس بالصوت. الخدمة (ع 12-18) «اريد اعرف الخدمه الي طالعين يشتغلوها» تنحچى بلا عدد
 *  الأجهزة — اسم الخدمة مو اسم شخص ولا رقم، فما يخالف قاعدة الصوت فوگ. */
export function siteAlertSpeech(kind: 'ON_SITE' | 'BIG_CLIENT', service?: string): string {
  if (kind !== 'ON_SITE') return 'تنبيه من ماتركس. حجز جديد لجهة كبيرة.'
  const svc = (service ?? '').split(' · ')[0].trim()
  return svc
    ? `تنبيه من ماتركس. وصل الكادر إلى موقع الحجز. الخدمة: ${svc}. تواصل معهم واطلب صور العمل.`
    : 'تنبيه من ماتركس. وصل الكادر إلى موقع الحجز. تواصل معهم واطلب صور العمل.'
}

/** التنبيه الصوتي كامل: نغمة + جملة ماتركس */
export async function announceSiteAlert(kind: 'ON_SITE' | 'BIG_CLIENT', service?: string) {
  if (isSiteSoundMuted()) return
  await siteChime()
  sayArabic(siteAlertSpeech(kind, service))
}
