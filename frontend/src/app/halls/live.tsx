"use client";

// أجزاء القاعة المرتبطة بالخادم الجديد: الصور (تُجلب بالتوكن)، شارة الحالة، ونموذج تغيير الحالة.
import { Camera, ImagePlus, Trash2 } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import type { ApiError } from "@/lib/api";
import { actionProblem, tasksApi, type OfferedAction } from "@/lib/tasks";
import { userMessage } from "@/lib/users";
import { hallsApi, type Booking, type Hall, type HallPhoto, type HallStatus } from "@/lib/halls";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import styles from "./halls.module.css";
import { errorsOf, FieldError, type Content } from "./parts";
import type { Badge } from "./week";

/** روابط محلية لصور القاعة: ملف كل صورة يُجلب بالتوكن ثم يُعرض، ويُحرَّر عند المغادرة. */
export function usePhotoUrls(photos: HallPhoto[] | undefined, limit = Infinity) {
  const [urls, setUrls] = useState<Record<number, string>>({});
  const wanted = (photos ?? []).slice().sort((a, b) => a.order - b.order || a.id - b.id).slice(0, limit);
  const key = wanted.map((photo) => photo.id).join(",");
  useEffect(() => {
    let alive = true;
    const made: string[] = [];
    void Promise.all(wanted.map(async (photo) => {
      const result = await hallsApi.photo(photo.url);
      if (!result.ok) return null;
      const url = URL.createObjectURL(result.data.blob);
      made.push(url);
      return [photo.id, url] as const;
    })).then((rows) => {
      if (alive) setUrls(Object.fromEntries(rows.filter((row) => row !== null)));
    });
    return () => {
      alive = false;
      made.forEach((url) => URL.revokeObjectURL(url));
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- تُعاد الجلب حين تتغير الصور نفسها فقط.
  }, [key]);
  return wanted.map((photo) => ({ ...photo, src: urls[photo.id] ?? null }));
}

const TONE: Record<Badge, string> = {
  busy: "busy", soon: "soon", free: "free", inactive: "busy", UNAVAILABLE: "busy", PAUSED: "soon", MAINTENANCE: "soon",
};

export function StatusBadge({ badge, content }: { badge: Badge; content: Content }) {
  const label = badge === "inactive" ? content.inactive
    : badge === "busy" || badge === "soon" || badge === "free" ? content.overview[badge] : content.live.statuses[badge];
  return <span className={styles.badge} data-state={TONE[badge]}>{label}</span>;
}

/** صورة الغلاف لبطاقة القاعة، أو أيقونة إن لم تكن صور. */
export function Cover({ hall }: { hall: Hall }) {
  const [first] = usePhotoUrls(hall.photos, 1);
  if (first?.src) {
    // eslint-disable-next-line @next/next/no-img-element -- رابط محلي (blob) لا يمر عبر محسّن الصور.
    return <img src={first.src} alt="" className={styles.coverImage} />;
  }
  return <Camera size={36} strokeWidth={1.4} aria-hidden />;
}

/** معرض صور القاعة في صفحتها؛ الإضافة والحذف للمدير العام فقط (can_edit_photos). */
export function Gallery({ hall, content, onChange }: { hall: Hall; content: Content; onChange: (hall: Hall) => void }) {
  const text = content.live;
  const photos = usePhotoUrls(hall.photos);
  const [shown, setShown] = useState(0);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const current = photos[Math.min(shown, photos.length - 1)];

  async function add(file: File) {
    setBusy(true);
    setProblem(null);
    const result = await hallsApi.addPhoto(hall.id, file);
    setBusy(false);
    if (picker.current) picker.current.value = "";
    if (result.ok) {
      setShown(result.data.photos ? result.data.photos.length - 1 : 0);
      onChange(result.data);
    } else {
      const { fields, general } = errorsOf(result.error, content);
      setProblem(fields.image?.join(" ") ?? fields.detail?.join(" ") ?? general ?? "");
    }
  }

  async function remove(photo: number) {
    if (!window.confirm(text.confirmRemove)) return;
    setBusy(true);
    setProblem(null);
    const result = await hallsApi.deletePhoto(hall.id, photo);
    setBusy(false);
    if (!result.ok) return setProblem(errorsOf(result.error, content).general ?? "");
    setShown(0);
    onChange({ ...hall, photos: (hall.photos ?? []).filter((row) => row.id !== photo) });
  }

  return (
    <section className={styles.gallery} data-filled={photos.length > 0 || undefined} aria-label={text.photos}>
      {current ? (
        <>
          {current.src
            // eslint-disable-next-line @next/next/no-img-element -- رابط محلي (blob).
            ? <img src={current.src} alt={`${hall.name_ar} ${shown + 1}`} className={styles.galleryImage} />
            : <span className={styles.galleryEmpty}><Camera size={34} strokeWidth={1.5} aria-hidden /></span>}
          {photos.length > 1 ? (
            <div className={styles.thumbs}>
              {photos.map((photo, index) => (
                <button key={photo.id} type="button" aria-pressed={index === shown} aria-label={`${index + 1}`} onClick={() => setShown(index)}>
                  {/* eslint-disable-next-line @next/next/no-img-element -- رابط محلي (blob). */}
                  {photo.src ? <img src={photo.src} alt="" /> : null}
                </button>
              ))}
            </div>
          ) : null}
        </>
      ) : (
        <span className={styles.galleryEmpty}><Camera size={34} strokeWidth={1.5} aria-hidden /> {text.noPhotos}</span>
      )}
      {hall.can_edit_photos ? (
        <div className={styles.galleryTools}>
          <input ref={picker} type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={(event) => { const file = event.target.files?.[0]; if (file) void add(file); }} />
          <button type="button" className={styles.editLink} disabled={busy} onClick={() => picker.current?.click()} title={text.photoRules}>
            <ImagePlus size={15} aria-hidden /> {busy ? text.uploading : text.addPhoto}
          </button>
          {current ? (
            <button type="button" className={styles.editLink} disabled={busy} onClick={() => void remove(current.id)}>
              <Trash2 size={15} aria-hidden /> {text.removePhoto}
            </button>
          ) : null}
        </div>
      ) : null}
      {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}
    </section>
  );
}

const STATUSES: HallStatus[] = ["ACTIVE", "UNAVAILABLE", "PAUSED", "MAINTENANCE"];

/** تغيير حالة القاعة وفترة إغلاقها (لمدير القاعات). الحجوزات المتأثرة لا تُلغى، تُعرض ليقرر بشأنها. */
export function StatusForm({ hall, content, onDone, onCancel }: { hall: Hall; content: Content; onDone: (hall: Hall, affected: Booking[]) => void; onCancel: () => void }) {
  const text = content.live;
  const [form, setForm] = useState({
    status: hall.status ?? "ACTIVE", status_reason: hall.status_reason ?? "", status_from: hall.status_from ?? "", status_until: hall.status_until ?? "",
  });
  const [error, setError] = useState<ApiError | null>(null);
  const [local, setLocal] = useState<string | null>(null);
  const [sending, setSending] = useState(false);
  const { fields, general } = errorsOf(error, content);
  const closing = form.status !== "ACTIVE";

  async function save(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setLocal(null);
    if (closing && !form.status_reason.trim()) return setLocal(text.reasonRequired);
    setSending(true);
    const result = await hallsApi.setStatus(hall.id, {
      status: form.status, status_reason: closing ? form.status_reason.trim() : "",
      status_from: closing && form.status_from ? form.status_from : null, status_until: closing && form.status_until ? form.status_until : null,
    });
    setSending(false);
    if (result.ok) onDone(result.data.hall, result.data.affected_bookings);
    else setError(result.error);
  }

  return (
    <form className={forms.form} onSubmit={save} noValidate>
      <h1 className={styles.title}>{text.changeStatus}</h1>
      <label className={forms.field}>
        <span>{text.statusTitle}</span>
        <select value={form.status} onChange={(event) => setForm({ ...form, status: event.target.value as HallStatus })}>
          {STATUSES.map((status) => <option key={status} value={status}>{text.statuses[status]}</option>)}
        </select>
        <FieldError messages={fields.status} />
      </label>
      {closing ? (
        <>
          <label className={forms.field}>
            <span>{text.reason}</span>
            <textarea rows={2} value={form.status_reason} onChange={(event) => setForm({ ...form, status_reason: event.target.value })} />
            <FieldError messages={fields.status_reason ?? (local ? [local] : undefined)} />
          </label>
          <label className={forms.field}>
            <span>{text.from}</span>
            <input type="date" value={form.status_from} onChange={(event) => setForm({ ...form, status_from: event.target.value })} />
            <FieldError messages={fields.status_from} />
          </label>
          <label className={forms.field}>
            <span>{text.until}</span>
            <input type="date" value={form.status_until} min={form.status_from || undefined} onChange={(event) => setForm({ ...form, status_until: event.target.value })} />
            <FieldError messages={fields.status_until} />
          </label>
        </>
      ) : null}
      {general ? <p className={forms.error} role="alert">{general}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={sending}>{content.save}</button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{content.cancel}</button>
      </div>
    </form>
  );
}

/** إجراءات معالج الطلب على مهمته (من صفحة الطلب): الإجراءات المتاحة يقررها الخادم. */
export function TaskActions({ task, content, onDone }: { task: number; content: Content; onDone: () => void }) {
  const text = content.approvals;
  const [actions, setActions] = useState<OfferedAction[] | null>(null);
  const [comment, setComment] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    void tasksApi.get(task).then((result) => {
      if (!alive) return;
      if (result.ok) setActions(result.data.can_act ? result.data.available_actions : []);
      else setProblem(userMessage(result.error, content));
    });
    return () => { alive = false; };
  }, [task, content]);

  async function act(action: OfferedAction) {
    if (actionProblem(action, comment)) return setProblem(text.commentRequired);
    setBusy(true);
    setProblem(null);
    const result = await tasksApi.act(task, action.action, comment.trim());
    setBusy(false);
    if (result.ok) onDone();
    else setProblem(userMessage(result.error as ApiError, content));
  }

  const label = (action: OfferedAction) => text.actions[action.action as keyof typeof text.actions] ?? action.label;
  return (
    <div className={styles.approvalForm}>
      {actions && actions.length === 0 ? <p className={styles.hint}>{text.noActions}</p> : null}
      {actions && actions.length > 0 ? (
        <>
          <label className={styles.commentField}>
            <span>{text.comment}</span>
            <textarea rows={2} value={comment} onChange={(event) => setComment(event.target.value)} />
          </label>
          <div className={styles.approvalButtons}>
            {actions.map((action) => (
              <button key={action.action} type="button" disabled={busy} className={styles.actionButton} data-action={action.action} onClick={() => void act(action)}>
                {label(action)}
              </button>
            ))}
          </div>
        </>
      ) : null}
      {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}
    </div>
  );
}
