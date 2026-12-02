"use client";

import { AtSign, ChevronDown, Home, Network, PhoneCall, Plus, Star, UserRound } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { FieldErrors } from "@/lib/api";
import { geoApi, listOf, type Division } from "@/lib/hr";
import { named, organisationApi, type Membership } from "@/lib/organisation";
import {
  GENDERS, MARITAL, profileApi, RELATIONSHIPS,
  type AddressInput, type ContactInfo, type ContactInput, type EmergencyContact, type PersonalProfile, type ProfileInput, type ProfileResponse,
} from "@/lib/profile";
import forms from "../../contact-methods/contact-methods.module.css";
import items from "./items.module.css";
import styles from "./record.module.css";

type Content = Dictionary["home"]["hr"]["profile"];
type Country = { id: number; code: string; name_ar: string; name_en: string };
type Props = { userId: number | "me"; content: Content; locale: Locale; loading: string };

const BLANK_CONTACT: ContactInput = { name: "", relationship: "PARENT", phone: "", secondary_phone: "", is_primary: false, is_active: true };

function inputOf(profile: PersonalProfile | null, iraq: number | null): ProfileInput & { address: AddressInput } {
  const place = profile?.address;
  return {
    gender: profile?.gender ?? "",
    marital_status: profile?.marital_status ?? "",
    nationality: profile?.nationality?.id ?? null,
    address: {
      country: place?.country?.id ?? iraq,
      administrative_division: place?.administrative_division?.id ?? null,
      street: place?.street ?? "", alley: place?.alley ?? "", house_number: place?.house_number ?? "",
      building_number: place?.building_number ?? "", additional_details: place?.additional_details ?? "",
    },
  };
}

// --- الملف التفصيلي: الجنس والحالة الاجتماعية والجنسية، عنوان السكن، جهات الطوارئ ---

