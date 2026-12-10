// (دازاي 11-30) «بروشور عرض السعر الأولي» — مكتبة بروشورات الخدمات العشرة.
// كل خدمة: نصوص البروشور المعتمد (بالفصحى) وصوره (public/brochures)، وكلمات
// تتعرّف بيها بنود عرض السعر على خدمتها. البروشور الأولي ياخذ بس الخدمات
// الموجودة بالعرض، بترتيبها بالعرض، ويدمج المشترك بلا تكرار.
// (12-09) منقول من النظام القديم كما هو — بند العرض بشكل مبسّط (v2: وصف البند + فئة خدمته + مبلغه)
export interface QuotationItem { productName: string; modelName?: string | null; specs?: string | null; category?: string | null; totalPrice: number }

export interface BrochureService {
  key: string
  title: string
  tag: string
  /** وصف قصير لبطاقة «الخدمات المختارة» */
  short: string
  /** «ماذا ستقدم لك» — فصحى */
  value: string
  /** (دازاي 12-02) جملة للخدمة بصفحة «ماذا ستقدم لك» — بالفصحى وبإطار رسمي (مو سوقية) */
  pitch?: string
  /** (دازاي 12-01) تفاصيل «ماذا ستقدم لك» — نقاط بالفصحى */
  benefits?: string[]
  /** عنوان بطاقة التجهيزات */
  gear: string
  /** فئات التجهيزات من البروشور */
  products: string[]
  brands: string[]
  keywords: string[]
  cover: string
  work: string
  gearImg: string
  workCaption: string
}

/** صور البروشورات (public/brochures) — بمسار التطبيق الأساسي */
export const brochureAsset = (name: string) => `${import.meta.env.BASE_URL}brochures/${name}`
const img = (k: string, part: string) => brochureAsset(`${k}-${part}.jpg`)

