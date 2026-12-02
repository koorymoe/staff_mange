"use client";

import { UserRound, Building2, Hash, ArchiveRestore, Paperclip, ArrowRightLeft, ScanLine, Download, FileText, History, ImageIcon, LoaderCircle, Pencil, Stamp, Upload, Archive as ArchiveIcon, Save, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import {
  ARCHIVE, acceptList, archiveApi, archiveMessage, fieldErrors, fileProblem, fileSize, holds, isDuplicate, newRequestId, registerCode,
  type ArchiveEvent, type ArchiveFile, type AttachmentPolicy, type Letter, type Options,
} from "@/lib/archive";
import items from "../../administration/hr/items.module.css";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import LetterForm, { changedFields, valuesOf, type FormValues } from "../LetterForm";
import { ArchiveFrame, Dialog, LevelChip, Loading, StateChip, fill, useDates, useLookups, type Content, type PageProps } from "../shared";
import PolicyPanel from "./Policy";
import ScanWizard from "./Scan";
import ThreadPanel from "./Thread";
import { Hint, hints, SectionNav } from "./hints";
import TrackingPanel from "./Tracking";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; letter: Letter };

export default function LetterView(props: PageProps & { id: number }) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} open title={content.detail.info} trail={[{ href: "/archive", label: content.title }]}>
      {(options) => <LetterPage {...props} content={content} options={options} />}
    </ArchiveFrame>
  );
}

