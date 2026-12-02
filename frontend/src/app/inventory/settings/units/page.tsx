"use client";

import { CrudPage } from "@/inventory/components/CrudPage";

export default function UnitsPage() {
  return (
    <CrudPage
      title="وحدات القياس"
      description="الوحدات التي تُعدّ بها المواد: قطعة، وكغم، ولتر..."
      path="inventory/units"
      noun="وحدة"
      columns={[
        { key: "code", label: "الرمز", code: true },
        { key: "name_ar", label: "الاسم" },
      ]}
      fields={[
        { name: "code", label: "الرمز", required: true, hint: "بالإنكليزي، مثل PIECE أو KG" },
        { name: "name_ar", label: "الاسم", required: true },
        { name: "is_active", label: "فعالة", type: "checkbox" },
        { name: "is_approved", label: "معتمدة", type: "checkbox" },
      ]}
    />
  );
}
