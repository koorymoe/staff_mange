"use client";

import Denied from "@/components/status/Denied";
import {
  AlignCenter, AlignRight, ArrowLeft, ArrowRight, Bold, CalendarClock, ClipboardCheck, CloudUpload, FileText, Flame, ImageIcon, ImagePlus, Italic, Leaf,
  Link2, List, ListOrdered, LoaderCircle, Megaphone, Paperclip, PenLine, RotateCcw, Send, Sprout, Tag, Underline, UserRound, UsersRound, X, Zap, type LucideIcon,
} from "lucide-react";
import Image from "next/image";
import RichText from "@/components/RichText";
import { applyFormat, type Format } from "@/lib/rich-text";
import garden from "../../../../public/home/college-garden.webp";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import {
  ATTACHMENT_TYPES, MAX_ATTACHMENTS, acceptAttachment, audienceKey, fileSize, notificationsApi, toggleAudience,
  type AudienceOptions, type AudienceRow, type Category, type Compose, type Priority,
} from "@/lib/notifications";
import { userMessage } from "@/lib/users";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import { PageBanner } from "../../profile/DocumentsHome";
import styles from "../notifications.module.css";

type Content = Dictionary["notificationsCenter"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "notificationsCenter"> };
type Ready = Extract<AudienceOptions, { can_send: true }>;

const PRIORITIES: Priority[] = ["NORMAL", "IMPORTANT", "URGENT"];
const CATEGORIES: Category[] = ["ANNOUNCEMENT", "CIRCULAR", "MEETING", "REMINDER"];
const STEP_ICONS: LucideIcon[] = [PenLine, UsersRound, CalendarClock, ClipboardCheck];
const PRIORITY_ICONS: Record<Priority, LucideIcon> = { NORMAL: Leaf, IMPORTANT: Sprout, URGENT: Flame };
const EMPTY: Compose = {
  title: "", body: "", priority: "NORMAL", category: "ANNOUNCEMENT", sender_title: "",
  requires_acknowledgement: false, send_email: true, publish_at: null, expires_at: null, audiences: [], attachments: [],
};

export default function ComposeView({ locale, dictionary }: Props) {
  const { notificationsCenter: content, home } = dictionary;
  const [options, setOptions] = useState<AudienceOptions | null | "error">(null);

  useEffect(() => {
    void notificationsApi.options().then((result) => setOptions(result.ok ? result.data : "error"));
  }, []);

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/notifications">{content.title}</Link></li>
              <li aria-current="page">{content.composer.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.composer.heroTitle} subtitle={content.composer.heroNote} icon={Megaphone} />
          {options === null ? (
            <p className={forms.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>
          ) : options === "error" || !options.can_send ? (
            <Denied text={content.composer.cannotSend} />
          ) : (
            <Composer content={content} locale={locale} options={options} />
          )}
        </div>
      )}
    </AppShell>
  );
}

// --- أدوات الوقت ---

