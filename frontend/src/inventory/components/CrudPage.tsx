"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import { useState } from "react";

import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import type { Page } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

import { Icon } from "./Icon";
import { ErrorBox, Loading, YesNo } from "./Status";
import { StatCards } from "./StatCards";
import { Card, Code, Empty, PageHeader } from "./ui";

// One screen shape for every editable list (suppliers, units, receipt methods, warehouses, locations):
// a table of the rows, and a form above it to add a row or change the one clicked. There is no delete:
// a row in use is kept by the database, so it is retired by unticking "فعال".

type Row = Record<string, unknown> & { id: number };

export type Field = {
  name: string;
  label: string;
  type?: "text" | "number" | "checkbox" | "select" | "textarea";
  required?: boolean;
  /** For a select: where its choices come from, and how each one reads. */
  options?: { path: string; params?: Record<string, string>; label: (row: Row) => string };
  wide?: boolean;
  hint?: string;
};

export type Column = { key: string; label: string; render?: (row: Row) => React.ReactNode; code?: boolean };

function SelectOptions({ options }: { options: NonNullable<Field["options"]> }) {
  // Our lists come in pages; some of the other apps' lists come as a plain array.
  const rows = useApi<Page<Row> | Row[]>(options.path, { page_size: 100, ...options.params });
  const list = Array.isArray(rows.data) ? rows.data : rows.data?.results ?? [];
  return (
    <>
      {list.map((row) => (
        <option key={row.id} value={row.id}>{options.label(row)}</option>
      ))}
    </>
  );
}

const blank = (fields: Field[]) =>
  Object.fromEntries(fields.map((field) => [field.name, field.type === "checkbox" ? field.name === "is_active" : ""]));

