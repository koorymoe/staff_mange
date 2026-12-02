"use client";

import { BriefcaseBusiness, Camera, CircleCheck, Download, ImagePlus, LoaderCircle, Printer, UserRound } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { documentsApi, hrApi } from "@/lib/hr";
import { PageBanner } from "./DocumentsHome";
import styles from "./personal.module.css";

// --- رأس «المعلومات الشخصية»: الصورة (تُرفع من المعرض أو الكاميرا)، الاسم والمنصب، الاكتمال، والأدوات ---

export default function PersonalHeader({ locale, photo, name, jobTitle, pills, onPrint, onPhotoChanged }: {
  locale: Locale; photo: string | null; name: string; jobTitle: string; pills: string[];
  onPrint: () => void; onPhotoChanged: () => void;
}) {
  const ar = locale === "ar";
  const [summary, setSummary] = useState<{ percent: number; unit: string } | null>(null);
  const [menu, setMenu] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState("");
  const gallery = useRef<HTMLInputElement>(null);
  const [shooting, setShooting] = useState(false);

  useEffect(() => {
    let live = true;
    void hrApi.summary("me").then((result) => {
      if (!live || !result.ok) return;
      const unit = result.data.memberships.find((row) => row.primary)?.unit ?? result.data.memberships[0]?.unit ?? "";
      setSummary({ percent: result.data.completeness.percent, unit });
    });
    return () => { live = false; };
  }, []);

  // الصورة الشخصية تُحفظ كوثيقة «صورة شخصية»، وتنتظر التوثيق مثل باقي الوثائق.
  async function upload(file: File | undefined) {
    setMenu(false);
    if (!file) return;
    if (!file.type.startsWith("image/")) return setError(ar ? "اختر صورة (JPG أو PNG)." : "Pick an image (JPG or PNG).");
    setUploading(true);
    setError("");
    const result = await documentsApi.create("me", {
      kind: "personal_photo", title: "", number: "", issuer: "", issuing_institution: null,
      issue_date: null, expiry_date: null, qualification: null, notes: "",
    }, file);
    setUploading(false);
    if (!result.ok) return setError(ar ? "تعذّر رفع الصورة. إذا ما عندچ صلاحية إضافة وثائق اطلبيها من الموارد البشرية." : "Could not upload the photo.");
    onPhotoChanged();
  }

  const percent = summary?.percent ?? 0;
  const line = [jobTitle, summary?.unit].filter(Boolean).join(" – ");

  return (
    <div className={styles.block}>
      <PageBanner title={name} subtitle={line || (ar ? "المعلومات الشخصية" : "Personal information")} media={(
        <span className={styles.bannerAvatar}>
          {/* eslint-disable-next-line @next/next/no-img-element -- صورة محمية تُجلب كـ blob */}
          {photo ? <img src={photo} alt="" /> : <UserRound size={52} strokeWidth={1.4} aria-hidden />}
          <button type="button" className={styles.camera} aria-label={ar ? "تغيير الصورة" : "Change photo"} aria-expanded={menu}
            onClick={() => setMenu((open) => !open)} disabled={uploading}>
            {uploading ? <LoaderCircle size={18} className={styles.spin} aria-hidden /> : <Camera size={18} aria-hidden />}
          </button>
        </span>
      )} />
      <input ref={gallery} type="file" accept="image/jpeg,image/png" hidden onChange={(event) => { void upload(event.target.files?.[0]); event.target.value = ""; }} />
      {menu ? (
        <div className={styles.photoChoices} role="menu">
          <button type="button" role="menuitem" onClick={() => gallery.current?.click()}><ImagePlus size={16} aria-hidden /> {ar ? "من المعرض" : "From gallery"}</button>
          <button type="button" role="menuitem" onClick={() => { setMenu(false); setShooting(true); }}><Camera size={16} aria-hidden /> {ar ? "من الكاميرا" : "Take a photo"}</button>
        </div>
      ) : null}
      {error ? <small className={styles.error} role="alert">{error}</small> : null}

      <section className={styles.strip} aria-label={name}>
        {pills.length ? (
          <div className={styles.pills}>
            {pills.map((pill, index) => (
              <span key={pill} data-tone={index % 2 ? "green" : "gold"}>
                {index % 2 ? <UserRound size={14} aria-hidden /> : <BriefcaseBusiness size={14} aria-hidden />} {pill}
              </span>
            ))}
          </div>
        ) : <span />}
        <div className={styles.stripRate}>
          <span className={styles.ring} style={{ "--p": `${percent}%` } as React.CSSProperties}><b>{percent}%</b></span>
          <div>
            <strong>{ar ? "اكتمال الملف" : "Profile completeness"}</strong>
            <small><CircleCheck size={13} aria-hidden /> {percent >= 80 ? (ar ? "جودة البيانات ممتازة" : "Excellent data") : (ar ? "أكمل البيانات الناقصة" : "Complete the missing data")}</small>
          </div>
        </div>
        <div className={styles.stripTools}>
          <button type="button" onClick={onPrint}><Download size={16} aria-hidden /> {ar ? "تصدير" : "Export"}</button>
          <button type="button" onClick={onPrint}><Printer size={16} aria-hidden /> {ar ? "طباعة" : "Print"}</button>
        </div>
      </section>
      {shooting ? <CameraShot locale={locale} onClose={() => setShooting(false)} onShot={(file) => { setShooting(false); void upload(file); }} /> : null}
    </div>
  );
}

