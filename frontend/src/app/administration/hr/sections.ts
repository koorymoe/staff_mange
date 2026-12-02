import {
  Activity,
  ArrowLeftRight,
  CalendarDays as BirthIcon,
  IdCard,
  BriefcaseBusiness,
  CalendarDays,
  CirclePlus,
  FolderOpen,
  School,
  ClipboardX,
  Coins,
  GraduationCap,
  Megaphone,
  Plane,
  Presentation,
  Star,
  TrendingUp,
  UsersRound,
  UserRoundCog,
  Users,
  type LucideIcon,
} from "lucide-react";

// --- أقسام الموارد البشرية: كلها قريباً حتى يُبنى لها خلفيتها ---

export type HrSectionKey =
  | "allowances" | "thanks" | "documents" | "education" | "titles" | "activities" | "missions" | "addedServices" | "committees"
  | "positions" | "rewards" | "secondments" | "leaves" | "absence" | "teachingLoad" | "employees" | "personal";

export const HR_SECTIONS: { key: HrSectionKey; icon: LucideIcon }[] = [
  { key: "personal", icon: IdCard },
  { key: "documents", icon: FolderOpen },
  { key: "education", icon: School },
  { key: "allowances", icon: TrendingUp },
  { key: "thanks", icon: Star },
  { key: "titles", icon: GraduationCap },
  { key: "activities", icon: Megaphone },
  { key: "missions", icon: Plane },
  { key: "addedServices", icon: CirclePlus },
  { key: "committees", icon: UsersRound },
  { key: "positions", icon: BriefcaseBusiness },
  { key: "rewards", icon: Coins },
  { key: "secondments", icon: ArrowLeftRight },
  { key: "leaves", icon: CalendarDays },
  { key: "absence", icon: ClipboardX },
  { key: "teachingLoad", icon: Presentation },
  { key: "employees", icon: UserRoundCog },
];

export const HR_PATH = "/administration/hr";

// --- الأقسام المبنية فعلاً؛ البقية «قريباً» ---
export const READY_SECTIONS: HrSectionKey[] = ["personal", "documents", "education", "thanks", "activities"];

// أقسام تُفتح في صفحتها المستقلة (الإجازات لها صفحة كاملة بصلاحياتها).
export const SECTION_LINKS: Partial<Record<HrSectionKey, string>> = { leaves: "/leaves?tab=team" };

// --- الخيارات الفرعية تظهر في القائمة الجانبية عند الدخول إلى القسم ---

export type RecordPart = "name" | "mother" | "birth" | "health";

export const HR_SUBS: Partial<Record<HrSectionKey, { key: RecordPart; icon: LucideIcon }[]>> = {};

export const RECORD_PARTS: { key: RecordPart; icon: LucideIcon }[] = [
  { key: "name", icon: IdCard },
  { key: "mother", icon: Users },
  { key: "birth", icon: BirthIcon },
  { key: "health", icon: Activity },
];

export function sectionFromPath(pathname: string): HrSectionKey | null {
  const match = pathname.startsWith(`${HR_PATH}/`) ? pathname.slice(HR_PATH.length + 1).split("/")[0] : "";
  return HR_SECTIONS.some((row) => row.key === match) ? (match as HrSectionKey) : null;
}

// --- من يرى أي قسم: الأقسام المبنية تتبع بادئة رموزها، و«قريباً» للمدير العام فقط ---
export const HR_SECTION_PREFIXES: Partial<Record<HrSectionKey, string[]>> = {
  personal: ["hr."], documents: ["hr."], education: ["hr."],
  thanks: ["commendations."], activities: ["activities."], leaves: ["leaves."],
};

export function hrSectionsFor(codes: Iterable<string> | null | undefined, superuser = false) {
  const held = [...(codes ?? [])];
  return HR_SECTIONS.filter(({ key }) => superuser || (HR_SECTION_PREFIXES[key] ?? []).some((prefix) => held.some((code) => code.startsWith(prefix))));
}

/** روابط الموارد البشرية الجانبية: لا يظهر رابط إلا لمن يملك صلاحيته (المطّلع يقرأ فقط). */
export function hrLinksFor(permissions: ReadonlySet<string> | null, superuser: boolean) {
  const holds = (code: string) => superuser || (permissions?.has(code) ?? false);
  return { changes: holds("hr.approve_personal_record"), policy: holds("hr.manage_profile_policy"), roles: superuser };
}
