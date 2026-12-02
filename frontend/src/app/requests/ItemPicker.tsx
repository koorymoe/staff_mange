"use client";

import { Plus, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import type { RequestItem } from "@/lib/requests";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import type { Content } from "./shared";

// مادة من كتالوج المخزن كما يعيدها البحث (الكتالوج مقروء لكل موظف؛ الأرصدة لا).
type CatalogueItem = { id: number; code: string; name_ar: string };
export type PickedItem = { item: number; code: string; name: string; quantity: string };

// اختيار المواد في طلب التجهيز: بحث في الكتالوج، ثم كمية لكل مادة.
export default function ItemPicker({ content, value, onChange, error }: {
  content: Content;
  value: PickedItem[];
  onChange: (items: PickedItem[]) => void;
  error?: string[];
}) {
  const [text, setText] = useState("");
  const [found, setFound] = useState<CatalogueItem[]>([]);

  useEffect(() => {
    const query = text.trim();
    if (query.length < 2) return;
    // انتظار قصير بعد الكتابة حتى لا يُرسل طلب مع كل حرف.
    const timer = setTimeout(async () => {
      const result = await api.get<{ results: CatalogueItem[] }>("/api/inventory/items", { search: query, page_size: 8 });
      setFound(result.ok ? result.data.results : []);
    }, 300);
    return () => clearTimeout(timer);
  }, [text]);

  const chosen = new Set(value.map((row) => row.item));
  const add = (item: CatalogueItem) => {
    onChange([...value, { item: item.id, code: item.code, name: item.name_ar, quantity: "1" }]);
    setText("");
    setFound([]);
  };
  const change = (id: number, quantity: string) => onChange(value.map((row) => (row.item === id ? { ...row, quantity } : row)));

  return (
    <div className={forms.field}>
      <span>{content.fields.items}</span>
      <input value={text} onChange={(event) => setText(event.target.value)} placeholder={content.items.search} />
      {text.trim().length >= 2 ? (
        <ul className={forms.list}>
          {found.filter((item) => !chosen.has(item.id)).map((item) => (
            <li key={item.id} className={forms.row}>
              <span className={forms.rowText}>
                <span className={forms.rowValue}>{item.name_ar}</span>
                <span className={forms.rowMeta}>{item.code}</span>
              </span>
              <button type="button" className={shell.secondaryButton} onClick={() => add(item)}>
                <Plus size={16} aria-hidden /> {content.items.add}
              </button>
            </li>
          ))}
          {found.length === 0 ? <li className={forms.rowMeta}>{content.items.noMatch}</li> : null}
        </ul>
      ) : null}
      {value.length === 0 ? <small className={forms.rowMeta}>{content.items.none}</small> : null}
      <ul className={forms.list}>
        {value.map((row) => (
          <li key={row.item} className={forms.row}>
            <span className={forms.rowText}>
              <span className={forms.rowValue}>{row.name}</span>
              <span className={forms.rowMeta}>{row.code}</span>
            </span>
            <label>
              <span className={forms.rowMeta}>{content.items.quantity} </span>
              <input type="number" min="1" step="1" inputMode="numeric" style={{ width: "6rem" }} value={row.quantity}
                onChange={(event) => change(row.item, event.target.value)} aria-label={`${content.items.quantity}: ${row.name}`} />
            </label>
            <button type="button" className={shell.secondaryButton} onClick={() => onChange(value.filter((item) => item.item !== row.item))}
              aria-label={`${content.items.remove}: ${row.name}`}>
              <Trash2 size={16} aria-hidden />
            </button>
          </li>
        ))}
      </ul>
      {error ? <small className={forms.fieldError}>{error.join(" ")}</small> : null}
    </div>
  );
}

// قائمة المواد المطلوبة للعرض (صفحة الطلب وصفحة المعالج).
export function ItemsTable({ content, items }: { content: Content; items?: RequestItem[] }) {
  if (!items || items.length === 0) return null;
  return (
    <div className={forms.field}>
      <span>{content.fields.items}</span>
      <ul className={forms.list}>
        {items.map((row) => (
          <li key={row.item} className={forms.row}>
            <span className={forms.rowText}>
              <span className={forms.rowValue}>{row.name}</span>
              <span className={forms.rowMeta}>{row.code}</span>
            </span>
            <span className={forms.rowValue}>
              {content.items.quantity}: {row.quantity}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
