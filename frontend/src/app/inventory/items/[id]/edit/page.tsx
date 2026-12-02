"use client";

import { use } from "react";

import { ItemForm } from "@/inventory/components/ItemForm";

export default function EditItemPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return <ItemForm id={id} />;
}
