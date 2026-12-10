import { useEffect, useState } from "react";
import { accessApi, type ScopeReport } from "../../permissionAccess";
import { num } from "../../utils/format";
import { matches } from "../../utils/search";
import { message, time } from "./shared";

// (المرحلة ١د — 12-10) نطاق البيانات على بناء v2 — معاينة فقط.
// في v2 تُحصر كل صلاحية بنطاق صاحبها: وحدته، أو إدارته ووحداتها، أو الشركة كلها.
// هذه الشاشة تبيّن من ستنحصر صلاحيته بوحدته لو فُعّل النطاق، قبل أي تفعيل.
// لا يتغيّر أي وصول من هنا. النصوص بالعربية الفصحى.

const sourceText = { grant: "منحة مباشرة", position: "المنصب" } as const;

export function ScopePanel() {
  const [rep, setRep] = useState<ScopeReport | null>(null);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [perm, setPerm] = useState("");
  useEffect(() => {
    let alive = true;
    accessApi
      .scopeReport()
      .then((value) => {
        if (alive) {
          setRep(value);
          setError("");
        }
      })
      .catch((e) => {
        if (alive) setError(message(e));
      });
    return () => {
      alive = false;
    };
  }, [reload]);
  const rows =
    rep?.rows.filter(
      (r) =>
        (!perm || r.permission === perm) &&
        matches([r.name, r.label, ...r.units], search),
    ) ?? [];
  const narrowedPerms = rep?.perms.filter((p) => p.narrowed > 0) ?? [];
  return (
    <section>
      <div className="access-card">
        <span className="access-eyebrow">المرحلة الأولى: الصلاحيات</span>
        <h3>نطاق البيانات (معاينة)</h3>
        <p>
          في البناء الجديد تُحصر كل صلاحية بنطاق صاحبها: موظف الوحدة يرى بيانات
          وحدته، ومدير الإدارة يرى إدارته ووحداتها، والمنحة العامة تشمل الشركة
          كلها. هذه معاينة فقط: <b>لا تُحصر أي قائمة الآن</b>، ويبقى وصول الجميع
          كما هو. تفعيل الحصر يكون قائمةً قائمة وبقرار منك بعد مراجعة هذا التقرير.
        </p>
        <div className="access-actions">
          <button
            onClick={() => {
              setRep(null);
              setReload((n) => n + 1);
            }}
          >
            تحديث
          </button>
        </div>
      </div>
      {error && (
        <div className="access-error" role="alert">
          {error}{" "}
          <button onClick={() => setReload((n) => n + 1)}>أعد المحاولة</button>
        </div>
      )}
      {!rep && !error && <p role="status">جارٍ حساب النطاق…</p>}
      {rep && (
        <>
          <div className="access-stats">
            <div className="access-card">
              <strong>{num(rep.employees)}</strong>
              موظفاً فعّالاً (عدا المالك ومدير النظام)
            </div>
            <div className="access-card">
              <strong>{num(rep.holdings)}</strong>
              صلاحية ممنوحة
            </div>
            <div className="access-card">
              <strong>{num(rep.narrowed)}</strong>
              ستنحصر بالوحدة لو فُعّل النطاق
            </div>
            <div className="access-card">
              <strong>{num(rep.legacy)}</strong>
              بلا مصدر في النموذج الجديد (تبقى على الشركة كلها)
            </div>
          </div>
          {narrowedPerms.length > 0 && (
            <label className="access-search">
              الصلاحية
              <select value={perm} onChange={(e) => setPerm(e.target.value)}>
                <option value="">كل الصلاحيات</option>
                {narrowedPerms.map((p) => (
                  <option key={p.permission} value={p.permission}>
                    {p.label} — {num(p.narrowed)} من {num(p.holders)}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label className="access-search">
            البحث
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="الموظف أو الصلاحية أو الوحدة…"
            />
          </label>
          {rows.length === 0 && (
            <p>لا توجد صلاحيات ستنحصر ضمن هذا التصنيف.</p>
          )}
          {rows.map((r) => (
            <div
              className="access-card access-permission"
              key={`${r.employeeId}:${r.permission}`}
            >
              <div>
                <strong>
                  {r.name} · {r.label}
                </strong>
                <small>
                  النطاق: {r.units.length ? r.units.join("، ") : "—"}
                  {r.self && " · وسجلاته الشخصية"} · المصدر:{" "}
                  {sourceText[r.source]}
                </small>
              </div>
            </div>
          ))}
          <p>
            <small>آخر حساب: {time(rep.generatedAt)}</small>
          </p>
        </>
      )}
    </section>
  );
}
