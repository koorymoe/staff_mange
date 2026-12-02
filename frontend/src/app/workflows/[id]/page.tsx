import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPreferences } from "@/lib/preferences";
import WorkflowView from "./WorkflowView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.workflows.title} — ${dictionary.brand.collegeName}` };
}

export default async function WorkflowPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, workflows, administration } = dictionary;

  return <WorkflowView id={Number(id)} locale={locale} dictionary={{ home, brand, controls, workflows, administration }} />;
}
