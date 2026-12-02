"use client";

import { BriefcaseBusiness, Activity, Award, CalendarDays, ChevronDown, ChevronLeft, FolderOpen, HeartPulse, IdCard, Inbox, KeyRound, Layers, List, LoaderCircle, Pencil, Settings, UserCog, MapPin, Microscope, PhoneCall, Presentation, School, Search, ShieldCheck, UserRound, X, Users, UsersRound, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { POLICY_SECTIONS, hrApi, type PolicyField, type PolicyResponse, type PolicySection, type ScopedMode, type SelfMode, type StaffRow } from "@/lib/hr";
import { organisationApi, type Unit } from "@/lib/organisation";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import { PageBanner } from "../../../profile/DocumentsHome";
import { HR_PATH, hrLinksFor } from "../sections";
import styles from "./policy.module.css";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };

const ICONS: Record<PolicySection, LucideIcon> = {
  names: IdCard, mother: Users, birth: CalendarDays, health: HeartPulse, employment: BriefcaseBusiness, personal: Activity, address: MapPin, contact: PhoneCall,
  emergency: PhoneCall, qualifications: School, documents: FolderOpen,
  teaching: Presentation, research: Microscope, training: Award, supervision: UsersRound,
};

const T = {
  ar: {
    title: "سياسة الملف الشخصي", crumb: "سياسة الملف",
    intro: "حدّد لكل قسم من الملف ماذا يستطيع الموظف أن يفعل بملفه هو. الموارد البشرية تعدّل حسب صلاحياتها دائماً (الصلاحية العامة أو صلاحية القسم).",
    scenarios: [
      ["الكل يعدّل", "اجعل القسم «يعدّل مباشرة» أو «بموافقة»."],
      ["حقول محددة فقط", "افتح أقساماً بعينها واترك البقية «يرى فقط»."],
      ["الصلاحية يمنا فقط", "اترك الأقسام «يرى فقط» أو «مخفي»، وامنح موظفي التوظيف صلاحية القسم من مركز الصلاحيات."],
    ],
    section: "القسم", employee: "ما يفعله الموظف بملفه", hrCode: "صلاحية الموارد البشرية لهذا القسم",
    save: "حفظ السياسة", saved: "حُفظت السياسة.", failed: "لم تُحفظ.", readOnly: "تعرض السياسة فقط؛ تغييرها للمدير العام أو من يملك «إدارة سياسة الملف الشخصي».",
    unsaved: "تغييرات غير محفوظة", itemsNote: "قسم بعناصر متعددة: لا خيار «بموافقة»؛ الوثيقة التي يرفعها الموظف تبقى بانتظار التوثيق.",
    sections: {
      names: "الاسم الرباعي واللقب", mother: "اسم الأم", birth: "الولادة", health: "الحالة الصحية", employment: "البيانات الوظيفية", personal: "الجنس والحالة الاجتماعية والجنسية",
      address: "عنوان السكن", contact: "معلومات التواصل (البريد ورقم الهاتف)", emergency: "جهات الطوارئ", qualifications: "الشهادات الدراسية", documents: "الوثائق الشخصية",
      teaching: "الخبرة التدريسية", research: "البحوث والإنتاج العلمي", training: "الدورات والتطوير المهني", supervision: "الإشراف العلمي",
    },
    modes: { hidden: "مخفي عنه", view: "يرى فقط", request: "يعدّل بموافقة الموارد البشرية", direct: "يعدّل مباشرة" },
    inbox: "صندوق طلبات التعديل", access: "منح صلاحيات الأقسام",
    customise: "تخصيص الحقول", customised: "حقل مخصّص", inherit: "مثل القسم",
    fieldsHint: "اترك الحقل «مثل القسم»، أو اختر له خياراً مختلفاً عن قسمه.",
  },
  en: {
    title: "Profile policy", crumb: "Profile policy",
    intro: "For each section, decide what staff may do with their own record. HR always edits by its permissions (all sections or a section code).",
    scenarios: [
      ["Everyone edits", "Set the section to “edit directly” or “with approval”."],
      ["Specific fields only", "Open some sections and keep the rest “view only”."],
      ["Only us", "Keep sections “view only” or “hidden”, and give HR clerks the section permission in the access centre."],
    ],
    section: "Section", employee: "What staff do with their own", hrCode: "HR permission for this section",
    save: "Save policy", saved: "Policy saved.", failed: "Not saved.", readOnly: "View only; changing it needs a superuser or “Manage the profile policy”.",
    unsaved: "Unsaved changes", itemsNote: "A section of items: no “with approval”; documents staff upload stay pending verification.",
    sections: {
      names: "Full name", mother: "Mother's name", birth: "Birth", health: "Health", employment: "Employment", personal: "Gender, marital status, nationality",
      address: "Home address", contact: "Contact info (email and phone)", emergency: "Emergency contacts", qualifications: "Qualifications", documents: "Personal documents",
      teaching: "Teaching experience", research: "Research output", training: "Training courses", supervision: "Supervision",
    },
    modes: { hidden: "Hidden", view: "View only", request: "Edit with HR approval", direct: "Edit directly" },
    inbox: "Change requests inbox", access: "Grant section permissions",
    customise: "Customise fields", customised: "customised", inherit: "Same as section",
    fieldsHint: "Keep a field “same as section”, or give it its own choice.",
  },
};

