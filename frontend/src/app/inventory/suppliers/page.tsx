"use client";

import { CrudPage } from "@/inventory/components/CrudPage";

export default function SuppliersPage() {
  return (
    <CrudPage
      title="الجهات المورِّدة"
      description="الشركات والمتبرعون والجهات الحكومية التي ترد منها المواد"
      path="inventory/suppliers"
      stats="كل الجهات"
      noun="جهة"
      searchable
      columns={[
        { key: "code", label: "الرمز", code: true },
        { key: "name_ar", label: "الاسم" },
        { key: "contact_person", label: "الشخص المسؤول" },
        { key: "phone", label: "الهاتف", code: true },
        { key: "commercial_register", label: "السجل التجاري", code: true },
      ]}
      fields={[
        { name: "code", label: "الرمز", required: true },
        { name: "name_ar", label: "الاسم", required: true },
        { name: "contact_person", label: "الشخص المسؤول" },
        { name: "phone", label: "الهاتف" },
        { name: "email", label: "البريد" },
        { name: "tax_number", label: "الرقم الضريبي" },
        { name: "commercial_register", label: "رقم السجل التجاري" },
        { name: "address", label: "العنوان", wide: true },
        { name: "notes", label: "ملاحظات", type: "textarea" },
        { name: "is_active", label: "فعال", type: "checkbox" },
        { name: "is_approved", label: "معتمد", type: "checkbox" },
      ]}
    />
  );
}