export function CrudPage({
  title,
  description,
  path,
  params,
  fields,
  columns,
  noun,
  searchable,
  embedded,
  defaults,
  stats,
}: {
  title: string;
  description?: string;
  path: string;
  params?: Record<string, string>;
  fields: Field[];
  columns: Column[];
  /** What one row is called: "مورِّد", "وحدة". */
  noun: string;
  searchable?: boolean;
  /** Inside another page: a card instead of a whole page header. */
  embedded?: boolean;
  /** Values sent with every new row, e.g. the warehouse a location belongs to. */
  defaults?: Record<string, unknown>;
  /** بطاقات الإحصائيات فوق القائمة: عنوان بطاقة «الكل». */
  stats?: string;
}) {
  const access = useInventoryAccess();
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [version, setVersion] = useState(0);
  const list = useApi<Page<Row>>(path, { ...params, search: searchable ? search : undefined, page, v: version || undefined });
  const [editing, setEditing] = useState<number | "new" | null>(null);
  const [values, setValues] = useState<Record<string, unknown>>(() => blank(fields));
  const [errors, setErrors] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const labels = Object.fromEntries(fields.map((field) => [field.name, field.label]));

  function open(row?: Row) {
    setErrors([]);
    if (!row) {
      setValues(blank(fields));
      setEditing("new");
      return;
    }
    setValues(Object.fromEntries(fields.map((field) => [field.name, row[field.name] ?? (field.type === "checkbox" ? false : "")])));
    setEditing(row.id);
  }

  async function save(event: React.FormEvent) {
    event.preventDefault();
    setSaving(true);
    setErrors([]);
    // An empty choice or number means "none", which Django reads as null, not as "".
    const body: Record<string, unknown> = { ...(editing === "new" ? defaults : {}) };
    for (const field of fields) {
      const value = values[field.name];
      body[field.name] = (field.type === "select" || field.type === "number") && value === "" ? null : value;
    }
    try {
      if (editing === "new") await apiSend("POST", path, body);
      else await apiSend("PATCH", `${path}/${editing}`, body);
      setEditing(null);
      setVersion((value) => value + 1);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, labels) : [String(error)]);
    } finally {
      setSaving(false);
    }
  }

  // إضافة السجلات وتعديلها (الموردون، المخازن، الوحدات، طرق الإدخال) لمن يدير الكتالوج فقط.
  const editable = can(access, "inventory.manage_catalogue");
  const addButton = editable ? (
    <button className="btn primary" type="button" onClick={() => open()}>
      <Icon name="plus" /> إضافة {noun}
    </button>
  ) : null;

  const form = editing !== null && (
    <Card title={editing === "new" ? `إضافة ${noun}` : `تعديل ${noun}`}>
      <form onSubmit={save} className="stack">
        <div className="form-grid">
          {fields.map((field) => {
            const value = values[field.name];
            const set = (next: unknown) => setValues({ ...values, [field.name]: next });
            if (field.type === "checkbox") {
              return (
                <label key={field.name} className="check-field">
                  <input type="checkbox" checked={Boolean(value)} onChange={(e) => set(e.target.checked)} />
                  <span>{field.label}</span>
                </label>
              );
            }
            return (
              <label key={field.name} className={field.wide || field.type === "textarea" ? "form-field wide" : "form-field"}>
                <span>
                  {field.label} {field.required && <b className="req">*</b>}
                </span>
                {field.type === "select" && field.options ? (
                  <select value={String(value ?? "")} onChange={(e) => set(e.target.value)} required={field.required}>
                    <option value="">—</option>
                    <SelectOptions options={field.options} />
                  </select>
                ) : field.type === "textarea" ? (
                  <textarea rows={3} value={String(value ?? "")} onChange={(e) => set(e.target.value)} />
                ) : (
                  <input
                    inputMode={field.type === "number" ? "decimal" : undefined}
                    value={String(value ?? "")}
                    onChange={(e) => set(e.target.value)}
                    required={field.required}
                  />
                )}
                {field.hint && <small className="muted">{field.hint}</small>}
              </label>
            );
          })}
        </div>
        {errors.length > 0 && (
          <div className="alert" role="alert">
            <Icon name="alert" />
            <div>
              <b>لم يُحفظ:</b>
              <ul className="error-list">
                {errors.map((line) => (
                  <li key={line}>{line}</li>
                ))}
              </ul>
            </div>
          </div>
        )}
        <div className="form-actions">
          <button className="btn primary" type="submit" disabled={saving}>
            <Icon name="check" /> حفظ
          </button>
          <button className="btn" type="button" onClick={() => setEditing(null)}>
            إلغاء
          </button>
        </div>
      </form>
    </Card>
  );

  const table = (
    <Card flush title={embedded ? title : undefined} description={embedded ? description : undefined} actions={embedded ? addButton : undefined}>
      {searchable && (
        <form
          className="toolbar"
          onSubmit={(event) => {
            event.preventDefault();
            setPage(1);
          }}
        >
          <label className="field grow">
            <Icon name="search" />
            <input value={search} onChange={(e) => { setSearch(e.target.value); setPage(1); }} placeholder="بحث بالاسم" aria-label="بحث" />
          </label>
        </form>
      )}
      {list.loading && !list.data && <Loading rows={4} />}
      {list.error ? <div style={{ padding: 20 }}><ErrorBox error={list.error} /></div> : null}
      {list.data && list.data.count === 0 && <Empty>لا توجد سجلات بعد.</Empty>}
      {list.data && list.data.count > 0 && (
        <>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  {columns.map((column) => (
                    <th key={column.key}>{column.label}</th>
                  ))}
                  <th>فعال</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {list.data.results.map((row) => (
                  <tr key={row.id} className={row.id === editing ? "selected" : undefined}>
                    {columns.map((column) => (
                      <td key={column.key}>
                        {column.render
                          ? column.render(row)
                          : column.code
                            ? <Code>{String(row[column.key] ?? "")}</Code>
                            : String(row[column.key] ?? "") || "—"}
                      </td>
                    ))}
                    <td><YesNo value={Boolean(row.is_active)} /></td>
                    <td>
                      {editable ? <button className="btn small" type="button" onClick={() => open(row)}>تعديل</button> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {(list.data.next || list.data.previous) && (
            <div className="pager">
              <span>صفحة {page} · {list.data.count}</span>
              <div>
                <button className="btn small" type="button" disabled={!list.data.previous} onClick={() => setPage(page - 1)}>السابق</button>
                <button className="btn small" type="button" disabled={!list.data.next} onClick={() => setPage(page + 1)}>التالي</button>
              </div>
            </div>
          )}
        </>
      )}
    </Card>
  );

  if (embedded) {
    return (
      <div className="stack">
        {form}
        {table}
      </div>
    );
  }
  return (
    <>
      <PageHeader title={title} description={description} actions={addButton} />
      {stats ? <StatCards path={path} params={params} version={version} /> : null}
      <div className="stack">
        {form}
        {table}
      </div>
    </>
  );
}
