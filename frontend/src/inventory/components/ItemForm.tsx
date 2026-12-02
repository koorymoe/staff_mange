"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import type { Category, Item, Page } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

import { Icon } from "./Icon";
import { ErrorBox, Loading } from "./Status";
import { Card, Code, PageHeader } from "./ui";

type Unit = { id: number; name_ar: string };

const LABELS = {
  name_ar: "الاسم بالعربي", name_en: "الاسم بالإنكليزي", category: "الفئة", unit: "وحدة القياس",
  reorder_level: "حد إعادة الطلب", max_level: "الحد الأعلى", barcode: "الباركود", brand: "العلامة التجارية",
  model_number: "الموديل", description: "الوصف",
};

const EMPTY = {
  name_ar: "", name_en: "", category: "", unit: "", reorder_level: "0", max_level: "", barcode: "",
  brand: "", model_number: "", description: "", is_active: true, is_approved: false,
};

export function ItemForm({ id }: { id?: string }) {
  const router = useRouter();
  const categories = useApi<Page<Category>>("inventory/categories", { page_size: 100 });
  const units = useApi<Page<Unit>>("inventory/units", { active: "true", page_size: 100 });
  const existing = useApi<Item>(id ? `inventory/items/${id}` : null);
  const [values, setValues] = useState(EMPTY);
  const [errors, setErrors] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const item = existing.data;
    if (!item) return;
    setValues({
      name_ar: item.name_ar, name_en: item.name_en, category: String(item.category), unit: String(item.unit),
      reorder_level: item.reorder_level, max_level: item.max_level ?? "", barcode: item.barcode ?? "",
      brand: item.brand, model_number: item.model_number, description: item.description,
      is_active: item.is_active, is_approved: item.is_approved,
    });
  }, [existing.data]);

  const category = categories.data?.results.find((row) => String(row.id) === values.category);
  const set = (name: keyof typeof EMPTY) => (event: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) =>
    setValues({ ...values, [name]: event.target.type === "checkbox" ? (event.target as HTMLInputElement).checked : event.target.value });

  async function save(event: React.FormEvent) {
    event.preventDefault();
    setSaving(true);
    setErrors([]);
    const body = {
      ...values,
      category: Number(values.category),
      unit: values.unit ? Number(values.unit) : undefined,
      reorder_level: values.reorder_level || "0",
      max_level: values.max_level || null,
      barcode: values.barcode.trim() || null,
    };
    try {
      const item = id
        ? await apiSend<Item>("PATCH", `inventory/items/${id}`, body)
        : await apiSend<Item>("POST", "inventory/items", body);
      router.push(`/inventory/items/${item.id}`);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, LABELS) : [String(error)]);
      setSaving(false);
    }
  }

  if (id && existing.loading) return <Loading rows={6} />;
  if (id && existing.error) return <ErrorBox error={existing.error} />;

  return (
    <>
      <Link className="back" href={id ? `/inventory/items/${id}` : "/inventory/items"}>
        <Icon name="chevron" size={16} /> {id ? existing.data?.name_ar : "المواد"}
      </Link>
      <PageHeader
        title={id ? "تعديل مادة" : "إضافة مادة"}
        description={
          id && existing.data ? <>الكود <Code>{existing.data.code}</Code> · لا يتغير الكود بعد الإنشاء</> : "يُعطى الكود تلقائيًا من رمز الفئة عند الحفظ"
        }
      />
      <form className="stack" onSubmit={save}>
        <Card title="المادة">
          <div className="form-grid">
            <label className="form-field">
              <span>الاسم بالعربي <b className="req">*</b></span>
              <input value={values.name_ar} onChange={set("name_ar")} required />
            </label>
            <label className="form-field">
              <span>الاسم بالإنكليزي</span>
              <input value={values.name_en} onChange={set("name_en")} dir="ltr" />
            </label>
            <label className="form-field">
              <span>الفئة <b className="req">*</b></span>
              <select value={values.category} onChange={set("category")} required>
                <option value="">— اختر —</option>
                {categories.data?.results.filter((row) => row.is_active || String(row.id) === values.category).map((row) => (
                  <option key={row.id} value={row.id}>{row.code} · {row.name_ar}</option>
                ))}
              </select>
              {category && <small className="muted">{category.kind_name} · التتبع {category.tracking_display}</small>}
            </label>
            <label className="form-field">
              <span>وحدة القياس</span>
              <select value={values.unit} onChange={set("unit")}>
                {!id && <option value="">قطعة (افتراضي)</option>}
                {units.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
          </div>
        </Card>

        <Card title="حدود المخزون">
          <div className="form-grid">
            <label className="form-field">
              <span>حد إعادة الطلب</span>
              <input inputMode="decimal" value={values.reorder_level} onChange={set("reorder_level")} />
              <small className="muted">إذا بلغ الرصيد هذا الحد تظهر المادة في تنبيهات النفاد</small>
            </label>
            <label className="form-field">
              <span>الحد الأعلى</span>
              <input inputMode="decimal" value={values.max_level} onChange={set("max_level")} />
              <small className="muted">يُقترح الطلب حتى يبلغ الرصيد هذا الحد</small>
            </label>
          </div>
        </Card>

        <Card title="التفاصيل">
          <div className="form-grid">
            <label className="form-field">
              <span>الباركود</span>
              <input value={values.barcode} onChange={set("barcode")} dir="ltr" placeholder="امسح الباركود أو اكتبه" />
            </label>
            <label className="form-field">
              <span>العلامة التجارية</span>
              <input value={values.brand} onChange={set("brand")} />
            </label>
            <label className="form-field">
              <span>الموديل</span>
              <input value={values.model_number} onChange={set("model_number")} dir="ltr" />
            </label>
            <label className="form-field wide">
              <span>الوصف</span>
              <textarea rows={3} value={values.description} onChange={set("description")} />
            </label>
            <label className="check-field">
              <input type="checkbox" checked={values.is_active} onChange={set("is_active")} />
              <span>نشطة</span>
            </label>
            <label className="check-field">
              <input type="checkbox" checked={values.is_approved} onChange={set("is_approved")} />
              <span>معتمدة</span>
            </label>
          </div>
        </Card>

        {errors.length > 0 && (
          <div className="alert" role="alert">
            <Icon name="alert" />
            <div><b>لم تُحفظ المادة:</b><ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul></div>
          </div>
        )}
        <div className="form-actions">
          <button className="btn primary" type="submit" disabled={saving}><Icon name="check" /> حفظ</button>
          <Link className="btn" href={id ? `/inventory/items/${id}` : "/inventory/items"}>إلغاء</Link>
        </div>
      </form>
    </>
  );
}
