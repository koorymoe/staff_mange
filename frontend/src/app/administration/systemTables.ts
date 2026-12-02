import { Archive, Database, GitBranch, KeyRound, Network, Settings, type LucideIcon } from "lucide-react";

// --- خريطة جداول لوحة إدارة Django إلى صفحاتها في الواجهة: كل ما في /admin يُدار من هنا للمدير العام ---
// href فارغ = لا واجهة له بعد.

type Label = { ar: string; en: string };
export type SystemTable = { label: Label; hint: Label; href: string };
export type SystemGroup = { label: Label; icon: LucideIcon; tables: SystemTable[] };

const t = (ar: string, en: string, hintAr: string, hintEn: string, href: string): SystemTable =>
  ({ label: { ar, en }, hint: { ar: hintAr, en: hintEn }, href });

export const SYSTEM_TABLES_TEXT = {
  title: { ar: "كل جداول النظام", en: "All system tables" },
  note: {
    ar: "اختر ما تريد إدارته واضغط عليه. كل ما كان في لوحة إدارة Django موجود هنا.",
    en: "Pick what you want to manage and click it. Everything from the Django admin is here.",
  },
  djangoNote: {
    ar: "صلاحيات Django الجاهزة (Can add / Can view) ومجموعاتها غير مستعملة؛ الصلاحيات تُمنح من «ربط شخص بمنصب ودور وصلاحية».",
    en: "Django's built-in permissions (Can add / Can view) and groups are unused; grant access from “Link a person”.",
  },
  missing: { ar: "قريباً", en: "Soon" },
  start: { ar: "ابدأ من هنا", en: "Start here" },
};

export const SYSTEM_GROUPS: SystemGroup[] = [
  { label: { ar: "المستخدمون والصلاحيات", en: "Users and access" }, icon: KeyRound, tables: [
    t("ربط شخص بمنصب ودور وصلاحية", "Link a person to position, role, permission", "ابحث عن الشخص وأعطه وحدته ومنصبه وصلاحياته", "Find a person and give unit, position, access", "/roles?tab=people"),
    t("المستخدمون", "Users", "إضافة مستخدم وتعديل بياناته وتعطيله", "Add, edit and deactivate users", "/users"),
    t("من يملك صلاحية معيّنة", "Who holds a permission", "اختر صلاحية لترى كل من يملكها", "Pick a permission to see its holders", "/roles?tab=holders"),
    t("الأدوار", "Roles", "إنشاء دور وتحديد صلاحياته", "Create a role and set its permissions", "/roles?tab=roles"),
    t("إسناد الأدوار", "Role assignments", "كل الأدوار الممنوحة للأشخاص", "All roles given to people", "/roles?tab=assignments"),
    t("أدوار المناصب", "Position roles", "صلاحيات تأتي تلقائياً مع المنصب", "Access that comes with a position", "/roles?tab=positions"),
    t("شروط الصلاحيات", "Permission conditions", "قيود إضافية على صلاحية داخل دور", "Extra limits on a role permission", "/roles?tab=conditions"),
  ] },
  { label: { ar: "الهيكل التنظيمي", en: "Organisation" }, icon: Network, tables: [
    t("الوحدات والمناصب", "Units and positions", "الشجرة: إضافة وحدة أو منصب وتعديلهما", "The tree: add and edit units and positions", "/organisation"),
    t("التكليفات بالمناصب", "Position assignments", "من يشغل كل منصب، بالأصالة أو بالوكالة", "Who holds each position", "/organisation?tab=assignments"),
    t("المخطط التنظيمي", "Org chart", "عرض الهيكل كمخطط", "View the structure as a chart", "/organisation?tab=chart"),
  ] },
  { label: { ar: "البيانات المرجعية", en: "Reference data" }, icon: Database, tables: [
    t("القوائم الأساسية", "Basic lists", "أنواع المستخدمين والوحدات والمناصب والانتماء والوثائق والكتب", "User, unit, position, membership, document, letter types", "/system/reference-data"),
    t("المحافظات والأقضية", "Governorates and districts", "قوائم العناوين", "Address lists", "/system/geo"),
    t("المؤسسات", "Institutions", "الجهات الخارجية والجامعات", "External bodies and universities", "/system/institutions"),
    t("الهواتف ووسائل الاتصال", "Phones and contacts", "أنواع الهواتف ووسائل الاتصال", "Phone and contact types", "/users?tab=tables"),
  ] },
  { label: { ar: "الطلبات وسير العمل", en: "Requests and workflow" }, icon: GitBranch, tables: [
    t("أنواع الطلبات", "Request types", "ما يستطيع الموظف طلبه", "What staff can request", "/requests/types"),
    t("مسارات العمل", "Workflows", "خطوات الموافقة لكل طلب", "Approval steps for each request", "/workflows"),
    t("الإجازات", "Leaves", "أنواع الإجازات والأرصدة ولوحة المتابعة", "Leave types, balances, dashboard", "/leaves"),
  ] },
  { label: { ar: "الأرشيف والموارد البشرية", en: "Archive and HR" }, icon: Archive, tables: [
    t("الكتب والإحالات", "Letters and referrals", "الصادر والوارد وإحالاته", "Incoming, outgoing and referrals", "/archive"),
    t("إعدادات الأرشيف", "Archive settings", "حدود المرفقات وأنواعها", "Attachment limits and types", "/archive/settings"),
    t("كتب الشكر والتقدير", "Commendations", "تسجيل كتب الشكر وتقاريرها", "Record commendations and reports", "/administration/hr/thanks"),
    t("أنواع كتب الشكر والجهات", "Commendation kinds and issuers", "قوائم أنواع الشكر والجهات المانحة", "Kinds and issuing bodies", "/system/reference-data?kind=commendation-kinds"),
    t("بحث الوثائق", "Document search", "بحث بالنوع والحالة والتاريخ، ومن تنقصه وثيقة", "By type, status, date; who lacks a document", "/administration/hr/documents/search"),
    t("سياسة الملف الشخصي", "Profile policy", "ماذا يعدّل الموظف بنفسه في كل قسم من ملفه", "What staff edit themselves, per section", "/administration/hr/policy"),
    t("طلبات تعديل الملفات", "Record change requests", "موافقة أو رفض تعديلات الملفات المعلّقة", "Approve or reject pending record changes", "/administration/hr/changes"),
    t("تقرير التطوير الأكاديمي", "Academic development report", "الدورات الأكثر شيوعاً والتخصصات التي تحتاج تطويراً", "Common courses and specialisations needing development", "/administration/hr/education/report"),
    t("الأنشطة", "Activities", "الأنشطة وأنواعها وتقويمها", "Activities, types, calendar", "/administration/hr/activities"),
    t("المهام", "Tasks", "المهام وإعداداتها", "Tasks and settings", "/assignments"),
  ] },
  { label: { ar: "النظام", en: "System" }, icon: Settings, tables: [
    t("سجل التدقيق", "Audit log", "من غيّر ماذا ومتى", "Who changed what and when", "/audit"),
    t("السياسات", "Policies", "سياسات النظام وقواعده", "System policies and rules", "/policies/manage"),
    t("الإشعارات", "Notifications", "إرسال إشعار ومتابعة الإشعارات", "Send and follow notifications", "/notifications"),
  ] },
];
