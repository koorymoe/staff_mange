import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import WorkflowView from "./WorkflowView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.assignments.tabs.workflow} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, assignments, inbox, myRequests } = dictionary;

  return <WorkflowView locale={locale} dictionary={{ home, brand, controls, assignments, inbox, myRequests }} />;
}
