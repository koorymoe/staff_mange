import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import AgentFeedback from '../AgentFeedback'
import EmployeeAvatar from '../EmployeeAvatar'
import MatrixRich from '../MatrixRich'
import { isPathAllowed } from '../navTree'
import {
  api,
  apiRequest,
  streamSecretaryMessage,
  type ExtraTask,
  type Notification as AppNotification,
  type SecretaryBriefingList,
  type SecretaryCard,
  type SecretaryChat,
  type SecretaryConversation,
  type SecretaryProposal,
  type SecretaryReply,
  type SecretaryToday,
} from '../../api'
import { irisHonorific } from '../../irisIdentity'
import { isAdminOrOwner, useSession } from '../../session'
import { askConfirm, askInput } from '../../ui/dialogs'
import { copyText } from '../../utils/clipboard'
import { fmtDate, fmtDateTime } from '../../utils/date'
import { dayBaghdad, todayBaghdad } from '../../utils/format'
import { narrator, useNarrator, type NarrationTrack } from '../../utils/narrator'
import { notifTarget } from '../../utils/notifTarget'
import { AIStreamServerError } from '../../utils/readMatrixStream'
import { sharedAudioCtx, splitSpeech, stopSpeaking } from '../../utils/speak'
import { KamalArcs, KamalKnot, KamalOrb, KamalSwoosh, KmIcon } from './KamalArt'
import { ActionCards, AgendaPane, DecisionsPane, DiaryPane, TasksPane, Tiles, type AgendaItem, type Reminders, type Tile } from './KamalAreas'
import { dayKey, type KamalAction } from './kamalShared'
import KamalBriefings from './KamalBriefings'
import KamalPlayer from './KamalPlayer'
import KamalSpend from './KamalSpend'
import KamalVoice from './KamalVoice'
import './KamalChat.css'

// ═══ 🗂️ كمال — السكرتير الخاص (ع 12-18) ═══
// «اريد كمال نفس التصميم مال ماتركس… بس شنو ك شغله ك سكرتير… راعيلي موضوع اللون لازم تصميمه
// يختلف عن ماتركس… اريده يسوي مهام ويوجه موظفين… ويسويلي ملخصات… القراءة بصوت عالي… بصوت حلو
// وواضح… ملخصات طويله مدتها مثلا ٤٠ دقيقه»:
//   • نفس ترتيب ماتركس: قائمة يمين بشعار الشركة وأقسام تنفتح **داخل** كمال، بالنص ختم كمال
//     وأرقام حيّة وبطاقات «شنو تريد»، ويسار سجل المحادثات والبحث والجرس، وخانة بمايك وصوت.
//   • هوية ثانية (التصميم الثاني — ع 12-18 «خل نستخدم هذا الدزاين لكمال»): كحلي غامق بلمسات ذهبية،
//     وشعار وردة ذهبية (KamalArt)، وترويسة «كمال — مساعدك الذكي…» بزرّين يخفون ويظهرون القائمتين.
//   • شغل سكرتير: مهام وتوجيهات للموظفين، جدول أعمال، طلبات تنتظر القرار، مذكرات، وملخصات صوتية.
//   • «استمع» بصوت السرد (أعلى جودة) — نفس المشغّل الي يقرا الملخص الطويل (utils/narrator).
// ⚠️ المالك ومدير النظام بس (نفس حارس /secretary بالخادم). والواجهة القديمة باقية على /secretary/classic.

type AreaKey = 'home' | 'briefings' | 'tasks' | 'agenda' | 'decisions' | 'diary' | 'spend' | 'voice'
// ownerOnly: مساراته للمالك وحده (OwnerOnly) — ما يظهر لغيره حتى ما ينادي مساراً ممنوعاً
const AREAS: { key: AreaKey; title: string; sub: string; icon: string; ownerOnly?: boolean }[] = [
  { key: 'home', title: 'الرئيسية', sub: '', icon: 'home' },
  { key: 'briefings', title: 'الملخصات الصوتية', sub: 'ملخص طويل يُقرأ عليك بصوت كمال', icon: 'headphones' },
  { key: 'tasks', title: 'المهام والتوجيهات', sub: 'وجّه موظفيك وتابع مهامهم', icon: 'userTask' },
  { key: 'agenda', title: 'جدول الأعمال', sub: 'مواعيدك ونبض اليوم', icon: 'calendar' },
  { key: 'decisions', title: 'ينتظر قرارك', sub: 'مقابلات وإجازات وطلبات حذف', icon: 'gavel' },
  { key: 'diary', title: 'المذكرات', sub: 'ملاحظاتك الخاصة', icon: 'notebook' },
  { key: 'spend', title: 'الصرف', sub: 'كم صرفنا على الذكاء الاصطناعي والسقف اليومي', icon: 'money' },
  { key: 'voice', title: 'الصوت', sub: 'من يسمعك ومن يتكلم: الأذن والصوت ومكتبة الأصوات', icon: 'wave', ownerOnly: true },
]

const HOME_ACTIONS: KamalAction[] = [
  { key: 'day', icon: 'doc', title: 'ملخص اليوم', sub: 'الحضور والحجوزات والمتأخر', prompt: 'لخّص لي يوم الشركة الآن: الحضور، الحجوزات المنجزة والمتأخرة، المهام المفتوحة، وما ينتظر قراري — بنقاط قصيرة وواضحة' },
  { key: 'brief', icon: 'headphones', title: 'ملخص صوتي طويل', sub: 'حتى خمسين دقيقة استماع', prompt: '' },
  { key: 'task', icon: 'userTask', title: 'وجّه مهمة لموظف', sub: 'يصيغها ويرسلها مع موعد', prompt: 'كلّف (اسم الموظف) بمهمة: (ما المطلوب) وآخر موعد (متى)', fill: true },
  { key: 'directive', icon: 'megaphone', title: 'عمّم توجيهاً', sub: 'لقسم أو لكل الموظفين', prompt: 'عمّم توجيهاً إلى (القسم أو الموظفين): (نص التوجيه)', fill: true },
  { key: 'crew', icon: 'users', title: 'كلّف كادراً بحجز', sub: 'يختار الكادر ويثبّت الموعد', prompt: 'كلّف كادراً بالحجز (رقم الحجز أو اسم الزبون) يوم (التاريخ)', fill: true },
  { key: 'meet', icon: 'calendar', title: 'رتّب اجتماعاً', sub: 'مع موظف أو ضيف', prompt: 'رتّب لي اجتماعاً مع (من) يوم (متى) بخصوص (الموضوع)', fill: true },
  { key: 'remind', icon: 'bell', title: 'ذكّرني', sub: 'بموعد أو متابعة', prompt: 'ذكّرني (بماذا) يوم (متى) الساعة (كم)', fill: true },
  { key: 'who', icon: 'clock', title: 'من حاضر اليوم؟', sub: 'الحضور والتأخير والغياب', prompt: 'من الحاضر اليوم؟ ومن المتأخر أو الغائب؟' },
  { key: 'decide', icon: 'gavel', title: 'ما ينتظر قراري', sub: 'مرتّب حسب الأهمية', prompt: 'ما الطلبات التي تنتظر قراري؟ رتّبها حسب الأهمية واقترح لي في كل واحدة' },
  { key: 'letter', icon: 'edit', title: 'صُغ رسالة', sub: 'رسمية أو للموظفين', prompt: 'اكتب لي رسالة رسمية إلى (من) بخصوص (الموضوع)', fill: true },
  { key: 'excel', icon: 'file', title: 'ملف إكسل', sub: 'جدول جاهز للتنزيل', prompt: 'سوِّ لي ملف إكسل فيه (ماذا) لفترة (متى)', fill: true },
  { key: 'quote', icon: 'doc', title: 'مسودة عرض سعر', sub: 'من أسعار النظام', prompt: 'جهّز مسودة عرض سعر للزبون (الاسم) عن (الخدمة والكمية)', fill: true },
]
const CARDS_SHOWN = 8
// زر «ملف» بخانة الكتابة: إكسلات جاهزة من بيانات النظام (أداة make_excel عند كمال)
const FILE_ACTIONS: KamalAction[] = [
  { key: 'x-bookings', icon: 'calendar', title: 'حجوزات هذا الشهر', sub: 'الرقم والزبون والخدمة والموعد والحالة', prompt: 'سوِّ لي ملف إكسل بحجوزات هذا الشهر: رقم الحجز، الزبون، الخدمة، الموعد، الحالة، والكادر المسؤول' },
  { key: 'x-attend', icon: 'clock', title: 'حضور اليوم', sub: 'الدخول والخروج والتأخير', prompt: 'سوِّ لي ملف إكسل بحضور اليوم: الموظف، وقت الدخول، وقت الخروج، ودقائق التأخير' },
  { key: 'x-tasks', icon: 'userTask', title: 'المهام المفتوحة', sub: 'المكلَّف والموعد والأولوية', prompt: 'سوِّ لي ملف إكسل بالمهام المفتوحة: المهمة، المكلَّف، آخر موعد، الأولوية، والحالة' },
  { key: 'x-staff', icon: 'users', title: 'الموظفون النشطون', sub: 'القسم والمنصب وتاريخ المباشرة', prompt: 'سوِّ لي ملف إكسل بالموظفين النشطين: الاسم، القسم، المنصب، وتاريخ المباشرة' },
  { key: 'x-other', icon: 'file', title: 'ملف آخر…', sub: 'اكتب ما تريده', prompt: 'سوِّ لي ملف إكسل فيه (ماذا) لفترة (متى)', fill: true },
]

