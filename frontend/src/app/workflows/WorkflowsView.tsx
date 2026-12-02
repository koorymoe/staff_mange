"use client";

import { Archive, ArrowLeft, CalendarDays, Check, ChevronLeft, FilePen, FilePlus2, FileText, GitBranch, Info, Hash, Languages, Layers, ListTree, LoaderCircle, Plus, Rocket, Save, Settings, Tag, Type, Waypoints, X } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Empty, kit, Notice, Pill, SearchBox, StatRing, Stats, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { userMessage } from "@/lib/users";
import { families, localName, workflowApi, type Choices, type DefinitionStatus, type DefinitionSummary } from "@/lib/workflow-manage";
import items from "../administration/hr/items.module.css";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import g from "./guide.module.css";
import { Denied, subjectName, WorkflowsFrame, type Content, type PageProps } from "./shared";

type Load =
  | { status: "loading" }
  | { status: "denied" }
  | { status: "unavailable"; message: string }
  | { status: "ready"; rows: DefinitionSummary[]; choices: Choices };

const STATUS_TONE: Record<DefinitionStatus, "success" | "warning" | undefined> = { ACTIVE: "success", DRAFT: "warning", ARCHIVED: undefined };

// اسم الموضوع بلغة الواجهة؛ الخادم يرسل اسمه الإنكليزي فقط.
export default function WorkflowsView(props: PageProps) {
  return <WorkflowsFrame {...props}>{() => <List content={props.dictionary.workflows} locale={props.locale} />}</WorkflowsFrame>;
}