export const BROCHURES: BrochureService[] = [
  {
    key: 'network', title: 'الشبكات والاتصالات', tag: 'NETWORK',
    short: 'بنية اتصال منظمة تربط الأجهزة وتدعم استقرار الاستخدام.',
    value: 'ربط الأجهزة وتنظيم الاتصال وتوفير تغطية مناسبة لنطاق المشروع وفق التجهيزات المختارة.',
    pitch: 'بنية شبكية مستقرة وآمنة تربط أنظمة المنشأة وتضمن كفاءة الاتصال.',
    benefits: ['اتصال مستقر — شبكة موثوقة تضمن استمرارية العمل دون انقطاع.', 'تغطية شاملة — تغطية لاسلكية قوية داخل المبنى وخارجه وفق التصميم المعتمد.', 'تنظيم احترافي — تمديدات معتمدة وخزائن مرتبة تسهّل الصيانة وتطيل عمر المنظومة.', 'إدارة مركزية — التحكم بالمستخدمين وتوزيع السرعات ومراقبة الأداء من نقطة واحدة.', 'قابلية التوسع — إمكانية إضافة أجهزة ونقاط جديدة دون إعادة تنفيذ البنية الأساسية.'],
    gear: 'أجهزة الشبكة',
    products: ['أجهزة التوجيه والتحكم', 'نقاط الوصول اللاسلكية', 'مبدلات الشبكة والطاقة', 'الخزائن والكابلات والألياف'],
    brands: ['Huawei', 'TP-Link', 'Omada', 'Ubiquiti', 'MikroTik', 'Cisco', 'Yeastar', 'Fanvil', 'Grandstream', 'Panasonic', 'BlueStorm', 'Morrell'],
    keywords: ['راوتر', 'router', 'اكسس', 'access point', 'وايرلس', 'wifi', 'واي فاي', 'فايبر', 'fiber', 'الياف', 'بدالة', 'pbx', 'نانو', 'nano', 'omada', 'mikrotik', 'ubiquiti', 'unifi', 'شبكة انترنت', 'شبكات'],
    cover: img('network', 'cover'), work: img('network', 'work'), gearImg: img('network', 'gear'),
    workCaption: 'تمديد وتنظيم البنية الشبكية وتجهيز الخزائن ونقاط الوصول.',
  },
  {
    key: 'cctv', title: 'كاميرات المراقبة', tag: 'CCTV',
    short: 'حلول مراقبة وتسجيل مناسبة للموقع بحسب الأجهزة المختارة.',
    value: 'إتاحة المراقبة والتسجيل والاسترجاع ضمن حدود التغطية والسعة والمواصفات المعتمدة.',
    pitch: 'منظومة مراقبة متكاملة توفر رؤية شاملة وحماية مستمرة للمنشأة.',
    benefits: ['مراقبة مستمرة — تغطية متواصلة على مدار الساعة لجميع النقاط المحددة داخل الموقع وخارجه.', 'المتابعة عن بُعد — إمكانية المشاهدة المباشرة عبر الهاتف الذكي من أي مكان.', 'وضوح عالٍ — صورة دقيقة نهاراً وليلاً بفضل الكاميرات عالية الدقة والرؤية الليلية.', 'التسجيل والاسترجاع — حفظ مستمر للتسجيلات مع إمكانية استرجاعها بحسب التاريخ والوقت.', 'تنبيهات ذكية — إشعارات فورية عند رصد الحركة في المناطق الحساسة.'],
    gear: 'كاميرات المراقبة',
    products: ['كاميرات داخلية وخارجية', 'أجهزة تسجيل NVR / DVR', 'أقراص تخزين مخصصة', 'شاشات ومستلزمات العرض'],
    brands: ['Hikvision', 'Dahua', 'Imou', 'EZVIZ', 'Anspo'],
    keywords: ['كامير', 'camera', 'cctv', 'nvr', 'dvr', 'هارد', 'hdd', 'hikvision', 'dahua', 'imou', 'ezviz', 'مراقبة', 'شاشة عرض'],
    cover: brochureAsset('v2/p24.jpg'), work: brochureAsset('v2/p31.jpg'), gearImg: brochureAsset('v2/p30.jpg'),
    workCaption: 'تركيب وتشغيل منظومات المراقبة وتسليم العرض للعميل.',
  },
  {
    key: 'fire', title: 'إنذار الحريق', tag: 'FIRE ALARM',
    short: 'كشف مبكر للدخان والحرارة وتنبيه فوري وفق طبيعة المبنى.',
    value: 'كشف مبكر للحريق وتنبيه فوري عبر لوحة تحكم ونقاط إنذار موزعة وفق مساحة المبنى.',
    pitch: 'منظومة إنذار مبكر تحمي الأرواح والممتلكات وفق متطلبات السلامة.',
    benefits: ['الكشف المبكر — حساسات دخان وحرارة ترصد الخطر في مراحله الأولى.', 'إنذار فوري — تنبيه صوتي وضوئي يسرّع الإخلاء ويحفظ سلامة الأفراد.', 'تحديد الموقع — لوحة تحكم مركزية تحدد مكان الإنذار بدقة لتسريع الاستجابة.', 'المطابقة للمعايير — منظومة مطابقة لمتطلبات السلامة والدفاع المدني.'],
    gear: 'منظومة إنذار الحريق',
    products: ['لوحات تحكم بالإنذار', 'كواشف الدخان والحرارة', 'نقاط إنذار يدوية', 'صافرات وإشارات ضوئية'],
    brands: ['ASENWARE', 'Zeta'],
    keywords: ['حريق', 'fire', 'دخان', 'smoke', 'كاشف', 'detector', 'حرار', 'asenware', 'zeta', 'انذار حريق', 'إنذار حريق'],
    cover: brochureAsset('v2/p48.jpg'), work: brochureAsset('v2/p51.jpg'), gearImg: brochureAsset('v2/p51.jpg'),
    workCaption: 'تجهيز لوحات الإنذار وتوزيع الكواشف ونقاط التنبيه.',
  },
  {
    key: 'computers', title: 'الحواسيب والخوادم', tag: 'IT SYSTEMS',
    short: 'تجهيزات حاسوبية وخوادم ملائمة لحجم العمل والتوسع.',
    value: 'تشغيل مستقر لأعمال المؤسسة عبر حواسيب وخوادم ووحدات تخزين مهيأة وفق الاحتياج.',
    pitch: 'بيئة عمل تقنية متكاملة تدعم إنجاز المهام بكفاءة.',
    benefits: ['أداء ملائم — أجهزة وخوادم بمواصفات تتناسب مع حجم العمل وعدد المستخدمين.', 'حماية البيانات — تخزين مركزي آمن مع إمكانية النسخ الاحتياطي.', 'تكامل الأنظمة — ربط كامل مع الشبكة والطابعات والأنظمة الأخرى في المؤسسة.', 'جاهزية التشغيل — تهيئة الأنظمة والبرامج وتسليمها جاهزة للاستخدام.'],
    gear: 'الحواسيب والخوادم',
    products: ['حواسيب مكتبية ومحطات عمل', 'خوادم ووحدات تخزين', 'مبدلات وبطاقات شبكة', 'برمجيات وتراخيص'],
    brands: ['Dell', 'HP', 'Lenovo', 'Synology'],
    keywords: ['حاسب', 'حاسوب', 'كمبيوتر', 'computer', 'لابتوب', 'laptop', 'سيرفر', 'server', 'خادم', 'nas', 'synology', 'طابعة', 'printer', 'شاشة كمبيوتر'],
    cover: img('computers', 'cover'), work: img('computers', 'work'), gearImg: img('computers', 'cover'),
    workCaption: 'تجهيز وتشغيل الحواسيب والخوادم وربطها بالشبكة.',
  },
  {
    key: 'access', title: 'البصمة وأنظمة الدخول', tag: 'ACCESS CONTROL',
    short: 'تسجيل حضور وتحكم بالدخول بصلاحيات وتقارير واضحة.',
    value: 'ضبط الحضور والانصراف والتحكم بالدخول بصلاحيات محددة وتقارير قابلة للمتابعة.',
    pitch: 'منظومة دقيقة لضبط الحضور والتحكم بالدخول وفق صلاحيات محددة.',
    benefits: ['تسجيل دقيق — إثبات الحضور والانصراف بالبصمة أو الوجه أو البطاقة.', 'تقارير جاهزة — كشوفات يومية وشهرية لاحتساب الدوام والتأخير.', 'التحكم بالدخول — صلاحيات دخول محددة لكل شخص وكل قسم.', 'متابعة مركزية — الاطلاع على جميع السجلات من نقطة واحدة عبر الشبكة.'],
    gear: 'أجهزة الحضور والدخول',
    products: ['أجهزة تسجيل الحضور', 'قارئات البطاقات والهوية', 'أقفال إلكترونية', 'بوابات دخول وخروج'],
    brands: ['ZKTeco', 'Hikvision', 'EZVIZ'],
    keywords: ['بصم', 'حضور', 'attendance', 'zkteco', 'zk', 'قفل', 'lock', 'بوابة', 'gate', 'access control', 'كارت', 'بطاقة دخول', 'keypad', 'انتركم', 'intercom'],
    cover: img('access', 'cover'), work: img('access', 'work'), gearImg: img('access', 'cover'),
    workCaption: 'تركيب أجهزة البصمة والتحكم بالدخول وربطها بالتقارير.',
  },
  {
    key: 'backup', title: 'الطاقة الاحتياطية UPS', tag: 'BACKUP POWER',
    short: 'استمرارية تشغيل الأجهزة الحساسة عند انقطاع التيار.',
    value: 'حماية الأجهزة والخوادم من انقطاع التيار وتذبذبه، مع زمن تشغيل احتياطي وفق السعة المصممة.',
    pitch: 'حماية مستمرة للأنظمة الحساسة من انقطاع التيار الكهربائي وتذبذبه.',
    benefits: ['استمرارية التشغيل — بقاء الأنظمة الحساسة قيد العمل خلال الانقطاع للمدة المصممة.', 'حماية الأجهزة — وقاية من تذبذب التيار والانقطاعات المفاجئة.', 'إطالة عمر الأجهزة — تيار مستقر ونظيف يقلل الأعطال.', 'المراقبة المبكرة — متابعة حالة البطاريات والوحدات قبل حدوث العطل.'],
    gear: 'وحدات الطاقة المستمرة',
    products: ['وحدات UPS', 'بطاريات تخزين الطاقة', 'خزائن بطاريات', 'تجهيزات التوزيع والحماية'],
    brands: ['Huawei', 'Farber', 'Falcon'],
    keywords: ['ups', 'يو بي اس', 'farber', 'falcon', 'مثبت', 'stabilizer', 'بطارية ups'],
    cover: img('backup', 'cover'), work: img('backup', 'work'), gearImg: img('backup', 'cover'),
    workCaption: 'تجهيز وحدات الطاقة المستمرة وخزائن البطاريات.',
  },
  {
    key: 'solar', title: 'الطاقة الشمسية', tag: 'SOLAR',
    short: 'حلول طاقة ملائمة للأحمال واحتياجات التشغيل.',
    value: 'إنتاج الطاقة من الشمس وفق السعة المصممة، مع خيارات التخزين عند تضمينها في العرض.',
    pitch: 'طاقة نظيفة ومستدامة تضمن استقرار التيار وخفض الكلف التشغيلية.',
    benefits: ['إنتاج مستدام — طاقة كهربائية من الشمس تغطي الأحمال وفق السعة المصممة.', 'خفض الكلف — تقليل الاعتماد على المولدات والاشتراك وكلف الوقود.', 'التخزين الليلي — بطاريات تخزّن الطاقة للاستخدام ليلاً وعند الانقطاع.', 'المراقبة اللحظية — متابعة الإنتاج والاستهلاك عبر التطبيق.', 'استثمار طويل الأمد — ألواح ومحولات بعمر تشغيلي طويل وضمانات الشركات المصنعة.'],
    gear: 'ألواح الطاقة الشمسية',
    products: ['ألواح الطاقة الشمسية', 'محولات الطاقة Inverter', 'بطاريات التخزين', 'هياكل التثبيت والحماية'],
    brands: ['LONGi', 'Jinko', 'Deye', 'Huawei', 'Growatt', 'SRNE'],
    keywords: ['شمسي', 'شمسية', 'solar', 'الواح شمسية', 'لوح شمسي', 'panel', 'انفرتر', 'inverter', 'عاكس', 'longi', 'jinko', 'deye', 'growatt', 'srne', 'ليثيوم', 'lithium'],
    cover: brochureAsset('v2/p05.jpg'), work: brochureAsset('v2/p22.jpg'), gearImg: brochureAsset('v2/p17.jpg'),
    workCaption: 'تنفيذ منظومات الطاقة الشمسية للمنازل والمنشآت.',
  },
  {
    key: 'smarthome', title: 'المنزل الذكي', tag: 'SMART HOME',
    short: 'تحكم مريح بالإضاءة والتكييف والأقفال من مكان واحد.',
    value: 'تحكم مركزي بالإضاءة والتكييف والستائر والأقفال عبر الهاتف وفق سيناريوهات تلائم المستخدم.',
    pitch: 'تحكم ذكي ومركزي يرفع مستوى الراحة والأمان في المنزل.',
    benefits: ['التحكم المركزي — إدارة الإضاءة والتكييف والستائر من الهاتف أو بالأوامر الصوتية.', 'سيناريوهات تلقائية — تشغيل تلقائي يتلاءم مع أوقات اليوم ونمط المعيشة.', 'ترشيد الطاقة — تشغيل وإطفاء ذكي يخفض استهلاك الكهرباء.', 'تعزيز الأمان — أقفال ذكية وحساسات وتنبيهات فورية.'],
    gear: 'تجهيزات المنزل الذكي',
    products: ['مفاتيح ووحدات إضاءة ذكية', 'وحدات تحكم بالتكييف', 'أقفال ومقابض ذكية', 'محركات ستائر وحساسات'],
    brands: ['Sonoff', 'Tuya', 'Aqara', 'Mi Home'],
    keywords: ['منزل ذكي', 'بيت ذكي', 'smart home', 'مفتاح ذكي', 'smart switch', 'sonoff', 'tuya', 'aqara', 'ستائر', 'curtain', 'زيجبي', 'zigbee', 'سمارت هوم'],
    cover: brochureAsset('v2/p32.jpg'), work: brochureAsset('v2/p41.jpg'), gearImg: brochureAsset('v2/p40.jpg'),
    workCaption: 'تجهيز منازل ذكية بتحكم موحد وسيناريوهات تشغيل.',
  },
  {
    key: 'intrusion', title: 'إنذار السرقة', tag: 'INTRUSION ALARM',
    short: 'حماية المداخل والمساحات بتنبيه فوري على الهاتف.',
    value: 'حماية المداخل والمساحات بحساسات حركة وفتح، وتنبيه فوري للمستخدم عند أي اختراق.',
    pitch: 'حماية فعّالة للمداخل والمساحات مع تنبيه فوري عند أي اختراق.',
    benefits: ['حماية المداخل — حساسات حركة وفتح تحمي الأبواب والنوافذ والمساحات.', 'إنذار فوري — صافرة إنذار وتنبيه على الهاتف عند أي محاولة اختراق.', 'التحكم عن بُعد — تشغيل النظام وإيقافه ومتابعة حالته عن بُعد.', 'تشغيل مستمر — نظام لاسلكي سريع التركيب يعمل عند انقطاع الكهرباء.'],
    gear: 'منظومة إنذار السرقة',
    products: ['وحدات إنذار مركزية', 'حساسات الحركة', 'حساسات فتح الأبواب والنوافذ', 'صافرات تنبيه'],
    brands: ['AJAX'],
    keywords: ['سرق', 'ajax', 'intrusion', 'حساس حركة', 'motion', 'صافرة', 'siren', 'انذار سرقة', 'إنذار سرقة'],
    cover: brochureAsset('v2/p42.jpg'), work: brochureAsset('v2/p47.jpg'), gearImg: brochureAsset('v2/p47.jpg'),
    workCaption: 'تركيب منظومات إنذار السرقة وربطها بتطبيق المستخدم.',
  },
  {
    key: 'maintenance', title: 'الصيانة والدعم الفني', tag: 'SUPPORT',
    short: 'فحص دوري وصيانة للأنظمة للحفاظ على كفاءتها.',
    value: 'الحفاظ على كفاءة الأنظمة عبر فحوص دورية وصيانة وقائية ودعم فني ميداني أو عن بعد.',
    pitch: 'صيانة دورية ودعم فني يحافظان على كفاءة الأنظمة واستمراريتها.',
    benefits: ['الفحص الدوري — فحص شامل للتأكد من سلامة الأنظمة وكفاءتها.', 'الصيانة الوقائية — تقليل الأعطال المفاجئة وإطالة عمر الأجهزة.', 'الدعم الفني — استجابة سريعة في الموقع أو عن بُعد.', 'التقارير والتوصيات — تقرير فني وتوصيات بعد كل زيارة.'],
    gear: 'خدمات الصيانة',
    products: ['فحص الأنظمة والشبكات', 'صيانة التجهيزات المشمولة', 'تنظيف وفحوص تخصصية', 'تقارير وتوصيات الصيانة'],
    brands: [],
    keywords: ['صيان', 'maintenance', 'دعم فني', 'اشتراك', 'زيارة', 'فحص دوري', 'تنظيف'],
    cover: img('maintenance', 'cover'), work: img('maintenance', 'work'), gearImg: img('maintenance', 'cover'),
    workCaption: 'زيارات فحص وصيانة دورية للأنظمة المنفذة.',
  },
]

