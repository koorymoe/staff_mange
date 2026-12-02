"use client";

import { Field, Group, QualForm } from "@/components/QualForm";
import { Building2, CalendarDays, CalendarPlus, Clock3, DoorOpen, FileText, NotebookPen, Repeat, Send, Target, type LucideIcon } from "lucide-react";
import items from "../administration/hr/items.module.css";

import { LoaderCircle } from "lucide-react";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { hallsApi, type Hall, type Unit } from "@/lib/halls";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";

export type Content = Dictionary["halls"];

// اليوم والساعة بتوقيت الكلية، لا بتوقيت جهاز المتصفح؛ مثل ما يرسل الخادم المواعيد.
export function collegeNow() {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Baghdad", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23",
  }).formatToParts(new Date());
  const part = (type: string) => parts.find((row) => row.type === type)?.value ?? "";
  return { today: `${part("year")}-${part("month")}-${part("day")}`, now: `${part("hour")}:${part("minute")}` };
}


// تحميل موحّد: انتظار، أو خطأ مع إعادة المحاولة، أو البيانات.
export function useLoad<T>(load: () => Promise<{ ok: true; data: T } | { ok: false; error: ApiError }>, content: Content) {
  const router = useRouter();
  const [data, setData] = useState<T | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const reload = useCallback(async () => {
    setFailure(null);
    const result = await load();
    if (result.ok) return setData(result.data);
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setFailure(userMessage(result.error, content));
  }, [load, content, router]);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);
  return { data, failure, reload };
}

export function Waiting({ content, failure, retry }: { content: Content; failure: string | null; retry: () => void }) {
  if (failure) {
    return (
      <div role="alert">
        <p className={forms.error}>{failure}</p>
        <button type="button" className={shell.secondaryButton} onClick={retry}>{content.retry}</button>
      </div>
    );
  }
  return (
    <p className={forms.hint} role="status">
      <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
    </p>
  );
}

export function errorsOf(error: ApiError | null, content: Content) {
  const fields = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? userMessage(error, content) : error?.kind === "validation" ? error.detail ?? null : null;
  return { fields, general };
}

export function FieldError({ messages }: { messages?: string[] }) {
  return messages ? <small className={forms.fieldError}>{messages.join(" ")}</small> : null;
}

export function NewBooking({ hall: initial, halls, content, onDone, onCancel }: {
  hall: Hall | null; halls: Hall[]; content: Content; onDone: (hall: Hall) => void; onCancel: () => void;
}) {
  const [hall, setHall] = useState<Hall | null>(initial);
  const [units, setUnits] = useState<Unit[] | null>(null);
  const [input, setInput] = useState({ organisation_unit: "", purpose: "", notes: "", date: "", start_time: "", end_time: "", repeat_weekly: false, repeat_until: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const [sending, setSending] = useState(false);
  const { fields, general } = errorsOf(error, content);

  useEffect(() => {
    void hallsApi.units().then((result) => {
      const rows = result.ok ? result.data : [];
      setUnits(rows);
      // اختيار تلقائي حين لا توجد إلا وحدة واحدة.
      if (rows.length === 1) setInput((current) => ({ ...current, organisation_unit: String(rows[0].id) }));
    });
  }, []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setSending(true);
    if (!hall) return;
    const result = await hallsApi.book({
      hall: hall.id, organisation_unit: Number(input.organisation_unit) || 0, purpose: input.purpose.trim(), notes: input.notes.trim(),
      date: input.date, start_time: input.start_time, end_time: input.end_time,
      repeat_weekly: input.repeat_weekly, repeat_until: input.repeat_weekly && input.repeat_until ? input.repeat_until : null,
    });
    setSending(false);
    if (result.ok) onDone(hall);
    else setError(result.error);
  }

  if (!units) return <Waiting content={content} failure={null} retry={() => undefined} />;
  if (units.length === 0) {
    return (
      <div role="alert">
        <p className={forms.error}>{content.noUnits}</p>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{content.cancel}</button>
      </div>
    );
  }
  const q = content.qual;
  const text = (name: "purpose" | "date" | "start_time" | "end_time" | "repeat_until", icon: LucideIcon, type = "text", wide = false) => (
    <Field icon={icon} label={content.fields[name]} error={fields[name]} wide={wide}>
      <input type={type} value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} aria-invalid={!!fields[name] || undefined} />
    </Field>
  );
  return (
    <QualForm title={q.newBooking} icon={CalendarPlus} onSubmit={submit} onCancel={onCancel} cancel={content.cancel}
      submit={<><Send size={16} aria-hidden /> {content.submit}</>} disabled={sending || !hall} general={general}>
      <Group number={1} icon={DoorOpen} title={q.what}>
        <Field icon={DoorOpen} label={`${content.fields.hall} *`} error={fields.hall}>
          <select value={hall?.id ?? ""} onChange={(event) => setHall(halls.find((row) => row.id === Number(event.target.value)) ?? null)}>
            <option value="">{content.overview.pickHall}</option>
            {halls.map((row) => <option key={row.id} value={row.id}>{row.name_ar}{row.number ? ` (${row.number})` : ""}</option>)}
          </select>
        </Field>
        <Field icon={Building2} label={`${content.fields.organisation_unit} *`} error={fields.organisation_unit}>
          <select value={input.organisation_unit} onChange={(event) => setInput({ ...input, organisation_unit: event.target.value })}>
            <option value="">{content.choose}</option>
            {units.map((unit) => <option key={unit.id} value={unit.id}>{unit.name_ar}</option>)}
          </select>
        </Field>
        {text("purpose", Target)}
      </Group>
      <Group number={2} icon={CalendarDays} title={q.when}>
        {text("date", CalendarDays, "date")}
        {text("start_time", Clock3, "time")}
        {text("end_time", Clock3, "time")}
        <label className={items.choice}>
          <input type="checkbox" checked={input.repeat_weekly} onChange={(event) => setInput({ ...input, repeat_weekly: event.target.checked })} />
          <Repeat size={14} aria-hidden /> {content.fields.repeat_weekly}
        </label>
        {input.repeat_weekly ? text("repeat_until", CalendarDays, "date") : null}
      </Group>
      <Group number={3} icon={NotebookPen} title={q.extra}>
        <Field icon={FileText} label={content.fields.notes} wide>
          <textarea rows={3} value={input.notes} onChange={(event) => setInput({ ...input, notes: event.target.value })} />
        </Field>
      </Group>
    </QualForm>
  );
}


export { Field, Group, QualForm } from "@/components/QualForm";