function LetterPage({ id, locale, content, options }: PageProps & { id: number; content: Content; options: Options }) {
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [events, setEvents] = useState<ArchiveEvent[] | null>(null);
  const [involved, setInvolved] = useState(false);

  const reload = useCallback(async () => {
    const [letter, history] = await Promise.all([archiveApi.letter(id), archiveApi.events(id)]);
    setLoad(letter.ok ? { status: "ready", letter: letter.data } : { status: "error", message: archiveMessage(letter.error, content.errors) });
    setEvents(history.ok ? history.data : []);
  }, [id, content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") {
    return (
      <section className={shell.panel}>
        <p className={forms.error} role="alert">{load.message}</p>
        <Link href="/archive/letters" className={forms.linkButton}>{content.detail.back}</Link>
      </section>
    );
  }

  const { letter } = load;
  return (
    <div className={styles.layout}>
      <div className={styles.stack}>
        <SectionNav locale={locale} />
        <Info letter={letter} content={content} locale={locale} options={options} onChanged={() => void reload()} />
        <TrackingPanel letter={letter} content={content} locale={locale} codes={options.codes} onChanged={() => void reload()} onAccess={setInvolved} />
        <Files letter={letter} content={content} locale={locale} options={options} involved={involved} onChanged={() => void reload()} />
        <ThreadPanel letter={letter} content={content} locale={locale} codes={options.codes} />
        <PolicyPanel letter={letter} content={content} locale={locale} codes={options.codes} onChanged={() => void reload()} />
      </div>
      <section id="letter-history" className={shell.panel} aria-labelledby="archive-history">
        <h2 id="archive-history" className={styles.sectionTitle}><History size={16} aria-hidden /> {content.detail.history}</h2>
        <Hint locale={locale} part="history" />
        {events === null ? <Loading content={content} /> : <Timeline events={events} letter={letter} content={content} locale={locale} />}
      </section>
    </div>
  );
}

// --- بيانات الكتاب والإجراءات ---

function Info({ letter, content, locale, options, onChanged }: { letter: Letter; content: Content; locale: Locale; options: Options; onChanged: () => void }) {
  const dates = useDates(locale);
  const lookups = useLookups();
  const [editing, setEditing] = useState<FormValues | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<"register" | "archive" | "restore" | null>(null);
  const [text, setText] = useState("");
  const [manual, setManual] = useState("");
  const [twin, setTwin] = useState(false);
  const archived = letter.state === "ARCHIVED";
  const can = (code: string) => holds(options.codes, code);

  async function run<T>(action: () => Promise<{ ok: true; data: T } | { ok: false; error: Parameters<typeof archiveMessage>[0] }>, conflict?: "duplicateNumber") {
    setBusy(true);
    setMessage("");
    const result = await action();
    setBusy(false);
    if (!result.ok) {
      if (isDuplicate(result.error)) {
        setTwin(true);
        setMessage(content.tracking.duplicate.body);
        return false;
      }
      setErrors(fieldErrors(result.error));
      setMessage(archiveMessage(result.error, content.errors, conflict));
      return false;
    }
    setTwin(false);
    setErrors({});
    setDialog(null);
    setEditing(null);
    setText("");
    setManual("");
    onChanged();
    return true;
  }

  async function saveEdit() {
    if (!editing) return;
    const changes = changedFields(valuesOf(letter), editing);
    if (!Object.keys(changes).length) return setEditing(null);
    await run(() => archiveApi.update(letter.id, changes));
  }

  const empty = <span className={styles.factEmpty}>{locale === "ar" ? "غير محدد" : "Not set"}</span>;
  const groups: { title: string; icon: React.ReactNode; rows: [string, React.ReactNode][] }[] = [
    { title: locale === "ar" ? "الترقيم والتواريخ" : "Numbers and dates", icon: <Hash size={15} aria-hidden />, rows: [
      [content.fields.registry_number, letter.registry_number ? <span className={styles.number}>{letter.registry_number}</span> : content.unnumbered],
      [content.fields.external_reference, letter.external_reference || empty],
      [content.fields.letter_date, dates.day(letter.letter_date)],
      [content.fields.received_or_issued_on, dates.day(letter.received_or_issued_on)],
    ] },
    { title: locale === "ar" ? "الجهة والتصنيف" : "Party and classification", icon: <Building2 size={15} aria-hidden />, rows: [
      [content.fields.party, letter.party?.name ?? empty],
      [content.fields.owning_unit, letter.owning_unit?.name ?? empty],
      [content.fields.letter_type, letter.letter_type?.name ?? empty],
      [content.fields.category, letter.category?.name ?? empty],
    ] },
    { title: locale === "ar" ? "التسجيل" : "Registration", icon: <UserRound size={15} aria-hidden />, rows: [
      [content.fields.created_by, `${letter.created_by?.name ?? "—"} · ${dates.moment(letter.created_at)}`],
      [content.fields.registered_by, letter.registered_by ? `${letter.registered_by.name} · ${dates.moment(letter.registered_at)}` : empty],
      ...(letter.archived_at ? [[content.fields.archived_by, `${letter.archived_by?.name ?? "—"} · ${dates.moment(letter.archived_at)}`] as [string, React.ReactNode]] : []),
    ] },
  ];

  return (
    <section id="letter-info" className={shell.panel} aria-labelledby="archive-info">
      <div className={styles.headerRow}>
        <div className={styles.letterHead}>
          <div className={styles.letterBadges}>
            <span className={styles.letterNumber}>{letter.registry_number || content.unnumbered}</span>
            <span className={styles.directionChip} data-direction={letter.direction}>{content.direction[letter.direction]}</span>
            <StateChip state={letter.state} content={content} />
            <LevelChip level={letter.confidentiality} />
          </div>
          <h2 id="archive-info" className={styles.letterSubject}>{letter.subject}</h2>
          {letter.summary && !editing ? <p className={styles.letterSummary}>{letter.summary}</p> : null}
        </div>
        {!editing ? (
          <div className={styles.actions}>
            {!archived && can(ARCHIVE.change) ? (
              <button type="button" className={forms.linkButton} onClick={() => setEditing(valuesOf(letter))}><Pencil size={15} aria-hidden /> {content.detail.edit}</button>
            ) : null}
            {letter.state === "DRAFT" && can(registerCode(letter.direction)) ? (
              <button type="button" className={forms.primaryButton} onClick={() => setDialog("register")}><Stamp size={16} aria-hidden /> {content.detail.register}</button>
            ) : null}
            {letter.state !== "ARCHIVED" && letter.state !== "DRAFT" && can(ARCHIVE.archive) ? (
              <button type="button" className={shell.secondaryButton} onClick={() => setDialog("archive")}><ArchiveIcon size={16} aria-hidden /> {content.detail.archive}</button>
            ) : null}
            {archived && can(ARCHIVE.restore) ? (
              <button type="button" className={shell.secondaryButton} onClick={() => setDialog("restore")}><ArchiveRestore size={16} aria-hidden /> {content.detail.restore}</button>
            ) : null}
          </div>
        ) : null}
      </div>

      {letter.state === "DRAFT" ? <p className={styles.notice}>{content.detail.draftNote}</p> : null}
      {archived ? <p className={styles.notice} data-tone="warn">{content.detail.readOnly}</p> : null}
      {message && !dialog ? <p className={forms.error} role="alert">{message}</p> : null}

      {editing ? (
        <form className={`${items.editor} ${items.qualForm}`} onSubmit={(event) => { event.preventDefault(); void saveEdit(); }} noValidate>
          <header className={items.editorHead}>
            <span className={items.editorIcon} aria-hidden><Pencil size={18} /></span>
            <strong>{content.form.editTitle}</strong>
            <button type="button" className={items.iconButton} aria-label={content.detail.cancel}
              onClick={() => { setEditing(null); setErrors({}); setMessage(""); }}><X size={16} /></button>
          </header>
          <div className={items.body}>
            <LetterForm values={editing} onChange={setEditing} errors={errors} lookups={lookups} content={content} locale={locale} direction={letter.direction} />
          </div>
          <footer className={items.editorFoot}>
            <button type="button" className={forms.linkButton} onClick={() => { setEditing(null); setErrors({}); setMessage(""); }}><X size={16} aria-hidden /> {content.detail.cancel}</button>
            <button type="submit" className={forms.primaryButton} disabled={busy}><Save size={16} aria-hidden /> {content.detail.save}</button>
          </footer>
        </form>
      ) : (
        <>
          <div className={styles.factGroups}>
            {groups.map((group) => (
              <section key={group.title} className={styles.factGroup} aria-label={group.title}>
                <h3>{group.icon} {group.title}</h3>
                <dl>
                  {group.rows.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
                </dl>
              </section>
            ))}
          </div>
        </>
      )}

      <Dialog open={dialog !== null} onClose={() => { setDialog(null); setMessage(""); }}
        title={dialog === "register" ? content.detail.register : dialog === "archive" ? content.detail.archiveTitle : content.detail.restoreTitle}>
        {dialog === "register" ? (
          <>
            <p>{content.detail.registerConfirm}</p>
            {can(ARCHIVE.manualNumber) ? (
              <label className={styles.field}>
                {content.fields.manual_number}
                <input value={manual} dir="ltr" maxLength={200} onChange={(event) => setManual(event.target.value)} />
                <small className={styles.muted}>{content.form.manualHint}</small>
              </label>
            ) : null}
          </>
        ) : (
          <label className={styles.field}>
            {dialog === "archive" ? content.detail.note : content.detail.reason}
            <textarea value={text} maxLength={1000} required={dialog === "restore"} onChange={(event) => setText(event.target.value)} />
          </label>
        )}
        {message ? <p className={forms.error} role="alert">{message}</p> : null}
        <div className={styles.formActions}>
          <button type="button" className={forms.linkButton} onClick={() => { setDialog(null); setMessage(""); }}>{content.detail.cancel}</button>
          <button type="button" className={forms.primaryButton} disabled={busy || (dialog === "restore" && !text.trim())}
            onClick={() => void run(
              () => dialog === "register" ? archiveApi.register(letter.id, manual.trim() || undefined, twin)
                : dialog === "archive" ? archiveApi.archive(letter.id, text.trim())
                  : archiveApi.restore(letter.id, text.trim()),
              dialog === "register" ? "duplicateNumber" : undefined,
            )}>
            {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {twin && dialog === "register" ? content.tracking.duplicate.confirm : content.detail.confirm}
          </button>
        </div>
      </Dialog>
    </section>
  );
}

// --- المرفقات ---

function Files({ letter, content, locale, options, involved, onChanged }: { letter: Letter; content: Content; locale: Locale; options: Options; involved: boolean; onChanged: () => void }) {
  const dates = useDates(locale);
  const [policy, setPolicy] = useState<AttachmentPolicy | null>(null);
  const [history, setHistory] = useState<ArchiveFile[] | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState("");
  const [replacing, setReplacing] = useState<ArchiveFile | null>(null);
  const [reason, setReason] = useState("");
  const [picked, setPicked] = useState<{ file: File; uploadId: string } | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const canAdd = holds(options.codes, ARCHIVE.addFile) && letter.state !== "ARCHIVED";
  const purged = (file: ArchiveFile) => Boolean(file.purged_at);
  const canReplace = holds(options.codes, ARCHIVE.replaceFile) && letter.state !== "ARCHIVED";
  // المسح الضوئي: صلاحيتا إضافة المرفقات واستخدام محطة المسح معاً (والخادم يتحقق مرة أخرى).
  const canScan = canAdd && holds(options.codes, ARCHIVE.useStation) && !letter.disposed_at;
  const [scanning, setScanning] = useState(false);
  const tips = hints(locale).tips;
  // أطراف الإحالة ينزّلون المرفقات دون رمز التنزيل؛ الخادم يقرر في النهاية.
  const canDownload = holds(options.codes, ARCHIVE.download) || involved;
  const images = policy?.accept_images ?? true;

  useEffect(() => {
    if (!holds(options.codes, ARCHIVE.addFile, ARCHIVE.replaceFile, ARCHIVE.settings)) return;
    void archiveApi.attachmentPolicy().then((result) => setPolicy(result.ok ? result.data : null));
  }, [options.codes]);

  function problem(file: File) {
    const found = fileProblem(file, policy);
    if (found === "type") return fill(content.detail.badType, { images: images ? content.detail.imagesToo : "" });
    if (found === "image") return content.detail.badImage;
    if (found === "size") return fill(content.detail.badSize, { size: fileSize(policy!.max_file_bytes, locale) });
    return "";
  }

  async function add(file: File) {
    const issue = problem(file);
    if (issue) return setMessage(issue);
    setBusy("upload");
    setMessage("");
    const result = await archiveApi.addFile(letter.id, file, newRequestId());
    setBusy(null);
    if (!result.ok) return setMessage(archiveMessage(result.error, content.errors));
    setHistory(null);
    onChanged();
  }

  async function replace() {
    if (!replacing || !picked) return;
    const issue = problem(picked.file);
    if (issue) return setMessage(issue);
    setBusy("replace");
    setMessage("");
    const result = await archiveApi.replaceFile(replacing.id, picked.file, picked.uploadId, reason.trim());
    setBusy(null);
    if (!result.ok) return setMessage(archiveMessage(result.error, content.errors));
    setReplacing(null);
    setPicked(null);
    setReason("");
    setHistory(null);
    onChanged();
  }

  async function open(file: ArchiveFile) {
    setBusy(`open-${file.id}`);
    const result = await archiveApi.content(file.id);
    setBusy(null);
    if (!result.ok) return setMessage(archiveMessage(result.error, content.errors));
    const url = URL.createObjectURL(result.data.blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = result.data.filename ?? file.original_name;
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  }

  async function toggleHistory() {
    if (history) return setHistory(null);
    const result = await archiveApi.files(letter.id, true);
    if (result.ok) setHistory(result.data);
    else setMessage(archiveMessage(result.error, content.errors));
  }

  const current = new Set(letter.files.map((file) => file.id));
  const rows = history ?? letter.files;

  return (
    <section id="letter-files" className={shell.panel} aria-labelledby="archive-files">
      <div className={styles.headerRow}>
        <div>
          <h2 id="archive-files" className={styles.sectionTitle}><Paperclip size={16} aria-hidden /> {content.detail.attachments}</h2>
          <Hint locale={locale} part="files" />
        </div>
        <div className={styles.actions}>
          <button type="button" className={forms.linkButton} title={tips.versions} onClick={() => void toggleHistory()}>
            {history ? content.detail.hideVersions : content.detail.showVersions}
          </button>
          {canScan ? (
            <button type="button" className={shell.secondaryButton} title={tips.scan} onClick={() => setScanning(true)}>
              <ScanLine size={16} aria-hidden /> {content.scan.button}
            </button>
          ) : null}
          {canAdd ? (
            <>
              <input ref={input} type="file" hidden accept={acceptList(policy)}
                onChange={(event) => { const file = event.target.files?.[0]; event.target.value = ""; if (file) void add(file); }} />
              <button type="button" className={forms.primaryButton} title={tips.upload} disabled={busy !== null} onClick={() => input.current?.click()}>
                {busy === "upload" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Upload size={16} aria-hidden />}
                {busy === "upload" ? content.detail.uploading : content.detail.upload}
              </button>
            </>
          ) : null}
        </div>
      </div>
      {policy && (canAdd || canReplace) ? (
        <p className={forms.hint}>{fill(content.detail.uploadHint, { images: images ? content.detail.imagesToo : "", size: fileSize(policy.max_file_bytes, locale), pages: policy.max_pages })}</p>
      ) : null}
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      {!rows.length ? (
        <div className={styles.emptyFiles}>
          <Paperclip size={26} aria-hidden />
          <p>{canAdd || canScan ? hints(locale).emptyFiles : content.detail.noFiles}</p>
          {canScan || canAdd ? (
            <div className={styles.actions}>
              {canScan ? <button type="button" className={forms.primaryButton} onClick={() => setScanning(true)}><ScanLine size={16} aria-hidden /> {content.scan.button}</button> : null}
              {canAdd ? <button type="button" className={shell.secondaryButton} onClick={() => input.current?.click()}><Upload size={16} aria-hidden /> {content.detail.upload}</button> : null}
            </div>
          ) : null}
        </div>
      ) : (
        <ul className={styles.files}>
          {rows.map((file) => {
            const Icon = file.content_type.startsWith("image/") ? ImageIcon : FileText;
            const old = !current.has(file.id);
            return (
              <li key={file.id} className={styles.file} data-old={old || undefined}>
                <Icon size={18} aria-hidden />
                <span className={styles.fileName}>{file.original_name}</span>
                <span className={styles.fileMeta}>
                  {fileSize(file.size, locale)}{file.page_count ? ` · ${file.page_count} ${content.detail.pages}` : ""} · {file.uploaded_by?.name ?? ""} · {dates.moment(file.created_at)}
                  {old ? ` · ${content.detail.replaced}` : ""}{purged(file) ? ` · ${content.tracking.policy.purged}` : ""}
                </span>
                <span className={styles.actions}>
                  {canDownload && !purged(file) ? (
                    <button type="button" className={forms.linkButton} disabled={busy !== null} onClick={() => void open(file)}>
                      {busy === `open-${file.id}` ? <LoaderCircle className={shell.spinner} size={15} aria-hidden /> : <Download size={15} aria-hidden />} {content.detail.open}
                    </button>
                  ) : null}
                  {canReplace && !old ? (
                    <button type="button" className={forms.linkButton} onClick={() => { setReplacing(file); setPicked(null); setReason(""); setMessage(""); }}>
                      <ArrowRightLeft size={15} aria-hidden /> {content.detail.replace}
                    </button>
                  ) : null}
                </span>
              </li>
            );
          })}
        </ul>
      )}

      <Dialog open={scanning} wide title={content.scan.title} onClose={() => setScanning(false)}>
        {scanning ? (
          <ScanWizard sessionKey={String(letter.id)} fileName={String(letter.registry_number ?? letter.id)} texts={content.scan}
            upload={async (file, uploadId, details) => {
              const result = await archiveApi.addScan(letter.id, file, uploadId, details);
              return result.ok ? null : archiveMessage(result.error, content.errors);
            }}
            onClose={() => setScanning(false)}
            onAttached={() => { setHistory(null); onChanged(); }} />
        ) : null}
      </Dialog>

      <Dialog open={replacing !== null} title={content.detail.replaceTitle} onClose={() => setReplacing(null)}>
        <p className={styles.muted}>{replacing?.original_name}</p>
        <label className={styles.field}>
          {content.detail.chooseFile}
          <input type="file" accept={acceptList(policy)} onChange={(event) => {
            const file = event.target.files?.[0];
            setPicked(file ? { file, uploadId: newRequestId() } : null);
            setMessage(file ? problem(file) : "");
          }} />
        </label>
        <label className={styles.field}>
          {content.detail.replaceReason}
          <textarea value={reason} maxLength={1000} onChange={(event) => setReason(event.target.value)} />
        </label>
        {message ? <p className={forms.error} role="alert">{message}</p> : null}
        <div className={styles.formActions}>
          <button type="button" className={forms.linkButton} onClick={() => setReplacing(null)}>{content.detail.cancel}</button>
          <button type="button" className={forms.primaryButton} disabled={!picked || !reason.trim() || busy !== null} onClick={() => void replace()}>
            {busy === "replace" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {content.detail.confirm}
          </button>
        </div>
      </Dialog>
    </section>
  );
}

// --- سجل الأحداث ---

function Timeline({ events, letter, content, locale }: { events: ArchiveEvent[]; letter: Letter; content: Content; locale: Locale }) {
  const dates = useDates(locale);
  if (!events.length) return <p className={forms.empty}>{content.detail.noEvents}</p>;
  return (
    <ol className={styles.timeline}>
      {events.map((event) => {
        const details = event.details as Record<string, unknown>;
        const text = (key: string) => (typeof details[key] === "string" && details[key] ? String(details[key]) : "");
        const title = event.kind === "REGISTERED" ? fill(content.events.REGISTERED, { number: String(details.registry_number ?? letter.registry_number ?? "") })
          : event.kind === "REPLIED" ? fill(content.events.REPLIED, { number: text("registry_number") })
            : event.kind === "REFERRED" ? fill(content.events.REFERRED, { to: text("to_user") || text("to_unit") })
              : content.events[event.kind];
        const escalated = event.kind === "ESCALATED" && Array.isArray(details.to)
          ? `${content.events.escalatedTo}: ${(details.to as string[]).join("، ")}${details.automatic ? ` (${content.events.automatic})` : ""}` : "";
        const deadline = event.kind === "DEADLINE"
          ? `${dates.day(text("old") || null)} ← ${text("new") ? dates.day(text("new")) : content.tracking.noDeadline}${details.urgent ? ` · ${content.events.urgentMark}` : ""}` : "";
        const note = text("note") ? `${content.events.noteLabel}: ${text("note")}` : "";
        const reason = text("reason") ? `${content.events.reasonLabel}: ${text("reason")}` : "";
        const label = (key: string) => content.fields[key as keyof Content["fields"]] ?? key;
        const values = (details.values ?? {}) as Record<string, { old: unknown; new: unknown }>;
        const shown = (value: unknown) => (value === null || value === undefined || value === "" ? content.events.empty : String(value));
        const changes = Object.entries(values).map(([key, change]) => fill(content.events.change, { field: label(key), old: shown(change.old), new: shown(change.new) }));
        const hidden = Array.isArray(details.fields) ? (details.fields as string[]).filter((key) => !(key in values)) : [];
        const fields = hidden.length ? `${content.events.fields}: ${hidden.map(label).join("، ")}` : "";
        const instruction = text("instruction") ? `${content.events.instruction}: ${text("instruction")}` : "";
        const due = text("due_date") ? `${content.events.due}: ${dates.day(text("due_date"))}` : "";
        const answer = text("answer") ? `${content.events.answer}: ${text("answer")}` : "";
        const file = text("name") ? `${content.events.file}: ${text("name")}` : "";
        const restricted = event.kind === "RESTRICTED" ? (details.restricted ? content.events.on : content.events.off) : "";
        const access = event.kind === "ACCESS" ? `${text("user")} · ${details.allow ? content.events.added : content.events.removed}` : "";
        const disposal = event.kind === "DISPOSED" ? `${content.tracking.policy.reference}: ${text("reference")}` : "";
        const hold = event.kind === "HOLD" ? `${details.hold ? content.events.on : content.events.off}` : "";
        const linked = event.kind === "LINKED" ? `${text("registry_number")}${text("link") ? ` · ${content.tracking.thread.kinds[text("link") as "REPLY"] ?? ""}` : ""}` : "";
        return (
          <li key={event.id} className={styles.event}>
            <span className={styles.eventTitle}>{title}{event.kind === "REGISTERED" && details.manual ? ` (${content.events.manual})` : ""}</span>
            <span className={styles.eventMeta}>{event.actor?.name ?? content.none} · {dates.moment(event.created_at)}</span>
            {[...changes, fields, instruction, due, answer, file, escalated, deadline, restricted, access, disposal, hold, linked, note, reason].filter(Boolean).map((line) => <span key={line} className={styles.eventNote}>{line}</span>)}
          </li>
        );
      })}
    </ol>
  );
}
