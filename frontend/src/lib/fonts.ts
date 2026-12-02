// --- خطوط الكتب الرسمية: الأربعة الأولى مضمّنة في النظام (تعمل بلا إنترنت)، والباقي «من الجهاز» إن كان منصّباً ---
// يطابق قائمة الخادم (apps/archive/services/printing.py FONTS).

export type FontChoice = { key: string; label: string; stack: string; embedded: boolean };

export const FONTS: FontChoice[] = [
  { key: "Amiri", label: "أميري (Amiri)", stack: "'Amiri', serif", embedded: true },
  { key: "Noto Naskh Arabic", label: "نسخ (Noto Naskh)", stack: "'Noto Naskh Arabic', serif", embedded: true },
  { key: "Noto Kufi Arabic", label: "كوفي (Noto Kufi)", stack: "'Noto Kufi Arabic', sans-serif", embedded: true },
  { key: "Cairo", label: "القاهرة (Cairo)", stack: "'Cairo', sans-serif", embedded: true },
  { key: "Simplified Arabic", label: "Simplified Arabic — من الجهاز", stack: "'Simplified Arabic', 'Amiri', serif", embedded: false },
  { key: "Traditional Arabic", label: "Traditional Arabic — من الجهاز", stack: "'Traditional Arabic', 'Amiri', serif", embedded: false },
  { key: "Arial", label: "Arial — من الجهاز", stack: "Arial, sans-serif", embedded: false },
  { key: "Times New Roman", label: "Times New Roman — من الجهاز", stack: "'Times New Roman', serif", embedded: false },
];

export const fontStack = (key: string) => FONTS.find((font) => font.key === key)?.stack ?? "inherit";

// النص المنسّق يبدأ بوسم كتلة (نفس فحص الخادم)؛ غيره نص عادي قديم
export const isRich = (text: string) => /^\s*<(p|h[1-3]|ul|ol|table|div|blockquote|hr)[\s>]/i.test(text);

const escapeHtml = (text: string) => text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

// النص القديم يتحوّل إلى فقرات عند فتحه في المحرر
export const toRich = (text: string) => (!text ? "" : isRich(text) ? text
  : text.split("\n").map((line) => `<p>${escapeHtml(line)}</p>`).join(""));
