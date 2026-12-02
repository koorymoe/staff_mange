"use client";

import { CrudPage } from "@/inventory/components/CrudPage";
import { YesNo } from "@/inventory/components/Status";

export default function ReceiptMethodsPage() {
  return (
    <CrudPage
      title="طرق الإدخال"
      description="كيف ترد المواد إلى المخزن، وما تشترطه كل طريقة في سند الإدخال"
      path="inventory/receipt-methods"
      noun="طريقة"
      columns={[
        { key: "code", label: "الرمز", code: true },
        { key: "name_ar", label: "الاسم" },
        { key: "requires_supplier", label: "تتطلب مورِّدًا", render: (row) => <YesNo value={Boolean(row.requires_supplier)} /> },
        { key: "requires_reference", label: "تتطلب رقم فاتورة", render: (row) => <YesNo value={Boolean(row.requires_reference)} /> },
      ]}
      fields={[
        { name: "code", label: "الرمز", required: true },
        { name: "name_ar", label: "الاسم", required: true },
        { name: "description", label: "الوصف", wide: true },
        { name: "requires_supplier", label: "تتطلب جهة مورِّدة", type: "checkbox" },
        { name: "requires_reference", label: "تتطلب رقم فاتورة أو كتاب", type: "checkbox" },
        { name: "is_active", label: "فعالة", type: "checkbox" },
        { name: "is_approved", label: "معتمدة", type: "checkbox" },
      ]}
    />
  );
}
