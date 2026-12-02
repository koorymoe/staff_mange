import { ApiError } from "@/inventory/lib/api";

import { Icon } from "./Icon";
import { Badge } from "./ui";


export function Loading({ rows = 3 }: { rows?: number }) {
  return (
    <div className="skeleton" aria-busy="true" aria-label="جاري التحميل">
      {Array.from({ length: rows }, (_, index) => (
        <div key={index} />
      ))}
    </div>
  );
}

export function ErrorBox({ error }: { error: unknown }) {
  let title = "تعذّر الاتصال بالخادم.";
  let body: React.ReactNode = "حاول مرة أخرى بعد قليل.";
  // Django answers 403 both to a visitor who is not signed in and to a user without the permission;
  // only the first says that credentials are missing.
  const signedOut = error instanceof ApiError && (error.status === 401 || /credentials|authentication/i.test(error.message));
  if (error instanceof ApiError && signedOut) {
    title = "يجب تسجيل الدخول أولًا.";
    body = (
      <>
        انتهت الجلسة. <a href="/login">سجّل الدخول</a> ثم حدّث الصفحة.
      </>
    );
  } else if (error instanceof ApiError && error.status === 403) {
    title = "لا تملك صلاحية هذا الإجراء.";
    body = error.message;
  } else if (error instanceof ApiError && error.status === 404) {
    title = "غير موجود.";
    body = "أو لا تملك صلاحية عرضه.";
  }
  return (
    <div className="alert" role="alert">
      <Icon name="alert" />
      <div>
        <b>{title}</b>
        <div>{body}</div>
      </div>
    </div>
  );
}

export function YesNo({ value, yes = "نعم", no = "لا" }: { value: boolean; yes?: string; no?: string }) {
  return <Badge tone={value ? "green" : "gray"}>{value ? yes : no}</Badge>;
}
