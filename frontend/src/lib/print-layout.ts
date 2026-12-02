import { api } from "./api.ts";

// --- قوالب ورقة طباعة كتب الأرشيف (يتحقق الخادم من كل قيمة) ---

export const PRINT_FIELDS = ["registry_number", "direction", "letter_date", "received_or_issued_on", "external_reference", "party",
  "letter_type", "category", "owning_unit", "confidentiality"] as const;
export type PrintField = (typeof PRINT_FIELDS)[number];
export type Side = "right" | "center" | "left";

export type LayoutConfig = {
  paper: "A4" | "A5";
  font_size: number;
  font_family: string;
  line_height: string;
  margin_mm: number;
  accent: string;
  logo: { show: boolean; position: Side; size: number };
  header: { right: string; center: string; left: string; show_college: boolean };
  qr: { show: boolean; position: "right" | "left"; size: number; caption: string };
  footer: string;
  watermark: boolean;
  show_files: boolean;
  fields: PrintField[];
};
export type PrintLayout = { id: number; name: string; is_default: boolean; config: LayoutConfig; updated_at: string };
export type ResolvedLayout = { id: number | null; name: string; config: LayoutConfig };

// نفس افتراضيات الخادم (تُستعمل للمعاينة قبل وصول الرد)
export const DEFAULT_LAYOUT: LayoutConfig = {
  paper: "A4", font_size: 13, font_family: "", line_height: "1.8", margin_mm: 16, accent: "#0f4d34",
  logo: { show: true, position: "center", size: 90 },
  header: { right: "", center: "", left: "", show_college: true },
  qr: { show: true, position: "left", size: 90, caption: "امسح الرمز للتحقق من صحة الكتاب" },
  footer: "", watermark: true, show_files: true, fields: [...PRINT_FIELDS],
};

const URL = "/api/archive/settings/print-layouts/";
export const printLayoutsApi = {
  list: () => api.get<{ results: PrintLayout[]; defaults: LayoutConfig; fields: PrintField[] }>(URL),
  create: (name: string, config: LayoutConfig, isDefault: boolean) =>
    api.post<PrintLayout>(URL, { name, config, is_default: isDefault }),
  update: (id: number, name: string, config: LayoutConfig, isDefault: boolean) =>
    api.put<PrintLayout>(`${URL}${id}/`, { name, config, is_default: isDefault }),
  remove: (id: number) => api.delete(`${URL}${id}/`),
};
