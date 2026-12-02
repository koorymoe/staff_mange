"use client";

import { FolderOpen } from "lucide-react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ShellDictionary } from "../../../home/AppShell";
import StaffSection from "../StaffSection";
import DocumentsPanel from "./DocumentsPanel";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };

export default function DocumentsView({ locale, dictionary }: Props) {
  const { home } = dictionary;
  return (
    <StaffSection locale={locale} dictionary={dictionary} title={home.hr.sections.documents.title} description={home.hr.docs.description} icon={FolderOpen}>
      {(person) => <DocumentsPanel userId={person.id} content={home.hr.docs} locale={locale} loading={home.loading} />}
    </StaffSection>
  );
}
