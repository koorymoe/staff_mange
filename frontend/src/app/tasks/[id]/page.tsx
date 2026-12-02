import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPreferences } from "@/lib/preferences";
import TaskView from "./TaskView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.inbox.title} — ${dictionary.brand.collegeName}` };
}

export default async function TaskPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, inbox, myRequests } = dictionary;

  return <TaskView id={Number(id)} locale={locale} dictionary={{ home, brand, controls, inbox, myRequests }} />;
}
