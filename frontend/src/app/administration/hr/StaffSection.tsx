"use client";

import { useUrlId } from "@/lib/use-url-state";
import { type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useEffect, useState, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { HR_CODES, hrApi, type StaffRow } from "@/lib/hr";
import { hasPermission } from "@/lib/permissions";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import list from "./personal/employees.module.css";
import { PageBanner } from "../../profile/DocumentsHome";
import { HR_PATH } from "./sections";

type Props = {
  locale: Locale;
  dictionary: ShellDictionary & Pick<Dictionary, "administration">;
  title: string;
  description: string;
  icon: LucideIcon;
  children: (person: StaffRow) => ReactNode;
};

// --- صفحة قسم من الموارد البشرية: اختيار الموظف ثم محتوى القسم له ---

export default function StaffSection({ locale, dictionary, title, description, icon: Icon, children }: Props) {
  const { home, administration } = dictionary;
  const content = home.hr;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{content.title}</Link></li>
              <li aria-current="page">{title}</li>
            </ol>
          </nav>
          <PageBanner title={title} subtitle={description} icon={Icon} />
          {user.is_superuser === true || hasPermission(permissions, HR_CODES.view) || hasPermission(permissions, HR_CODES.change)
            ? <Picker home={home}>{children}</Picker>
            : <p className={forms.error} role="alert">{content.staff.denied}</p>}
        </div>
      )}
    </AppShell>
  );
}

function Picker({ home, children }: { home: ShellDictionary["home"]; children: (person: StaffRow) => ReactNode }) {
  const content = home.hr;
  const [people, setPeople] = useState<StaffRow[] | "error" | null>(null);
  const [selected, setSelected] = useUrlId("person");

  // --- أول موظف يُختار تلقائياً دون إضافة خطوة رجوع ---
  useEffect(() => {
    if (Array.isArray(people) && people.length && selected === null) setSelected(people[0].id, { replace: true });
  }, [people, selected, setSelected]);

  useEffect(() => {
    let live = true;
    void hrApi.staff({ page_size: 100 }).then((result) => {
      if (!live) return;
      setPeople(result.ok ? result.data.results : "error");
    });
    return () => {
      live = false;
    };
  }, []);

  if (people === null) return <p className={forms.hint}>{home.loading}</p>;
  if (people === "error") return <p className={forms.error}>{content.record.failed}</p>;
  if (!people.length) return <p className={forms.empty}>{content.staff.empty}</p>;
  const current = people.find((row) => row.id === selected);

  return (
    <div className={list.page}>
      <div className={list.picker}>
        <span className={list.avatar} aria-hidden>{current?.name.trim().slice(0, 1) ?? "؟"}</span>
        <label className={list.pickerField}>
          <span>{content.staff.choose}</span>
          <select value={selected ?? ""} onChange={(event) => setSelected(Number(event.target.value))}>
            {people.map((row) => <option key={row.id} value={row.id}>{row.name} — @{row.username}</option>)}
          </select>
        </label>
      </div>
      {current ? <div key={current.id} className={list.detailBody}>{children(current)}</div> : null}
    </div>
  );
}