// إخفاء القائمتين (الترويسة) — يبقى محفوظاً على الجهاز
type Panels = { rail: boolean; hist: boolean }
const PANELS_KEY = 'kamal:panels'
function loadPanels(): Panels {
  try {
    const v = JSON.parse(localStorage.getItem(PANELS_KEY) ?? '{}') as Partial<Panels>
    return { rail: v.rail === true, hist: v.hist === true }
  } catch {
    return { rail: false, hist: false }
  }
}
// الشاشة الضيقة: القائمتان أدراج بدل الأعمدة (نفس حد الـCSS)
const NARROW = '(max-width: 1023px)'
const subNarrow = (cb: () => void) => {
  const m = window.matchMedia(NARROW)
  m.addEventListener('change', cb)
  return () => m.removeEventListener('change', cb)
}
const useNarrow = () => useSyncExternalStore(subNarrow, () => window.matchMedia(NARROW).matches, () => false)

// سطر بطاقة النتيجة: «الخدمة: طاقة شمسية» ← أيقونة + عنوان عريض + قيمة
const LINE_ICONS: [RegExp, string][] = [
  [/خدمة|نوع/, 'gear'],
  [/موعد|تاريخ|وقت|يوم/, 'calendar'],
  [/هاتف|رقم الزبون|موبايل/, 'phone'],
  [/عنوان|موقع|منطقة/, 'pin'],
  [/مبلغ|سعر|كلفة|المجموع|الإجمالي/, 'money'],
  [/حالة/, 'check'],
]
function ResultLine({ line }: { line: string }) {
  const m = /^([^:：]{1,22})[:：]\s*(.+)$/.exec(line)
  if (!m) return <p className="kmc-result-line">{line}</p>
  const icon = LINE_ICONS.find(([re]) => re.test(m[1]))?.[1]
  return (
    <p className="kmc-result-line">
      {icon ? <KmIcon n={icon} /> : <i className="kmc-result-dot" aria-hidden="true" />}
      <span>
        <span className="kmc-result-k">{m[1].trim()}:</span> {m[2]}
      </span>
    </p>
  )
}
const statusTone = (st: string) =>
  /منجز|مكتمل|أُنجز|انجز|تم|مؤكد|مثبت|جاهز/.test(st) ? 'tone-green' : /ملغ|مرفوض|متأخر|فشل|متعذر/.test(st) ? 'tone-red' : /قيد|بانتظار|معلق|جديد|مؤجل/.test(st) ? 'tone-amber' : 'tone-gold'

// أسماء أدوات كمال بالعربي (للتفكير الظاهر)
const TOOL_AR: Record<string, string> = {
  whoami: 'هويتك',
  my_notes: 'مذكراتك',
  booking_timeline: 'مسار الحجز',
  attendance_now: 'الحضور الآن',
  pending_decisions: 'ما ينتظر قرارك',
  today_facts: 'أرقام اليوم',
  propose_task: 'توجيه مهمة',
  issue_directive: 'تعميم توجيه',
  assign_crew: 'تكليف كادر',
  schedule_booking: 'تثبيت موعد',
  coordinate_day: 'تنسيق الكوادر',
  run_order: 'تنفيذ أمر',
  set_reminder: 'تذكير',
  list_reminders: 'التذكيرات',
  cancel_reminder: 'إلغاء تذكير',
  make_excel: 'ملف إكسل',
  remember: 'حفظ ملاحظة',
  forget: 'نسيان ملاحظة',
  price_lookup: 'الأسعار',
  draft_quotation: 'مسودة عرض',
  watch_employee: 'متابعة موظف',
  list_watches: 'المتابعات',
  executive_review: 'مراجعة تنفيذية',
  employee_profile: 'ملف موظف',
  employee_dossier: 'إضبارة موظف',
  employee_signals: 'مؤشرات الموظفين',
  money_month: 'مالية الشهر',
  invoices_status: 'الفواتير',
  late_bookings: 'الحجوزات المتأخرة',
  team_performance: 'أداء الفرق',
  attendance_today: 'حضور اليوم',
  project_delays: 'تأخير المشاريع',
  customer_profile: 'ملف زبون',
  find_booking: 'بحث حجز',
  open_link: 'فتح رابط',
  // (ع 12-18) كمال يرسم مثل ماتركس
  draw_electrical: 'مخطط كهرباء',
  draw_floor_plan: 'مخطط معماري',
  draw_network: 'مخطط شبكة',
  concept_render: 'صورة تصورية',
}
const toolName = (t: string) => TOOL_AR[t] ?? t

