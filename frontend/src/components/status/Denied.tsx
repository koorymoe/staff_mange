import { ShieldCheck } from "lucide-react";
import shell from "@/app/home.module.css";

// رسالة «لا صلاحية» الموحّدة لكل الصفحات؛ الخادم يرفض البيانات على كل حال، وهذه تشرح للمستخدم بدل صفحة فارغة.
export default function Denied({ text }: { text: string }) {
  return (
    <div className={`${shell.panel} ${shell.denied}`} role="alert">
      <ShieldCheck size={28} strokeWidth={1.6} aria-hidden />
      <p>{text}</p>
    </div>
  );
}
