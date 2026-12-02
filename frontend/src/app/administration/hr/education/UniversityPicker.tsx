"use client";

import { Building2, MapPin, PenLine, Plus, School } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { api, type Query } from "@/lib/api";
import { fetchCurrentUser } from "@/lib/auth";
import { geoApi, listOf } from "@/lib/hr";
import styles from "./picker.module.css";

// --- اختيار الجامعة بالجغرافيا: الدولة ← المحافظة ← الجامعات فيها ← كلياتها؛ أو كتابة الاسم إن لم تكن في القائمة ---

type Place = { id: number; name_ar: string; name_en?: string; parent?: number | null };
type Country = { id: number; code: string; name_ar: string; name_en?: string };
type Row = {
  id: number; name_ar: string; name_en: string; is_active: boolean; parent: number | null;
  country: Country | null; administrative_division: Place | null; institution_type: { code: string } | null;
};
type Page = { results: Row[]; next: string | null } | Row[];

export type UniversityValue = { institution: number | null; name: string; country: string; college?: string };

const T = {
  ar: {
    country: "الدولة", governorate: "المحافظة", allGovernorates: "كل المحافظات", institution: "الجامعة أو المؤسسة", choose: "— اختر —",
    college: "الكلية أو المعهد", noCollege: "— بلا تحديد —", notListed: "غير موجودة في القائمة — اكتب اسمها", typed: "اسم الجامعة",
    backToList: "اختر من القائمة", count: "{n} مؤسسة", loading: "جارٍ التحميل…",
    empty: "لا مؤسسات مسجّلة في هذا المكان بعد؛ اكتب الاسم، ويمكن للإدارة إضافتها إلى سجل المؤسسات.",
    addUniversity: "إضافة جامعة جديدة للسجل", addCollege: "إضافة كلية لهذه الجامعة", nameAr: "الاسم بالعربية", nameEn: "الاسم بالإنجليزية (اختياري)",
    kind: "النوع", government: "جامعة حكومية", private: "جامعة / كلية أهلية", save: "حفظ في السجل", cancel: "إلغاء", saving: "جارٍ الحفظ…",
    pickGovernorate: "اختر المحافظة أولاً", similar: "متأكدة أنها جهة مختلفة عن الأسماء المتشابهة؟ أشّري هنا ثم احفظي", failed: "تعذّر الحفظ.",
    adminOnly: "متاح لمدير النظام فقط",
  },
  en: {
    country: "Country", governorate: "Governorate", allGovernorates: "All governorates", institution: "University or institution", choose: "— choose —",
    college: "College or institute", noCollege: "— not specified —", notListed: "Not listed — type its name", typed: "University name",
    backToList: "Pick from the list", count: "{n} institutions", loading: "Loading…",
    empty: "No institutions recorded here yet; type the name. Admins can add it to the institutions registry.",
    addUniversity: "Add a new university", addCollege: "Add a college to this university", nameAr: "Arabic name", nameEn: "English name (optional)",
    kind: "Type", government: "Public university", private: "Private university or college", save: "Save to registry", cancel: "Cancel", saving: "Saving…",
    pickGovernorate: "Choose the governorate first", similar: "Sure it differs from the similar names? Tick, then save", failed: "Could not save.",
    adminOnly: "System administrator only",
  },
};

// كل الصفحات (الخادم يعطي 100 في الصفحة كحدّ أقصى)
async function allPages(query: Query) {
  const out: Row[] = [];
  for (let page = 1; page <= 20; page += 1) {
    const result = await api.get<Page>("/api/institutions/", { ...query, page, page_size: 100 });
    if (!result.ok) break;
    const rows = Array.isArray(result.data) ? result.data : result.data.results;
    out.push(...rows);
    if (Array.isArray(result.data) || !result.data.next) break;
  }
  return out;
}