type Trace = { text: string; tools: string[]; seconds: number; phase: 'live' | 'done' | 'error' | 'stopped' | 'detached'; open: boolean; status?: string }
type KMsg = SecretaryChat & { trace?: Trace; voice?: boolean }
const VOICE_PENDING = 'رسالة صوتية — أحوّلها إلى نص…'
const REC_MAX = 180
const clock = () => performance.now()
const mmss = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
function dayBefore(day: string): string {
  const d = new Date(`${day}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() - 1)
  return d.toISOString().slice(0, 10)
}
function chatWhen(iso: string, today: string, yesterday: string): string {
  const d = dayBaghdad(iso)
  if (d === today) return fmtDateTime(iso, { hour: 'numeric', minute: '2-digit', numberingSystem: 'latn' })
  if (d === yesterday) return 'أمس'
  return fmtDate(iso, { day: 'numeric', month: 'long', numberingSystem: 'latn' })
}

export default function KamalChat() {
  const { employee } = useSession()
  if (employee && isAdminOrOwner(employee)) return <KamalView key={employee.id} />
  return (
    <div dir="rtl" className="kmc-shell kmc-shell--page kmc-locked">
      <div>
        <KamalOrb size={130} />
        <p>كمال سكرتير خاص بالمالك ومدير النظام.</p>
        <Link to="/" className="kmc-btn">
          العودة إلى النظام
        </Link>
      </div>
    </div>
  )
}

// بصمة مسجّلة — تنسمع بنفس AudioContext صوت كمال (آيفون Safari ما يشغّل <audio> مع blob التسجيل)
function VoiceNote({ load }: { load: () => Promise<Blob> }) {
  const [st, setSt] = useState<'idle' | 'loading' | 'playing' | 'error'>('idle')
  const [dur, setDur] = useState(0)
  const buf = useRef<AudioBuffer | null>(null)
  const src = useRef<AudioBufferSourceNode | null>(null)
  useEffect(
    () => () => {
      try {
        src.current?.stop()
      } catch {
        /* وگف */
      }
    },
    [],
  )
  const toggle = async () => {
    if (st === 'playing') {
      try {
        src.current?.stop()
      } catch {
        /* وگف */
      }
      return
    }
    setSt('loading')
    try {
      narrator.pause()
      stopSpeaking()
      const ctx = sharedAudioCtx()
      await ctx.resume().catch(() => {})
      if (!buf.current) {
        const data = await (await load()).arrayBuffer()
        buf.current = await new Promise<AudioBuffer>((res, rej) => {
          const p = ctx.decodeAudioData(data, res, rej) as Promise<AudioBuffer> | undefined
          if (p && typeof p.then === 'function') p.then(res, rej)
        })
        setDur(Math.round(buf.current.duration))
      }
      const node = ctx.createBufferSource()
      node.buffer = buf.current
      node.connect(ctx.destination)
      node.onended = () => {
        if (src.current === node) {
          src.current = null
          setSt('idle')
        }
      }
      src.current = node
      node.start(0)
      setSt('playing')
    } catch {
      setSt('error')
    }
  }
  return (
    <button type="button" className={`kmc-voicenote ${st === 'playing' ? 'is-on' : ''}`} onClick={() => void toggle()} disabled={st === 'loading'}>
      <KmIcon n={st === 'playing' ? 'pause' : 'play'} />
      <span className="kmc-voicenote-bars" aria-hidden="true">
        {Array.from({ length: 16 }, (_, i) => (
          <i key={i} style={{ height: `${30 + ((i * 37) % 70)}%` }} />
        ))}
      </span>
      <small>{st === 'error' ? 'تعذّر التشغيل' : st === 'loading' ? '…' : dur ? mmss(dur) : 'البصمة'}</small>
    </button>
  )
}

function KamalView() {
  const navigate = useNavigate()
  const { employee, permissions, gpsServiceId } = useSession()
  const honorific = irisHonorific(employee?.certificate)
  const firstName = employee?.name?.trim().split(/\s+/)[0] ?? ''
  const narr = useNarrator()
  const [agentName, setAgentName] = useState('كمال')

  // ── المحادثات ──
  const [conversations, setConversations] = useState<SecretaryConversation[]>([])
  const [convReady, setConvReady] = useState(false)
  const [convErr, setConvErr] = useState('')
  const [convReload, setConvReload] = useState(0)
  const [convId, setConvId] = useState<string | null>(null)
  const [chats, setChats] = useState<KMsg[]>([])
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyFailed, setHistoryFailed] = useState(false)
  const [historyRetry, setHistoryRetry] = useState(0)
  const [q, setQ] = useState('')
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [streaming, setStreaming] = useState(false)
  const [err, setErr] = useState('')
  const [proposal, setProposal] = useState<SecretaryProposal | null>(null)
  const [retryAudio, setRetryAudio] = useState<Blob | null>(null)
  const [copied, setCopied] = useState<string | null>(null)
  // ── بيانات الأقسام والأرقام الحيّة ──
  const [today, setToday] = useState<SecretaryToday | null>(null)
  const [reminders, setReminders] = useState<Reminders | null>(null)
  const [agenda, setAgenda] = useState<AgendaItem[] | null>(null)
  const [tasks, setTasks] = useState<ExtraTask[] | null>(null)
  const [dataErr, setDataErr] = useState<Record<string, string>>({})
  const [dataReload, setDataReload] = useState(0)
  const [briefs, setBriefs] = useState<SecretaryBriefingList | null>(null)
  const [briefErr, setBriefErr] = useState('')
  const [briefReload, setBriefReload] = useState(0)
  // ── الواجهة ──
  const [params, setParams] = useSearchParams()
  const [moreCards, setMoreCards] = useState(false)
  const [menu, setMenu] = useState<'plus' | 'files' | null>(null)
  const [panels, setPanels] = useState<Panels>(loadPanels)
  const [archive, setArchive] = useState(false)
  const narrow = useNarrow()
  const [drawer, setDrawer] = useState<'rail' | 'history' | null>(null)
  const [full, setFull] = useState(false)
  const [notifOpen, setNotifOpen] = useState(false)
  const [notifs, setNotifs] = useState<AppNotification[] | null>(null)
  const [unread, setUnread] = useState(0)
  const [notifReload, setNotifReload] = useState(0)
  // ── الصوت ──
  const [voiceMode, setVoiceMode] = useState(false)
  const [voiceSaving, setVoiceSaving] = useState(false)
  const [rec, setRec] = useState<'idle' | 'opening' | 'recording'>('idle')
  const [recSecs, setRecSecs] = useState(0)

  const scroller = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const controller = useRef<AbortController | null>(null)
  const started = useRef(0)
  const skipHistory = useRef<string | null>(null)
  const recovering = useRef<Set<string> | null>(null)
  const mounted = useRef(true)
  const recorder = useRef<MediaRecorder | null>(null)
  const recCancel = useRef(false)
  const sendAudioRef = useRef<(b: Blob) => void>(() => {})

  const isOwner = employee?.actualRole === 'OWNER'
  const areas = AREAS.filter((a) => !a.ownerOnly || isOwner)
  const wanted = (params.get('area') ?? 'home') as AreaKey
  const area: AreaKey = areas.some((a) => a.key === wanted) ? wanted : 'home'

  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      controller.current?.abort()
      recCancel.current = true
      recorder.current?.stop()
    }
  }, [])
  // قائمة الملفات أو «+» تنغلق بالنقر برّا خانة الكتابة أو بـEsc
  useEffect(() => {
    if (!menu) return
    const onDown = (e: PointerEvent) => {
      if (!(e.target as Element | null)?.closest('.kmc-compose-wrap')) setMenu(null)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenu(null)
    }
    document.addEventListener('pointerdown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [menu])
  // اسم الوكيل (المالك يگدر يبدّله) — «كمال» لحد ما يوصل
  useEffect(() => {
    let alive = true
    apiRequest<Record<string, string>>('/ai/agent-names')
      .then((n) => {
        if (alive && n.IRIS && n.IRIS !== 'ايريس') setAgentName(n.IRIS)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
  // تطبيق مستقل على الشاشة الرئيسية (نفس ملف السكرتير القديم) + لون شريط المتصفح
  useEffect(() => {
    const title = document.title
    const edits: (() => void)[] = []
    const head = (selector: string, tag: 'link' | 'meta', attrs: Record<string, string>) => {
      const existing = document.head.querySelector(selector)
      const node = existing || document.createElement(tag)
      const old = Object.keys(attrs).map((k) => [k, node.getAttribute(k)] as const)
      Object.entries(attrs).forEach(([k, v]) => node.setAttribute(k, v))
      if (!existing) document.head.append(node)
      edits.push(() => {
        if (!existing) node.remove()
        else old.forEach(([k, v]) => (v === null ? node.removeAttribute(k) : node.setAttribute(k, v)))
      })
    }
    const base = import.meta.env.BASE_URL
    head('link[rel="manifest"]', 'link', { rel: 'manifest', href: `${base}secretary.webmanifest` })
    head('link[rel="apple-touch-icon"]', 'link', { rel: 'apple-touch-icon', href: `${base}secretary-icon-180.png` })
    head('meta[name="theme-color"]', 'meta', { name: 'theme-color', content: '#120e09' })
    head('meta[name="apple-mobile-web-app-title"]', 'meta', { name: 'apple-mobile-web-app-title', content: agentName })
    document.title = agentName
    return () => {
      edits.reverse().forEach((r) => r())
      document.title = title
    }
  }, [agentName])

  // ── المحادثات ──
  useEffect(() => {
    let alive = true
    api
      .secretaryConversations()
      .then((rows) => {
        if (!alive) return
        setConversations(rows)
        setConvErr('')
        setConvReady(true)
      })
      .catch((e: unknown) => {
        if (alive) setConvErr(e instanceof Error ? e.message : 'تعذّر جلب المحادثات')
      })
    return () => {
      alive = false
    }
  }, [convReload])
  useEffect(() => {
    if (!convId || skipHistory.current === convId) return
    let alive = true
    api
      .secretaryHistory(60, convId)
      .then((rows) => {
        if (!alive) return
        setChats(rows)
        setHistoryLoading(false)
        setHistoryFailed(false)
        const known = recovering.current
        if (known && rows.some((r) => r.role === 'assistant' && !known.has(r.id))) {
          recovering.current = null
          setErr('')
        }
      })
      .catch((e: unknown) => {
        if (!alive) return
        setHistoryLoading(false)
        if (recovering.current) return
        setErr(e instanceof Error ? e.message : 'تعذّر جلب المحادثة')
        setHistoryFailed(true)
      })
    return () => {
      alive = false
    }
  }, [convId, historyRetry])
  // «بس اطلع من التطبيق يوكف» — الخادم يكمل، فمن يرجع نجيب السجل
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState !== 'visible' || controller.current || !convId) return
      skipHistory.current = null
      setHistoryRetry((n) => n + 1)
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [convId])

  // ── الأرقام الحيّة والأقسام (كلها مسارات السكرتير — نفس الحارس) ──
  useEffect(() => {
    let alive = true
    const fail = (k: string) => (e: unknown) => {
      if (alive) setDataErr((m) => ({ ...m, [k]: e instanceof Error ? e.message : 'تعذّر التحميل' }))
    }
    const ok = (k: string) => {
      if (alive) setDataErr((m) => (m[k] ? { ...m, [k]: '' } : m))
    }
    api
      .secretaryToday()
      .then((x) => {
        if (alive) setToday(x)
        ok('today')
      })
      .catch(fail('today'))
    apiRequest<Reminders>('/secretary/reminders')
      .then((x) => {
        if (alive) setReminders(x)
        ok('reminders')
      })
      .catch(fail('reminders'))
    apiRequest<AgendaItem[]>('/secretary/agenda')
      .then((x) => {
        if (alive) setAgenda(x)
        ok('agenda')
      })
      .catch(fail('agenda'))
    api
      .getExtraTasks()
      .then((x) => {
        if (alive) setTasks(x)
        ok('tasks')
      })
      .catch(fail('tasks'))
    return () => {
      alive = false
    }
  }, [dataReload])
  useEffect(() => {
    let alive = true
    api
      .secretaryBriefings()
      .then((x) => {
        if (!alive) return
        setBriefs(x)
        setBriefErr('')
      })
      .catch((e: unknown) => {
        if (alive) setBriefErr(e instanceof Error ? e.message : 'تعذّر جلب الملخصات')
      })
    return () => {
      alive = false
    }
  }, [briefReload])
  const reloadBriefs = useCallback(() => setBriefReload((n) => n + 1), [])
  useEffect(() => {
    let alive = true
    api
      .getNotifications()
      .then((r) => {
        if (!alive) return
        setNotifs(r.notifications.slice(0, 30))
        setUnread(r.unreadCount)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [notifReload])
  useEffect(() => {
    let alive = true
    api
      .secretaryVoiceMode()
      .then((v) => {
        if (alive) setVoiceMode(v.voiceMode)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])
  useEffect(() => {
    const on = () => setFull(!!document.fullscreenElement)
    document.addEventListener('fullscreenchange', on)
    return () => document.removeEventListener('fullscreenchange', on)
  }, [])
  // عدّاد التفكير
  useEffect(() => {
    if (!busy) return
    const t = window.setInterval(
      () =>
        setChats((rows) =>
          rows.map((m) => (m.trace?.phase === 'live' ? { ...m, trace: { ...m.trace, seconds: Math.floor((clock() - started.current) / 1000) } } : m)),
        ),
      1000,
    )
    return () => window.clearInterval(t)
  }, [busy])
  useEffect(() => {
    const el = scroller.current
    if (el && chats.length) el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' })
  }, [chats, busy, proposal])
  useEffect(() => {
    const el = inputRef.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${Math.min(el.scrollHeight, 180)}px`
  }, [text])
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

  // ── الصوت: «استمع» وردود الصوت كلها بصوت السرد ──
  const msgTrack = (id: string, body: string, speech?: string[]): NarrationTrack => {
    const parts = speech?.length ? speech : splitSpeech(body, 420)
    return {
      key: `msg:${id}`,
      title: `رد ${agentName}`,
      chunks: parts.map((t) => ({ text: t })),
      fetch: (i, prefer, signal) => api.secretaryNarrate({ text: parts[i], prev: parts[i - 1], next: parts[i + 1], prefer }, signal),
    }
  }
  const listen = (id: string, body: string) => {
    if (narr.key === `msg:${id}` && narr.status !== 'idle' && narr.status !== 'ended') {
      narrator.toggle()
      return
    }
    narrator.play(msgTrack(id, body), 0)
  }
  const speakReply = (reply: SecretaryReply) => {
    if (typeof reply.voiceMode === 'boolean') setVoiceMode(reply.voiceMode)
    if (!reply.speak || !reply.reply.trim()) return
    narrator.play(msgTrack(reply.messageId, reply.reply, reply.speech), 0)
  }
  const toggleVoiceMode = async () => {
    if (voiceSaving) return
    const next = !voiceMode
    if (next) narrator.unlock()
    else if (narr.key.startsWith('msg:')) narrator.stop()
    setVoiceSaving(true)
    setVoiceMode(next)
    try {
      setVoiceMode((await api.secretarySetVoiceMode(next)).voiceMode)
    } catch (e) {
      setVoiceMode(!next)
      setErr(e instanceof Error ? e.message : 'لم يُحفظ وضع الصوت')
    } finally {
      setVoiceSaving(false)
    }
  }

  // ── المحادثة ──
  const locked = busy || historyLoading || historyFailed || rec !== 'idle' || briefs?.enabled === false
  const clearChat = () => {
    skipHistory.current = null
    recovering.current = null
    setConvId(null)
    setChats([])
    setProposal(null)
    setRetryAudio(null)
    setText('')
    setErr('')
    setHistoryLoading(false)
    setHistoryFailed(false)
    setDrawer(null)
  }
  const newChat = () => {
    if (busy) return
    clearChat()
    setDataReload((n) => n + 1)
  }
  const openArea = (key: AreaKey) => {
    if (busy) return
    clearChat()
    setMenu(null)
    if (key === area) {
      setDataReload((n) => n + 1)
      if (key === 'briefings') reloadBriefs()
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
    if (busy || id === convId) return
    skipHistory.current = null
    recovering.current = null
    setChats([])
    setProposal(null)
    setRetryAudio(null)
    setConvId(id)
    setHistoryLoading(true)
    setHistoryFailed(false)
    setErr('')
  }
  const renameChat = async (c: SecretaryConversation) => {
    const title = (await askInput('اسم المحادثة', c.title))?.trim()
    if (!title || title === c.title) return
    try {
      await api.secretaryRenameConversation(c.id, [...title].slice(0, 80).join(''))
      setConvReload((n) => n + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّرت التسمية')
    }
  }
  const removeChat = async (c: SecretaryConversation) => {
    if (!(await askConfirm(`هل تريد حذف «${c.title}» ورسائلها نهائياً؟`, { danger: true, okLabel: 'احذف' }))) return
    try {
      await api.secretaryDeleteConversation(c.id)
      if (convId === c.id) clearChat()
      setConvReload((n) => n + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر الحذف')
    }
  }

  const acceptReply = (body: string, reply: SecretaryReply, pendingId: string, liveId: string, audio: boolean) => {
    const at = new Date().toISOString()
    setChats((rows) =>
      rows.map((m): KMsg => {
        if (m.id === pendingId) return { ...m, text: audio ? reply.transcript || 'رسالة صوتية' : body, transcript: audio ? null : reply.transcript }
        if (m.id !== liveId) return m
        return {
          id: reply.messageId,
          at,
          role: 'assistant',
          text: reply.reply,
          transcript: null,
          cards: reply.cards,
          action: reply.proposal ? { id: reply.proposal.actionId, status: 'PROPOSED', result: null } : null,
          trace: m.trace ? { ...m.trace, phase: 'done', open: false, status: undefined, seconds: Math.floor((clock() - started.current) / 1000) } : undefined,
        }
      }),
    )
    setProposal(reply.proposal)
    setDataReload((n) => n + 1)
    if (reply.conversationId && !convId) {
      skipHistory.current = reply.conversationId
      setConvId(reply.conversationId)
    }
  }

  const runStream = async (body: string, audio?: Blob) => {
    if (controller.current || historyLoading || historyFailed) return
    const abort = new AbortController()
    controller.current = abort
    started.current = clock()
    setBusy(true)
    setStreaming(true)
    setErr('')
    setMenu(null)
    setRetryAudio(null)
    recovering.current = null
    narrator.unlock()
    if (narr.key.startsWith('msg:')) narrator.stop()
    if (!audio) setText('')
    const known = new Set(chats.map((m) => m.id))
    let opened = false
    const pendingId = `local-${crypto.randomUUID()}`
    const liveId = `live-${crypto.randomUUID()}`
    const at = new Date().toISOString()
    setChats((rows) => [
      ...rows,
      {
        id: pendingId,
        at,
        role: 'user',
        text: audio ? VOICE_PENDING : body,
        transcript: null,
        audioUrl: audio ? URL.createObjectURL(audio) : undefined,
        cards: [],
        action: null,
        voice: !!audio,
      },
      { id: liveId, at, role: 'assistant', text: '', transcript: null, cards: [], action: null, trace: { text: '', tools: [], seconds: 0, phase: 'live', open: false } },
    ])
    try {
      await streamSecretaryMessage(
        { text: audio ? undefined : body, audio, conversationId: convId ?? undefined },
        (event) => {
          if (!mounted.current || abort.signal.aborted) return
          if (event.type === 'done') {
            acceptReply(body, event.message, pendingId, liveId, !!audio)
            speakReply(event.message)
            // البصمة المحفوظة بالخادم (mp3) تنسمع بكل الأجهزة — نجيب السجل
            if (audio)
              window.setTimeout(() => {
                if (!mounted.current || controller.current) return
                skipHistory.current = null
                setHistoryRetry((n) => n + 1)
              }, 400)
            return
          }
          if (event.type === 'transcript') {
            setChats((rows) => rows.map((m) => (m.id === pendingId ? { ...m, text: event.text } : m)))
            return
          }
          setChats((rows) =>
            rows.map((m) => {
              if (m.id !== liveId || !m.trace) return m
              const tr = m.trace
              if (event.type === 'status') return { ...m, trace: { ...tr, status: event.text } }
              if (event.type === 'text') return { ...m, text: event.text }
              if (event.type === 'thinking') return { ...m, trace: { ...tr, text: tr.text + event.text } }
              if (event.type === 'tool') return { ...m, trace: { ...tr, tools: [...tr.tools, event.name], text: `${tr.text}\n🔎 ${toolName(event.name)}…\n` } }
              return m
            }),
          )
        },
        abort.signal,
        () => {
          opened = true
        },
      )
    } catch (e) {
      if (!mounted.current) return
      // انقطع الاتصال بعد ما استلم الخادم الرسالة: كمال يكمل ويحفظ — ما نعيد الإرسال (يتكرر)
      const detached = opened && !abort.signal.aborted && !(e instanceof AIStreamServerError)
      setErr(
        abort.signal.aborted
          ? 'أوقفتَ الرد. قد يكون السؤال محفوظاً عند كمال؛ لم نُعد إرساله.'
          : detached
            ? `انقطع الاتصال، لكن ${agentName} يواصل العمل — يظهر الرد هنا عند انتهائه`
            : e instanceof Error
              ? e.message
              : 'تعذّر الإرسال',
      )
      setChats((rows) =>
        rows.map((m) =>
          m.id === liveId && m.trace
            ? {
                ...m,
                trace: {
                  ...m.trace,
                  phase: abort.signal.aborted ? 'stopped' : detached ? 'detached' : 'error',
                  open: false,
                  status: undefined,
                  seconds: Math.floor((clock() - started.current) / 1000),
                },
              }
            : m.id === pendingId && audio
              ? { ...m, text: detached ? 'رسالة صوتية — وصلت' : 'رسالة صوتية — لم يكتمل الرد عليها' }
              : m,
        ),
      )
      if (detached) {
        recovering.current = known
        window.setTimeout(() => {
          if (recovering.current === known) recovering.current = null
        }, 210000)
      } else if (audio) setRetryAudio(audio)
      else setText(body)
      if (!abort.signal.aborted)
        for (const ms of [4000, 12000, 30000, 60000, 120000, 200000])
          window.setTimeout(() => {
            if (!mounted.current || controller.current) return
            skipHistory.current = null
            setHistoryRetry((n) => n + 1)
          }, ms)
    } finally {
      if (mounted.current) {
        setBusy(false)
        setStreaming(false)
        setConvReload((n) => n + 1)
      }
      if (controller.current === abort) controller.current = null
    }
  }
  const send = (raw: string) => {
    const body = raw.trim()
    if (!body || locked) return
    void runStream(body)
  }
  useEffect(() => {
    sendAudioRef.current = (b: Blob) => void runStream('', b)
  })

  // ── 🎙️ البصمة: اضغط ← تكلّم ← ✓ ترسل (كمال يسمعها ويرد بالصوت) ──
  const startRec = async () => {
    if (rec !== 'idle' || busy) return
    narrator.unlock()
    narrator.pause()
    stopSpeaking()
    setErr('')
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      setErr('هذا المتصفح لا يدعم تسجيل الصوت — اكتب رسالتك بدلاً من ذلك')
      return
    }
    setRec('opening')
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      if (!mounted.current) {
        stream.getTracks().forEach((t) => t.stop())
        return
      }
      const r = new MediaRecorder(stream)
      const parts: Blob[] = []
      recCancel.current = false
      r.ondataavailable = (e) => {
        if (e.data.size) parts.push(e.data)
      }
      r.onstop = () => {
        stream.getTracks().forEach((t) => t.stop())
        recorder.current = null
        if (!mounted.current) return
        setRec('idle')
        if (recCancel.current) return
        const blob = new Blob(parts, { type: r.mimeType || parts[0]?.type || 'audio/mp4' })
        if (blob.size < 1500) {
          setErr('التسجيل قصير جداً — اضغط الميكروفون وتحدّث، ثم اضغط ✓')
          return
        }
        sendAudioRef.current(blob)
      }
      recorder.current = r
      r.start()
      setRecSecs(0)
      setRec('recording')
    } catch {
      setRec('idle')
      setErr('تعذّر فتح الميكروفون. اسمح باستخدامه من إعدادات المتصفح أو اكتب رسالتك.')
    }
  }
  const stopRec = (cancel: boolean) => {
    recCancel.current = cancel
    if (recorder.current?.state === 'recording') recorder.current.stop()
    else setRec('idle')
  }

  // ── مسودة المهمة ──
  const setField = (k: keyof SecretaryProposal['fields'], v: string) => {
    if (proposal) setProposal({ ...proposal, fields: { ...proposal.fields, [k]: v } })
  }
  const confirmTask = async () => {
    if (!proposal || busy || !proposal.fields.employeeId || !proposal.fields.title.trim() || !proposal.fields.dueAt) return
    setBusy(true)
    setErr('')
    try {
      const r = await api.secretaryConfirm(proposal.actionId, proposal.fields)
      setChats((rows) => [
        ...rows.map((m) => (m.action?.id === proposal.actionId ? { ...m, action: { ...m.action, status: 'SENT' as const } } : m)),
        {
          id: `sent-${proposal.actionId}`,
          at: new Date().toISOString(),
          role: 'assistant',
          text: `أُرسلت المهمة إلى ${proposal.fields.employeeName}.`,
          transcript: null,
          cards: [r.card],
          action: { id: proposal.actionId, status: 'SENT', result: null },
        },
      ])
      setProposal(null)
      setDataReload((n) => n + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر إرسال المهمة')
    } finally {
      setBusy(false)
    }
  }
  const cancelTask = async () => {
    if (!proposal || busy) return
    setBusy(true)
    try {
      await api.secretaryCancel(proposal.actionId)
      setProposal(null)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر الإلغاء')
    } finally {
      setBusy(false)
    }
  }

  // ── بطاقات وخانة ──
  const fill = (p: string) => {
    setText(p)
    setMenu(null)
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
  const runAction = (a: KamalAction) => {
    if (a.key === 'brief') {
      openArea('briefings')
      return
    }
    if (a.fill) {
      // البطاقة من قسم: المحادثة تنفتح والنص بالخانة
      fill(a.prompt)
      return
    }
    send(a.prompt)
  }
  const openCard = (c: SecretaryCard) => {
    const link = c.link
    if (!link) return
    if (link.startsWith('/secretary/files/'))
      void api.downloadSecretaryFile(link, `${c.title.replace(/^📊\s*/, '')}.xlsx`).catch((e: Error) => setErr(e.message))
    else navigate(link)
  }
  const canOpen = (path: string) => employee?.actualRole === 'OWNER' || isPathAllowed(path, { employee, permissions, gpsServiceId }) !== false
  const openNotifs = () => {
    setNotifOpen((o) => !o)
    setNotifReload((n) => n + 1)
  }
  const openNotif = (n: AppNotification) => {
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

  // ── أرقام الواجهة (حقيقية من النظام — ما يوصل = «—») ──
  const tKey = todayBaghdad()
  const decisions = reminders ? reminders.items.length + (today?.pending.length ?? 0) : null
  const meetingsToday = agenda ? agenda.filter((x) => x.at && dayKey(x.at) === tKey && !x.doneAt).length : null
  const urgent = tasks ? tasks.filter((t) => t.priority === 'URGENT' && (t.status === 'NEW' || t.status === 'IN_PROGRESS')).length : null
  const ready = briefs ? briefs.briefings.filter((b) => b.status === 'READY').length : null
  const writingNow = briefs?.briefings.some((b) => b.running) ?? false
  const tiles: Tile[] = [
    { key: 'decide', icon: 'gavel', value: decisions, label: 'ينتظر قرارك', tone: decisions ? 'amber' : 'gold', onClick: () => openArea('decisions') },
    { key: 'agenda', icon: 'calendar', value: meetingsToday, label: 'مواعيد اليوم', tone: 'gold', onClick: () => openArea('agenda') },
    { key: 'urgent', icon: 'alert', value: urgent, label: 'مهام عاجلة', tone: urgent ? 'red' : 'gold', onClick: () => openArea('tasks') },
    { key: 'brief', icon: 'headphones', value: ready, label: 'ملخصات جاهزة', hint: writingNow ? 'يكتب ملخصاً الآن' : undefined, tone: 'green', onClick: () => openArea('briefings') },
  ]
  const badges: Partial<Record<AreaKey, number>> = { decisions: decisions ?? 0, tasks: urgent ?? 0 }
  const todayStr = todayBaghdad()
  const yesterday = dayBefore(todayStr)
  const query = q.trim()
  const shown = query ? conversations.filter((c) => c.title.includes(query)) : conversations
  // «الأرشيف» (التصميم الثاني): الحديثة أول ٨، والباقي بالأرشيف
  const RECENT = 8
  const archived = conversations.slice(RECENT)
  const groups = query
    ? [{ title: 'نتائج البحث', rows: shown }]
    : archive
      ? [{ title: 'الأرشيف', rows: archived }]
      : [{ title: 'محادثات حديثة', rows: shown.slice(0, RECENT) }]
  // زرّا الترويسة: بالشاشة العريضة يخفون/يظهرون العمود، وبالضيقة يفتحون الدرج
  const togglePanel = (k: keyof Panels) => {
    if (narrow) {
      setDrawer(k === 'rail' ? 'rail' : 'history')
      return
    }
    setPanels((p) => {
      const next = { ...p, [k]: !p[k] }
      try {
        localStorage.setItem(PANELS_KEY, JSON.stringify(next))
      } catch {
        /* التخزين ممنوع — يبقى للجلسة */
      }
      return next
    })
  }
  const actions = moreCards ? HOME_ACTIONS : HOME_ACTIONS.slice(0, CARDS_SHOWN)
  const fullSupported = typeof document !== 'undefined' && !!document.fullscreenEnabled
  const speakingMsg = narr.key.startsWith('msg:') && (narr.status === 'playing' || narr.status === 'loading')
  const common = { agentName, locked, run: runAction, ask: send, refresh: () => setDataReload((n) => n + 1) }

  // ── سجل المحادثات (يسار) ──
  const historyPanel = (
    <>
      <div className="kmc-hist-top">
        <button type="button" className="kmc-iconbtn kmc-only-drawer" onClick={() => setDrawer(null)} aria-label="إغلاق">
          <KmIcon n="close" />
        </button>
        {fullSupported && (
          <button type="button" className="kmc-iconbtn" onClick={toggleFull} aria-label="ملء الشاشة" title={full ? 'خروج من ملء الشاشة' : 'ملء الشاشة'}>
            <KmIcon n={full ? 'shrink' : 'expand'} />
          </button>
        )}
        <button type="button" className="kmc-iconbtn kmc-bell" onClick={openNotifs} aria-label="التنبيهات" title="التنبيهات">
          <KmIcon n="bell" />
          {unread > 0 && <span className="kmc-dot">{unread > 99 ? '99+' : unread}</span>}
        </button>
        <Link to="/profile" className="kmc-avatar" title="ملفي الشخصي">
          {employee && <EmployeeAvatar name={employee.name} photoUrl={employee.photoUrl} size="sm" />}
        </Link>
      </div>
      <button type="button" className="kmc-new" disabled={busy} onClick={newChat}>
        <KmIcon n="plus" /> محادثة جديدة
      </button>
      <label className="kmc-search">
        <KmIcon n="search" />
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="ابحث في المحادثات..." aria-label="ابحث في المحادثات" maxLength={80} />
        {q && (
          <button type="button" onClick={() => setQ('')} aria-label="مسح البحث">
            <KmIcon n="close" />
          </button>
        )}
      </label>
      <div className="kmc-hist-list">
        {!convReady && !convErr && <p className="kmc-muted kmc-pad">جارٍ تحميل محادثاتك…</p>}
        {convErr && (
          <p className="kmc-muted kmc-pad">
            {convErr}{' '}
            <button type="button" className="kmc-linkbtn" onClick={() => setConvReload((n) => n + 1)}>
              أعد المحاولة
            </button>
          </p>
        )}
        {groups.map((g) =>
          g.rows.length === 0 ? null : (
            <section key={g.title}>
              <h3>{g.title}</h3>
              {g.rows.map((c) => (
                <div key={c.id} className={`kmc-hist-item ${convId === c.id ? 'is-active' : ''}`}>
                  <button type="button" disabled={busy} onClick={() => selectChat(c.id)} className="kmc-hist-open">
                    <KmIcon n="chat" />
                    <span className="kmc-hist-title">{c.title}</span>
                    <span className="kmc-hist-time">{chatWhen(c.updatedAt, todayStr, yesterday)}</span>
                  </button>
                  <span className="kmc-hist-acts">
                    <button type="button" disabled={busy} title="تسمية" aria-label={`تسمية ${c.title}`} onClick={() => void renameChat(c)}>
                      <KmIcon n="edit" />
                    </button>
                    <button type="button" disabled={busy} title="حذف" aria-label={`حذف ${c.title}`} className="is-danger" onClick={() => void removeChat(c)}>
                      <KmIcon n="trash" />
                    </button>
                  </span>
                </div>
              ))}
            </section>
          ),
        )}
        {convReady && (query ? shown.length === 0 : archive ? archived.length === 0 : shown.length === 0) && (
          <p className="kmc-muted kmc-pad">{query ? 'لا توجد محادثة تطابق البحث.' : archive ? 'لا توجد محادثات في الأرشيف بعد.' : 'لا توجد محادثات بعد.'}</p>
        )}
        {archive && !query && (
          <Link to="/secretary/classic" className="kmc-classic">
            الواجهة القديمة
          </Link>
        )}
      </div>
      <button type="button" className={`kmc-archive ${archive ? 'is-on' : ''}`} onClick={() => setArchive((a) => !a)} aria-pressed={archive}>
        <KmIcon n={archive ? 'arrowL' : 'archive'} />
        <span>{archive ? 'المحادثات الحديثة' : 'الأرشيف'}</span>
        {!archive && archived.length > 0 && <small>{archived.length}</small>}
      </button>
    </>
  )

  // ── الواجهة الأولى ──
  const hero = (
    <div className="kmc-hero">
      <KamalOrb size={156} busy={busy} speaking={speakingMsg} />
      <h1>
        أهلاً {honorific ? `${honorific} ` : ''}
        {firstName}، أنا <span>{agentName}</span>
      </h1>
      <p className="kmc-sub">سكرتيرك الخاص — أنظّم يومك، أوجّه موظفيك، وأقرأ لك الملخصات بصوتي</p>
      <Tiles tiles={tiles} locked={busy} />
      <h2>بماذا أخدمك اليوم؟</h2>
      <ActionCards actions={actions} run={runAction} locked={locked} />
      <button type="button" className="kmc-more" onClick={() => setMoreCards((m) => !m)}>
        {moreCards ? 'عرض أقل' : `＋ ${HOME_ACTIONS.length - CARDS_SHOWN} أعمال أخرى يستطيع ${agentName} تنفيذها`}
      </button>
      {briefs?.enabled === false && <p className="kmc-warn">{agentName} غير مفعّل على الخادم حالياً — يحتاج مفتاح الذكاء الاصطناعي.</p>}
    </div>
  )

  const areaPane =
    area === 'briefings' ? (
      <KamalBriefings agentName={agentName} data={briefs} error={briefErr} reload={reloadBriefs} />
    ) : area === 'tasks' ? (
      <TasksPane {...common} tasks={tasks} error={dataErr.tasks ?? ''} />
    ) : area === 'agenda' ? (
      <AgendaPane {...common} agenda={agenda} today={today} error={dataErr.agenda ?? ''} onChanged={common.refresh} />
    ) : area === 'decisions' ? (
      <DecisionsPane {...common} reminders={reminders} today={today} error={dataErr.reminders ?? ''} onChanged={common.refresh} />
    ) : area === 'diary' ? (
      <DiaryPane {...common} />
    ) : area === 'spend' ? (
      <KamalSpend agentName={agentName} owner={isOwner} />
    ) : area === 'voice' ? (
      <KamalVoice agentName={agentName} />
    ) : (
      hero
    )

  // ── الرسائل ──
  const thread = (
    <div className="kmc-thread">
      {historyLoading && (
        <p className="kmc-muted" role="status">
          جارٍ تحميل المحادثة…
        </p>
      )}
      {historyFailed && (
        <button
          type="button"
          className="kmc-btn"
          onClick={() => {
            setHistoryLoading(true)
            setHistoryFailed(false)
            setHistoryRetry((n) => n + 1)
          }}
        >
          أعد جلب المحادثة
        </button>
      )}
      {chats.map((m) =>
        m.role === 'user' ? (
          <div key={m.id} className="kmc-msg kmc-msg--me">
            <div className="kmc-bubble">
              {(m.audioUrl || m.hasAudio) && <VoiceNote load={() => (m.audioUrl ? fetch(m.audioUrl).then((r) => r.blob()) : api.secretaryAudio(m.id))} />}
              <p>
                {(m.voice || m.hasAudio) && (
                  <span className="kmc-voice-tag" title="رسالة صوتية">
                    <KmIcon n="mic" />
                  </span>
                )}
                {m.text}
              </p>
              {m.transcript && <small className="kmc-transcript">البصمة: {m.transcript}</small>}
            </div>
          </div>
        ) : (
          <div key={m.id} className="kmc-msg kmc-msg--ai">
            <span className="kmc-msg-av" aria-hidden="true">
              ك
            </span>
            <div className="kmc-msg-body">
              {m.trace && (m.trace.phase !== 'done' || m.trace.text || m.trace.tools.length > 0) && (
                <div className={`kmc-trace ${m.trace.phase === 'live' ? 'is-live' : ''}`}>
                  <button
                    type="button"
                    aria-expanded={m.trace.open}
                    onClick={() => setChats((rows) => rows.map((r) => (r.id === m.id && r.trace ? { ...r, trace: { ...r.trace, open: !r.trace.open } } : r)))}
                  >
                    <span className="kmc-trace-dot" />
                    {m.trace.phase === 'live'
                      ? m.trace.status
                        ? `${m.trace.status} · ${m.trace.seconds}ث`
                        : m.trace.tools.length
                          ? `يراجع: ${toolName(m.trace.tools[m.trace.tools.length - 1])} · ${m.trace.seconds}ث`
                          : `يفكّر… ${m.trace.seconds}ث`
                      : m.trace.phase === 'detached'
                        ? `انقطع الاتصال بعد ${m.trace.seconds}ث — ${agentName} يكمل`
                        : `${m.trace.phase === 'done' ? 'فكّر' : m.trace.phase === 'stopped' ? 'توقّف بعد' : 'انقطع بعد'} ${m.trace.seconds}ث${m.trace.tools.length ? ` · ${m.trace.tools.length} أدوات` : ''}`}
                    <span className="kmc-trace-more">{m.trace.open ? 'إخفاء' : 'التفاصيل'}</span>
                  </button>
                  {m.trace.open && <pre dir="auto">{m.trace.text.trim() || 'ينتظر…'}</pre>}
                </div>
              )}
              {m.text ? (
                <MatrixRich text={m.text} />
              ) : m.trace?.phase === 'live' ? (
                <span className="kmc-typing">
                  <i />
                  <i />
                  <i />
                </span>
              ) : m.trace ? (
                <p className="kmc-muted">لم يصل رد بعد.</p>
              ) : null}
              {m.cards.map((c, i) => (
                <div key={i} className="kmc-result">
                  <div className="kmc-result-head">
                    <KmIcon n={/اجتماع|موعد/.test(c.title) ? 'calendar' : c.link?.startsWith('/secretary/files/') ? 'file' : 'doc'} />
                    <b>{c.title}</b>
                    {c.status && (
                      <span className={`kmc-chip ${statusTone(c.status)}`}>
                        {statusTone(c.status) === 'tone-green' && <KmIcon n="check" />}
                        {c.status}
                      </span>
                    )}
                  </div>
                  {c.owner && (
                    <p className="kmc-result-line kmc-result-owner">
                      <span>
                        <span className="kmc-result-k">المسؤول:</span> {c.owner}
                      </span>
                    </p>
                  )}
                  {c.lines.map((l, j) => (
                    <ResultLine key={j} line={l} />
                  ))}
                  {c.link && (
                    <div className="kmc-result-acts">
                      <button type="button" className="kmc-btn kmc-btn--line" onClick={() => openCard(c)}>
                        {c.link.startsWith('/secretary/files/') ? 'نزّل الملف' : 'افتح في النظام'}
                        <KmIcon n={c.link.startsWith('/secretary/files/') ? 'file' : 'arrowL'} />
                      </button>
                    </div>
                  )}
                </div>
              ))}
              {m.action?.status === 'SENT' && <p className="kmc-sent">✓ أُرسلت المهمة</p>}
              {m.action?.status === 'CANCELLED' && <p className="kmc-muted">أُلغيت المسودة</p>}
              {m.trace && (m.trace.phase === 'error' || m.trace.phase === 'stopped') && (
                <p className="kmc-muted kmc-small">الرد غير مكتمل. إيقاف البث لا يضمن إلغاء إجراء بدأ عند {agentName}؛ راجع المحادثة قبل إعادة الطلب.</p>
              )}
              {m.text && m.trace?.phase !== 'live' && (
                <div className="kmc-msg-foot">
                  <span className="kmc-msg-acts">
                    <button
                      type="button"
                      onClick={() => listen(m.id, m.text)}
                      className={narr.key === `msg:${m.id}` && narr.status !== 'idle' && narr.status !== 'ended' ? 'is-on' : ''}
                      title="استمع إلى الرد بصوت كمال"
                    >
                      <KmIcon n={narr.key === `msg:${m.id}` && (narr.status === 'playing' || narr.status === 'loading') ? 'pause' : 'speaker'} />
                      {narr.key === `msg:${m.id}` && (narr.status === 'playing' || narr.status === 'loading') ? 'إيقاف' : 'استمع'}
                    </button>
                    <button type="button" onClick={() => void copy(m.id, m.text)} title="نسخ الرد">
                      <KmIcon n={copied === m.id ? 'check' : 'copy'} />
                      {copied === m.id ? 'تم النسخ' : 'نسخ'}
                    </button>
                    {!m.id.startsWith('live-') && !m.id.startsWith('sent-') && <AgentFeedback path={`/secretary/messages/${encodeURIComponent(m.id)}/feedback`} />}
                  </span>
                </div>
              )}
            </div>
          </div>
        ),
      )}
      {proposal && (
        <form
          className="kmc-proposal"
          onSubmit={(e) => {
            e.preventDefault()
            void confirmTask()
          }}
        >
          <header>
            <KmIcon n="userTask" />
            <div>
              <b>مسودة مهمة — تحتاج تأكيدك</b>
              <small>{proposal.summary}</small>
            </div>
          </header>
          <div className="kmc-proposal-grid">
            <label className="kmc-field">
              <span>الموظف</span>
              <select
                required
                value={proposal.fields.employeeId}
                onChange={(e) => {
                  const c = proposal.candidates.find((x) => x.id === e.target.value)
                  if (c) setProposal({ ...proposal, fields: { ...proposal.fields, employeeId: c.id, employeeName: c.name } })
                }}
              >
                <option value="">اختر الموظف</option>
                {(proposal.candidates.length ? proposal.candidates : [{ id: proposal.fields.employeeId, name: proposal.fields.employeeName }])
                  .filter((c) => c.id)
                  .map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
              </select>
            </label>
            <label className="kmc-field">
              <span>الأولوية</span>
              <select value={proposal.fields.priority} onChange={(e) => setField('priority', e.target.value)}>
                <option value="NORMAL">عادية</option>
                <option value="URGENT">عاجلة</option>
              </select>
            </label>
            <label className="kmc-field kmc-field--wide">
              <span>عنوان المهمة</span>
              <input required value={proposal.fields.title} onChange={(e) => setField('title', e.target.value)} maxLength={200} />
            </label>
            <label className="kmc-field kmc-field--wide">
              <span>التفاصيل</span>
              <textarea value={proposal.fields.description} onChange={(e) => setField('description', e.target.value)} rows={3} maxLength={2000} />
            </label>
            <label className="kmc-field">
              <span>آخر موعد · بغداد</span>
              <input type="datetime-local" required value={proposal.fields.dueAt} onChange={(e) => setField('dueAt', e.target.value)} />
            </label>
          </div>
          <div className="kmc-form-acts">
            <button type="submit" className="kmc-btn kmc-btn--gold" disabled={busy || !proposal.fields.employeeId || !proposal.fields.title.trim() || !proposal.fields.dueAt}>
              <KmIcon n="send" /> أرسل المهمة
            </button>
            <button type="button" className="kmc-btn kmc-btn--ghost" disabled={busy} onClick={() => void cancelTask()}>
              إلغاء
            </button>
          </div>
        </form>
      )}
    </div>
  )

  const composer = (
    <div className="kmc-compose-wrap">
      <KamalPlayer />
      {err && (
        <p role="alert" className="kmc-err">
          {err}
          <button type="button" onClick={() => setErr('')} aria-label="إغلاق">
            <KmIcon n="close" />
          </button>
        </p>
      )}
      {retryAudio && (
        <div className="kmc-attach" role="status">
          <KmIcon n="mic" />
          <span>البصمة محفوظة مؤقتاً على جهازك — أعد إرسالها أو احذفها.</span>
          <button type="button" className="kmc-btn" disabled={locked} onClick={() => void runStream('', retryAudio)}>
            أعد الإرسال
          </button>
          <button type="button" onClick={() => setRetryAudio(null)} aria-label="احذف البصمة">
            <KmIcon n="close" />
          </button>
        </div>
      )}
      {menu && (
        <div className={`kmc-plus ${menu === 'files' ? 'kmc-plus--files' : ''}`} role="menu" aria-label={menu === 'files' ? 'ملفات إكسل جاهزة' : `ماذا يستطيع ${agentName} أن يفعل؟`}>
          {menu === 'files' && <p className="kmc-plus-head">ملف إكسل من بيانات النظام — جاهز للتنزيل</p>}
          {(menu === 'files' ? FILE_ACTIONS : HOME_ACTIONS).map((a) => (
            <button key={a.key} type="button" role="menuitem" onClick={() => runAction(a)} disabled={locked && a.key !== 'brief'}>
              <KmIcon n={a.icon} />
              <span>
                <b>{a.title}</b>
                <small>{a.sub}</small>
              </span>
            </button>
          ))}
        </div>
      )}
      <form
        className={`kmc-compose ${rec === 'recording' ? 'is-rec' : ''}`}
        onSubmit={(e) => {
          e.preventDefault()
          send(text)
        }}
      >
        {streaming ? (
          <button key="stop" type="button" className="kmc-send kmc-send--stop" onClick={() => controller.current?.abort()} aria-label="إيقاف الرد" title="إيقاف">
            <KmIcon n="stop" />
          </button>
        ) : rec === 'recording' ? (
          <button key="rec-send" type="button" className="kmc-send" onClick={() => stopRec(false)} aria-label="أرسل التسجيل" title="أرسل التسجيل">
            <KmIcon n="check" />
          </button>
        ) : (
          <button key="send" type="submit" className="kmc-send" disabled={locked || !text.trim()} aria-label="إرسال" title="إرسال (Enter)">
            <KmIcon n="send" />
          </button>
        )}
        {rec !== 'idle' ? (
          <div className="kmc-rec" role="status">
            <span className="kmc-rec-dot" />
            {rec === 'recording' ? (
              <>
                <b>أسمعك… {mmss(recSecs)}</b>
                <span className="kmc-rec-bars" aria-hidden="true">
                  {Array.from({ length: 14 }, (_, i) => (
                    <i key={i} style={{ animationDelay: `${(i % 7) * 0.09}s` }} />
                  ))}
                </span>
                <button type="button" className="kmc-rec-cancel" onClick={() => stopRec(true)}>
                  إلغاء
                </button>
              </>
            ) : (
              <b>جارٍ فتح الميكروفون…</b>
            )}
          </div>
        ) : (
          <textarea
            ref={inputRef}
            aria-label={`رسالتك إلى ${agentName}`}
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={1}
            disabled={busy || historyLoading}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                send(text)
              }
            }}
            placeholder={briefs?.enabled === false ? `${agentName} غير مفعّل على الخادم` : `اطلب من ${agentName}: مهمة، تذكير، ملخص، رسالة…`}
          />
        )}
        <div className="kmc-tools-row">
          <button
            type="button"
            className={`kmc-tool ${menu === 'files' ? 'is-on' : ''}`}
            onClick={() => setMenu((m) => (m === 'files' ? null : 'files'))}
            disabled={rec !== 'idle'}
            aria-label="ملف إكسل"
            title={`ملف إكسل من بيانات النظام يجهّزه ${agentName}`}
            aria-expanded={menu === 'files'}
          >
            <KmIcon n="file" />
          </button>
          <button
            type="button"
            className={`kmc-tool ${voiceMode ? 'is-on' : ''}`}
            onClick={() => void toggleVoiceMode()}
            disabled={voiceSaving}
            aria-pressed={voiceMode}
            aria-label="الرد بالصوت"
            title={voiceMode ? `يرد ${agentName} بالصوت: مفعّل` : `يرد ${agentName} بالصوت: متوقف (البصمة يُردّ عليها بالصوت دائماً)`}
          >
            <KmIcon n={voiceMode ? 'speaker' : 'speakerOff'} />
          </button>
          <button
            type="button"
            className={`kmc-tool ${menu === 'plus' ? 'is-on' : ''}`}
            onClick={() => setMenu((m) => (m === 'plus' ? null : 'plus'))}
            disabled={rec !== 'idle'}
            aria-label={`ماذا يستطيع ${agentName} أن يفعل؟`}
            title={`ماذا يستطيع ${agentName} أن يفعل؟`}
            aria-expanded={menu === 'plus'}
          >
            <KmIcon n="plus" />
          </button>
          <button
            type="button"
            className={`kmc-mic ${rec === 'recording' ? 'is-rec' : ''}`}
            onClick={() => (rec === 'recording' ? stopRec(false) : void startRec())}
            disabled={busy || historyLoading || historyFailed || rec === 'opening'}
            aria-label={rec === 'recording' ? 'أرسل التسجيل' : 'سجّل رسالة صوتية'}
            title={rec === 'recording' ? 'اضغط للإرسال' : `سجّل رسالة صوتية — يفهمها ${agentName} ويرد بالصوت`}
          >
            <KmIcon n="mic" />
          </button>
        </div>
      </form>
      <p className="kmc-foot-note" title={`${agentName} سكرتيرك الخاص: يرى أسماء الموظفين والزبائن، وينفّذ ما تطلبه أنت فقط.`}>
        <KmIcon n="shield" />
        {agentName} | مساعد ذكي ضمن نظام شركة الأماني المتحدة
      </p>
    </div>
  )

  const notifPanel = notifOpen && (
    <div className="kmc-notifs" role="dialog" aria-label="التنبيهات">
      <header>
        <b>التنبيهات {unread > 0 && <span className="kmc-badge">{unread}</span>}</b>
        <span>
          {unread > 0 && (
            <button type="button" onClick={() => void readAll()}>
              تعليم الكل كمقروء
            </button>
          )}
          <button type="button" onClick={() => setNotifOpen(false)} aria-label="إغلاق">
            <KmIcon n="close" />
          </button>
        </span>
      </header>
      <div>
        {notifs === null && <p className="kmc-muted kmc-pad">جارٍ التحميل…</p>}
        {notifs?.length === 0 && <p className="kmc-muted kmc-pad">لا توجد تنبيهات.</p>}
        {notifs?.map((n) => (
          <button key={n.id} type="button" className={`kmc-notif ${n.read ? '' : 'is-new'}`} onClick={() => openNotif(n)}>
            <span>{n.message}</span>
            <small>{chatWhen(n.createdAt, todayStr, yesterday)}</small>
          </button>
        ))}
      </div>
    </div>
  )

  const inChat = chats.length > 0 || historyLoading || historyFailed || !!proposal
  return (
    <div dir="rtl" className={`kmc-shell kmc-shell--page ${drawer ? `has-${drawer}` : ''} ${panels.rail ? 'no-rail' : ''} ${panels.hist ? 'no-hist' : ''}`}>
      <aside className="kmc-rail" aria-label={`قائمة ${agentName}`} aria-hidden={!narrow && panels.rail ? true : undefined} inert={!narrow && panels.rail ? true : undefined}>
        <button type="button" className="kmc-brand" onClick={() => openArea('home')} disabled={busy} title={`واجهة ${agentName}`}>
          <span className="kmc-brand-logo">
            <img src={`${import.meta.env.BASE_URL}favicon.png?v=3`} alt="شعار شركة الأماني المتحدة" />
          </span>
          <span>
            <b>شركة الأماني المتحدة</b>
            <small>AL-AMANI UNITED</small>
          </span>
        </button>
        <button type="button" className="kmc-rail-active" onClick={() => openArea('home')} disabled={busy} title={`واجهة ${agentName}`}>
          <KamalOrb size={50} busy={busy} speaking={speakingMsg} />
          <span>
            <b>{agentName}</b>
            <small>السكرتير الذكي</small>
          </span>
        </button>
        <nav className="kmc-rail-nav" aria-label={`أقسام ${agentName}`}>
          {areas.map((a) => (
            <button
              key={a.key}
              type="button"
              className={a.key === area && !inChat ? 'is-active' : ''}
              aria-current={a.key === area && !inChat ? 'page' : undefined}
              onClick={() => openArea(a.key)}
              disabled={busy}
              title={a.sub || undefined}
            >
              <KmIcon n={a.icon} />
              <span className="kmc-rail-label">{a.title}</span>
              {!!badges[a.key] && <span className="kmc-rail-badge">{badges[a.key]}</span>}
              {a.key === 'briefings' && writingNow && <span className="kmc-rail-live" title="يكتب ملخصاً الآن" />}
            </button>
          ))}
        </nav>
        <Link to="/" className="kmc-rail-exit" onClick={() => setDrawer(null)}>
          <KmIcon n="back" />
          العودة إلى النظام
        </Link>
        <KamalArcs />
      </aside>
      <main className="kmc-main">
        <KamalSwoosh className="kmc-swoosh--tr" />
        <KamalSwoosh className="kmc-swoosh--tl" />
        <header className="kmc-head">
          <button
            type="button"
            className="kmc-fold"
            onClick={() => togglePanel('rail')}
            aria-label={narrow ? 'القائمة' : panels.rail ? 'أظهر القائمة' : 'أخفِ القائمة'}
            title={narrow ? 'القائمة' : panels.rail ? 'أظهر القائمة' : 'أخفِ القائمة'}
            aria-expanded={narrow ? drawer === 'rail' : !panels.rail}
          >
            <KmIcon n={narrow ? 'menu' : panels.rail ? 'foldL' : 'foldR'} />
          </button>
          <button type="button" className="kmc-head-title" onClick={() => openArea('home')} disabled={busy} title={`واجهة ${agentName}`}>
            <span className="kmc-head-name">
              <b>{agentName}</b>
              <KamalKnot size={narrow ? 34 : 44} busy={busy} speaking={speakingMsg} />
            </span>
            <small>مساعدك الذكي لإدارة الأعمال واتخاذ القرارات</small>
          </button>
          {narrow && (
            <button type="button" className="kmc-fold kmc-bell" onClick={openNotifs} aria-label="التنبيهات" title="التنبيهات">
              <KmIcon n="bell" />
              {unread > 0 && <span className="kmc-dot">{unread > 99 ? '99+' : unread}</span>}
            </button>
          )}
          <button
            type="button"
            className="kmc-fold"
            onClick={() => togglePanel('hist')}
            aria-label={narrow ? 'المحادثات' : panels.hist ? 'أظهر المحادثات' : 'أخفِ المحادثات'}
            title={narrow ? 'المحادثات' : panels.hist ? 'أظهر المحادثات' : 'أخفِ المحادثات'}
            aria-expanded={narrow ? drawer === 'history' : !panels.hist}
          >
            <KmIcon n={narrow ? 'history' : panels.hist ? 'foldR' : 'foldL'} />
          </button>
        </header>
        <div className="kmc-scroll" ref={scroller}>
          {inChat ? thread : areaPane}
        </div>
        {composer}
      </main>
      <aside className="kmc-history" aria-label="سجل المحادثات" aria-hidden={!narrow && panels.hist ? true : undefined} inert={!narrow && panels.hist ? true : undefined}>
        {historyPanel}
      </aside>
      {drawer && <button type="button" className="kmc-scrim" aria-label="إغلاق" onClick={() => setDrawer(null)} />}
      {notifPanel}
    </div>
  )
}