export const BROCHURE_BY_KEY: Record<string, BrochureService> = Object.fromEntries(BROCHURES.map((b) => [b.key, b]))

const norm = (s: string) => s.toLowerCase().replace(/[أإآ]/g, 'ا').replace(/ة/g, 'ه').replace(/ى/g, 'ي')

/** خدمة البند — أول خدمة تطابق كلماتها (بالفئة أولاً، بعدين الاسم والموديل والمواصفات). */
export function serviceOfItem(it: Pick<QuotationItem, 'productName' | 'modelName' | 'specs' | 'category'>): string | null {
  const fields = [it.category ?? '', `${it.productName} ${it.modelName ?? ''} ${it.specs ?? ''}`].map(norm)
  for (const f of fields) {
    if (!f.trim()) continue
    // الأطول أولاً حتى «كيبل شبك» تغلب «بطارية» وأمثالها
    let best: { key: string; len: number } | null = null
    for (const b of BROCHURES) {
      for (const k of b.keywords) {
        const kk = norm(k)
        if (f.includes(kk) && (!best || kk.length > best.len)) best = { key: b.key, len: kk.length }
      }
    }
    if (best) return best.key
  }
  return null
}

/** الماركة من نص البند — من ماركات كل البروشورات. */
const ALL_BRANDS = Array.from(new Set(BROCHURES.flatMap((b) => b.brands)))
export function brandOfItem(it: Pick<QuotationItem, 'productName' | 'modelName' | 'specs'>): string | null {
  const t = `${it.productName} ${it.modelName ?? ''} ${it.specs ?? ''}`.toLowerCase()
  return ALL_BRANDS.find((b) => t.includes(b.toLowerCase())) ?? null
}

