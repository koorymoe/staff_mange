import { useEffect, useRef, useState, type CSSProperties } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import Modal from '../ui/Modal'
import AgentFeedback from './AgentFeedback'
import EmployeeAvatar from './EmployeeAvatar'
import ScreenshotRedactor from './ScreenshotRedactor'
import MatrixRich from './MatrixRich'
import { MatrixOrb, MatrixWaves, MxIcon } from './MatrixArt'
import { isPathAllowed } from './navTree'
import {
  api,
  streamMatrixChat,
  type MatrixChatMessage,
  type MatrixArea,
  type MatrixAreaView,
  type MatrixChatRow,
  type MatrixHome,
  type MatrixHomeAction,
  type MatrixHomeTile,
  type MatrixLesson,
  type Notification as AppNotification,
} from '../api'
import { useSession, isAdminOrOwner } from '../session'
import { askConfirm } from '../ui/dialogs'
import { copyText } from '../utils/clipboard'
import { fmtDate, fmtDateTime } from '../utils/date'
import { dayBaghdad, num, todayBaghdad } from '../utils/format'
import { notifTarget } from '../utils/notifTarget'
import { onSpeakingChange, speakText, stopSpeaking, unlockAudio } from '../utils/speak'
import './MatrixChat.css'

// ═══ 💬 محادثة ماتركس ═══
// (ع) 10-10: «نسولف ويا ويرد مثل أي ذكاء اصطناعي». 10-11: سكرين من النظام + «غلط — صحّحه» يحفظ درس.
// (دازاي 10-29) صاحب «محادثة ماتركس» يحاچيه هم — أدواته بحدود صلاحياته (بالخادم).
//
// 🎨 (ع 12-17) «محادثه ماتركس من افتحها اريدها هيج تكون رتبها وغير لوغو الشركة وضيف النقوصات»:
// صفحة كاملة بتصميم داكن — قائمة يمين بشعار الشركة الحقيقي، بالنص كرة ماتركس وأرقام حيّة وبطاقات
// «شنو تريد تسوي» (كلها من /matrix/home وحسب صلاحية الشخص)، ويسار سجل المحادثات والبحث والجرس.
// 🎙️ «ماتركس وكمال ثنينهم اريدهم يفهمون الفويس مسج ويردون بمثله»: المايك يسجّل ← نص ← ماتركس
// يجاوب، والرد يتقرا بالصوت (نفس صوت كمال، والأسماء تنشال بالسيرفر قبل المزوّد).
//
// variant: page = الصفحة الكاملة · embed = داخل الرئيسية · bubble = فقاعة الدردشة

type Variant = 'page' | 'embed' | 'bubble'

const TOOL_AR: Record<string, string> = {
  money_month: 'مالية الشهر',
  invoices_status: 'الفواتير',
  late_bookings: 'الحجوزات المتأخرة',
  late_paperwork: 'الأوراق المتأخرة',
  team_performance: 'أداء الفرق',
  employee_profile: 'ملف موظف',
  employee_dossier: 'إضبارة موظف',
  employee_signals: 'مؤشرات الموظفين',
  attendance_today: 'حضور اليوم',
  project_delays: 'تأخير المشاريع',
  procurement_watch: 'المخازن والمشتريات',
  staff_scores: 'التقييم',
  system_guide: 'دليل النظام',
  system_changelog: 'آخر تحديثات النظام',
  lookup_code: 'فتح رمز',
  booking_check: 'فحص حجز',
  service_economics: 'ربحية الخدمات',
  revenue_by_responsible: 'الإيراد حسب المسؤول',
  my_stats: 'أرقامي',
  my_tasks: 'مهامي',
  my_performance: 'أدائي',
  my_quotations: 'عروض أسعاري',
  field_timing: 'الميدان',
  customer_profile: 'ملف زبون',
  sla_board: 'التزامات الزبائن',
  fleet_logs_day: 'سجل السيارات',
  daily_report_match: 'مطابقة التقرير اليومي',
  training_study: 'التدريب',
  org_structure: 'الهيكل',
  regulations: 'التعليمات',
  price_lookup: 'الأسعار',
  catalog_products: 'الكتالوج',
  quotation_draft: 'مسودة عرض سعر',
  quotation_profile: 'بروفايل العرض',
  quotation_edit: 'تعديل عرض',
  quotation_template_list: 'قوالب العروض',
  quotation_template_save: 'حفظ قالب',
  quotation_from_template: 'عرض من قالب',
  booking_schedule: 'تثبيت موعد',
  booking_assign_crew: 'تكليف كادر',
  booking_coordinate: 'تنسيق الكوادر',
  assignable_people: 'الكوادر المتاحة',
  assign_task: 'توجيه مهمة',
  send_directive: 'توجيه',
  raise_manager_request: 'طلب للمدير',
  formula_modules: 'المعادلات',
  formula_fields: 'حقول المعادلات',
  formula_try: 'تجربة معادلة',
  formula_propose: 'مقترح معادلة',
  suggest_improvement: 'مقترح تطوير',
  report_gap: 'تسجيل نقص',
  propose_lesson: 'درس جديد',
  verify_suggestion: 'فحص مقترح',
  draw_electrical: 'مخطط كهرباء',
  draw_floor_plan: 'مخطط معماري',
  draw_network: 'مخطط شبكة',
  concept_render: 'صورة تصورية',
  open_link: 'فتح رابط',
}
const toolName = (t: string) => TOOL_AR[t] ?? t

// 🧭 (ع 12-17) «من اضغط عليهن يرجعني للنظام… اريد يطلعلي تفاصيل لكل وحده منهن خاصة بماتركس»:
// أقسام القائمة اليمنى تجي من السيرفر (حسب صلاحيات الشخص) وتنفتح **داخل** ماتركس.
const HOME_AREA: MatrixArea = { key: 'home', title: 'الرئيسية', sub: '', icon: 'home' }

const VOICE_KEY = 'matrix:voice-reply'
const REC_MAX = 120 // ثانية — بصمة أطول من دقيقتين تنقطع وتنرسل
const CARDS_SHOWN = 8

// تصغير الصورة بالمتصفح: سكرين 4K يصير ~300 كيلو، والكلفة تنزل
function shrink(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    const url = URL.createObjectURL(file)
    img.onload = () => {
      const scale = Math.min(1, 1600 / img.width)
      const c = document.createElement('canvas')
      c.width = Math.round(img.width * scale)
      c.height = Math.round(img.height * scale)
      c.getContext('2d')?.drawImage(img, 0, 0, c.width, c.height)
      URL.revokeObjectURL(url)
      resolve(c.toDataURL('image/jpeg', 0.85))
    }
    img.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error('تعذّرت قراءة الصورة'))
    }
    img.src = url
  })
}