// --- تصوير مباشر من كاميرا الجهاز (الكمبيوتر أو الموبايل) ---

function CameraShot({ locale, onClose, onShot }: { locale: Locale; onClose: () => void; onShot: (file: File) => void }) {
  const ar = locale === "ar";
  const video = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState("");
  const unsupported = typeof navigator !== "undefined" && !navigator.mediaDevices?.getUserMedia;
  const problem = unsupported ? (ar ? "المتصفح ما يدعم الكاميرا." : "This browser has no camera support.") : failed;

  useEffect(() => {
    let stream: MediaStream | null = null;
    let live = true;
    if (!navigator.mediaDevices?.getUserMedia) return;
    void navigator.mediaDevices.getUserMedia({ video: { facingMode: "user" }, audio: false }).then((media) => {
      if (!live) return media.getTracks().forEach((track) => track.stop());
      stream = media;
      if (video.current) video.current.srcObject = media;
    }).catch(() => setFailed(ar ? "تعذّر فتح الكاميرا. اسمح للمتصفح باستخدامها، أو اختر صورة من المعرض." : "Could not open the camera."));
    return () => { live = false; stream?.getTracks().forEach((track) => track.stop()); };
  }, [ar]);

  function take() {
    const node = video.current;
    if (!node || !node.videoWidth) return;
    const canvas = document.createElement("canvas");
    canvas.width = node.videoWidth;
    canvas.height = node.videoHeight;
    canvas.getContext("2d")?.drawImage(node, 0, 0);
    canvas.toBlob((blob) => { if (blob) onShot(new File([blob], "photo.jpg", { type: "image/jpeg" })); }, "image/jpeg", 0.92);
  }

  return (
    <div className={styles.cameraBox} role="dialog" aria-modal="true" aria-label={ar ? "التصوير" : "Camera"}>
      <div className={styles.cameraPanel}>
        {problem ? <p>{problem}</p> : <video ref={video} autoPlay playsInline muted />}
        <div className={styles.cameraActions}>
          {problem ? null : <button type="button" data-primary onClick={take}><Camera size={18} aria-hidden /> {ar ? "التقاط" : "Capture"}</button>}
          <button type="button" onClick={onClose}>{ar ? "إلغاء" : "Cancel"}</button>
        </div>
      </div>
    </div>
  );
}
