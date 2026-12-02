"use client";

import { notFound, useSearchParams } from "next/navigation";
import { Suspense, use } from "react";

import { DocumentForm } from "@/inventory/components/DocumentForm";
import { DocumentView } from "@/inventory/components/DocumentView";
import { Loading } from "@/inventory/components/Status";
import { kindBySlug } from "@/inventory/lib/documents";

// /documents/receipt (a new receipt), /documents/receipt?edit=12 (change draft 12), /documents/12 (view it).
function DocumentPage({ slug }: { slug: string }) {
  const params = useSearchParams();
  if (/^\d+$/.test(slug)) return <DocumentView id={slug} />;
  const kind = kindBySlug(slug);
  if (!kind) notFound();
  const editId = params.get("edit");
  return <DocumentForm key={editId ?? "new"} kind={kind} editId={editId} />;
}

export default function Page({ params }: { params: Promise<{ kind: string }> }) {
  const { kind } = use(params);
  return (
    <Suspense fallback={<Loading />}>
      <DocumentPage slug={kind} />
    </Suspense>
  );
}
