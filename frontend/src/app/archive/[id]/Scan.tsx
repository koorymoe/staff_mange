"use client";

import { ArrowDown, ArrowUp, Check, FileScan, KeyRound, LoaderCircle, Plug, RefreshCcw, RotateCw, ScanLine, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { newRequestId } from "@/lib/archive";
import {
  resumable, SCANNER_URL, scanDetails, scanner, type Capabilities, type Device, type Page, type ScanSettings, type ScannerError, type Session,
} from "@/lib/scanner";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import { fill, type Content } from "../shared";

/** يرفع الـ PDF النهائي إلى صاحب المعالج (كتاب أرشيف، مستند مخزني…): null عند النجاح، أو رسالة الخطأ. */
export type ScanUpload = (file: File, uploadId: string, details: Record<string, unknown>) => Promise<string | null>;
import scan from "./scan.module.css";

type Step = "connect" | "setup" | "pages" | "review" | "done";

/** معالج المسح الضوئي: الاتصال والاقتران ← الجهاز والإعدادات ← الصفحات ← المعاينة النهائية ← الإرفاق.
 * عام: sessionKey يميّز الجلسة المستأنفة، وfileName اسم الملف، وupload يرفعه حيث يلزم (الأرشيف، المخزن…). */
export default function ScanWizard({ sessionKey, fileName, texts, upload, onClose, onAttached }: {
  sessionKey: string; fileName: string; texts: Content["scan"]; upload: ScanUpload; onClose: () => void; onAttached: () => void;
}) {
  const [step, setStep] = useState<Step>("connect");
  const [problem, setProblem] = useState<ScannerError | "UPLOAD" | null>(null);
  const [uploadMessage, setUploadMessage] = useState("");
  const [busy, setBusy] = useState<string | null>(null);
  const [code, setCode] = useState("");
  const [paired, setPaired] = useState(false);
  const [devices, setDevices] = useState<Device[]>([]);
  const [device, setDevice] = useState("");
  const [caps, setCaps] = useState<Capabilities | null>(null);
  const [settings, setSettings] = useState<ScanSettings>({ dpi: 200, color: "gray", paper: "A4", source: "flatbed", duplex: false });
  const [session, setSession] = useState<Session | null>(null);
  const [thumbs, setThumbs] = useState<Record<string, string>>({});
  // uploadId ثابت لكل PDF نهائي: إعادة المحاولة بعد انقطاع تعيد المرفق نفسه بدل رفض «مكرر».
  const [pdf, setPdf] = useState<{ url: string; blob: Blob; pages: number; uploadId: string } | null>(null);
  const urls = useRef<string[]>([]);

  const remember = (url: string) => { urls.current.push(url); return url; };
  useEffect(() => () => urls.current.forEach((url) => URL.revokeObjectURL(url)), []);

  // --- الحالة والاقتران والأجهزة ---
  const connect = useCallback(async () => {
    setBusy("connect");
    setProblem(null);
    const status = await scanner.status();
    if (!status.ok) {
      setBusy(null);
      return setProblem(status.error);
    }
    setPaired(status.data.paired);
    if (!status.data.paired) {
      setBusy(null);
      return setProblem("NOT_PAIRED");
    }
    const saved = resumable.get(sessionKey);
    if (saved) {
      const found = await scanner.session(saved);
      if (found.ok) {
        setSession(found.data);
        setSettings(found.data.settings);
        setDevice(found.data.device);
        setBusy(null);
        setStep("pages");
        return;
      }
      resumable.set(sessionKey, null);
    }
    const list = await scanner.devices();
    setBusy(null);
    if (!list.ok) return setProblem(list.error);
    setDevices(list.data.devices);
    if (!list.data.devices.length) return setProblem("NO_DEVICE");
    setDevice((current) => current || list.data.devices[0].id);
    setStep("setup");
  }, [sessionKey]);

  useEffect(() => {
    const timer = window.setTimeout(() => void connect(), 0);
    return () => window.clearTimeout(timer);
  }, [connect]);

  useEffect(() => {
    if (!device || step !== "setup") return;
    let live = true;
    void scanner.capabilities(device).then((result) => {
      if (!live) return;
      if (!result.ok) return setProblem(result.error);
      setCaps(result.data);
      setSettings((current) => ({
        dpi: result.data.resolutions.includes(current.dpi) ? current.dpi : result.data.resolutions[0],
        color: result.data.colors.includes(current.color) ? current.color : result.data.colors[0],
        paper: result.data.papers.includes(current.paper) ? current.paper : result.data.papers[0],
        source: result.data.flatbed ? (current.source === "adf" && result.data.adf ? "adf" : "flatbed") : "adf",
        duplex: result.data.duplex && current.duplex,
      }));
    });
    return () => { live = false; };
  }, [device, step]);

  // --- صور الصفحات للمعاينة (تُجلب بالرمز، لا برابط مكشوف) ---
  useEffect(() => {
    if (!session) return;
    const missing = session.pages.filter((page) => !thumbs[page.id]);
    if (!missing.length) return;
    let live = true;
    void Promise.all(missing.map(async (page) => [page.id, await scanner.page(session.id, page.id)] as const)).then((rows) => {
      if (!live) return;
      setThumbs((current) => {
        const next = { ...current };
        for (const [id, result] of rows) if (result.ok) next[id] = remember(URL.createObjectURL(result.data));
        return next;
      });
    });
    return () => { live = false; };
  }, [session, thumbs]);

  async function pair() {
    setBusy("pair");
    const result = await scanner.pair(code);
    setBusy(null);
    if (!result.ok) return setProblem(result.error);
    setCode("");
    setPaired(true);
    void connect();
  }

  async function start() {
    setBusy("scan");
    setProblem(null);
    const opened = await scanner.open(device, settings);
    if (!opened.ok) {
      setBusy(null);
      return setProblem(opened.error);
    }
    resumable.set(sessionKey, opened.data.id);
    setSession(opened.data);
    setStep("pages");
    await run(opened.data.id);
  }

  async function run(id: string, replace?: string) {
    setBusy(replace ? `rescan-${replace}` : "scan");
    setProblem(null);
    const result = await scanner.scan(id, replace);
    setBusy(null);
    if (!result.ok) {
      if (result.session) setSession(result.session); // ما مُسح قبل الخطأ يبقى
      return setProblem(result.error);
    }
    setSession(result.data);
    setPdf(null);
  }

  async function arrange(change: { order?: string[]; rotate?: Record<string, number> }) {
    if (!session) return;
    const result = await scanner.arrange(session.id, change);
    if (!result.ok) return setProblem(result.error);
    setSession(result.data);
    setPdf(null);
  }

  async function remove(page: Page) {
    if (!session) return;
    const result = await scanner.remove(session.id, page.id);
    if (!result.ok) return setProblem(result.error);
    setSession(result.data);
    setPdf(null);
  }

  function move(index: number, by: number) {
    if (!session) return;
    const order = session.pages.map((page) => page.id);
    const [item] = order.splice(index, 1);
    order.splice(index + by, 0, item);
    void arrange({ order });
  }

  async function review() {
    if (!session) return;
    setBusy("pdf");
    setProblem(null);
    const result = await scanner.pdf(session.id);
    setBusy(null);
    if (!result.ok) return setProblem(result.error);
    setPdf({ url: remember(URL.createObjectURL(result.data)), blob: result.data, pages: session.pages.length, uploadId: newRequestId() });
    setStep("review");
  }

  async function attach() {
    if (!session || !pdf) return;
    setBusy("upload");
    setProblem(null);
    const stamp = new Date().toISOString().slice(0, 16).replace(/[-:T]/g, "");
    const file = new File([pdf.blob], `scan-${fileName}-${stamp}.pdf`.replace(/[^\w.-]/g, "_"), { type: "application/pdf" });
    const failure = await upload(file, pdf.uploadId, scanDetails(session, pdf.pages));
    setBusy(null);
    if (failure !== null) {
      setUploadMessage(failure);
      return setProblem("UPLOAD"); // الجلسة تبقى محفوظة لإعادة المحاولة
    }
    await scanner.discard(session.id);
    resumable.set(sessionKey, null);
    setStep("done");
    onAttached();
  }

  async function cancel() {
    if (session) {
      await scanner.discard(session.id);
      resumable.set(sessionKey, null);
    }
    onClose();
  }

  const problemText = problem === "UPLOAD" ? `${texts.errors.UPLOAD}${uploadMessage ? ` — ${uploadMessage}` : ""}` : problem ? texts.errors[problem] ?? texts.errors.INTERNAL : "";
  const steps: Exclude<Step, "done">[] = ["connect", "setup", "pages", "review"];

  return (
    <div className={scan.wizard}>
      <ol className={scan.steps}>
        {steps.map((key, index) => (
          <li key={key} data-state={step === key ? "now" : steps.indexOf(step as Exclude<Step, "done">) > index || step === "done" ? "done" : undefined}>
            <span>{steps.indexOf(step as Exclude<Step, "done">) > index || step === "done" ? <Check size={12} aria-hidden /> : index + 1}</span>{texts.steps[key]}
          </li>
        ))}
      </ol>

      {problem ? (
        <div className={scan.problem} role="alert">
          <strong>{problemText}</strong>
          {problem === "UNAVAILABLE" ? <span>{texts.help.unavailable}</span> : null}
          {problem === "ORIGIN_NOT_ALLOWED" ? <span>{fill(texts.help.origin, { origin: typeof window === "undefined" ? "" : window.location.origin })}</span> : null}
          {problem === "NO_DEVICE" ? <span>{texts.help.noDevice}</span> : null}
          {["UNAVAILABLE", "NO_DEVICE", "ORIGIN_NOT_ALLOWED"].includes(problem) ? (
            <button type="button" className={forms.linkButton} onClick={() => void connect()}><RefreshCcw size={14} aria-hidden /> {texts.retry}</button>
          ) : null}
        </div>
      ) : null}

      {step === "connect" ? (
        <section className={scan.panel}>
          {busy === "connect" ? <p className={forms.hint}><LoaderCircle className={shell.spinner} size={16} aria-hidden /> {texts.connecting}</p> : null}
          {problem === "NOT_PAIRED" || problem === "PAIRING_REFUSED" || (!paired && problem === null && busy === null) ? (
            <div className={scan.pair}>
              <Plug size={22} aria-hidden />
              <p>{texts.pairHint}</p>
              <button type="button" className={shell.secondaryButton}
                onClick={() => window.open(`${SCANNER_URL}/v1/pair/code`, "_blank", "noopener,noreferrer,width=520,height=420")}>
                <KeyRound size={16} aria-hidden /> {texts.showCode}
              </button>
              <input value={code} inputMode="numeric" dir="ltr" placeholder="00000000" autoComplete="off"
                onChange={(event) => setCode(event.target.value.replace(/[٠-٩]/g, (d) => String("٠١٢٣٤٥٦٧٨٩".indexOf(d))).replace(/\D/g, "").slice(0, 8))} />
              <button type="button" className={forms.primaryButton} disabled={code.length !== 8 || busy !== null} onClick={() => void pair()}>{texts.pair}</button>
            </div>
          ) : null}
        </section>
      ) : null}

      {step === "setup" ? (
        <section className={scan.panel}>
          <div className={styles.formGrid}>
            <label className={styles.field}>{texts.device}
              <select value={device} onChange={(event) => { setDevice(event.target.value); setCaps(null); }}>
                {devices.map((row) => <option key={row.id} value={row.id}>{row.name}{row.manufacturer ? ` — ${row.manufacturer}` : ""} ({row.connector.toUpperCase()})</option>)}
              </select>
            </label>
            {caps ? (
              <>
                <label className={styles.field}>{texts.dpi}
                  <select value={settings.dpi} onChange={(event) => setSettings({ ...settings, dpi: Number(event.target.value) })}>
                    {caps.resolutions.map((value) => <option key={value} value={value}>{value} DPI</option>)}
                  </select>
                </label>
                <label className={styles.field}>{texts.color}
                  <select value={settings.color} onChange={(event) => setSettings({ ...settings, color: event.target.value })}>
                    {caps.colors.map((value) => <option key={value} value={value}>{texts.colors[value as "color"] ?? value}</option>)}
                  </select>
                </label>
                <label className={styles.field}>{texts.paper}
                  <select value={settings.paper} onChange={(event) => setSettings({ ...settings, paper: event.target.value })}>
                    {caps.papers.map((value) => <option key={value} value={value}>{value === "auto" ? texts.auto : value}</option>)}
                  </select>
                </label>
                <label className={styles.field}>{texts.source}
                  <select value={settings.source} onChange={(event) => setSettings({ ...settings, source: event.target.value as ScanSettings["source"], duplex: false })}>
                    {caps.flatbed ? <option value="flatbed">{texts.flatbed}</option> : null}
                    {caps.adf ? <option value="adf">{texts.adf}</option> : null}
                  </select>
                </label>
                {caps.duplex && settings.source === "adf" ? (
                  <label className={styles.check}><input type="checkbox" checked={settings.duplex} onChange={(event) => setSettings({ ...settings, duplex: event.target.checked })} /> {texts.duplex}</label>
                ) : null}
              </>
            ) : <p className={forms.hint}><LoaderCircle className={shell.spinner} size={16} aria-hidden /> {texts.reading}</p>}
          </div>
        </section>
      ) : null}

      {step === "pages" && session ? (
        <section className={scan.panel}>
          <p className={forms.hint}>{fill(texts.pageCount, { n: session.pages.length })} · {settings.dpi} DPI · {texts.colors[settings.color as "color"] ?? settings.color}{settings.source === "adf" ? ` · ${texts.adf}` : ""}</p>
          {!session.pages.length ? <div className={scan.empty}><FileScan size={36} aria-hidden />{texts.noPages}</div> : (
            <ol className={scan.grid}>
              {session.pages.map((page, index) => (
                <li key={page.id} className={scan.page}>
                  <div className={scan.thumb}>
                    {thumbs[page.id] ? (
                      // eslint-disable-next-line @next/next/no-img-element -- صورة مؤقتة من الخدمة المحلية
                      <img src={thumbs[page.id]} alt={fill(texts.pageN, { n: index + 1 })} style={{ transform: `rotate(${page.rotation}deg)` }} />
                    ) : <LoaderCircle className={shell.spinner} size={18} aria-hidden />}
                    {busy === `rescan-${page.id}` ? <span className={scan.overlay}><LoaderCircle className={shell.spinner} size={20} aria-hidden /></span> : null}
                  </div>
                  <span className={scan.number}>{index + 1}</span>
                  <div className={scan.tools}>
                    <button type="button" title={texts.up} aria-label={texts.up} disabled={index === 0} onClick={() => move(index, -1)}><ArrowUp size={14} /></button>
                    <button type="button" title={texts.down} aria-label={texts.down} disabled={index === session.pages.length - 1} onClick={() => move(index, 1)}><ArrowDown size={14} /></button>
                    <button type="button" title={texts.rotate} aria-label={texts.rotate} onClick={() => void arrange({ rotate: { [page.id]: (page.rotation + 90) % 360 } })}><RotateCw size={14} /></button>
                    <button type="button" title={texts.rescan} aria-label={texts.rescan} disabled={busy !== null} onClick={() => void run(session.id, page.id)}><ScanLine size={14} /></button>
                    <button type="button" title={texts.remove} aria-label={texts.remove} onClick={() => void remove(page)}><Trash2 size={14} /></button>
                  </div>
                </li>
              ))}
            </ol>
          )}
        </section>
      ) : null}

      {step === "review" && pdf ? (
        <section className={scan.panel}>
          <p className={forms.hint}>{fill(texts.reviewHint, { n: pdf.pages, size: `${Math.max(1, Math.round(pdf.blob.size / 1024))} KB` })}</p>
          <iframe className={scan.preview} src={pdf.url} title={texts.steps.review} />
        </section>
      ) : null}

      {step === "done" ? <div className={scan.empty}><Check size={36} aria-hidden />{texts.attached}</div> : null}

      <div className={styles.formActions}>
        {step === "done" ? (
          <button type="button" className={forms.primaryButton} onClick={onClose}>{texts.close}</button>
        ) : (
          <>
            <button type="button" className={forms.linkButton} disabled={busy === "upload"} onClick={() => void cancel()}><X size={15} aria-hidden /> {session ? texts.cancelSession : texts.close}</button>
            {step === "setup" ? (
              <button type="button" className={forms.primaryButton} disabled={!caps || busy !== null} onClick={() => void start()}>
                {busy === "scan" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <ScanLine size={16} aria-hidden />} {texts.start}
              </button>
            ) : null}
            {step === "pages" && session ? (
              <>
                <button type="button" className={shell.secondaryButton} disabled={busy !== null} onClick={() => void run(session.id)}>
                  {busy === "scan" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <ScanLine size={16} aria-hidden />} {texts.more}
                </button>
                <button type="button" className={forms.primaryButton} disabled={!session.pages.length || busy !== null} onClick={() => void review()}>
                  {busy === "pdf" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <FileScan size={16} aria-hidden />} {texts.toReview}
                </button>
              </>
            ) : null}
            {step === "review" ? (
              <>
                <button type="button" className={shell.secondaryButton} disabled={busy !== null} onClick={() => setStep("pages")}>{texts.back}</button>
                <button type="button" className={forms.primaryButton} disabled={busy !== null} onClick={() => void attach()}>
                  {busy === "upload" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Check size={16} aria-hidden />} {texts.attach}
                </button>
              </>
            ) : null}
          </>
        )}
      </div>
    </div>
  );
}
