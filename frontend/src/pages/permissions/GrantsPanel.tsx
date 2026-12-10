import { useEffect, useState } from "react";
import type { Employee } from "../../api";
import {
  accessApi,
  type AccessGroup,
  type AuthzGrant,
} from "../../permissionAccess";
import { num } from "../../utils/format";
import { matches } from "../../utils/search";
import { exceptionDeadline, message, time } from "./shared";
import { Dialog } from "./ui";

// (المرحلة ١ج — 12-10) المنح المباشرة على بناء v2: صلاحية لشخص بعينه، بسبب مكتوب
// ومدة اختيارية، تُسحب بسبب ولا تُحذف. تعرض الشاشة كل المنح السارية حتى لا تتراكم
// الاستثناءات. النصوص بالعربية الفصحى.

const sourceText: Record<AuthzGrant["source"], string> = {
  MANUAL: "منحة مباشرة",
  BASELINE: "صلاحية قائمة قبل الاعتماد",
  MIRROR: "من شاشة صلاحيات الموظف",
};

type Filter = "ALL" | AuthzGrant["source"] | "COVERED";

export function GrantsPanel({
  groups,
  employees,
  onWorking,
}: {
  groups: AccessGroup[];
  employees: Employee[];
  onWorking: (value: boolean) => void;
}) {
  const [rows, setRows] = useState<AuthzGrant[] | null>(null);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [busy, setBusy] = useState(false);
  const [search, setSearch] = useState("");
  const [filter, setFilter] = useState<Filter>("ALL");
  const [adding, setAdding] = useState(false);
  const [employeeId, setEmployeeId] = useState("");
  const [permission, setPermission] = useState("");
  const [reason, setReason] = useState("");
  const [until, setUntil] = useState("");
  const [revoke, setRevoke] = useState<AuthzGrant | null>(null);
  const [adopting, setAdopting] = useState(false);
  const [dialogError, setDialogError] = useState("");
  useEffect(() => {
    let alive = true;
    accessApi
      .grants()
      .then((value) => {
        if (alive) {
          setRows(value);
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
  const run = async (action: () => Promise<unknown>, done: string) => {
    if (busy) return;
    setBusy(true);
    setDialogError("");
    try {
      await action();
      if (done) setSuccess(done);
      setAdding(false);
      setRevoke(null);
      setAdopting(false);
      setReload((n) => n + 1);
    } catch (e) {
      setDialogError(message(e));
    } finally {
      setBusy(false);
    }
  };
  const count = (f: Filter) =>
    rows?.filter((r) =>
      f === "ALL"
        ? true
        : f === "COVERED"
          ? r.coveredByPosition
          : r.source === f,
    ).length ?? 0;
  const visible =
    rows?.filter(
      (r) =>
        (filter === "ALL" ||
          (filter === "COVERED" ? r.coveredByPosition : r.source === filter)) &&
        matches([r.employeeName, r.label, r.reason], search),
    ) ?? [];
  const active = employees.filter(
    (e) => e.status === "ACTIVE" && e.role !== "OWNER",
  );
  return (
    <section>
      <div className="access-card">
        <span className="access-eyebrow">المرحلة الأولى: الصلاحيات</span>
        <h3>المنح المباشرة</h3>
        <p>
          المنحة المباشرة استثناء لشخص بعينه خارج منصبه، بسبب مكتوب ومدة
          اختيارية. تعمل فور حفظها، وتُسحب تلقائياً عند انتهاء مدتها. المنح التي
          يغطيها المنصب أصلاً يمكن سحبها دون أن يفقد الموظف الصلاحية.
        </p>
        <div className="access-actions">
          <button
            className="access-primary"
            disabled={busy}
            onClick={() => {
              setDialogError("");
              setEmployeeId("");
              setPermission("");
              setReason("");
              setUntil("");
              setAdding(true);
            }}
          >
            منحة جديدة
          </button>
          {count("COVERED") > 0 && (
            <button
              disabled={busy}
              onClick={() => {
                setDialogError("");
                setReason("");
                setAdopting(true);
              }}
            >
              اعتماد المنصب مصدراً للمنح المكررة ({num(count("COVERED"))})
            </button>
          )}
          <button
            disabled={busy}
            onClick={() => {
              setRows(null);
              setSuccess("");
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
      {success && (
        <p className="access-success" role="status">
          {success}
        </p>
      )}
      {!rows && !error && <p role="status">جارٍ تحميل المنح…</p>}
      {rows && (
        <>
          <div className="access-stats">
            {(
              [
                ["ALL", "كل المنح السارية"],
                ["MANUAL", "منح مباشرة"],
                ["BASELINE", "قائمة قبل الاعتماد"],
                ["MIRROR", "من شاشة الموظف"],
                ["COVERED", "يغطيها المنصب أيضاً"],
              ] as [Filter, string][]
            ).map(([key, title]) => (
              <button
                key={key}
                className="access-card"
                aria-pressed={filter === key}
                onClick={() => setFilter(key)}
              >
                <strong>{num(count(key))}</strong>
                {title}
              </button>
            ))}
          </div>
          <label className="access-search">
            البحث
            <input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="الموظف أو الصلاحية أو السبب…"
            />
          </label>
          {visible.length === 0 && <p>لا توجد منح ضمن هذا التصنيف.</p>}
          {visible.map((g) => (
            <div className="access-card access-permission" key={g.id}>
              <div>
                <strong>
                  {g.employeeName} · {g.label}
                </strong>
                <small>
                  {sourceText[g.source]}
                  {g.coveredByPosition && " · يغطيها المنصب أيضاً"}
                  {g.validUntil
                    ? ` · تنتهي ${time(g.validUntil)}`
                    : " · بلا مدة"}
                </small>
                <small>
                  السبب: {g.reason}
                  {g.createdBy && ` · منحها ${g.createdBy}`} ·{" "}
                  {time(g.createdAt)}
                </small>
              </div>
              <button
                disabled={busy}
                onClick={() => {
                  setDialogError("");
                  setReason("");
                  setRevoke(g);
                }}
              >
                سحب
              </button>
            </div>
          ))}
        </>
      )}
      {adding && (
        <Dialog title="منحة جديدة" busy={busy} cancel={() => setAdding(false)}>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              let validUntil: string | null = null;
              try {
                validUntil = exceptionDeadline(until)?.toISOString() ?? null;
              } catch (err) {
                setDialogError(message(err));
                return;
              }
              void run(
                () =>
                  accessApi.grant({
                    employeeId,
                    permission,
                    reason,
                    validUntil,
                  }),
                "حُفظت المنحة وأصبحت سارية.",
              );
            }}
          >
            <label>
              الموظف
              <select
                required
                value={employeeId}
                onChange={(e) => setEmployeeId(e.target.value)}
              >
                <option value="">اختر الموظف</option>
                {active.map((e) => (
                  <option key={e.id} value={e.id}>
                    {e.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              الصلاحية
              <select
                required
                value={permission}
                onChange={(e) => setPermission(e.target.value)}
              >
                <option value="">اختر الصلاحية</option>
                {groups.map((g) => (
                  <optgroup key={g.key} label={g.title}>
                    {g.perms.map((p) => (
                      <option key={p.name} value={p.name}>
                        {p.label}
                      </option>
                    ))}
                  </optgroup>
                ))}
              </select>
            </label>
            <label>
              السبب
              <textarea
                required
                minLength={3}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <label>
              تنتهي في (اختياري، بتوقيت بغداد)
              <input
                type="datetime-local"
                value={until}
                onChange={(e) => setUntil(e.target.value)}
              />
            </label>
            {dialogError && (
              <p role="alert" className="access-error">
                {dialogError}
              </p>
            )}
            <div className="access-actions">
              <button
                className="access-primary"
                disabled={
                  busy || !employeeId || !permission || reason.trim().length < 3
                }
              >
                منح
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setAdding(false)}
              >
                إلغاء
              </button>
            </div>
          </form>
        </Dialog>
      )}
      {revoke && (
        <Dialog
          title={`سحب منحة: ${revoke.label}`}
          busy={busy}
          cancel={() => setRevoke(null)}
        >
          <p>
            {revoke.coveredByPosition
              ? `منصب ${revoke.employeeName} يغطي هذه الصلاحية، فلن يفقدها.`
              : `سيفقد ${revoke.employeeName} هذه الصلاحية فوراً.`}
          </p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(
                () => accessApi.revokeGrant(revoke.id, reason),
                "سُحبت المنحة، وبقيت محفوظة في السجل.",
              );
            }}
          >
            <label>
              السبب
              <textarea
                autoFocus
                required
                minLength={3}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            {dialogError && (
              <p role="alert" className="access-error">
                {dialogError}
              </p>
            )}
            <div className="access-actions">
              <button
                className="access-primary"
                disabled={busy || reason.trim().length < 3}
              >
                تأكيد السحب
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setRevoke(null)}
              >
                إلغاء
              </button>
            </div>
          </form>
        </Dialog>
      )}
      {adopting && (
        <Dialog
          title="اعتماد المنصب مصدراً للمنح المكررة"
          busy={busy}
          cancel={() => setAdopting(false)}
        >
          <p>
            ستُسحب {num(count("COVERED"))} منحة يغطيها المنصب أصلاً، ويصبح
            المنصب مصدر هذه الصلاحيات. لن يفقد أحد أي صلاحية الآن، لكن من يترك
            منصبه لاحقاً تُزال عنه صلاحياته مع المنصب، كما في النظام الجديد.
          </p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () => {
                const res = await accessApi.adoptCovered(reason);
                setSuccess(`اعتُمد المنصب مصدراً لـ${num(res.adopted)} صلاحية.`);
              }, "");
            }}
          >
            <label>
              السبب
              <textarea
                autoFocus
                required
                minLength={3}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            {dialogError && (
              <p role="alert" className="access-error">
                {dialogError}
              </p>
            )}
            <div className="access-actions">
              <button
                className="access-primary"
                disabled={busy || reason.trim().length < 3}
              >
                تأكيد الاعتماد
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setAdopting(false)}
              >
                إلغاء
              </button>
            </div>
          </form>
        </Dialog>
      )}
    </section>
  );
}