function localValue(date: Date) {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function preset(kind: "hour" | "tomorrow" | "sunday") {
  const date = new Date();
  if (kind === "hour") return localValue(new Date(date.getTime() + 60 * 60 * 1000));
  date.setHours(8, 0, 0, 0);
  date.setDate(date.getDate() + (kind === "tomorrow" ? 1 : ((7 - date.getDay()) % 7 || 7)));
  return localValue(date);
}

function toIso(local: string | null) {
  return local ? new Date(local).toISOString() : null;
}

// --- المعالج ---

function Composer({ content, locale, options }: { content: Content; locale: Locale; options: Ready }) {
  const text = content.composer;
  const router = useRouter();
  const [step, setStep] = useState(0);
  const [form, setForm] = useState<Compose>(EMPTY);
  const [later, setLater] = useState(false);
  const [count, setCount] = useState<number | null>(0);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const number = new Intl.NumberFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB");
  const time = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "full", timeStyle: "short" });

  useEffect(() => {
    if (!form.audiences.length) return;
    let current = true;
    const timer = window.setTimeout(() => {
      void notificationsApi.preview(form.audiences).then((result) => {
        if (!current) return;
        if (result.ok) { setCount(result.data.recipients); setError(""); }
        else { setCount(null); setError(userMessage(result.error, content.errors)); }
      });
    }, 300);
    return () => { current = false; window.clearTimeout(timer); };
  }, [form.audiences, content]);

  function set<K extends keyof Compose>(key: K, value: Compose[K]) {
    setForm((state) => ({ ...state, [key]: value }));
  }

  const startsAt = later && form.publish_at ? new Date(form.publish_at) : new Date();
  const futureOk = (!later || (!!form.publish_at && startsAt > new Date())) && (!form.expires_at || new Date(form.expires_at) > startsAt);
  const ready = [
    form.title.trim() !== "" && form.body.trim() !== "",
    form.audiences.length > 0 && (count ?? 0) > 0,
    futureOk,
    true,
  ];
  const problems = [text.required, text.noneSelected, text.pastTime, ""];

  function reset() {
    if ((form.title || form.body || form.audiences.length || form.attachments.length) && !window.confirm(text.resetConfirm)) return;
    setForm(EMPTY);
    setLater(false);
    setCount(0);
    setError("");
    setStep(0);
  }

  function go(target: number) {
    setError("");
    setStep(target);
  }

  async function submit() {
    const blocked = ready.findIndex((ok) => !ok);
    if (blocked !== -1) {
      setStep(blocked);
      return setError(problems[blocked]);
    }
    setBusy(true);
    setError("");
    const result = await notificationsApi.send({
      ...form, publish_at: later ? toIso(form.publish_at) : null, expires_at: toIso(form.expires_at),
    });
    setBusy(false);
    if (!result.ok) {
      const fields = result.error.kind === "validation" ? Object.values(result.error.fields).flat() : [];
      return setError(fields.length ? fields.join(" ") : userMessage(result.error, content.errors));
    }
    router.push("/notifications?tab=sent");
  }

  return (
    <div className={styles.composer}>
      <section className={`${shell.panel} ${styles.composeMain}`}>
        <div className={styles.stepTabs} role="tablist">
          {text.steps.map((label, index) => {
            const Icon = STEP_ICONS[index];
            return (
              <button key={label} type="button" role="tab" className={styles.stepTab} aria-selected={index === step}
                data-done={index < 3 && ready[index] ? "true" : undefined} onClick={() => go(index)}>
                <span className={styles.stepIcon} aria-hidden><Icon size={18} strokeWidth={1.8} /></span>
                <span className={styles.stepText}>
                  <strong>{label}</strong>
                  <small>{text.stepHints[index]}</small>
                </span>
              </button>
            );
          })}
        </div>

        {step === 0 ? <ContentStep content={content} locale={locale} form={form} set={set} options={options} onError={setError} /> : null}
        {step === 1 ? <AudienceStep content={content} locale={locale} form={form} set={set} options={options} onEmpty={() => setCount(0)} /> : null}
        {step === 2 ? (
          <div className={styles.listPanel}>
            <h3 className={styles.groupTitle}>{text.when}</h3>
            <div className={styles.whenCards}>
              <label className={styles.whenCard} data-active={!later}>
                <input type="radio" name="when" checked={!later} onChange={() => setLater(false)} />
                <Zap size={22} aria-hidden />
                <strong>{text.sendNow}</strong>
                <small>{text.sendNowHint}</small>
              </label>
              <label className={styles.whenCard} data-active={later}>
                <input type="radio" name="when" checked={later} onChange={() => { setLater(true); if (!form.publish_at) set("publish_at", preset("tomorrow")); }} />
                <CalendarClock size={22} aria-hidden />
                <strong>{text.scheduleLater}</strong>
                <small>{text.scheduleLaterHint}</small>
              </label>
            </div>
            {later ? (
              <div className={styles.group}>
                <div className={styles.chips}>
                  {(["hour", "tomorrow", "sunday"] as const).map((key) => (
                    <button key={key} type="button" role="tab" className={forms.tab} aria-selected={form.publish_at === preset(key)} onClick={() => set("publish_at", preset(key))}>
                      {text.presets[key]}
                    </button>
                  ))}
                </div>
                <label className={styles.field}>
                  <span>{text.publishAt}</span>
                  <input type="datetime-local" min={localValue(new Date())} value={form.publish_at ?? ""} onChange={(event) => set("publish_at", event.target.value || null)} />
                </label>
                {form.publish_at ? <p className={styles.whenSummary}><CalendarClock size={16} aria-hidden /> {time.format(new Date(form.publish_at))}</p> : null}
              </div>
            ) : null}
            <label className={styles.field}>
              <span>{text.expiresAt}</span>
              <input type="datetime-local" value={form.expires_at ?? ""} onChange={(event) => set("expires_at", event.target.value || null)} />
            </label>
            <label className={styles.switch}>
              <input type="checkbox" checked={form.requires_acknowledgement} onChange={(event) => set("requires_acknowledgement", event.target.checked)} />
              <span><strong>{text.requiresAck}</strong><small>{text.requiresAckHint}</small></span>
            </label>
            <label className={styles.switch}>
              <input type="checkbox" checked={form.send_email} onChange={(event) => set("send_email", event.target.checked)} />
              <span><strong>{text.sendEmail}</strong><small>{text.sendEmailHint}</small></span>
            </label>
          </div>
        ) : null}
        {step === 3 ? (
          <dl className={styles.review}>
            <div><dt>{text.subject}</dt><dd>{form.title}</dd></div>
            <div><dt>{text.category}</dt><dd>{content.category[form.category]} · {content.priority[form.priority]}</dd></div>
            <div><dt>{text.senderTitle}</dt><dd>{form.sender_title || text.personal}</dd></div>
            <div><dt>{text.audience}</dt><dd>{form.audiences.map((row) => `${content.kinds[row.kind]}: ${row.label}`).join("، ")}</dd></div>
            <div><dt>{text.when}</dt><dd>{later && form.publish_at ? time.format(new Date(form.publish_at)) : text.sendNow}</dd></div>
            {form.expires_at ? <div><dt>{text.expiresAt}</dt><dd>{time.format(new Date(form.expires_at))}</dd></div> : null}
            {form.attachments.length ? <div><dt>{text.attachments}</dt><dd>{form.attachments.map((file) => file.name).join("، ")}</dd></div> : null}
            {form.requires_acknowledgement ? <div><dt>{content.requiresAck}</dt><dd>✓</dd></div> : null}
            {form.send_email ? <div><dt>{text.sendEmail}</dt><dd>✓</dd></div> : null}
            <div><dt>{text.body}</dt><dd><RichText className={styles.message} text={form.body} /></dd></div>
          </dl>
        ) : null}

        {error ? <p className={forms.error} role="alert" style={{ marginTop: 14 }}>{error}</p> : null}

        <div className={styles.composeActions}>
          <button type="button" className={styles.sendButton} disabled={busy} onClick={() => void submit()}>
            {busy ? <LoaderCircle className={shell.spinner} size={17} aria-hidden /> : later ? <CalendarClock size={17} aria-hidden /> : <Send size={17} aria-hidden />}
            {busy ? text.sending : later ? text.schedule : text.send}
          </button>
          <button type="button" className={styles.resetCompose} onClick={reset}>
            <RotateCcw size={17} aria-hidden /> {text.reset}
          </button>
          <span className={styles.stepNav}>
            {step > 0 ? (
              <button type="button" className={styles.stepNavButton} onClick={() => go(step - 1)}>
                <ArrowRight className={shell.flip} size={16} aria-hidden /> {text.back}
              </button>
            ) : null}
            {step < 3 ? (
              <button type="button" className={styles.stepNavButton} onClick={() => go(step + 1)}>
                {text.next} <ArrowLeft className={shell.flip} size={16} aria-hidden />
              </button>
            ) : null}
          </span>
        </div>
      </section>

      <aside className={styles.composeAside}>
        <div className={styles.reachCard}>
          <span><UsersRound size={18} aria-hidden /> {text.recipientsPreview}</span>
          <strong>{count === null ? "—" : number.format(count)}</strong>
          <span>{text.person}</span>
        </div>
        <div className={styles.selectedBox}>
          <h3 className={styles.groupTitle}>{text.selected}</h3>
          {form.audiences.length ? (
            <div className={styles.selected}>
              {form.audiences.map((row) => (
                <span key={audienceKey(row)} className={styles.tag}>
                  {content.kinds[row.kind]}: {row.label}
                  <button type="button" aria-label={content.close} onClick={() => set("audiences", toggleAudience(form.audiences, row))}><X size={13} aria-hidden /></button>
                </span>
              ))}
            </div>
          ) : (
            <p className={forms.empty} style={{ margin: 0 }}>{text.noneSelected}</p>
          )}
          {later && form.publish_at ? <p className={styles.whenSummary}><CalendarClock size={15} aria-hidden /> {time.format(new Date(form.publish_at))}</p> : null}
          {form.attachments.length ? <p className={styles.whenSummary}><Paperclip size={15} aria-hidden /> {form.attachments.length} {text.attachments}</p> : null}
        </div>
        <span className={styles.asideArt} aria-hidden>
          <Image src={garden} alt="" fill sizes="260px" className={styles.asideImage} />
        </span>
      </aside>
    </div>
  );
}