export interface BrochureProfile {
  /** الخدمات بترتيبها — فاضي = تلقائي من البنود */
  services?: string[]
  /** (12-01) المستخدم غيّر الخدمات بإيده — بلاه الخدمات تلقائية من البنود (الحفظ القديم ما يغلب) */
  manual?: boolean
  /** (12-01) شكل الصفحات المولّدة: brochure = ألوان البروشور ونسقه، classic = الكحلي */
  theme?: 'brochure' | 'classic' | 'slides'
  warranty?: Record<string, string>
  works?: Record<string, string>
  /** نص الخطوات المميزة أسفل منهجية التنفيذ */
  highlight?: string
  /** (دازاي 12-05) شنو يشمل السعر فعلاً — فاضي/مو محدد = الكل */
  includes?: string[]
}

/** (دازاي 12-05) «اذكروا بجانب السعر ما يشمله فعلياً من التجهيز والتركيب والبرمجة والضمان» */
export const PRICE_INCLUDES = ['التجهيز', 'التركيب', 'البرمجة', 'الضمان'] as const

/** (دازاي 12-05) فقرة العرض الأولي — نصها حرفياً */
export const PRELIMINARY_NOTE = 'يُقدَّم هذا العرض بصفة أولية وفق نطاق العمل المبيّن فيه. وبعد الموافقة المبدئية من العميل، تُراجَع متطلبات المشروع وتُعتمَد المواصفات الفنية التفصيلية بالاتفاق معه. ويجوز مراجعة الأسعار والتفاوض بشأنها بحسب المواصفات المطلوبة ونطاق الأعمال، على أن تُثبَّت المواصفات والسعر النهائي في العرض النهائي قبل التعاقد.'

