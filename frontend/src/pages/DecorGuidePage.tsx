import { useState } from 'react'
import { Link } from 'react-router-dom'

// ═══ 📖 «شنو مطلوب مني؟» — تعليمات كادر الديكور (دازاي 10-25) ═══
// جمل قصيرة بالعراقي وأيقونات كبيرة، لأن أغلبهم ما مكملين مدارس.
// ⚠️ المحتوى مسودة لوفي — دازاي يراجعه ويعدّله (هو أدرى بالشغل).

const DAY: { icon: string; text: string }[] = [
  { icon: '🕗', text: 'حين تصل إلى العمل أو تبدأ يومك: سجّل حضورك.' },
  { icon: '🪚', text: 'افتح «عملي اليوم» واعرف إلى أين ستذهب.' },
  { icon: '🚗', text: 'عند خروجك: اضغط «خرجت».' },
  { icon: '📍', text: 'عند وصولك إلى البيت: اضغط «وصلت».' },
  { icon: '📸', text: 'صوّر المكان قبل أن تلمس شيئاً.' },
  { icon: '▶️', text: 'اضغط «بدأت» وابدأ العمل.' },
  { icon: '📸', text: 'عند الانتهاء: صوّر العمل جيداً، من قريب ومن بعيد.' },
  { icon: '✅', text: 'اضغط «أنهيت».' },
]

const RULES: { icon: string; text: string }[] = [
  { icon: '🙂', text: 'سلّم على صاحب البيت، وتكلّم بهدوء واحترام.' },
  { icon: '🧹', text: 'نظّف مكانك قبل أن تخرج. لا تترك نفايات.' },
  { icon: '🛡️', text: 'غطِّ الأثاث والأرض قبل العمل.' },
  { icon: '🚭', text: 'لا تدخّن داخل البيت.' },
  { icon: '💵', text: 'لا تأخذ مالاً من الزبون إلا إذا طلب منك مسؤولك.' },
  { icon: '📞', text: 'إذا حدثت مشكلة أو نقصت مادة: اتصل بمسؤولك فوراً، ولا تتصرف وحدك.' },
]

const TRADES: { key: string; icon: string; name: string; before: string[]; photo: string[]; never: string[] }[] = [
  { key: 'paint', icon: '🎨', name: 'الصبغ',
    before: ['تأكد من اللون مع صاحب البيت قبل أن تفتح العلبة.', 'غطِّ الأرض والأثاث والمفاتيح الكهربائية بالنايلون والشريط.', 'أصلح الشقوق والحفر بالمعجون قبل الصبغ.'],
    photo: ['الحائط قبل العمل.', 'الحائط بعد العمل، والزوايا والسقف.'],
    never: ['لا تصبغ حائطاً رطباً أو فيه نزّ — اتصل بمسؤولك.', 'لا تخلط ألواناً دون موافقة.'] },
  { key: 'gypsum', icon: '🧱', name: 'الجبس والبورد',
    before: ['تأكد من القياسات والرسم مع مسؤولك.', 'اعرف مكان الأسلاك والإنارة قبل التثبيت.', 'تأكد أن الهيكل (الحديد) مستقيم بالميزان.'],
    photo: ['السقف أو الحائط قبل العمل.', 'الهيكل قبل إغلاقه.', 'العمل بعد انتهائه.'],
    never: ['لا تُغلق البورد قبل أن يُنهي الكهربائي أسلاكه.', 'لا تقطع سلكاً أو أنبوباً.'] },
  { key: 'carpentry', icon: '🪵', name: 'النجارة',
    before: ['تأكد من القياس مرتين قبل القص.', 'تأكد من نوع الخشب ولونه مطابقين للطلب.', 'احمِ الأرض من النشارة.'],
    photo: ['المكان قبل العمل.', 'القطعة بعد التركيب، مفتوحة ومغلقة.'],
    never: ['لا تشغّل المنشار دون نظارة وقفازات.', 'لا تترك نشارة في البيت.'] },
  { key: 'tiles', icon: '🔲', name: 'البلاط والسيراميك',
    before: ['تأكد من نوع البلاط ولونه مع صاحب البيت.', 'تأكد أن الأرض مستوية بالميزان قبل أن تبدأ.', 'اعرف اتجاه الميلان نحو المجاري في الحمّام والمطبخ.'],
    photo: ['الأرض أو الحائط قبل العمل.', 'البلاط بعد العمل، والفواصل من قريب.'],
    never: ['لا تبلّط أرضاً غير مستوية — اتصل بمسؤولك.', 'لا تسدّ المجاري بالإسمنت.'] },
]

export default function DecorGuidePage() {
  const [open, setOpen] = useState<string | null>(null)
  return (
    <div dir="rtl" className="mx-auto max-w-lg space-y-4 pb-24">
      <div className="rounded-3xl bg-gradient-to-l from-amber-600 to-orange-500 p-5 text-white shadow">
        <h1 className="text-3xl font-black">📖 ماذا يُطلب مني؟</h1>
        <p className="mt-1 text-lg">اقرأها مرة، وارجع إليها متى احتجت.</p>
      </div>

      <Section title="📅 كل يوم، بهذا الترتيب">
        <ol className="space-y-2">
          {DAY.map((s, i) => (
            <li key={i} className="flex items-center gap-3 rounded-2xl bg-slate-50 p-3">
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#0f2040] text-lg font-black text-white">{i + 1}</span>
              <span className="text-3xl">{s.icon}</span>
              <span className="text-lg font-bold text-slate-800">{s.text}</span>
            </li>
          ))}
        </ol>
      </Section>

      <Section title="🤝 في كل بيت">
        <ul className="space-y-2">
          {RULES.map((r, i) => (
            <li key={i} className="flex items-center gap-3 text-lg font-bold text-slate-800"><span className="text-3xl">{r.icon}</span>{r.text}</li>
          ))}
        </ul>
      </Section>

      <Section title="🛠️ عملك أنت">
        <div className="space-y-2">
          {TRADES.map((t) => (
            <div key={t.key} className="overflow-hidden rounded-2xl ring-1 ring-slate-200">
              <button type="button" onClick={() => setOpen(open === t.key ? null : t.key)}
                className="flex w-full items-center gap-3 bg-white p-4 text-right text-xl font-extrabold text-[#0f2040]">
                <span className="text-3xl">{t.icon}</span><span className="flex-1">{t.name}</span><span>{open === t.key ? '▲' : '▼'}</span>
              </button>
              {open === t.key && (
                <div className="space-y-3 bg-slate-50 p-4 text-lg">
                  <List title="✔️ قبل أن تبدأ" items={t.before} />
                  <List title="📸 صوّر" items={t.photo} />
                  <List title="⛔ ممنوع" items={t.never} danger />
                </div>
              )}
            </div>
          ))}
        </div>
      </Section>

      <Link to="/decor-today" className="block rounded-2xl bg-[#0f2040] p-4 text-center text-xl font-extrabold text-white shadow">🪚 العودة إلى عملي اليوم</Link>
    </div>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-3xl bg-white p-4 shadow ring-1 ring-slate-200">
      <h2 className="mb-3 text-2xl font-black text-[#0f2040]">{title}</h2>
      {children}
    </section>
  )
}

function List({ title, items, danger }: { title: string; items: string[]; danger?: boolean }) {
  return (
    <div>
      <p className={`font-black ${danger ? 'text-red-700' : 'text-slate-700'}`}>{title}</p>
      <ul className="mt-1 space-y-1">
        {items.map((x, i) => <li key={i} className={danger ? 'text-red-800' : 'text-slate-800'}>• {x}</li>)}
      </ul>
    </div>
  )
}
