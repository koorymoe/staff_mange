import { useEffect, useState } from "react";
import {
  accessApi,
  type ShadowEmployee,
  type ShadowPerm,
  type ShadowReport,
} from "../../permissionAccess";
import { roleLabel } from "../../roleLabels";
import { num } from "../../utils/format";
import { matches } from "../../utils/search";
import { message } from "./shared";

// (المرحلة الأولى — 12-10) مطابقة الصلاحيات ببناء v2: الصلاحية من مصدرين فقط،
// المنصب والمنحة المباشرة. الوصول الفعلي لم يتغيّر بعد؛ هذه الشاشة تبيّن للمالك
// هل يفقد أحدٌ صلاحية لو اعتُمد المصدر الجديد. النصوص بالعربية الفصحى.

type Filter = "ALL" | "MISSING" | "EXTRA" | "NO_POSITION";

function PermList({ title, items }: { title: string; items: ShadowPerm[] }) {
  if (items.length === 0) return null;
  // صلاحيتان باسمين مختلفين قد تحملان التسمية نفسها؛ تُعرض التسمية مرة واحدة
  const labels = [...new Set(items.map((p) => p.label))];
  return (
    <div className="access-notice">
      <strong>
        {title} ({num(items.length)})
      </strong>
      <ul>
        {labels.map((label) => (
          <li key={label}>{label}</li>
        ))}
      </ul>
    </div>
  );
}

function Row({ item }: { item: ShadowEmployee }) {
  const [open, setOpen] = useState(false);
  const status =
    item.missing.length > 0
      ? `صلاحيات ستُفقد: ${num(item.missing.length)}`
      : item.extra.length > 0
        ? `صلاحيات ستُضاف: ${num(item.extra.length)}`
        : "✓ مطابق";
  return (
    <article className="access-card">
      <div className="access-drift-row">
        <div>
          <h3>{item.name}</h3>
          <p>
            {roleLabel(item.role)}
            {" · "}
            {item.positions.length > 0
              ? item.positions.join("، ")
              : "بلا منصب في الهيكل"}
          </p>
          <span className="access-badge">{status}</span>{" "}
          <small>
            الحالية: {num(item.current)} · من المنصب:{" "}
            {num(item.fromPosition.length)} · منح مباشرة:{" "}
            {num(item.fromGrant.length)}
          </small>
        </div>
        <button aria-expanded={open} onClick={() => setOpen((v) => !v)}>
          {open ? "إخفاء التفاصيل" : "عرض التفاصيل"}
        </button>
      </div>
      {open && (
        <div>
          <PermList title="صلاحيات سيفقدها" items={item.missing} />
          <PermList title="صلاحيات ستُضاف إليه" items={item.extra} />
          <PermList title="من المنصب" items={item.fromPosition} />
          <PermList title="منح مباشرة" items={item.fromGrant} />
        </div>
      )}
    </article>
  );
}

export function PositionsShadow({
  onWorking,
}: {
  onWorking: (value: boolean) => void;
}) {
  const [report, setReport] = useState<ShadowReport | null>(null);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<Filter>("ALL");
  const [busy, setBusy] = useState(false);
  const [success, setSuccess] = useState("");
  useEffect(() => {
    let alive = true;
    accessApi
      .positionsShadow()
      .then((value) => {
        if (alive) {
          setReport(value);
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
  useEffect(() => {
    onWorking(busy);
    return () => onWorking(false);
  }, [busy, onWorking]);
  const reconcile = async () => {
    if (busy) return;
    setBusy(true);
    setSuccess("");
    try {
      const res = await accessApi.positionsShadowReconcile();
      setSuccess(
        `تمّت المطابقة. المنح المضافة: ${num(res.added)}، والمسحوبة: ${num(res.revoked)}.`,
      );
      setReport(null);
      setReload((n) => n + 1);
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  };
  const s = report?.summary;
  const rows =
    report?.employees.filter(
      (e) =>
        (filter === "ALL" ||
          (filter === "MISSING" && e.missing.length > 0) ||
          (filter === "EXTRA" && e.extra.length > 0) ||
          (filter === "NO_POSITION" && e.positions.length === 0)) &&
        matches([e.name, roleLabel(e.role), ...e.positions], search),
    ) ?? [];
  return (
    <section>
      <div className="access-card">
        <span className="access-eyebrow">المرحلة الأولى: الصلاحيات</span>
        <h3>مطابقة الصلاحيات بالمناصب</h3>
        <p>
          في البناء الجديد تأتي صلاحية الموظف من مصدرين فقط: منصبه في الهيكل، أو
          منحة مباشرة له بسبب وتاريخ. هذه المقارنة لا تغيّر أي وصول، وتبيّن لكل
          موظف ما سيبقى له لو اعتُمد المصدر الجديد.
        </p>
      </div>
      {error && (
        <div className="access-error" role="alert">
          {error}{" "}
          <button onClick={() => setReload((n) => n + 1)}>أعد المحاولة</button>
        </div>
      )}
      {success && (
        <p className="access-success" role="status">
          {success}
        </p>
      )}
      {!report && !error && <p role="status">جارٍ إعداد المقارنة…</p>}
      {s && (
        <>
          <div
            className={s.missing === 0 ? "access-success" : "access-error"}
            role="status"
          >
            {s.missing === 0
              ? `لا يفقد أيّ موظف أيّ صلاحية. عدد الموظفين: ${num(s.employees)}، وعدد الصلاحيات الحالية: ${num(s.current)}.`
              : `صلاحيات ستُفقد: ${num(s.missing)}، لدى ${num(s.withMissing)} من الموظفين. استخدم «سدّ الفجوات» قبل أي اعتماد.`}
          </div>
          <div className="access-stats">
            <button
              className="access-card"
              aria-pressed={filter === "ALL"}
              onClick={() => setFilter("ALL")}
            >
              <strong>{num(s.employees)}</strong>
              الموظفون
            </button>
            <button
              className="access-card"
              aria-pressed={filter === "MISSING"}
              onClick={() => setFilter("MISSING")}
            >
              <strong>{num(s.missing)}</strong>
              صلاحيات ستُفقد
            </button>
            <button
              className="access-card"
              aria-pressed={filter === "EXTRA"}
              onClick={() => setFilter("EXTRA")}
            >
              <strong>{num(s.extra)}</strong>
              صلاحيات ستُضاف
            </button>
            <div className="access-card">
              <strong>{num(s.coveredByPosition)}</strong>
              صلاحية يغطيها المنصب
            </div>
            <div className="access-card">
              <strong>{num(s.coveredByGrant)}</strong>
              صلاحية بمنحة مباشرة
            </div>
            <button
              className="access-card"
              aria-pressed={filter === "NO_POSITION"}
              onClick={() => setFilter("NO_POSITION")}
            >
              <strong>{num(s.employees - s.withPosition)}</strong>
              موظفون بلا منصب
            </button>
          </div>
          <div className="access-actions">
            <label className="access-search">
              البحث
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="الاسم أو المنصب…"
              />
            </label>
            <button
              disabled={busy}
              onClick={() => {
                setReport(null);
                setSuccess("");
                setReload((n) => n + 1);
              }}
            >
              تحديث المقارنة
            </button>
            <button
              className="access-primary"
              disabled={busy || s.missing === 0}
              onClick={() => void reconcile()}
            >
              سدّ الفجوات
            </button>
          </div>
          {rows.length === 0 && <p>لا يوجد موظفون ضمن هذا التصنيف.</p>}
          {rows.map((item) => (
            <Row key={item.id} item={item} />
          ))}
        </>
      )}
    </section>
  );
}
