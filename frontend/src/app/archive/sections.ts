import { ChartColumn, Inbox, LayoutDashboard, Library, MapPinned, Search, Settings2, type LucideIcon } from "lucide-react";

// --- أقسام «إدارة الأرشفة»: تبويبات الصفحات وعناصر القائمة المنسدلة في الشريط الجانبي من مصدر واحد ---

export const ARCHIVE_PATH = "/archive";

export type ArchiveSectionKey = "overview" | "map" | "letters" | "referrals" | "search" | "reports" | "settings";

/** need: الرموز التي يكفي أحدها لإظهار القسم؛ فارغة = لكل مستخدم (الخادم يقرر ما يظهر). */
export const ARCHIVE_SECTIONS: { key: ArchiveSectionKey; icon: LucideIcon; href: string; need: string[] }[] = [
  { key: "overview", icon: LayoutDashboard, href: ARCHIVE_PATH, need: [] },
  { key: "map", icon: MapPinned, href: `${ARCHIVE_PATH}/map`, need: ["archive.view_letter"] },
  { key: "letters", icon: Library, href: `${ARCHIVE_PATH}/letters`, need: ["archive.view_letter", "archive.register_incoming", "archive.register_outgoing"] },
  { key: "referrals", icon: Inbox, href: `${ARCHIVE_PATH}/referrals`, need: [] },
  { key: "search", icon: Search, href: `${ARCHIVE_PATH}/search`, need: [] },
  { key: "reports", icon: ChartColumn, href: `${ARCHIVE_PATH}/reports`, need: ["archive.view_reports"] },
  { key: "settings", icon: Settings2, href: `${ARCHIVE_PATH}/settings`, need: ["archive.manage_settings", "archive.manage_parties"] },
];

export function archiveSectionsFor(codes: Iterable<string> | null | undefined, superuser = false) {
  const held = new Set(codes ?? []);
  return ARCHIVE_SECTIONS.filter((row) => superuser || !row.need.length || row.need.some((code) => held.has(code)));
}

/** القسم الحالي من المسار: كتاب (/archive/12) أو كتاب جديد يتبعان «الكتب». */
export function archiveSectionFromPath(pathname: string): ArchiveSectionKey | null {
  if (pathname !== ARCHIVE_PATH && !pathname.startsWith(`${ARCHIVE_PATH}/`)) return null;
  if (pathname === ARCHIVE_PATH) return "overview";
  const match = ARCHIVE_SECTIONS.find((row) => row.href !== ARCHIVE_PATH && pathname.startsWith(row.href));
  return match ? match.key : "letters";
}