function List({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [creating, setCreating] = useState(false);
  const [query, setQuery] = useState("");

  const reload = useCallback(async () => {
    const [rows, choices] = await Promise.all([workflowApi.list(), workflowApi.choices()]);
    if (rows.ok && choices.ok) return setLoad({ status: "ready", rows: rows.data, choices: choices.data });
    const error = !rows.ok ? rows.error : !choices.ok ? choices.error : null;
    if (error?.kind === "unauthenticated") return router.replace("/login");
    if (error?.kind === "forbidden") return setLoad({ status: "denied" });
    setLoad({ status: "unavailable", message: error ? userMessage(error, content) : content.unavailable });
  }, [content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (load.status === "loading") {
    return (
      <section className={shell.panel}>
        <p className={kit.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      </section>
    );
  }
  if (load.status === "denied") return <Denied text={content.denied} />;
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{load.message}</Notice>
        <button type="button" className={kit.ghost} onClick={() => void reload()}>
          {content.retry}
        </button>
      </section>
    );
  }

  const wanted = query.trim().toLowerCase();
  const groups = families(load.rows).filter((versions) =>
    !wanted || [versions[0].code, versions[0].name_en, versions[0].name_ar ?? ""].some((text) => text.toLowerCase().includes(wanted)),
  );
  const addButton = (
    <button type="button" className={kit.primary} onClick={() => setCreating(true)}>
      <Plus size={18} aria-hidden />
      {content.add}
    </button>
  );

  if (creating) {
    return (
      <section className={shell.panel}>
        <CreateForm content={content} choices={load.choices} onCancel={() => setCreating(false)} onCreated={(id) => router.push(`/workflows/${id}`)} />
      </section>
    );
  }

  const covered = new Set(load.rows.filter((row) => row.status === "ACTIVE").map((row) => row.subject_type));
  const steps = [
    { icon: FilePlus2, title: "إضافة مسار", text: "اختر الخدمة (إجازات، كتب شكر…) واكتب رمزاً واسماً." },
    { icon: ListTree, title: "الخطوات", text: "بداية (المقدّم) ← موافقة (منو يوافق: رئيس الوحدة، منصب، أو وحدة) ← نهاية «موافق» ونهاية «مرفوض»." },
    { icon: Waypoints, title: "الانتقالات", text: "من كل خطوة شنو يصير بكل إجراء: «تقديم» يروح للموافقة، «موافقة» للنهاية، «رفض» لنهاية الرفض، «إرجاع» للمقدّم." },
    { icon: Rocket, title: "النشر", text: "النظام يفحص المسار؛ إذا صحيح ينشره ويصير فعّال. أي تعديل بعدين يصير نسخة جديدة والطلبات القديمة تكمل على نسختها." },
  ];
  const guide = (
    <>
      <div className={g.intro}>
        <strong><Info size={20} aria-hidden /> شنو هي مسارات العمل؟</strong>
        <p>المسار يحدد <b>منو يوافق على المعاملة وبأي ترتيب</b>. مثلاً طلب إجازة: الموظف يقدّم ← رئيس قسمه يوافق ← تنتهي بالموافقة أو الرفض.
          بدون مسار منشور، الخدمة ما تشتغل (الطلب ما يكدر ينقدّم لأن ماكو أحد يوافق عليه).</p>
      </div>
      <div className={g.guide}>
        <h3 className={g.heading}><Layers size={20} aria-hidden /> خطوات المسار</h3>
        <ol className={g.steps}>
          {steps.map((step, index) => {
            const Icon = step.icon;
            return (
              <li key={step.title} data-first={index === 0 || undefined}>
                <header><b>{index + 1}</b><strong>{step.title}</strong></header>
                <span className={g.stepBody}><Icon size={22} aria-hidden /><span>{step.text}</span></span>
                {index < steps.length - 1 ? <ArrowLeft className={g.arrow} size={16} aria-hidden /> : null}
              </li>
            );
          })}
        </ol>
        <div className={g.services}>
          <h3 className={g.heading}><Tag size={20} aria-hidden /> الخدمات</h3>
          <div className={g.coverage}>
            {load.choices.subjects.map((subject) => (
              <em key={subject.key} data-ok={covered.has(subject.key) || undefined}>
                {covered.has(subject.key) ? <Check size={13} aria-hidden /> : "!"} {subjectName(content, subject.key, subject.label)}
              </em>
            ))}
          </div>
          <small><Settings size={14} aria-hidden /> «!» = ماكو إلها مسار منشور بعد. للإجازات: بعد النشر اربط رمز المسار بكل نوع إجازة من «إعدادات الإجازات ← الأنواع والقواعد».</small>
        </div>
      </div>
    </>
  );

  return (
    <section className={shell.panel}>
      {guide}
      {load.rows.length === 0 ? (
        <Empty icon={GitBranch} title={content.empty} text={content.emptyHint} action={addButton} />
      ) : (
        <>
          <div className={g.hero}><Stats>
            <StatRing value={families(load.rows).length} total={families(load.rows).length} label={content.statTotal} icon={Layers} />
            <StatRing value={families(load.rows).filter((versions) => versions.some((v) => v.status === "ACTIVE")).length}
              total={families(load.rows).length} label={content.statPublished} tone="success" icon={Check} />
            <StatRing value={load.rows.filter((row) => row.status === "DRAFT").length} total={load.rows.length}
              label={content.statDrafts} tone="warning" icon={FilePen} />
            <StatRing value={load.rows.filter((row) => row.status === "ARCHIVED").length} total={load.rows.length}
              label={content.statArchived} tone="muted" icon={Archive} />
          </Stats></div>
          <div className={kit.toolbar}>
            <SearchBox value={query} onChange={setQuery} placeholder={content.search} />
            <span className={kit.count}>{content.total.replace("{n}", String(families(load.rows).length))}</span>
            {addButton}
          </div>
          <ul className={kit.grid}>
            {groups.map((versions) => {
              const latest = versions[0];
              const live = versions.find((version) => version.status === "ACTIVE");
              const subject = load.choices.subjects.find((row) => row.key === latest.subject_type);
              return (
                <li key={`${latest.subject_type}-${latest.code}`} className={kit.card}>
                  <div className={kit.cardHead}>
                    <span className={kit.avatar} aria-hidden>
                      <GitBranch size={20} />
                    </span>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <h3 className={kit.cardTitle}>
                        <Link href={`/workflows/${latest.id}`}>{localName(latest, locale)}</Link>
                      </h3>
                      <span className={kit.code}>{latest.code}</span>
                    </div>
                    <Pill tone={live ? "success" : "warning"} dot>
                      {live ? content.status.ACTIVE : content.notPublished}
                    </Pill>
                  </div>
                  <div className={kit.cardBody}>
                    <Pill>
                      <FileText size={13} aria-hidden /> {subjectName(content, latest.subject_type, subject?.label ?? latest.subject_type)}
                    </Pill>
                    <Pill>
                      <Layers size={13} aria-hidden /> {content.versions.replace("{n}", String(versions.length))}
                    </Pill>
                  </div>
                  <span className={kit.date}>
                    <CalendarDays size={13} aria-hidden /> {content.createdAt}: {formatDate(latest.created_at, locale)}
                  </span>
                  <div className={kit.cardFoot}>
                    <div className={kit.chips}>
                      {versions.map((version) => (
                        <Link key={version.id} href={`/workflows/${version.id}`} style={{ textDecoration: "none" }}>
                          <Pill tone={STATUS_TONE[version.status]}>
                            v{version.version} · {content.status[version.status]}
                          </Pill>
                        </Link>
                      ))}
                    </div>
                    <Link href={`/workflows/${latest.id}`} className={kit.iconButton} aria-label={content.open}>
                      <ChevronLeft size={18} />
                    </Link>
                  </div>
                </li>
              );
            })}
          </ul>
        </>
      )}
    </section>
  );
}

function CreateForm({ content, choices, onCancel, onCreated }: {
  content: Content;
  choices: Choices;
  onCancel: () => void;
  onCreated: (id: number) => void;
}) {
  const preferred = choices.subjects.find((subject) => subject.key === "requests.administrativerequest") ?? choices.subjects[0];
  const [input, setInput] = useState({ code: "", subject_type: preferred?.key ?? "", name_ar: "", name_en: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const [busy, setBusy] = useState(false);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? [userMessage(error, content)] : error?.kind === "validation" && error.detail ? [error.detail] : [];

  async function submit(event?: FormEvent) {
    event?.preventDefault();
    setError(null);
    setBusy(true);
    const result = await workflowApi.create({
      code: input.code.trim(), subject_type: input.subject_type, name_ar: input.name_ar.trim(), name_en: input.name_en.trim(),
    });
    setBusy(false);
    if (result.ok) onCreated(result.data.id);
    else setError(result.error);
  }

  const hints = content.subjectHints as Record<string, string>;
  const label = (Icon: typeof Hash, text: string, required = false) => (
    <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {text}{required ? " *" : ""}</span>
  );
  return (
    <form className={`${items.editor} ${items.qualForm}`} noValidate onSubmit={submit}>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><GitBranch size={18} /></span>
        <strong>{content.add}</strong>
        <button type="button" className={items.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
        <p className={items.blockHint}>{content.createHint}</p>
        {general.length ? <Notice tone="error">{general.join(" ")}</Notice> : null}
        <section className={items.formGroup}>
          <h4><b>1</b><span><FileText size={18} aria-hidden /> {content.subject}</span></h4>
          <p className={items.blockHint}>{content.subjectHint}</p>
          <div className={items.choices} role="radiogroup" aria-label={content.subject}>
            {choices.subjects.map((subject) => (
              <button key={subject.key} type="button" role="radio" className={items.choice} aria-checked={input.subject_type === subject.key}
                title={hints[subject.key]} onClick={() => setInput({ ...input, subject_type: subject.key })}>
                {subjectName(content, subject.key, subject.label)}
              </button>
            ))}
          </div>
          {hints[input.subject_type] ? <p className={items.blockHint}>{hints[input.subject_type]}</p> : null}
          {errors.subject_type ? <small className={items.fieldError}>{errors.subject_type.join(" ")}</small> : null}
        </section>
        <section className={items.formGroup}>
          <h4><b>2</b><span><GitBranch size={18} aria-hidden /> {content.basics}</span></h4>
          <div className={items.grid3}>
            <label className={items.field}>
              {label(Type, content.fields.name_ar)}
              <input value={input.name_ar} placeholder="طلب إداري عام" onChange={(event) => setInput({ ...input, name_ar: event.target.value })} />
              {errors.name_ar ? <small className={items.fieldError}>{errors.name_ar.join(" ")}</small> : null}
            </label>
            <label className={items.field}>
              {label(Languages, content.fields.name_en, true)}
              <input dir="ltr" value={input.name_en} placeholder="General request" aria-invalid={!!errors.name_en || undefined}
                onChange={(event) => setInput({ ...input, name_en: event.target.value })} />
              {errors.name_en ? <small className={items.fieldError}>{errors.name_en.join(" ")}</small> : null}
            </label>
            <label className={items.field}>
              {label(Hash, content.fields.code, true)}
              <input dir="ltr" value={input.code} placeholder="general-request" aria-invalid={!!errors.code || undefined}
                onChange={(event) => setInput({ ...input, code: event.target.value })} />
              {errors.code ? <small className={items.fieldError}>{errors.code.join(" ")}</small> : <small className={items.blockHint}>{content.codeHint}</small>}
            </label>
          </div>
        </section>
        <Notice tone="info">{content.afterCreate}</Notice>
      </div>
      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={onCancel}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton} disabled={busy}>
          {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Save size={16} aria-hidden />} {content.createDraft}
        </button>
      </footer>
    </form>
  );
}
