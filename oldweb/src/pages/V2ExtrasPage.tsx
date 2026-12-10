// (v2 12-10) إضافات النظام الجديد — للمالك بس. الواجهة القديمة تبقى نفسها للموظفين،
// وهاي الصفحات (اللي ما چانت بالقديم) تنفتح من واجهة v2 تحت /v2/ بنفس الجلسة.
const extras: { path: string; icon: string; label: string; note: string }[] = [
  { path: 'admin/structure', icon: '🏛️', label: 'الوحدات والمناصب', note: 'الهيكل: الإدارات والوحدات والمناصب ومنو ماسك كل كرسي' },
  { path: 'admin/cost-calc', icon: '🧮', label: 'حساب الكلفة ومعادلات التسعير', note: 'معادلة إذا/وإلا من كلفة الشغل لسعر الزبون، ويا معاينة' },
  { path: 'admin/whatsapp', icon: '💬', label: 'محادثات الواتساب', note: 'الوارد من Meta، والاستلام من الموظف، والرد بالـ24 ساعة' },
  { path: 'admin/project-settings', icon: '⏱️', label: 'إعدادات المشاريع', note: 'حدود أيام كل مرحلة (متعلّمة أو يدوية) وسبب التأخير' },
  { path: 'admin/gps-install-costs', icon: '🔧', label: 'تكاليف الشد', note: 'كلفة شد كل جهاز GPS — شهر × كادر' },
  { path: 'admin/backups', icon: '🗄️', label: 'النسخ الاحتياطية', note: 'آخر نسخة ناجحة وعمرها، والفاشلة بالأسبوع' },
  { path: 'admin/legacy-import', icon: '📥', label: 'استيراد البيانات من القديم', note: 'فحص وتطبيق، ومقارنة الصلاحيات القديمة ويا المنصب' },
  { path: 'admin/system-map', icon: '🗺️', label: 'خريطة النظام', note: 'كل تطبيق وجداوله وأفعاله' },
  { path: '', icon: '🆕', label: 'كل لوحة v2', note: 'الواجهة الجديدة كاملة (للمقارنة)' },
]

export default function V2ExtrasPage() {
  return (
    <div dir="rtl" className="mx-auto max-w-4xl p-4">
      <h1 className="text-2xl font-extrabold text-[#0f2040]">🆕 إضافات النظام الجديد</h1>
      <p className="mt-1 text-sm text-slate-600">تطلع إلك بس. الموظفين يشوفون الواجهة نفسها، وهاي الشاشات الجديدة تنفتح من v2 بنفس دخولك.</p>
      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        {extras.map((x) => (
          <a key={x.path} href={`/v2/${x.path}`} className="block rounded-2xl border border-slate-200 bg-white p-4 shadow-sm hover:border-blue-400">
            <div className="text-lg font-bold text-[#0f2040]">{x.icon} {x.label}</div>
            <div className="mt-1 text-sm text-slate-600">{x.note}</div>
          </a>
        ))}
      </div>
    </div>
  )
}