/** الخدمات حسب البنود: ترتيب ظهورها بالعرض، وكل بند بخدمته. */
// (دازاي 12-01) «عرض كاميرات يطلع بيه شبكات وطاقة»: ملحقات الشبكة (سويچ، كيبل، ريك، PoE) جزء من
// المنظومة الي بالعرض — تنحسب «شبكات» بس إذا العرض كله شبكات أو بيه جهاز شبكة أساسي (راوتر، أكسس…).
// والبند الي ما تعرّف على خدمة (تكاليف تسليك وتنصيب…) يروح للخدمة الرئيسية، ما يفتح خدمة.
const NET_ACCESSORY = ['سويج', 'سويچ', 'سويتش', 'switch', 'poe', 'hub', 'كيبل', 'cable', 'cat6', 'cat 6', 'ريك', 'rack', 'باتش', 'patch', 'شبكة', 'شبك', 'hdmi', 'كونكتر', 'connector']
function isNetAccessory(it: Pick<QuotationItem, 'productName' | 'modelName' | 'specs'>): boolean {
  const t = norm(`${it.productName} ${it.modelName ?? ''} ${it.specs ?? ''}`)
  return NET_ACCESSORY.some((k) => t.includes(norm(k)))
}

export function detectServices(items: QuotationItem[]): { order: string[]; byItem: (string | null)[] } {
  const raw = items.map(serviceOfItem)
  // الخدمة الرئيسية = الأكبر مبلغاً من الخدمات المعرّفة
  const amount = new Map<string, number>()
  raw.forEach((k, i) => { if (k) amount.set(k, (amount.get(k) ?? 0) + (items[i].totalPrice || 0)) })
  const main = [...amount.entries()].sort((a, b) => b[1] - a[1])[0]?.[0] ?? null
  const byItem = raw.map((k, i) => {
    // UPS ويا منظومة ثانية = ملحق إلها (بطارية الكاميرات)، مو خدمة «طاقة احتياطية» لحالها
    if (k === 'backup' && main && main !== 'backup') return main
    if (k) return k
    if (isNetAccessory(items[i])) return main ?? 'network'
    return main
  })
  const order: string[] = []
  for (const k of byItem) if (k && !order.includes(k)) order.push(k)
  return { order, byItem }
}