export default function ProfilePanel({ userId, content, locale, loading, cards = false, only }: Props & { cards?: boolean; only?: string[] }) {
  const [data, setData] = useState<ProfileResponse | "error" | null>(null);
  const [countries, setCountries] = useState<Country[]>([]);
  const [open, setOpen] = useState<string | null>(null);
  // انتماءات الشخص إلى الوحدات: للقراءة هنا، وتُدار من صفحة الوحدة. تختفي لمن لا يحق له عرض الهيكل.
  const [memberships, setMemberships] = useState<Membership[] | null>(null);

  const reload = useCallback(async () => {
    const result = await profileApi.get(userId);
    setData(result.ok ? result.data : "error");
  }, [userId]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    void geoApi.countries().then((result) => result.ok && setCountries(listOf(result.data) as Country[]));
    if (userId !== "me") void organisationApi.memberships({ user: userId }).then((result) => setMemberships(result.ok ? result.data : null));
    return () => window.clearTimeout(timer);
  }, [reload, userId]);

  if (data === null) return <p className={forms.hint}>{loading}</p>;
  if (data === "error") return <p className={forms.error}>{content.failed}</p>;
  const { profile, can_edit: editable, sections, contact: contactInfo, field_modes: fieldModes } = data;
  // لكل قسم ما يُسمح فيه (سياسة الملف للموظف، صلاحية القسم للموارد البشرية)؛ «بموافقة» يُرسل طلباً.
  const canPart = (part: string) => (sections ? ["edit", "request", "partial"].includes(sections[part]) : editable);
  const shownPart = (part: string) => sections?.[part] !== "hidden" && (!only || only.includes(part));
  const name = (row: { name_ar: string; name_en: string } | null | undefined) => (row ? (locale === "ar" ? row.name_ar : row.name_en) : "");
  const place = profile?.address;
  const contacts = profile?.emergency_contacts ?? [];
  const primary = contacts.find((row) => row.is_primary && row.is_active);
  const toggle = (key: string) => setOpen((current) => (current === key ? null : key));
  const isOpen = (key: string) => cards || open === key;

  const summaries = {
    personal: [profile?.gender ? content.genders[profile.gender] : "", profile?.marital_status ? content.marital[profile.marital_status] : "", name(profile?.nationality)]
      .filter(Boolean).join(" · ") || content.notFilled,
    address: place ? [...place.path.map(name), place.street].filter(Boolean).join(" — ") || content.notFilled : content.notFilled,
    info: [contactInfo?.email, contactInfo?.phone].filter(Boolean).join(" · ") || content.notFilled,
    contacts: contacts.filter((row) => row.is_active).length
      ? content.contactsSummary.replace("{count}", String(contacts.filter((row) => row.is_active).length)) + (primary ? ` · ${primary.name}` : "")
      : content.notFilled,
  };

  return (
    <div className={cards ? `${styles.form} ${styles.cards}` : styles.form}>
      {shownPart("personal") ? (
        <Block icon={<UserRound size={18} />} title={content.sections.personal} summary={summaries.personal} index={0}
          open={isOpen("personal")} onToggle={() => toggle("personal")}>
          {sections?.personal === "request" ? <p className={styles.editHint}>{locale === "ar" ? "تعديلك هنا يُرسل للموارد البشرية للموافقة." : "Changes here go to HR for approval."}</p>
            : sections?.personal === "partial" ? <p className={styles.editHint}>{locale === "ar" ? "تكدر تعدّل بعض حقول هذا القسم فقط؛ إذا غيّرت حقلاً غير مسموح يُرفض الحفظ." : "Only some fields here are editable."}</p> : null}
          <PersonalForm userId={userId} profile={profile} countries={countries} content={content} locale={locale} editable={canPart("personal")}
            onSaved={reload} part="personal" />
        </Block>
      ) : null}
      {shownPart("address") ? (
        <Block icon={<Home size={18} />} title={content.sections.address} summary={summaries.address} index={1}
          open={isOpen("address")} onToggle={() => toggle("address")}>
          {sections?.address === "request" ? <p className={styles.editHint}>{locale === "ar" ? "تعديلك هنا يُرسل للموارد البشرية للموافقة." : "Changes here go to HR for approval."}</p>
            : sections?.address === "partial" ? <p className={styles.editHint}>{locale === "ar" ? "تكدر تعدّل بعض حقول هذا القسم فقط؛ إذا غيّرت حقلاً غير مسموح يُرفض الحفظ." : "Only some fields here are editable."}</p> : null}
          <PersonalForm userId={userId} profile={profile} countries={countries} content={content} locale={locale} editable={canPart("address")}
            onSaved={reload} part="address" />
        </Block>
      ) : null}
      {shownPart("contact") && contactInfo ? (
        <Block icon={<AtSign size={18} />} title={locale === "ar" ? "معلومات التواصل" : "Contact info"} summary={summaries.info} index={2}
          open={isOpen("info")} onToggle={() => toggle("info")}>
          {sections?.contact === "request" ? <p className={styles.editHint}>{locale === "ar" ? "تعديلك هنا يُرسل للموارد البشرية للموافقة." : "Changes here go to HR for approval."}</p>
            : sections?.contact === "partial" ? <p className={styles.editHint}>{locale === "ar" ? "تكدر تعدّل بعض حقول هذا القسم فقط." : "Only some fields here are editable."}</p> : null}
          <ContactInfoForm userId={userId} info={contactInfo} content={content} locale={locale} onSaved={reload}
            canEdit={(field) => (fieldModes && Object.keys(fieldModes).length
              ? ["direct", "request"].includes(fieldModes[`contact.${field}`] ?? "")
              : canPart("contact"))} />
        </Block>
      ) : null}
      {shownPart("emergency") ? (
        <Block icon={<PhoneCall size={18} />} title={content.sections.contacts} summary={summaries.contacts} index={2}
          open={isOpen("contacts")} onToggle={() => toggle("contacts")}>
          <Contacts userId={userId} contacts={contacts} content={content} editable={canPart("emergency")} onSaved={reload} />
        </Block>
      ) : null}
      {memberships && (!only || only.includes("memberships")) ? (
        <Block icon={<Network size={18} />} title={content.sections.memberships} index={3}
          summary={memberships.some(current)
            ? content.membershipsSummary.replace("{count}", String(memberships.filter(current).length))
            : content.notFilled}
          open={isOpen("memberships")} onToggle={() => toggle("memberships")}>
          <Memberships rows={memberships} content={content} locale={locale} />
        </Block>
      ) : null}
    </div>
  );
}

const today = () => new Date().toISOString().slice(0, 10);

function current(row: Membership) {
  return row.is_active && row.start_date <= today() && (row.end_date === null || row.end_date >= today());
}

