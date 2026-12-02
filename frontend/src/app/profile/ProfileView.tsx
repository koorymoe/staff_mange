"use client";

import { useUrlChoice } from "@/lib/use-url-state";
import { FileLock2, FileText, FolderOpen, GraduationCap, IdCard, LayoutDashboard, MapPinned, Package, Printer, School, UserRound, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import ProfilePrint from "@/components/ProfilePrint";
import type { Locale } from "@/i18n/dictionaries";
import type { CurrentUser } from "@/lib/auth";
import { documentsApi, formModes, fullName, hrApi, type PersonalRecord, type PolicySection, type RecordResponse } from "@/lib/hr";

const EDUCATION_SECTIONS: PolicySection[] = ["qualifications", "teaching", "research", "training", "supervision"];
import ProfileHub from "./ProfileHub";
import CustodyPanel from "./CustodyPanel";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import { hasNoPermissions } from "../home/navigation";
import styles from "../administration/administration.module.css";
import ProfilePanel from "../administration/hr/ProfilePanel";
import MyChanges from "./MyChanges";
import ProfileStats from "./ProfileStats";
import PersonalHeader from "./PersonalHeader";
import OverviewTop from "./OverviewTop";
import RecordForm from "../administration/hr/RecordForm";
import DocumentsHome, { PageBanner } from "./DocumentsHome";
import EducationHome from "./EducationHome";
import GeoDistribution, { type HomePlace } from "../administration/hr/personal/GeoDistribution";
import { profileApi } from "@/lib/profile";
import tabs from "../administration/hr/personal/employees.module.css";
import pv from "./profile.module.css";

type Props = { locale: Locale; dictionary: ShellDictionary };
type Load = { status: "loading" } | { status: "ineligible" } | { status: "error" } | { status: "ready"; record: PersonalRecord | null; data: RecordResponse };

// --- الملف الشخصي: يراه صاحبه للقراءة فقط، وتملؤه الموارد البشرية ---

export default function ProfileView({ locale, dictionary }: Props) {
  const { home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => <Profile locale={locale} home={home} user={user} basic={hasNoPermissions(permissions, user.is_superuser === true)} collegeName={dictionary.brand.collegeName} />}
    </AppShell>
  );
}