/** وقت المحادثة بالسجل: اليوم = الساعة، أمس، وإلا اليوم والشهر — بتوقيت بغداد */
function chatWhen(iso: string, today: string, yesterday: string): string {
  const d = dayBaghdad(iso)
  if (d === today) return fmtDateTime(iso, { hour: 'numeric', minute: '2-digit', numberingSystem: 'latn' })
  if (d === yesterday) return 'أمس'
  return fmtDate(iso, { day: 'numeric', month: 'long', numberingSystem: 'latn' })
}
function dayBefore(day: string): string {
  const d = new Date(`${day}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() - 1)
  return d.toISOString().slice(0, 10)
}
const mmss = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`

export default function MatrixChat({ variant = 'page' }: { variant?: Variant }) {
  const { employee, permissions } = useSession()
  const admin = isAdminOrOwner(employee)
  if (admin || permissions.includes('agent_matrix')) return <MatrixChatView admin={admin} variant={variant} />
  if (variant !== 'page') return <p className="p-4 text-sm">محادثة ماتركس تحتاج صلاحية «محادثة ماتركس».</p>
  return (
    <div dir="rtl" className="mxc-shell mxc-shell--page mxc-locked">
      <div>
        <MatrixOrb size={130} />
        <p>محادثة ماتركس تحتاج صلاحية «محادثة ماتركس».</p>
        <Link to="/" className="mxc-btn">العودة إلى النظام</Link>
      </div>
    </div>
  )
}

type Trace = {
  text: string
  tools: string[]
  seconds: number
  phase: 'live' | 'done' | 'stopped' | 'error'
  open: boolean
}
type DisplayMessage = MatrixChatMessage & { trace?: Trace; live?: boolean; voice?: boolean }
const clock = () => performance.now()

function MatrixChatView({ admin, variant }: { admin: boolean; variant: Variant }) {
  const page = variant === 'page'
  const navigate = useNavigate()
  const { employee, permissions, gpsServiceId } = useSession()
  const owner = employee?.actualRole === 'OWNER'

  const [chats, setChats] = useState<MatrixChatRow[]>([])
  const [enabled, setEnabled] = useState(true)
  const [cur, setCur] = useState<string | null>(null)
  const [msgs, setMsgs] = useState<DisplayMessage[]>([])
  const [reload, setReload] = useState(0)
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyFailed, setHistoryFailed] = useState(false)
  const [historyReload, setHistoryReload] = useState(0)
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [text, setText] = useState('')
  // image: النسخة المعتمدة (مغطّاة) — هي بس تنرسل. draft: الأصلية، تبقى بالجهاز.
  const [image, setImage] = useState<string | null>(null)
  const [draft, setDraft] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [fixing, setFixing] = useState<string | null>(null)
  const [fixText, setFixText] = useState('')
  const [learned, setLearned] = useState<Set<string>>(new Set())
  const [lessons, setLessons] = useState<MatrixLesson[] | null>(null)
  const [zoom, setZoom] = useState<string | null>(null)
  const [copied, setCopied] = useState<string | null>(null)
  // الواجهة: أرقام حيّة + بطاقات حسب الصلاحية
  const [home, setHome] = useState<MatrixHome | null>(null)
  const [homeReload, setHomeReload] = useState(0)
  const [moreCards, setMoreCards] = useState(false)
  const [plusOpen, setPlusOpen] = useState(false)
  const [drawer, setDrawer] = useState<'rail' | 'history' | null>(null)
  // 🧭 القسم المفتوح بالقائمة (?area=) — زر الرجوع بالمتصفح يرجع للقسم السابق
  const [params, setParams] = useSearchParams()
  const [areaReload, setAreaReload] = useState(0)
  const [areaData, setAreaData] = useState<{ key: string; view?: MatrixAreaView; error?: string } | null>(null)
  // الجرس
  const [notifOpen, setNotifOpen] = useState(false)
  const [notifs, setNotifs] = useState<AppNotification[] | null>(null)
  const [unread, setUnread] = useState(0)
  const [notifReload, setNotifReload] = useState(0)
  const [full, setFull] = useState(false)
  // الصوت
  const [voiceReply, setVoiceReply] = useState(() => localStorage.getItem(VOICE_KEY) === '1')
  const [speakingId, setSpeakingId] = useState<string | null>(null)
  const [rec, setRec] = useState<'idle' | 'opening' | 'recording' | 'hearing'>('idle')
  const [recSecs, setRecSecs] = useState(0)

  const scroller = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const fileRef = useRef<HTMLInputElement>(null)
  const controller = useRef<AbortController | null>(null)
  const skipHistory = useRef<string | null>(null)
  const mounted = useRef(true)
  const started = useRef(0)
  const recorder = useRef<MediaRecorder | null>(null)
  const recCancel = useRef(false)
  const sendRef = useRef<(t: string, opts?: { voice?: boolean }) => Promise<void>>(async () => {})

  const voice = home?.voice ?? { listen: false, speak: false }
  const loadChats = () => setReload((n) => n + 1)

  // البحث بالسيرفر (العنوان ونص الرسائل) — بعد ما يوگف الكتابة شوية
  useEffect(() => {
    const t = window.setTimeout(() => setQuery(q.trim()), 300)
    return () => window.clearTimeout(t)
  }, [q])
  useEffect(() => {
    let alive = true
    api
      .getMatrixChats(query)
      .then((r) => {
        if (alive) {
          setChats(r.chats)
          setEnabled(r.enabled)
        }
      })
      .catch((e) => {
        if (alive) setErr(e.message)
      })
    return () => {
      alive = false
    }
  }, [reload, query])
  useEffect(() => {
    let alive = true
    api
      .getMatrixHome()
      .then((h) => {
        if (alive) setHome(h)
      })
      .catch(() => {
        /* الصفحة تشتغل بلا أرقام — المحادثة أهم */
      })
    return () => {
      alive = false
    }
  }, [homeReload])
  // القسم يُجلب بس إذا السيرفر عرضه لهالشخص (areas) — ما ننادي قسماً مو إله
  const areas = home?.areas?.length ? home.areas : [HOME_AREA]
  const wanted = page ? params.get('area') ?? 'home' : 'home'
  const area = areas.some((a) => a.key === wanted) ? wanted : 'home'
  const areaKey = `${area}#${areaReload}`
  useEffect(() => {
    if (area === 'home') return
    let alive = true
    const ctl = new AbortController()
    api
      .getMatrixArea(area, ctl.signal)
      .then((view) => {
        if (alive) setAreaData({ key: areaKey, view })
      })
      .catch((e: unknown) => {
        if (alive) setAreaData({ key: areaKey, error: e instanceof Error ? e.message : 'تعذّر تحميل القسم' })
      })
    return () => {
      alive = false
      ctl.abort()
    }
  }, [area, areaKey])
  const areaCur = area !== 'home' && areaData?.key === areaKey ? areaData : null
  useEffect(() => {
    if (!page) return
    let alive = true
    api
      .getNotifications()
      .then((r) => {
        if (alive) {
          setNotifs(r.notifications.slice(0, 30))
          setUnread(r.unreadCount)
        }
      })
      .catch(() => {
        /* الجرس يبقى بلا رقم */
      })
    return () => {
      alive = false
    }
  }, [page, notifReload])
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      controller.current?.abort()
      recCancel.current = true
      recorder.current?.stop()
      stopSpeaking()
    }
  }, [])
  useEffect(() => onSpeakingChange((on) => {
    if (!on) setSpeakingId(null)
  }), [])
  useEffect(() => {
    const on = () => setFull(!!document.fullscreenElement)
    document.addEventListener('fullscreenchange', on)
    return () => document.removeEventListener('fullscreenchange', on)
  }, [])
  useEffect(() => {
    if (!cur || skipHistory.current === cur) return
    let alive = true
    api
      .getMatrixChat(cur)
      .then((r) => {
        if (alive) {
          setMsgs(r)
          setHistoryLoading(false)
          setHistoryFailed(false)
        }
      })
      .catch((e) => {
        if (alive) {
          setErr(e.message)
          setHistoryLoading(false)
          setHistoryFailed(true)
        }
      })
    return () => {
      alive = false
    }
  }, [cur, historyReload])
  useEffect(() => {
    if (!busy) return
    const timer = window.setInterval(
      () =>
        setMsgs((rows) =>
          rows.map((m) =>
            m.trace?.phase === 'live'
              ? { ...m, trace: { ...m.trace, seconds: Math.floor((clock() - started.current) / 1000) } }
              : m,
          ),
        ),
      1000,
    )
    return () => window.clearInterval(timer)
  }, [busy])
  useEffect(() => {
    const el = scroller.current
    if (el && msgs.length) el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' })
  }, [msgs, busy])
  // الخانة تكبر ويا النص (حتى لو النص انحط من بطاقة)
  useEffect(() => {
    const el = inputRef.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${Math.min(el.scrollHeight, 180)}px`
  }, [text])
  // عدّاد البصمة + قطع تلقائي بعد دقيقتين
  useEffect(() => {
    if (rec !== 'recording') return
    const t = window.setInterval(() => {
      setRecSecs((s) => {
        if (s + 1 >= REC_MAX) recorder.current?.stop()
        return s + 1
      })
    }, 1000)
    return () => window.clearInterval(t)
  }, [rec])

  const attach = async (f: File | null | undefined) => {
    if (busy || !f || !f.type.startsWith('image/')) return
    try {
      setImage(null)
      setDraft(await shrink(f))
      setErr('')
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّرت قراءة الصورة')
    }
  }

  const clearChat = () => {
    skipHistory.current = null
    setCur(null)
    setMsgs([])
    setImage(null)
    setText('')
    setErr('')
    setHistoryLoading(false)
    setHistoryFailed(false)
    setFixing(null)
    setDrawer(null)
  }
  const newChat = () => {
    if (busy) return
    clearChat()
    setHomeReload((n) => n + 1)
    setAreaReload((n) => n + 1)
  }
  // فتح قسم من القائمة: يبقى داخل ماتركس، ويبدأ من واجهة القسم (أرقامه وقائمته وأسئلته)
  const openArea = (key: string) => {
    if (busy) return
    clearChat()
    if (key === area) {
      setAreaReload((n) => n + 1)
      return
    }
    setParams(
      (p) => {
        const n = new URLSearchParams(p)
        if (key === 'home') n.delete('area')
        else n.set('area', key)
        return n
      },
      { preventScrollReset: true },
    )
  }
  const selectChat = (id: string) => {
    setDrawer(null)
    if (busy || id === cur) return
    skipHistory.current = null
    setMsgs([])
    setCur(id)
    setHistoryLoading(true)
    setHistoryFailed(false)
    setErr('')
    setImage(null)
    setFixing(null)
  }
  const removeChat = async (id: string) => {
    if (!(await askConfirm('هل تريد حذف المحادثة؟'))) return
    try {
      await api.deleteMatrixChat(id)
      if (cur === id) newChat()
      loadChats()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر الحذف')
    }
  }

  const speak = (id: string, t: string) => {
    if (speakingId === id) {
      stopSpeaking()
      return
    }
    unlockAudio()
    const p = speakText(t, { fetch: api.matrixSpeak, who: 'ماتركس' })
    setSpeakingId(id)
    p.catch((e) => {
      if (mounted.current) setErr(e instanceof Error ? e.message : 'تعذّر تشغيل الصوت')
    }).finally(() => {
      if (mounted.current) setSpeakingId((c) => (c === id ? null : c))
    })
  }

  const send = async (t: string, opts: { voice?: boolean } = {}) => {
    const body = t.trim()
    if ((!body && !image) || busy || controller.current || historyLoading || historyFailed || !enabled) return
    setErr('')
    setBusy(true)
    setPlusOpen(false)
    if (opts.voice || voiceReply) unlockAudio()
    stopSpeaking()
    const abort = new AbortController()
    controller.current = abort
    started.current = clock()
    const img = image
    const userId = `local-user-${crypto.randomUUID()}`
    const liveId = `local-answer-${crypto.randomUUID()}`
    const at = new Date().toISOString()
    const final: { msg: MatrixChatMessage | null } = { msg: null }
    setMsgs((rows) => [
      ...rows,
      { id: userId, role: 'USER', text: body || 'ما هذه الشاشة؟', steps: null, image: img, createdAt: at, voice: opts.voice },
      {
        id: liveId,
        role: 'ASSISTANT',
        text: '',
        steps: null,
        createdAt: at,
        live: true,
        trace: { text: '', tools: [], seconds: 0, phase: 'live', open: false },
      },
    ])
    setText('')
    setImage(null)
    let id = cur
    try {
      if (!id) {
        const c = await api.createMatrixChat(abort.signal)
        if (!mounted.current) return
        if (abort.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        id = c.id
        skipHistory.current = c.id
        setCur(c.id)
      }
      window.dispatchEvent(new Event('matrix-mangekyo')) // (ع) 10-13: ماتركس يشتغل — مانغكيو
      await streamMatrixChat(
        id,
        body,
        img ?? undefined,
        (event) => {
          if (!mounted.current || abort.signal.aborted) return
          if (event.type === 'done') final.msg = event.message
          setMsgs((rows) =>
            rows.map((m) => {
              if (m.id !== liveId || !m.trace) return m
              const trace = m.trace
              if (event.type === 'thinking') return { ...m, trace: { ...trace, text: trace.text + event.text } }
              if (event.type === 'tool')
                return {
                  ...m,
                  trace: { ...trace, tools: [...trace.tools, event.name], text: `${trace.text}\n🔎 ${toolName(event.name)}…\n` },
                }
              if (event.type === 'text') return { ...m, text: event.text }
              if (event.type === 'done')
                return {
                  ...event.message,
                  trace: { ...trace, seconds: Math.floor((clock() - started.current) / 1000), phase: 'done', open: false },
                }
              return m
            }),
          )
        },
        abort.signal,
      )
      // 🔊 بصمة ← رد بالصوت. والكتابة تنقرا بس إذا «يرد بالصوت» مشغّل
      const done = final.msg
      if (mounted.current && done && done.text && (opts.voice || voiceReply)) speak(done.id, done.text)
    } catch (e) {
      if (!mounted.current) return
      const stopped = abort.signal.aborted
      setErr(stopped ? 'أوقفتَ الرد وأُعيد نصّك إلى الخانة، وقد يكون السؤال محفوظاً في المحادثة.' : e instanceof Error ? e.message : 'تعذر الإرسال')
      setMsgs((rows) =>
        rows.map((m) =>
          m.id === liveId && m.trace
            ? {
                ...m,
                trace: { ...m.trace, phase: stopped ? 'stopped' : 'error', open: false, seconds: Math.floor((clock() - started.current) / 1000) },
              }
            : m,
        ),
      )
      setText(body)
      setImage(img)
    } finally {
      if (mounted.current) {
        setBusy(false)
        loadChats()
      }
      if (controller.current === abort) controller.current = null
    }
  }
  // البصمة تخلص بعد ما يتغيّر الرسم — تنادي آخر نسخة من send (المحادثة الحالية والصورة)
  useEffect(() => {
    sendRef.current = send
  })

  // ═══ 🎙️ البصمة ═══
  const startRec = async () => {
    if (rec !== 'idle' || busy || !enabled) return
    unlockAudio() // الرد الصوتي يوصل بعدين — آيفون يريد الفتح بنفس الضغطة
    stopSpeaking()
    setErr('')
    if (!voice.listen) {
      setErr('تحويل الصوت غير متاح حالياً — اكتب سؤالك بدلاً من ذلك')
      return
    }
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      setErr('هذا المتصفح لا يدعم تسجيل الصوت — اكتب سؤالك بدلاً من ذلك')
      return
    }
    setRec('opening')
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      if (!mounted.current) {
        stream.getTracks().forEach((x) => x.stop())
        return
      }
      const r = new MediaRecorder(stream)
      const chunks: Blob[] = []
      recCancel.current = false
      r.ondataavailable = (e) => {
        if (e.data.size) chunks.push(e.data)
      }
      r.onstop = () => {
        stream.getTracks().forEach((x) => x.stop())
        recorder.current = null
        if (recCancel.current || !mounted.current) {
          if (mounted.current) setRec('idle')
          return
        }
        const blob = new Blob(chunks, { type: r.mimeType || chunks[0]?.type || 'audio/mp4' })
        if (blob.size < 1500) {
          setRec('idle')
          setErr('التسجيل قصير جداً — اضغط الميكروفون وتحدّث، ثم اضغط ✓')
          return
        }
        void hear(blob)
      }
      recorder.current = r
      r.start()
      setRecSecs(0)
      setRec('recording')
    } catch {
      setRec('idle')
      setErr('تعذّر فتح الميكروفون. اسمح باستخدامه من إعدادات المتصفح أو اكتب سؤالك.')
    }
  }
  const stopRec = (cancel: boolean) => {
    recCancel.current = cancel
    if (recorder.current?.state === 'recording') recorder.current.stop()
    else setRec('idle')
  }
  const hear = async (blob: Blob) => {
    setRec('hearing')
    try {
      const r = await api.transcribeMatrix(blob)
      if (!mounted.current) return
      setRec('idle')
      void sendRef.current(r.text, { voice: true })
    } catch (e) {
      if (!mounted.current) return
      setRec('idle')
      setErr(e instanceof Error ? e.message : 'تعذّر فهم التسجيل الصوتي — أعد المحاولة أو اكتب سؤالك')
    }
  }
  const toggleVoiceReply = () => {
    const on = !voiceReply
    setVoiceReply(on)
    localStorage.setItem(VOICE_KEY, on ? '1' : '0')
    if (on) unlockAudio()
    else stopSpeaking()
  }

  const saveFix = async (msgId: string) => {
    if (!cur || fixText.trim().length < 5) return
    try {
      await api.correctMatrixChat(cur, msgId, fixText.trim())
      setLearned((s) => new Set(s).add(msgId))
      setMsgs((m) => [
        ...m,
        { id: 'fix' + msgId, role: 'USER', text: 'تصحيح: ' + fixText.trim(), steps: null, createdAt: new Date().toISOString() },
      ])
      setFixing(null)
      setFixText('')
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذر حفظ التصحيح')
    }
  }
  const openLessons = () => {
    setPlusOpen(false)
    if (!admin) return
    api
      .getMatrixLessons()
      .then(setLessons)
      .catch(() => setLessons([]))
  }

  // بطاقة «املأ»: النص ينحط بالخانة والجزء الي بين قوسين يتحدد حتى يكتب فوگه
  const fill = (p: string) => {
    setText(p)
    setPlusOpen(false)
    window.requestAnimationFrame(() => {
      const el = inputRef.current
      if (!el) return
      el.focus()
      const a = p.indexOf('(')
      const b = p.indexOf(')', a)
      if (a >= 0 && b > a) el.setSelectionRange(a, b + 1)
      else el.setSelectionRange(p.length, p.length)
    })
  }
  const runAction = (a: MatrixHomeAction) => (a.fill ? fill(a.prompt) : void send(a.prompt))
  const openNotifs = () => {
    setNotifOpen((o) => !o)
    setNotifReload((n) => n + 1)
  }
  const tileClick = (t: MatrixHomeTile) => {
    if (t.panel === 'notifications') {
      if (page) openNotifs()
      else navigate('/')
    } else if (t.to) navigate(t.to)
    else if (t.ask) void send(t.ask)
  }
  const canOpen = (path: string) => owner || isPathAllowed(path, { employee, permissions, gpsServiceId }) !== false
  const openNotif = async (n: AppNotification) => {
    if (!n.read) {
      setNotifs((rows) => rows?.map((x) => (x.id === n.id ? { ...x, read: true } : x)) ?? null)
      setUnread((u) => Math.max(0, u - 1))
      api.markNotificationRead(n.id).catch(() => {})
    }
    const to = notifTarget(n, canOpen)
    if (to) navigate(to)
  }
  const readAll = async () => {
    try {
      await api.markAllNotificationsRead()
      setNotifs((rows) => rows?.map((x) => ({ ...x, read: true })) ?? null)
      setUnread(0)
      setHomeReload((n) => n + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر التحديث')
    }
  }
  const toggleFull = () => {
    if (document.fullscreenElement) void document.exitFullscreen().catch(() => {})
    else void document.documentElement.requestFullscreen?.().catch(() => {})
  }
  const copy = async (id: string, t: string) => {
    if (await copyText(t)) {
      setCopied(id)
      window.setTimeout(() => setCopied((c) => (c === id ? null : c)), 1500)
    }
  }

  const today = todayBaghdad()
  const yesterday = dayBefore(today)
  const searching = query !== ''
  const groups: { title: string; rows: MatrixChatRow[] }[] = searching
    ? [{ title: 'نتائج البحث', rows: chats }]
    : [
        { title: 'محادثات حديثة', rows: chats.slice(0, 5) },
        { title: 'أقدم', rows: chats.slice(5) },
      ]
  const actions = home?.actions ?? []
  const shownActions = moreCards ? actions : actions.slice(0, CARDS_SHOWN)
  const firstName = employee?.name?.trim().split(/\s+/)[0] ?? ''
  const locked = !enabled || historyLoading || historyFailed
  const fullSupported = typeof document !== 'undefined' && !!document.fullscreenEnabled

  // ── سجل المحادثات (يسار الصفحة، أو درج بالموبايل) ──
  const historyPanel = (
    <>
      {/* RTL: أول عنصر يمين — فالترتيب (سدّ، ملء الشاشة، الجرس، الصورة) يطلع مثل التصميم: الصورة أقصى اليسار */}
      <div className="mxc-hist-top">
        <button type="button" className="mxc-iconbtn mxc-only-drawer" onClick={() => setDrawer(null)} aria-label="إغلاق">
          <MxIcon n="close" />
        </button>
        {fullSupported && (
          <button type="button" className="mxc-iconbtn" onClick={toggleFull} aria-label="ملء الشاشة" title={full ? 'خروج من ملء الشاشة' : 'ملء الشاشة'}>
            <MxIcon n={full ? 'shrink' : 'expand'} />
          </button>
        )}
        <button type="button" className="mxc-iconbtn mxc-bell" onClick={openNotifs} aria-label="التنبيهات" title="التنبيهات">
          <MxIcon n="bell" />
          {unread > 0 && <span className="mxc-dot">{unread > 99 ? '99+' : unread}</span>}
        </button>
        <Link to="/profile" className="mxc-avatar" title="ملفي الشخصي">
          {employee && <EmployeeAvatar name={employee.name} photoUrl={employee.photoUrl} size="sm" />}
        </Link>
      </div>
      <button type="button" className="mxc-new" disabled={busy} onClick={newChat}>
        <MxIcon n="plus" /> محادثة جديدة
      </button>
      <label className="mxc-search">
        <MxIcon n="search" />
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="ابحث في المحادثات..." aria-label="ابحث في المحادثات" maxLength={80} />
        {q && (
          <button type="button" onClick={() => setQ('')} aria-label="مسح البحث">
            <MxIcon n="close" />
          </button>
        )}
      </label>
      <div className="mxc-hist-list">
        {groups.map((g) =>
          g.rows.length === 0 ? null : (
            <section key={g.title}>
              <h3>{g.title}</h3>
              {g.rows.map((c) => (
                <div key={c.id} className={`mxc-hist-item ${cur === c.id ? 'is-active' : ''}`}>
                  <button type="button" disabled={busy} onClick={() => selectChat(c.id)} className="mxc-hist-open">
                    <MxIcon n="chat" />
                    <span className="mxc-hist-title">{c.title}</span>
                    <span className="mxc-hist-time">{chatWhen(c.updatedAt, today, yesterday)}</span>
                  </button>
                  <button type="button" disabled={busy} className="mxc-hist-del" title="حذف" aria-label={`حذف ${c.title}`} onClick={() => void removeChat(c.id)}>
                    <MxIcon n="trash" />
                  </button>
                </div>
              ))}
            </section>
          ),
        )}
        {chats.length === 0 && <p className="mxc-muted mxc-pad">{searching ? 'لا توجد محادثة تطابق البحث.' : 'لا توجد محادثات بعد.'}</p>}
      </div>
      {admin && (
        <button type="button" className="mxc-lessons" onClick={openLessons}>
          <MxIcon n="bulb" /> دروس ماتركس
        </button>
      )}
    </>
  )

  // ── الواجهة الأولى (بلا رسائل) ──
  const hero = (
    <div className="mxc-hero">
      <MatrixOrb size={page ? 168 : 104} busy={busy} />
      <h1>
        مرحباً{firstName ? ` ${firstName}` : ''}، أنا <span>ماتركس</span>
      </h1>
      <p className="mxc-sub">مساعدك الذكي لإدارة أعمال شركة الأماني المتحدة</p>
      {home && home.tiles.length > 0 && (
        <div className="mxc-tiles" style={{ '--n': Math.min(4, home.tiles.length) } as CSSProperties}>
          {home.tiles.map((t) => (
            <button key={t.key} type="button" className={`mxc-tile tone-${t.tone}`} onClick={() => tileClick(t)} disabled={!!t.ask && locked}
              title={t.ask ? 'اسأل ماتركس عنها' : t.to ? 'افتح الشاشة' : 'اعرض التنبيهات'}>
              <MxIcon n={t.icon} />
              <span className="mxc-tile-v">{num(t.value)}</span>
              <span className="mxc-tile-l">{t.label}</span>
              {t.hint && <span className="mxc-tile-h">{t.hint}</span>}
            </button>
          ))}
        </div>
      )}
      {actions.length > 0 && (
        <>
          <h2>ماذا تريد أن تفعل اليوم؟</h2>
          <div className="mxc-cards" style={{ '--n': Math.min(4, shownActions.length) } as CSSProperties}>
            {shownActions.map((a) => (
              <button key={a.key} type="button" className="mxc-card" onClick={() => runAction(a)} disabled={locked} title={a.prompt}>
                <MxIcon n={a.icon} />
                <b>{a.title}</b>
                <span>{a.sub}</span>
              </button>
            ))}
          </div>
          {actions.length > CARDS_SHOWN && (
            <button type="button" className="mxc-more" onClick={() => setMoreCards((m) => !m)}>
              {moreCards ? 'عرض أقل' : `＋ ${actions.length - CARDS_SHOWN} مهام أخرى يستطيع ماتركس تنفيذها`}
            </button>
          )}
        </>
      )}
      {/* (مراجعة 12-19) سبب الإطفاء (الخادم ومفتاح الذكاء) للمالك والمدير بس — الموظف يشوف «غير متاح» */}
      {!enabled && <p className="mxc-warn">{admin ? 'ماتركس غير مفعّل على الخادم حالياً — يحتاج مفتاح الذكاء الاصطناعي.' : 'ماتركس غير متاح حالياً — جرّب بعد شوية.'}</p>}
    </div>
  )

  // ── قسم من القائمة اليمنى — تفاصيله داخل ماتركس (ع 12-17) ──
  const areaMeta = areas.find((a) => a.key === area) ?? HOME_AREA
  const view = areaCur?.view
  const areaPane = (
    <div className="mxc-area">
      <header className="mxc-area-head">
        <span className="mxc-area-ic">
          <MxIcon n={areaMeta.icon} />
        </span>
        <div>
          <h1>{areaMeta.title}</h1>
          {areaMeta.sub && <p>{areaMeta.sub}</p>}
        </div>
        <button type="button" className="mxc-iconbtn" onClick={() => setAreaReload((n) => n + 1)} disabled={!areaCur} aria-label="تحديث القسم" title="تحديث">
          <MxIcon n="refresh" />
        </button>
      </header>
      {!areaCur && (
        <p className="mxc-muted mxc-area-wait" role="status">
          جارٍ تحميل {areaMeta.title}…
        </p>
      )}
      {areaCur?.error && (
        <div className="mxc-area-err" role="alert">
          <p>{areaCur.error}</p>
          <button type="button" className="mxc-btn" onClick={() => setAreaReload((n) => n + 1)}>
            أعد المحاولة
          </button>
        </div>
      )}
      {view && (
        <>
          {view.tiles.length > 0 && (
            <div className="mxc-tiles mxc-area-tiles" style={{ '--n': Math.min(4, view.tiles.length) } as CSSProperties}>
              {view.tiles.map((t) => (
                <button key={t.key} type="button" className={`mxc-tile tone-${t.tone}`} onClick={() => tileClick(t)} disabled={!t.ask || locked}
                  title={t.ask ? 'اسأل ماتركس عنها' : undefined}>
                  <MxIcon n={t.icon} />
                  <span className="mxc-tile-v">{num(t.value)}</span>
                  <span className="mxc-tile-l">{t.label}</span>
                  {t.hint && <span className="mxc-tile-h">{t.hint}</span>}
                </button>
              ))}
            </div>
          )}
          {(view.listTitle || view.items.length > 0) && (
            <section className="mxc-area-list">
              <h2>{view.listTitle}</h2>
              {view.items.length === 0 ? (
                <p className="mxc-muted mxc-area-empty">لا يوجد ما يحتاج انتباهك هنا الآن.</p>
              ) : (
                <ul>
                  {view.items.map((it) => (
                    <li key={it.key}>
                      {it.ask ? (
                        <button type="button" className={`mxc-area-item tone-${it.tone ?? 'blue'}`} onClick={() => void send(it.ask!)} disabled={locked}
                          title="اسأل ماتركس عنه">
                          <span className="mxc-area-txt">
                            <b>{it.title}</b>
                            {it.sub && <small>{it.sub}</small>}
                          </span>
                          {it.badge && <span className="mxc-area-badge">{it.badge}</span>}
                          <MxIcon n="chev" />
                        </button>
                      ) : (
                        <div className={`mxc-area-item tone-${it.tone ?? 'blue'}`}>
                          <span className="mxc-area-txt">
                            <b>{it.title}</b>
                            {it.sub && <small>{it.sub}</small>}
                          </span>
                          {it.badge && <span className="mxc-area-badge">{it.badge}</span>}
                        </div>
                      )}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          )}
          {view.actions.length > 0 && (
            <>
              <h2 className="mxc-area-h2">اسأل ماتركس عن {areaMeta.title}</h2>
              <div className="mxc-cards" style={{ '--n': Math.min(4, view.actions.length) } as CSSProperties}>
                {view.actions.map((a) => (
                  <button key={a.key} type="button" className="mxc-card" onClick={() => runAction(a)} disabled={locked} title={a.prompt}>
                    <MxIcon n={a.icon} />
                    <b>{a.title}</b>
                    <span>{a.sub}</span>
                  </button>
                ))}
              </div>
            </>
          )}
        </>
      )}
    </div>
  )

  const thread = (
    <div className="mxc-thread">
      {historyLoading && <p className="mxc-muted" role="status">جارٍ تحميل المحادثة…</p>}
      {historyFailed && (
        <button
          type="button"
          className="mxc-btn"
          onClick={() => {
            setHistoryLoading(true)
            setHistoryFailed(false)
            setHistoryReload((n) => n + 1)
          }}
        >
          أعد جلب المحادثة
        </button>
      )}
      {msgs.map((m) =>
        m.role === 'USER' ? (
          <div key={m.id} className="mxc-msg mxc-msg--me">
            <div className="mxc-bubble">
              {m.image && (
                <button type="button" onClick={() => setZoom(m.image ?? null)} className="mxc-shot">
                  <img src={m.image} alt="لقطة شاشة" />
                </button>
              )}
              <p>
                {m.voice && <span className="mxc-voice-tag" title="رسالة صوتية"><MxIcon n="mic" /></span>}
                {m.text}
              </p>
            </div>
          </div>
        ) : (
          <div key={m.id} className="mxc-msg mxc-msg--ai">
            <span className="mxc-msg-av" aria-hidden="true">M</span>
            <div className="mxc-msg-body">
              {m.trace && (m.trace.phase !== 'done' || m.trace.text || m.trace.tools.length > 0) && (
                <div className={`mxc-trace ${m.trace.phase === 'live' ? 'is-live' : ''}`}>
                  <button
                    type="button"
                    aria-expanded={m.trace.open}
                    onClick={() =>
                      setMsgs((rows) => rows.map((row) => (row.id === m.id && row.trace ? { ...row, trace: { ...row.trace, open: !row.trace.open } } : row)))
                    }
                  >
                    <span className="mxc-trace-dot" />
                    {m.trace.phase === 'live'
                      ? m.trace.tools.length
                        ? `يبحث في: ${toolName(m.trace.tools[m.trace.tools.length - 1])} · ${m.trace.seconds}ث`
                        : `يفكّر… ${m.trace.seconds}ث`
                      : `${m.trace.phase === 'done' ? 'فكّر' : m.trace.phase === 'stopped' ? 'توقّف بعد' : 'انقطع بعد'} ${m.trace.seconds}ث${m.trace.tools.length ? ` · ${m.trace.tools.length} أدوات` : ''}`}
                    <span className="mxc-trace-more">{m.trace.open ? 'إخفاء' : 'التفاصيل'}</span>
                  </button>
                  {m.trace.open && <pre dir="auto">{m.trace.text.trim() || 'ينتظر النموذج…'}</pre>}
                </div>
              )}
              {m.text ? (
                <MatrixRich text={m.text} />
              ) : m.trace?.phase === 'live' ? (
                <span className="mxc-typing"><i /><i /><i /></span>
              ) : m.live ? (
                <p className="mxc-muted">لم يصل رد — أُعيد سؤالك إلى الخانة.</p>
              ) : null}
              {!m.live && m.text && (
                <div className="mxc-msg-foot">
                  {m.steps && (
                    <span className="mxc-tools">
                      <MxIcon n="search" />
                      {[...new Set(m.steps.split(','))].map(toolName).join('، ')}
                    </span>
                  )}
                  <span className="mxc-msg-acts">
                    <button type="button" onClick={() => speak(m.id, m.text)} className={speakingId === m.id ? 'is-on' : ''} title={speakingId === m.id ? 'إيقاف الصوت' : 'الاستماع إلى الرد'}>
                      <MxIcon n={speakingId === m.id ? 'stop' : 'speaker'} />
                      {speakingId === m.id ? 'إيقاف' : 'استمع'}
                    </button>
                    <button type="button" onClick={() => void copy(m.id, m.text)} title="نسخ الرد">
                      <MxIcon n={copied === m.id ? 'check' : 'copy'} />
                      {copied === m.id ? 'تم النسخ' : 'نسخ'}
                    </button>
                    {cur && !m.id.startsWith('fix') && !m.id.startsWith('local-') && <AgentFeedback path={`/matrix/chats/${cur}/messages/${m.id}/feedback`} />}
                    {!admin || m.id.startsWith('local-') ? null : learned.has(m.id) ? (
                      <span className="mxc-learned">✓ ماتركس تعلّم</span>
                    ) : (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => {
                          setFixing(m.id)
                          setFixText('')
                        }}
                        className="mxc-fix"
                      >
                        👎 خطأ — صحّحه
                      </button>
                    )}
                  </span>
                </div>
              )}
              {fixing === m.id && (
                <div className="mxc-fixbox">
                  <textarea
                    autoFocus
                    value={fixText}
                    onChange={(e) => setFixText(e.target.value)}
                    rows={2}
                    placeholder="ما الصحيح؟ مثلاً: الحجز بانتظار موافقة الزبون يعني أن الزبون سيعود بالرد، لا أن الموظف مقصّر"
                  />
                  <div>
                    <button type="button" disabled={fixText.trim().length < 5} onClick={() => void saveFix(m.id)} className="mxc-btn mxc-btn--warn">
                      علّمه
                    </button>
                    <button type="button" onClick={() => setFixing(null)} className="mxc-btn mxc-btn--ghost">
                      إلغاء
                    </button>
                  </div>
                </div>
              )}
            </div>
          </div>
        ),
      )}
    </div>
  )

  const composer = (
    <div className="mxc-compose-wrap">
      {err && (
        <p role="alert" className="mxc-err">
          {err}
          <button type="button" onClick={() => setErr('')} aria-label="إغلاق">
            <MxIcon n="close" />
          </button>
        </p>
      )}
      {image && (
        <div className="mxc-attach">
          <img src={image} alt="المرفق" />
          <span>الصورة جاهزة — اكتب سؤالك أو أرسلها كما هي</span>
          <button type="button" onClick={() => setImage(null)} aria-label="إزالة الصورة">
            <MxIcon n="close" />
          </button>
        </div>
      )}
      {plusOpen && (
        <div className="mxc-plus" role="menu">
          {actions.map((a) => (
            <button key={a.key} type="button" role="menuitem" onClick={() => runAction(a)} disabled={locked}>
              <MxIcon n={a.icon} />
              <span>
                <b>{a.title}</b>
                <small>{a.sub}</small>
              </span>
            </button>
          ))}
          {admin && (
            <button type="button" role="menuitem" onClick={openLessons}>
              <MxIcon n="bulb" />
              <span>
                <b>دروس ماتركس</b>
                <small>التصحيحات التي تعلّمها</small>
              </span>
            </button>
          )}
        </div>
      )}
      <form
        className={`mxc-compose ${rec === 'recording' ? 'is-rec' : ''}`}
        onSubmit={(e) => {
          e.preventDefault()
          void send(text)
        }}
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => {
          e.preventDefault()
          void attach(e.dataTransfer.files?.[0])
        }}
      >
        {busy ? (
          <button key="stop" type="button" className="mxc-send mxc-send--stop" onClick={() => controller.current?.abort()} aria-label="إيقاف الرد" title="إيقاف">
            <MxIcon n="stop" />
          </button>
        ) : rec === 'recording' ? (
          <button key="rec-send" type="button" className="mxc-send" onClick={() => stopRec(false)} aria-label="أرسل التسجيل" title="أرسل التسجيل">
            <MxIcon n="check" />
          </button>
        ) : (
          <button key="send" type="submit" className="mxc-send" disabled={locked || (!text.trim() && !image)} aria-label="إرسال" title="إرسال (Enter)">
            <MxIcon n="send" />
          </button>
        )}
        {rec === 'recording' || rec === 'hearing' || rec === 'opening' ? (
          <div className="mxc-rec" role="status">
            <span className="mxc-rec-dot" />
            {rec === 'recording' ? (
              <>
                <b>جارٍ التسجيل {mmss(recSecs)}</b>
                <span className="mxc-rec-bars" aria-hidden="true">
                  {Array.from({ length: 14 }, (_, i) => (
                    <i key={i} style={{ animationDelay: `${(i % 7) * 0.09}s` }} />
                  ))}
                </span>
                <button type="button" className="mxc-rec-cancel" onClick={() => stopRec(true)}>
                  إلغاء
                </button>
              </>
            ) : (
              <b>{rec === 'opening' ? 'جارٍ فتح الميكروفون…' : 'ماتركس يستمع إلى التسجيل…'}</b>
            )}
          </div>
        ) : (
          <textarea
            ref={inputRef}
            aria-label="رسالتك لماتركس"
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={1}
            disabled={locked || busy}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                void send(text)
              }
            }}
            onPaste={(e) => {
              const f = [...e.clipboardData.files].find((x) => x.type.startsWith('image/'))
              if (f) {
                e.preventDefault()
                void attach(f)
              }
            }}
            placeholder={enabled ? 'اكتب سؤالك أو طلبك هنا...' : admin ? 'ماتركس غير مفعّل على الخادم' : 'ماتركس غير متاح حالياً'}
          />
        )}
        <div className="mxc-tools-row">
          <button type="button" className={`mxc-tool ${voiceReply ? 'is-on' : ''}`} onClick={toggleVoiceReply} aria-pressed={voiceReply} aria-label="الرد الصوتي" title={voiceReply ? 'الرد الصوتي: مفعّل' : 'الرد الصوتي: متوقف (الرسالة الصوتية يُردّ عليها بالصوت دائماً)'}>
            <MxIcon n={voiceReply ? 'speaker' : 'speakerOff'} />
          </button>
          <input
            ref={fileRef}
            type="file"
            accept="image/*"
            className="hidden"
            onChange={(e) => {
              void attach(e.target.files?.[0])
              e.target.value = ''
            }}
          />
          <button type="button" className="mxc-tool" disabled={locked || busy || rec !== 'idle'} onClick={() => fileRef.current?.click()} aria-label="إرفاق لقطة شاشة" title="إرفاق لقطة شاشة من النظام (أو ألصقها بـ Ctrl+V)">
            <MxIcon n="image" />
          </button>
          <button type="button" className={`mxc-tool ${plusOpen ? 'is-on' : ''}`} onClick={() => setPlusOpen((o) => !o)} disabled={rec !== 'idle'} aria-label="ماذا يستطيع ماتركس أن يفعل؟" title="ماذا يستطيع ماتركس أن يفعل؟" aria-expanded={plusOpen}>
            <MxIcon n="plus" />
          </button>
          <button
            type="button"
            className={`mxc-mic ${rec === 'recording' ? 'is-rec' : ''} ${voice.listen ? '' : 'is-off'}`}
            onClick={() => (rec === 'recording' ? stopRec(false) : void startRec())}
            disabled={locked || busy || rec === 'hearing' || rec === 'opening'}
            aria-label={rec === 'recording' ? 'أرسل التسجيل' : 'سجّل رسالة صوتية'}
            title={voice.listen ? (rec === 'recording' ? 'اضغط للإرسال' : 'سجّل رسالة صوتية — يفهمها ماتركس ويردّ بالصوت') : 'تحويل الصوت غير متاح حالياً'}
          >
            <MxIcon n="mic" />
          </button>
        </div>
      </form>
      <p className="mxc-foot-note">يطّلع ماتركس على بيانات الشركة ضمن صلاحياتك، ولا ينفّذ أي إجراء إلا بطلبك وتأكيدك.</p>
    </div>
  )

  const notifPanel = notifOpen && page && (
    <div className="mxc-notifs" role="dialog" aria-label="التنبيهات">
      <header>
        <b>التنبيهات {unread > 0 && <span className="mxc-badge">{unread}</span>}</b>
        <span>
          {unread > 0 && (
            <button type="button" onClick={() => void readAll()}>
              تعليم الكل كمقروء
            </button>
          )}
          <button type="button" onClick={() => setNotifOpen(false)} aria-label="إغلاق">
            <MxIcon n="close" />
          </button>
        </span>
      </header>
      <div>
        {notifs === null && <p className="mxc-muted mxc-pad">جارٍ التحميل…</p>}
        {notifs?.length === 0 && <p className="mxc-muted mxc-pad">لا توجد تنبيهات.</p>}
        {notifs?.map((n) => (
          <button key={n.id} type="button" className={`mxc-notif ${n.read ? '' : 'is-new'}`} onClick={() => void openNotif(n)}>
            <span>{n.message}</span>
            <small>{chatWhen(n.createdAt, today, yesterday)}</small>
          </button>
        ))}
      </div>
    </div>
  )

  const main = (
    <main className="mxc-main">
      {page ? (
        <div className="mxc-topbar">
          <button type="button" className="mxc-iconbtn" onClick={() => setDrawer('rail')} aria-label="القائمة">
            <MxIcon n="menu" />
          </button>
          <span className="mxc-topbar-brand">
            <MatrixOrb size={34} busy={busy} />
            ماتركس
          </span>
          <button type="button" className="mxc-iconbtn mxc-bell" onClick={openNotifs} aria-label="التنبيهات">
            <MxIcon n="bell" />
            {unread > 0 && <span className="mxc-dot">{unread > 99 ? '99+' : unread}</span>}
          </button>
          <button type="button" className="mxc-iconbtn" onClick={() => setDrawer('history')} aria-label="المحادثات">
            <MxIcon n="history" />
          </button>
        </div>
      ) : (
        <div className="mxc-compact-bar">
          <select aria-label="محادثات ماتركس" disabled={busy} value={cur ?? ''} onChange={(e) => (e.target.value ? selectChat(e.target.value) : newChat())}>
            <option value="">＋ محادثة جديدة</option>
            {chats.map((c) => (
              <option key={c.id} value={c.id}>
                {c.title}
              </option>
            ))}
          </select>
          {cur && (
            <button type="button" className="mxc-iconbtn" onClick={newChat} disabled={busy} aria-label="محادثة جديدة" title="محادثة جديدة">
              <MxIcon n="plus" />
            </button>
          )}
          {variant === 'embed' && (
            <Link to="/matrix-chat" className="mxc-iconbtn" aria-label="صفحة كاملة" title="صفحة كاملة">
              <MxIcon n="expand" />
            </Link>
          )}
        </div>
      )}
      <div className="mxc-scroll" ref={scroller}>
        {msgs.length === 0 && !historyLoading && !historyFailed ? (area === 'home' ? hero : areaPane) : thread}
      </div>
      {composer}
    </main>
  )

  return (
    <div dir="rtl" className={`mxc-shell mxc-shell--${variant} ${drawer ? `has-${drawer}` : ''}`}>
      {page && (
        <aside className="mxc-rail" aria-label="قائمة ماتركس">
          <button type="button" className="mxc-brand" onClick={() => openArea('home')} disabled={busy} title="واجهة ماتركس">
            <span className="mxc-brand-logo">
              <img src={`${import.meta.env.BASE_URL}favicon.png?v=3`} alt="شعار شركة الأماني المتحدة" />
            </span>
            <span>
              <b>شركة الأماني المتحدة</b>
              <small>AL-AMANI UNITED</small>
            </span>
          </button>
          <button type="button" className="mxc-rail-active" onClick={() => openArea('home')} disabled={busy} title="واجهة ماتركس">
            <MatrixOrb size={52} busy={busy} />
            <span>
              <b>ماتركس</b>
              <small>المساعد الذكي</small>
            </span>
          </button>
          {/* كل بند يفتح قسمه داخل ماتركس — ما يطلع للنظام */}
          <nav className="mxc-rail-nav" aria-label="أقسام ماتركس">
            {areas.map((a) => (
              <button key={a.key} type="button" className={a.key === area ? 'is-active' : ''} aria-current={a.key === area ? 'page' : undefined}
                onClick={() => openArea(a.key)} disabled={busy} title={a.sub || undefined}>
                <MxIcon n={a.icon} />
                {a.title}
              </button>
            ))}
          </nav>
          <Link to="/" className="mxc-rail-exit" onClick={() => setDrawer(null)}>
            <MxIcon n="back" />
            العودة إلى النظام
          </Link>
          <MatrixWaves />
        </aside>
      )}
      {main}
      {page && <aside className="mxc-history" aria-label="سجل المحادثات">{historyPanel}</aside>}
      {page && drawer && <button type="button" className="mxc-scrim" aria-label="إغلاق" onClick={() => setDrawer(null)} />}
      {notifPanel}

      {draft && (
        <ScreenshotRedactor
          src={draft}
          onDone={(redacted) => {
            setImage(redacted)
            setDraft(null)
          }}
          onCancel={() => setDraft(null)}
        />
      )}

      {zoom && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4" onClick={() => setZoom(null)}>
          <img src={zoom} alt="لقطة شاشة" className="max-h-full max-w-full rounded-xl" />
        </div>
      )}

      {lessons && (
        <Modal title={<>🧠 دروس ماتركس ({lessons.length})</>} onClose={() => setLessons(null)} size="md">
          <p className="mb-3 text-xs text-slate-500">
            كل تصحيح تكتبه يصبح درساً، ويلتزم به ماتركس في كل محادثة قادمة. وإذا أصبح درس قديماً أو خاطئاً، فأوقفه.
          </p>
          {lessons.length === 0 && (
            <p className="p-4 text-center text-sm text-slate-400">لا توجد دروس بعد — عندما يخطئ ماتركس اضغط «👎 خطأ — صحّحه».</p>
          )}
          <div className="space-y-2">
            {lessons.map((l) => (
              <div key={l.id} className="rounded-xl border border-slate-200 p-3">
                <p className="text-sm font-bold text-slate-800">{l.text}</p>
                {l.context && <p className="mt-1 text-[11px] text-slate-400">على سؤال: «{l.context}»</p>}
                <div className="mt-1.5 flex items-center justify-between text-[11px] text-slate-400">
                  <span>
                    {l.by ?? '—'} · {fmtDate(l.createdAt)}
                  </span>
                  <button
                    type="button"
                    onClick={async () => {
                      if (await askConfirm('هل تريد إيقاف هذا الدرس؟'))
                        api.disableMatrixLesson(l.id).then(() => setLessons((x) => x?.filter((y) => y.id !== l.id) ?? null))
                    }}
                    className="font-bold text-rose-500 hover:text-rose-700"
                  >
                    أوقفه
                  </button>
                </div>
              </div>
            ))}
          </div>
        </Modal>
      )}
    </div>
  )
}