function Memberships({ rows, content, locale }: { rows: Membership[]; content: Content; locale: Locale }) {
  if (!rows.length) return <p className={forms.hint}>{content.noMemberships}</p>;
  const ordered = [...rows].sort((a, b) => Number(current(b)) - Number(current(a)) || b.start_date.localeCompare(a.start_date));
  return (
    <ul className={forms.list}>
      {ordered.map((row) => (
        <li key={row.id} className={forms.row} data-inactive={!current(row) || undefined}>
          <div className={forms.rowText}>
            <Link href={`/organisation/units/${row.organisation_unit.id}`} className={forms.rowValue}>{named(row.organisation_unit, locale)}</Link>
            <span className={forms.rowMeta}>
              {named(row.membership_type, locale)}
              {row.membership_type.is_primary ? ` · ${content.primaryMembership}` : ""}
              {" · "}{content.membershipPeriod.replace("{from}", row.start_date).replace("{until}", row.end_date ?? content.membershipOpen)}
              {!row.is_active ? ` · ${content.membershipCancelled}` : !current(row) ? ` · ${content.membershipEnded}` : ""}
            </span>
          </div>
        </li>
      ))}
    </ul>
  );
}

function Block({ icon, title, summary, index, open, onToggle, children }: {
  icon: ReactNode; title: string; summary: string; index: number; open: boolean; onToggle: () => void; children: ReactNode;
}) {
  const id = `profile-part-${index}`;
  return (
    <section id={`${id}-card`} className={styles.section} data-open={open || undefined} style={{ "--i": index } as React.CSSProperties}>
      <button type="button" className={styles.sectionHead} aria-expanded={open} aria-controls={id} onClick={onToggle}>
        <span className={styles.sectionIcon} aria-hidden>{icon}</span>
        <span className={styles.sectionText}>
          <span className={styles.sectionTitle}>{title}</span>
          <span className={styles.sectionSummary}>{summary}</span>
        </span>
        <ChevronDown className={styles.sectionCaret} size={18} aria-hidden />
      </button>
      {open ? <div id={id} className={styles.sectionBody}>{children}</div> : null}
    </section>
  );
}

// --- البيانات الشخصية أو العنوان: نموذج واحد يحفظ الجزء المعروض ---

