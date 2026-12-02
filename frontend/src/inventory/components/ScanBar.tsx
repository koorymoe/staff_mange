"use client";

import { useEffect, useRef, useState, useSyncExternalStore } from "react";

import { Camera, CameraOff, CircleAlert, CircleCheck, ScanBarcode } from "lucide-react";

/* مسح الباركود داخل السند — اختياري تمامًا، والاختيار اليدوي يبقى كما هو.
   - سكنر USB: يكتب الرمز في الخانة ويضغط Enter وحده.
   - الكاميرا: عبر BarcodeDetector في المتصفح (كروم على الموبايل والماك)؛ إن لم يدعمه المتصفح لا يظهر زرها. */

type Detector = { detect: (source: HTMLVideoElement) => Promise<{ rawValue: string }[]> };
type DetectorClass = new (options?: { formats?: string[] }) => Detector;

const detectorClass = (): DetectorClass | null =>
  typeof window !== "undefined" && "BarcodeDetector" in window ? (window as unknown as { BarcodeDetector: DetectorClass }).BarcodeDetector : null;

export function ScanBar({ onCode, message }: { onCode: (code: string) => void; message?: { tone: "ok" | "bad"; text: string } | null }) {
  const [value, setValue] = useState("");
  const [camera, setCamera] = useState(false);
  // يُقرأ بعد التحميل فقط (لا navigator على الخادم).
  const canCamera = useSyncExternalStore(
    () => () => undefined,
    () => detectorClass() !== null && !!navigator.mediaDevices?.getUserMedia,
    () => false,
  );

  const submit = () => {
    const code = value.trim();
    if (code) onCode(code);
    setValue("");
  };

  return (
    <section className="scan-bar" aria-label="مسح الباركود">
      <div className="scan-head">
        <span className="scan-tile"><ScanBarcode size={20} aria-hidden /></span>
        <div className="scan-title">
          <strong>مسح الباركود</strong>
          <span>اختياري — وجّه قارئ الباركود إلى الخانة، أو اكتب الرمز واضغط Enter، فتُضاف المادة سطراً جديداً.</span>
        </div>
      </div>
      <div className="scan-row">
        <input
          className="scan-input"
          value={value}
          onChange={(event) => setValue(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              submit();
            }
          }}
          placeholder="0000000000000"
          aria-label="رمز الباركود"
          autoComplete="off"
          dir="ltr"
        />
        <button className="btn small" type="button" disabled={!value.trim()} onClick={submit}>إضافة</button>
        {canCamera && (
          <button className="btn small" type="button" onClick={() => setCamera((open) => !open)}>
            {camera ? <CameraOff size={15} aria-hidden /> : <Camera size={15} aria-hidden />} {camera ? "إغلاق الكاميرا" : "الكاميرا"}
          </button>
        )}
      </div>
      {message && (
        <p className={`scan-status ${message.tone === "ok" ? "ok" : "bad"}`} role="status">
          {message.tone === "ok" ? <CircleCheck size={15} aria-hidden /> : <CircleAlert size={15} aria-hidden />} {message.text}
        </p>
      )}
      {camera && <CameraScan onCode={onCode} />}
    </section>
  );
}

function CameraScan({ onCode }: { onCode: (code: string) => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const [error, setError] = useState("");
  const last = useRef({ code: "", at: 0 });
  // آخر دالة فقط، حتى لا تُعاد الكاميرا مع كل رسم للصفحة.
  const handler = useRef(onCode);
  useEffect(() => {
    handler.current = onCode;
  }, [onCode]);

  useEffect(() => {
    const Detector = detectorClass();
    if (!Detector) return;
    const detector = new Detector();
    let stream: MediaStream | null = null;
    let timer = 0;
    let stopped = false;
    navigator.mediaDevices
      .getUserMedia({ video: { facingMode: "environment" } })
      .then(async (media) => {
        if (stopped) return media.getTracks().forEach((track) => track.stop());
        stream = media;
        if (!video.current) return;
        video.current.srcObject = media;
        await video.current.play();
        const tick = async () => {
          if (stopped || !video.current) return;
          try {
            const [hit] = await detector.detect(video.current);
            const now = Date.now();
            // الملصق نفسه أمام الكاميرا لا يُحسب مرتين خلال ثانيتين.
            if (hit && (hit.rawValue !== last.current.code || now - last.current.at > 2000)) {
              last.current = { code: hit.rawValue, at: now };
              handler.current(hit.rawValue);
            }
          } catch {
            /* إطار غير مقروء: نكمل */
          }
          timer = window.setTimeout(tick, 300);
        };
        tick();
      })
      .catch(() => setError("تعذّر فتح الكاميرا (لم يُسمح بها أو لا توجد)."));
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      stream?.getTracks().forEach((track) => track.stop());
    };
  }, []);

  return (
    <div className="scan-camera">
      {error ? <p className="scan-status bad" role="alert"><CircleAlert size={15} aria-hidden /> {error}</p> : <video ref={video} muted playsInline />}
    </div>
  );
}
