"use client";

import { LoaderCircle, Printer, X } from "lucide-react";
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { academicApi, type AcademicSummary } from "@/lib/academic";
import {
  documentsApi, educationApi, fullName, hrApi, serviceLength,
  type PersonalDocument, type ProfileSummary, type Qualification, type RecordResponse, type SelfMode,
} from "@/lib/hr";

// --- نموذج طباعة رسمي للملف الوظيفي: كل الأقسام بصفحة واحدة، ويحترم ما يُسمح بعرضه.
// اختيار الطابعة أو «حفظ كـ PDF» يتم من نافذة الطباعة نفسها (المتصفح لا يكشف قائمة الطابعات للمواقع). ---

type Data = {
  record: RecordResponse | null; summary: ProfileSummary | null; documents: PersonalDocument[]; qualifications: Qualification[];
  academic: AcademicSummary | null; photo: string | null;
};

const TYPES: Record<string, string> = { permanent: "ملاك دائم", contract: "عقد", daily: "أجر يومي", external: "محاضر خارجي" };
const STATUS: Record<string, string> = { VERIFIED: "موثّقة", PENDING: "قيد المراجعة", REJECTED: "مرفوضة" };

export default function ProfilePrint({ userId, collegeName, onClose }: { userId: number | "me"; collegeName: string; onClose: () => void }) {
  const [data, setData] = useState<Data | null>(null);

  useEffect(() => {
    let live = true;
    let url: string | null = null;
    void Promise.all([
      userId === "me" ? hrApi.mine() : hrApi.record(userId), hrApi.summary(userId), documentsApi.list(userId), educationApi.list(userId),
      academicApi.summary(userId),
    ]).then(async ([record, summary, documents, qualifications, academic]) => {
      const docs = documents.ok ? documents.data.results : [];
      const photoDoc = docs.find((doc) => doc.kind === "personal_photo" && doc.has_file && doc.verification_status === "VERIFIED")
        ?? docs.find((doc) => doc.kind === "personal_photo" && doc.has_file);
      if (photoDoc) {
        const file = await documentsApi.file(userId, photoDoc.id);
        if (file.ok && file.data.blob.type.startsWith("image/")) url = URL.createObjectURL(file.data.blob);
      }
      if (!live) return;
      setData({
        record: record.ok ? record.data : null, summary: summary.ok ? summary.data : null, documents: docs,
        qualifications: qualifications.ok ? qualifications.data.results : [], academic: academic.ok ? academic.data : null, photo: url,
      });
    });
    document.body.classList.add("printing-sheet");
    const escape = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    document.addEventListener("keydown", escape);
    return () => {
      live = false;
      if (url) URL.revokeObjectURL(url);
      document.body.classList.remove("printing-sheet");
      document.removeEventListener("keydown", escape);
    };
  }, [userId, onClose]);

  const record = data?.record?.record ?? null;
  const modes = data?.record?.sections;
  // للموظف على ملفه: ما أخفته السياسة لا يُطبع. الحالة الصحية لا تُطبع أبداً (بيانات حساسة).
  const shown = (key: string) => !modes || (modes as Record<string, SelfMode>)[key] !== "hidden";
  const date = (value: string | null | undefined) => (value ? new Intl.DateTimeFormat("ar-IQ-u-nu-latn", { dateStyle: "long" }).format(new Date(value)) : "—");
  const service = serviceLength(record?.appointment_date);
  const join = (...parts: (string | null | undefined)[]) => parts.filter(Boolean).join(" ") || "—";

  return createPortal(
    <div className="print-sheet" dir="rtl" role="dialog" aria-modal="true" aria-label="طباعة الملف الوظيفي">
      <div className="print-toolbar">
        <p>اختر الطابعة أو «حفظ كـ PDF» من نافذة الطباعة التي تنفتح.</p>
        <button type="button" className="print-primary" disabled={!data} onClick={() => window.print()}>
          {data ? <Printer size={16} aria-hidden /> : <LoaderCircle size={16} className="print-spin" aria-hidden />} طباعة / حفظ PDF
        </button>
        <button type="button" onClick={onClose}><X size={16} aria-hidden /> إغلاق</button>
      </div>

      {data ? (
        <article className="print-page">
          <header className="print-head">
            <div>
              <strong>{collegeName}</strong>
              <span>الموارد البشرية — الملف الوظيفي</span>
            </div>
            <div className="print-photo">{/* eslint-disable-next-line @next/next/no-img-element -- صورة محمية كـ blob */}
              {data.photo ? <img src={data.photo} alt="" /> : <span>صورة</span>}</div>
          </header>
          <h1>{fullName(record, "ar") || "—"}</h1>
          <p className="print-meta">{fullName(record, "en")}{data.summary ? ` · نسبة اكتمال الملف ${data.summary.completeness.percent}%` : ""} · تاريخ الطباعة {date(new Date().toISOString())}</p>

          <section>
            <h2>البيانات الشخصية</h2>
            <dl>
              {shown("names") ? <><dt>الاسم واللقب</dt><dd>{fullName(record, "ar") || "—"}</dd></> : null}
              {shown("mother") ? <><dt>اسم الأم</dt><dd>{join(record?.mother_first_name_ar, record?.mother_second_name_ar, record?.mother_third_name_ar)}</dd></> : null}
              {shown("birth") ? <>
                <dt>تاريخ الميلاد</dt><dd>{date(record?.birth_date)}</dd>
                <dt>محل الولادة</dt><dd>{join(record?.birth_governorate?.name_ar, record?.birth_district?.name_ar)}</dd>
              </> : null}
            </dl>
          </section>

          {shown("employment") ? (
            <section>
              <h2>البيانات الوظيفية</h2>
              <dl>
                <dt>العنوان الوظيفي</dt><dd>{record?.job_title || "—"}</dd>
                <dt>نوع التعيين</dt><dd>{record?.employment_type ? TYPES[record.employment_type] : "—"}</dd>
                <dt>تاريخ التعيين</dt><dd>{date(record?.appointment_date)}</dd>
                <dt>مدة الخدمة</dt><dd>{service ? `${service.years} سنة و${service.months} شهر` : "—"}</dd>
                <dt>الدرجة / المرحلة</dt><dd>{record?.job_grade ? `${record.job_grade} / ${record.grade_step ?? "—"}` : "—"}</dd>
              </dl>
              {data.summary?.positions.length ? (
                <table>
                  <thead><tr><th>المنصب</th><th>الوحدة</th><th>الصفة</th><th>منذ</th></tr></thead>
                  <tbody>{data.summary.positions.map((row, index) => (
                    <tr key={index}><td>{row.position}</td><td>{row.unit}</td><td>{row.type}</td><td>{date(row.since)}</td></tr>
                  ))}</tbody>
                </table>
              ) : null}
            </section>
          ) : null}

          {shown("qualifications") && data.qualifications.length ? (
            <section>
              <h2>الشهادات الدراسية</h2>
              <table>
                <thead><tr><th>الشهادة</th><th>التخصص</th><th>الجامعة</th><th>سنة التخرج</th><th>الحالة</th></tr></thead>
                <tbody>{data.qualifications.map((row) => (
                  <tr key={row.id}><td>{row.degree_label}</td><td>{join(row.general_specialization, row.specific_specialization ? `/ ${row.specific_specialization}` : "")}</td>
                    <td>{join(row.institution_name || row.university, row.college ? `- ${row.college}` : "")}</td><td>{row.graduation_year ?? "—"}</td><td>{row.status_label}</td></tr>
                ))}</tbody>
              </table>
            </section>
          ) : null}

          {data.academic ? (
            <section>
              <h2>التطوير الأكاديمي</h2>
              <dl>
                {shown("teaching") ? <><dt>الخبرة التدريسية (موثّقة)</dt><dd>{data.academic.teaching.verified_years} سنة من {data.academic.teaching.recorded_years} مسجّلة</dd></> : null}
                {shown("research") ? <><dt>البحوث المنشورة</dt><dd>{data.academic.research.published} (موثّق {data.academic.research.verified})</dd></> : null}
                {shown("training") ? <><dt>الدورات</dt><dd>{data.academic.training.count} بـ {data.academic.training.hours} ساعة (موثّق {data.academic.training.verified})</dd></> : null}
                {shown("supervision") ? <><dt>الإشراف</dt><dd>جارٍ {data.academic.supervision.ongoing} · منجز {data.academic.supervision.completed}</dd></> : null}
              </dl>
            </section>
          ) : null}

          {shown("documents") && data.documents.length ? (
            <section>
              <h2>الوثائق</h2>
              <table>
                <thead><tr><th>الوثيقة</th><th>الرقم</th><th>تاريخ النفاذ</th><th>التوثيق</th></tr></thead>
                <tbody>{data.documents.filter((doc) => doc.kind !== "personal_photo").map((doc) => (
                  <tr key={doc.id}><td>{doc.title || doc.kind_label}</td><td>{doc.number || "—"}</td><td>{doc.expiry_date ? date(doc.expiry_date) : "—"}</td>
                    <td>{STATUS[doc.verification_status] ?? doc.verification_status}</td></tr>
                ))}</tbody>
              </table>
            </section>
          ) : null}

          <footer className="print-sign">
            <div><span>توقيع الموظف</span></div>
            <div><span>مسؤول الموارد البشرية</span></div>
            <div><span>الختم</span></div>
          </footer>
        </article>
      ) : <p className="print-wait">جارٍ تجهيز الملف للطباعة…</p>}
    </div>,
    document.body,
  );
}
