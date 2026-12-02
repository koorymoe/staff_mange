import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import WorkflowsView from "./WorkflowsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.workflows.title} — ${dictionary.brand.collegeName}` };
}

export default async function WorkflowsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, workflows, administration } = dictionary;

  return <WorkflowsView locale={locale} dictionary={{ home, brand, controls, workflows, administration }} />;
}