function PersonalForm({ userId, profile, countries, content, locale, editable, onSaved, part }: {
  userId: number | "me"; profile: PersonalProfile | null; countries: Country[]; content: Content; locale: Locale; editable: boolean;
  onSaved: () => Promise<void>; part: "personal" | "address";
}) {
  const iraq = countries.find((row) => row.code === "IQ")?.id ?? null;
  const [value, setValue] = useState(() => inputOf(profile, iraq));
  const initialPath = profile?.address?.path ?? [];
  const [governorate, setGovernorate] = useState<number | null>(initialPath[0]?.id ?? null);
  const [district, setDistrict] = useState<number | null>(initialPath[1]?.id ?? null);
  const [governorates, setGovernorates] = useState<Division[]>([]);
  const [districts, setDistricts] = useState<Division[]>([]);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState("");
  const name = (row: { name_ar: string; name_en: string }) => (locale === "ar" ? row.name_ar : row.name_en);
  const country = value.address.country ?? iraq;

  useEffect(() => {
    if (part !== "address" || country === null) return;
    let live = true;
    void geoApi.divisions({ country }).then((result) => live && result.ok && setGovernorates(listOf(result.data)));
    return () => {
      live = false;
    };
  }, [part, country]);

  useEffect(() => {
    if (governorate === null) return;
    let live = true;
    void geoApi.divisions({ parent: governorate }).then((result) => live && result.ok && setDistricts(listOf(result.data)));
    return () => {
      live = false;
    };
  }, [governorate]);

  const error = (key: string) => errors[key]?.[0] ?? (errors.address as unknown as Record<string, string[]> | undefined)?.[key]?.[0];
  const setAddress = (key: keyof AddressInput, next: string | number | null) =>
    setValue((current) => ({ ...current, address: { ...current.address, [key]: next } }));

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setSaving(true);
    setNotice("");
    const input: ProfileInput = part === "personal"
      ? { gender: value.gender, marital_status: value.marital_status, nationality: value.nationality }
      : { gender: value.gender, marital_status: value.marital_status, nationality: value.nationality,
        address: { ...value.address, country, administrative_division: district ?? governorate } };
    const result = await profileApi.save(userId, input);
    setSaving(false);
    if (!result.ok) {
      setErrors(result.error.kind === "validation" ? result.error.fields : { detail: [content.failed] });
      return;
    }
    setErrors({});
    setNotice(content.saved);
    void onSaved();
  }

  const text = (key: "street" | "house_number", wide?: boolean) => (
    <label className={`${items.field} ${wide ? items.wide : ""}`}>
      <span>{content.fields[key]}</span>
      <input value={value.address[key]} disabled={!editable} onChange={(event) => setAddress(key, event.target.value)} />
    </label>
  );

  // --- القراءة فقط: قيم نصية بدل حقول معطّلة توحي بأنها قابلة للضغط ---
  if (!editable) {
    const place = profile?.address;
    const rows: [string, string][] = part === "personal"
      ? [
        [content.fields.gender, profile?.gender ? content.genders[profile.gender] : ""],
        [content.fields.marital_status, profile?.marital_status ? content.marital[profile.marital_status] : ""],
        [content.fields.nationality, profile?.nationality ? name(profile.nationality) : ""],
      ]
      : [
        [content.fields.governorate, initialPath[0] ? name(initialPath[0]) : ""],
        [content.fields.district, initialPath[1] ? name(initialPath[1]) : ""],
        [content.fields.street, place?.street ?? ""],
        [content.fields.house_number, place?.house_number ?? ""],
        [content.fields.additional_details, place?.additional_details ?? ""],
      ];
    return (
      <dl className={items.facts}>
        {rows.map(([label, shown]) => (
          <div key={label}><dt>{label}</dt><dd data-empty={!shown || undefined}>{shown || content.notFilled}</dd></div>
        ))}
      </dl>
    );
  }

  return (
    <form onSubmit={(event) => void submit(event)} noValidate className={items.panel}>
      {part === "personal" ? (
        <div className={items.personalGrid}>
          <div className={items.choiceField}>
            <span>{content.fields.gender}</span>
            <div className={items.segmented} role="radiogroup" aria-label={content.fields.gender}>
              {GENDERS.map((key) => (
                <button key={key} type="button" role="radio" aria-checked={value.gender === key}
                  onClick={() => setValue((current) => ({ ...current, gender: current.gender === key ? "" : key }))}>
                  <span aria-hidden>{key === "MALE" ? "♂" : "♀"}</span> {content.genders[key]}
                </button>
              ))}
            </div>
          </div>
          <div className={items.choiceField}>
            <span>{content.fields.marital_status}</span>
            <div className={items.segmented} role="radiogroup" aria-label={content.fields.marital_status}>
              {MARITAL.map((key) => (
                <button key={key} type="button" role="radio" aria-checked={value.marital_status === key}
                  onClick={() => setValue((current) => ({ ...current, marital_status: current.marital_status === key ? "" : key }))}>
                  {content.marital[key]}
                </button>
              ))}
            </div>
          </div>
          <label className={items.field}>
            <span>{content.fields.nationality}</span>
            <select value={value.nationality ?? ""} disabled={!editable} onChange={(event) => setValue((current) => ({ ...current, nationality: event.target.value ? Number(event.target.value) : null }))}>
              <option value="">{content.choose}</option>
              {countries.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
            </select>
            {error("nationality") ? <small className={items.fieldError}>{error("nationality")}</small> : null}
          </label>
        </div>
      ) : (
        <div className={items.grid3}>
          <label className={items.field}>
            <span>{content.fields.governorate}</span>
            <select value={governorate ?? ""} disabled={!editable} onChange={(event) => { setGovernorate(event.target.value ? Number(event.target.value) : null); setDistrict(null); setDistricts([]); }}>
              <option value="">{content.choose}</option>
              {governorates.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
              {governorate !== null && !governorates.some((row) => row.id === governorate) && initialPath[0]
                ? <option value={governorate}>{name(initialPath[0])}</option> : null}
            </select>
          </label>
          <label className={items.field}>
            <span>{content.fields.district}</span>
            <select value={district ?? ""} disabled={!editable || governorate === null} onChange={(event) => setDistrict(event.target.value ? Number(event.target.value) : null)}>
              <option value="">{governorate === null ? content.governorateFirst : content.choose}</option>
              {districts.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
            </select>
            {error("administrative_division") ? <small className={items.fieldError}>{error("administrative_division")}</small> : null}
          </label>
          {text("street")}
          {text("house_number")}
          <label className={`${items.field} ${items.wide}`}>
            <span>{content.fields.additional_details}</span>
            <textarea rows={2} value={value.address.additional_details} disabled={!editable} placeholder={content.detailsHint}
              onChange={(event) => setAddress("additional_details", event.target.value)} />
          </label>
        </div>
      )}
      {error("detail") ? <p className={forms.error}>{error("detail")}</p> : null}
      {notice ? <p className={forms.success} role="status">{notice}</p> : null}
      {editable ? (
        <div className={forms.formActions}>
          <button type="submit" className={forms.primaryButton} disabled={saving}>{saving ? content.saving : content.save}</button>
        </div>
      ) : null}
    </form>
  );
}

// --- معلومات التواصل: البريد ورقم الهاتف الأساسي. كلاهما وسيلة دخول أيضاً، فيحكمهما قسم «contact» في سياسة الملف ---

function ContactInfoForm({ userId, info, content, locale, canEdit, onSaved }: {
  userId: number | "me"; info: ContactInfo; content: Content; locale: Locale; canEdit: (field: "email" | "phone") => boolean;
  onSaved: () => Promise<void>;
}) {
  const [value, setValue] = useState<ContactInfo>({ email: info.email ?? "", phone: info.phone ?? "" });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [notice, setNotice] = useState("");
  const [saving, setSaving] = useState(false);
  const fields = (["email", "phone"] as const).filter((field) => field in info);
  const editable = fields.some(canEdit);
  const labels = { email: locale === "ar" ? "البريد الإلكتروني" : "Email", phone: locale === "ar" ? "رقم الهاتف" : "Phone" };

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    const changed = Object.fromEntries(fields.filter((field) => canEdit(field) && (value[field] ?? "") !== (info[field] ?? ""))
      .map((field) => [field, value[field] ?? ""]));
    if (!Object.keys(changed).length) return;
    setSaving(true);
    setNotice("");
    const result = await profileApi.saveContact(userId, changed);
    setSaving(false);
    if (!result.ok) {
      setErrors(result.error.kind === "validation" ? result.error.fields : { detail: [content.failed] });
      return;
    }
    setErrors({});
    setNotice(content.saved);
    void onSaved();
  }

  if (!editable) {
    return (
      <dl className={items.facts}>
        {fields.map((field) => (
          <div key={field}><dt>{labels[field]}</dt><dd dir="ltr" data-empty={!info[field] || undefined}>{info[field] || content.notFilled}</dd></div>
        ))}
      </dl>
    );
  }
  return (
    <form onSubmit={(event) => void submit(event)} noValidate className={items.panel}>
      <div className={items.personalGrid}>
        {fields.map((field) => (
          <label key={field} className={items.field}>
            <span>{labels[field]}</span>
            <input dir="ltr" type={field === "email" ? "email" : "tel"} inputMode={field === "email" ? "email" : "tel"}
              placeholder={field === "phone" ? "07XX XXX XXXX" : "name@example.com"} value={value[field] ?? ""} disabled={!canEdit(field)}
              onChange={(event) => setValue((current) => ({ ...current, [field]: event.target.value }))} />
            {errors[field]?.[0] ? <small className={items.fieldError}>{errors[field][0]}</small> : null}
          </label>
        ))}
      </div>
      <p className={styles.editHint}>{locale === "ar" ? "البريد ورقم الهاتف يُستعملان لتسجيل الدخول أيضاً." : "Email and phone are also used to sign in."}</p>
      {errors.detail?.[0] ? <p className={forms.error}>{errors.detail[0]}</p> : null}
      {notice ? <p className={forms.success} role="status">{notice}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={saving}>{saving ? content.saving : content.save}</button>
      </div>
    </form>
  );
}

// --- جهات الطوارئ: إضافة، تعيين أساسية، تعطيل/تفعيل ---

function Contacts({ userId, contacts, content, editable, onSaved }: {
  userId: number | "me"; contacts: EmergencyContact[]; content: Content; editable: boolean; onSaved: () => Promise<void>;
}) {
  const [adding, setAdding] = useState(false);
  const [value, setValue] = useState<ContactInput>(BLANK_CONTACT);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [saving, setSaving] = useState(false);
  const set = <K extends keyof ContactInput>(key: K, next: ContactInput[K]) => setValue((current) => ({ ...current, [key]: next }));

  async function add(event: React.FormEvent) {
    event.preventDefault();
    setSaving(true);
    const result = await profileApi.addContact(userId, value);
    setSaving(false);
    if (!result.ok) {
      setErrors(result.error.kind === "validation" ? result.error.fields : { detail: [content.failed] });
      return;
    }
    setErrors({});
    setValue(BLANK_CONTACT);
    setAdding(false);
    void onSaved();
  }

  async function update(contact: EmergencyContact, change: Partial<ContactInput>) {
    await profileApi.updateContact(userId, contact.id, change);
    void onSaved();
  }

  return (
    <div className={items.panel}>
      {contacts.length ? (
        <ul className={items.cards}>
          {contacts.map((contact) => (
            <li key={contact.id} className={items.card} data-tone={contact.is_active ? "identity" : "other"}>
              <div className={items.cardHead}>
                <strong>{contact.name}</strong>
                <span className={items.year}>{content.relationships[contact.relationship]}</span>
                {contact.is_primary && contact.is_active ? <span className={items.flag} data-state="top"><Star size={12} aria-hidden /> {content.primary}</span> : null}
                {!contact.is_active ? <span className={items.flag} data-state="expired">{content.inactive}</span> : null}
              </div>
              <dl className={items.facts}>
                <div><dt>{content.fields.phone}</dt><dd dir="ltr">{contact.phone}</dd></div>
                {contact.secondary_phone ? <div><dt>{content.fields.secondary_phone}</dt><dd dir="ltr">{contact.secondary_phone}</dd></div> : null}
              </dl>
              {editable ? (
                <div className={items.cardFoot}>
                  {contact.is_active && !contact.is_primary ? (
                    <button type="button" className={forms.linkButton} onClick={() => void update(contact, { is_primary: true })}>{content.makePrimary}</button>
                  ) : null}
                  <button type="button" className={forms.linkButton} onClick={() => void update(contact, { is_active: !contact.is_active, is_primary: false })}>
                    {contact.is_active ? content.deactivate : content.activate}
                  </button>
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      ) : <p className={items.empty}>{content.noContacts}</p>}

      {editable && !adding ? (
        <button type="button" className={forms.primaryButton} onClick={() => setAdding(true)}><Plus size={16} aria-hidden /> {content.addContact}</button>
      ) : null}
      {editable && adding ? (
        <form className={items.panel} onSubmit={(event) => void add(event)} noValidate>
          <div className={items.grid3}>
            <label className={items.field}>
              <span>{content.fields.name}</span>
              <input value={value.name} onChange={(event) => set("name", event.target.value)} aria-invalid={Boolean(errors.name) || undefined} />
              {errors.name ? <small className={items.fieldError}>{errors.name[0]}</small> : null}
            </label>
            <label className={items.field}>
              <span>{content.fields.relationship}</span>
              <select value={value.relationship} onChange={(event) => set("relationship", event.target.value as ContactInput["relationship"])}>
                {RELATIONSHIPS.map((key) => <option key={key} value={key}>{content.relationships[key]}</option>)}
              </select>
            </label>
            <label className={items.field}>
              <span>{content.fields.phone}</span>
              <input dir="ltr" inputMode="tel" value={value.phone} onChange={(event) => set("phone", event.target.value)} aria-invalid={Boolean(errors.phone) || undefined} />
              {errors.phone ? <small className={items.fieldError}>{errors.phone[0]}</small> : null}
            </label>
            <label className={items.field}>
              <span>{content.fields.secondary_phone}</span>
              <input dir="ltr" inputMode="tel" value={value.secondary_phone} onChange={(event) => set("secondary_phone", event.target.value)} />
            </label>
            <label className={items.check}>
              <input type="checkbox" checked={value.is_primary} onChange={(event) => set("is_primary", event.target.checked)} />
              <span>{content.makePrimary}</span>
            </label>
          </div>
          {errors.detail ? <p className={forms.error}>{errors.detail[0]}</p> : null}
          <div className={forms.formActions}>
            <button type="submit" className={forms.primaryButton} disabled={saving}>{saving ? content.saving : content.save}</button>
            <button type="button" className={forms.linkButton} onClick={() => { setAdding(false); setErrors({}); }}>{content.cancel}</button>
          </div>
        </form>
      ) : null}
    </div>
  );
}