function Profile({ locale, home, user, basic, collegeName }: { locale: Locale; home: ShellDictionary["home"]; user: CurrentUser; basic: boolean; collegeName: string }) {
  const [printing, setPrinting] = useState(false);
  // موقع الموظف من عنوان سكنه، يُعلَّم على الخريطة.
  const [place, setPlace] = useState<HomePlace | null>(null);
  const [gender, setGender] = useState("");
  const [photoVersion, setPhotoVersion] = useState(0);
  // يتغير بعد كل حفظ فتُعاد قراءة «طلبات تعديل ملفي»
  const [changesVersion, setChangesVersion] = useState(0);
  useEffect(() => {
    let live = true;
    void profileApi.get("me").then((result) => {
      const path = result.ok ? result.data.profile?.address?.path ?? [] : [];
      if (live && result.ok) setGender(result.data.profile?.gender_label ?? "");
      if (live && path.length) setPlace({ ids: path.map((row) => row.id), label: path.map((row) => (locale === "ar" ? row.name_ar : row.name_en)).join(" – ") });
    });
    return () => { live = false; };
  }, [locale]);
  const closePrint = useCallback(() => setPrinting(false), []);
  const content = home.profile;
  const [load, setLoad] = useState<Load>({ status: "loading" });

  useEffect(() => {
    let live = true;
    void hrApi.mine().then((result) => {
      if (!live) return;
      if (result.ok) setLoad({ status: "ready", record: result.data.record, data: result.data });
      else setLoad({ status: result.error.kind === "not_found" ? "ineligible" : "error" });
    });
    return () => {
      live = false;
    };
  }, []);

  const name = load.status === "ready" ? fullName(load.record, locale) : "";
  const [tab, setTab] = useUrlChoice("tab", ["summary", "overview", "personal", "documents", "education", "custody", "map"] as const, "summary");
  // الصورة الشخصية: آخر «صورة شخصية» مرفوعة (الموثّقة أولاً)
  const [photo, setPhoto] = useState<string | null>(null);
  useEffect(() => {
    let live = true;
    let url: string | null = null;
    void documentsApi.list("me").then(async (result) => {
      if (!live || !result.ok) return;
      const photos = result.data.results.filter((doc) => doc.kind === "personal_photo" && doc.has_file);
      const pick = photos.find((doc) => doc.verification_status === "VERIFIED") ?? photos[0];
      if (!pick) return;
      const file = await documentsApi.file("me", pick.id);
      if (!live || !file.ok || !file.data.blob.type.startsWith("image/")) return;
      url = URL.createObjectURL(file.data.blob);
      setPhoto(url);
    });
    return () => { live = false; if (url) URL.revokeObjectURL(url); };
  }, [photoVersion]);
  // تبويب الخريطة: لمن يملك صلاحية عرض ملفات الموارد البشرية فقط
  const [canMap, setCanMap] = useState(false);
  useEffect(() => {
    let live = true;
    void hrApi.distribution(null).then((result) => { if (live) setCanMap(result.ok); });
    return () => { live = false; };
  }, []);
  // ما أخفته سياسة الملف عن الموظف لا يظهر له تبويبه أصلاً
  const sections = load.status === "ready" ? load.data.sections : undefined;
  // الموظف بلا صلاحيات (basic): الوثائق والتعليم تظهر فقط إذا فُتح له تعديلها بسياسة الملف، والملف الوظيفي مخفي حالياً
  const visible = (key: PolicySection) =>
    basic ? sections?.[key] === "request" || sections?.[key] === "direct" : !sections || sections[key] !== "hidden";
  const TABS = [
    { key: "summary", label: locale === "ar" ? "نظرة عامة" : "Summary", icon: UserRound },
    ...(basic ? [] : [{ key: "overview", label: locale === "ar" ? "الملف الوظيفي" : "Career file", icon: LayoutDashboard } as const]),
    { key: "personal", label: home.hr.sections.personal.title, icon: IdCard },
    ...(visible("documents") ? [{ key: "documents", label: home.hr.sections.documents.title, icon: FolderOpen } as const] : []),
    ...(EDUCATION_SECTIONS.some(visible) ? [{ key: "education", label: home.hr.sections.education.title, icon: School } as const] : []),
    { key: "custody", label: locale === "ar" ? "ذمتي" : "My custody", icon: Package },
    ...(canMap ? [{ key: "map", label: locale === "ar" ? "الخريطة" : "Map", icon: MapPinned } as const] : []),
  ] as const;
  // تبويب مخفي بالسياسة (أو خريطة بلا صلاحية) يُفتح من رابط قديم → النظرة العامة
  const mapOnly = tab === "map" && canMap;
  const ar = locale === "ar";
  const BANNERS: Partial<Record<typeof tab, { title: string; subtitle: string; icon?: LucideIcon }>> = {
    documents: { title: ar ? "إدارة الوثائق" : "Documents", subtitle: ar ? "تنظيم وإدارة جميع الوثائق الرسمية وملفاتك الوظيفية في مكان واحد" : "All your official documents in one place" },
    overview: { title: ar ? "الملف الوظيفي" : "Career file", subtitle: ar ? "اكتمال ملفك، ومناصبك ووحداتك وإجازاتك في مكان واحد" : "Completeness, positions, units and leaves", icon: LayoutDashboard },
    education: { title: ar ? "التعليم والتطوير" : "Education", subtitle: ar ? "شهاداتك الدراسية وتطورك الأكاديمي والتدريبي" : "Degrees and academic development", icon: GraduationCap },
    custody: { title: ar ? "ذمتي" : "My custody", subtitle: ar ? "المواد المسلّمة إليك وسجل حركاتها" : "Items in your custody and their movements", icon: Package },
  };
  const missing = load.status === "ready" && !TABS.some((row) => row.key === tab);
  useEffect(() => { if (missing && tab !== "map") setTab("summary"); }, [missing, tab, setTab]);

  return (
    <div className={`${shell.systemPage} ${pv.page}`}>
      <nav aria-label={content.title}>
        <ol className={shell.breadcrumb}>
          <li><Link href="/">{home.nav.home}</Link></li>
          {mapOnly ? (
            <>
              <li><Link href="/profile" onClick={(event) => { event.preventDefault(); setTab("summary"); }}>{content.title}</Link></li>
              <li aria-current="page">{locale === "ar" ? "الخريطة" : "Map"}</li>
            </>
          ) : <li aria-current="page">{content.title}</li>}
        </ol>
      </nav>

      {mapOnly || tab !== "summary" ? null : (
        <PageBanner title={name || user.display_name}
          subtitle={[user.user_types.map((type) => type.name).join("، "), user.email].filter(Boolean).join(" · ")} icon={UserRound} />
      )}

      {load.status === "loading" ? <p className={forms.hint} role="status">{home.loading}</p> : null}
      {load.status === "error" ? <p className={forms.error} role="alert">{content.failed}</p> : null}
      {load.status === "ineligible" ? (
        <section className={styles.placeholder}>
          <span className={styles.placeholderIcon} aria-hidden><FileLock2 size={28} strokeWidth={1.5} /></span>
          <strong>{content.ineligible}</strong>
          <p>{content.ineligibleNote}</p>
        </section>
      ) : null}
      {printing ? <ProfilePrint userId="me" collegeName={collegeName} onClose={closePrint} /> : null}
      {load.status === "ready" ? (
        <>
          {tab === "personal" ? (
            <PersonalHeader locale={locale} photo={photo} name={name || user.display_name}
              jobTitle={load.record?.job_title ?? ""}
              pills={[
                ...user.user_types.map((type) => type.name),
                ...(load.record?.employment_type ? [home.hr.record.employment.types[load.record.employment_type as keyof typeof home.hr.record.employment.types]] : []),
              ]}
              onPrint={() => setPrinting(true)} onPhotoChanged={() => setPhotoVersion((value) => value + 1)} />
          ) : tab !== "summary" && !mapOnly && BANNERS[tab] ? (
            <PageBanner title={BANNERS[tab].title} subtitle={BANNERS[tab].subtitle} icon={BANNERS[tab].icon} />
          ) : null}
          {/* التبويبات وأزرار الطباعة والحفظ بشريط واحد */}
          <div hidden={mapOnly} className={pv.tabBar}>
            <div className={`${tabs.tabs} ${pv.tabs}`} role="tablist" aria-label={content.title}>
              {TABS.map(({ key, label, icon: Icon }) => (
                <button key={key} type="button" role="tab" id={`me-tab-${key}`} aria-selected={tab === key} aria-controls={`me-panel-${key}`} onClick={() => setTab(key)}>
                  <Icon size={16} aria-hidden /> {label}
                </button>
              ))}
            </div>
            {tab === "summary" ? (
              <div className={pv.barTools}>
                <button type="button" className={shell.secondaryButton} disabled={load.status !== "ready"} onClick={() => setPrinting(true)}>
                  <FileText size={16} aria-hidden /> {locale === "ar" ? "حفظ PDF" : "Save PDF"}
                </button>
                <button type="button" className={shell.secondaryButton} disabled={load.status !== "ready"} onClick={() => setPrinting(true)}>
                  <Printer size={16} aria-hidden /> {locale === "ar" ? "طباعة" : "Print"}
                </button>
              </div>
            ) : null}
          </div>
          {tab !== "summary" ? null : <ProfileStats record={load.record} content={content.stats} degrees={home.hr.edu.degrees}
            showDocuments={TABS.some((row) => row.key === "documents")} showEducation={TABS.some((row) => row.key === "education")} />}
          <div role="tabpanel" id={`me-panel-${tab}`} aria-labelledby={`me-tab-${tab}`} className={tabs.detailBody}>
            {tab === "summary" ? (
              <OverviewTop locale={locale} record={load.record} gender={gender} types={home.hr.record.employment.types}
                onGo={setTab} onPrint={() => setPrinting(true)} showDocuments={TABS.some((row) => row.key === "documents")} />
            ) : tab === "overview" ? (
              <ProfileHub locale={locale} onGo={setTab} />
            ) : tab === "map" && canMap ? (
              <>
                <GeoDistribution content={home.hr.geo} locale={locale} home={place ?? undefined} />
              </>
            ) : tab === "personal" ? (
              <div className={pv.personal}>
                <MyChanges key={changesVersion} locale={locale} />
                <RecordForm key={load.data.record?.updated_at ?? "new"} content={home.hr.record} locale={locale} record={load.record} cards
                  editable={load.data.can_edit} modes={formModes(load.data)} fieldModes={load.data.field_modes}
                  onSave={async (input) => {
                    const result = await hrApi.saveMine(input);
                    if (!result.ok) return result.error;
                    setLoad({ status: "ready", record: result.data.record, data: result.data });
                    setChangesVersion((value) => value + 1);
                    return null;
                  }} />
                <ProfilePanel userId="me" content={home.hr.profile} locale={locale} loading={home.loading} cards />
              </div>
            ) : tab === "custody" ? (
              <CustodyPanel locale={locale} />
            ) : tab === "documents" ? (
              <DocumentsHome locale={locale} content={home.hr.docs} loading={home.loading} />
            ) : (
              <>
                <EducationHome locale={locale} content={home.hr.edu} loading={home.loading} />
              </>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
}
