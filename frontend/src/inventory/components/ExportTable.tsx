"use client";

import { Download } from "lucide-react";
import { useRef } from "react";
import { saveCsv, tableRows } from "@/lib/csv";

// زر «تصدير Excel» يصدّر جدول الصفحة كما يظهر (بعد الفلاتر)؛ يبحث عن أول جدول في الصفحة نفسها.
export function ExportTable({ filename }: { filename: string }) {
  const anchor = useRef<HTMLSpanElement>(null);
  function run() {
    const page = anchor.current?.closest(".inv") ?? document;
    const table = page.querySelector<HTMLTableElement>("table");
    if (table) saveCsv(`${filename}-${new Date().toISOString().slice(0, 10)}`, tableRows(table));
  }
  return (
    <span ref={anchor}>
      <button type="button" className="btn" onClick={run}>
        <Download size={15} aria-hidden /> تصدير Excel
      </button>
    </span>
  );
}