type StepProps = {
  content: Content;
  locale: Locale;
  form: Compose;
  options: Ready;
  set: <K extends keyof Compose>(key: K, value: Compose[K]) => void;
};

// --- المحتوى والمرفقات ---

function ContentStep({ content, locale, form, set, options, onError }: StepProps & { onError: (text: string) => void }) {
  const text = content.composer;
  const input = useRef<HTMLInputElement>(null);
  const imageInput = useRef<HTMLInputElement>(null);
  const editor = useRef<HTMLTextAreaElement>(null);
  const [dragging, setDragging] = useState(false);

  function add(list: FileList | null) {
    const files = [...form.attachments];
    for (const file of Array.from(list ?? [])) {
      const problem = acceptAttachment(file);
      if (problem) return onError((problem === "type" ? text.badType : text.badSize).replace("{name}", file.name));
      if (files.length >= MAX_ATTACHMENTS) return onError(text.tooMany);
      if (!files.some((row) => row.name === file.name && row.size === file.size)) files.push(file);
    }
    onError("");
    set("attachments", files);
  }

  // أدوات التنسيق تعمل على النص المحدد في المحرر.
  function format(kind: Format) {
    const box = editor.current;
    if (!box) return;
    let href = "";
    if (kind === "link") {
      href = window.prompt(text.linkPrompt, "https://")?.trim() ?? "";
      if (!href) return;
      if (!/^(https?:\/\/|\/(?![/\\]))/i.test(href)) return onError(text.badLink);
    }
    const lineStart = form.body.lastIndexOf("\n", box.selectionStart - 1) + 1;
    const wholeLines = kind === "bullets" || kind === "numbers" || kind === "center" || kind === "start";
    const start = wholeLines ? lineStart : box.selectionStart;
    const lineEnd = form.body.indexOf("\n", box.selectionEnd);
    const end = wholeLines ? (lineEnd === -1 ? form.body.length : lineEnd) : box.selectionEnd;
    const result = applyFormat(form.body, start, end, kind, href);
    onError("");
    set("body", result.text);
    window.requestAnimationFrame(() => {
      box.focus();
      box.setSelectionRange(result.start, result.end);
    });
  }

  const tools: { key: Format | "image"; icon: LucideIcon }[] = [
    { key: "start", icon: AlignRight },
    { key: "center", icon: AlignCenter },
    { key: "bold", icon: Bold },
    { key: "italic", icon: Italic },
    { key: "underline", icon: Underline },
    { key: "image", icon: ImagePlus },
    { key: "link", icon: Link2 },
    { key: "bullets", icon: List },
    { key: "numbers", icon: ListOrdered },
  ];

  return (
    <div className={styles.contentGrid}>
      <div className={styles.contentSide}>
        <label className={styles.richField}>
          <span>{text.titleLabel}</span>
          <span className={styles.iconInput}>
            <FileText size={18} aria-hidden />
            <input value={form.title} maxLength={200} placeholder={text.titlePlaceholder} onChange={(event) => set("title", event.target.value)} />
          </span>
        </label>
        <label className={styles.richField}>
          <span>{text.senderLabel}</span>
          <span className={styles.iconInput}>
            <UserRound size={18} aria-hidden />
            <select value={form.sender_title} onChange={(event) => set("sender_title", event.target.value)}>
              <option value="">{text.personal}</option>
              {options.sender_titles.map((title) => <option key={title} value={title}>{title}</option>)}
            </select>
          </span>
        </label>
      </div>

      <div className={styles.richField}>
        <span>{text.subjectLabel}</span>
        <div className={styles.editor}>
          <div className={styles.toolbar} role="toolbar" aria-label={text.subjectLabel}>
            {tools.map(({ key, icon: Icon }) => (
              <button key={key} type="button" title={text.tools[key]} aria-label={text.tools[key]}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => (key === "image" ? imageInput.current?.click() : format(key))}>
                <Icon size={17} aria-hidden />
              </button>
            ))}
          </div>
          <textarea ref={editor} value={form.body} maxLength={10000} placeholder={text.bodyPlaceholder} aria-label={text.subjectLabel}
            onChange={(event) => set("body", event.target.value)} />
        </div>
        <input ref={imageInput} type="file" accept="image/jpeg,image/png" multiple hidden onChange={(event) => { add(event.target.files); event.target.value = ""; }} />
      </div>

      <div className={styles.typeRow}>
        <label className={styles.richField}>
          <span>{text.category}</span>
          <span className={styles.iconInput}>
            <Tag size={18} aria-hidden />
            <select value={form.category} onChange={(event) => set("category", event.target.value as Category)}>
              {CATEGORIES.map((key) => <option key={key} value={key}>{content.category[key]}</option>)}
            </select>
          </span>
        </label>
        <div className={styles.richField}>
          <span>{text.priority}</span>
          <div className={styles.priorityPills} role="radiogroup" aria-label={text.priority}>
            {PRIORITIES.map((key) => {
              const Icon = PRIORITY_ICONS[key];
              return (
                <button key={key} type="button" role="radio" aria-checked={form.priority === key} data-tone={key} onClick={() => set("priority", key)}>
                  {content.priority[key]} <Icon size={16} aria-hidden />
                </button>
              );
            })}
          </div>
        </div>
      </div>

      <div className={styles.dropWide}>
        <button type="button" className={styles.dropzone} data-dragging={dragging || undefined}
          onClick={() => input.current?.click()}
          onDragOver={(event) => { event.preventDefault(); setDragging(true); }}
          onDragLeave={() => setDragging(false)}
          onDrop={(event) => { event.preventDefault(); setDragging(false); add(event.dataTransfer.files); }}>
          <Paperclip className={styles.dropClip} size={64} strokeWidth={1.2} aria-hidden />
          <CloudUpload size={30} aria-hidden />
          <strong>{text.dropFiles}</strong>
          <small>{text.attachmentsHint}</small>
        </button>
        <input ref={input} type="file" accept={ATTACHMENT_TYPES} multiple hidden onChange={(event) => { add(event.target.files); event.target.value = ""; }} />
        {form.attachments.length ? (
          <ul className={styles.files}>
            {form.attachments.map((file) => {
              const Icon = file.name.toLowerCase().endsWith(".pdf") ? FileText : ImageIcon;
              return (
                <li key={`${file.name}-${file.size}`} className={styles.file}>
                  <Icon size={20} aria-hidden />
                  <span className={styles.fileName}>{file.name}</span>
                  <span className={styles.itemTime}>{fileSize(file.size, locale)}</span>
                  <button type="button" className={forms.linkButton} aria-label={`${text.removeFile} ${file.name}`}
                    onClick={() => set("attachments", form.attachments.filter((row) => row !== file))}>
                    <X size={14} aria-hidden />
                  </button>
                </li>
              );
            })}
          </ul>
        ) : null}
      </div>
    </div>
  );
}