export default function PolicyView({ locale, dictionary }: Props) {
  const { home, administration } = dictionary;
  const text = T[locale];
  const [saved, setSaved] = useState<Record<PolicySection, ScopedMode> | null>(null);
  const [draft, setDraft] = useState<Record<PolicySection, ScopedMode> | null>(null);
  // النطاق: الكلية كلها (null) أو وحدة بعينها، وقواعد الكلية للعرض بجانب «مثل الكلية»
  const [unit, setUnit] = useState<number | null>(null);
  const [children, setChildren] = useState(true);
  const [savedChildren, setSavedChildren] = useState(true);
  const [college, setCollege] = useState<Record<PolicySection, SelfMode> | null>(null);
  const [ruled, setRuled] = useState<PolicyResponse["units"]>([]);
  // منح فردي: موظف بعينه بدل الوحدة، والموظفون الذين لهم قواعد خاصة، والبحث عن موظف بالاسم
  const [person, setPerson] = useState<{ id: number; name: string } | null>(null);
  const [people, setPeople] = useState<PolicyResponse["people"]>([]);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<StaffRow[]>([]);
  const [units, setUnits] = useState<Unit[]>([]);
  const [pending, setPending] = useState<number | null>(null);
  const [items, setItems] = useState<PolicySection[]>([]);
  const [canManage, setCanManage] = useState(false);
  // استثناءات الحقول: المحفوظ والمسودة، والمفتوح من الأقسام
  const [savedFields, setSavedFields] = useState<Partial<Record<PolicySection, PolicyField[]>>>({});
  const [fieldDraft, setFieldDraft] = useState<Record<string, SelfMode | "inherit">>({});
  const [expanded, setExpanded] = useState<PolicySection | null>(null);
  const fieldKey = (section: PolicySection, name: string) => `field:${section}.${name}`;
  const fieldValue = (section: PolicySection, row: PolicyField) => fieldDraft[fieldKey(section, row.name)] ?? row.mode ?? "inherit";
  const fieldChanges = () => Object.fromEntries(Object.entries(fieldDraft).filter(([key, value]) => {
    const [section, name] = key.slice(6).split(".");
    const row = savedFields[section as PolicySection]?.find((item) => item.name === name);
    return (row?.mode ?? "inherit") !== value;
  }));
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ tone: "ok" | "error"; text: string } | null>(null);

  function loaded(data: PolicyResponse) {
    setSaved(data.modes);
    setDraft(data.modes);
    setItems(data.item_sections);
    setCanManage(data.can_manage);
    setSavedFields(data.fields);
    setFieldDraft({});
    setCollege(data.college);
    setRuled(data.units);
    setPeople(data.people ?? []);
    setChildren(data.include_children);
    setSavedChildren(data.include_children);
  }

  useEffect(() => {
    let live = true;
    void hrApi.policy(unit, person?.id ?? null).then((result) => {
      if (!live) return;
      if (!result.ok) return setNotice({ tone: "error", text: text.failed });
      // من لا يدير السياسة يصله can_manage فقط
      if (!result.data.modes) return setNotice({ tone: "error", text: text.failed });
      loaded(result.data);
    });
    return () => { live = false; };
  }, [unit, person, text.failed]);

  // بحث عن موظف بالاسم (بعد توقف الكتابة قليلاً)
  useEffect(() => {
    const wanted = query.trim();
    if (wanted.length < 2) return;
    const timer = window.setTimeout(() => {
      void hrApi.staff({ search: wanted, page_size: 8 }).then((result) => setFound(result.ok ? result.data.results : []));
    }, 300);
    return () => window.clearTimeout(timer);
  }, [query]);

  function pickPerson(row: { id: number; name: string }) {
    setNotice(null);
    setExpanded(null);
    setUnit(null);
    setPerson(row);
    setQuery("");
    setFound([]);
  }

  useEffect(() => {
    void hrApi.inbox().then((result) => setPending(result.ok ? result.data.counts.PENDING : null));
  }, []);

  useEffect(() => {
    void organisationApi.allUnits().then((result) => {
      if (result.ok) setUnits(result.data.filter((row) => row.is_active !== false));
    });
  }, []);

  // القوالب الثلاثة: تملأ الجدول فقط (مسودة)، والحفظ بزر «حفظ السياسة».
  function applyPreset(index: number) {
    if (!draft) return;
    const next = { ...draft };
    for (const key of POLICY_SECTIONS) {
      const isItems = items.includes(key);
      next[key] = index === 0 ? (isItems ? "direct" : "request") : "view";
    }
    setDraft(next);
    setFieldDraft(Object.fromEntries(POLICY_SECTIONS.flatMap((key) => (savedFields[key] ?? []).map((row) => [fieldKey(key, row.name), "inherit" as const]))));
    setExpanded(index === 1 ? "names" : null);
    setNotice({ tone: "ok", text: [
      locale === "ar" ? "عُبّئ الجدول: كل الأقسام يعدّلها الموظف (البيانات بموافقة، الشهادات والوثائق والطوارئ مباشرة). راجِع ثم احفظ." : "Filled: staff edit every section. Review, then save.",
      locale === "ar" ? "كل الأقسام «يرى فقط». افتح «تخصيص الحقول» تحت أي قسم واختر الحقول المسموحة، ثم احفظ." : "All view only. Open “Customise fields” and pick the allowed fields, then save.",
      locale === "ar" ? "كل الأقسام «يرى فقط»: التعديل للموارد البشرية بصلاحياتها. احفظ، ثم امنح موظفي التوظيف صلاحيات الأقسام." : "All view only: HR edits by its permissions. Save, then grant section permissions.",
    ][index] });
  }

  const dirty = Boolean(saved && draft && (POLICY_SECTIONS.some((key) => saved[key] !== draft[key]) || Object.keys(fieldChanges()).length
    || (unit !== null && children !== savedChildren)));

  async function save() {
    if (!draft || !saved) return;
    setBusy(true);
    const changed = {
      ...Object.fromEntries(POLICY_SECTIONS.filter((key) => saved[key] !== draft[key]).map((key) => [key, draft[key]])),
      ...fieldChanges(),
    };
    const result = await hrApi.savePolicy(changed, unit, children, person?.id ?? null);
    setBusy(false);
    if (!result.ok) return setNotice({ tone: "error", text: result.error.kind === "forbidden" ? text.readOnly : text.failed });
    loaded(result.data);
    setNotice({ tone: "ok", text: text.saved });
  }

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{home.hr.title}</Link></li>
              <li aria-current="page">{text.crumb}</li>
            </ol>
          </nav>
          <PageBanner title={text.title} subtitle={text.intro} icon={ShieldCheck} />

          <section className={styles.scope}>
            <span className={styles.scopeArt} aria-hidden><FolderOpen size={64} strokeWidth={1.2} /><ShieldCheck size={30} className={styles.scopeShield} /></span>
            <label className={styles.scopeField}>
              <span><i className={styles.scopeIcon} aria-hidden><Layers size={15} /></i> {locale === "ar" ? "تسري هذه القواعد على" : "These rules apply to"}</span>
              <select value={person ? `p${person.id}` : unit ?? ""} onChange={(event) => {
                const value = event.target.value;
                setNotice(null); setExpanded(null);
                if (value.startsWith("p")) {
                  const row = people.find((item) => `p${item.id}` === value);
                  if (row) pickPerson(row);
                  return;
                }
                setPerson(null);
                setUnit(value ? Number(value) : null);
              }}>
                <option value="">{locale === "ar" ? "كل الكلية" : "The whole college"}</option>
                {person && !people.some((item) => item.id === person.id) ? <option value={`p${person.id}`}>{person.name}</option> : null}
                {people.length ? (
                  <optgroup label={locale === "ar" ? "موظفون لهم قواعد خاصة" : "Staff with their own rules"}>
                    {people.map((row) => <option key={`p${row.id}`} value={`p${row.id}`}>{row.name} ({row.rules})</option>)}
                  </optgroup>
                ) : null}
                {ruled.length ? (
                  <optgroup label={locale === "ar" ? "وحدات لها قواعد خاصة" : "Units with their own rules"}>
                    {ruled.map((row) => <option key={`r${row.id}`} value={row.id}>{row.name} ({row.rules})</option>)}
                  </optgroup>
                ) : null}
                <optgroup label={locale === "ar" ? "كل الوحدات" : "All units"}>
                  {units.filter((row) => !ruled.some((item) => item.id === row.id)).map((row) => (
                    <option key={row.id} value={row.id}>{(locale === "ar" ? row.name_ar : null) || row.name_en}</option>
                  ))}
                </optgroup>
              </select>
            </label>
            <div className={styles.personPick}>
              <span><UserRound size={15} aria-hidden /> {locale === "ar" ? "أو اختر موظفاً بعينه" : "Or pick one employee"}</span>
              <div className={styles.personSearch}>
                <Search size={15} aria-hidden />
                <input value={query} onChange={(event) => { setQuery(event.target.value); if (event.target.value.trim().length < 2) setFound([]); }}
                  placeholder={locale === "ar" ? "ابحث باسم الموظف أو اسم الدخول…" : "Search by name or username…"} />
              </div>
              {found.length ? (
                <ul className={styles.personResults}>
                  {found.map((row) => (
                    <li key={row.id}><button type="button" onClick={() => pickPerson(row)}>{row.name || row.username} <small>@{row.username}</small></button></li>
                  ))}
                </ul>
              ) : null}
              {person ? (
                <span className={styles.personChip}>
                  {person.name}
                  <button type="button" aria-label={locale === "ar" ? "رجوع إلى الكلية" : "Back to college"} onClick={() => { setPerson(null); setNotice(null); }}><X size={13} /></button>
                </span>
              ) : null}
            </div>
            {unit !== null ? (
              <label className={styles.childToggle}>
                <input type="checkbox" checked={children} disabled={!canManage} onChange={(event) => setChildren(event.target.checked)} />
                {locale === "ar" ? "تشمل الوحدات والشعب التابعة لها" : "Include its sub-units"}
              </label>
            ) : null}
            <p className={styles.muted}>
              {person
                ? (locale === "ar" ? "قواعد هذا الموظف له وحده، وتتقدّم على قواعد وحدته والكلية. اترك القسم «حسب وحدته أو الكلية» ليبقى كما هو." : "This employee's own rules override their unit and the college. Keep “as unit or college” to leave a section unchanged.")
                : unit === null
                ? (locale === "ar" ? "قواعد الكلية تسري على كل موظف ليس لوحدته قاعدة خاصة." : "College rules apply to everyone whose unit has no rule of its own.")
                : (locale === "ar" ? "قواعد هذه الوحدة تتقدّم على قواعد الكلية لموظفيها فقط. اترك القسم «مثل الكلية» ليبقى كما هو في الكلية." : "This unit's rules override the college for its staff only. Keep a section “same as college” to leave it unchanged.")}
            </p>
          </section>

          <div className={styles.scenarios}>
            {text.scenarios.map(([title, body], index) => (
              <button key={title} type="button" className={styles.scenario} disabled={!draft || !canManage}
                onClick={() => applyPreset(index)}>
                <span className={styles.scenarioIcon} aria-hidden>{index === 0 ? <Pencil size={20} /> : index === 1 ? <List size={20} /> : <Users size={20} />}</span>
                <span className={styles.scenarioText}><strong>{title}</strong><p>{body}</p>
                <span className={styles.apply}>{locale === "ar" ? "طبّق على الجدول ←" : "Apply to the table →"}</span></span>
              </button>
            ))}
          </div>

          <section className={styles.panel}>
            {!draft ? <p className={styles.muted}><LoaderCircle size={16} className={styles.spin} aria-hidden /></p> : (
              <>
                {!canManage ? <p className={styles.note}>{text.readOnly}</p> : null}
                <div className={styles.table} role="table">
                  <div className={styles.headRow} role="row">
                    <span role="columnheader"><Layers size={16} aria-hidden /> {text.section}</span>
                    <span role="columnheader"><Settings size={16} aria-hidden /> {text.employee}</span>
                    <span role="columnheader"><UserCog size={16} aria-hidden /> {text.hrCode}</span>
                  </div>
                  {POLICY_SECTIONS.map((key) => {
                    const Icon = ICONS[key];
                    const isItems = items.includes(key);
                    const fields = savedFields[key] ?? [];
                    const custom = fields.filter((row) => fieldValue(key, row) !== "inherit").length;
                    const open = expanded === key;
                    return (
                      <div key={key} className={styles.group}>
                      <div className={styles.row} role="row" data-changed={saved && saved[key] !== draft[key] ? true : undefined}>
                        <span className={styles.name} role="cell">
                          <span className={styles.icon} aria-hidden><Icon size={16} /></span>
                          <span className={styles.nameText}>
                            {text.sections[key]}
                            {fields.length ? (
                              <button type="button" className={styles.customise} aria-expanded={open} onClick={() => setExpanded(open ? null : key)}>
                                <ChevronDown size={13} aria-hidden data-open={open || undefined} /> {text.customise}
                                {custom ? <span className={styles.badge}>{custom} {text.customised}</span> : null}
                              </button>
                            ) : null}
                          </span>
                        </span>
                        <span role="cell">
                          <select value={draft[key]} disabled={!canManage} data-mode={draft[key]}
                            onChange={(event) => setDraft({ ...draft, [key]: event.target.value as ScopedMode })}>
                            {unit !== null && college ? <option value="inherit">{locale === "ar" ? "مثل الكلية" : "Same as college"} ({text.modes[college[key]]})</option> : null}
                            {person ? <option value="inherit">{locale === "ar" ? "حسب وحدته أو الكلية" : "As unit or college"}</option> : null}
                            {(["hidden", "view", "request", "direct"] as const).filter((mode) => !(isItems && mode === "request")).map((mode) => (
                              <option key={mode} value={mode}>{text.modes[mode]}</option>
                            ))}
                          </select>
                          {isItems ? <small className={styles.muted}>{text.itemsNote}</small> : null}
                        </span>
                        <code role="cell" className={styles.code}>hr.change_{key}</code>
                      </div>
                      {open ? (
                        <div className={styles.fields}>
                          <p className={styles.muted}>{text.fieldsHint}</p>
                          {fields.map((row) => {
                            const value = fieldValue(key, row);
                            return (
                              <label key={row.name} className={styles.fieldRow} data-custom={value !== "inherit" || undefined}>
                                <span>{row.label}</span>
                                <select value={value} disabled={!canManage} data-mode={value === "inherit" ? draft[key] : value}
                                  onChange={(event) => setFieldDraft({ ...fieldDraft, [fieldKey(key, row.name)]: event.target.value as SelfMode | "inherit" })}>
                                  <option value="inherit">{text.inherit} ({text.modes[draft[key] === "inherit" ? (college?.[key] ?? "view") : draft[key]]})</option>
                                  {(["hidden", "view", "request", "direct"] as const).map((mode) => <option key={mode} value={mode}>{text.modes[mode]}</option>)}
                                </select>
                              </label>
                            );
                          })}
                        </div>
                      ) : null}
                      </div>
                    );
                  })}
                </div>
                <div className={styles.footer}>
                  <span className={styles.spacer} />
                  {notice ? <span className={styles.notice} data-tone={notice.tone}>{notice.text}</span> : dirty ? <span className={styles.dirty}>{text.unsaved}</span> : null}
                  {canManage ? (
                    <button type="button" className={styles.save} disabled={!dirty || busy} onClick={() => void save()}>
                      {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : null} {text.save}
                    </button>
                  ) : null}
                </div>
              </>
            )}
          </section>

          <nav className={styles.actions} aria-label={locale === "ar" ? "خطوات تالية" : "Next steps"}>
            {hrLinksFor(permissions, user.is_superuser === true).changes ? <Link href={`${HR_PATH}/changes`} className={styles.action}>
              <span className={styles.actionIcon} aria-hidden><Inbox size={20} /></span>
              <span className={styles.actionText}>
                <strong>{text.inbox}{pending ? <span className={styles.count}>{pending}</span> : null}</strong>
                <span>{locale === "ar" ? "طلبات الموظفين المعلّقة: القديم والجديد جنباً إلى جنب، مع موافقة أو رفض." : "Pending staff requests, old and new side by side."}</span>
              </span>
              <ChevronLeft size={18} className={styles.actionGo} aria-hidden />
            </Link> : null}
            {user.is_superuser === true ? <Link href="/roles?tab=people" className={styles.action}>
              <span className={styles.actionIcon} aria-hidden><KeyRound size={20} /></span>
              <span className={styles.actionText}>
                <strong>{text.access}</strong>
                <span>{locale === "ar" ? "اختر موظف التوظيف ← «اختيار صلاحيات» ← انقل صلاحية القسم (مثل تعديل الحالة الصحية) واحفظ." : "Pick the HR clerk → Pick permissions → move the section permission and save."}</span>
              </span>
              <ChevronLeft size={18} className={styles.actionGo} aria-hidden />
            </Link> : null}
          </nav>
        </div>
      )}
    </AppShell>
  );
}
