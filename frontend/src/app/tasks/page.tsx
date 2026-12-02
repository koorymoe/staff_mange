import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import TasksView from "./TasksView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.inbox.title} — ${dictionary.brand.collegeName}` };
}

export default async function TasksPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, inbox, myRequests } = dictionary;

  return <TasksView locale={locale} dictionary={{ home, brand, controls, inbox, myRequests }} />;
}