// ═══ (دازاي 12-01) ملف البروشورات المعتمد — صفحات كاملة (public/brochures/v2/pNN.jpg، 2000×707) ═══
// «البروشورات اخذهن من هذا الملف وليس من غيره»: صفحات الخدمة تنضاف للبروفايل حسب خدمات العرض.
// intro: التعريف والخدمات · values: «قيمنا» (تنحط مرة وحدة) · after: ما بعد البيع · brands: الماركات
// والمنتجات · works: أعمالنا. الخدمة الي ماإلها صفحات بالملف تبقى بالأقسام المولّدة بس.
export interface BrochurePages {
  /** (دازاي 12-01) سلايدات صممها دازاي بقياس البروفايل (4:3) — إذا موجودة تنعرض هي بدل الصفحات القديمة */
  designed?: string[]
  intro: number[]; values?: number[]; after?: number[]; brands: number[]; works: number[] }

export const COMPANY_PAGES = [1, 2, 3, 4]

export const BROCHURE_PAGES: Record<string, BrochurePages> = {
  // (دازاي 12-02) نفس الكاميرات: ص٧ «خدماتنا ومنظوماتنا» انشالت — عنوانها صار فوگ ص٨ (المنظومات السكنية)
  solar: { intro: [5, 8, 9, 10, 11, 12, 13], values: [6], after: [14, 15], brands: [16, 17, 18, 19], works: [20, 21, 22, 23] },
  // (دازاي 12-02) ص٢٦ «خدماتنا» انشالت — العنوان نزل لراس ص٢٧ (الكشف والتصميم / التركيب)
  cctv: { designed: ['v3/cctv-1.jpg', 'v3/cctv-2.jpg', 'v3/cctv-3.jpg'], intro: [24, 27, 28, 29], values: [25], brands: [30], works: [31] },
  smarthome: { intro: [32, 33, 34, 35, 36, 37, 38, 39], brands: [40], works: [41] },
  intrusion: { intro: [42, 43, 44, 45, 46], brands: [], works: [47] },
  fire: { intro: [48, 49, 50], brands: [], works: [51] },
}

// (دازاي 12-01) صفحات تنشال إذا صار عدد السلايدات فردي — الأقل أهمية أول (صفحات «خدماتنا» الزخرفية، الأرقام)
export const OPTIONAL_PAGES = [26, 7, 33, 43, 49, 21, 13, 29, 39, 46]

export const pageImg = (n: number) => brochureAsset(`v2/p${String(n).padStart(2, '0')}.jpg`)