// --- الجهة المستلمة ---

function AudienceStep({ content, locale, form, set, options, onEmpty }: StepProps & { onEmpty: () => void }) {
  const text = content.composer;
  const number = new Intl.NumberFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB");
  const [query, setQuery] = useState("");
  const [people, setPeople] = useState<{ id: number; name: string; username: string }[]>([]);
  const selected = useMemo(() => new Set(form.audiences.map(audienceKey)), [form.audiences]);
  const everyone = selected.has("ALL:");

  useEffect(() => {
    let current = true;
    const timer = window.setTimeout(() => {
      void notificationsApi.users(query.trim()).then((result) => {
        if (current && result.ok) setPeople(result.data);
      });
    }, 250);
    return () => { current = false; window.clearTimeout(timer); };
  }, [query]);

  function toggle(row: AudienceRow) {
    const audiences = toggleAudience(form.audiences, row);
    if (!audiences.length) onEmpty();
    set("audiences", audiences);
  }

  function setChildren(id: string, include: boolean) {
    set("audiences", form.audiences.map((row) => (row.kind === "UNIT" && row.id === id ? { ...row, include_descendants: include } : row)));
  }

  const nothing = !options.can_target_everyone && !options.units.length && !options.positions.length && !people.length && !query;

  return (
    <div className={styles.listPanel}>
      {nothing ? <p className={forms.empty}>{text.noAccess}</p> : null}
      {options.can_target_everyone ? (
        <label className={styles.switch}>
          <input type="checkbox" checked={everyone} onChange={() => toggle({ kind: "ALL", label: text.everyone })} />
          <span><strong>{text.everyone}</strong></span>
        </label>
      ) : null}
      {!everyone ? (
        <>
          <Group title={text.units} hidden={!options.units.length}>
            {options.units.map((unit) => {
              const id = String(unit.id);
              const row = form.audiences.find((item) => item.kind === "UNIT" && item.id === id);
              return (
                <li key={unit.id}>
                  <label className={styles.choice}>
                    <input type="checkbox" checked={!!row} onChange={() => toggle({ kind: "UNIT", id, include_descendants: true, label: unit.name })} />
                    <span>{unit.name} <span className={styles.itemTime}>· {unit.type}</span></span>
                    <span className={styles.choiceMeta}>{number.format(unit.members)} {text.members}</span>
                  </label>
                  {row ? (
                    <label className={styles.choice} style={{ paddingInlineStart: 38, fontSize: 13 }}>
                      <input type="checkbox" checked={row.include_descendants !== false} onChange={(event) => setChildren(id, event.target.checked)} />
                      {text.includeChildren}
                    </label>
                  ) : null}
                </li>
              );
            })}
          </Group>
          <Group title={text.positions} hidden={!options.positions.length}>
            {options.positions.map((position) => (
              <li key={position.id}>
                <label className={styles.choice}>
                  <input type="checkbox" checked={selected.has(`POSITION:${position.id}`)}
                    onChange={() => toggle({ kind: "POSITION", id: String(position.id), label: position.name })} />
                  <span>{position.name}</span>
                  <span className={styles.choiceMeta}>{position.unit}</span>
                </label>
              </li>
            ))}
          </Group>
          <Group title={text.userTypes} hidden={!options.user_types.length}>
            {options.user_types.map((type) => (
              <li key={type.id}>
                <label className={styles.choice}>
                  <input type="checkbox" checked={selected.has(`USER_TYPE:${type.id}`)}
                    onChange={() => toggle({ kind: "USER_TYPE", id: type.id, label: type.name })} />
                  <span>{type.name}</span>
                </label>
              </li>
            ))}
          </Group>
          <div className={styles.group}>
            <h3 className={styles.groupTitle}>{text.people}</h3>
            <input className={styles.search} type="search" value={query} placeholder={text.findPeople} aria-label={text.findPeople}
              onChange={(event) => setQuery(event.target.value)} />
            <ul className={styles.choices}>
              {people.map((person) => (
                <li key={person.id}>
                  <label className={styles.choice}>
                    <input type="checkbox" checked={selected.has(`USER:${person.id}`)}
                      onChange={() => toggle({ kind: "USER", id: String(person.id), label: person.name })} />
                    <span>{person.name}</span>
                    <span className={styles.choiceMeta} dir="ltr">@{person.username}</span>
                  </label>
                </li>
              ))}
            </ul>
          </div>
        </>
      ) : null}
    </div>
  );
}

function Group({ title, hidden, children }: { title: string; hidden: boolean; children: React.ReactNode }) {
  if (hidden) return null;
  return (
    <div className={styles.group}>
      <h3 className={styles.groupTitle}>{title}</h3>
      <ul className={styles.choices}>{children}</ul>
    </div>
  );
}
