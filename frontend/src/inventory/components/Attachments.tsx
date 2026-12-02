"use client";

import { useRef, useState } from "react";

import ScanWizard from "@/app/archive/[id]/Scan";
import { Dialog } from "@/app/archive/shared";
import { useInventoryLocale } from "@/app/inventory/locale";
import { dictionaries } from "@/i18n/dictionaries";
import { ApiWriteError, apiSend, apiUpload, errorLines, openFile } from "@/inventory/lib/api";
import { newRequestId } from "@/lib/archive";
import type { Attachment } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

import { Icon } from "./Icon";
import { ErrorBox, Loading } from "./Status";
import { Card, Empty } from "./ui";

function size(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} ك.ب`;
  return `${(bytes / 1024 / 1024).toFixed(1)} م.ب`;
}

/** The scanned copies kept with a stock document (the supplier's receipt, for example).
 * A scan can be added to a draft or an approved document; it can be removed only while the document is a draft. */
export function Attachments({ documentId, state, title = "الوصل الممسوح والمرفقات", scanName }: {
  documentId: number | string;
  state: string;
  title?: string;
  /** اسم يدخل في اسم ملف المسح (رقم المستند مثلًا). */
  scanName?: string;
}) {
  const scanTexts = dictionaries[useInventoryLocale()?.locale ?? "ar"].archive.scan;
  const [scanning, setScanning] = useState(false);
  const [version, setVersion] = useState(0);
  const list = useApi<Attachment[]>(`inventory/documents/${documentId}/attachments`, { v: version || undefined });
  const input = useRef<HTMLInputElement>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const canAdd = state !== "CANCELLED";
  const canRemove = state === "DRAFT";

  async function upload(file: File) {
    setBusy(true);
    setError(null);
    const form = new FormData();
    form.append("file", file);
    if (note.trim()) form.append("note", note.trim());
    try {
      await apiUpload(`inventory/documents/${documentId}/attachments`, form);
      setNote("");
      setVersion((v) => v + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "تعذّر رفع الملف.");
    } finally {
      setBusy(false);
      if (input.current) input.current.value = "";
    }
  }

  // المسح بالسكنر الحقيقي (معالج الأرشيف نفسه وخدمة asbat-scanner): null عند النجاح، أو سبب الرفض.
  async function uploadScan(file: File, uploadId: string, details: Record<string, unknown>) {
    const form = new FormData();
    form.append("file", file);
    form.append("source", "SCAN");
    form.append("scan", JSON.stringify(details));
    form.append("note", note.trim() || "مسح بالسكنر");
    void uploadId; // مرفقات المخزن لا تحمل معرّف رفع؛ إعادة المحاولة بعد نجاح الرفع لا تحدث لأن المعالج يغلق.
    try {
      await apiUpload(`inventory/documents/${documentId}/attachments`, form);
      return null;
    } catch (e) {
      return e instanceof ApiWriteError ? errorLines(e.body, {}).join(" — ") : "تعذّر رفع الملف.";
    }
  }

  async function remove(row: Attachment) {
    if (!confirm(`حذف المرفق «${row.original_name}»؟`)) return;
    setBusy(true);
    setError(null);
    try {
      await apiSend("DELETE", `inventory/documents/${documentId}/attachments/${row.id}`);
      setVersion((v) => v + 1);
    } catch (e) {
      setError(e instanceof Error ? e.message : "تعذّر حذف المرفق.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card
      title={title}
      description={canAdd ? "اختياري: امسح الوصل بجهاز السكنر (أو الطابعة الماسحة) مباشرة، أو ارفع ملف PDF/صورة حتى 10 ميغابايت. بعد الاعتماد يبقى المرفق ولا يُحذف." : undefined}
      flush
    >
      {canAdd && (
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center", padding: "12px 16px" }}>
          <label className="field grow">
            <input
              type="text"
              placeholder="ملاحظة (اختياري): مثلًا وصل المورد رقم 125"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              disabled={busy}
              aria-label="ملاحظة المرفق"
            />
          </label>
          <input
            ref={input}
            type="file"
            accept="application/pdf,image/jpeg,image/png"
            hidden
            onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])}
          />
          <button className="btn primary small" type="button" onClick={() => setScanning(true)} disabled={busy}>
            <Icon name="printer" /> مسح بالسكنر
          </button>
          <button className="btn small" type="button" onClick={() => input.current?.click()} disabled={busy}>
            <Icon name="plus" /> {busy ? "جارٍ الرفع…" : "رفع ملف"}
          </button>
        </div>
      )}
      {error && (
        <div className="alert" role="alert" style={{ margin: "0 16px 12px" }}>
          <Icon name="alert" />
          <div>{error}</div>
        </div>
      )}
      {list.loading && !list.data ? (
        <Loading rows={1} />
      ) : list.error ? (
        <ErrorBox error={list.error} />
      ) : !list.data?.length ? (
        <Empty icon="file">لا توجد مرفقات بعد.</Empty>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th>الملف</th><th>ملاحظة</th><th>رفعه</th><th>التاريخ</th><th className="num">الحجم</th><th /></tr>
            </thead>
            <tbody>
              {list.data.map((row) => (
                <tr key={row.id}>
                  <td>
                    <button
                      className="link-button"
                      type="button"
                      onClick={() => openFile(`inventory/documents/${documentId}/attachments/${row.id}/file`).catch(() => undefined)}
                    >
                      <bdi>{row.original_name}</bdi>
                    </button>
                  </td>
                  <td>
                    {row.note || <span className="muted">—</span>}
                    {row.source === "SCAN" && (
                      <span className="badge gold" style={{ marginInlineStart: 6 }}>
                        سكنر{row.source_details?.pages ? ` · ${row.source_details.pages} صفحة` : ""}
                      </span>
                    )}
                  </td>
                  <td>{row.uploaded_by_name}</td>
                  <td><bdi>{row.created_at.slice(0, 16).replace("T", " ")}</bdi></td>
                  <td className="num">{size(row.size)}</td>
                  <td>
                    {canRemove && (
                      <button className="btn small" type="button" onClick={() => remove(row)} disabled={busy}>
                        حذف
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <Dialog open={scanning} wide title={scanTexts.title} onClose={() => setScanning(false)}>
        {scanning ? (
          <ScanWizard
            sessionKey={`inventory-${documentId}`}
            fileName={scanName ?? `inventory-${documentId}`}
            texts={scanTexts}
            upload={(file, uploadId, details) => uploadScan(file, uploadId || newRequestId(), details)}
            onClose={() => setScanning(false)}
            onAttached={() => {
              setNote("");
              setVersion((v) => v + 1);
            }}
          />
        ) : null}
      </Dialog>
    </Card>
  );
}