export default function UniversityPicker({ value, onChange, locale, error, label, withCollege = false }: {
  value: UniversityValue; onChange: (next: UniversityValue) => void; locale: "ar" | "en"; error?: string; label?: string; withCollege?: boolean;
}) {
  const text = T[locale];
  const [countries, setCountries] = useState<Country[]>([]);
  const [rows, setRows] = useState<Row[] | null>(null);
  const [children, setChildren] = useState<Row[]>([]);
  const [governorates, setGovernorates] = useState<Place[]>([]);
  const [countryId, setCountryId] = useState<number | null>(null);
  const [governorate, setGovernorate] = useState("");
  const [manual, setManual] = useState(value.institution === null && Boolean(value.name));
  const [admin, setAdmin] = useState(false);
  const [adding, setAdding] = useState<"university" | "college" | null>(null);
  const [reload, setReload] = useState(0);
  const name = (row: { name_ar: string; name_en?: string }) => (locale === "ar" ? row.name_ar : row.name_en || row.name_ar);

  useEffect(() => {
    let live = true;
    void geoApi.countries().then((result) => {
      if (!live || !result.ok) return;
      const list = listOf(result.data) as unknown as Country[];
      setCountries(list);
      const current = list.find((row) => row.name_ar === value.country || row.name_en === value.country) ?? list.find((row) => row.code === "IQ");
      setCountryId(current?.id ?? null);
    });
    return () => { live = false; };
    // الدولة الأولى فقط عند الفتح
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // إضافة الجامعات والكليات للسجل: لمدير النظام فقط
  useEffect(() => {
    let live = true;
    void fetchCurrentUser().then((result) => { if (live && result.status === "ok") setAdmin(result.user.is_superuser === true); });
    return () => { live = false; };
  }, []);

  useEffect(() => {
    if (countryId === null) return;
    let live = true;
    // الجامعات والمؤسسات العليا فقط (الكليات تُجلب عند اختيار جامعتها)
    void Promise.all([allPages({ country: countryId, is_active: true, parent: "root" }), geoApi.divisions({ country: countryId })]).then(([institutions, divisions]) => {
      if (!live) return;
      setRows(institutions);
      setGovernorates(divisions.ok ? (listOf(divisions.data) as unknown as Place[]) : []);
    });
    return () => { live = false; };
  }, [countryId, reload]);

  // الكليات والفروع التابعة للجامعة المختارة
  useEffect(() => {
    if (!value.institution) return;
    let live = true;
    void allPages({ parent: value.institution, is_active: true }).then((list) => { if (live) setChildren(list); });
    return () => { live = false; };
  }, [value.institution, reload]);

  // المحافظة: المؤسسة فيها مباشرة أو في قضاء تابع لها
  const shown = useMemo(() => (rows ?? []).filter((row) => !governorate || String(row.administrative_division?.id) === governorate
    || String(row.administrative_division?.parent ?? "") === governorate), [rows, governorate]);
  const colleges = value.institution ? children.filter((row) => row.institution_type?.code === "college") : [];
  const countryName = countries.find((row) => row.id === countryId)?.name_ar ?? value.country;

  function pickCountry(id: number) {
    setCountryId(id);
    setGovernorate("");
    setRows(null);
    const picked = countries.find((row) => row.id === id);
    onChange({ institution: null, name: manual ? value.name : "", country: picked?.name_ar ?? "", college: "" });
  }

  return (
    <fieldset className={styles.picker}>
      <legend><Building2 size={15} aria-hidden /> {label ?? text.institution}</legend>
      <div className={styles.row}>
        <label>
          <span><MapPin size={13} aria-hidden /> {text.country}</span>
          <select value={countryId ?? ""} onChange={(event) => pickCountry(Number(event.target.value))}>
            {countries.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
          </select>
        </label>
        {governorates.length && !manual ? (
          <label>
            <span>{text.governorate}</span>
            <select value={governorate} onChange={(event) => setGovernorate(event.target.value)}>
              <option value="">{text.allGovernorates}</option>
              {governorates.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
            </select>
          </label>
        ) : null}
        {manual ? (
          <label className={styles.grow}>
            <span><PenLine size={13} aria-hidden /> {text.typed}</span>
            <input value={value.name} onChange={(event) => onChange({ institution: null, name: event.target.value, country: countryName, college: value.college })}
              aria-invalid={Boolean(error) || undefined} />
            {rows?.length ? <button type="button" className={styles.link} onClick={() => { setManual(false); onChange({ institution: null, name: "", country: countryName, college: "" }); }}>{text.backToList}</button> : null}
          </label>
        ) : (
          <label className={styles.grow}>
            <span>{text.institution} <em>{rows === null ? text.loading : text.count.replace("{n}", String(shown.length))}</em></span>
            <select value={value.institution ?? ""} aria-invalid={Boolean(error) || undefined}
              onChange={(event) => {
                if (event.target.value === "manual") { setManual(true); onChange({ institution: null, name: "", country: countryName, college: "" }); return; }
                const row = (rows ?? []).find((item) => String(item.id) === event.target.value);
                setChildren([]);
                onChange({ institution: row?.id ?? null, name: row?.name_ar ?? "", country: row?.country?.name_ar ?? countryName, college: "" });
              }}>
              <option value="">{text.choose}</option>
              {shown.map((row) => <option key={row.id} value={row.id}>{name(row)}</option>)}
              <option value="manual">{text.notListed}</option>
            </select>
            {rows !== null && !shown.length ? <small className={styles.hint}>{text.empty}</small> : null}
          </label>
        )}
        {withCollege && !manual && colleges.length ? (
          <label className={styles.grow}>
            <span><School size={13} aria-hidden /> {text.college}</span>
            <select value={value.college ?? ""} onChange={(event) => onChange({ ...value, college: event.target.value })}>
              <option value="">{text.noCollege}</option>
              {colleges.map((row) => <option key={row.id} value={row.name_ar}>{name(row)}</option>)}
            </select>
          </label>
        ) : null}
      </div>
      {admin && !adding ? (
        <div className={styles.row}>
          {manual || !value.institution ? (
            <button type="button" className={styles.link} onClick={() => setAdding("university")}><Plus size={13} aria-hidden /> {text.addUniversity}</button>
          ) : null}
          {withCollege && !manual && value.institution ? (
            <button type="button" className={styles.link} onClick={() => setAdding("college")}><Plus size={13} aria-hidden /> {text.addCollege}</button>
          ) : null}
        </div>
      ) : null}
      {admin && adding ? (
        <AddInstitution text={text} mode={adding} parent={adding === "college" ? value.institution : null}
          governorates={governorates} governorate={governorate} initialName={adding === "university" && manual ? value.name : ""}
          onCancel={() => setAdding(null)}
          onSaved={(made) => {
            setAdding(null);
            setReload((n) => n + 1);
            if (adding === "college") onChange({ ...value, college: made.name_ar });
            else {
              setManual(false);
              setGovernorate(made.governorate);
              onChange({ institution: made.id, name: made.name_ar, country: countryName, college: "" });
            }
          }} />
      ) : null}
      {error ? <small className={styles.error}>{error}</small> : null}
    </fieldset>
  );
}

// --- نموذج صغير لإضافة جامعة أو كلية لسجل المؤسسات (الخادم يفحص التكرار ويسجّل بالتدقيق) ---

type Kind = { id: number; code: string };

function AddInstitution({ text, mode, parent, governorates, governorate, initialName, onCancel, onSaved }: {
  text: (typeof T)["ar"]; mode: "university" | "college"; parent: number | null; governorates: Place[]; governorate: string; initialName: string;
  onCancel: () => void; onSaved: (made: { id: number; name_ar: string; governorate: string }) => void;
}) {
  const [kinds, setKinds] = useState<Kind[]>([]);
  const [nameAr, setNameAr] = useState(initialName);
  const [nameEn, setNameEn] = useState("");
  const [kind, setKind] = useState(mode === "college" ? "college" : "government_university");
  const [place, setPlace] = useState(governorate);
  const [askSimilar, setAskSimilar] = useState(false);
  const [similar, setSimilar] = useState(false);
  const [problem, setProblem] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    void api.get<Kind[] | { results: Kind[] }>("/api/institutions/types/", { page_size: 100 }).then((result) => {
      if (live && result.ok) setKinds(Array.isArray(result.data) ? result.data : result.data.results);
    });
    return () => { live = false; };
  }, []);

  async function save() {
    const type = kinds.find((row) => row.code === kind);
    if (!nameAr.trim() || !type) return;
    if (mode === "university" && !place) return setProblem(text.pickGovernorate);
    setBusy(true);
    setProblem("");
    const result = await api.post<{ id: number }>("/api/institutions/manage/", {
      name_ar: nameAr.trim(), name_en: nameEn.trim(), type: type.id, parent: parent ?? undefined,
      administrative_division: mode === "university" ? Number(place) : undefined, confirm_similar: similar,
    });
    setBusy(false);
    if (result.ok) return onSaved({ id: result.data.id, name_ar: nameAr.trim(), governorate: place });
    if (result.error.kind !== "validation") return setProblem(result.error.kind === "forbidden" ? text.adminOnly : text.failed);
    const message = Object.values(result.error.fields).flat().find((item) => typeof item === "string" && item.length > 12);
    setProblem(message ?? result.error.detail ?? text.failed);
    if (message?.includes("متشابهة")) setAskSimilar(true);
  }

  return (
    <div className={styles.addBox}>
      <strong><Plus size={14} aria-hidden /> {mode === "college" ? text.addCollege : text.addUniversity}</strong>
      <div className={styles.row}>
        <label className={styles.grow}><span>{text.nameAr}</span><input value={nameAr} onChange={(event) => setNameAr(event.target.value)} /></label>
        <label className={styles.grow}><span>{text.nameEn}</span><input value={nameEn} dir="ltr" onChange={(event) => setNameEn(event.target.value)} /></label>
        {mode === "university" ? (
          <>
            <label><span>{text.kind}</span>
              <select value={kind} onChange={(event) => setKind(event.target.value)}>
                <option value="government_university">{text.government}</option>
                <option value="private_university">{text.private}</option>
              </select>
            </label>
            <label><span>{text.governorate}</span>
              <select value={place} onChange={(event) => setPlace(event.target.value)}>
                <option value="">{text.choose}</option>
                {governorates.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
          </>
        ) : null}
      </div>
      {askSimilar ? (
        <label className={styles.check}><input type="checkbox" checked={similar} onChange={(event) => setSimilar(event.target.checked)} /> {text.similar}</label>
      ) : null}
      {problem ? <small className={styles.error} role="alert">{problem}</small> : null}
      <div className={styles.row}>
        <button type="button" className={styles.primary} disabled={busy || !nameAr.trim() || !kinds.length} onClick={() => void save()}>
          {busy ? text.saving : text.save}
        </button>
        <button type="button" className={styles.link} onClick={onCancel}>{text.cancel}</button>
      </div>
    </div>
  );
}
