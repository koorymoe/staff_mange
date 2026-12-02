"use client";

import { useState } from "react";

import { CrudPage } from "@/inventory/components/CrudPage";
import type { Page, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

const unitName = (row: Record<string, unknown>) => String(row.name_ar || row.name_en || row.code);

export default function WarehousesPage() {
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const [chosen, setChosen] = useState("");
  const warehouse = chosen || (warehouses.data?.results[0] ? String(warehouses.data.results[0].id) : "");

  return (
    <div className="stack">
      <CrudPage
        title="المخازن والمواقع"
        description="المخازن، والوحدة التنظيمية لكل مخزن، وأمينه، والغرف والرفوف في داخله"
        path="inventory/warehouses"
        stats="كل المخازن"
        noun="مخزن"
        columns={[
          { key: "code", label: "الرمز", code: true },
          { key: "name_ar", label: "الاسم" },
          { key: "unit_name", label: "الوحدة التنظيمية" },
          { key: "phone", label: "الهاتف", code: true },
          { key: "address", label: "العنوان" },
        ]}
        fields={[
          { name: "code", label: "الرمز", required: true },
          { name: "name_ar", label: "اسم المخزن", required: true },
          {
            name: "organisation_unit",
            label: "الوحدة التنظيمية",
            type: "select",
            required: true,
            options: { path: "organisation/units", params: { is_active: "true" }, label: unitName },
          },
          {
            name: "keeper",
            label: "أمين المخزن",
            type: "select",
            options: { path: "inventory/people", label: (row) => String(row.name) },
          },
          { name: "phone", label: "الهاتف" },
          { name: "address", label: "العنوان / البناية", wide: true },
          { name: "is_active", label: "فعال", type: "checkbox" },
          { name: "is_approved", label: "معتمد", type: "checkbox" },
        ]}
      />

      {warehouse && (
        <>
          <label className="form-field" style={{ maxWidth: 360 }}>
            <span>مواقع المخزن</span>
            <select value={warehouse} onChange={(e) => setChosen(e.target.value)}>
              {warehouses.data?.results.map((row) => (
                <option key={row.id} value={row.id}>{row.name_ar}</option>
              ))}
            </select>
          </label>
          <CrudPage
            key={warehouse}
            embedded
            title="الغرف والرفوف"
            description="المواقع داخل المخزن المختار"
            path="inventory/locations"
            params={{ warehouse }}
            defaults={{ warehouse: Number(warehouse) }}
            noun="موقع"
            columns={[
              { key: "code", label: "الرمز", code: true },
              { key: "name", label: "الاسم" },
              { key: "kind_name", label: "النوع" },
              { key: "parent_name", label: "يقع داخل" },
            ]}
            fields={[
              { name: "code", label: "الرمز", required: true },
              { name: "name", label: "الاسم", required: true },
              {
                name: "kind",
                label: "نوع الموقع",
                type: "select",
                required: true,
                options: { path: "inventory/location-types", params: { active: "true" }, label: (row) => String(row.name_ar) },
              },
              {
                name: "parent",
                label: "يقع داخل",
                type: "select",
                options: { path: "inventory/locations", params: { warehouse }, label: (row) => `${row.code} · ${row.name}` },
              },
              { name: "is_active", label: "فعال", type: "checkbox" },
              { name: "is_approved", label: "معتمد", type: "checkbox" },
            ]}
          />
        </>
      )}
    </div>
  );
}
