import { isRich } from "@/lib/fonts";

// عرض نص الكتاب: المنسّق كما صُمّم (نظّفه الخادم قبل الحفظ)، والقديم نصاً عادياً بأسطره
export default function RichText({ value, className }: { value: string; className?: string }) {
  if (!value) return null;
  if (!isRich(value)) return <p className={className} style={{ whiteSpace: "pre-wrap", margin: 0 }}>{value}</p>;
  return <div className={`rich-text ${className ?? ""}`} dangerouslySetInnerHTML={{ __html: value }} />;
}
